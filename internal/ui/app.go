// Package ui is the interactive TUI.
package ui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/fakihariefnoto/storaclaim/internal/clean"
	"github.com/fakihariefnoto/storaclaim/internal/config"
	"github.com/fakihariefnoto/storaclaim/internal/model"
	"github.com/fakihariefnoto/storaclaim/internal/render"
	"github.com/fakihariefnoto/storaclaim/internal/scan"
)

type state int

const (
	stateScanning state = iota
	stateReady
	stateBrowse
	stateDetail
	stateConfirm
	stateCleaning
	stateResult
	stateHelp
)

type focus int

const (
	focusCats focus = iota
	focusTargets
)

// Options configures the TUI.
type Options struct {
	Config *config.Config
	Roots  []string
}

// Run starts the TUI and blocks until the user quits.
func Run(opts Options) (int, error) {
	cfg := opts.Config
	if cfg == nil {
		var err error
		cfg, err = config.Load()
		if err != nil {
			return 1, err
		}
	}
	m := newModel(cfg, opts.Roots)
	p := tea.NewProgram(m)
	if _, err := p.Run(); err != nil {
		return 1, err
	}
	return 0, nil
}

// scanRun is a background scan with a snapshot for the view.
type scanRun struct {
	mu       sync.Mutex
	phase    scan.Phase
	done     int
	total    int
	label    string
	report   *model.Report
	err      error
	finished bool
}

func (r *scanRun) update(e scan.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.phase = e.Phase
	r.done = e.Done
	r.total = e.Total
	if e.Message != "" {
		r.label = e.Message
	}
	if e.Target != nil {
		r.label = e.Target.Title
	}
}

func (r *scanRun) finish(rep *model.Report, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.report, r.err, r.finished = rep, err, true
}

func (r *scanRun) snapshot() (phase scan.Phase, done, total int, label string, rep *model.Report, err error, finished bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.phase, r.done, r.total, r.label, r.report, r.err, r.finished
}

// cleanRun is a background clean with per-target progress.
type cleanRun struct {
	mu       sync.Mutex
	index    int
	total    int
	rows     []cleanRow
	manifest *model.Manifest
	err      error
	finished bool
}

type cleanRow struct {
	size    int64
	path    string
	outcome string
	err     string
}

func (r *cleanRun) add(e clean.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	status := e.Outcome
	msg := ""
	if e.Err != nil {
		status = "failed"
		msg = e.Err.Error()
	}
	r.index = e.Index
	r.total = e.Total
	r.rows = append(r.rows, cleanRow{size: e.Target.Size, path: e.Target.Path, outcome: status, err: msg})
}

func (r *cleanRun) finish(m *model.Manifest, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.manifest, r.err, r.finished = m, err, true
}

func (r *cleanRun) snapshot() (index, total int, rows []cleanRow, m *model.Manifest, err error, finished bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := make([]cleanRow, len(r.rows))
	copy(cp, r.rows)
	return r.index, r.total, cp, r.manifest, r.err, r.finished
}

// Model is the root bubbletea model.
type Model struct {
	cfg    *config.Config
	roots  []string
	state  state
	width  int
	height int

	scan   *scanRun
	report *model.Report
	err    error

	catIdx   int
	tgtIdx   int
	focus    focus
	selected map[string]bool
	confirm  string
	status   string

	plan     *clean.Plan
	cleaning *cleanRun
	manifest *model.Manifest

	spinner     int
	scanStarted time.Time
	helpFrom    state
}

type tickMsg time.Time
type scanDoneMsg struct{}

func newModel(cfg *config.Config, roots []string) *Model {
	m := &Model{
		cfg:      cfg,
		roots:    roots,
		state:    stateScanning,
		selected: map[string]bool{},
		width:    110,
		height:   32,
	}
	m.scan = &scanRun{}
	return m
}

func (m *Model) startScan() tea.Cmd {
	m.scan = &scanRun{}
	m.scanStarted = time.Now()
	ctx := context.Background()
	s := scan.New(scan.Options{Config: m.cfg, Roots: m.roots})
	runner := m.scan
	go func() {
		rep, err := s.Run(ctx, runner.update)
		runner.finish(rep, err)
	}()
	return tea.Tick(80*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) })
}

// Init starts the first scan.
func (m *Model) Init() tea.Cmd { return m.startScan() }

// Update is the bubbletea message loop.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case tickMsg:
		cmd := m.onTick()
		return m, cmd
	case scanDoneMsg:
		m.state = stateScanning
		cmd := m.startScan()
		return m, cmd
	case tea.KeyPressMsg:
		cmd := m.onKey(msg)
		return m, cmd
	}
	return m, nil
}

func (m *Model) onTick() tea.Cmd {
	switch m.state {
	case stateScanning:
		_, _, _, _, rep, err, finished := m.scan.snapshot()
		m.spinner++
		if finished {
			if err != nil {
				m.err = err
				m.state = stateBrowse
				return nil
			}
			m.report = rep
			m.state = stateReady
			m.catIdx, m.tgtIdx, m.focus = 0, 0, focusTargets
			m.selectDefaultCategory()
			return nil
		}
		return tea.Tick(80*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) })
	case stateCleaning:
		_, _, _, man, err, finished := m.cleaning.snapshot()
		m.spinner++
		if finished {
			m.manifest = man
			if err != nil {
				m.err = err
			}
			m.state = stateResult
			m.selected = map[string]bool{}
			return nil
		}
		return tea.Tick(80*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) })
	default:
		return nil
	}
}

