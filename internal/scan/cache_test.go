package scan

import (
	"sync"
	"testing"
	"time"
)

// Regression: sizeAll measures concurrently and wrote the cache map from many
// goroutines, which is a fatal "concurrent map writes" panic.
func TestCacheConcurrentAccess(t *testing.T) {
	c := loadCache()
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			path := "/tmp/target"
			c.put(path, time.Now(), Size{Bytes: int64(n), Files: 1})
			if _, ok := c.get(path, time.Now()); !ok {
				t.Log("miss is fine; the point is not to panic")
			}
		}(i)
	}
	wg.Wait()
}
