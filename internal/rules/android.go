package rules

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/fakihariefnoto/storaclaim/internal/model"
)

func init() {
	register(funcRule{"android.gradle", "Gradle caches", model.CatAndroid, detectGradle})
	register(funcRule{"android.sdk", "Android SDK components", model.CatAndroid, detectAndroidSDK})
	register(funcRule{"android.avd", "Android AVDs", model.CatAndroid, detectAVDs})
	register(funcRule{"android.genymotion", "Genymotion images", model.CatAndroid, detectGenymotion})
}

func detectGradle(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	base := c.HomePath(".gradle")
	out = c.Fixed(out, "android.gradle", "Gradle dependency cache", model.CatAndroid, model.PlatAndroid, model.RiskReview, model.ActionDelete,
		filepath.Join(base, "caches"), "Downloaded dependencies; Gradle re-downloads", "./gradlew build")
	out = c.Fixed(out, "android.gradle", "Gradle daemon logs", model.CatAndroid, model.PlatAndroid, model.RiskSafe, model.ActionDelete,
		filepath.Join(base, "daemon"), "Daemon logs and registry", "./gradlew --stop")
	// Wrapper distributions: keep the newest.
	if prune, kept := PruneVersions(filepath.Join(base, "wrapper", "dists"), 1); len(prune) > 0 {
		for _, p := range prune {
			t := T("android.gradle", model.CatAndroid, model.PlatAndroid, model.RiskReview, model.ActionPrune, p,
				"Gradle wrapper "+filepath.Base(p), "Older Gradle distribution; the wrapper re-downloads it if needed", "./gradlew")
			t.Kept = kept
			out = append(out, t)
		}
	}
	// Per-project Gradle state.
	for _, p := range c.FindDirs(func(n string) bool { return n == ".gradle" }, func(dir string) bool {
		parent := filepath.Dir(dir)
		return HasFile(parent, "settings.gradle") || HasFile(parent, "settings.gradle.kts") || IsFlutterProject(dir)
	}) {
		out = append(out, T("android.gradle", model.CatAndroid, model.PlatAndroid, model.RiskSafe, model.ActionDelete, p,
			filepath.Base(filepath.Dir(p))+" Gradle state", "Per-project Gradle cache", "./gradlew build"))
	}
	return out, nil
}

func detectAndroidSDK(c *Ctx) ([]*model.Target, error) {
	sdk := androidSDKPath(c)
	if sdk == "" {
		return nil, nil
	}
	var out []*model.Target
	addPruned := func(sub string, keep int, title, hint string) {
		if prune, kept := PruneVersions(filepath.Join(sdk, sub), keep); len(prune) > 0 {
			for _, p := range prune {
				t := T("android.sdk", model.CatAndroid, model.PlatAndroid, model.RiskReview, model.ActionPrune, p,
					title+" "+filepath.Base(p), hint, "sdkmanager")
				t.Kept = kept
				out = append(out, t)
			}
		}
	}
	addPruned("ndk", c.Cfg.Platforms.KeepNDK, "NDK",
		"Unused NDK version; keep only the one your projects declare")
	addPruned("platforms", c.Cfg.Platforms.KeepPlatforms, "Android platform",
		"Older SDK platform; re-downloadable")
	addPruned("build-tools", c.Cfg.Platforms.KeepBuildTools, "Build tools",
		"Older build-tools; re-downloadable")
	addPruned("cmake", 1, "CMake",
		"Unused CMake version bundled with the SDK")
	if src := filepath.Join(sdk, "sources"); !Absent(src) {
		out = append(out, T("android.sdk", model.CatAndroid, model.PlatAndroid, model.RiskSafe, model.ActionDelete, src,
			"SDK sources", "Android source jars for the IDE; not used to build", "sdkmanager \"sources;android-XX\""))
	}
	return out, nil
}

func detectAVDs(c *Ctx) ([]*model.Target, error) {
	root := c.HomePath(".android", "avd")
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, nil //nolint:nilerr // rule discovery is best-effort
	}
	var out []*model.Target
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".avd") || !e.IsDir() {
			continue
		}
		avd := strings.TrimSuffix(name, ".avd")
		dir := filepath.Join(root, name)
		protected, reason := c.Keep.IsProtectedAVD(avd)
		if snap := filepath.Join(dir, "snapshots"); !Absent(snap) {
			t := T("android.avd", model.CatAndroid, model.PlatAndroid, model.RiskSafe, model.ActionDelete, snap,
				avd+" boot snapshots", "Saved emulator snapshots; the AVD boots cold without them", "emulator -avd "+avd)
			if protected {
				t.Protected, t.ProtectReason = true, reason
			}
			out = append(out, t)
		}
		if img := filepath.Join(dir, "userdata-qemu.img"); !Absent(img) {
			t := T("android.avd", model.CatAndroid, model.PlatAndroid, model.RiskDanger, model.ActionDelete, img,
				avd+" user data", "Installed apps and emulator user state", "wipe data from the AVD manager")
			if protected {
				t.Protected, t.ProtectReason = true, reason
			}
			out = append(out, t)
		}
		// Orphan AVD dirs with no matching .ini are abandoned.
		if !HasFile(root, avd+".ini") {
			out = append(out, T("android.avd", model.CatAndroid, model.PlatAndroid, model.RiskSafe, model.ActionDelete, dir,
				avd+" (orphaned)", "No matching .ini: this AVD cannot be booted anyway", "recreate in the AVD manager"))
		}
	}
	return out, nil
}

func detectGenymotion(c *Ctx) ([]*model.Target, error) {
	base := c.HomePath(".Genymobile", "Genymotion")
	if Absent(base) {
		return nil, nil
	}
	var out []*model.Target
	deployed := filepath.Join(base, "deployed")
	entries, err := os.ReadDir(deployed)
	if err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			name := e.Name()
			protected, reason := c.Keep.IsProtectedGenymotion(name)
			t := T("android.genymotion", model.CatAndroid, model.PlatAndroid, model.RiskDanger, model.ActionDelete,
				filepath.Join(deployed, name), "Genymotion device "+name,
				"Deployed VM image with installed apps; re-downloading the device is required", "re-download in Genymotion")
			if protected {
				t.Protected, t.ProtectReason = true, reason
			}
			out = append(out, t)
		}
	}
	// Shared images and OVAs are only offered when no device depends on them.
	for _, sub := range []string{"system-images", "ova"} {
		p := filepath.Join(base, sub)
		if Absent(p) {
			continue
		}
		t := T("android.genymotion", model.CatAndroid, model.PlatAndroid, model.RiskReview, model.ActionPrune, p,
			"Genymotion "+sub, "Shared device images; re-downloaded when a device is created", "re-download in Genymotion")
		if c.Keep.Genymotion.ID != "" {
			t.Protected = true
			t.ProtectReason = "used by " + c.Keep.Genymotion.Name
		}
		out = append(out, t)
	}
	if cache := filepath.Join(base, "cache"); !Absent(cache) {
		out = append(out, T("android.genymotion", model.CatAndroid, model.PlatAndroid, model.RiskSafe, model.ActionDelete, cache,
			"Genymotion cache", "Download cache", "none"))
	}
	return out, nil
}

func androidSDKPath(c *Ctx) string {
	for _, key := range []string{"ANDROID_HOME", "ANDROID_SDK_ROOT"} {
		if v := os.Getenv(key); v != "" {
			return v
		}
	}
	p := c.HomePath("Library", "Android", "sdk")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return ""
}
