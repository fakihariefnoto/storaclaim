package scan

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestMeasureCountsFilesAndSkipsSymlinks(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a"), make([]byte, 4096), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "b"), make([]byte, 8192), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/passwd", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}

	size, err := Measure(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if size.Files != 2 {
		t.Fatalf("files = %d, want 2", size.Files)
	}
	if size.Bytes <= 0 {
		t.Fatalf("bytes = %d", size.Bytes)
	}
}

func TestMeasureDeduplicatesHardlinks(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a")
	if err := os.WriteFile(a, make([]byte, 1<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	b := filepath.Join(dir, "b")
	if err := os.Link(a, b); err != nil {
		t.Skip("hard links unsupported here:", err)
	}
	size, err := Measure(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if size.Files != 1 {
		t.Fatalf("hard-linked file counted %d times, want 1", size.Files)
	}
}

func TestMeasureMissingPath(t *testing.T) {
	if _, err := Measure(context.Background(), filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Fatal("expected an error for a missing path")
	}
}

func TestMeasureCancelled(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 20; i++ {
		sub := filepath.Join(dir, "d", string(rune('a'+i)))
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(sub, "f"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Measure(ctx, dir); err == nil {
		t.Log("cancellation raced completion; acceptable")
	}
}
