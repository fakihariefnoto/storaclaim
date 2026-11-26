package onboard

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fakihariefnoto/storaclaim/internal/config"
)

func TestWizardAcceptsSuggestion(t *testing.T) {
	home := t.TempDir()
	mk(t, filepath.Join(home, "Projects", "app", "go.mod"))
	mk(t, filepath.Join(home, "Projects", "web", "package.json"))
	cfgPath := filepath.Join(t.TempDir(), "config.yaml")

	var out bytes.Buffer
	w := &Wizard{
		In:   strings.NewReader("\n"),
		Out:  &out,
		Home: home,
		Path: cfgPath,
	}
	cfg, err := config.Default()
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Run(cfg); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(cfgPath); err != nil {
		t.Fatalf("config not written: %v", err)
	}
	loaded, err := config.LoadFrom(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Roots) == 0 {
		t.Fatal("saved config has no roots")
	}
	found := false
	for _, r := range loaded.Roots {
		if r == filepath.Join(home, "Projects") {
			found = true
		}
	}
	if !found {
		t.Fatalf("detected root missing from config: %v", loaded.Roots)
	}
	text := out.String()
	for _, want := range []string{"Languages and tools", "Suggested scan roots", "saved"} {
		if !strings.Contains(text, want) {
			t.Errorf("wizard output missing %q:\n%s", want, text)
		}
	}
}

func TestWizardEditRoots(t *testing.T) {
	home := t.TempDir()
	keep := filepath.Join(home, "Projects")
	if err := os.MkdirAll(keep, 0o755); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(t.TempDir(), "config.yaml")
	var out bytes.Buffer
	w := &Wizard{
		In:   strings.NewReader("e\n~/Projects\n"),
		Out:  &out,
		Home: home,
		Path: cfgPath,
	}
	cfg, _ := config.Default()
	if err := w.Run(cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := config.LoadFrom(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Roots) != 1 || loaded.Roots[0] != keep {
		t.Fatalf("roots = %v, want [%s]", loaded.Roots, keep)
	}
}

func TestWizardAssumeYes(t *testing.T) {
	home := t.TempDir()
	mk(t, filepath.Join(home, "Projects", "a", "go.mod"))
	cfgPath := filepath.Join(t.TempDir(), "config.yaml")
	w := &Wizard{Out: &bytes.Buffer{}, Home: home, Path: cfgPath, AssumeYes: true}
	cfg, _ := config.Default()
	if err := w.Run(cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(cfgPath); err != nil {
		t.Fatal(err)
	}
}

func TestParseRoots(t *testing.T) {
	home := t.TempDir()
	a := filepath.Join(home, "A")
	b := filepath.Join(home, "B")
	for _, d := range []string{a, b} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	got := parseRoots(home, "~/A, "+home+"/B, /does/not/exist")
	if len(got) != 2 {
		t.Fatalf("parseRoots = %v", got)
	}
	if !strings.Contains(strings.Join(got, ","), a) {
		t.Fatalf("~ not expanded: %v", got)
	}
}
