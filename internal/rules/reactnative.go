package rules

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/fakihariefnoto/storaclaim/internal/model"
)

func init() {
	register(funcRule{"rn.iosPods", "React Native iOS Pods", model.CatReactNative, detectRNPods})
	register(funcRule{"rn.iosBuild", "React Native iOS build", model.CatReactNative, detectRNIOSBuild})
	register(funcRule{"rn.androidBuild", "React Native Android build", model.CatReactNative, detectRNAndroidBuild})
	register(funcRule{"rn.metroCache", "Metro bundler cache", model.CatReactNative, detectMetro})
	register(funcRule{"rn.expoCache", "Expo CLI cache", model.CatReactNative, detectExpoCache})
	register(funcRule{"rn.expoProject", "Expo project state", model.CatReactNative, detectExpoProject})
	register(funcRule{"rn.watchman", "Watchman state", model.CatReactNative, detectWatchman})
}

func isRNProjectDir(dir string) bool { return IsReactNativeProject(dir) }

func detectRNPods(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	for _, p := range c.FindDirs(func(n string) bool { return n == "Pods" }, func(dir string) bool {
		return HasFile(filepath.Dir(dir), "Podfile.lock") && isRNProjectDir(dir)
	}) {
		out = append(out, T("rn.iosPods", model.CatReactNative, model.PlatIOS, model.RiskSafe, model.ActionDelete, p,
			filepath.Base(filepath.Dir(filepath.Dir(p)))+" iOS Pods", "CocoaPods dependencies for React Native", "cd ios && pod install"))
	}
	return out, nil
}

func detectRNIOSBuild(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	for _, p := range c.FindDirs(func(n string) bool { return n == "build" }, func(dir string) bool {
		return filepath.Base(filepath.Dir(dir)) == "ios" && isRNProjectDir(dir)
	}) {
		out = append(out, T("rn.iosBuild", model.CatReactNative, model.PlatIOS, model.RiskSafe, model.ActionDelete, p,
			filepath.Base(filepath.Dir(filepath.Dir(p)))+" iOS build", "Xcode build output for the RN app", "npx react-native run-ios"))
	}
	return out, nil
}

func detectRNAndroidBuild(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	for _, p := range c.FindDirs(func(n string) bool { return n == "build" || n == ".cxx" || n == ".externalNativeBuild" }, func(dir string) bool {
		parent := filepath.Dir(dir)
		return (filepath.Base(parent) == "android" || filepath.Base(filepath.Dir(parent)) == "android") && isRNProjectDir(dir)
	}) {
		out = append(out, T("rn.androidBuild", model.CatReactNative, model.PlatAndroid, model.RiskSafe, model.ActionDelete, p,
			filepath.Base(filepath.Dir(filepath.Dir(p)))+" Android "+filepath.Base(p), "Gradle/native build output", "cd android && ./gradlew assembleDebug"))
	}
	return out, nil
}

func detectMetro(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	tmp := os.TempDir()
	entries, err := os.ReadDir(tmp)
	if err == nil {
		for _, e := range entries {
			name := e.Name()
			if !(strings.HasPrefix(name, "metro-") || strings.HasPrefix(name, "react-") || strings.HasPrefix(name, "haste-map-")) {
				continue
			}
			p := filepath.Join(tmp, name)
			out = append(out, T("rn.metroCache", model.CatReactNative, model.PlatCross, model.RiskSafe, model.ActionDelete, p,
				"Metro cache "+short(name, 24), "Bundler cache; rebuilt on next start", "npx react-native start"))
		}
	}
	for _, p := range c.FindDirs(func(n string) bool { return n == ".cache" }, func(dir string) bool {
		return isRNProjectDir(dir) && HasFile(filepath.Join(dir, "node_modules"), ".cache")
	}) {
		out = append(out, T("rn.metroCache", model.CatReactNative, model.PlatCross, model.RiskSafe, model.ActionDelete, p,
			"node_modules/.cache", "Bundler cache inside node_modules", "npm start"))
	}
	return out, nil
}

func detectExpoCache(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	out = c.Fixed(out, "rn.expoCache", "Expo CLI versions", model.CatReactNative, model.PlatCross, model.RiskSafe, model.ActionPrune,
		c.HomePath(".expo", "versions"), "Versioned Expo CLI copies; re-downloaded on demand", "npx expo start")
	out = c.Fixed(out, "rn.expoCache", "Expo cache", model.CatReactNative, model.PlatCross, model.RiskSafe, model.ActionDelete,
		c.HomePath("Library", "Caches", "Expo"), "Expo CLI cache", "npx expo start")
	return out, nil
}

func detectExpoProject(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	for _, p := range c.FindDirs(func(n string) bool { return n == ".expo" }, isRNProjectDir) {
		out = append(out, T("rn.expoProject", model.CatReactNative, model.PlatCross, model.RiskSafe, model.ActionDelete, p,
			filepath.Base(filepath.Dir(p))+" .expo", "Expo dev-server state for this project", "npx expo start"))
	}
	return out, nil
}

func detectWatchman(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	out = c.Fixed(out, "rn.watchman", "Watchman state", model.CatReactNative, model.PlatCross, model.RiskSafe, model.ActionDelete,
		c.HomePath(".watchman"), "File-watch state database", "watchman watch-del-all")
	return out, nil
}
