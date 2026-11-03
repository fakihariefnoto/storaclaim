package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/fakihariefnoto/storaclaim/internal/clean"
	"github.com/fakihariefnoto/storaclaim/internal/model"
	"github.com/fakihariefnoto/storaclaim/internal/render"
)

func newCleanCmd() *cobra.Command {
	var (
		apply      bool
		yes        bool
		safeOnly   bool
		ids        []string
		olderThan  string
		ignoreLock bool
	)
	cmd := &cobra.Command{
		Use:   "clean",
		Short: "Reclaim selected storage into a restorable trash",
		Long: `clean validates every target against its guard, moves it into
~/.Trash/StoraClaim/<session>/ and writes a manifest so it can be restored.

Dry-run is the default: nothing changes until you pass --apply.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			report, err := doScan(cmd.Context(), cfg)
			if err != nil {
				return err
			}
			selected, err := selectTargets(report, safeOnly, ids, olderThan)
			if err != nil {
				return err
			}
			if len(selected) == 0 {
				return errors.New("nothing selected: try --safe-only or --id")
			}
			plan, err := clean.BuildPlan(selected, cfg, ignoreLock)
			if err != nil && !errors.Is(err, clean.ErrNothingSelected) {
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "\n  %d targets · %s reclaimable%s\n\n", len(plan.Targets), render.Bytes(plan.Total), planSuffix(plan))
			for _, t := range plan.Targets {
				fmt.Fprintf(out, "  %-7s %-8s %s\n", render.Bytes(t.Size), t.Risk, t.Path)
			}
			for _, s := range plan.Skipped {
				fmt.Fprintf(out, "  skip    %-8s %s (%s)\n", s.Target.Risk, s.Target.Path, s.Reason)
			}
			if !apply {
				fmt.Fprintln(out, "\n  dry run. nothing changed. re-run with --apply to reclaim.")
				return nil
			}
			if !yes {
				fmt.Fprintf(out, "\n  Type RECLAIM to move %d targets into trash: ", len(plan.Targets))
				line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
				if strings.TrimSpace(line) != "RECLAIM" {
					return errors.New("aborted")
				}
			}
			manifest, err := plan.Apply(cmd.Context(), cfg, func(e clean.Event) {
				status := e.Outcome
				if e.Err != nil {
					status = "failed: " + e.Err.Error()
				}
				fmt.Fprintf(out, "  %3d/%3d %-10s %s\n", e.Index, e.Total, status, e.Target.Path)
			})
			if err != nil {
				return err
			}
			freed := manifest.Freed()
			fmt.Fprintf(out, "\n  reclaimed %s · session %s\n", render.Bytes(freed), manifest.Session)
			fmt.Fprintf(out, "  undo: storaclaim restore --session %s\n", manifest.Session)
			return nil
		},
	}
	cmd.Flags().BoolVar(&apply, "apply", false, "actually move targets (otherwise dry run)")
	cmd.Flags().BoolVar(&yes, "yes", false, "skip the RECLAIM confirmation")
	cmd.Flags().BoolVar(&safeOnly, "safe-only", false, "select only safe-risk targets")
	cmd.Flags().StringSliceVar(&ids, "id", nil, "select specific target IDs")
	cmd.Flags().StringVar(&olderThan, "older-than", "", "only targets untouched for this long (e.g. 30d)")
	cmd.Flags().BoolVar(&ignoreLock, "ignore-lock", false, "allow protected devices (asks twice)")
	return cmd
}

func planSuffix(p *clean.Plan) string {
	if len(p.Skipped) == 0 {
		return ""
	}
	return fmt.Sprintf(" · %d skipped", len(p.Skipped))
}

func selectTargets(r *model.Report, safeOnly bool, ids []string, olderThan string) ([]*model.Target, error) {
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	age := time.Duration(0)
	if olderThan != "" {
		age = parseAge(olderThan)
		if age == 0 {
			return nil, fmt.Errorf("invalid --older-than %q", olderThan)
		}
	}
	var out []*model.Target
	for i := range r.Targets {
		t := &r.Targets[i]
		if t.Protected || t.ReportOnly || t.Action == model.ActionDelegate {
			continue
		}
		if len(want) > 0 && !want[t.ID] {
			continue
		}
		if safeOnly && t.Risk != model.RiskSafe {
			continue
		}
		if age > 0 && time.Since(t.Modified) < age {
			continue
		}
		out = append(out, t)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Size > out[j].Size })
	return out, nil
}

func parseAge(s string) time.Duration {
	if strings.HasSuffix(s, "d") {
		var n int
		if _, err := fmt.Sscanf(strings.TrimSuffix(s, "d"), "%d", &n); err == nil && n > 0 {
			return time.Duration(n) * 24 * time.Hour
		}
		return 0
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0
	}
	return d
}

var _ = context.Background
