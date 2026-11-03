// Package version carries build metadata injected at link time.
package version

import "fmt"

// Set from main at startup; overridden by -ldflags.
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

// String is the one-line version.
func String() string {
	return fmt.Sprintf("%s (commit %s, built %s)", Version, Commit, Date)
}
