package rules

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/fakihariefnoto/storaclaim/internal/model"
)

func init() {
	register(funcRule{"apple.xcode.deviceSupport", "Xcode iOS DeviceSupport", model.CatApple, detectDeviceSupport})
	register(funcRule{"apple.sim.devices", "iOS Simulators", model.CatApple, detectSimulators})
	register(funcRule{"apple.sim.runtimes", "iOS Simulator runtimes", model.CatApple, detectSimRuntimes})
	register(funcRule{"apple.xcode.previews", "Xcode SwiftUI previews", model.CatApple, detectPreviews})
	register(funcRule{"apple.xcode.derivedData", "Xcode DerivedData", model.CatApple, detectDerivedData})
	register(funcRule{"apple.xcode.archives", "Xcode Archives", model.CatApple, detectArchives})
	register(funcRule{"apple.xcode.caches", "Xcode caches", model.CatApple, detectXcodeCaches})
	register(funcRule{"apple.spm.cache", "Swift package caches", model.CatApple, detectSPM})
	register(funcRule{"apple.xcode.userData", "Xcode misc caches", model.CatApple, detectUserDataMisc})
}

func detectDeviceSupport(c *Ctx) ([]*model.Target, error) {
	dir := c.HomePath("Library/Developer/Xcode/iOS DeviceSupport")
	all := VersionDirs(dir)
	var out []*model.Target
	for i, p := range all {
		risk := model.RiskSafe
		hint := "Symbols for an older iOS version; re-downloads when a device on it connects"
		if i == 0 {
			risk = model.RiskReview
			hint = "Newest iOS symbols — keep unless you no longer debug a physical device"
		}
		t := T("apple.xcode.deviceSupport", model.CatApple, model.PlatIOS, risk, model.ActionPrune, p,
			filepath.Base(p)+" device symbols", hint, "auto-downloads on next device attach")
		out = append(out, t)
	}
	return out, nil
}

func detectSimulators(c *Ctx) ([]*model.Target, error) {
	root := c.HomePath("Library/Developer/CoreSimulator/Devices")
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, nil //nolint:nilerr // rule discovery is best-effort
	}
	var out []*model.Target
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		p := filepath.Join(root, e.Name())
		name := simName(p)
		title := "Simulator " + name
		if name == "" {
			title = "Simulator " + e.Name()[:8]
		}
		t := T("apple.sim.devices", model.CatApple, model.PlatIOS, model.RiskSafe, model.ActionPrune, p,
			title, "Device data and installed apps; the simulator itself can be recreated", "xcrun simctl create ... (or erase instead of delete)")
		if ok, reason := c.Keep.IsProtectedIOS(e.Name()); ok {
			t.Protected = true
			t.ProtectReason = reason
		}
		out = append(out, t)
	}
	return out, nil
}

func detectSimRuntimes(c *Ctx) ([]*model.Target, error) {
	const root = "/Library/Developer/CoreSimulator/Volumes"
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, nil //nolint:nilerr // rule discovery is best-effort
	}
	var out []*model.Target
	for _, e := range entries {
		p := filepath.Join(root, e.Name())
		t := T("apple.sim.runtimes", model.CatApple, model.PlatIOS, model.RiskReview, model.ActionPrune, p,
			"Simulator runtime "+e.Name(), "System image for an iOS version; re-download with xcodebuild -downloadPlatform",
			"xcodebuild -downloadPlatform iOS")
		t.ReportOnly = true
		t.Hint = "Re-downloadable, but lives under /Library and needs sudo: report-only"
		if ok, reason := c.Keep.IsProtectedRuntime(p); ok {
			t.Protected = true
			t.ProtectReason = reason
		}
		out = append(out, t)
	}
	return out, nil
}

func detectPreviews(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	p := c.HomePath("Library/Developer/Xcode/UserData/Previews")
	out = c.Fixed(out, "apple.xcode.previews", "SwiftUI preview cache", model.CatApple, model.PlatIOS,
		model.RiskSafe, model.ActionDelete, p, "SwiftUI preview builds; Xcode regenerates on demand", "open Xcode and preview again")
	return out, nil
}

