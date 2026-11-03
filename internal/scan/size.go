package scan

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
)

// Size is the measured footprint of one target.
type Size struct {
	Bytes int64
	Files int64
}

// Measure walks a tree and returns its allocated size. Symlinks are never
// followed, and a file reachable through several hard links is counted once.
func Measure(ctx context.Context, root string) (Size, error) {
	var size Size
	seen := make(map[[2]uint64]struct{}, 256)

	n := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			// A permission error inside a cache must not abort the scan.
			if path == root {
				return err
			}
			return nil
		}
		n++
		if n%1024 == 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil //nolint:nilerr // best-effort walk; unreadable entries are skipped
		}
		if key, ok := linkKey(info); ok {
			if _, dup := seen[key]; dup {
				return nil
			}
			seen[key] = struct{}{}
		}
		size.Bytes += diskUsage(info)
		size.Files++
		return nil
	})
	return size, err
}

// Disk returns the volume state for the filesystem holding path.
func Disk(path string) (total, used, free int64) {
	return diskStats(path)
}
