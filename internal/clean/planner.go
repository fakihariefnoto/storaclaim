// Package clean validates a selection and reclaims it safely.
package clean

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/fakihariefnoto/storaclaim/internal/config"
	"github.com/fakihariefnoto/storaclaim/internal/model"
)

// ErrNothingSelected is returned when a plan has no actionable entries.
var ErrNothingSelected = errors.New("nothing selected")

// Skip explains why a target was left alone.
type Skip struct {
	Target *model.Target
	Reason string
}

// Plan is a validated set of targets to reclaim.
type Plan struct {
	Session string
	Targets []*model.Target
	Total   int64
	Skipped []Skip
}

// BuildPlan validates the selection. Protected, report-only and delegated
// targets are rejected here, before any work happens.
func BuildPlan(targets []*model.Target, cfg *config.Config, allowProtected bool) (*Plan, error) {
	plan := &Plan{Session: NewSessionID()}
	for _, t := range targets {
		if reason, ok := validate(t, allowProtected); !ok {
			plan.Skipped = append(plan.Skipped, Skip{Target: t, Reason: reason})
			continue
		}
		plan.Targets = append(plan.Targets, t)
		plan.Total += t.Size
	}
	if len(plan.Targets) == 0 {
		return plan, ErrNothingSelected
	}
	return plan, nil
}

func validate(t *model.Target, allowProtected bool) (string, bool) {
	if t.Action == model.ActionDelegate || t.DelegatedTo != "" {
		return "delegated to " + t.DelegatedTo, false
	}
	if t.ReportOnly {
		return "report-only target", false
	}
	if t.Protected && !allowProtected {
		reason := t.ProtectReason
		if reason == "" {
			reason = "device in use"
		}
		return "protected: " + reason, false
	}

	p := t.Resolved
	if p == "" {
		p = config.Expand(t.Path)
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "unresolvable path", false
	}
	p = filepath.Clean(abs)
	if p == "/" || p == filepath.VolumeName(p)+string(filepath.Separator) {
		return "refusing the filesystem root", false
	}

	if len(t.Guard.AllowedRoots) > 0 {
		inside := false
		for _, root := range t.Guard.AllowedRoots {
			root = config.Expand(root)
			if root == "" {
				continue
			}
			if a, err := filepath.Abs(root); err == nil {
				root = a
			}
			root = filepath.Clean(root)
			if p == root {
				return "refusing to remove an allowed root itself", false
			}
			if hasPrefixPath(p, root) {
				inside = true
				break
			}
		}
		if !inside {
			return "outside allowed roots", false
		}
	}

	if len(t.Guard.MustMatch) > 0 {
		base := filepath.Base(p)
		ok := false
		for _, want := range t.Guard.MustMatch {
			if base == want {
				ok = true
				break
			}
		}
		if !ok {
			return fmt.Sprintf("base name %q does not match rule", base), false
		}
	}
	for _, forbidden := range t.Guard.NeverDelete {
		if strings.Contains(p, forbidden) {
			return "path contains forbidden segment " + forbidden, false
		}
	}
	if t.Size <= 0 {
		return "already empty", false
	}
	return "", true
}

func hasPrefixPath(p, root string) bool {
	if p == root {
		return true
	}
	if !strings.HasPrefix(p, root) {
		return false
	}
	return strings.HasPrefix(p[len(root):], string(filepath.Separator))
}
