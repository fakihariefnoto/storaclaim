package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveToUsesTildeAndReloads(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home")
	}
	path := filepath.Join(t.TempDir(), "config.yaml")
	cfg, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Roots = []string{filepath.Join(home, "Projects"), "/opt/work"}
	if err := SaveTo(path, cfg, []string{"Go (2)"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "~/Projects") {
		t.Fatalf("home path not shortened:\n%s", text)
	}
	if !strings.Contains(text, "/opt/work") {
		t.Fatalf("outside path missing:\n%s", text)
	}
	if strings.Contains(text, "rules: {}") {
		t.Fatalf("empty rules block written:\n%s", text)
	}
	loaded, err := LoadFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Roots) != 2 {
		t.Fatalf("roots = %v", loaded.Roots)
	}
	if !strings.HasPrefix(loaded.Roots[0], home) {
		t.Fatalf("~ not expanded on load: %v", loaded.Roots)
	}
}
