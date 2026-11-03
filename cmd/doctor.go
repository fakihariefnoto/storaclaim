package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"sort"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/fakihariefnoto/storaclaim/internal/devices"
	"github.com/fakihariefnoto/storaclaim/internal/model"
	"github.com/fakihariefnoto/storaclaim/internal/rules"
	"github.com/fakihariefnoto/storaclaim/internal/version"
)

func newRulesCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rules",
		Short: "List every detector, its category and default risk",
		RunE: func(cmd *cobra.Command, args []string) error {
			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintln(tw, "  ID\tCATEGORY\tTITLE")
			for _, r := range rules.All() {
				fmt.Fprintf(tw, "  %s\t%s\t%s\n", r.ID(), string(r.Category()), r.Title())
			}
			return tw.Flush()
		},
	}
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version, commit and build date",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Fprintf(cmd.OutOrStdout(), "storaclaim %s (commit %s, built %s)\n",
				version.Version, version.Commit, version.Date)
		},
	}
}

func newUsageCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "usage",
		Short: "Show disk usage without scanning projects",
		RunE: func(cmd *cobra.Command, args []string) error {
			home, _ := os.UserHomeDir()
			total, used, free := diskFor(home)
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "  %s / %s used (%d%%), free %s\n",
				human(used), human(total), percent(used, total), human(free))
			return nil
		},
	}
}

func newDoctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Show detected toolchains, agents and the resolved device keep-list",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			keep := devices.Resolve(cmd.Context(), cfg)

			fmt.Fprintln(out, "\n  toolchains")
			for _, t := range []struct{ name, bin string }{
				{"go", "go"}, {"flutter", "flutter"}, {"dart", "dart"},
				{"node", "node"}, {"bun", "bun"}, {"pnpm", "pnpm"}, {"cargo", "cargo"},
				{"xcodebuild", "xcodebuild"}, {"adb", "adb"}, {"docker", "docker"},
			} {
				status := "missing"
				if p, err := exec.LookPath(t.bin); err == nil {
					status = p
				}
				fmt.Fprintf(out, "    %-12s %s\n", t.name, status)
			}

			fmt.Fprintln(out, "\n  agents")
			for _, a := range []string{"ocsa", "claude", "codex", "pi"} {
				status := "not installed"
				if p, err := exec.LookPath(a); err == nil {
					status = p
				}
				fmt.Fprintf(out, "    %-12s %s\n", a, status)
			}

			fmt.Fprintln(out, "\n  protected devices (never reclaimed)")
			fmt.Fprintf(out, "    ios         %s  (%s)\n", orNone(keep.IOS.ID, keep.IOS.Name), orNone(keep.IOS.Reason, "none detected"))
			fmt.Fprintf(out, "    avd         %s  (%s)\n", orNone(keep.AVD.ID, ""), orNone(keep.AVD.Reason, "none detected"))
			fmt.Fprintf(out, "    genymotion  %s  (%s)\n", orNone(keep.Genymotion.ID, ""), orNone(keep.Genymotion.Reason, "none detected"))
			for _, p := range keep.RuntimePaths {
				fmt.Fprintf(out, "    runtime     %s\n", p)
			}

			fmt.Fprintln(out, "\n  config")
			fmt.Fprintf(out, "    file        %s\n", configPath())
			fmt.Fprintf(out, "    trash       %s (keep %d days)\n", cfg.Trash.Dir, cfg.Trash.RetentionDays)
			fmt.Fprintf(out, "    ocsa        %s (%s)\n", cfg.Integrations.OCSA, cfg.Integrations.OCSABinary)

			cats := map[model.Category]int{}
			for _, r := range rules.All() {
				cats[r.Category()]++
			}
			var keys []string
			for c := range cats {
				keys = append(keys, string(c))
			}
			sort.Strings(keys)
			fmt.Fprintln(out, "\n  rules")
			for _, k := range keys {
				fmt.Fprintf(out, "    %-12s %d\n", k, cats[model.Category(k)])
			}
			fmt.Fprintln(out)
			return nil
		},
	}
}

func orNone(v, alt string) string {
	if v != "" {
		return v
	}
	if alt != "" {
		return alt
	}
	return "-"
}