// selectDefaultCategory opens the category with the most reclaimable bytes.
func (m *Model) selectDefaultCategory() {
	if m.report == nil {
		return
	}
	best, bestSize := 0, int64(-1)
	for i, c := range m.report.Categories {
		if c.Safe+c.Review > bestSize {
			best, bestSize = i, c.Safe+c.Review
		}
	}
	m.catIdx = best
}

func (m *Model) currentCategory() (model.CategoryTotal, bool) {
	if m.report == nil || m.catIdx < 0 || m.catIdx >= len(m.report.Categories) {
		return model.CategoryTotal{}, false
	}
	return m.report.Categories[m.catIdx], true
}

func (m *Model) visibleTargets() []*model.Target {
	cat, ok := m.currentCategory()
	if !ok {
		return nil
	}
	var out []*model.Target
	for i := range m.report.Targets {
		if m.report.Targets[i].Category == cat.Category {
			out = append(out, &m.report.Targets[i])
		}
	}
	return out
}

func (m *Model) currentTarget() *model.Target {
	list := m.visibleTargets()
	if m.tgtIdx < 0 || m.tgtIdx >= len(list) {
		return nil
	}
	return list[m.tgtIdx]
}

func (m *Model) selectedTargets() []*model.Target {
	if m.report == nil {
		return nil
	}
	var out []*model.Target
	for i := range m.report.Targets {
		t := &m.report.Targets[i]
		if m.selected[t.ID] {
			out = append(out, t)
		}
	}
	return out
}

func (m *Model) selectedBytes() int64 {
	var n int64
	for _, t := range m.selectedTargets() {
		n += t.Size
	}
	return n
}

func (m *Model) selectable(t *model.Target) bool {
	return t != nil && !t.Protected && !t.ReportOnly && t.Action != model.ActionDelegate && t.Size > 0
}

func (m *Model) toggle(t *model.Target) {
	switch {
	case t == nil:
		return
	case t.Protected:
		m.status = "protected: " + t.ProtectReason + " — kept out of every selection"
	case t.ReportOnly || t.Action == model.ActionDelegate:
		m.status = "owned by " + orDefault(t.DelegatedTo, "another tool") + " — press o to open it"
	case m.selected[t.ID]:
		delete(m.selected, t.ID)
	default:
		m.selected[t.ID] = true
	}
}

func orDefault(v, d string) string {
	if v != "" {
		return v
	}
	return d
}

func (m *Model) onKey(msg tea.KeyPressMsg) tea.Cmd {
	k := msg.Key()
	key := k.String()
	if key == " " && k.Text != "" {
		key = k.Text
	}

	if key == "ctrl+c" {
		return tea.Quit
	}

	switch m.state {
	case stateHelp:
		m.state = m.helpFrom
		return nil
	case stateScanning:
		if key == "q" {
			return tea.Quit
		}
		return nil
	case stateCleaning:
		return nil
	case stateConfirm:
		return m.confirmKey(key)
	case stateResult:
		switch key {
		case "q":
			return tea.Quit
		case "enter", "esc":
			m.state = stateScanning
			return m.startScan()
		}
		return nil
	case stateReady:
		return m.readyKey(key)
	case stateDetail:
		switch key {
		case "esc", "enter", "backspace":
			m.state = stateBrowse
		case " ":
			m.toggle(m.currentTarget())
		case "c":
			if t := m.currentTarget(); m.selectable(t) {
				m.selected[t.ID] = true
			}
			m.state = stateBrowse
			return m.beginConfirm()
		case "o":
			return m.handoff()
		case "q":
			return tea.Quit
		}
		return nil
	case stateBrowse:
		return m.browseKey(key)
	}
	return nil
}

func (m *Model) browseKey(key string) tea.Cmd {
	switch key {
	case "q":
		return tea.Quit
	case "?":
		m.helpFrom = m.state
		m.state = stateHelp
	case "r":
		m.state = stateScanning
		m.status = "rescanning…"
		return m.startScan()
	case "tab":
		if m.focus == focusCats {
			m.focus = focusTargets
		} else {
			m.focus = focusCats
		}
	case "up", "k":
		m.move(-1)
	case "down", "j":
		m.move(1)
	case "g":
		m.jumpTop()
	case "G":
		m.jumpBottom()
	case "enter":
		if m.focus == focusCats {
			m.focus = focusTargets
			m.tgtIdx = 0
			return nil
		}
		if m.currentTarget() != nil {
			m.state = stateDetail
		}
	case "esc", "backspace":
		if m.focus == focusTargets {
			m.focus = focusCats
		}
	case " ":
		m.toggle(m.currentTarget())
	case "s":
		m.selectSafeInView()
	case "a":
		m.selectAllSafe()
	case "u":
		m.selected = map[string]bool{}
		m.status = "selection cleared"
	case "c":
		return m.beginConfirm()
	case "o":
		return m.handoff()
	}
	return nil
}

