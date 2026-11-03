package clean

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/fakihariefnoto/storaclaim/internal/config"
	"github.com/fakihariefnoto/storaclaim/internal/model"
)

func testConfig(t *testing.T) *config.Config {
	t.Helper()
	return &config.Config{Trash: config.Trash{Dir: filepath.Join(t.TempDir(), "trash"), RetentionDays: 14}}
}

func TestApplyMovesToTrashAndRestores(t *testing.T) {
	cfg := testConfig(t)
	root := t.TempDir()
	src := filepath.Join(root, "build")
	if err := os.MkdirAll(filepath.Join(src, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	payload := []byte("compiled artifact")
	if err := os.WriteFile(filepath.Join(src, "nested", "app.bin"), payload, 0o644); err != nil {
		t.Fatal(err)
	}

	tg := target(root, "build")
	tg.Size = int64(len(payload)) * 100 // fabricate a plausible size

	plan, err := BuildPlan([]*model.Target{tg}, cfg, false)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := plan.Apply(context.Background(), cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Freed() != tg.Size {
		t.Fatalf("freed = %d, want %d", manifest.Freed(), tg.Size)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatal("source still exists after clean")
	}
	if _, err := os.Stat(filepath.Join(cfg.Trash.Dir, plan.Session, "manifest.json")); err != nil {
		t.Fatalf("manifest missing: %v", err)
	}

	res, err := Restore(cfg, plan.Session)
	if err != nil {
		t.Fatal(err)
	}
	if res.Restored != 1 || res.Failed != 0 {
		t.Fatalf("restore result = %+v", res)
	}
	got, err := os.ReadFile(filepath.Join(src, "nested", "app.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(payload) {
		t.Fatalf("restored payload = %q", got)
	}
}

func TestApplyRefusesProtectedAndReportOnly(t *testing.T) {
	cfg := testConfig(t)
	root := t.TempDir()
	src := filepath.Join(root, "devices")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}

	protected := target(root, "devices")
	protected.Protected = true
	protected.ProtectReason = "booted now"

	plan, err := BuildPlan([]*model.Target{protected}, cfg, false)
	if err == nil {
		t.Fatal("expected ErrNothingSelected")
	}
	if len(plan.Targets) != 0 {
		t.Fatal("protected target entered the plan")
	}
	if _, statErr := os.Stat(src); statErr != nil {
		t.Fatal("protected directory was removed")
	}
}

func TestSessionsListsAfterApply(t *testing.T) {
	cfg := testConfig(t)
	root := t.TempDir()
	src := filepath.Join(root, "cache")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	tg := target(root, "cache")
	plan, _ := BuildPlan([]*model.Target{tg}, cfg, false)
	if _, err := plan.Apply(context.Background(), cfg, nil); err != nil {
		t.Fatal(err)
	}
	sessions, err := Sessions(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 || sessions[0].ID != plan.Session {
		t.Fatalf("sessions = %+v", sessions)
	}
	if sessions[0].Entries != 1 {
		t.Fatalf("entries = %d", sessions[0].Entries)
	}
}
