# StoraClaim GUI — macOS menu bar app

Status: Phases 0–2 implemented (SwiftPM app, 58 core tests, packaged
`gui/dist/StoraClaim.app`; verified against a real `storaclaim scan --json`).
Redesigned popover UI (warm palette, ink CTA, compact risk bars) and added
durable **History** screen merged from trash manifests + local log, showing
Undoable / Restored / Permanently deleted / Compacted / Failed entries.
Phase 3 polish (icon, launch at login, notarized DMG) pending.
Workspace: `~/Projects/fakih.net/storaclaim/gui` (inside the storaclaim repo,
built from the root with `make gui-app`).
Engine: existing `storaclaim` CLI (`~/Projects/fakih.net/storaclaim`).

## 1. Decision

Build a native macOS menu bar app in **Swift 6 + SwiftUI**, using an AppKit
`NSStatusItem` and `NSPopover`, as a thin GUI over the existing `storaclaim`
CLI.

Why Swift instead of Rust/egui:

- Xcode 26.6 and Swift 6.3.3 already installed. `swift build` is fast and uses
  little extra disk; no Rust toolchain, crate downloads, or `target/` tree.
- Native status item, popover, materials, keyboard, VoiceOver, and Settings
  behavior come for free.
- No runtime to bundle; release app is a few MB.
- The real work is presentation + process orchestration, not pixel drawing.
- One language gap (Go CLI -> Swift UI) is bridged by the existing stable
  `scan --json` schema v1.

The GUI does **not** reimplement scanning, guards, or deletion. Every mutation
goes through the CLI so safety rules, trash layout, and manifests stay in one
place.

## 2. Scope

### v1 (MVP)

Click the menu bar icon -> popover with live/cached stats:

- Disk gauge: used / total, percent used, free.
- Reclaimable headline: total, target count, split by `safe`, `review`,
  `danger`; show `delegated` when non-zero.
- Category breakdown: glyph, size, safe/review/danger counts per ecosystem.
- Target list sorted by size: size, risk, title, `~` path; expandable row
  with hint, files, modified age, restore command, protection/delegation
  reason, scan error.
- Last scan time + duration, refresh button, scan-now action.
- Actions: **Claim safe now**, claim individual safe/review targets, restore
  sessions, open config, settings, quit.
- States: never scanned, scanning, stale cache, CLI missing, invalid JSON,
  scan failure, nothing selected.
- Menu bar icon-only by default; optional setting to show reclaimable bytes
  (e.g. `17.9G`) in the status item title.

### Not in v1

- Own scan engine or filesystem deletion.
- GUI editor for `config.yaml` (open file in default editor instead).
- Claiming `danger` targets (visible in list, action disabled).
- Scheduled background scanning, history charts, App Store sandbox build.
- Telemetry or network access.

## 3. Data contract

Single source of truth: `storaclaim scan --json` (schema v1, implemented in
`internal/render/json.go`).

```
ScanReport
  schema: Int                  // require 1; reject unknown versions clearly
  generated_at: Date
  roots: [String]
  disk: { total, used, free: Int64 }
  totals: { reclaimable, safe, review, danger, delegated: Int64 }
  categories: [{ category, size, safe, review, danger, protected,
                 targets, safe_count, review_count, danger_count }]
  targets: [{ id, rule, category, platform?, risk, action, path, bytes,
              reclaimable_bytes?, files, modified?, title, hint, restore?,
              protected?, protect_reason?, report_only?, delegated_to?,
              scan_error? }]
  duration_ms: Int64
```

Implementation notes:

- Explicit `CodingKeys` matching snake_case; avoid relying on automatic
  key conversion.
- Go `time.Time` emits RFC3339 with optional fractional seconds
  (`2026-12-21T04:19:52.476944Z`). Swift's `.iso8601` strategy rejects
  fractional seconds; write a tolerant ISO8601 decoder and cover both forms
  in tests.
