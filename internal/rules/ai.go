package rules

import (
	"path/filepath"

	"github.com/fakihariefnoto/storaclaim/internal/model"
)

func init() {
	register(funcRule{"ai.claude", "Claude Code leftovers", model.CatAI, detectClaude})
	register(funcRule{"ai.codex", "Codex leftovers", model.CatAI, detectCodex})
	register(funcRule{"ai.pi", "pi agent leftovers", model.CatAI, detectPi})
	register(funcRule{"ai.misc", "Other agent caches", model.CatAI, detectAIMisc})
}

func detectClaude(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	out = c.Fixed(out, "ai.claude.downloads", "Claude Code installers", model.CatAI, model.PlatNone, model.RiskSafe, model.ActionDelete,
		c.HomePath(".claude", "downloads"), "Old installer payloads; re-downloaded on update", "claude update")
	out = c.Fixed(out, "ai.claude.telemetry", "Claude Code telemetry", model.CatAI, model.PlatNone, model.RiskSafe, model.ActionDelete,
		c.HomePath(".claude", "telemetry"), "Local telemetry spool", "none")
	out = c.Fixed(out, "ai.claude.backups", "Claude Code backups", model.CatAI, model.PlatNone, model.RiskReview, model.ActionDelete,
		c.HomePath(".claude", "backups"), "Editor backups from past sessions", "none")
	out = c.Fixed(out, "ai.claude.versions", "Claude Code versions", model.CatAI, model.PlatNone, model.RiskSafe, model.ActionPrune,
		c.HomePath(".local", "share", "claude"), "Installed versions; only the active one runs", "reinstall claude")

	// Transcripts are user data: danger, age-bounded, never auto-selected.
	projects := c.HomePath(".claude", "projects")
	maxAge := AgeDays("30d")
	if rc, ok := c.Cfg.Rules["ai.claude.projects"]; ok {
		if d := AgeDays(rc.MaxAge); d > 0 {
			maxAge = d
		}
	}
	if !Absent(projects) {
		for _, p := range subdirs(projects) {
			if !OlderThan(p, maxAge) {
				continue
			}
			t := T("ai.claude.projects", model.CatAI, model.PlatNone, model.RiskDanger, model.ActionPrune, p,
				"Claude transcripts "+filepath.Base(p), "Conversation history in plaintext, including anything pasted into prompts", "not recoverable")
			out = append(out, t)
		}
	}
	return out, nil
}

func detectCodex(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	root := c.HomePath(".codex")

	// Versioned standalone packages: keep the newest.
	packages := filepath.Join(root, "packages", "standalone")
	if prune, kept := PruneVersions(packages, 1); len(prune) > 0 {
		for _, p := range prune {
			t := T("ai.codex.packages", model.CatAI, model.PlatNone, model.RiskSafe, model.ActionPrune, p,
				"Codex package "+filepath.Base(p), "Older installed build; Codex runs the newest", "codex update")
			t.Kept = kept
			out = append(out, t)
		}
	}

	// SQLite databases: compact, do not delete.
	for _, name := range []string{"logs_2.sqlite", "thread_history_1.sqlite"} {
		p := filepath.Join(root, name)
		out = c.Fixed(out, "ai.codex.logdb", "Codex "+name, model.CatAI, model.PlatNone, model.RiskSafe, model.ActionCompact,
			p, "SQLite database with free pages; VACUUM keeps every row", "sqlite3 VACUUM")
	}

	maxAge := AgeDays("30d")
	if rc, ok := c.Cfg.Rules["ai.codex.sessions"]; ok {
		if d := AgeDays(rc.MaxAge); d > 0 {
			maxAge = d
		}
	}
	sessions := filepath.Join(root, "sessions")
	if !Absent(sessions) {
		for _, p := range subdirs(sessions) {
			if !OlderThan(p, maxAge) {
				continue
			}
			out = append(out, T("ai.codex.sessions", model.CatAI, model.PlatNone, model.RiskDanger, model.ActionPrune, p,
				"Codex session "+filepath.Base(p), "Rollout transcript: your prompts in plaintext", "not recoverable"))
		}
	}
	return out, nil
}

func detectPi(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	root := c.HomePath(".pi", "agent")
	if Absent(root) {
		return nil, nil
	}
	maxAge := AgeDays("30d")
	if rc, ok := c.Cfg.Rules["ai.pi.sessions"]; ok {
		if d := AgeDays(rc.MaxAge); d > 0 {
			maxAge = d
		}
	}
	sessions := filepath.Join(root, "sessions")
	for _, p := range subdirs(sessions) {
		if !OlderThan(p, maxAge) {
			continue
		}
		out = append(out, T("ai.pi.sessions", model.CatAI, model.PlatNone, model.RiskDanger, model.ActionPrune, p,
			"pi session "+filepath.Base(p), "Agent transcript; plaintext prompts", "not recoverable"))
	}
	out = c.Fixed(out, "ai.pi.logs", "pi logs", model.CatAI, model.PlatNone, model.RiskSafe, model.ActionDelete,
		filepath.Join(root, "logs"), "Agent logs", "none")
	out = c.Fixed(out, "ai.pi.cache", "pi cache", model.CatAI, model.PlatNone, model.RiskSafe, model.ActionDelete,
		filepath.Join(root, "cache"), "Agent cache", "none")
	return out, nil
}

func detectAIMisc(c *Ctx) ([]*model.Target, error) {
	var out []*model.Target
	out = c.Fixed(out, "ai.kilo.db", "Kilo session database", model.CatAI, model.PlatNone, model.RiskReview, model.ActionCompact,
		c.HomePath(".local", "share", "kilo", "kilo.db"), "SQLite database; VACUUM keeps every row", "sqlite3 VACUUM")
	out = c.Fixed(out, "ai.gemini.cache", "Gemini cache", model.CatAI, model.PlatNone, model.RiskSafe, model.ActionDelete,
		c.HomePath(".gemini", "antigravity"), "Agent cache", "none")
	out = c.Fixed(out, "ai.codeium.cache", "Codeium cache", model.CatAI, model.PlatNone, model.RiskSafe, model.ActionDelete,
		c.HomePath(".codeium", "windsurf"), "Agent cache", "none")
	return out, nil
}

func subdirs(dir string) []string {
	matches, err := filepath.Glob(filepath.Join(dir, "*"))
	if err != nil {
		return nil
	}
	return matches
}
