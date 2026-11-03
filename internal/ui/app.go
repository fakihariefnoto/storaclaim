// Package ui is the interactive TUI.
package ui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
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
	"github.com/fakihariefnoto/storaclaim/internal/version"
)

type state int

const (
	stateScanning state = iota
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

	spinner  int
	helpFrom state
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
			m.state = stateBrowse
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
	case stateDetail:
		switch key {
		case "esc", "enter", "backspace":
			m.state = stateBrowse
		case " ":
			m.toggle(m.currentTarget())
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
	sel := m.selectedTargets()
	if len(sel) == 0 {
		m.status = "nothing selected — space toggles a target, s selects safe ones"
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
	case "enter":
		if !strings.EqualFold(m.confirm, "RECLAIM") {
			m.status = "type RECLAIM to confirm"
			return nil
		}
		m.state = stateCleaning
		m.cleaning = &cleanRun{}
		plan := m.plan
		runner := m.cleaning
		go func() {
			man, err := plan.Apply(context.Background(), m.cfg, runner.add)
			runner.finish(man, err)
		}()
		return tea.Tick(80*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) })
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
		return tea.NewView(m.scanView())
	case stateCleaning:
		return tea.NewView(m.cleaningView())
	case stateHelp:
		return tea.NewView(m.overlay(m.helpView()))
	case stateConfirm:
		return tea.NewView(m.overlay(m.confirmView()))
	case stateResult:
		return tea.NewView(m.resultView())
	case stateDetail:
		return tea.NewView(m.detailView())
	default:
		return tea.NewView(m.browseView())
	}
}

func (m *Model) header() string {
	inner := m.width - 4
	if inner < 40 {
		inner = 40
	}
	used, total := int64(0), int64(0)
	if m.report != nil {
		used, total = m.report.Disk.Used, m.report.Disk.Total
	}
	var brand string
	if m.height < 26 {
		brand = compactLogo(version.Version)
	} else {
		brand = logo(version.Version)
	}
	gaugeWidth := 30
	if inner > 110 {
		gaugeWidth = 44
	}
	line := fmt.Sprintf("%s %s / %s  %d%%", render.Gauge(used, total, gaugeWidth),
		render.Bytes(used), render.Bytes(total), render.Percent(used, total))
	reclaim := ""
	if m.report != nil {
		reclaim = fmt.Sprintf("free %s · reclaimable %s (safe %s · review %s)",
			render.Bytes(m.report.Disk.Free), render.Bytes(m.report.Totals.Reclaimable),
			render.Bytes(m.report.Totals.Safe), render.Bytes(m.report.Totals.Review))
		if m.report.Totals.Delegated > 0 {
			reclaim += " · " + render.Bytes(m.report.Totals.Delegated) + " via ocsa"
		}
	}
	return headerStyle.Width(inner).Render(brand + "\n" + textStyle.Render(line) + "\n" + subStyle.Render(reclaim))
}

func (m *Model) footer() string {
	keys := [][2]string{
		{"↑↓", "move"}, {"tab", "pane"}, {"space", "select"}, {"s", "safe"}, {"c", "clean"},
		{"?", "help"}, {"q", "quit"},
	}
	var parts []string
	for _, k := range keys {
		parts = append(parts, keyStyle.Render(k[0])+" "+keyDesc.Render(k[1]))
	}
	status := ""
	if m.status != "" {
		status = cyanStyle.Render(m.status)
	} else {
		status = faintStyle.Render(fmt.Sprintf("%d selected · %s", len(m.selected), render.Bytes(m.selectedBytes())))
	}
	return "\n " + strings.Join(parts, faintStyle.Render("  ·  ")) + "\n " + status
}

func (m *Model) browseView() string {
	if m.report == nil {
		return m.scanView()
	}
	bodyH := m.height - 9
	if bodyH < 6 {
		bodyH = 6
	}
	leftW := 30
	if m.width < 96 {
		leftW = 24
	}
	rightW := m.width - leftW - 6
	if rightW < 30 {
		rightW = 30
	}

	left := m.categoriesPane(leftW, bodyH)
	right := m.targetsPane(rightW, bodyH-6)
	inspect := m.inspector(rightW)
	rightCol := lipgloss.JoinVertical(lipgloss.Left, right, inspect)

	panes := lipgloss.JoinHorizontal(lipgloss.Top, left, rightCol)
	return m.header() + "\n" + panes + m.footer()
}