- `modified` is omitted when zero; decode as optional.
- Format bytes with the same algorithm as `internal/render/humanize.go`
  (`1024` base, one decimal, `K/M/G/T/P/E`) so CLI and GUI agree.
- Target IDs come from `sha1(ruleID + "\0" + path)[:12]`, stable across
  scans. The GUI passes IDs to `clean --id`; the CLI re-scans and re-validates
  them against guards before touching anything.
- Cached report is display-only. Never use cached sizes to authorize an
  action.
- Read session history (Phase 2) from
  `<trash.dir>/<session>/manifest.json`, shape `model.Manifest`:
  `{version, session, created, entries:[{id, rule_id, path, trash, bytes,
  action, risk, kept?, outcome, error?}]}`. Trash dir defaults to
  `~/.Trash/StoraClaim`, overridden by `trash.dir` in
  `~/.config/storaclaim/config.yaml`.

## 4. CLI integration

Current environment: `storaclaim` is not on `PATH`; repo binary exists at
`~/Projects/fakih.net/storaclaim/storaclaim` (v14f1034-dirty), user config and
one trash session exist. GUI must not assume a login-shell `PATH`.

### Binary resolution order

1. Explicit path saved in Settings (validate executable + `version` works).
2. Bundled helper binary inside `Contents/Helpers` (future option).
3. Standard install locations: `/opt/homebrew/bin/storaclaim`,
   `/usr/local/bin/storaclaim`, `~/.local/bin/storaclaim`,
   `~/go/bin/storaclaim`.
4. Cached result of `$SHELL -lc 'command -v storaclaim'`.
5. Fail with actionable message + "Choose binary…" button in Settings.

Spawn with an explicit environment: preserve `HOME`, `USER`, `LOGNAME`,
`TMPDIR`; set `PATH` containing Homebrew, `/usr/local/bin`, and system dirs;
set `NO_COLOR=1`. `scan --json` does not prompt, so no TTY needed.

### Commands

| GUI action | CLI invocation | Guard in GUI |
|---|---|---|
| Scan / refresh | `storaclaim scan --json` | none; one scan at a time |
| Claim safe now | `storaclaim clean --safe-only --apply --yes` | confirmation sheet with count + bytes |
| Claim one target | `storaclaim clean --apply --yes --id <id>` | target must be safe/review, not protected/report-only/delegated; confirmation sheet |
| Restore latest | `storaclaim restore --session latest` | confirmation sheet |
| Restore session | `storaclaim restore --session <id>` | confirmation sheet |
| List sessions | read `manifest.json` files (read-only) | none |
| Doctor (settings) | `storaclaim doctor` | display only |
| Version check | `storaclaim version` | used by binary locator |

Hard rules:

- Never pass `--ignore-lock`.
- Never claim protected, report-only, or delegated targets.
- Never claim `danger` in v1.
- `--yes` is passed only after the GUI's own confirmation; because `--yes`
  skips the CLI's typed `RECLAIM` prompt, the GUI must own that gate for any
  later danger support.
- Clean and restore always re-scan inside the CLI. If a target changed or
  vanished, surface the CLI error and refresh.

### Scan lifecycle

- Show cached report immediately on popover open (`~/Library/Application
  Support/StoraClaim/report.json`, written atomically with fetch timestamp).
- Trigger scan on launch and on popover open when cache is older than the
  configured interval (default 15 min; options: 5m / 15m / 1h / manual).
- Coalesce overlapping requests; allow cancel (terminate process) for long
  first scans.
- After any clean/restore, trigger a fresh scan.
- Decode/process work off the main actor; UI state on `@MainActor`.

## 5. Architecture

```
SwiftUI Views
    |
    v
@MainActor @Observable AppModel
    |                         \
    v                          v
actor StoraClaimCLI        ReportStore (Application Support)
    |
    v
ProcessRunner (Foundation.Process, actor) ---> storaclaim CLI
```

