package rules

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/fakihariefnoto/storaclaim/internal/model"
)

func init() {
	register(funcRule{"flutter.build", "Flutter build trees", model.CatFlutter, detectFlutterBuild})
	register(funcRule{"flutter.dartTool", "Flutter .dart_tool", model.CatFlutter, detectDartTool})
	register(funcRule{"flutter.iosPods", "Flutter iOS Pods", model.CatFlutter, detectFlutterPods})
	register(funcRule{"flutter.iosEphemeral", "Flutter ephemeral", model.CatFlutter, detectFlutterEphemeral})
	register(funcRule{"flutter.androidGradleState", "Flutter Android Gradle state", model.CatFlutter, detectFlutterAndroidGradle})
	register(funcRule{"flutter.pubCache", "Dart pub cache", model.CatFlutter, detectPubCache})
}

func detectFlutterBuild(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	for _, p := range c.FindDirs(func(n string) bool { return n == "build" }, IsFlutterProject) {
		if c.Ignored(p) {
			continue
		}
		t := T("flutter.build", model.CatFlutter, model.PlatCross, model.RiskSafe, model.ActionDelete, p,
			filepath.Base(filepath.Dir(p))+" build tree", "Compiled artifacts; `flutter build` regenerates them", "flutter pub get && flutter build")
		out = append(out, t)
	}
	return out, nil
}

func detectDartTool(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	for _, p := range c.FindDirs(func(n string) bool { return n == ".dart_tool" }, IsFlutterProject) {
		out = append(out, T("flutter.dartTool", model.CatFlutter, model.PlatCross, model.RiskSafe, model.ActionDelete, p,
			filepath.Base(filepath.Dir(p))+" .dart_tool", "Dart package config and build cache", "flutter pub get"))
	}
	return out, nil
}

func detectFlutterPods(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	for _, p := range c.FindDirs(func(n string) bool { return n == "Pods" }, func(dir string) bool {
		parent := filepath.Dir(dir)
		return HasFile(parent, "Podfile.lock") || HasFile(parent, "Podfile")
	}) {
		out = append(out, T("flutter.iosPods", model.CatFlutter, model.PlatIOS, model.RiskSafe, model.ActionDelete, p,
			filepath.Base(filepath.Dir(filepath.Dir(p)))+" iOS Pods", "CocoaPods dependencies", "pod install"))
	}
	return out, nil
}

func detectFlutterEphemeral(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	for _, p := range c.FindDirs(func(n string) bool { return n == "ephemeral" }, func(dir string) bool {
		return strings.Contains(dir, string(filepath.Separator)+"Flutter"+string(filepath.Separator))
	}) {
		out = append(out, T("flutter.iosEphemeral", model.CatFlutter, model.PlatCross, model.RiskSafe, model.ActionDelete, p,
			"Flutter ephemeral build files", "Generated Flutter framework config", "flutter build"))
	}
	return out, nil
}

func detectFlutterAndroidGradle(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	for _, p := range c.FindDirs(func(n string) bool { return n == ".gradle" }, func(dir string) bool {
		return IsFlutterProject(dir) || HasFile(filepath.Dir(dir), "settings.gradle") || HasFile(filepath.Dir(dir), "settings.gradle.kts")
	}) {
		out = append(out, T("flutter.androidGradleState", model.CatFlutter, model.PlatAndroid, model.RiskSafe, model.ActionDelete, p,
			"Project Gradle state", "Per-project Gradle cache; rebuilt on next build", "flutter build apk"))
	}
	return out, nil
}

func detectPubCache(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	hosted := c.HomePath(".pub-cache", "hosted")
	if !Absent(hosted) {
		out = append(out, T("flutter.pubCache", model.CatFlutter, model.PlatCross, model.RiskReview, model.ActionDelete, hosted,
			"Pub package cache", "Downloaded Dart packages; re-downloaded on `flutter pub get`", "flutter pub get"))
	}
	out = c.Fixed(out, "flutter.dartServer", "Dart analysis server cache", model.CatFlutter, model.PlatNone, model.RiskSafe, model.ActionDelete,
		c.HomePath(".dartServer"), "Analysis server snapshots; regenerated on next analysis", "reopen the IDE")
	return out, nil
}