func (m *Model) move(delta int) {
	if m.focus == focusCats {
		if m.report == nil || len(m.report.Categories) == 0 {
			return
		}
		m.catIdx = clamp(m.catIdx+delta, 0, len(m.report.Categories)-1)
		m.tgtIdx = 0
		return
	}
	list := m.visibleTargets()
	if len(list) == 0 {
		return
	}
	m.tgtIdx = clamp(m.tgtIdx+delta, 0, len(list)-1)
}

func (m *Model) jumpTop() {
	if m.focus == focusCats {
		m.catIdx = 0
		return
	}
	m.tgtIdx = 0
}

func (m *Model) jumpBottom() {
	if m.focus == focusCats {
		if m.report != nil && len(m.report.Categories) > 0 {
			m.catIdx = len(m.report.Categories) - 1
		}
		return
	}
	m.tgtIdx = len(m.visibleTargets()) - 1
	if m.tgtIdx < 0 {
		m.tgtIdx = 0
	}
}

func (m *Model) selectSafeInView() {
	n := 0
	for _, t := range m.visibleTargets() {
		if t.Risk == model.RiskSafe && m.selectable(t) {
			m.selected[t.ID] = true
			n++
		}
	}
	m.status = fmt.Sprintf("selected %d safe targets in this category", n)
}

func (m *Model) selectAllSafe() {
	n := 0
	for i := range m.report.Targets {
		t := &m.report.Targets[i]
		if t.Risk == model.RiskSafe && m.selectable(t) {
			m.selected[t.ID] = true
			n++
		}
	}
	m.status = fmt.Sprintf("selected %d safe targets (%s)", n, render.Bytes(m.selectedBytes()))
}

func (m *Model) beginConfirm() tea.Cmd {
	if len(m.selected) == 0 {
		if t := m.currentTarget(); m.selectable(t) {
			m.selected[t.ID] = true
			m.status = "selected " + t.Title + " (" + render.Bytes(t.Size) + ")"
		}
	}
	sel := m.selectedTargets()
	if len(sel) == 0 {
		m.status = "nothing to claim here — protected or owned by another tool"
		return nil
	}
	plan, err := clean.BuildPlan(sel, m.cfg, false)
	if err != nil && len(plan.Targets) == 0 {
		m.status = "nothing actionable: " + err.Error()
		return nil
	}
	m.plan = plan
	m.confirm = ""
	m.state = stateConfirm
	return nil
}

func (m *Model) confirmKey(key string) tea.Cmd {
	switch key {
	case "esc":
		m.state = stateBrowse
		m.confirm = ""
		m.status = "cancelled"
	case "enter", "y":
		if m.planNeedsTyping() && !strings.EqualFold(m.confirm, "RECLAIM") {
			m.status = "this plan includes danger items — type RECLAIM"
			return nil
		}
		return m.startCleaning()
	case "n":
		m.state = stateBrowse
		m.confirm = ""
		m.status = "cancelled — nothing was moved"
		return nil
	case "backspace":
		if len(m.confirm) > 0 {
			m.confirm = m.confirm[:len(m.confirm)-1]
		}
	default:
		if len(key) == 1 && len(m.confirm) < 16 {
			m.confirm += key
		}
	}
	return nil
}

// planNeedsTyping reports whether the plan touches user data, in which case a
// single key is not enough: the user must spell RECLAIM.
func (m *Model) planNeedsTyping() bool {
	if m.plan == nil {
		return false
	}
	for _, t := range m.plan.Targets {
		if t.Risk == model.RiskDanger {
			return true
		}
	}
	return false
}

// startCleaning launches the plan in the background.
func (m *Model) startCleaning() tea.Cmd {
	m.state = stateCleaning
	m.cleaning = &cleanRun{}
	plan := m.plan
	runner := m.cleaning
	go func() {
		man, err := plan.Apply(context.Background(), m.cfg, runner.add)
		runner.finish(man, err)
	}()
	return tea.Tick(80*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *Model) handoff() tea.Cmd {
	t := m.currentTarget()
	if t == nil || t.DelegatedTo == "" {
		m.status = "this target is not delegated to another tool"
		return nil
	}
	bin := m.cfg.Integrations.OCSABinary
	if t.DelegatedTo == "ocsa" {
		bin = m.cfg.Integrations.OCSABinary
	}
	path, err := exec.LookPath(bin)
	if err != nil {
		m.status = bin + " not installed — brew install fakihariefnoto/tap/" + bin
		return nil
	}
	cmd := exec.CommandContext(context.Background(), path)
	return tea.ExecProcess(cmd, func(error) tea.Msg { return scanDoneMsg{} })
}

// View renders the current screen.
func (m *Model) View() tea.View {
	switch m.state {
	case stateScanning:
		return m.frame(m.centered(m.scanBox()))
	case stateCleaning:
		return m.frame(m.centered(m.cleaningBox()))
	case stateHelp:
		return m.frame(m.centered(m.helpView()))
	case stateConfirm:
		return m.frame(m.centered(m.confirmView()))
	case stateResult:
		return m.frame(m.centered(m.resultView()))
	case stateReady:
		return m.frame(m.centered(m.readyView()))
	case stateDetail:
		return m.frame(m.detailView())
	default:
		return m.frame(m.browseView())
	}
}

// frame wraps content in a full-screen alt-screen view. Without AltScreen the
// TUI renders inline and leaves the previous shell history scrollable above it.
func (m *Model) frame(s string) tea.View {
	v := tea.NewView(m.fitScreen(s))
	v.AltScreen = true
	v.WindowTitle = "storaclaim"
	return v
}

// ---- exact sizing -------------------------------------------------------

// fitScreen makes a rendered frame exactly the terminal size: every line is
// truncated to the width and the frame is padded or clipped to the height.
// Without this a long list scrolls the terminal and the header disappears.
func (m *Model) fitScreen(s string) string {
	w, h := m.width, m.height
	if w <= 0 {
		w = 100
	}
	if h <= 0 {
		h = 30
	}
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	for i, line := range lines {
		lines[i] = truncate(line, w)
	}
	return strings.Join(lines, "\n")
}

// centered places a block in the middle of the screen.
func (m *Model) centered(s string) string {
	w, h := m.width, m.height
	if w <= 0 {
		w = 100
	}
	if h <= 0 {
		h = 30
	}
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, strings.TrimRight(s, "\n"))
}

