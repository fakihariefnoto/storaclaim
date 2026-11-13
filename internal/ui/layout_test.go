package ui

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/fakihariefnoto/storaclaim/internal/scan"
)

func scanPhaseSizeForTest() scan.Phase { return scan.PhaseSize }

// Every screen must fit the terminal: a frame taller than the window scrolls
// the terminal and takes the header with it, which is the bug this guards.
func TestViewsFitTerminal(t *testing.T) {
	sizes := []struct{ w, h int }{
		{120, 40}, {100, 30}, {80, 24}, {64, 20}, {50, 16},
	}
	for _, sz := range sizes {
		m := browseModel()
		m.width, m.height = sz.w, sz.h

		frames := map[string]string{"browse": m.View().Content}
		m.state = stateHelp
		frames["help"] = m.View().Content
		m.state = stateDetail
		frames["detail"] = m.View().Content
		m.state = stateScanning
		frames["scanning"] = m.View().Content
		m.state = stateResult
		frames["result"] = m.View().Content
		m.state = stateBrowse
		m.selected["a"] = true
		m.beginConfirm()
		frames["confirm"] = m.View().Content
		m.state = stateBrowse

		for name, frame := range frames {
			lines := strings.Split(strings.TrimRight(frame, "\n"), "\n")
			if len(lines) > sz.h {
				t.Errorf("%s at %dx%d: %d lines > %d", name, sz.w, sz.h, len(lines), sz.h)
			}
			for i, line := range lines {
				if w := lipgloss.Width(line); w > sz.w {
					t.Errorf("%s at %dx%d: line %d width %d > %d: %q", name, sz.w, sz.h, i, w, sz.w, line)
					break
				}
			}
		}
	}
}

// The dashboard must use the whole window, not a fixed slice of it.
func TestDashboardUsesWindowHeight(t *testing.T) {
	short := browseModel()
	short.width, short.height = 100, 20
	tall := browseModel()
	tall.width, tall.height = 100, 45

	rows := func(m *Model) int {
		return len(strings.Split(strings.TrimRight(m.fitScreen(m.browseView()), "\n"), "\n"))
	}
	if rows(short) != 20 || rows(tall) != 45 {
		t.Fatalf("dashboard height short=%d tall=%d, want 20 and 45", rows(short), rows(tall))
	}
}

func TestInspectorExplainsRiskAndEffect(t *testing.T) {
	m := browseModel()
	m.width, m.height = 120, 40
	content := m.inspectorContent(80)
	for _, want := range []string{"size", "where", "risk", "effect", "regenerable", "c claim"} {
		if !strings.Contains(content, want) {
			t.Errorf("inspector missing %q:\n%s", want, content)
		}
	}
}

func TestTargetRowsAlignTitleColumn(t *testing.T) {
	m := browseModel()
	m.width, m.height = 120, 40
	content := m.targetsContent(70, 20)
	lines := strings.Split(content, "\n")[1:]
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if lipgloss.Width(line) > 70 {
			t.Errorf("row wider than pane: %q", line)
		}
	}
}

func TestNarrowTerminalDoesNotPanic(t *testing.T) {
	m := browseModel()
	for _, w := range []int{20, 30, 40} {
		m.width, m.height = w, 12
		if out := m.View().Content; out == "" {
			t.Fatalf("empty frame at width %d", w)
		}
	}
}

func TestScanBoxCentered(t *testing.T) {
	m := newModel(nil, nil)
	m.width, m.height = 100, 30
	m.scan.total = 10
	frame := m.fitScreen(m.centered(m.scanBox()))
	lines := strings.Split(frame, "\n")
	if len(lines) != 30 {
		t.Fatalf("scan frame lines = %d", len(lines))
	}
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if strings.HasPrefix(line, "░") {
			t.Fatal("scan content is not centred")
		}
		break
	}
}

// The TUI must own the window: without AltScreen it renders inline and the
// previous shell history stays scrollable above it.
func TestAllViewsUseAltScreen(t *testing.T) {
	m := browseModel()
	m.width, m.height = 100, 30
	states := []state{stateBrowse, stateReady, stateScanning, stateDetail, stateHelp, stateResult, stateCleaning}
	m.cleaning = &cleanRun{}
	for _, st := range states {
		m.state = st
		if !m.View().AltScreen {
			t.Errorf("state %v does not use the alt screen", st)
		}
	}
	m.state = stateBrowse
	m.selected["a"] = true
	m.cfg.Trash.Dir = t.TempDir()
	m.beginConfirm()
	if !m.View().AltScreen {
		t.Error("confirm screen does not use the alt screen")
	}
}

func TestClaimWithoutSelectionUsesFocusedTarget(t *testing.T) {
	m := browseModel()
	m.selected = map[string]bool{}
	m.tgtIdx = 0
	m.beginConfirm()
	if m.plan == nil || len(m.plan.Targets) != 1 {
		t.Fatalf("claim did not pick the focused target: %+v", m.plan)
	}
	if !m.selected["a"] {
		t.Fatal("focused target was not selected for the plan")
	}
}

func TestDetailCClaimsTarget(t *testing.T) {
	m := browseModel()
	m.state = stateDetail
	m.tgtIdx = 0
	m.onKey(keyMsg("c"))
	if m.state != stateConfirm {
		t.Fatalf("state = %v, want confirm", m.state)
	}
	if len(m.plan.Targets) != 1 {
		t.Fatalf("plan targets = %d", len(m.plan.Targets))
	}
}

func TestTargetListShowsActionColumn(t *testing.T) {
	m := browseModel()
	content := ansi.Strip(m.targetsContent(80, 10))
	for _, want := range []string{"trash", "prune"} {
		if !strings.Contains(content, want) {
			t.Errorf("target list missing action %q:\n%s", want, content)
		}
	}
}

// The scan screen must say plainly what is happening; the old ASCII glyph was
// unreadable. It also has to show both phases and the current target.
func TestScanScreenExplainsPhases(t *testing.T) {
	m := newModel(nil, nil)
	m.width, m.height = 90, 26
	m.scan.phase = scanPhaseSizeForTest()
	m.scan.done, m.scan.total = 7, 20
	m.scan.label = "iPhone 17e Simulator"
	view := ansi.Strip(m.fitScreen(m.centered(m.scanBox())))
	for _, want := range []string{"SCANNING STORAGE", "finding reclaimable items", "measuring what it weighs", "7 / 20", "%", "iPhone 17e Simulator"} {
		if !strings.Contains(view, want) {
			t.Errorf("scan screen missing %q:\n%s", want, view)
		}
	}
}
