package clean

import (
	"time"

	"github.com/fakihariefnoto/storaclaim/internal/model"
)

// NewSessionID returns a sortable session identifier.
func NewSessionID() string { return time.Now().Format("20060102-150405") }

// Session is a stored clean session.
type Session struct {
	ID       string         `json:"id"`
	Created  time.Time      `json:"created"`
	Freed    int64          `json:"freed"`
	Entries  int            `json:"entries"`
	Manifest model.Manifest `json:"manifest"`
}
