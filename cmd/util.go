package cmd

import (
	"github.com/fakihariefnoto/storaclaim/internal/config"
	"github.com/fakihariefnoto/storaclaim/internal/render"
	"github.com/fakihariefnoto/storaclaim/internal/scan"
)

func diskFor(path string) (total, used, free int64) { return scan.Disk(path) }

func human(n int64) string { return render.Bytes(n) }

func percent(used, total int64) int { return render.Percent(used, total) }

func configPath() string { return config.Path() }