// ---- Go -----------------------------------------------------------------

func init() {
	register(funcRule{"go.modcache", "Go module cache", model.CatGo, detectGoMod})
	register(funcRule{"go.buildcache", "Go build cache", model.CatGo, detectGoBuild})
}

func detectGoMod(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	for _, p := range goEnvPaths("GOMODCACHE", c.HomePath("go", "pkg", "mod")) {
		if Absent(p) {
			continue
		}
		out = append(out, T("go.modcache", model.CatGo, model.PlatNone, model.RiskReview, model.ActionDelete, p,
			"Go module cache", "Downloaded modules; re-downloaded by the next build", "go mod download"))
	}
	return out, nil
}

func detectGoBuild(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	for _, p := range goEnvPaths("GOCACHE", c.HomePath("Library/Caches/go-build")) {
		if Absent(p) {
			continue
		}
		out = append(out, T("go.buildcache", model.CatGo, model.PlatNone, model.RiskSafe, model.ActionDelete, p,
			"Go build cache", "Compiled package cache; rebuilt on next build", "go build"))
	}
	return out, nil
}

func goEnvPaths(key, fallback string) []string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "go", "env", key).Output()
	if err == nil {
		if v := strings.TrimSpace(string(out)); v != "" {
			return []string{v}
		}
	}
	return []string{fallback}
}

// ---- Rust ---------------------------------------------------------------

func init() {
	register(funcRule{"rust.target", "Rust target directories", model.CatRust, detectRustTarget})
	register(funcRule{"rust.registry", "Cargo registry cache", model.CatRust, detectCargoRegistry})
	register(funcRule{"rust.git", "Cargo git checkouts", model.CatRust, detectCargoGit})
}

func detectRustTarget(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	for _, p := range c.FindDirs(func(n string) bool { return n == "target" }, IsCargoProject) {
		out = append(out, T("rust.target", model.CatRust, model.PlatNone, model.RiskSafe, model.ActionDelete, p,
			filepath.Base(filepath.Dir(p))+" target", "Compiled Rust artifacts; cargo rebuilds them", "cargo build"))
	}
	return out, nil
}

func detectCargoRegistry(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	for _, sub := range []string{"cache", "src"} {
		out = c.Fixed(out, "rust.registry", "Cargo registry "+sub, model.CatRust, model.PlatNone, model.RiskReview, model.ActionDelete,
			c.HomePath(".cargo", "registry", sub), "Crate sources; re-downloaded from crates.io", "cargo fetch")
	}
	return out, nil
}

func detectCargoGit(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	out = c.Fixed(out, "rust.git", "Cargo git checkouts", model.CatRust, model.PlatNone, model.RiskReview, model.ActionDelete,
		c.HomePath(".cargo", "git", "checkouts"), "Git dependencies; re-fetched by cargo", "cargo fetch")
	return out, nil
}

// ---- Python -------------------------------------------------------------

func init() {
	register(funcRule{"python.uvCache", "uv cache", model.CatPython, func(c *Ctx) ([]*model.Target, error) {
		var out []*model.Target
		out = c.Fixed(out, "python.uvCache", "uv package cache", model.CatPython, model.PlatNone, model.RiskReview, model.ActionDelete,
			c.HomePath(".cache", "uv"), "Downloaded wheels and builds; uv re-downloads", "uv sync")
		out = c.Fixed(out, "python.pipCache", "pip cache", model.CatPython, model.PlatNone, model.RiskReview, model.ActionDelete,
			c.HomePath("Library", "Caches", "pip"), "Downloaded wheels; pip re-downloads", "pip install")
		return out, nil
	}})
}
