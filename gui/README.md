# StoraClaim GUI

A native macOS menu bar app for [storaclaim](https://github.com/fakihariefnoto/storaclaim) — see what developer storage can be reclaimed without leaving your menu bar.

Click the drive icon to open a popover with disk usage, reclaimable totals, a risk breakdown (safe / review / danger), ecosystem bars, and every target with its path, size, and explanation. Claim safe storage in one click, claim individual safe or review targets, and review action history showing what is still undoable and what has been permanently deleted.

The app is a thin SwiftUI front-end. Scanning, safety guards, trash moves, and restores are all performed by the `storaclaim` CLI. OpenCode's SQLite storage is delegated to [ocsa](https://github.com/fakihariefnoto/ocsa) — reported in the same stats, never touched by the app or `storaclaim`.

## Install

### 1. Install the CLI first

The GUI needs `storaclaim` with `scan --json` schema v1.

With Homebrew:

```sh
brew install fakihariefnoto/tap/storaclaim
```

Or with Go:

```sh
go install github.com/fakihariefnoto/storaclaim@latest
```

Check that it works:

```sh
storaclaim version
```

If this is your first time, create a config by running `storaclaim init` (or just run `storaclaim` to open the TUI walkthrough). The CLI writes `~/.config/storaclaim/config.yaml`.

### Optional: install ocsa for OpenCode

If you use [OpenCode](https://opencode.ai), install [ocsa](https://github.com/fakihariefnoto/ocsa) (OpenCode Storage Analytics) so storaclaim can report OpenCode's reclaimable SQLite storage in the GUI:

```sh
brew tap fakihariefnoto/tap
brew install fakihariefnoto/tap/ocsa
```

Or with Go:

```sh
go install github.com/fakihariefnoto/ocsa@latest
```

`ocsa` is optional; without it, everything else works and the OpenCode row is simply omitted.

### 2. Install StoraClaim GUI

Requirements: macOS 14 Sonoma or newer, and Xcode / Swift 6 command line tools to build from source. Prebuilt and notarized releases are planned.

The GUI lives under `gui/` in the [storaclaim](https://github.com/fakihariefnoto/storaclaim) repository. Build from the repo root:

```sh
git clone https://github.com/fakihariefnoto/storaclaim.git
cd storaclaim
make gui-app
cp -R gui/dist/StoraClaim.app /Applications/
open /Applications/StoraClaim.app
```

Or build from inside `gui/` with `make app`.

The app lives only in the menu bar (no Dock icon). On first launch it loads the last cached scan or starts a background scan.

If the CLI is not detected automatically, open the popover menu `⋯` → **Settings…** → set **Binary path** to your `storaclaim` executable and press **Test**. Empty auto-detects in this order:

1. Homebrew and standard bins (`/opt/homebrew/bin`, `/usr/local/bin`)
2. `~/.local/bin`, `~/go/bin`
3. Your login shell's `PATH`

For development without packaging, from the repo root:

```sh
make gui-run
```

## Using the popover

Click the menu bar icon for stats. Right-click for quick actions: Show Stats, Scan Now, Open Config File…, Settings…, Quit.

| Area | What it shows / does |
|---|---|
| **Header** | Last update age, scan duration, scan status. Icons: History, Scan now, More menu. |
| **Reclaimable card** | Big reclaimable total, disk usage ring, safe / review / danger split, and **Claim safe storage**. |
| **Ecosystems** | Per-category sizes with a proportional safe / review / danger bar. |
| **Targets** | Filter `All / Safe / Review`. Click a row to expand details (hint, path, files, modified age, restore command, protection or delegation reason, scan error). |
| **History** | Every clean session with `All / Undoable / Deleted` filters and per-entry status. |

### Actions

- **Claim safe storage** — asks for confirmation, then runs `storaclaim clean --safe-only --apply --yes`. Moves only safe-risk targets.
- **Claim…** on a target — safe and review targets only. Protected, report-only, delegated, danger-risk, and scan-error targets are never claimable from the app.
- **Restore** — only available for history sessions that still have undoable entries. Confirmation shows the restorable count and bytes, then runs `storaclaim restore --session <id>`.
- **Scan now** — runs `storaclaim scan --json` in the background. Overlapping scans coalesce.

## History: undoable vs permanently deleted

History merges live manifests from the trash directory (`~/.Trash/StoraClaim/*/manifest.json`, or `trash.dir` from config) with a local log at `~/Library/Application Support/StoraClaim/history.json`.

| Status | Meaning | Restorable? |
|---|---|---|
| **Undoable** | Entry is still in StoraClaim trash and can be moved back. | Yes |
| **Restored** | Entry was moved back to its original path. | Already restored |
| **Permanently deleted** | Entry was purged or removed from trash and the original path is gone. | No |
| **Compacted** | Database was compacted in place; no trash copy exists. | No |
| **Failed** | Clean failed for this entry; error is shown. | No |
| **Skipped** | Entry was not acted on by the CLI. | No |

- A session shows a **Restore** button only while it has undoable entries.
- If a session has both undoable and permanently deleted entries, the row shows `1 undoable · 1 permanently deleted`; expand it to see each entry.
- If a trash folder is emptied or purged later, the session stays in History and its removed entries become **Permanently deleted** instead of disappearing.
- Restores done outside the app are detected from the filesystem when the trash payload is gone and the original path exists.
- Limitation: sessions that were already purged before the app first observed their manifest cannot be reconstructed.

## OpenCode storage with ocsa

OpenCode keeps conversations in a SQLite database that only grows: pages freed by old sessions stay in the file until it is vacuumed or compacted. [ocsa](https://github.com/fakihariefnoto/ocsa) owns that storage model.

When `ocsa` is installed (or `integrations.ocsa_binary` points to it), `storaclaim scan --json` includes a delegated `ai.opencode.delegated` target, and the GUI shows it as **OpenCode (managed by ocsa)**:

- Included in the card's **delegated** total and target list.
- Shows reclaimable database, WAL, and snapshot bytes reported by `ocsa status --json`.
- Marked with a branch icon and **report-only**: `Claim safe storage` and per-target `Claim…` never touch it.
- To actually reclaim it, run `ocsa` and choose **Claim storage**, or run `ocsa claim`.

Control detection in `~/.config/storaclaim/config.yaml`:

```yaml
integrations:
  ocsa: auto          # auto (default) or never to disable
  ocsa_binary: ocsa   # custom path if ocsa is not on PATH
```

`ocsa` also has its own CLI commands (`ocsa status`, `ocsa scan`, `ocsa claim`, `ocsa projects`, `ocsa sessions`) and TUI dashboard. See the [ocsa README](https://github.com/fakihariefnoto/ocsa) for details.

## Safety

- Scanning is read-only; nothing changes without the in-app confirmation panel.
- All mutations go through `storaclaim`'s guards and restorable trash (`~/.Trash/StoraClaim/<session>/`).
- The app never passes `--ignore-lock`, never claims danger-risk targets, and rejects protected, report-only, and delegated targets again inside `AppModel`.
- Target IDs are validated as hex before `clean --id`; session names are validated before `restore --session`.
- Commands use argument arrays, never `/bin/sh -c`.
- Local only: no network, no telemetry.
- Non-sandboxed because it invokes the user's CLI and reads the trash/config directories. Release builds should be Developer ID signed and notarized.

## Files and settings

| Path | Purpose |
|---|---|
| `~/.config/storaclaim/config.yaml` | CLI configuration: scan roots, ignore globs, keep rules, trash retention. Open via `⋯` → Open Config File…. |
| `~/.Trash/StoraClaim/<session>/` | Restorable trash and `manifest.json` managed by the CLI. |
| `~/Library/Application Support/StoraClaim/report-cache.json` | Last successful scan report. Display only; never authorizes a claim. |
| `~/Library/Application Support/StoraClaim/history.json` | Durable action history, merged with trash manifests. |

Settings (menu `⋯` → Settings…):

- **CLI binary path** — empty for auto-detect, or a custom path with **Test**.
- **Refresh on popover open** — every 5 minutes, every 15 minutes (default), every hour, or manually. Cached stats always open instantly; a stale cache triggers a background scan.
- **Show reclaimable size next to menu bar icon** — optional text beside the icon.

## Development

From the repository root:

```sh
make gui-build    # swift build (debug)
make gui-test     # swift test — 58 Swift Testing tests
make gui-run      # launch from terminal
make gui-app      # build gui/dist/StoraClaim.app (ad-hoc signed)
make gui-clean    # remove gui/.build and gui/dist
```

Or from `gui/`: `make build`, `make test`, `make run`, `make app`, `make clean`.

Layout (`gui/`):

```text
Sources/StoraClaimCore/    Models (scan report, manifest, history), CLI process runner,
                           locator, report cache, action history store, preferences, AppModel
Sources/StoraClaimGUI/     AppKit status item + popover shell, SwiftUI views, settings window
Tests/StoraClaimCoreTests/ 58 tests + JSON fixtures (scan v1, manifest)
Resources/Info.plist       LSUIElement=YES, bundle id net.fakih.storaclaim, macOS 14+
scripts/package.sh         Release build + StoraClaim.app assembly + signing
```

- Swift 6 / SwiftPM only; no third-party Swift dependencies.
- To sign with Developer ID: `SIGN_IDENTITY="Developer ID Application: …" ./gui/scripts/package.sh release` from the repo root (adds hardened runtime and timestamp).
- Notarized DMG, app icon, and launch-at-login are planned for Phase 3.

## Links

- Repository: [fakihariefnoto/storaclaim](https://github.com/fakihariefnoto/storaclaim)
- GUI folder: [storaclaim/gui](https://github.com/fakihariefnoto/storaclaim/tree/main/gui)
- OpenCode storage tool: [fakihariefnoto/ocsa](https://github.com/fakihariefnoto/ocsa)
- Design notes and roadmap: [PLAN.md](PLAN.md)
