package ui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/fakihariefnoto/storaclaim/internal/config"
	"github.com/fakihariefnoto/storaclaim/internal/model"
)

func testReport() *model.Report {
	return &model.Report{
		Schema:      1,
		GeneratedAt: time.Now(),
		Disk:        model.Disk{Total: 460 << 30, Used: 430 << 30, Free: 30 << 30},
		Totals:      model.Totals{Reclaimable: 21 << 30, Safe: 12 << 30, Review: 9 << 30},
		Categories: []model.CategoryTotal{
			{Category: model.CatApple, Size: 12 << 30, Safe: 6 << 30, Review: 6 << 30, Targets: 3, SafeCount: 2, ReviewCount: 1},
			{Category: model.CatAI, Size: 1 << 30, Safe: 0, Review: 1 << 30, Targets: 1, ReviewCount: 1},
		},
		Targets: []model.Target{
			{
				ID: "a", RuleID: "apple.xcode.previews", Category: model.CatApple, Platform: model.PlatIOS,
				Risk: model.RiskSafe, Action: model.ActionDelete, Path: "/tmp/previews",
				Size: 3 << 30, Title: "SwiftUI preview cache", Hint: "regenerated on demand", Files: 10,
			},
			{
				ID: "b", RuleID: "apple.sim.devices", Category: model.CatApple, Platform: model.PlatIOS,
				Risk: model.RiskSafe, Action: model.ActionPrune, Path: "/tmp/sim",
				Size: 5 << 30, Title: "Simulator iPhone", Protected: true, ProtectReason: "booted now",
			},
			{
				ID: "c", RuleID: "ai.opencode.delegated", Category: model.CatAI, Risk: model.RiskReview,
				Action: model.ActionDelegate, Path: "/tmp/opencode", Size: 1 << 30,
				Title: "OpenCode (managed by ocsa)", DelegatedTo: "ocsa", ReportOnly: true,
			},
		},
	}
}

func browseModel() *Model {
	m := newModel(&config.Config{}, nil)
	m.report = testReport()
	m.state = stateBrowse
	m.width, m.height = 120, 36
	m.catIdx = 0
	m.selectDefaultCategory()
	return m
}

func TestBrowseViewRenders(t *testing.T) {
	m := browseModel()
	out := ansi.Strip(m.View().Content)
	for _, want := range []string{"CATEGORIES", "apple", "SwiftUI preview cache"} {
		if !strings.Contains(out, want) {
			t.Errorf("view missing %q\n%s", want, out)
		}
	}
}

func TestProtectedTargetCannotBeSelected(t *testing.T) {
	m := browseModel()
	m.tgtIdx = 1 // the protected simulator
	m.toggle(m.currentTarget())
	if len(m.selected) != 0 {
		t.Fatal("protected target got selected")
	}
	if !strings.Contains(m.status, "protected") {
		t.Fatalf("status = %q", m.status)
	}
}

func TestDelegatedTargetCannotBeSelected(t *testing.T) {
	m := browseModel()
	m.catIdx = 1
	m.tgtIdx = 0
	m.toggle(m.currentTarget())
	if len(m.selected) != 0 {
		t.Fatal("delegated target got selected")
	}
	if !strings.Contains(m.status, "ocsa") {
		t.Fatalf("status = %q", m.status)
	}
}

func TestSelectAllSafeSkipsProtected(t *testing.T) {
	m := browseModel()
	m.selectAllSafe()
	if m.selected["b"] {
		t.Fatal("protected target selected by select-all-safe")
	}
	if !m.selected["a"] {
		t.Fatal("safe target not selected")
	}
}

func TestConfirmFlowRequiresWord(t *testing.T) {
	m := browseModel()
	m.selected["a"] = true
	cmd := m.beginConfirm()
	if cmd != nil {
		t.Fatal("beginConfirm should not run a command")
	}
	if m.state != stateConfirm {
		t.Fatalf("state = %v", m.state)
	}
	m.confirm = "nope"
	m.confirmKey("enter")
	m.confirm = ""
	if m.state == stateCleaning {
		t.Fatal("wrong confirmation word accepted")
	}
	for _, r := range "RECLAIM" {
		m.confirmKey(string(r))
	}
	if m.confirm != "RECLAIM" {
		t.Fatalf("confirm buffer = %q", m.confirm)
	}
}

func TestScanViewRenders(t *testing.T) {
	m := newModel(&config.Config{}, nil)
	m.width, m.height = 100, 30
	m.scan.total = 20
	m.scan.done = 5
	out := m.View().Content
	if !strings.Contains(out, "developer storage reclaimer") {
		t.Fatalf("logo missing:\n%s", out)
	}
}

func TestHelpOverlay(t *testing.T) {
	m := browseModel()
	m.state = stateHelp
	m.helpFrom = stateBrowse
	out := m.View().Content
	if !strings.Contains(out, "KEYS") {
		t.Fatalf("help missing:\n%s", out)
	}
	m.onKey(keyMsg("x"))
	if m.state != stateBrowse {
		t.Fatalf("help did not close, state = %v", m.state)
	}
}

// keyMsg builds a printable key press for the tests.
func keyMsg(s string) tea.KeyPressMsg {
	return tea.KeyPressMsg(tea.Key{Code: []rune(s)[0], Text: s})
}
