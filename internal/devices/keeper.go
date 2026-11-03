// Package devices resolves which simulator or emulator is actually in use, so
// it is never reclaimed. Four independent signals, in order: running now,
// pinned in config, most recently used, referenced by a project.
package devices

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/fakihariefnoto/storaclaim/internal/config"
)

// Keeper is the resolved keep-list.
type Keeper struct {
	IOS        Device
	AVD        Device
	Genymotion Device
	// RuntimePaths are CoreSimulator volume dirs the protected device needs.
	RuntimePaths []string
}

// Device is one protected simulator/emulator.
type Device struct {
	Name   string
	ID     string // UDID / AVD name / deployed dir name
	Target string // android API target when known
	Reason string
}

// Resolve inspects the machine and returns the keep-list.
func Resolve(ctx context.Context, cfg *config.Config) *Keeper {
	k := &Keeper{}
	k.IOS = resolveIOS(ctx, cfg)
	k.AVD = resolveAVD(ctx, cfg)
	k.Genymotion = resolveGenymotion(ctx, cfg)
	k.RuntimePaths = resolveRuntimePaths(ctx, k.IOS)
	return k
}

// IsProtectedIOS reports whether a simulator UDID must be kept.
func (k *Keeper) IsProtectedIOS(udid string) (bool, string) {
	if udid != "" && k.IOS.ID == udid {
		return true, k.IOS.Reason
	}
	return false, ""
}

// IsProtectedAVD reports whether an AVD must be kept.
func (k *Keeper) IsProtectedAVD(name string) (bool, string) {
	if name != "" && k.AVD.ID == name {
		return true, k.AVD.Reason
	}
	return false, ""
}

// IsProtectedGenymotion reports whether a deployed Genymotion device must be kept.
func (k *Keeper) IsProtectedGenymotion(name string) (bool, string) {
	if name != "" && k.Genymotion.ID == name {
		return true, k.Genymotion.Reason
	}
	return false, ""
}

// IsProtectedRuntime reports whether a CoreSimulator volume dir is required by
// the protected device.
func (k *Keeper) IsProtectedRuntime(dir string) (bool, string) {
	for _, p := range k.RuntimePaths {
		if filepath.Clean(p) == filepath.Clean(dir) {
			return true, "required by " + k.IOS.Name
		}
	}
	return false, ""
}

func resolveIOS(ctx context.Context, cfg *config.Config) Device {
	// 1. booted now
	if d, ok := bootedIOS(ctx); ok {
		return d
	}
	// 2. pinned
	if len(cfg.DeviceKeep.IOSUDIDs) > 0 {
		return Device{ID: cfg.DeviceKeep.IOSUDIDs[0], Reason: "pinned in config"}
	}
	// 3. most recently booted / newest data
	if d, ok := newestIOSDevice(cfg.DeviceKeep.RecentDays); ok {
		return d
	}
	return Device{}
}

var simLine = regexp.MustCompile(`^\s+(.+?) \(([0-9A-Fa-f-]{36})\) \((Booted|Shutdown)\)`)

func bootedIOS(ctx context.Context) (Device, bool) {
	out, err := run(ctx, "xcrun", "simctl", "list", "devices", "booted")
	if err != nil {
		return Device{}, false
	}
	for _, line := range strings.Split(out, "\n") {
		m := simLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		return Device{Name: m[1], ID: m[2], Reason: "booted now"}, true
	}
	return Device{}, false
}

func newestIOSDevice(recentDays int) (Device, bool) {
	root := filepath.Join(home(), "Library/Developer/CoreSimulator/Devices")
	entries, err := os.ReadDir(root)
	if err != nil {
		return Device{}, false
	}
	type cand struct {
		id, name string
		mod      time.Time
	}
	var cands []cand
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		id := name
		p := filepath.Join(root, name)
		var mod time.Time
		if st, err := os.Stat(filepath.Join(p, "data")); err == nil {
			mod = st.ModTime()
		} else if st, err := os.Stat(p); err == nil {
			mod = st.ModTime()
		}
		if cfg, err := os.ReadFile(filepath.Join(p, "device.plist")); err == nil {
			_ = cfg // plist parsing needs a dependency we deliberately avoid
		}
		cands = append(cands, cand{id: id, name: name, mod: mod})
	}
	if len(cands) == 0 {
		return Device{}, false
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].mod.After(cands[j].mod) })
	best := cands[0]
	if recentDays > 0 && time.Since(best.mod) > time.Duration(recentDays)*24*time.Hour {
		// Still protect it: a stale single device is better kept than guessed away.
		return Device{ID: best.id, Name: best.name, Reason: "last used " + shortAge(best.mod)}, true
	}
	return Device{ID: best.id, Name: best.name, Reason: "last used " + shortAge(best.mod)}, true
}

