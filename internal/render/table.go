package render

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/fakihariefnoto/storaclaim/internal/model"
)

// Options controls the plain report.
type Options struct {
	All     bool // include protected, report-only and delegated rows
	MaxRows int
	NoColor bool
}

// Report prints a human-readable scan report.
func Report(w io.Writer, r *model.Report, opts Options) {
	home, _ := os.UserHomeDir()
	used := r.Disk.Used
	total := r.Disk.Total

	fmt.Fprintf(w, "\n  STORACLAIM   scan  ·  %d targets  ·  %dms\n\n", len(r.Targets), r.DurationMS)

	fmt.Fprintf(w, "  %s %s / %s used  (%d%%)\n", Gauge(used, total, 28), Bytes(used), Bytes(total), Percent(used, total))
	fmt.Fprintf(w, "  free %s  ·  reclaimable %s  ·  safe %s  ·  review %s",
		Bytes(r.Disk.Free), Bytes(r.Totals.Reclaimable), Bytes(r.Totals.Safe), Bytes(r.Totals.Review))
	if r.Totals.Delegated > 0 {
		fmt.Fprintf(w, "  ·  delegated %s", Bytes(r.Totals.Delegated))
	}
	fmt.Fprintln(w)

	if len(r.Categories) > 0 {
		fmt.Fprintln(w)
		tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
		for _, c := range r.Categories {
			label := c.Category.Glyph() + " " + string(c.Category)
			fmt.Fprintf(tw, "  %s\t%s\t%d safe\t%d review\t%d danger\t%d targets\n",
				label, Bytes(c.Size), c.SafeCount, c.ReviewCount, c.DangerCount, c.Targets)
		}
		if err := tw.Flush(); err != nil {
			fmt.Fprintln(w, err)
		}
	}

	rows := r.Targets
	if !opts.All {
		rows = nil
		for _, t := range r.Targets {
			if t.ReportOnly || t.Protected || t.Action == model.ActionDelegate {
				continue
			}
			rows = append(rows, t)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Size > rows[j].Size })
	limit := opts.MaxRows
	if limit <= 0 {
		limit = 40
	}
	if len(rows) > limit {
		rows = rows[:limit]
	}

	if len(rows) > 0 {
		fmt.Fprintln(w)
		tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "  SIZE\tRISK\tACTION\tCATEGORY\tPATH")
		for _, t := range rows {
			mark := ""
			if t.Protected {
				mark = " ⚿"
			}
			if t.Action == model.ActionDelegate {
				mark = " → " + t.DelegatedTo
			}
			fmt.Fprintf(tw, "  %s\t%s\t%s\t%s\t%s%s\n",
				Bytes(t.Size), t.Risk.String(), t.Action.String(),
				string(t.Category), Path(t.Path, home), mark)
		}
		if err := tw.Flush(); err != nil {
			fmt.Fprintln(w, err)
		}
		if len(r.Targets) > len(rows) {
			fmt.Fprintf(w, "\n  … %d more rows (use --all)\n", len(r.Targets)-len(rows))
		}
	}

	fmt.Fprintln(w, "\n  next: storaclaim （TUI）  ·  storaclaim clean --dry-run  ·  storaclaim scan --json")
}

// Detail prints the inspector view for one target.
func Detail(w io.Writer, t *model.Target) {
	home, _ := os.UserHomeDir()
	fmt.Fprintf(w, "\n  %s  %s\n\n", t.Category.Glyph(), t.Title)
	fmt.Fprintf(w, "  path       %s\n", Path(t.Path, home))
	fmt.Fprintf(w, "  size       %s (%d files)\n", Bytes(t.Size), t.Files)
	fmt.Fprintf(w, "  risk       %s\n", t.Risk)
	fmt.Fprintf(w, "  action     %s\n", t.Action)
	if t.Platform != model.PlatNone {
		fmt.Fprintf(w, "  platform   %s\n", t.Platform)
	}
	fmt.Fprintf(w, "  modified   %s\n", Age(t.Modified))
	if t.Protected {
		fmt.Fprintf(w, "  protected  ⚿ %s\n", t.ProtectReason)
	}
	if t.ReportOnly {
		fmt.Fprintln(w, "  ownership  report-only (not acted on)")
	}
	if t.DelegatedTo != "" {
		fmt.Fprintf(w, "  delegated  %s\n", t.DelegatedTo)
	}
	fmt.Fprintf(w, "\n  %s\n", wrap(t.Hint, 74, "  "))
	if t.Restore != "" {
		fmt.Fprintf(w, "  restore: %s\n", t.Restore)
	}
	if t.ScanError != "" {
		fmt.Fprintf(w, "  scan error: %s\n", t.ScanError)
	}
	fmt.Fprintln(w)
}

func wrap(s string, width int, indent string) string {
	words := strings.Fields(s)
	var b strings.Builder
	line := 0
	for i, word := range words {
		if line+len(word)+1 > width && line > 0 {
			b.WriteString("\n" + indent)
			line = 0
		} else if i > 0 {
			b.WriteString(" ")
			line++
		}
		b.WriteString(word)
		line += len(word)
	}
	return b.String()
}

// FileName is a helper for tests: the last element of a path.
func FileName(p string) string { return filepath.Base(p) }
