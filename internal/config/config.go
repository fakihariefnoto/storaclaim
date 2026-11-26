// Package config loads StoraClaim's user configuration.
package config

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/goccy/go-yaml"
)

//go:embed default.yaml
var defaultYAML []byte

// Config is the merged user configuration.
type Config struct {
	Roots        []string              `yaml:"roots" json:"roots"`
	Depth        int                   `yaml:"depth" json:"depth"`
	MinSize      string                `yaml:"min_size" json:"min_size"`
	Ignore       []string              `yaml:"ignore" json:"ignore"`
	Rules        map[string]RuleConfig `yaml:"rules" json:"rules"`
	Platforms    Platforms             `yaml:"platforms" json:"platforms"`
	DeviceKeep   DeviceKeep            `yaml:"device_keep" json:"device_keep"`
	Integrations Integrations          `yaml:"integrations" json:"integrations"`
	Trash        Trash                 `yaml:"trash" json:"trash"`
	UI           UI                    `yaml:"ui" json:"ui"`
}

// RuleConfig is per-rule tuning; only the keys a rule reads matter.
type RuleConfig struct {
	Enabled      *bool  `yaml:"enabled,omitempty" json:"enabled,omitempty"`
	KeepVersions int    `yaml:"keep_versions,omitempty" json:"keep_versions,omitempty"`
	MaxAge       string `yaml:"max_age,omitempty" json:"max_age,omitempty"`
	Keep         string `yaml:"keep,omitempty" json:"keep,omitempty"`
}

// Platforms tunes SDK discovery and version pruning.
type Platforms struct {
	AndroidSDK     string `yaml:"android_sdk" json:"android_sdk"`
	XcodePath      string `yaml:"xcode_path" json:"xcode_path"`
	KeepNDK        int    `yaml:"keep_ndk" json:"keep_ndk"`
	KeepPlatforms  int    `yaml:"keep_platforms" json:"keep_platforms"`
	KeepBuildTools int    `yaml:"keep_build_tools" json:"keep_build_tools"`
	KeepSimUDID    string `yaml:"keep_sim_udid" json:"keep_sim_udid"`
}

// DeviceKeep pins the simulators and emulators that must survive a clean.
type DeviceKeep struct {
	IOSUDIDs   []string `yaml:"ios_udids" json:"ios_udids"`
	AVDs       []string `yaml:"avds" json:"avds"`
	Genymotion []string `yaml:"genymotion" json:"genymotion"`
	RecentDays int      `yaml:"recent_days" json:"recent_days"`
}

// Integrations holds external tool settings.
type Integrations struct {
	OCSA       string `yaml:"ocsa" json:"ocsa"` // auto | always | never
	OCSABinary string `yaml:"ocsa_binary" json:"ocsa_binary"`
}

// Trash controls the undo area.
type Trash struct {
	Dir           string `yaml:"dir" json:"dir"`
	RetentionDays int    `yaml:"retention_days" json:"retention_days"`
}

// UI holds presentation preferences.
type UI struct {
	Theme  string `yaml:"theme" json:"theme"`
	Glyphs string `yaml:"glyphs" json:"glyphs"`
}

// Load reads defaults, then the user file, then applies path expansion.
func Load() (*Config, error) { return LoadFrom(Path()) }

// Default returns the built-in configuration without touching disk.
func Default() (*Config, error) {
	cfg := &Config{}
	if err := yaml.Unmarshal(defaultYAML, cfg); err != nil {
		return nil, fmt.Errorf("parse embedded defaults: %w", err)
	}
	cfg.normalize()
	return cfg, nil
}

// LoadFrom reads defaults then the config at path (which may not exist).
func LoadFrom(path string) (*Config, error) {
	cfg, err := Default()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err == nil {
		if err := yaml.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	cfg.normalize()
	return cfg, nil
}

// Exists reports whether the user config file has been written.
func Exists() bool {
	_, err := os.Stat(Path())
	return err == nil
}

// Path returns the user config path. The XDG-ish ~/.config location is used
// even on macOS so the docs, the plan and the tool agree.
func Path() string {
	return filepath.Join(home(), ".config", "storaclaim", "config.yaml")
}

func home() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return "/"
	}
	return h
}

