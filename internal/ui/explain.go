package ui

import (
	"fmt"
	"strings"

	"github.com/fakihariefnoto/storaclaim/internal/model"
	"github.com/fakihariefnoto/storaclaim/internal/render"
)

// riskExplanation says, in plain words, what is lost.
func riskExplanation(t *model.Target) string {
	switch t.Risk {
	case model.RiskSafe:
		return "regenerable — no user data lost"
	case model.RiskReview:
		return "regenerable, but costs time or bandwidth to restore"
	default:
		return "may contain user data — cannot be recovered"
	}
}

// actionExplanation says what the reclaim actually does.
func actionExplanation(t *model.Target) string {
	switch t.Action {
	case model.ActionCompact:
		return "compacted in place (VACUUM) — every row is kept"
	case model.ActionPrune:
		if t.Kept != "" {
			return "older versions moved to trash; keeping " + t.Kept
		}
		return "older copies moved to trash; the active one is kept"
	case model.ActionDelegate:
		return "handled by " + t.DelegatedTo + " — storaclaim never touches it"
	default:
		return "moved to the session trash — undoable"
	}
}

// actionShort is the one-word column shown in the target list.
func actionShort(t *model.Target) string {
	switch t.Action {
	case model.ActionCompact:
		return "vacuum"
	case model.ActionPrune:
		return "prune"
	case model.ActionDelegate:
		return "ocsa"
	default:
		return "trash"
	}
}

// kv renders one aligned label/value row and wraps long values.
func kv(label, value string, width int) string {
	if value == "" {
		return ""
	}
	const labelW = 10
	line := " " + faintStyle.Render(pad(label, labelW)) + " "
	avail := width - labelW - 3
	if avail < 10 {
		avail = 10
	}
	lines := wrapLines(value, avail)
	out := line + textStyle.Render(lines[0])
	for _, rest := range lines[1:] {
		out += "\n" + strings.Repeat(" ", labelW+2) + textStyle.Render(rest)
	}
	return out
}

// wrapLines splits on width, preserving whole words.
func wrapLines(s string, width int) []string {
	words := strings.Fields(s)
	if len(words) == 0 {
		return []string{""}
	}
	var out []string
	cur := words[0]
	for _, w := range words[1:] {
		if len(cur)+1+len(w) > width {
			out = append(out, cur)
			cur = w
			continue
		}
		cur += " " + w
	}
	return append(out, cur)
}

// facts is the shared description block used by the inspector and the detail
// screen, so the two never drift apart.
func (m *Model) facts(t *model.Target, width int) string {
	if t == nil {
		return faintStyle.Render("no target")
	}
	var rows []string
	add := func(label, value string) {
		if row := kv(label, value, width); row != "" {
			rows = append(rows, row)
		}
	}
	modified := "modified n/a"
	if !t.Modified.IsZero() {
		modified = "modified " + render.Age(t.Modified)
	}
	add("size", fmt.Sprintf("%s · %d files · %s", render.Bytes(t.Size), t.Files, modified))
	add("where", render.Path(t.Path, home()))
	add("risk", t.Risk.String()+" — "+riskExplanation(t))
	add("effect", actionExplanation(t))
	if t.Platform != model.PlatNone {
		add("target", string(t.Platform)+" build artifacts")
	}
	if t.Protected {
		add("kept", "⚿ "+t.ProtectReason)
	}
	if t.ReportOnly && t.DelegatedTo == "" {
		add("owned", "report-only: storaclaim will not act on it")
	}
	if t.Restore != "" {
		add("restore", t.Restore)
	}
	if t.ScanError != "" {
		add("error", t.ScanError)
	}
	return strings.Join(rows, "\n")
}
