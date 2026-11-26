package scan

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// cacheEntry remembers a measurement keyed by the target directory's mtime.
// It is a convenience cache: a stale entry can only misreport a size, never
// authorise a deletion, because the planner re-validates every path.
type cacheEntry struct {
	Mod   int64 `json:"m"`
	Bytes int64 `json:"b"`
	Files int64 `json:"f"`
}

type cacheFile struct {
	Version int                   `json:"version"`
	Entries map[string]cacheEntry `json:"entries"`

	// sizeAll measures targets concurrently, so every read and write goes
	// through this mutex. Without it the map is a fatal concurrent map write.
	mu sync.Mutex
}

func cachePath() string {
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	return filepath.Join(base, "storaclaim", "scan-cache.json")
}

func loadCache() *cacheFile {
	c := &cacheFile{Version: 1, Entries: map[string]cacheEntry{}}
	data, err := os.ReadFile(cachePath())
	if err != nil {
		return c
	}
	if err := json.Unmarshal(data, c); err != nil || c.Entries == nil {
		return &cacheFile{Version: 1, Entries: map[string]cacheEntry{}}
	}
	return c
}

func (c *cacheFile) get(path string, mod time.Time) (Size, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.Entries[path]
	if !ok || e.Mod != mod.UnixNano() {
		return Size{}, false
	}
	return Size{Bytes: e.Bytes, Files: e.Files}, true
}

func (c *cacheFile) put(path string, mod time.Time, s Size) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Entries[path] = cacheEntry{Mod: mod.UnixNano(), Bytes: s.Bytes, Files: s.Files}
}

func (c *cacheFile) save() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(cachePath()), 0o755); err != nil {
		return
	}
	data, err := json.Marshal(c)
	if err != nil {
		return
	}
	_ = os.WriteFile(cachePath(), data, 0o644)
}
