package rules

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"2.1.314-darwin-arm64", "2.1.9-darwin-arm64", 1},
		{"26.1007.21434", "26.1021.22027", -1},
		{"1.6.18", "1.6.18", 0},
		{"27.0.1", "26.6", 1},
	}
	for _, c := range cases {
		got := compareVersions(c.a, c.b)
		if (got > 0) != (c.want > 0) || (got < 0) != (c.want < 0) {
			t.Errorf("compareVersions(%q,%q) = %d, want sign %d", c.a, c.b, got, c.want)
		}
	}
}

func TestFamilyOf(t *testing.T) {
	cases := map[string]string{
		"openai.chatgpt-26.917.62051-darwin-arm64": "openai.chatgpt",
		"anthropic.claude-code-2.1.314":            "anthropic.claude-code",
		"plain-extension-1.0.0":                    "plain-extension-1.0.0",
		"noversion":                                "noversion",
		"a.b-c":                                    "a.b-c",
	}
	for in, want := range cases {
		if got := familyOf(in); got != want {
			t.Errorf("familyOf(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPruneVersions(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"1.0.0", "1.2.0", "2.0.1"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	prune, kept := PruneVersions(root, 1)
	if len(prune) != 2 {
		t.Fatalf("prune = %v", prune)
	}
	if filepath.Base(kept) != "2.0.1" {
		t.Fatalf("kept = %s, want 2.0.1", kept)
	}
	for _, p := range prune {
		if filepath.Base(p) == "2.0.1" {
			t.Fatal("pruned the newest version")
		}
	}
}

func TestPruneVersionsDisabled(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "1.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if prune, _ := PruneVersions(root, 0); len(prune) != 0 {
		t.Fatalf("keep=0 must prune nothing, got %v", prune)
	}
}

func TestOlderThan(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "old")
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if OlderThan(p, 0) {
		t.Fatal("d=0 must never be older")
	}
	if !OlderThan(p, 1) {
		t.Fatal("1ns should have elapsed")
	}
}

func TestIsReactNativeProject(t *testing.T) {
	dir := t.TempDir()
	pkg := filepath.Join(dir, "package.json")
	if err := os.WriteFile(pkg, []byte(`{"dependencies":{"react-native":"0.75.0"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if !IsReactNativeProject(dir) {
		t.Fatal("react-native dependency not detected")
	}
	if IsFlutterProject(dir) {
		t.Fatal("wrongly detected as Flutter")
	}
}