func (c *Config) normalize() {
	for i, r := range c.Roots {
		c.Roots[i] = Expand(r)
	}
	for i, r := range c.Ignore {
		c.Ignore[i] = Expand(r)
	}
	if c.Depth <= 0 {
		c.Depth = 6
	}
	if c.Platforms.KeepNDK <= 0 {
		c.Platforms.KeepNDK = 1
	}
	if c.Platforms.KeepPlatforms <= 0 {
		c.Platforms.KeepPlatforms = 2
	}
	if c.Platforms.KeepBuildTools <= 0 {
		c.Platforms.KeepBuildTools = 2
	}
	if c.DeviceKeep.RecentDays <= 0 {
		c.DeviceKeep.RecentDays = 30
	}
	if c.Integrations.OCSA == "" {
		c.Integrations.OCSA = "auto"
	}
	if c.Integrations.OCSABinary == "" {
		c.Integrations.OCSABinary = "ocsa"
	}
	if c.Trash.Dir == "" {
		c.Trash.Dir = "~/.Trash/StoraClaim"
	}
	c.Trash.Dir = Expand(c.Trash.Dir)
	if c.Trash.RetentionDays <= 0 {
		c.Trash.RetentionDays = 14
	}
	if c.MinSize == "" {
		c.MinSize = "500MB"
	}
}

// MinSizeBytes parses MinSize.
func (c *Config) MinSizeBytes() (int64, error) { return ParseSize(c.MinSize) }

// SaveTo writes a portable configuration: paths keep their ~ form so the file
// can move between machines. header lines are recorded as comments.
func SaveTo(path string, c *Config, header []string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	home, _ := os.UserHomeDir()
	shorten := func(p string) string { return shortHome(home, p) }

	type saveFile struct {
		Roots        []string     `yaml:"roots"`
		Depth        int          `yaml:"depth"`
		MinSize      string       `yaml:"min_size"`
		Ignore       []string     `yaml:"ignore,omitempty"`
		Platforms    Platforms    `yaml:"platforms"`
		DeviceKeep   DeviceKeep   `yaml:"device_keep"`
		Integrations Integrations `yaml:"integrations"`
		Trash        Trash        `yaml:"trash"`
		UI           UI           `yaml:"ui"`
	}
	out := saveFile{
		Depth:        c.Depth,
		MinSize:      c.MinSize,
		Platforms:    c.Platforms,
		DeviceKeep:   c.DeviceKeep,
		Integrations: c.Integrations,
		Trash:        c.Trash,
		UI:           c.UI,
	}
	for _, r := range c.Roots {
		out.Roots = append(out.Roots, shorten(r))
	}
	for _, r := range c.Ignore {
		out.Ignore = append(out.Ignore, shorten(r))
	}
	out.Trash.Dir = shorten(c.Trash.Dir)

	data, err := yaml.Marshal(&out)
	if err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("# storaclaim configuration — generated by `storaclaim init`.\n")
	b.WriteString("# Flags override this file; edit freely.\n")
	if len(header) > 0 {
		b.WriteString("# detected: " + strings.Join(header, ", ") + "\n")
	}
	b.WriteString("\n")
	b.Write(data)
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func shortHome(home, p string) string {
	if home == "" || p == "" {
		return p
	}
	if p == home {
		return "~"
	}
	if strings.HasPrefix(p, home+string(filepath.Separator)) {
		return "~/" + strings.TrimPrefix(p, home+string(filepath.Separator))
	}
	return p
}

// Expand resolves ~ and environment variables.
func Expand(p string) string {
	if p == "" {
		return p
	}
	if p == "~" {
		return home()
	}
	if strings.HasPrefix(p, "~/") {
		p = filepath.Join(home(), p[2:])
	}
	return os.ExpandEnv(p)
}

// ParseSize parses "500MB", "1.5G", "200M", "1024".
func ParseSize(s string) (int64, error) {
	s = strings.TrimSpace(strings.ToUpper(s))
	if s == "" {
		return 0, nil
	}
	s = strings.TrimSuffix(s, "B")
	mult := int64(1)
	switch {
	case strings.HasSuffix(s, "K"):
		mult, s = 1<<10, strings.TrimSuffix(s, "K")
	case strings.HasSuffix(s, "M"):
		mult, s = 1<<20, strings.TrimSuffix(s, "M")
	case strings.HasSuffix(s, "G"):
		mult, s = 1<<30, strings.TrimSuffix(s, "G")
	case strings.HasSuffix(s, "T"):
		mult, s = 1<<40, strings.TrimSuffix(s, "T")
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0, fmt.Errorf("invalid size %q", s)
	}
	return int64(f * float64(mult)), nil
}

// RuleEnabled reports whether a rule is enabled (default true).
func (c *Config) RuleEnabled(id string) bool {
	rc, ok := c.Rules[id]
	if !ok || rc.Enabled == nil {
		return true
	}
	return *rc.Enabled
}

// Ignored reports whether a path matches an ignore glob.
func (c *Config) Ignored(path string) bool {
	for _, pat := range c.Ignore {
		if ok, _ := filepath.Match(pat, path); ok {
			return true
		}
		// Treat **/x as suffix match for the common case.
		if strings.HasPrefix(pat, "**/") && strings.HasSuffix(path, strings.TrimPrefix(pat, "**/")) {
			return true
		}
	}
	return false
}
