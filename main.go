// Command storaclaim is a developer storage reclaimer for macOS.
package main

import (
	"os"

	"github.com/fakihariefnoto/storaclaim/cmd"
	"github.com/fakihariefnoto/storaclaim/internal/version"
)

// Injected by the Makefile and goreleaser (-X main.version=...).
var (
	buildVersion = "dev"
	buildCommit  = "none"
	buildDate    = "unknown"
)

func main() {
	version.Version = buildVersion
	version.Commit = buildCommit
	version.Date = buildDate
	os.Exit(cmd.Execute())
}