func resolveRuntimePaths(ctx context.Context, ios Device) []string {
	if ios.ID == "" {
		return nil
	}
	out, err := run(ctx, "xcrun", "simctl", "list", "runtimes", "-j")
	if err != nil {
		return nil
	}
	var payload struct {
		Runtimes []struct {
			Identifier  string `json:"identifier"`
			Version     string `json:"version"`
			BundlePath  string `json:"bundlePath"`
			IsAvailable bool   `json:"isAvailable"`
		} `json:"runtimes"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		return nil
	}
	const marker = "/Library/Developer/CoreSimulator/Volumes/"
	var paths []string
	for _, rt := range payload.Runtimes {
		if i := strings.Index(rt.BundlePath, marker); i >= 0 {
			rest := rt.BundlePath[i+len(marker):]
			vol := rest
			if j := strings.IndexByte(rest, '/'); j > 0 {
				vol = rest[:j]
			}
			paths = append(paths, marker+vol)
		}
	}
	return paths
}

func resolveAVD(ctx context.Context, cfg *config.Config) Device {
	if d, ok := bootedAVD(ctx); ok {
		return d
	}
	if len(cfg.DeviceKeep.AVDs) > 0 {
		return Device{ID: cfg.DeviceKeep.AVDs[0], Reason: "pinned in config"}
	}
	root := filepath.Join(home(), ".android/avd")
	entries, err := os.ReadDir(root)
	if err != nil {
		return Device{}
	}
	type cand struct {
		name   string
		mod    time.Time
		target string
	}
	var cands []cand
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".ini") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ".ini")
		dir := filepath.Join(root, name+".avd")
		var mod time.Time
		for _, f := range []string{"userdata-qemu.img", "config.ini", "snapshots"} {
			if st, err := os.Stat(filepath.Join(dir, f)); err == nil && st.ModTime().After(mod) {
				mod = st.ModTime()
			}
		}
		target := iniValue(filepath.Join(root, e.Name()), "target")
		cands = append(cands, cand{name: name, mod: mod, target: target})
	}
	if len(cands) == 0 {
		return Device{}
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].mod.After(cands[j].mod) })
	best := cands[0]
	reason := "last used " + shortAge(best.mod)
	if best.mod.IsZero() {
		reason = "only AVD"
	}
	return Device{ID: best.name, Name: best.name, Target: best.target, Reason: reason}
}

func bootedAVD(ctx context.Context) (Device, bool) {
	sdk := androidSDK()
	if sdk == "" {
		if d, ok := runningEmulator(); ok {
			return d, true
		}
		return Device{}, false
	}
	adb := filepath.Join(sdk, "platform-tools", "adb")
	out, err := run(ctx, adb, "devices")
	if err != nil {
		return Device{}, false
	}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || !strings.HasPrefix(fields[0], "emulator-") {
			continue
		}
		name, err := run(ctx, adb, "-s", fields[0], "emu", "avd", "name")
		if err != nil {
			continue
		}
		name = strings.TrimSpace(strings.SplitN(name, "\n", 2)[0])
		if name == "" || name == "OK" {
			continue
		}
		return Device{Name: name, ID: name, Reason: "booted now"}, true
	}
	return runningEmulator()
}

func runningEmulator() (Device, bool) {
	out, err := exec.CommandContext(context.Background(), "pgrep", "-fl", "qemu-system").Output()
	if err != nil {
		return Device{}, false
	}
	for _, line := range strings.Split(string(out), "\n") {
		if i := strings.Index(line, "-avd "); i >= 0 {
			name := strings.Fields(line[i+len("-avd "):])
			if len(name) > 0 {
				return Device{Name: name[0], ID: name[0], Reason: "booted now"}, true
			}
		}
	}
	return Device{}, false
}

func resolveGenymotion(ctx context.Context, cfg *config.Config) Device {
	if d, ok := runningGenymotion(ctx); ok {
		return d
	}
	if len(cfg.DeviceKeep.Genymotion) > 0 {
		return Device{ID: cfg.DeviceKeep.Genymotion[0], Name: cfg.DeviceKeep.Genymotion[0], Reason: "pinned in config"}
	}
	root := filepath.Join(home(), ".Genymobile/Genymotion/deployed")
	entries, err := os.ReadDir(root)
	if err != nil {
		return Device{}
	}
	type cand struct {
		name string
		mod  time.Time
	}
	var cands []cand
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		st, err := os.Stat(filepath.Join(root, e.Name()))
		if err != nil {
			continue
		}
		cands = append(cands, cand{name: e.Name(), mod: st.ModTime()})
	}
	if len(cands) == 0 {
		return Device{}
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].mod.After(cands[j].mod) })
	best := cands[0]
	reason := "last used " + shortAge(best.mod)
	if len(cands) == 1 {
		reason = "only deployed device"
	}
	return Device{ID: best.name, Name: best.name, Reason: reason}
}

func runningGenymotion(ctx context.Context) (Device, bool) {
	out, err := exec.CommandContext(ctx, "pgrep", "-fl", "Genymotion|player --vm-name").Output()
	if err != nil {
		return Device{}, false
	}
	for _, line := range strings.Split(string(out), "\n") {
		if i := strings.Index(line, "--vm-name "); i >= 0 {
			name := strings.Fields(line[i+len("--vm-name "):])
			if len(name) > 0 {
				return Device{Name: name[0], ID: name[0], Reason: "booted now"}, true
			}
		}
	}
	return Device{}, false
}

// androidSDK resolves ANDROID_HOME, ANDROID_SDK_ROOT, then the default path.
func androidSDK() string {
	for _, key := range []string{"ANDROID_HOME", "ANDROID_SDK_ROOT"} {
		if v := os.Getenv(key); v != "" {
			return v
		}
	}
	p := filepath.Join(home(), "Library/Android/sdk")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return ""
}

func iniValue(path, key string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, key+"=") {
			return strings.TrimSpace(strings.TrimPrefix(line, key+"="))
		}
	}
	return ""
}

func run(ctx context.Context, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	return string(out), err
}

func home() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return "/"
	}
	return h
}

func shortAge(t time.Time) string {
	if t.IsZero() {
		return "unknown"
	}
	d := time.Since(t)
	switch {
	case d < time.Hour:
		return "moments ago"
	case d < 24*time.Hour:
		return itoa(int(d.Hours())) + "h ago"
	default:
		return itoa(int(d.Hours()/24)) + "d ago"
	}
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}