func (m *Model) categoriesPane(width, height int) string {
	var rows []string
	rows = append(rows, boldStyle.Render("CATEGORIES"))
	for i, c := range m.report.Categories {
		reclaim := c.Safe + c.Review
		line := fmt.Sprintf("%s %-12s %8s", glyphFor(string(c.Category)), c.Category, render.Bytes(c.Size))
		switch {
		case i == m.catIdx && m.focus == focusCats:
			line = cursorStyle.Bold(true).Render("▸ " + pad(cursorStyle.Render(pad(line, width-2)), width-4))
		case i == m.catIdx:
			line = cursorStyle.Render(pad(line, width-2))
		case reclaim > 0:
			line = textStyle.Render(line)
		default:
			line = faintStyle.Render(line)
		}
		rows = append(rows, line)
	}
	content := strings.Join(rows, "\n")
	style := panelStyle.Width(width - 2).Height(height)
	if m.focus == focusCats {
		style = style.BorderForeground(colAccent)
	}
	return style.Render(content)
}

func (m *Model) targetsPane(width, height int) string {
	cat, ok := m.currentCategory()
	if !ok {
		return panelStyle.Width(width - 2).Height(height).Render("no targets")
	}
	list := m.visibleTargets()
	rows := []string{boldStyle.Render(strings.ToUpper(string(cat.Category)) + "  ·  OPEN TO RECLAIM")}

	// window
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
		mark := "  "
		if m.selected[t.ID] {
			mark = safeStyle.Render("▣ ")
		}
		lock := " "
		switch {
		case t.Protected:
			lock = lockStyle.Render("⚿")
		case t.Action == model.ActionDelegate:
			lock = cyanStyle.Render("→")
		case t.ReportOnly:
			lock = faintStyle.Render("·")
		}
		plat := ""
		if b := t.Platform.Badge(); b != "" {
			plat = faintStyle.Render(" " + b)
		}
		line := fmt.Sprintf("%s%s %8s %s %s%s", mark, lock, render.Bytes(t.Size), riskDot(t.Risk.String()), short(t.Title, width-32), plat)
		switch {
		case i == m.tgtIdx && m.focus == focusTargets:
			line = cursorStyle.Render(pad(line, width-4))
		case i == m.tgtIdx:
			line = textStyle.Underline(true).Render(line)
		case t.Protected:
			line = faintStyle.Render(line)
		default:
			line = textStyle.Render(line)
		}
		rows = append(rows, line)
	}
	if len(list) == 0 {
		rows = append(rows, faintStyle.Render("  nothing here"))
	}
	style := panelStyle.Width(width - 2).Height(height)
	if m.focus == focusTargets {
		style = style.BorderForeground(colAccent)
	}
	return style.Render(strings.Join(rows, "\n"))
}

func (m *Model) inspector(width int) string {
	t := m.currentTarget()
	if t == nil {
		return panelStyle.Width(width - 2).Height(5).Render(faintStyle.Render("no target"))
	}
	var b strings.Builder
	b.WriteString(boldStyle.Render(short(t.Title, width-6)) + "\n")
	b.WriteString(faintStyle.Render(render.Path(t.Path, home())) + "\n")
	meta := fmt.Sprintf("%s · %d files · %s · %s", riskStyle(t.Risk.String()).Render(t.Risk.String()), t.Files, t.Action, render.Age(t.Modified))
	b.WriteString(meta + "\n")
	if t.Protected {
		b.WriteString(lockStyle.Render("⚿ protected: "+t.ProtectReason) + "\n")
	}
	if t.DelegatedTo != "" {
		b.WriteString(cyanStyle.Render("→ managed by "+t.DelegatedTo+" (press o)") + "\n")
	}
	b.WriteString(subStyle.Render(short(t.Hint, width-6)))
	return panelStyle.Width(width - 2).Height(6).Render(b.String())
}

