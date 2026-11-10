package ui

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/fakihariefnoto/storaclaim/internal/version"
)

// The big wordmark uses a 3D shadow font: readable at a glance, still pure
// monospace ASCII/box-drawing, and wide enough to feel like a splash. It only
// appears when the terminal can actually fit it; otherwise we fall back to a
// single-line lockup so the dashboard keeps its space.

var shadowLetters = map[rune][]string{
	'S': {"███████╗", "██╔════╝", "███████╗", "╚════██║", "███████║", "╚══════╝"},
	'T': {"████████╗", "╚══██╔══╝", "   ██║   ", "   ██║   ", "   ██║   ", "   ╚═╝   "},
	'O': {" ██████╗ ", "██╔═══██╗", "██║   ██║", "██║   ██║", "╚██████╔╝", " ╚═════╝ "},
	'R': {"██████╗ ", "██╔══██╗", "██████╔╝", "██╔══██╗", "██║  ██║", "╚═╝  ╚═╝"},
	'A': {" █████╗ ", "██╔══██╗", "███████║", "██╔══██║", "██║  ██║", "╚═╝  ╚═╝"},
	'C': {" ██████╗", "██╔════╝", "██║     ", "██║     ", "╚██████╗", " ╚═════╝"},
	'L': {"██╗     ", "██║     ", "██║     ", "██║     ", "███████╗", "╚══════╝"},
	'I': {"██╗", "██║", "██║", "██║", "██║", "╚═╝"},
	'M': {"███╗   ███╗", "████╗ ████║", "██╔████╔██║", "██║╚██╔╝██║", "██║ ╚═╝ ██║", "╚═╝     ╚═╝"},
}

// gradient from lime to cyan, one entry per wordmark row.
var gradient = []string{"#BEF264", "#A3E635", "#5EEAD4", "#22D3EE", "#0EA5E9", "#0284C7"}

const wordmarkWidth = 87

func shadowWordmark() []string {
	rows := make([]string, 6)
	for _, ch := range "STORACLAIM" {
		glyph, ok := shadowLetters[ch]
		if !ok {
			glyph = []string{"    ", "    ", "    ", "    ", "    ", "    "}
		}
		for i := 0; i < 6; i++ {
			rows[i] += glyph[i]
		}
	}
	out := make([]string, 6)
	for i, row := range rows {
		out[i] = lipgloss.NewStyle().
			Foreground(lipgloss.Color(gradient[i])).
			Bold(true).
			Render(row)
	}
	return out
}

// drive is the emblem: a storage bay with an activity light. Fixed width so it
// lines up under the wordmark.
func drive() string {
	const inner = wordmarkWidth
	edge := lipgloss.NewStyle().Foreground(lipgloss.Color("#22D3EE"))
	spine := lipgloss.NewStyle().Foreground(lipgloss.Color("#374151"))
	led := lipgloss.NewStyle().Foreground(lipgloss.Color("#A3E635"))
	label := "  " + led.Render("●") + faintStyle.Render("  storage  ")
	spineW := inner - 1 - lipgloss.Width(label)
	if spineW < 10 {
		spineW = 10
	}
	body := " " + spine.Render(strings.Repeat("░", spineW)) + label
	return " " + edge.Render("╭"+strings.Repeat("─", inner)+"╮") + "\n" +
		" " + edge.Render("│") + pad(body, inner) + edge.Render("│") + "\n" +
		" " + edge.Render("╰"+strings.Repeat("─", inner)+"╯")
}

// logo picks a lockup for the available terminal room.
func logo(width, height int) string {
	if width >= wordmarkWidth && height >= 34 {
		lines := shadowWordmark()
		tagline := faintStyle.Render("  developer storage reclaimer  ·  v" + version.Version)
		if height >= 44 {
			return drive() + "\n" + strings.Join(lines, "\n") + "\n\n" + tagline
		}
		return strings.Join(lines, "\n") + "\n" + tagline
	}
	return compactLogo(version.Version)
}

// compactLogo is the one-line lockup for narrow or short terminals.
func compactLogo(v string) string {
	return titleStyle.Render(" ◈ STORACLAIM ") +
		chipDim.Render("storage reclaimer  ·  v"+v+" ")
}

// glyphFor is the category marker with a stable width.
func glyphFor(cat string) string {
	g := map[string]string{
		"apple": "⌬", "flutter": "◆", "go": "◇", "node": "⬢", "rust": "⚙",
		"editor": "▤", "ai": "✻", "reactnative": "⬡", "container": "◈",
		"android": "▣", "python": "⏣", "misc": "•",
	}[cat]
	if g == "" {
		g = "•"
	}
	return g
}

var _ = lipgloss.NewStyle
