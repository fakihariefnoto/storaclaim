// Package rules is the detection catalog. Each rule discovers candidate paths;
// sizing and protection are applied by the scanner, never here.
package rules

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fakihariefnoto/storaclaim/internal/config"
	"github.com/fakihariefnoto/storaclaim/internal/devices"
	"github.com/fakihariefnoto/storaclaim/internal/model"
)

// Ctx carries everything a rule may look at.
type Ctx struct {
	Context context.Context
	Home    string
	Roots   []string
	Depth   int
	Cfg     *config.Config
	Keep    *devices.Keeper
}

// Rule discovers reclaimable targets.
type Rule interface {
	ID() string
	Title() string
	Category() model.Category
	Detect(*Ctx) ([]*model.Target, error)
}

type funcRule struct {
	id    string
	title string
	cat   model.Category
	fn    func(*Ctx) ([]*model.Target, error)
}

func (r funcRule) ID() string               { return r.id }
func (r funcRule) Title() string            { return r.title }
func (r funcRule) Category() model.Category { return r.cat }
func (r funcRule) Detect(c *Ctx) ([]*model.Target, error) {
	return r.fn(c)
}

var registry []Rule

func register(r Rule) { registry = append(registry, r) }

// All returns every registered rule in registration order.
func All() []Rule {
	out := make([]Rule, len(registry))
	copy(out, registry)
	return out
}

// ByCategory filters rules.
func ByCategory(cats []model.Category) []Rule {
	if len(cats) == 0 {
		return All()
	}
	want := make(map[model.Category]bool, len(cats))
	for _, c := range cats {
		want[c] = true
	}
	var out []Rule
	for _, r := range registry {
		if want[r.Category()] {
			out = append(out, r)
		}
	}
	return out
}

// scanFS memoises directory listings and manifest probes for one scan. Twenty
// rules walk the same project roots; without this each one re-stats every
// ancestor of every directory, which is where scan time goes.
type scanFS struct {
	mu   sync.Mutex
	dirs map[string][]os.DirEntry
	has  map[string]bool
}

var memo = &scanFS{dirs: map[string][]os.DirEntry{}, has: map[string]bool{}}

// ResetFSMemo clears the per-scan memo. The scanner calls it once per run.
func ResetFSMemo() {
	memo = &scanFS{dirs: map[string][]os.DirEntry{}, has: map[string]bool{}}
}

func readDirMemo(dir string) ([]os.DirEntry, error) {
	memo.mu.Lock()
	if entries, ok := memo.dirs[dir]; ok {
		memo.mu.Unlock()
		return entries, nil
	}
	memo.mu.Unlock()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	memo.mu.Lock()
	memo.dirs[dir] = entries
	memo.mu.Unlock()
	return entries, nil
}

// T builds a target with a conservative default guard: inside $HOME or
// /Library/Developer, final element must match, and never inside .git.
func T(ruleID string, cat model.Category, plat model.Platform, risk model.Risk, action model.Action, path, title, hint, restore string) *model.Target {
	h, _ := os.UserHomeDir()
	return &model.Target{
		ID:       model.MakeID(ruleID, path),
		RuleID:   ruleID,
		Category: cat,
		Platform: plat,
		Risk:     risk,
		Action:   action,
		Path:     path,
		Title:    title,
		Hint:     hint,
		Restore:  restore,
		Guard: model.Guard{
			AllowedRoots: []string{h, "/Library/Developer"},
			MustMatch:    []string{filepath.Base(path)},
			NeverDelete:  []string{"/.git/"},
		},
	}
}

// ReportOnly marks targets that must never be acted on by StoraClaim (sudo
// paths, signing material, delegated data).
func ReportOnly(t *model.Target) *model.Target {
	t.ReportOnly = true
	return t
}

// Delegate marks a target whose data belongs to another tool.
func Delegate(t *model.Target, tool string) *model.Target {
	t.Action = model.ActionDelegate
	t.ReportOnly = true
	t.DelegatedTo = tool
	return t
}

// ---- filesystem helpers -------------------------------------------------

var noisy = map[string]bool{
	".git": true, nodeModulesName: true, "build": true, ".dart_tool": true,
	"target": true, "Pods": true, ".gradle": true, ".cache": true, ".venv": true,
}

const nodeModulesName = "node_modules"

// FindDirs walks roots and returns directories whose base name matches, pruned
// at the match. accept is called with the directory; return false to skip.
func (c *Ctx) FindDirs(match func(name string) bool, accept func(dir string) bool) []string {
	var found []string
	for _, root := range c.Roots {
		if _, err := os.Stat(root); err != nil {
			continue
		}
		c.walk(root, 0, func(path string, name string) bool {
			if !match(name) {
				return false
			}
			if accept != nil && !accept(path) {
				return false // matched but not applicable: do not prune, keep looking
			}
			found = append(found, path)
			return true // prune
		})
	}
	sort.Strings(found)
	return found
}

func (c *Ctx) walk(dir string, depth int, visit func(path, name string) bool) {
	if depth > c.Depth {
		return
	}
	entries, err := readDirMemo(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if strings.HasPrefix(e.Name(), ".") && e.Name() != ".dart_tool" && e.Name() != ".gradle" && e.Name() != ".next" && e.Name() != ".nuxt" && e.Name() != ".svelte-kit" && e.Name() != ".turbo" && e.Name() != ".parcel-cache" && e.Name() != ".expo" && e.Name() != ".cxx" && e.Name() != ".externalNativeBuild" && e.Name() != ".pub-cache" && e.Name() != ".cocoapods" && e.Name() != ".bun" {
			continue
		}
		p := filepath.Join(dir, e.Name())
		if visit(p, e.Name()) {
			continue
		}
		if noisy[e.Name()] {
			continue
		}
		c.walk(p, depth+1, visit)
	}
}