// pane renders a bordered panel with an exact OUTER width and height, clipping
// content so borders never break.
func pane(content string, w, h int, focused bool) string {
	if w < 4 {
		w = 4
	}
	if h < 3 {
		h = 3
	}
	innerW, innerH := w-2, h-2
	lines := strings.Split(content, "\n")
	if len(lines) > innerH {
		lines = lines[:innerH]
	}
	for len(lines) < innerH {
		lines = append(lines, "")
	}
	for i, line := range lines {
		lines[i] = pad(truncate(line, innerW), innerW)
	}
	style := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colBorder)
	if focused {
		style = style.BorderForeground(colAccent)
	}
	// lipgloss v2 Width/Height describe the whole block, border included.
	return style.Width(w).Height(h).Render(strings.Join(lines, "\n"))
}

// ---- dashboard ----------------------------------------------------------

// readyKey handles the post-scan decision screen.
func (m *Model) readyKey(key string) tea.Cmd {
	switch key {
	case "q":
		return tea.Quit
	case "enter", "l":
		m.state = stateBrowse
		m.status = "reviewing — space selects, c claims"
	case "c":
		m.selectAllSafe()
		return m.beginConfirm()
	case "a":
		m.selectAllSafe()
		m.state = stateBrowse
	case "r":
		m.state = stateScanning
		m.status = "rescanning…"
		return m.startScan()
	case "?":
		m.helpFrom = stateReady
		m.state = stateHelp
	}
	return nil
}

// readyView is the first thing a user sees after a scan: what was found, what
// it costs to lose, and the two ways forward.
func (m *Model) readyView() string {
	boxW := clamp(m.width-8, 52, 96)
	inner := boxW - 6
	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Align(lipgloss.Center).Width(inner).Render(logo(inner, m.height)) + "\n\n")

	used, total := m.report.Disk.Used, m.report.Disk.Total
	gaugeW := clamp(inner-26, 8, 44)
	stats := fmt.Sprintf("%s / %s · %d%%", render.Bytes(used), render.Bytes(total), render.Percent(used, total))
	b.WriteString(" " + textStyle.Render(render.Gauge(used, total, gaugeW)) + " " + textStyle.Render(stats) + "\n")
	b.WriteString(" " + faintStyle.Render("free "+render.Bytes(m.report.Disk.Free)) + "\n\n")

	tot := m.report.Totals
	b.WriteString(" " + boldStyle.Render(fmt.Sprintf("%d targets can give back %s", len(m.report.Targets), render.Bytes(tot.Reclaimable))) + "\n\n")
	b.WriteString("   " + chipSafe.Render("● safe    ") + pad(render.Bytes(tot.Safe), 8) + faintStyle.Render("regenerable, nothing lost") + "\n")
	b.WriteString("   " + chipReview.Render("◐ review  ") + pad(render.Bytes(tot.Review), 8) + faintStyle.Render("re-download or rebuild") + "\n")
	if tot.Danger > 0 {
		b.WriteString("   " + chipDanger.Render("○ danger  ") + pad(render.Bytes(tot.Danger), 8) + faintStyle.Render("user data, never preselected") + "\n")
	}
	if tot.Delegated > 0 {
		b.WriteString("   " + chipDim.Render("→ ocsa    ") + pad(render.Bytes(tot.Delegated), 8) + faintStyle.Render("handled by ocsa") + "\n")
	}

	b.WriteString("\n " + chipSafe.Render("recommended: ") + fmt.Sprintf("claim the %s of safe items first.", render.Bytes(tot.Safe)) + "\n\n")
	b.WriteString(" " + keyCapStyle.Render("c") + faintStyle.Render(" claim safe now   ") +
		keyCapStyle.Render("enter") + faintStyle.Render(" review targets   ") +
		keyCapStyle.Render("q") + faintStyle.Render(" quit"))
	return modalStyle.Width(boxW).Render(b.String())
}

