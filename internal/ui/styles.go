package ui

import "charm.land/lipgloss/v2"

// Theme tokens. Lime on charcoal, cyan secondary, amber for review, muted red
// for danger. All colors are hex so they degrade gracefully on 256-color terms.
var (
	colAccent = lipgloss.Color("#A3E635")
	colCyan   = lipgloss.Color("#22D3EE")
	colAmber  = lipgloss.Color("#FBBF24")
	colRed    = lipgloss.Color("#F87171")
	colText   = lipgloss.Color("#E5E7EB")
	colDim    = lipgloss.Color("#9CA3AF")
	colFaint  = lipgloss.Color("#6B7280")
	colBorder = lipgloss.Color("#2A2F3A")

	titleStyle = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	subStyle   = lipgloss.NewStyle().Foreground(colDim)
	faintStyle = lipgloss.NewStyle().Foreground(colFaint)
	cyanStyle  = lipgloss.NewStyle().Foreground(colCyan)
	textStyle  = lipgloss.NewStyle().Foreground(colText)
	boldStyle  = lipgloss.NewStyle().Foreground(colText).Bold(true)

	safeStyle   = lipgloss.NewStyle().Foreground(colAccent)
	reviewStyle = lipgloss.NewStyle().Foreground(colAmber)
	dangerStyle = lipgloss.NewStyle().Foreground(colRed)
	lockStyle   = lipgloss.NewStyle().Foreground(colCyan)

	panelStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colBorder).
			Padding(0, 1)

	headerStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colBorder).
			Padding(0, 1)

	cursorStyle = lipgloss.NewStyle().
			Background(lipgloss.Color("#1F2937")).
			Foreground(colAccent)

	modalStyle = lipgloss.NewStyle().
			Border(lipgloss.DoubleBorder()).
			BorderForeground(colAccent).
			Padding(1, 2)

	keyStyle = lipgloss.NewStyle().Foreground(colCyan).Bold(true)
	keyDesc  = lipgloss.NewStyle().Foreground(colFaint)
)

func riskStyle(r string) lipgloss.Style {
	switch r {
	case "safe":
		return safeStyle
	case "review":
		return reviewStyle
	default:
		return dangerStyle
	}
}

func riskDot(r string) string {
	switch r {
	case "safe":
		return safeStyle.Render("●")
	case "review":
		return reviewStyle.Render("◐")
	default:
		return dangerStyle.Render("○")
	}
}