// HasFile reports whether dir contains name, memoised for the scan.
func HasFile(dir, name string) bool {
	key := filepath.Join(dir, name)
	memo.mu.Lock()
	if v, ok := memo.has[key]; ok {
		memo.mu.Unlock()
		return v
	}
	memo.mu.Unlock()
	_, err := os.Stat(key)
	ok := err == nil
	memo.mu.Lock()
	memo.has[key] = ok
	memo.mu.Unlock()
	return ok
}

// RequiresNearby reports whether any of names exists in dir or up to n parents.
func RequiresNearby(dir string, names []string, n int) bool {
	d := dir
	for i := 0; i <= n; i++ {
		for _, name := range names {
			if HasFile(d, name) {
				return true
			}
		}
		parent := filepath.Dir(d)
		if parent == d {
			break
		}
		d = parent
	}
	return false
}

// IsFlutterProject reports whether dir (or a close parent) is a Flutter app.
func IsFlutterProject(dir string) bool { return RequiresNearby(dir, []string{"pubspec.yaml"}, 2) }

// IsCargoProject reports whether dir (or a close parent) is a Rust crate.
func IsCargoProject(dir string) bool { return RequiresNearby(dir, []string{"Cargo.toml"}, 2) }

// IsGoProject reports whether dir (or a close parent) is a Go module.
func IsGoProject(dir string) bool { return RequiresNearby(dir, []string{"go.mod"}, 2) }

// IsNodeProject reports whether dir (or a close parent) has package.json.
func IsNodeProject(dir string) bool { return RequiresNearby(dir, []string{"package.json"}, 2) }

// IsReactNativeProject reports whether dir (or a close parent) is RN or Expo.
func IsReactNativeProject(dir string) bool {
	d := dir
	for i := 0; i <= 2; i++ {
		if data, err := os.ReadFile(filepath.Join(d, "package.json")); err == nil {
			s := string(data)
			if strings.Contains(s, `"react-native"`) || strings.Contains(s, `"expo"`) {
				return true
			}
			return false
		}
		parent := filepath.Dir(d)
		if parent == d {
			break
		}
		d = parent
	}
	return false
}

// HomePath joins parts under the user's home directory.
func (c *Ctx) HomePath(parts ...string) string {
	return filepath.Join(append([]string{c.Home}, parts...)...)
}

// Fixed adds a target for a fixed path when it exists.
func (c *Ctx) Fixed(out []*model.Target, ruleID, title string, cat model.Category, plat model.Platform, risk model.Risk, action model.Action, path, hint, restore string) []*model.Target {
	if _, err := os.Stat(path); err != nil {
		return out
	}
	return append(out, T(ruleID, cat, plat, risk, action, path, title, hint, restore))
}

// VersionDirs returns immediate children of dir, newest-first by natural
// version comparison of the name.
func VersionDirs(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() && e.Name() != "Caches" && !strings.HasPrefix(e.Name(), ".") {
			names = append(names, e.Name())
		}
	}
	sort.SliceStable(names, func(i, j int) bool { return compareVersions(names[i], names[j]) > 0 })
	paths := make([]string, 0, len(names))
	for _, n := range names {
		paths = append(paths, filepath.Join(dir, n))
	}
	return paths
}

// compareVersions compares dotted numeric-ish versions; higher is newer.
func compareVersions(a, b string) int {
	an := strings.FieldsFunc(a, func(r rune) bool { return r == '.' || r == '-' || r == '_' })
	bn := strings.FieldsFunc(b, func(r rune) bool { return r == '.' || r == '-' || r == '_' })
	for i := 0; i < len(an) && i < len(bn); i++ {
		x, errA := strconv.Atoi(an[i])
		y, errB := strconv.Atoi(bn[i])
		if errA == nil && errB == nil {
			if x != y {
				if x > y {
					return 1
				}
				return -1
			}
			continue
		}
		if c := strings.Compare(an[i], bn[i]); c != 0 {
			return c
		}
	}
	switch {
	case len(an) > len(bn):
		return 1
	case len(an) < len(bn):
		return -1
	}
	return 0
}

// PruneVersions returns all but the newest keep dirs.
func PruneVersions(dir string, keep int) (prune []string, kept string) {
	dirs := VersionDirs(dir)
	if keep <= 0 || keep >= len(dirs) {
		return nil, ""
	}
	if keep > 0 {
		kept = dirs[keep-1]
	}
	return dirs[keep:], kept
}

// AgeDays parses "30d" style ages; 0 means no filter.
func AgeDays(s string) time.Duration {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	if strings.HasSuffix(s, "d") {
		if n, err := strconv.Atoi(strings.TrimSuffix(s, "d")); err == nil {
			return time.Duration(n) * 24 * time.Hour
		}
	}
	if d, err := time.ParseDuration(s); err == nil {
		return d
	}
	return 0
}

// OlderThan reports whether path was modified longer ago than d (0 = never true).
func OlderThan(path string, d time.Duration) bool {
	if d <= 0 {
		return false
	}
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return time.Since(info.ModTime()) > d
}

// Ignored reports whether the config excludes this path.
func (c *Ctx) Ignored(path string) bool { return c.Cfg != nil && c.Cfg.Ignored(path) }

// Absent reports whether path does not exist.
func Absent(path string) bool {
	fi, err := os.Stat(path)
	if err != nil {
		return true
	}
	return fi.IsDir() && !dirHasEntries(path)
}

func dirHasEntries(dir string) bool {
	entries, err := os.ReadDir(dir)
	return err == nil && len(entries) > 0
}
