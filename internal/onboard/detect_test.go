package onboard

import (
	"os"
	"path/filepath"
	"testing"
)

func mk(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDetectLanguagesAndRoots(t *testing.T) {
	home := t.TempDir()
	mk(t, filepath.Join(home, "Projects", "app-go", "go.mod"))
	mk(t, filepath.Join(home, "Projects", "app-flutter", "pubspec.yaml"))
	mk(t, filepath.Join(home, "Projects", "web", "package.json"))
	mk(t, filepath.Join(home, "Projects", "rn", "package.json"))
	if err := os.WriteFile(filepath.Join(home, "Projects", "rn", "package.json"),
		[]byte(`{"dependencies":{"react-native":"0.75.0"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	mk(t, filepath.Join(home, "Documents", "rust-app", "Cargo.toml"))
	mk(t, filepath.Join(home, "Documents", "ios-app", "Podfile"))
	mk(t, filepath.Join(home, "Documents", "android-app", "build.gradle"))
	mk(t, filepath.Join(home, "src", "py", "requirements.txt"))

	// Noise that must not count.
	mk(t, filepath.Join(home, "Library", "Caches", "x", "go.mod"))
	mk(t, filepath.Join(home, ".cache", "y", "package.json"))
	mk(t, filepath.Join(home, "Projects", "app-go", "go.mod"))

	d := Detect(home)
	got := map[string]int{}
	for _, l := range d.Languages {
		got[l.Key] = l.Projects
	}
	want := map[string]int{
		"go": 1, "flutter": 1, "node": 1, "reactnative": 1,
		"rust": 1, "ios": 1, "android": 1, "python": 1,
	}
	for key, n := range want {
		if got[key] != n {
			t.Errorf("%s = %d, want %d (all: %+v)", key, got[key], n, got)
		}
	}
	if got["go"] == 2 {
		t.Error("duplicate manifest was counted twice")
	}

	rootSet := map[string]bool{}
	for _, r := range d.Roots {
		rootSet[filepath.Base(r)] = true
	}
	for _, want := range []string{"Projects", "Documents", "src"} {
		if !rootSet[want] {
			t.Errorf("suggested roots missing %q: %v", want, d.Roots)
		}
	}
	for _, r := range d.Roots {
		if filepath.Base(r) == "Library" || filepath.Base(r) == ".cache" {
			t.Errorf("noise folder suggested: %s", r)
		}
	}
}

func TestDetectEmptyHome(t *testing.T) {
	d := Detect(t.TempDir())
	if len(d.Languages) != 0 {
		t.Fatalf("languages = %+v", d.Languages)
	}
	if len(d.Roots) == 0 {
		t.Fatal("expected a fallback root")
	}
}

func TestTilde(t *testing.T) {
	home := "/Users/example"
	cases := map[string]string{
		home:               "~",
		home + "/Projects": "~/Projects",
		"/Volumes/other":   "/Volumes/other",
		home + "/a b/c":    "~/a b/c",
	}
	for in, want := range cases {
		if got := Tilde(home, in); got != want {
			t.Errorf("Tilde(%q) = %q, want %q", in, got, want)
		}
	}
}
