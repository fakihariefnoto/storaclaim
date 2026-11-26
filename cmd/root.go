// Package cmd wires the CLI.
package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/fakihariefnoto/storaclaim/internal/config"
	"github.com/fakihariefnoto/storaclaim/internal/model"
	"github.com/fakihariefnoto/storaclaim/internal/version"
)

type flags struct {
	roots      []string
	categories []string
	platforms  []string
	minSize    string
	depth      int
	noColor    bool
	all        bool
	noCache    bool
}

var f flags

// Execute runs the CLI and returns the process exit code.
func Execute() int {
	root := newRoot()
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	return 0
}

func newRoot() *cobra.Command {
	root := &cobra.Command{
		Use:   "storaclaim",
		Short: "Developer storage reclaimer for macOS",
		Long: `storaclaim scans your machine for regenerable developer storage —
build trees, package caches, simulators, editor leftovers, agent sessions —
explains what each byte costs to lose, and reclaims it into a restorable trash.

Run with no arguments to open the TUI.`,
		Version:       version.String(),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := ensureSetup(); err != nil {
				return err
			}
			return runTUI()
		},
	}
	pf := root.PersistentFlags()
	pf.StringSliceVar(&f.roots, "root", nil, "project root to scan (repeatable)")
	pf.StringSliceVar(&f.categories, "category", nil, "limit to categories (flutter,go,node,rust,apple,editor,ai,reactnative,container,android,python,misc)")
	pf.StringSliceVar(&f.platforms, "platform", nil, "limit to platforms (ios,android,all)")
	pf.StringVar(&f.minSize, "min-size", "", "minimum target size (default from config)")
	pf.IntVar(&f.depth, "depth", 0, "project walk depth")
	pf.BoolVar(&f.noColor, "no-color", false, "disable color")
	pf.BoolVar(&f.all, "all", false, "include protected, report-only and delegated rows")
	pf.BoolVar(&f.noCache, "no-cache", false, "ignore the scan cache and measure everything again")

	root.AddCommand(
		newScanCmd(),
		newCleanCmd(),
		newRestoreCmd(),
		newSessionsCmd(),
		newRulesCmd(),
		newDoctorCmd(),
		newUsageCmd(),
		newInitCmd(),
		newVersionCmd(),
	)
	return root
}

func loadConfig() (*config.Config, error) { return config.Load() }

func parseCategories() ([]model.Category, error) {
	var out []model.Category
	for _, raw := range f.categories {
		for _, part := range strings.Split(raw, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			c, ok := model.ParseCategory(part)
			if !ok {
				return nil, fmt.Errorf("unknown category %q", part)
			}
			out = append(out, c)
		}
	}
	return out, nil
}

func parsePlatforms() ([]model.Platform, error) {
	var out []model.Platform
	for _, raw := range f.platforms {
		for _, part := range strings.Split(raw, ",") {
			switch part = strings.TrimSpace(part); part {
			case "ios":
				out = append(out, model.PlatIOS)
			case "android":
				out = append(out, model.PlatAndroid)
			case "cross":
				out = append(out, model.PlatCross)
			case "all", "":
			default:
				return nil, fmt.Errorf("unknown platform %q", part)
			}
		}
	}
	return out, nil
}
