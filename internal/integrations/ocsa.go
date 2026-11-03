// Package integrations delegates to tools that already own a data model.
// ocsa owns OpenCode's SQLite storage; StoraClaim only reports and hands off.
package integrations

import (
	"context"
	"encoding/json"
	"os/exec"
	"time"

	"github.com/fakihariefnoto/storaclaim/internal/config"
	"github.com/fakihariefnoto/storaclaim/internal/model"
)

// Status is what an external tool reported.
type Status struct {
	Name      string
	Available bool
	Version   string
	Reason    string
}

type ocsaStatus struct {
	DataDir     string   `json:"data_dir"`
	Database    string   `json:"database"`
	Bytes       int64    `json:"bytes"`
	LiveBytes   int64    `json:"live_bytes"`
	FrozenBytes int64    `json:"frozen_bytes"`
	Reclaimable int64    `json:"reclaimable_bytes"`
	Open        bool     `json:"open"`
	Writing     bool     `json:"writing"`
	SafeToRun   bool     `json:"safe_to_run"`
	Holders     []string `json:"holders"`
	WALBytes    int64    `json:"wal_bytes"`
}

// OCSA probes the ocsa binary and returns a delegated target plus its status.
func OCSA(ctx context.Context, cfg *config.Config) (*model.Target, Status) {
	bin := cfg.Integrations.OCSABinary
	if cfg.Integrations.OCSA == "never" {
		return nil, Status{Name: "ocsa", Available: false, Reason: "disabled in config"}
	}
	path, err := exec.LookPath(bin)
	if err != nil {
		return nil, Status{Name: "ocsa", Available: false, Reason: "not installed"}
	}

	runCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(runCtx, path, "status", "--json").Output()
	if err != nil {
		return nil, Status{Name: "ocsa", Available: true, Reason: "status failed: " + err.Error()}
	}
	var st ocsaStatus
	if err := json.Unmarshal(out, &st); err != nil {
		return nil, Status{Name: "ocsa", Available: true, Reason: "unexpected output: " + err.Error()}
	}
	if st.DataDir == "" {
		return nil, Status{Name: "ocsa", Available: true, Reason: "no data dir reported"}
	}

	risk := model.RiskSafe
	hint := "Managed by ocsa: it vacuums the database in place, losing nothing"
	if !st.SafeToRun {
		risk = model.RiskReview
		hint = "OpenCode is running" + holderSuffix(st.Holders) + "; ocsa can still vacuum safely"
	}
	t := &model.Target{
		ID:          model.MakeID("ai.opencode.delegated", st.DataDir),
		RuleID:      "ai.opencode.delegated",
		Category:    model.CatAI,
		Platform:    model.PlatNone,
		Risk:        risk,
		Action:      model.ActionDelegate,
		Path:        st.DataDir,
		Resolved:    st.DataDir,
		Size:        st.Bytes,
		Reclaimable: st.Reclaimable,
		Title:       "OpenCode (managed by ocsa)",
		Hint:        hint,
		Restore:     "n/a - ocsa vacuums in place, no data lost",
		ReportOnly:  true,
		DelegatedTo: "ocsa",
	}
	return t, Status{Name: "ocsa", Available: true, Version: path}
}

func holderSuffix(holders []string) string {
	if len(holders) == 0 {
		return ""
	}
	s := " ("
	for i, h := range holders {
		if i > 0 {
			s += ", "
		}
		s += h
	}
	return s + ")"
}
