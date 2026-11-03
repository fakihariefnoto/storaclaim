//go:build darwin || linux || freebsd || netbsd || openbsd

package scan

import (
	"os"
	"syscall"
)

// diskUsage reports allocated blocks, matching du, rather than apparent size.
func diskUsage(info os.FileInfo) int64 {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		if st.Blocks > 0 {
			return st.Blocks * 512
		}
	}
	return info.Size()
}

// linkKey identifies a file for hard-link de-duplication.
func linkKey(info os.FileInfo) ([2]uint64, bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return [2]uint64{}, false
	}
	//nolint:unconvert // uint64 conversion keeps the signature portable across GOOS.
	return [2]uint64{uint64(st.Dev), uint64(st.Ino)}, true
}

func diskStats(path string) (total, used, free int64) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0, 0
	}
	bs := int64(st.Bsize)
	total = int64(st.Blocks) * bs
	free = int64(st.Bavail) * bs
	used = total - int64(st.Bfree)*bs
	return total, used, free
}