- **App shell**: pure AppKit `@main` entry (`NSApplication.shared` +
  `AppDelegate`, no SwiftUI `App`/Scene). `AppDelegate` sets activation policy
  `.accessory`, installs a minimal main menu (Edit copy/paste, Cmd+W for
  Settings), and creates `StatusItemController` (NSStatusItem + NSPopover
  hosting SwiftUI `PopoverRootView`). Right-click NSMenu: Show Stats, Scan
  Now, Open Config File…, Settings…, Quit.
- **Settings window**: owned by `SettingsWindowController` (NSWindow +
  `NSHostingController(SettingsView)`), opened from popover menu or
  right-click menu. No Settings scene/selector indirection.
- **Why NSStatusItem + NSPopover over `MenuBarExtra`**: reliable left-click
  popover plus right-click menu, dynamic status title, explicit sizing, and
  `.transient` dismissal. `LSUIElement = true` in Info.plist; also set
  `.accessory` programmatically so `swift run` works without a bundle.
- **Popover**: fixed 390×540pt, scrollable body. Confirmations replace the
  body with an inline confirmation panel (Cancel / Confirm); an outside click
  closes the popover without executing anything.
- **Process execution**: `Process` with separate pipes for stdout/stderr read
  concurrently (avoid pipe-buffer deadlock). Actor isolates `Process`
  handles for Swift 6 strict concurrency. Capture exit code; include trimmed
  stderr in errors. Cap output size. Cancellation terminates the child.
- **Caching**: last successful report only; load at launch; atomic writes;
  corrupted cache falls back to "no report yet".
- **Preferences**: `UserDefaults` — CLI path override, refresh interval,
  show-bytes-in-menu-bar, confirm-before-restore, launch at login
  (`SMAppService.mainApp`, Phase 3).
- **No third-party dependencies.**

### Project layout

```
gui/
├── Package.swift
├── Sources/StoraClaimCore/              # library target, tested
│   ├── Models/{ScanReport,SessionManifest,History}.swift
│   ├── Services/{ProcessRunner,StoraClaimCLI,CLILocator,ReportStore,SessionStore,
│   │             ActionHistoryStore,PreferencesStore}.swift
│   ├── State/AppModel.swift
│   └── Support/{ByteFormat,JSONCoding}.swift
├── Sources/StoraClaimGUI/               # executable target
│   ├── App/{StoraClaimGUIApp,AppDelegate,StatusItemController,SettingsWindowController}.swift
│   ├── Support/{Theme,AppActions}.swift
│   └── Views/{PopoverRootView,ReclaimSummaryView,CategoryBreakdownView,TargetListView,
│              ClaimConfirmView,HistoryPanel,SettingsView,Components}.swift
├── Tests/StoraClaimCoreTests/           # 58 Swift Testing tests
│   ├── Fixtures/{scan-v1,manifest}.json
│   ├── ScanReportDecodingTests.swift
│   ├── ByteFormatTests.swift
│   ├── CLILocatorTests.swift
│   ├── ProcessRunnerTests.swift
│   ├── CommandBuilderTests.swift
│   ├── SessionStoreTests.swift
│   ├── HistoryTests.swift
│   └── AppModelTests.swift
├── Resources/Info.plist                 # AppIcon.icns in Phase 3
├── scripts/package.sh
├── Makefile                             # also called from repo root: make gui-*
├── README.md
└── PLAN.md
```

Root `Makefile` targets: `gui-app` (alias `gui`), `gui-build`, `gui-test`,
`gui-run`, `gui-clean` — all delegate to `make -C gui ...`.

Use SwiftPM only (no committed `.xcodeproj`, no XcodeGen dependency; `open
Package.swift` still opens in Xcode). Build output is small and fits the
existing Swift toolchain. Minimum deployment target: macOS 14 (gives
`@Observable`, modern Swift concurrency, `SMAppService`).

## 6. Popover design