func detectDerivedData(c *Ctx) ([]*model.Target, error) {
	root := c.HomePath("Library/Developer/Xcode/DerivedData")
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, nil //nolint:nilerr // rule discovery is best-effort
	}
	var out []*model.Target
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		p := filepath.Join(root, e.Name())
		out = append(out, T("apple.xcode.derivedData", model.CatApple, model.PlatIOS, model.RiskSafe, model.ActionDelete, p,
			"DerivedData "+short(e.Name(), 40), "Build products and indexes; Xcode rebuilds them", "rebuild in Xcode"))
	}
	return out, nil
}

func detectArchives(c *Ctx) ([]*model.Target, error) {
	root := c.HomePath("Library/Developer/Xcode/Archives")
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, nil //nolint:nilerr // rule discovery is best-effort
	}
	maxAge := AgeDays("90d")
	if rc, ok := c.Cfg.Rules["apple.xcode.archives"]; ok {
		if d := AgeDays(rc.MaxAge); d > 0 {
			maxAge = d
		}
	}
	var out []*model.Target
	for _, e := range entries {
		if !e.IsDir() || !OlderThan(filepath.Join(root, e.Name()), maxAge) {
			continue
		}
		p := filepath.Join(root, e.Name())
		out = append(out, T("apple.xcode.archives", model.CatApple, model.PlatIOS, model.RiskDanger, model.ActionDelete, p,
			"Archive "+e.Name(), "Needed to re-submit a shipped build; only removed if you are sure", "archive again from Xcode"))
	}
	return out, nil
}

func detectXcodeCaches(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	out = c.Fixed(out, "apple.xcode.caches", "Xcode module cache", model.CatApple, model.PlatIOS, model.RiskSafe, model.ActionDelete,
		c.HomePath("Library/Caches/com.apple.dt.Xcode"), "Index and module cache; rebuilt on next build", "rebuild")
	out = c.Fixed(out, "apple.spm.cache", "SwiftPM cache", model.CatApple, model.PlatIOS, model.RiskReview, model.ActionDelete,
		c.HomePath("Library/Caches/org.swift.swiftpm"), "Resolved package checkouts; re-resolves from network", "swift package resolve")
	return out, nil
}

func detectSPM(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	for _, p := range c.FindDirs(func(n string) bool { return n == ".build" },
		func(dir string) bool {
			return HasFile(dir, "Package.swift") || RequiresNearby(dir, []string{"Package.swift"}, 2)
		}) {
		out = append(out, T("apple.spm.cache", model.CatApple, model.PlatIOS, model.RiskSafe, model.ActionDelete, p,
			"SwiftPM build "+filepath.Base(filepath.Dir(p)), "Compiled package products", "swift build"))
	}
	return out, nil
}

func detectUserDataMisc(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	base := c.HomePath("Library/Developer/Xcode/UserData")
	for _, name := range []string{"IB Support", "Documentation Cache"} {
		out = c.Fixed(out, "apple.xcode.userData", name, model.CatApple, model.PlatIOS, model.RiskSafe, model.ActionDelete,
			filepath.Join(base, name), "Interface Builder and docs cache; regenerated by Xcode", "reopen Xcode")
	}
	return out, nil
}

// simName extracts the human name from a simulator's device.plist without a
// plist dependency: the UI needs a label, not a parser.
func simName(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, "device.plist"))
	if err != nil {
		return ""
	}
	s := string(data)
	i := strings.Index(s, "<key>name</key>")
	if i < 0 {
		return ""
	}
	rest := s[i:]
	start := strings.Index(rest, "<string>")
	end := strings.Index(rest, "</string>")
	if start < 0 || end < 0 || end < start {
		return ""
	}
	return rest[start+len("<string>") : end]
}

func short(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}
