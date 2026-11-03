package clean

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/fakihariefnoto/storaclaim/internal/config"
	"github.com/fakihariefnoto/storaclaim/internal/model"
)

func target(root, base string) *model.Target {
	p := filepath.Join(root, base)
	return &model.Target{
		ID:       model.MakeID("test.rule", p),
		RuleID:   "test.rule",
		Path:     p,
		Resolved: p,
		Size:     1 << 20,
		Action:   model.ActionDelete,
		Risk:     model.RiskSafe,
		Guard: model.Guard{
			AllowedRoots: []string{root},
			MustMatch:    []string{base},
			NeverDelete:  []string{"/.git/"},
		},
	}
}

func TestValidateRejectsProtected(t *testing.T) {
	root := t.TempDir()
	tg := target(root, "build")
	tg.Protected = true
	tg.ProtectReason = "booted now"

	cfg := &config.Config{}
	plan, err := BuildPlan([]*model.Target{tg}, cfg, false)
	if err == nil {
		t.Fatal("expected nothing selected")
	}
	if len(plan.Skipped) != 1 || plan.Skipped[0].Reason != "protected: booted now" {
		t.Fatalf("unexpected skip: %+v", plan.Skipped)
	}
}

func TestValidateRejectsReportOnlyAndDelegated(t *testing.T) {
	root := t.TempDir()
	ro := target(root, "previews")
	ro.ReportOnly = true
	dl := target(root, "opencode")
	dl.Action = model.ActionDelegate
	dl.DelegatedTo = "ocsa"

	plan, _ := BuildPlan([]*model.Target{ro, dl}, &config.Config{}, false)
	if len(plan.Targets) != 0 {
		t.Fatalf("expected no targets, got %d", len(plan.Targets))
	}
	if len(plan.Skipped) != 2 {
		t.Fatalf("expected 2 skips, got %d", len(plan.Skipped))
	}
}

func TestValidateRejectsOutsideRoot(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	tg := target(root, "build")
	tg.Path = filepath.Join(outside, "build")
	tg.Resolved = tg.Path

	plan, _ := BuildPlan([]*model.Target{tg}, &config.Config{}, false)
	if len(plan.Targets) != 0 {
		t.Fatal("outside root must be rejected")
	}
	if plan.Skipped[0].Reason != "outside allowed roots" {
		t.Fatalf("reason = %q", plan.Skipped[0].Reason)
	}
}

func TestValidateRejectsRootItself(t *testing.T) {
	root := t.TempDir()
	tg := target(root, filepath.Base(root))
	tg.Path = root
	tg.Resolved = root
	tg.Guard.MustMatch = []string{filepath.Base(root)}

	plan, _ := BuildPlan([]*model.Target{tg}, &config.Config{}, false)
	if len(plan.Targets) != 0 {
		t.Fatal("root itself must be rejected")
	}
}

func TestValidateRejectsBaseMismatch(t *testing.T) {
	root := t.TempDir()
	tg := target(root, "build")
	tg.Guard.MustMatch = []string{"node_modules"}

	plan, _ := BuildPlan([]*model.Target{tg}, &config.Config{}, false)
	if len(plan.Targets) != 0 {
		t.Fatal("base mismatch must be rejected")
	}
}

func TestValidateRejectsGitSegment(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".git", "objects")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	tg := target(root, ".git")
	tg.Path = dir
	tg.Resolved = dir
	tg.Guard.MustMatch = []string{"objects"}

	plan, _ := BuildPlan([]*model.Target{tg}, &config.Config{}, false)
	if len(plan.Targets) != 0 {
		t.Fatal(".git content must be rejected")
	}
}

func TestValidateAcceptsNormalTarget(t *testing.T) {
	root := t.TempDir()
	tg := target(root, "build")

	plan, err := BuildPlan([]*model.Target{tg}, &config.Config{}, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(plan.Targets) != 1 || plan.Total != tg.Size {
		t.Fatalf("plan = %+v", plan)
	}
}

func TestValidateRejectsFilesystemRoot(t *testing.T) {
	tg := &model.Target{
		Path:     "/",
		Resolved: "/",
		Size:     1,
		Action:   model.ActionDelete,
		Risk:     model.RiskSafe,
	}
	plan, _ := BuildPlan([]*model.Target{tg}, &config.Config{}, false)
	if len(plan.Targets) != 0 {
		t.Fatal("filesystem root must be rejected")
	}
}
