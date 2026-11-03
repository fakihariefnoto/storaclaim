// Package model defines the pure data types StoraClaim reasons about.
// Nothing here touches the filesystem.
package model

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"time"
)

// Risk says what is lost if a target is reclaimed.
type Risk int

const (
	// RiskSafe means the bytes regenerate from source with no user data lost.
	RiskSafe Risk = iota
	// RiskReview means the bytes regenerate, but only by re-downloading or
	// rebuilding something expensive.
	RiskReview
	// RiskDanger means user data may be lost. Never selected by default.
	RiskDanger
)

func (r Risk) String() string {
	switch r {
	case RiskSafe:
		return "safe"
	case RiskReview:
		return "review"
	case RiskDanger:
		return "danger"
	default:
		return "unknown"
	}
}

// ParseRisk parses a risk name.
func ParseRisk(s string) (Risk, bool) {
	switch s {
	case "safe":
		return RiskSafe, true
	case "review":
		return RiskReview, true
	case "danger":
		return RiskDanger, true
	default:
		return RiskSafe, false
	}
}

// Category groups targets by the ecosystem that owns them.
type Category string

// Category values name the ecosystem that owns a target.
const (
	CatApple       Category = "apple"
	CatFlutter     Category = "flutter"
	CatGo          Category = "go"
	CatNode        Category = "node"
	CatRust        Category = "rust"
	CatEditor      Category = "editor"
	CatAI          Category = "ai"
	CatReactNative Category = "reactnative"
	CatContainer   Category = "container"
	CatAndroid     Category = "android"
	CatPython      Category = "python"
	CatMisc        Category = "misc"
)

// AllCategories is the fixed display order.
var AllCategories = []Category{
	CatApple, CatEditor, CatAI, CatReactNative, CatFlutter, CatAndroid,
	CatNode, CatGo, CatRust, CatContainer, CatPython, CatMisc,
}

// Glyph is a single-width marker for the category, no Nerd Font required.
func (c Category) Glyph() string {
	switch c {
	case CatApple:
		return "⌬"
	case CatFlutter:
		return "◆"
	case CatGo:
		return "◇"
	case CatNode:
		return "⬢"
	case CatRust:
		return "⚙"
	case CatEditor:
		return "▤"
	case CatAI:
		return "✻"
	case CatReactNative:
		return "⬡"
	case CatContainer:
		return "◈"
	case CatAndroid:
		return "▣"
	case CatPython:
		return "⏣"
	default:
		return "•"
	}
}

// ParseCategory parses a category name.
func ParseCategory(s string) (Category, bool) {
	for _, c := range AllCategories {
		if string(c) == s {
			return c, true
		}
	}
	return "", false
}

// Platform says what a target builds for.
type Platform string

// Platform values say what a target builds for.
const (
	PlatIOS     Platform = "ios"
	PlatAndroid Platform = "android"
	PlatCross   Platform = "cross"
	PlatNone    Platform = "none"
)

// Badge is the row-size marker shown next to platform-bound targets.
func (p Platform) Badge() string {
	switch p {
	case PlatIOS:
		return "⌬ ios"
	case PlatAndroid:
		return "▣ android"
	case PlatCross:
		return "⇄ cross"
	default:
		return ""
	}
}

// Action says how bytes are reclaimed.
type Action int

const (
	// ActionDelete removes the tree.
	ActionDelete Action = iota
	// ActionCompact keeps data and reclaims slack (SQLite VACUUM, log truncate).
	ActionCompact
	// ActionPrune keeps N newest and removes the rest (versions, snapshots).
	ActionPrune
	// ActionDelegate hands off to the tool that owns the data (ocsa).
	ActionDelegate
)

func (a Action) String() string {
	switch a {
	case ActionDelete:
		return "delete"
	case ActionCompact:
		return "compact"
	case ActionPrune:
		return "prune"
	case ActionDelegate:
		return "delegate"
	default:
		return "unknown"
	}
}

// Guard is the validation contract a target must satisfy before anything is
// deleted. Rules declare it; the planner enforces it.
type Guard struct {
	AllowedRoots []string // resolved path must be under one of these
	MustMatch    []string // final path element must equal one of these
	NeverDelete  []string // refuse if the path contains any of these
	MaxDepth     int      // 0 means no extra limit
}

// Target is one reclaimable thing.
type Target struct {
	ID            string
	RuleID        string
	Category      Category
	Platform      Platform
	Risk          Risk
	Action        Action
	Path          string
	Resolved      string
	Size          int64
	Reclaimable   int64 // delegated targets only: what the owner can free
	Files         int64
	Modified      time.Time
	Title         string
	Hint          string
	Restore       string
	Kept          string // prune actions: which version survived
	Protected     bool
	ProtectReason string
	ReportOnly    bool // never acted on (sudo paths, signing material, delegated)
	DelegatedTo   string
	Guard         Guard
	ScanError     string
}

// MakeID returns a stable identifier from a rule and path.
func MakeID(ruleID, path string) string {
	sum := sha1.Sum([]byte(ruleID + "\x00" + path))
	return hex.EncodeToString(sum[:])[:12]
}

// Describe renders one-line context for logs and the audit trail.
func (t Target) Describe() string {
	return fmt.Sprintf("%s %s (%d bytes, %s)", t.Category, t.Path, t.Size, t.Risk)
}

// Disk is the volume state at scan time.
type Disk struct {
	Total int64 `json:"total"`
	Used  int64 `json:"used"`
	Free  int64 `json:"free"`
}

// Totals aggregates a report.
type Totals struct {
	Reclaimable int64 `json:"reclaimable"`
	Safe        int64 `json:"safe"`
	Review      int64 `json:"review"`
	Danger      int64 `json:"danger"`
	Delegated   int64 `json:"delegated"`
}

// CategoryTotal is one row of the dashboard.
type CategoryTotal struct {
	Category    Category `json:"category"`
	Size        int64    `json:"size"`
	Safe        int64    `json:"safe"`
	Review      int64    `json:"review"`
	Danger      int64    `json:"danger"`
	Protected   int64    `json:"protected"`
	Targets     int      `json:"targets"`
	SafeCount   int      `json:"safe_count"`
	ReviewCount int      `json:"review_count"`
	DangerCount int      `json:"danger_count"`
}

// Report is the result of a scan.
type Report struct {
	Schema      int             `json:"schema"`
	GeneratedAt time.Time       `json:"generated_at"`
	Roots       []string        `json:"roots"`
	Disk        Disk            `json:"disk"`
	Totals      Totals          `json:"totals"`
	Categories  []CategoryTotal `json:"categories"`
	Targets     []Target        `json:"targets"`
	DurationMS  int64           `json:"duration_ms"`
}

// Keep records what the device keeper resolved, for doctor and JSON output.
type Keep struct {
	IOSUDID          string `json:"ios_udid,omitempty"`
	IOSReason        string `json:"ios_reason,omitempty"`
	AVD              string `json:"avd,omitempty"`
	AVDReason        string `json:"avd_reason,omitempty"`
	Genymotion       string `json:"genymotion,omitempty"`
	GenymotionReason string `json:"genymotion_reason,omitempty"`
}
