package render

import (
	"encoding/json"
	"io"
	"time"

	"github.com/fakihariefnoto/storaclaim/internal/model"
)

// jsonReport is the stable v1 schema.
type jsonReport struct {
	Schema      int                   `json:"schema"`
	GeneratedAt time.Time             `json:"generated_at"`
	Roots       []string              `json:"roots"`
	Disk        model.Disk            `json:"disk"`
	Totals      model.Totals          `json:"totals"`
	Categories  []model.CategoryTotal `json:"categories"`
	Targets     []jsonTarget          `json:"targets"`
	DurationMS  int64                 `json:"duration_ms"`
}

type jsonTarget struct {
	ID            string         `json:"id"`
	Rule          string         `json:"rule"`
	Category      model.Category `json:"category"`
	Platform      model.Platform `json:"platform,omitempty"`
	Risk          string         `json:"risk"`
	Action        string         `json:"action"`
	Path          string         `json:"path"`
	Bytes         int64          `json:"bytes"`
	Reclaimable   int64          `json:"reclaimable_bytes,omitempty"`
	Files         int64          `json:"files"`
	Modified      time.Time      `json:"modified,omitempty"`
	Title         string         `json:"title"`
	Hint          string         `json:"hint"`
	Restore       string         `json:"restore,omitempty"`
	Protected     bool           `json:"protected,omitempty"`
	ProtectReason string         `json:"protect_reason,omitempty"`
	ReportOnly    bool           `json:"report_only,omitempty"`
	DelegatedTo   string         `json:"delegated_to,omitempty"`
	ScanError     string         `json:"scan_error,omitempty"`
}

// JSON writes the report as schema v1 JSON.
func JSON(w io.Writer, r *model.Report) error {
	out := jsonReport{
		Schema:      1,
		GeneratedAt: r.GeneratedAt,
		Roots:       r.Roots,
		Disk:        r.Disk,
		Totals:      r.Totals,
		Categories:  r.Categories,
		DurationMS:  r.DurationMS,
	}
	for _, t := range r.Targets {
		out.Targets = append(out.Targets, jsonTarget{
			ID:            t.ID,
			Rule:          t.RuleID,
			Category:      t.Category,
			Platform:      t.Platform,
			Risk:          t.Risk.String(),
			Action:        t.Action.String(),
			Path:          t.Path,
			Bytes:         t.Size,
			Reclaimable:   t.Reclaimable,
			Files:         t.Files,
			Modified:      t.Modified,
			Title:         t.Title,
			Hint:          t.Hint,
			Restore:       t.Restore,
			Protected:     t.Protected,
			ProtectReason: t.ProtectReason,
			ReportOnly:    t.ReportOnly,
			DelegatedTo:   t.DelegatedTo,
			ScanError:     t.ScanError,
		})
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
