package model

import "time"

// ManifestEntry is one moved target inside a clean session.
type ManifestEntry struct {
	ID      string `json:"id"`
	RuleID  string `json:"rule_id"`
	Path    string `json:"path"`
	Trash   string `json:"trash"`
	Bytes   int64  `json:"bytes"`
	Action  string `json:"action"`
	Risk    string `json:"risk"`
	Kept    string `json:"kept,omitempty"` // for prune actions: which version survived
	Outcome string `json:"outcome"`        // trashed | deleted | compacted | failed
	Error   string `json:"error,omitempty"`
}

// Manifest describes a clean session so it can be undone.
type Manifest struct {
	Version int             `json:"version"`
	Session string          `json:"session"`
	Created time.Time       `json:"created"`
	Entries []ManifestEntry `json:"entries"`
}

// Freed returns the bytes actually reclaimed.
func (m Manifest) Freed() int64 {
	var n int64
	for _, e := range m.Entries {
		if e.Outcome == "trashed" || e.Outcome == "deleted" {
			n += e.Bytes
		}
	}
	return n
}