func (m *Model) header(w int) string {
	used, total := int64(0), int64(0)
	if m.report != nil {
		used, total = m.report.Disk.Used, m.report.Disk.Total
	}
	brand := logo(m.width-4, m.height)
	gaugeWidth := clamp(w-34, 16, 44)
	line := fmt.Sprintf("%s %s / %s  %d%%", render.Gauge(used, total, gaugeWidth),
		render.Bytes(used), render.Bytes(total), render.Percent(used, total))
	reclaim := ""
	if m.report != nil {
		tot := m.report.Totals
		reclaim = fmt.Sprintf("free %s  ·  reclaimable %s  ·  %s %s  ·  %s %s  ·  %s %s",
			render.Bytes(m.report.Disk.Free), render.Bytes(tot.Reclaimable),
			chipSafe.Render("●"), render.Bytes(tot.Safe),
			chipReview.Render("◐"), render.Bytes(tot.Review),
			chipDanger.Render("○"), render.Bytes(tot.Danger))
		if tot.Delegated > 0 {
			reclaim += "  ·  → " + render.Bytes(tot.Delegated)
		}
	}
	body := brand + "\n" + textStyle.Render(line)
	if reclaim != "" {
		body += "\n" + subStyle.Render(truncate(reclaim, w-4))
	}
	style := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colBorder).
		Padding(0, 1).
		Width(w)
	return style.Render(body)
}

func (m *Model) footer(w int) string {
	keys := [][2]string{
		{"space", "select"}, {"c", "claim"}, {"enter", "details"},
		{"s", "safe"}, {"?", "help"}, {"q", "quit"},
	}
	var parts []string
	for _, k := range keys {
		parts = append(parts, keyCapStyle.Render(k[0])+keyDesc.Render(k[1]))
	}
	row := " " + strings.Join(parts, keyDesc.Render("  "))
	for len(parts) > 3 && lipgloss.Width(row) > w {
		parts = parts[:len(parts)-1]
		row = " " + strings.Join(parts, keyDesc.Render("  "))
	}

	legend := " " + chipSafe.Render("● safe") + faintStyle.Render("  ") +
		chipReview.Render("◐ review") + faintStyle.Render("  ") +
		chipDanger.Render("○ danger") + faintStyle.Render("  ") +
		lockStyle.Render("⚿ protected") + faintStyle.Render("  ") +
		cyanStyle.Render("→ delegate")
	right := faintStyle.Render(fmt.Sprintf("%d selected · %s", len(m.selected), render.Bytes(m.selectedBytes())))
	if m.status != "" {
		right = cyanStyle.Render(m.status)
	}
	gap := w - lipgloss.Width(legend) - lipgloss.Width(right)
	if gap < 2 {
		legend = ""
		gap = w - lipgloss.Width(right)
	}
	if gap < 1 {
		gap = 1
	}
	line2 := legend + strings.Repeat(" ", gap) + right
	return truncate(row, w) + "\n" + truncate(line2, w)
}

func (m *Model) browseView() string {
	if m.report == nil {
		return m.scanBox()
	}
	w := m.width
	header := m.header(w)
	footer := m.footer(w)
	body := m.height - lipgloss.Height(header) - lipgloss.Height(footer)
	if body < 7 {
		body = 7
	}

	leftW := clamp(w/3, 24, 34)
	if w < 96 {
		leftW = 22
	}
	rightW := w - leftW
	if rightW < 30 {
		rightW, leftW = 30, w-30
	}

	inspectorH := 0
	switch {
	case body >= 24:
		inspectorH = 10
	case body >= 18:
		inspectorH = 9
	case body >= 12:
		inspectorH = 7
	}
	left := pane(m.categoriesContent(leftW-2, body-2), leftW, body, m.focus == focusCats)
	rightTopH := body - inspectorH
	right := pane(m.targetsContent(rightW-2, rightTopH-2), rightW, rightTopH, m.focus == focusTargets)
	rightCol := right
	if inspectorH > 0 {
		rightCol = lipgloss.JoinVertical(lipgloss.Left, right, pane(m.inspectorContent(rightW-2), rightW, inspectorH, false))
	}
	return header + "\n" + lipgloss.JoinHorizontal(lipgloss.Top, left, rightCol) + "\n" + footer
}

func (m *Model) categoriesContent(width, height int) string {
	rows := []string{boldStyle.Render("CATEGORIES")}
	for i, c := range m.report.Categories {
		selected := i == m.catIdx
		cursor := "  "
		if selected && m.focus == focusCats {
			cursor = "▸ "
		}
		nameW := width - len(cursor) - 10
		if nameW < 6 {
			nameW = 6
		}
		name := pad(truncate(string(c.Category), nameW), nameW)
		plain := fmt.Sprintf("%s%s %s %7s", cursor, glyphFor(string(c.Category)), name, render.Bytes(c.Size))
		reclaim := c.Safe + c.Review
		switch {
		case selected && m.focus == focusCats:
			plain = cursorStyle.Bold(true).Render(pad(plain, width))
		case selected:
			plain = cursorStyle.Render(pad(plain, width))
		case reclaim > 0:
			plain = textStyle.Render(plain)
		default:
			plain = faintStyle.Render(plain)
		}
		rows = append(rows, plain)
	}
	if len(rows) > height {
		rows = rows[:height]
	}
	return strings.Join(rows, "\n")
}

