// Package render prints reports for humans and machines.
package render

import (
	"fmt"
	"strings"
	"time"
)

// Bytes formats a byte count with one decimal place and a binary suffix.
func Bytes(n int64) string {
	if n < 0 {
		return "0 B"
	}
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for x := n / unit; x >= unit && exp < 5; x /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f%c", float64(n)/float64(div), "KMGTPE"[exp])
}

// Age formats how long ago t was.
func Age(t time.Time) string {
	if t.IsZero() {
		return "unknown"
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
}

// Path replaces the home prefix with ~ so rows stay readable.
func Path(path, home string) string {
	if home != "" && strings.HasPrefix(path, home) {
		return "~" + strings.TrimPrefix(path, home)
	}
	return path
}

// Percent returns the integer percentage of used over total.
func Percent(used, total int64) int {
	if total <= 0 {
		return 0
	}
	return int(float64(used) / float64(total) * 100)
}

// Gauge renders a fixed-width bar.
func Gauge(used, total int64, width int) string {
	if width < 8 {
		width = 8
	}
	filled := 0
	if total > 0 {
		filled = int(float64(used) / float64(total) * float64(width))
	}
	if filled > width {
		filled = width
	}
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}
