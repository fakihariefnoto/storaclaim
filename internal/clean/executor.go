package clean

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/fakihariefnoto/storaclaim/internal/config"
	"github.com/fakihariefnoto/storaclaim/internal/model"
)

// Event is one step of a clean session.
type Event struct {
	Index   int
	Total   int
	Target  *model.Target
	Outcome string
	Err     error
}

// Apply performs the plan. Targets are moved into the session trash (Action
// Delete/Prune) or compacted in place (ActionCompact). Nothing is destroyed.
func (p *Plan) Apply(ctx context.Context, cfg *config.Config, emit func(Event)) (*model.Manifest, error) {
	sessionDir := filepath.Join(cfg.Trash.Dir, p.Session)
	manifest := &model.Manifest{Version: 1, Session: p.Session, Created: time.Now().UTC()}

	for i, t := range p.Targets {
		if err := ctx.Err(); err != nil {
			return manifest, err
		}
		entry := model.ManifestEntry{
			ID:     t.ID,
			RuleID: t.RuleID,
			Path:   t.Path,
			Bytes:  t.Size,
			Action: t.Action.String(),
			Risk:   t.Risk.String(),
			Kept:   t.Kept,
		}
		var err error
		switch t.Action {
		case model.ActionCompact:
			err = compact(ctx, t)
			entry.Outcome = "compacted"
		case model.ActionDelegate:
			entry.Outcome = "skipped"
		default:
			dst := trashPath(sessionDir, t.Path)
			err = moveToTrash(t.Path, dst)
			entry.Outcome = "trashed"
			entry.Trash = dst
		}
		if err != nil {
			entry.Outcome = "failed"
			entry.Error = err.Error()
		}
		manifest.Entries = append(manifest.Entries, entry)
		if emit != nil {
			emit(Event{Index: i + 1, Total: len(p.Targets), Target: t, Outcome: entry.Outcome, Err: err})
		}
	}

	if err := writeManifest(sessionDir, manifest); err != nil {
		return manifest, err
	}
	_ = os.Remove(filepath.Join(sessionDir, ".keep"))
	return manifest, nil
}

// compact runs SQLite VACUUM when the sqlite3 binary is available.
func compact(ctx context.Context, t *model.Target) error {
	if runningAgent(ctx) {
		return errAgentRunning
	}
	bin, err := exec.LookPath("sqlite3")
	if err != nil {
		return errSQLiteMissing
	}
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(runCtx, bin, t.Path, "PRAGMA wal_checkpoint(TRUNCATE); VACUUM;").CombinedOutput()
	if err != nil {
		return &compactError{msg: strings.TrimSpace(string(out)), cause: err}
	}
	return nil
}

type compactError struct {
	msg   string
	cause error
}

func (e *compactError) Error() string {
	if e.msg == "" {
		return e.cause.Error()
	}
	return e.msg
}

func (e *compactError) Unwrap() error { return e.cause }

var (
	errAgentRunning  = skipError("close the agent (its database is open) and retry")
	errSQLiteMissing = skipError("sqlite3 not found; compact skipped")
)

// skipError is a non-blocking reason to skip a compact action.
type skipError string

func (e skipError) Error() string { return string(e) }

// runningAgent reports whether an agent that owns a compactable database is
// running. Compaction is refused while it holds the file.
func runningAgent(ctx context.Context) bool {
	for _, name := range []string{"claude", "codex", "pi", "kilo"} {
		if err := exec.CommandContext(ctx, "pgrep", "-f", name).Run(); err == nil {
			return true
		}
	}
	return false
}
