package onboard

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/fakihariefnoto/storaclaim/internal/config"
)

// Wizard is the interactive first-run setup.
type Wizard struct {
	In        io.Reader
	Out       io.Writer
	Home      string
	Path      string // config file to write
	AssumeYes bool   // non-interactive: accept the detected roots
}

// Run detects the machine, proposes roots, and writes the config file.
func (w *Wizard) Run(cfg *config.Config) error {
	home := w.Home
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	path := w.Path
	if path == "" {
		path = config.Path()
	}
	in := w.In
	if in == nil {
		in = os.Stdin
	}
	out := w.Out
	if out == nil {
		out = os.Stdout
	}
	reader := bufio.NewReader(in)

	fmt.Fprintln(out, "")
	fmt.Fprintln(out, "  Welcome to storaclaim.")
	fmt.Fprintln(out, "  This is the first run, so let's find out what to scan.")
	fmt.Fprintln(out, "")
	fmt.Fprintln(out, "  Looking through your home folder (3 levels deep)…")
	fmt.Fprintln(out, "")

	det := Detect(home)
	fmt.Fprintln(out, "  Languages and tools in use:")
	fmt.Fprintln(out, det.Summary())
	fmt.Fprintln(out, "")

	suggested := det.Roots
	fmt.Fprintln(out, "  Suggested scan roots:")
	for _, r := range suggested {
		fmt.Fprintf(out, "    %s\n", Tilde(home, r))
	}
	fmt.Fprintln(out, "")

	roots := suggested
	if !w.AssumeYes {
		fmt.Fprintf(out, "  Scan these folders? [Y]es / [e]dit / [n]o: ")
		line, err := reader.ReadString('\n')
		line = strings.TrimSpace(strings.ToLower(line))
		if err != nil && line == "" {
			// EOF: accept the suggestion rather than blocking a script.
			line = "y"
		}
		switch line {
		case "", "y", "yes":
			// keep suggested
		case "n", "no":
			roots = cfg.Roots
			if len(roots) == 0 {
				roots = suggested
			}
			fmt.Fprintln(out, "  keeping the default roots from the config")
		case "e", "edit":
			fmt.Fprint(out, "  Folders to scan (comma separated, ~ allowed): ")
			edit, _ := reader.ReadString('\n')
			roots = parseRoots(home, edit)
			if len(roots) == 0 {
				fmt.Fprintln(out, "  no valid folder entered — using the suggestion")
				roots = suggested
			}
		default:
			fmt.Fprintf(out, "  did not understand %q — using the suggestion\n", line)
		}
	}

	cfg.Roots = roots
	cfg.Depth = 6
	if cfg.MinSize == "" {
		cfg.MinSize = "500MB"
	}

	var langs []string
	for _, l := range det.Languages {
		langs = append(langs, fmt.Sprintf("%s (%d)", l.Label, l.Projects))
	}
	if err := config.SaveTo(path, cfg, langs); err != nil {
		return fmt.Errorf("write config: %w", err)
	}

	fmt.Fprintln(out, "")
	fmt.Fprintf(out, "  saved %s\n", Tilde(home, path))
	fmt.Fprintln(out, "  next: `storaclaim` for the TUI, `storaclaim scan` for a report.")
	fmt.Fprintln(out, "")
	return nil
}

// parseRoots turns a comma-separated line into existing absolute folders.
func parseRoots(home, line string) []string {
	parts := strings.FieldsFunc(line, func(r rune) bool { return r == ',' || r == ';' })
	var out []string
	seen := map[string]bool{}
	for _, raw := range parts {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		if p == "~" {
			p = home
		} else if strings.HasPrefix(p, "~/") {
			p = filepath.Join(home, p[2:])
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			continue
		}
		if st, err := os.Stat(abs); err != nil || !st.IsDir() {
			fmt.Fprintf(os.Stderr, "  not a folder, skipping: %s\n", p)
			continue
		}
		if seen[abs] {
			continue
		}
		seen[abs] = true
		out = append(out, abs)
	}
	return out
}
