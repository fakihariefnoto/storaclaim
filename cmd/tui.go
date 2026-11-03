package cmd

import (
	"github.com/fakihariefnoto/storaclaim/internal/ui"
)

func runTUI() error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	_, err = ui.Run(ui.Options{Config: cfg, Roots: f.roots})
	return err
}
