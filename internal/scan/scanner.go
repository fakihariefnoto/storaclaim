// Package scan orchestrates detection and sizing.
package scan

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"time"

	"github.com/fakihariefnoto/storaclaim/internal/config"
	"github.com/fakihariefnoto/storaclaim/internal/devices"
	"github.com/fakihariefnoto/storaclaim/internal/integrations"
	"github.com/fakihariefnoto/storaclaim/internal/model"
	"github.com/fakihariefnoto/storaclaim/internal/rules"
)

// Phase is the stage a progress event belongs to.
type Phase string

// Phase values label scan progress events.
const (
	PhaseDiscover Phase = "discover"
	PhaseSize     Phase = "size"
	PhaseDone     Phase = "done"
)

// Event is one progress update.
type Event struct {
	Phase   Phase
	Done    int
	Total   int
	Message string
	Target  *model.Target
}

// Options controls a scan.
type Options struct {
	Config      *config.Config
	Roots       []string
	Categories  []model.Category
	Platforms   []model.Platform
	MinSize     int64
	Depth       int
	Concurrency int
	NoCache     bool
}

// Scanner runs detection and sizing.
type Scanner struct {
	opts Options
	cfg  *config.Config
	keep *devices.Keeper
}

// New returns a scanner for cfg.
func New(opts Options) *Scanner {
	cfg := opts.Config
	if cfg == nil {
		cfg, _ = config.Load()
	}
	if opts.MinSize == 0 && cfg != nil {
		opts.MinSize, _ = cfg.MinSizeBytes()
	}
	if opts.Depth == 0 && cfg != nil {
		opts.Depth = cfg.Depth
	}
	if opts.Concurrency <= 0 {
		opts.Concurrency = minInt(runtime.NumCPU()*2, 12)
	}
	return &Scanner{opts: opts, cfg: cfg}
}

// Keep returns the resolved keep-list (available after Run).
func (s *Scanner) Keep() *devices.Keeper { return s.keep }

// Run performs the scan, emitting progress to emit when it is not nil.
func (s *Scanner) Run(ctx context.Context, emit func(Event)) (*model.Report, error) {
	start := time.Now()
	rules.ResetFSMemo()
	send := func(e Event) {
		if emit != nil {
			emit(e)
		}
	}

	home, _ := os.UserHomeDir()
	roots := s.opts.Roots
	if len(roots) == 0 {
		roots = s.cfg.Roots
	}
	// Keep roots that exist and are absolute.
	var clean []string
	for _, r := range roots {
		r = config.Expand(r)
		if r == "" {
			continue
		}
		if abs, err := filepath.Abs(r); err == nil {
			r = abs
		}
		if st, err := os.Stat(r); err == nil && st.IsDir() {
			clean = append(clean, r)
		}
	}

	s.keep = devices.Resolve(ctx, s.cfg)
	rctx := &rules.Ctx{
		Context: ctx,
		Home:    home,
		Roots:   clean,
		Depth:   s.opts.Depth,
		Cfg:     s.cfg,
		Keep:    s.keep,
	}

	active := rules.ByCategory(s.opts.Categories)
	total := len(active)
	send(Event{Phase: PhaseDiscover, Total: total})

	var found []*model.Target
	for i, r := range active {
		if !s.cfg.RuleEnabled(r.ID()) {
			send(Event{Phase: PhaseDiscover, Done: i + 1, Total: total, Message: r.ID() + " (disabled)"})
			continue
		}
		targets, err := r.Detect(rctx)
		if err != nil {
			send(Event{Phase: PhaseDiscover, Done: i + 1, Total: total, Message: r.ID() + ": " + err.Error()})
			continue
		}
		for _, t := range targets {
			if len(s.opts.Platforms) > 0 && t.Platform != model.PlatNone && !containsPlatform(s.opts.Platforms, t.Platform) {
				continue
			}
			found = append(found, t)
		}
		send(Event{Phase: PhaseDiscover, Done: i + 1, Total: total, Message: r.ID()})
	}

	// Delegated tools: reported, never touched.
	if len(s.opts.Categories) == 0 || containsCategory(s.opts.Categories, model.CatAI) {
		if t, st := integrations.OCSA(ctx, s.cfg); t != nil {
			found = append(found, t)
		} else {
			_ = st // not installed: nothing to show, doctor reports it
		}
	}

	send(Event{Phase: PhaseSize, Total: len(found)})
	s.sizeAll(ctx, found, send)

	var out []*model.Target
	for _, t := range found {
		if t.Protected || t.ReportOnly || t.Risk == model.RiskDanger {
			// Always show these: protection and risk are the point.
			out = append(out, t)
			continue
		}
		if s.opts.MinSize > 0 && t.Size < s.opts.MinSize {
			continue
		}
		out = append(out, t)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Size != out[j].Size {
			return out[i].Size > out[j].Size
		}
		return out[i].Path < out[j].Path
	})

	totalBytes, used, free := Disk(home)
	valueTargets := make([]model.Target, len(out))
	for i, t := range out {
		valueTargets[i] = *t
	}
	report := &model.Report{
		Schema:      1,
		GeneratedAt: time.Now().UTC(),
		Roots:       clean,
		Disk:        model.Disk{Total: totalBytes, Used: used, Free: free},
		Targets:     valueTargets,
		DurationMS:  time.Since(start).Milliseconds(),
	}
	aggregate(report)
	send(Event{Phase: PhaseDone, Total: len(out), Done: len(out)})
	return report, nil
}

