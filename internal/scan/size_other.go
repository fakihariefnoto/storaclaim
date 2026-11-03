//go:build !(darwin || linux || freebsd || netbsd || openbsd)

package scan

import "os"

// diskUsage falls back to apparent size on platforms without Stat_t blocks.
func diskUsage(info os.FileInfo) int64 { return info.Size() }

// linkKey is unavailable; no de-duplication on these platforms.
func linkKey(os.FileInfo) ([2]uint64, bool) { return [2]uint64{}, false }

func diskStats(string) (int64, int64, int64) { return 0, 0, 0 }
