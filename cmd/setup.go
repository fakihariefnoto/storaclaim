package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/fakihariefnoto/storaclaim/internal/config"
	"github.com/fakihariefnoto/storaclaim/internal/onboard"
)

func newInitCmd() *cobra.Command {
	var (
		assumeYes bool
		roots     []string
	)
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Detect languages and choose the folders to scan",
		Long: `init looks through your home folder, reports which languages are in use,
proposes scan roots and writes ~/.config/storaclaim/config.yaml.

It runs automatically on the first bare ` + "`storaclaim`" + ` invocation when no config
exists. It never scans anything by itself.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Default()
			if err != nil {
				return err
			}
			if len(roots) > 0 {
				cfg.Roots = roots
				var langs []string
				det := onboard.Detect(homeDir())
				for _, l := range det.Languages {
					langs = append(langs, fmt.Sprintf("%s (%d)", l.Label, l.Projects))
				}
				if err := config.SaveTo(config.Path(), cfg, langs); err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "saved %s\n", config.Path())
				return nil
			}
			w := &onboard.Wizard{
				In:        cmd.InOrStdin(),
				Out:       cmd.OutOrStdout(),
				Path:      config.Path(),
				AssumeYes: assumeYes,
			}
			return w.Run(cfg)
		},
	}
	cmd.Flags().BoolVarP(&assumeYes, "yes", "y", false, "accept the detected roots without asking")
	cmd.Flags().StringSliceVar(&roots, "root", nil, "scan these folders instead of detecting")
	return cmd
}

// ensureSetup runs the first-run wizard before the TUI. It stays silent for
// non-interactive invocations so scripts and CI keep working.
func ensureSetup() error {
	if config.Exists() {
		return nil
	}
	if !isTerminal(os.Stdin) {
		return nil
	}
	cfg, err := config.Default()
	if err != nil {
		return err
	}
	w := &onboard.Wizard{In: os.Stdin, Out: os.Stdout, Path: config.Path()}
	return w.Run(cfg)
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

func homeDir() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return "/"
	}
	return h
}