```
+--------------------------------------------------+
|  storaclaim                                 ...  |
|  ████████████████████████░░░░░░  430G / 460G 93% |
|  free 30G                                        |
|                                                  |
|  28 targets can give back 40.6G                  |
|  ● safe 17.9G    ◐ review 22.7G    ○ danger 1.2G |
|                                                  |
|  [ Claim safe now · 17.9G ]                      |
|                                                  |
|  BY ECOSYSTEM                                    |
|  ⌬ apple       18.2G   4 safe  6 review  1 danger|
|  ◆ flutter     12.1G   8 safe  3 review          |
|  ...                                             |
|                                                  |
|  TARGETS                            [All|Safe|Rev]|
|  ● 12.4G  Android Gradle caches          review  |
|      ~/.gradle/caches                            |
|  ✓ 6.1G   Xcode DerivedData               safe   |
|      ~/Library/Developer/Xcode/DerivedData       |
|  ...                                             |
|                                                  |
|  Scanned 2m ago · 4.1s             [Refresh]     |
+--------------------------------------------------+
```

Visual language mirrors the TUI:

- Risk colors: safe green, review amber, danger red. Always paired with text
  or icon, never color alone.
- Category glyphs from the CLI contract (`⌬ ◆ ◇ ⬢ ⚙ ▤ ✻ ⬡ ◈ ▣ ⏣ •`), with
  SF Symbol fallback if a glyph fails to render.
- Monospaced digits for all sizes; `.regularMaterial`-compatible background;
  adapts to light/dark, Reduce Transparency, Increase Contrast.
- Target row expands inline: title, full `~` path, files, age, hint, restore
  command, protected/delegated/report-only badges, scan error. Claim button
  only on safe/review actionable targets.
- Footer shows relative age and scan duration; stale data (older than
  threshold) shows a subtle "stale" marker while a refresh is running.
- Empty/first-run state: "No scan yet" + Scan Now; if no config file exists,
  offer "Open Terminal setup (`storaclaim init`)" or run CLI init with a
  config path hint.
- Errors appear as a dismissible banner at the top with the CLI's message and
  a retry button; cached stats stay visible.

## 7. Safety and privacy

- Local-only: no network calls, no analytics.
- Non-sandboxed app (App Sandbox blocks spawning the CLI and reading
  `~/.config` / `~/.Trash`). Distribute outside the Mac App Store as a
  Developer ID signed, hardened-runtime, notarized DMG/zip.
- Read-only until confirmed: scan is read-only; clean/restore require explicit
  confirmation showing target count and bytes; no auto-clean.
- Respect CLI's protection model: protected device rows and report-only rows
  are informational. Never invoke `--ignore-lock`.
- Do not shell out through `/bin/sh -c` for normal operations; build argument
  arrays. Open config via `NSWorkspace.open`; never pass user paths as flags
  without validation.
- Redact or keep paths local; cached report lives in the user's Application
  Support with user-only permissions.

## 8. Distribution and dev setup

- From repo root: `make gui-build` -> `swift build`; `make gui-run` ->
  `swift run StoraClaimGUI`; `make gui-app` -> packaged app. Inside `gui/`:
  `make build`, `make run`, `make app`.
- `gui/scripts/package.sh` builds the release binary, assembles
  `gui/dist/StoraClaim.app/Contents/{MacOS,Resources,Info.plist}`, copies
  `Resources/AppIcon.icns` when present, and ad-hoc signs by default.
  Set `SIGN_IDENTITY` to codesign with Developer ID + hardened runtime.
  `Info.plist`: `LSUIElement=YES`, bundle id `net.fakih.storaclaim`, name
  `StoraClaim`, minimum macOS 14.
- `scripts/notarize.sh` (Phase 3): `notarytool submit --wait`, staple,
  `create-dmg` (already installed).
- Homebrew cask (later) depends on formula `storaclaim`; app finds CLI at
  Homebrew path.