func (s *Scanner) sizeAll(ctx context.Context, targets []*model.Target, send func(Event)) {
	cache := loadCache()
	defer cache.save()
	var wg sync.WaitGroup
	sem := make(chan struct{}, s.opts.Concurrency)
	var mu sync.Mutex
	done := 0
	for _, t := range targets {
		if t.Action == model.ActionDelegate {
			continue // sized by the owning tool
		}
		wg.Add(1)
		go func(t *model.Target) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if err := ctx.Err(); err != nil {
				return
			}
			raw := t.Path
			expanded := config.Expand(raw)
			resolved, err := filepath.EvalSymlinks(expanded)
			if err != nil {
				resolved = expanded
			}
			t.Resolved = resolved
			var mod time.Time
			if st, err := os.Stat(resolved); err == nil {
				t.Modified = st.ModTime()
				mod = st.ModTime()
			}
			if size, ok := cache.get(resolved, mod); ok && !s.opts.NoCache {
				t.Size, t.Files = size.Bytes, size.Files
			} else {
				size, err := Measure(ctx, resolved)
				if err != nil {
					t.ScanError = err.Error()
				}
				t.Size = size.Bytes
				t.Files = size.Files
				if t.ScanError == "" {
					cache.put(resolved, mod, size)
				}
			}
			mu.Lock()
			done++
			current := done
			mu.Unlock()
			send(Event{Phase: PhaseSize, Done: current, Total: len(targets), Target: t})
		}(t)
	}
	wg.Wait()
}

func aggregate(r *model.Report) {
	byCat := map[model.Category]*model.CategoryTotal{}
	for _, t := range r.Targets {
		ct := byCat[t.Category]
		if ct == nil {
			ct = &model.CategoryTotal{Category: t.Category}
			byCat[t.Category] = ct
		}
		ct.Targets++
		ct.Size += t.Size
		switch t.Risk {
		case model.RiskSafe:
			ct.Safe += t.Size
			ct.SafeCount++
			if !t.Protected && !t.ReportOnly {
				r.Totals.Safe += t.Size
			}
		case model.RiskReview:
			ct.Review += t.Size
			ct.ReviewCount++
			if !t.Protected && !t.ReportOnly {
				r.Totals.Review += t.Size
			}
		case model.RiskDanger:
			ct.Danger += t.Size
			ct.DangerCount++
			r.Totals.Danger += t.Size
		}
		if t.Protected {
			ct.Protected += t.Size
		}
		if t.Action == model.ActionDelegate {
			r.Totals.Delegated += t.Reclaimable
		}
	}
	r.Totals.Reclaimable = r.Totals.Safe + r.Totals.Review
	for _, cat := range model.AllCategories {
		if ct := byCat[cat]; ct != nil {
			r.Categories = append(r.Categories, *ct)
		}
	}
}

func containsPlatform(list []model.Platform, p model.Platform) bool {
	for _, x := range list {
		if x == p || x == model.PlatCross {
			return true
		}
	}
	return false
}

func containsCategory(list []model.Category, c model.Category) bool {
	for _, x := range list {
		if x == c {
			return true
		}
	}
	return false
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
