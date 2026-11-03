package ui

import "charm.land/lipgloss/v2"

// wordmark is the compact block logo, three rows, safe in any monospace font.
var wordmark = []string{
	"░█▀▀░▀█▀░█▀█░█▀▄░█▀█░█▀▀░█░░░█▀█░▀█▀░█▄█",
	"░▀▀█░░█░░█░█░█▀▄░█▀█░█░░░█░░░█▀█░░█░░█░█",
	"░▀▀▀░░▀░░▀▀▀░▀░▀░▀░▀░▀▀▀░▀▀▀░▀░▀░▀▀▀░▀░▀",
}

// logo renders the wordmark with a subtitle, sized for a dashboard header.
func logo(version string) string {
	out := ""
	for _, line := range wordmark {
		out += titleStyle.Render(line) + "\n"
	}
	out += faintStyle.Render("  developer storage reclaimer  ·  v" + version)
	return out
}

// compactLogo is used when the window is short.
func compactLogo(version string) string {
	return titleStyle.Render(" STORACLAIM ") + faintStyle.Render(" v"+version+"  ·  developer storage reclaimer")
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