func (m *Model) targetsContent(width, height int) string {
	cat, ok := m.currentCategory()
	if !ok {
		return "no targets"
	}
	list := m.visibleTargets()
	rows := []string{boldStyle.Render(strings.ToUpper(string(cat.Category)) + "  ·  OPEN TO RECLAIM")}
	visible := height - 1
	if visible < 3 {
		visible = 3
	}
	start := 0
	if m.tgtIdx >= visible {
		start = m.tgtIdx - visible + 1
	}
	end := start + visible
	if end > len(list) {
		end = len(list)
	}
	for i := start; i < end; i++ {
		t := list[i]
		selGlyph := "  "
		if m.selected[t.ID] {
			selGlyph = "▣ "
		}
		lockGlyph, lockStyled := lockMark(t)
		riskGlyph := map[string]string{"safe": "●", "review": "◐"}[t.Risk.String()]
		if riskGlyph == "" {
			riskGlyph = "○"
		}
		tail := ""
		if b := t.Platform.Badge(); b != "" {
			tail = " " + b
		}
		action := pad(actionShort(t), 7)
		headPlain := selGlyph + lockGlyph + fmt.Sprintf("%8s ", render.Bytes(t.Size)) + riskGlyph + " " + action
		titleW := width - len(headPlain) - len(tail)
		if titleW < 8 {
			titleW = 8
			tail = ""
		}
		title := pad(truncate(t.Title, titleW), titleW)
		plain := headPlain + title + tail
		var line string
		switch {
		case i == m.tgtIdx && m.focus == focusTargets:
			line = cursorStyle.Render(pad(plain, width))
		case i == m.tgtIdx:
			line = textStyle.Underline(true).Render(pad(plain, width))
		case t.Protected:
			line = faintStyle.Render(pad(plain, width))
		default:
			prefix := selGlyph + lockGlyph + fmt.Sprintf("%8s ", render.Bytes(t.Size))
			styled := textStyle.Render(prefix)
			if selGlyph == "▣ " {
				styled = safeStyle.Render("▣ ") + textStyle.Render(lockStyled+fmt.Sprintf("%8s ", render.Bytes(t.Size)))
			} else if lockStyled != lockGlyph {
				styled = textStyle.Render(selGlyph) + lockStyled + textStyle.Render(fmt.Sprintf("%8s ", render.Bytes(t.Size)))
			}
			styled += riskStyle(t.Risk.String()).Render(riskGlyph) + textStyle.Render(" "+title+tail)
			line = styled
		}
		rows = append(rows, line)
	}
	if len(list) == 0 {
		rows = append(rows, faintStyle.Render("  nothing here"))
	}
	return strings.Join(rows, "\n")
}

// lockMark returns the plain and styled lock markers for a row, plus the
// reason the row is locked.
func lockMark(t *model.Target) (plain, styled string) {
	switch {
	case t.Protected:
		return "⚿", lockStyle.Render("⚿")
	case t.Action == model.ActionDelegate:
		return "→", cyanStyle.Render("→")
	case t.ReportOnly:
		return "·", faintStyle.Render("·")
	default:
		return " ", " "
	}
}

func (m *Model) inspectorContent(width int) string {
	t := m.currentTarget()
	if t == nil {
		return faintStyle.Render("no target — tab to the category pane")
	}
	body := m.facts(t, width)
	hint := " space select · c claim · enter details"
	if t.DelegatedTo != "" {
		hint = " o open " + t.DelegatedTo + " · enter details"
	}
	return body + "\n" + faintStyle.Render(truncate(hint, width))
}

func (m *Model) scanBox() string {
	phase, done, total, label, _, err, _ := m.scan.snapshot()
	spin := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}[m.spinner%10]
	boxW := clamp(m.width-8, 46, 78)
	innerW := boxW - 4
	center := lipgloss.NewStyle().Align(lipgloss.Center).Width(innerW)

	var b strings.Builder
	b.WriteString(center.Render(titleStyle.Render("SCANNING STORAGE")) + "\n")
	b.WriteString(center.Render(faintStyle.Render("read-only · nothing is changed")) + "\n\n")

	// Step 1: discovery.
	switch phase {
	case scan.PhaseDiscover:
		b.WriteString(" " + cyanStyle.Render(spin) + " " + textStyle.Render(pad("finding reclaimable items", 26)) +
			pad(fmt.Sprintf("%d / %d", done, total), 9) + "\n")
	default:
		b.WriteString(" " + safeStyle.Render("✓") + " " + textStyle.Render(pad("finding reclaimable items", 26)) +
			faintStyle.Render(pad("done", 9)) + "\n")
	}

	// Step 2: sizing, with a bar because it is the long part.
	if phase == scan.PhaseSize {
		pct := 0
		if total > 0 {
			pct = done * 100 / total
		}
		barW := clamp(innerW-40, 8, 24)
		b.WriteString(" " + cyanStyle.Render(spin) + " " + textStyle.Render(pad("measuring what it weighs", 26)) +
			pad(fmt.Sprintf("%d / %d", done, total), 9) + " " +
			safeStyle.Render(render.Gauge(int64(done), int64(maxIntInt(total, 1)), barW)) +
			faintStyle.Render(fmt.Sprintf(" %3d%%", pct)) + "\n")
	} else {
		b.WriteString(" " + faintStyle.Render("·") + " " + faintStyle.Render(pad("measuring what it weighs", 26)) +
			faintStyle.Render(pad("pending", 9)) + "\n")
	}

	if label != "" && phase == scan.PhaseSize {
		b.WriteString("\n " + faintStyle.Render("▸ ") + textStyle.Render(truncate(label, innerW-4)) + "\n")
	}
	if err != nil {
		b.WriteString("\n " + dangerStyle.Render(truncate(err.Error(), innerW-2)) + "\n")
	}

	elapsed := ""
	if !m.scanStarted.IsZero() {
		elapsed = fmt.Sprintf("%.0fs · ", time.Since(m.scanStarted).Seconds())
	}
	b.WriteString("\n" + center.Render(faintStyle.Render(elapsed+"q cancels")))

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colAccent).
		Padding(1, 2).
		Width(boxW).
		Render(b.String())
}