func (m *Model) scanView() string {
	phase, done, total, label, _, err, _ := m.scan.snapshot()
	spin := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}[m.spinner%10]
	stage := "discovering rules"
	if phase == scan.PhaseSize {
		stage = "measuring targets"
	}
	line := fmt.Sprintf("%s  %s  %d/%d", cyanStyle.Render(spin), stage, done, total)
	if label != "" {
		line += faintStyle.Render("  " + short(label, 60))
	}
	if err != nil {
		line += "\n" + dangerStyle.Render(err.Error())
	}
	body := logo(version.Version) + "\n\n" + line + "\n\n" + faintStyle.Render("first scan takes a few seconds · q quits")
	box := panelStyle.Width(minInt(m.width-8, 84)).Render(body)
	return lipgloss.Place(maxInt(m.width, 40), maxInt(m.height, 16), lipgloss.Center, lipgloss.Center, box)
}

func (m *Model) cleaningView() string {
	index, total, rows, _, err, _ := m.cleaning.snapshot()
	spin := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}[m.spinner%10]
	var b strings.Builder
	b.WriteString(titleStyle.Render(" RECLAIMING ") + fmt.Sprintf("  %d/%d\n\n", index, total))
	start := 0
	if len(rows) > 12 {
		start = len(rows) - 12
	}
	for _, r := range rows[start:] {
		mark := safeStyle.Render("✓")
		if r.outcome == "failed" {
			mark = dangerStyle.Render("✗")
		} else if r.outcome == "compacted" {
			mark = cyanStyle.Render("◈")
		}
		b.WriteString(fmt.Sprintf("%s %8s %s %s\n", mark, render.Bytes(r.size), short(r.path, 52), faintStyle.Render(r.err)))
	}
	b.WriteString("\n" + cyanStyle.Render(spin) + faintStyle.Render(" working…"))
	if err != nil {
		b.WriteString("\n" + dangerStyle.Render(err.Error()))
	}
	box := panelStyle.Width(minInt(m.width-8, 90)).Render(b.String())
	return lipgloss.Place(maxInt(m.width, 40), maxInt(m.height, 16), lipgloss.Center, lipgloss.Center, box)
}

func (m *Model) confirmView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render(" CONFIRM RECLAIM ") + "\n\n")
	b.WriteString(fmt.Sprintf(" %d targets · %s → %s\n", len(m.plan.Targets), render.Bytes(m.plan.Total), m.cfg.Trash.Dir))
	b.WriteString(faintStyle.Render(" everything is moved to trash and can be restored\n\n"))
	for i, t := range m.plan.Targets {
		if i >= 8 {
			b.WriteString(faintStyle.Render(fmt.Sprintf(" … %d more\n", len(m.plan.Targets)-i)))
			break
		}
		b.WriteString(fmt.Sprintf(" %s %8s %s\n", riskDot(t.Risk.String()), render.Bytes(t.Size), short(t.Path, 54)))
	}
	if len(m.plan.Skipped) > 0 {
		b.WriteString(faintStyle.Render(fmt.Sprintf(" %d skipped (protected or owned elsewhere)\n", len(m.plan.Skipped))))
	}
	b.WriteString("\n " + faintStyle.Render("type ") + boldStyle.Render("RECLAIM") + faintStyle.Render(" to continue: ") + cyanStyle.Render(m.confirm) + "▌")
	box := modalStyle.Width(minInt(m.width-10, 76)).Render(b.String())
	return box
}

func (m *Model) resultView() string {
	var b strings.Builder
	if m.manifest == nil {
		b.WriteString(dangerStyle.Render("clean did not complete") + "\n")
		if m.err != nil {
			b.WriteString(m.err.Error() + "\n")
		}
	} else {
		freed := m.manifest.Freed()
		b.WriteString(safeStyle.Bold(true).Render(" RECLAIMED ") + " " + render.Bytes(freed) + "\n\n")
		for _, e := range m.manifest.Entries {
			mark := safeStyle.Render("✓")
			if e.Outcome == "failed" {
				mark = dangerStyle.Render("✗")
			} else if e.Outcome == "compacted" {
				mark = cyanStyle.Render("◈")
			}
			b.WriteString(fmt.Sprintf(" %s %8s %s\n", mark, render.Bytes(e.Bytes), short(e.Path, 56)))
		}
		b.WriteString("\n" + faintStyle.Render("undo: ") + cyanStyle.Render("storaclaim restore --session "+m.manifest.Session) + "\n")
	}
	b.WriteString("\n" + faintStyle.Render("enter rescan · q quit"))
	box := panelStyle.Width(minInt(m.width-10, 90)).Render(b.String())
	return lipgloss.Place(maxInt(m.width, 40), maxInt(m.height, 16), lipgloss.Center, lipgloss.Center, box)
}

