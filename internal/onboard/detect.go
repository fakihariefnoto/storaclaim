// Package onboard is the first-run experience: it inspects the home folder,
// guesses which languages are in use, and writes a config with sensible roots.
package onboard

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Language is one detected ecosystem.
type Language struct {
	Key      string // flutter, node, go, ...
	Label    string // display name
	Projects int
	Roots    []string // top-level folders under $HOME that contain projects
}

// Detection is the result of looking around the home folder.
type Detection struct {
	Languages []Language
	Roots     []string // suggested scan roots, best first
	Home      string
}

// skipDir keeps the scan fast and away from caches and system folders.
var skipDir = map[string]bool{
	"Library": true, "Applications": true, "Movies": true, "Music": true,
	"Pictures": true, "Public": true, "Desktop": true, "Downloads": true,
	".Trash": true, ".git": true, "node_modules": true, ".cache": true,
	".npm": true, ".bun": true, ".pub-cache": true, ".gradle": true,
	".cargo": true, ".rustup": true, ".vscode": true, ".cursor": true,
	".local": true, ".config": true, ".ssh": true, ".android": true,
	".Genymobile": true, "go": true, // ~/go/pkg is the module cache
}

// Detect walks the home folder a few levels deep, counting project manifests.
// It never reads file contents except package.json, which is how React Native
// and Expo are told apart from plain Node.
func Detect(home string) *Detection {
	d := &Detection{Home: home}
	counts := map[string]int{}
	roots := map[string]map[string]bool{} // language -> root folder -> true
	labels := map[string]string{
		"flutter": "Flutter", "node": "Node / JS", "reactnative": "React Native",
		"go": "Go", "rust": "Rust", "android": "Android", "ios": "iOS",
		"python": "Python", "php": "PHP", "ruby": "Ruby",
	}
	record := func(lang, dir string) {
		counts[lang]++
		if roots[lang] == nil {
			roots[lang] = map[string]bool{}
		}
		roots[lang][topFolder(home, dir)] = true
	}

	_ = filepath.WalkDir(home, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // best-effort on unreadable folders
		}
		if path == home {
			return nil
		}
		rel, relErr := filepath.Rel(home, path)
		if relErr != nil {
			return nil //nolint:nilerr // skip entries outside home
		}
		depth := len(strings.Split(rel, string(filepath.Separator)))
		name := entry.Name()
		if entry.IsDir() {
			if depth > 3 {
				return filepath.SkipDir
			}
			if skipDir[name] || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			if strings.HasSuffix(name, ".xcodeproj") {
				record("ios", path)
				return filepath.SkipDir
			}
			return nil
		}
		switch name {
		case "pubspec.yaml":
			record("flutter", filepath.Dir(path))
		case "go.mod":
			record("go", filepath.Dir(path))
		case "Cargo.toml":
			record("rust", filepath.Dir(path))
		case "build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts":
			record("android", filepath.Dir(path))
		case "pyproject.toml", "requirements.txt":
			record("python", filepath.Dir(path))
		case "composer.json":
			record("php", filepath.Dir(path))
		case "Gemfile":
			record("ruby", filepath.Dir(path))
		case "Podfile":
			record("ios", filepath.Dir(path))
		case "package.json":
			data, readErr := os.ReadFile(path)
			if readErr != nil {
				return nil //nolint:nilerr // unreadable manifest: ignore it
			}
			if strings.Contains(string(data), `"react-native"`) || strings.Contains(string(data), `"expo"`) {
				record("reactnative", filepath.Dir(path))
			} else {
				record("node", filepath.Dir(path))
			}
		}
		return nil
	})

	for key, n := range counts {
		if n == 0 {
			continue
		}
		var rs []string
		for r := range roots[key] {
			if r != "" {
				rs = append(rs, r)
			}
		}
		sort.Strings(rs)
		d.Languages = append(d.Languages, Language{Key: key, Label: labels[key], Projects: n, Roots: rs})
	}
	sort.Slice(d.Languages, func(i, j int) bool {
		if d.Languages[i].Projects != d.Languages[j].Projects {
			return d.Languages[i].Projects > d.Languages[j].Projects
		}
		return d.Languages[i].Label < d.Languages[j].Label
	})

	d.Roots = suggestRoots(home, d.Languages)
	return d
}

// suggestRoots only proposes folders that actually contain projects. A folder
// such as ~/Documents is not suggested just because it exists — scanning it
// would walk years of unrelated files.
func suggestRoots(home string, langs []Language) []string {
	seen := map[string]bool{}
	var out []string
	add := func(p string) {
		if p == "" || seen[p] {
			return
		}
		if st, err := os.Stat(p); err != nil || !st.IsDir() {
			return
		}
		seen[p] = true
		out = append(out, p)
	}
	for _, l := range langs {
		for _, r := range l.Roots {
			add(filepath.Join(home, r))
		}
	}
	if len(out) == 0 {
		for _, fallback := range []string{"Projects", "Developer", "code", "src"} {
			if p := filepath.Join(home, fallback); len(out) == 0 {
				if st, err := os.Stat(p); err == nil && st.IsDir() {
					add(p)
				}
			}
		}
	}
	if len(out) == 0 {
		out = append(out, home)
	}
	if len(out) > 6 {
		out = out[:6]
	}
	return out
}

func topFolder(home, dir string) string {
	rel, err := filepath.Rel(home, dir)
	if err != nil || strings.HasPrefix(rel, "..") {
		return ""
	}
	parts := strings.Split(rel, string(filepath.Separator))
	if len(parts) == 0 {
		return ""
	}
	return parts[0]
}

// Tilde shortens a path under home for display and config.
func Tilde(home, path string) string {
	if path == home {
		return "~"
	}
	if strings.HasPrefix(path, home+string(filepath.Separator)) {
		return "~/" + strings.TrimPrefix(path, home+string(filepath.Separator))
	}
	return path
}

// Summary renders the detected languages for the wizard.
func (d *Detection) Summary() string {
	var b strings.Builder
	if len(d.Languages) == 0 {
		return "  no project manifests found — you can still pick folders yourself"
	}
	for _, l := range d.Languages {
		b.WriteString(fmt.Sprintf("    %-14s %2d project%s\n", l.Label, l.Projects, plural(l.Projects)))
	}
	return strings.TrimRight(b.String(), "\n")
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