func (m *Model) cleaningBox() string {
	index, total, rows, _, err, _ := m.cleaning.snapshot()
	spin := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}[m.spinner%10]
	boxW := clamp(m.width-8, 46, 92)
	var b strings.Builder
	pct := 0
	if total > 0 {
		pct = index * 100 / total
	}
	b.WriteString(titleStyle.Render(" RECLAIMING ") + fmt.Sprintf("  %d/%d  %d%%\n", index, total, pct))
	b.WriteString(" " + safeStyle.Render(render.Gauge(int64(index), int64(maxIntInt(total, 1)), clamp(boxW-6, 10, 60))) + "\n\n")
	start := 0
	limit := clamp(m.height-10, 4, 14)
	if len(rows) > limit {
		start = len(rows) - limit
	}
	for _, r := range rows[start:] {
		mark := safeStyle.Render("✓")
		switch r.outcome {
		case "failed":
			mark = dangerStyle.Render("✗")
		case "compacted":
			mark = cyanStyle.Render("◈")
		}
		b.WriteString(fmt.Sprintf("%s %8s %s %s\n", mark, render.Bytes(r.size), truncate(r.path, boxW-30), faintStyle.Render(r.err)))
	}
	b.WriteString("\n" + cyanStyle.Render(spin) + faintStyle.Render(" working…"))
	if err != nil {
		b.WriteString("\n" + dangerStyle.Render(err.Error()))
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colBorder).
		Padding(1, 2).
		Width(boxW).
		Render(b.String())
}

func (m *Model) confirmView() string {
	boxW := clamp(m.width-10, 56, 86)
	session := "…"
	if m.plan != nil {
		session = m.plan.Session
	}
	undo := "storaclaim restore --session " + session
	dest := filepath.Join(m.cfg.Trash.Dir, session)
	if m.cfg.Trash.Dir == "" {
		dest = session
	}
	noun := "targets"
	if len(m.plan.Targets) == 1 {
		noun = "target"
	}
	var b strings.Builder
	b.WriteString(titleStyle.Render(" CONFIRM RECLAIM ") + "\n\n")
	b.WriteString(fmt.Sprintf(" %d %s · %s\n", len(m.plan.Targets), noun, render.Bytes(m.plan.Total)))
	b.WriteString(" " + faintStyle.Render("move to  ") + truncate(render.Path(dest, home()), boxW-14) + "\n\n")

	// Header row, aligned with the data rows below.
	b.WriteString(" " + faintStyle.Render(pad("SIZE", 8)+" "+pad("RISK", 7)+" "+pad("ACTION", 8)+" WHAT") + "\n")
	maxRows := clamp(m.height-16, 3, 9)
	for i, tgt := range m.plan.Targets {
		if i >= maxRows {
			b.WriteString(faintStyle.Render(fmt.Sprintf(" … %d more targets\n", len(m.plan.Targets)-i)))
			break
		}
		risk := riskStyle(tgt.Risk.String()).Render(pad(tgt.Risk.String(), 7))
		row := fmt.Sprintf(" %s %s %s %s", pad(render.Bytes(tgt.Size), 8), risk, pad(tgt.Action.String(), 8), truncate(tgt.Title, boxW-28))
		b.WriteString(row + "\n")
		b.WriteString(" " + faintStyle.Render("  "+truncate(render.Path(tgt.Path, home()), boxW-4)) + "\n")
	}

	b.WriteString("\n " + safeStyle.Render("nothing is deleted") + faintStyle.Render(" — only moved to trash.") + "\n")
	b.WriteString(" " + faintStyle.Render("undo with: ") + cyanStyle.Render(truncate(undo, boxW-14)) + "\n")
	if len(m.plan.Skipped) > 0 {
		b.WriteString("\n " + faintStyle.Render(fmt.Sprintf("%d skipped:", len(m.plan.Skipped))) + "\n")
		for i, s := range m.plan.Skipped {
			if i >= 3 {
				b.WriteString("   " + faintStyle.Render(fmt.Sprintf("… %d more", len(m.plan.Skipped)-i)) + "\n")
				break
			}
			b.WriteString("   " + lockStyle.Render("⚿ ") + faintStyle.Render(truncate(s.Target.Title+" — "+s.Reason, boxW-8)) + "\n")
		}
	}
	if m.planNeedsTyping() {
		b.WriteString("\n " + chipDanger.Render("this plan includes danger items") + faintStyle.Render(" — type ") + boldStyle.Render("RECLAIM") + "\n")
		b.WriteString(" " + cyanStyle.Render(m.confirm) + "▌")
	} else {
		b.WriteString("\n " + keyCapStyle.Render("y") + faintStyle.Render(" claim now    ") +
			keyCapStyle.Render("n") + faintStyle.Render(" cancel    ") +
			keyCapStyle.Render("esc") + faintStyle.Render(" back"))
	}
	return modalStyle.Width(boxW).Render(b.String())
}