func (m *Model) detailView() string {
	t := m.currentTarget()
	if t == nil {
		return m.browseView()
	}
	var b strings.Builder
	b.WriteString(titleStyle.Render(" "+string(t.Category)+" · "+t.Title) + "\n\n")
	b.WriteString(" " + faintStyle.Render("path       ") + render.Path(t.Path, home()) + "\n")
	b.WriteString(" " + faintStyle.Render("size       ") + render.Bytes(t.Size) + fmt.Sprintf("  (%d files)\n", t.Files))
	b.WriteString(" " + faintStyle.Render("risk       ") + riskStyle(t.Risk.String()).Render(t.Risk.String()) + "\n")
	b.WriteString(" " + faintStyle.Render("action     ") + t.Action.String() + "\n")
	if t.Platform != model.PlatNone {
		b.WriteString(" " + faintStyle.Render("platform   ") + string(t.Platform) + "\n")
	}
	b.WriteString(" " + faintStyle.Render("modified   ") + render.Age(t.Modified) + "\n")
	if t.Protected {
		b.WriteString(" " + lockStyle.Render("protected  ⚿ "+t.ProtectReason) + "\n")
	}
	if t.DelegatedTo != "" {
		b.WriteString(" " + cyanStyle.Render("delegated  → "+t.DelegatedTo) + "\n")
	}
	b.WriteString("\n " + wrapText(t.Hint, minInt(m.width-8, 84)) + "\n")
	if t.Restore != "" {
		b.WriteString(" " + faintStyle.Render("restore: ") + t.Restore + "\n")
	}
	b.WriteString("\n " + faintStyle.Render("space select · o open owner · esc back · q quit"))
	box := panelStyle.Width(minInt(m.width-8, 92)).Render(b.String())
	return box
}

func (m *Model) helpView() string {
	rows := [][2]string{
		{"↑ ↓ j k", "move cursor"},
		{"tab", "switch pane (categories ↔ targets)"},
		{"enter", "open target details"},
		{"space", "select / unselect target"},
		{"s", "select all safe in this category"},
		{"a", "select all safe everywhere"},
		{"u", "clear selection"},
		{"c", "reclaim selected (type RECLAIM)"},
		{"o", "hand off to the owning tool (ocsa)"},
		{"r", "rescan"},
		{"?", "this help"},
		{"q", "quit"},
	}
	var b strings.Builder
	b.WriteString(titleStyle.Render(" KEYS ") + "\n\n")
	for _, r := range rows {
		b.WriteString(" " + keyStyle.Render(pad(r[0], 10)) + " " + textStyle.Render(r[1]) + "\n")
	}
	b.WriteString("\n " + faintStyle.Render("⚿ protected  → delegated  ◐ review  ○ danger"))
	b.WriteString("\n " + faintStyle.Render("press any key to close"))
	return modalStyle.Width(minInt(m.width-10, 66)).Render(b.String())
}

func (m *Model) overlay(content string) string {
	return lipgloss.Place(maxInt(m.width, 40), maxInt(m.height, 16), lipgloss.Center, lipgloss.Center, content)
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

func short(s string, width int) string {
	if width < 8 {
		width = 8
	}
	return truncate(s, width)
}

func wrapText(s string, width int) string {
	words := strings.Fields(s)
	var b strings.Builder
	line := 0
	for i, w := range words {
		if line+len(w)+1 > width && line > 0 {
			b.WriteString("\n ")
			line = 0
		} else if i > 0 {
			b.WriteString(" ")
			line++
		}
		b.WriteString(w)
		line += len(w)
	}
	return b.String()
}

func home() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return h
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

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
