package cmd

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/fakihariefnoto/storaclaim/internal/config"
	"github.com/fakihariefnoto/storaclaim/internal/model"
	"github.com/fakihariefnoto/storaclaim/internal/render"
	"github.com/fakihariefnoto/storaclaim/internal/scan"
)

func newScanCmd() *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "scan",
		Short: "Report reclaimable storage without changing anything",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			report, err := doScan(cmd.Context(), cfg)
			if err != nil {
				return err
			}
			if jsonOut {
				return render.JSON(cmd.OutOrStdout(), report)
			}
			render.Report(cmd.OutOrStdout(), report, render.Options{All: f.all})
			return nil
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit JSON (schema v1)")
	return cmd
}

func doScan(ctx context.Context, cfg *config.Config) (*model.Report, error) {
	cats, err := parseCategories()
	if err != nil {
		return nil, err
	}
	plats, err := parsePlatforms()
	if err != nil {
		return nil, err
	}
	minSize, err := config.ParseSize(f.minSize)
	if err != nil {
		return nil, err
	}
	s := scan.New(scan.Options{
		Config:     cfg,
		Roots:      f.roots,
		Categories: cats,
		Platforms:  plats,
		MinSize:    minSize,
		Depth:      f.depth,
		NoCache:    f.noCache,
	})
	report, err := s.Run(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("scan: %w", err)
	}
	return report, nil
}