func (m *Model) resultView() string {
	boxW := clamp(m.width-10, 46, 92)
	var b strings.Builder
	if m.manifest == nil {
		b.WriteString(dangerStyle.Render("clean did not complete") + "\n")
		if m.err != nil {
			b.WriteString(m.err.Error() + "\n")
		}
	} else {
		b.WriteString(safeStyle.Bold(true).Render(" RECLAIMED ") + " " + render.Bytes(m.manifest.Freed()) + "\n\n")
		limit := clamp(m.height-12, 3, 12)
		for i, e := range m.manifest.Entries {
			if i >= limit {
				b.WriteString(faintStyle.Render(fmt.Sprintf(" … %d more\n", len(m.manifest.Entries)-i)))
				break
			}
			mark := safeStyle.Render("✓")
			switch e.Outcome {
			case "failed":
				mark = dangerStyle.Render("✗")
			case "compacted":
				mark = cyanStyle.Render("◈")
			}
			b.WriteString(fmt.Sprintf(" %s %8s %s\n", mark, render.Bytes(e.Bytes), truncate(e.Path, boxW-16)))
		}
		b.WriteString("\n" + faintStyle.Render("undo: ") + cyanStyle.Render("storaclaim restore --session "+m.manifest.Session) + "\n")
	}
	b.WriteString("\n" + faintStyle.Render("enter rescan · q quit"))
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colBorder).
		Padding(1, 2).
		Width(boxW).
		Render(b.String())
}

func (m *Model) detailView() string {
	t := m.currentTarget()
	if t == nil {
		return m.browseView()
	}
	boxW := clamp(m.width-8, 52, 96)
	var b strings.Builder
	b.WriteString(titleStyle.Render(" "+string(t.Category)+" · "+truncate(t.Title, boxW-10)) + "\n\n")
	b.WriteString(m.facts(t, boxW-2))
	b.WriteString("\n\n " + keyStyle.Render("space") + faintStyle.Render(" select · ") +
		keyStyle.Render("c") + faintStyle.Render(" claim now · ") +
		keyStyle.Render("o") + faintStyle.Render(" open owner · ") +
		keyStyle.Render("esc") + faintStyle.Render(" back"))
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colAccent).
		Padding(1, 2).
		Width(boxW).
		Render(b.String())
}

func (m *Model) helpView() string {
	rows := [][2]string{
		{"↑ ↓ j k", "move cursor"},
		{"tab", "switch pane (categories ↔ targets)"},
		{"enter", "open details (c claims the target there)"},
		{"space", "select / unselect target"},
		{"s", "select all safe in this category"},
		{"a", "select all safe everywhere"},
		{"u", "clear selection"},
		{"c", "claim selected, or the focused target"},
		{"y / n", "confirm or cancel the claim prompt"},
		{"o", "hand off to the owning tool (ocsa)"},
		{"r", "rescan"},
		{"?", "this help"},
		{"q", "quit"},
	}
	boxW := clamp(m.width-10, 46, 68)
	var b strings.Builder
	b.WriteString(titleStyle.Render(" KEYS ") + "\n\n")
	limit := clamp(m.height-8, 4, len(rows))
	for _, r := range rows[:limit] {
		b.WriteString(" " + keyStyle.Render(pad(r[0], 10)) + " " + textStyle.Render(r[1]) + "\n")
	}
	b.WriteString("\n " + faintStyle.Render("⚿ protected  → delegated  ◐ review  ○ danger"))
	b.WriteString("\n " + faintStyle.Render("press any key to close"))
	return modalStyle.Width(boxW).Render(b.String())
}

// ---- small helpers ------------------------------------------------------

func pad(s string, width int) string {
	if width <= 0 {
		return s
	}
	w := lipgloss.Width(s)
	if w >= width {
		return truncate(s, width)
	}
	return s + strings.Repeat(" ", width-w)
}

func truncate(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= width {
		return s
	}
	runes := []rune(s)
	for len(runes) > 0 && lipgloss.Width(string(runes)) > width-1 {
		runes = runes[:len(runes)-1]
	}
	return string(runes) + "…"
}

func home() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return h
}

func maxIntInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