- Dev prerequisite: get CLI on `PATH` or set binary path in Settings. Today
  repo binary works via Settings override; for normal use run
  `make install` in `../storaclaim` or install via Homebrew.
- Launch at login via `SMAppService.mainApp.register()` (Phase 3, requires
  proper app bundle).

## 9. Testing

- Fixtures captured from real `storaclaim scan --json` (one rich report, one
  minimal report, one with protected + delegated + report-only + scan error).
- Decoding: snake_case, optional fields, RFC3339 with and without fractional
  seconds, schema version rejection.
- Byte formatting parity with Go `render.Bytes` (including `17.9G` style, no
  space for K/M/G, space for `B` — match Go behavior exactly).
- Command builder: exact argv for safe claim, single id claim, restore;
  regression test that `--ignore-lock` can never be produced.
- CLI locator order with temporary fake executables.
- `ProcessRunner`: stdout/stderr capture, non-zero exit, cancellation.
- `AppModel` with mocked CLI service: cache load, refresh success/failure,
  overlapping scan coalescing, confirmation gating, post-clean refresh.
- Manual smoke checklist: Finder launch, `PATH`-less environment, outside
  click dismisses popover but not confirmation, VoiceOver labels.

## 10. Milestones

### Phase 0 — Skeleton (0.5 day) — done

- `git init`, `Package.swift`, SwiftUI app + AppDelegate + status item,
  empty popover opens on click, right-click menu shows Quit.
- `gui/scripts/package.sh` produces launchable `.app`; verify `LSUIElement`.
- Verify `swift run` works without bundle.

Done when: clicking menu bar icon toggles popover; no Dock icon; `swift test`
runs (even with 1 placeholder test).

### Phase 1 — Read-only stats MVP (1–2 days) — done

- `ScanReport` models + decoding tests + fixtures.
- `ProcessRunner`, `StoraClaimCLI.scan`, `CLILocator` + Settings override.
- `ReportStore` cache + `AppModel` scan lifecycle + stale refresh.
- Popover UI: disk gauge, reclaim summary, category breakdown, target list,
  error/empty/scanning states, footer refresh.
- Settings window: CLI binary path, refresh interval, show bytes in menu bar.

Done when: launch -> cached stats show instantly -> refresh updates from a
real `storaclaim scan --json`; missing CLI gives actionable error; tests pass.

### Phase 2 — Safe actions and restore (1–2 days) — done

- Confirmation sheet and `clean --safe-only --apply --yes`; progress
  indicator (best-effort line parsing; indeterminate is acceptable); refresh
  after.
- Per-target claim for safe/review with confirmation; danger disabled.
- History screen merges trash manifests with a durable local log; shows
  Undoable / Restored / Permanently deleted / Compacted / Failed entries with
  All / Undoable / Deleted filters. Restore only available for undoable
  entries; confirm; refresh.
- Right-click quick actions; post-action refresh; error handling.
- Optional: local notification when long scan/clean finishes.

Done when: claiming safe targets moves bytes via CLI and GUI reflects new
sizes; restore puts them back; no path bypasses confirmation.

### Phase 3 — Polish and release (1 day) — pending

- App icon, status icon, empty/loading/error polish, accessibility pass.
- Launch at login, notarization + DMG, README with install/dev instructions.
- Optional CLI improvements in the same repo: `storaclaim sessions --json`
  and machine-readable progress events to replace text parsing.
- Optional later: typed-`RECLAIM` danger flow, menu bar sparkline/history,
  bundled CLI helper.

## 11. Open decisions (defaults chosen, easy to change)

- Product name `StoraClaim`, bundle id `net.fakih.storaclaim`.
- Popover 400×620pt; menu bar icon only by default.
- Refresh interval default 15 minutes, scan on popover open when stale.
- GUI lives under `gui/` in the storaclaim repo; root `make gui-app` builds it.
- CLI stays external dependency in v1 (Homebrew cask `depends_on` formula);
  bundling a copy inside the app is a later distribution choice.
