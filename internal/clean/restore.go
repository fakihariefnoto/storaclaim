package clean

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/fakihariefnoto/storaclaim/internal/config"
	"github.com/fakihariefnoto/storaclaim/internal/model"
)

// Sessions lists stored clean sessions, newest first.
func Sessions(cfg *config.Config) ([]Session, error) {
	entries, err := os.ReadDir(cfg.Trash.Dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []Session
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(cfg.Trash.Dir, e.Name())
		m, err := readManifest(dir)
		if err != nil {
			continue
		}
		out = append(out, Session{
			ID:       m.Session,
			Created:  m.Created,
			Freed:    m.Freed(),
			Entries:  len(m.Entries),
			Manifest: *m,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created.After(out[j].Created) })
	return out, nil
}

// LatestSession returns the most recent session ID.
func LatestSession(cfg *config.Config) (string, error) {
	sessions, err := Sessions(cfg)
	if err != nil {
		return "", err
	}
	if len(sessions) == 0 {
		return "", errors.New("no clean sessions found")
	}
	return sessions[0].ID, nil
}

// RestoreResult summarises one restore run.
type RestoreResult struct {
	Restored int
	Failed   int
	Bytes    int64
}

// Restore puts a session's trashed targets back where they came from.
func Restore(cfg *config.Config, session string) (RestoreResult, error) {
	var res RestoreResult
	if session == "" || session == "latest" {
		id, err := LatestSession(cfg)
		if err != nil {
			return res, err
		}
		session = id
	}
	dir := filepath.Join(cfg.Trash.Dir, session)
	m, err := readManifest(dir)
	if err != nil {
		return res, fmt.Errorf("session %s: %w", session, err)
	}
	for _, e := range m.Entries {
		if e.Outcome != "trashed" || e.Trash == "" {
			continue
		}
		if _, err := os.Stat(e.Trash); err != nil {
			res.Failed++
			continue
		}
		if err := os.MkdirAll(filepath.Dir(e.Path), 0o755); err != nil {
			res.Failed++
			continue
		}
		if err := os.Rename(e.Trash, e.Path); err != nil {
			// Cross-volume fallback.
			if info, statErr := os.Stat(e.Trash); statErr == nil && info.IsDir() {
				if cpErr := copyTree(e.Trash, e.Path); cpErr == nil {
					_ = os.RemoveAll(e.Trash)
					res.Restored++
					res.Bytes += e.Bytes
					continue
				}
			}
			res.Failed++
			continue
		}
		res.Restored++
		res.Bytes += e.Bytes
	}
	return res, nil
}

// Purge removes trash sessions older than the retention window.
func Purge(cfg *config.Config, now time.Time) (int, error) {
	sessions, err := Sessions(cfg)
	if err != nil {
		return 0, err
	}
	cutoff := now.Add(-time.Duration(cfg.Trash.RetentionDays) * 24 * time.Hour)
	removed := 0
	for _, s := range sessions {
		if s.Created.After(cutoff) {
			continue
		}
		if err := os.RemoveAll(filepath.Join(cfg.Trash.Dir, s.ID)); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
}

// ManifestFor returns a session manifest.
func ManifestFor(cfg *config.Config, session string) (*model.Manifest, error) {
	return readManifest(filepath.Join(cfg.Trash.Dir, session))
}
