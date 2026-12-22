# StoraClaim GUI

A native macOS menu bar app for [storaclaim](https://github.com/fakihariefnoto/storaclaim). Open the popover to see disk usage, reclaimable storage, targets, and action history without running the TUI.

The app is a thin SwiftUI front end. Scanning, safety guards, trash moves, and restores run through the `storaclaim` CLI. OpenCode's SQLite storage stays delegated to [ocsa](https://github.com/fakihariefnoto/ocsa): reported in the same stats, never modified by the app or CLI.

## Screenshots

<p align="center">
  <a href="docs/screenshots/popover.png"><img src="docs/screenshots/popover.png" alt="StoraClaim popover overview" width="300"></a>
  &nbsp;&nbsp;
  <a href="docs/screenshots/claim-detail.png"><img src="docs/screenshots/claim-detail.png" alt="Claim confirmation" width="300"></a><br>
  <sub>Popover overview &nbsp;·&nbsp; Claim confirmation</sub>
</p>

<p align="center">
  <a href="docs/screenshots/claim-progress.png"><img src="docs/screenshots/claim-progress.png" alt="Claim in progress" width="300"></a>
  &nbsp;&nbsp;
  <a href="docs/screenshots/targets-review.png"><img src="docs/screenshots/targets-review.png" alt="Targets filtered to Review" width="300"></a><br>
  <sub>Claim in progress &nbsp;·&nbsp; Targets: Review filter</sub>
</p>

## Install

### 1. Install the CLI

The GUI requires `storaclaim` with `scan --json` schema v1. Install it with Homebrew:

```sh
brew install fakihariefnoto/tap/storaclaim
```

Or with Go:

```sh
go install github.com/fakihariefnoto/storaclaim@latest
```

Verify and create your config:

```sh
storaclaim version
storaclaim init
```

For OpenCode cleanup, optionally install [ocsa](https://github.com/fakihariefnoto/ocsa):

```sh
brew tap fakihariefnoto/tap
brew install fakihariefnoto/tap/ocsa
# or: go install github.com/fakihariefnoto/ocsa@latest
```

### 2. Build the app

Requirements: macOS 14 or newer, Xcode or Swift 6 command line tools.

```sh
git clone https://github.com/fakihariefnoto/storaclaim.git
cd storaclaim
make gui-app
cp -R gui/dist/StoraClaim.app /Applications/
open /Applications/StoraClaim.app
```

From inside `gui/`, run `make app` instead. Prebuilt, notarized releases are planned.

The app runs only in the menu bar, with no Dock icon. On first launch it shows the cached report or starts a background scan. If `storaclaim` isn't detected, open the popover menu `⋯` → **Settings…** → **Binary path**, set the path, and press **Test**. Auto-detection checks Homebrew bins, `/usr/local/bin`, `~/.local/bin`, `~/go/bin`, then your login shell `PATH`.

## Using the popover

Left-click the menu bar icon for stats; right-click for Show Stats, Scan Now, Open Config File…, Settings…, and Quit.

| Area | Purpose |
|---|---|
| **Header** | Scan age, duration, status; History, Scan now, and More buttons |
| **Reclaimable** | Total reclaimable, disk usage ring, safe / review / danger split, **Claim safe storage** |
| **Ecosystems** | Category sizes with a proportional safe / review / danger bar |
| **Targets** | `All / Safe / Review` filter; expand a row for hint, path, files, age, restore command, protection or delegation reason, and scan errors |
| **History** | Clean sessions with `All / Undoable / Deleted` filters and per-entry status |

### Actions

- **Claim safe storage**: confirm, then runs `storaclaim clean --safe-only --apply --yes` for safe-risk targets.
- **Claim…** on a target: safe and review targets only. Protected, report-only, delegated, danger-risk, and scan-error targets stay disabled.
- **Restore**: shown only for history sessions with undoable entries; confirms the restorable count and bytes, then runs `storaclaim restore --session <id>`.
- **Scan now**: runs `storaclaim scan --json` in the background; overlapping requests coalesce.

## History: undoable vs permanently deleted

History merges trash manifests (`~/.Trash/StoraClaim/*/manifest.json`, or `trash.dir` from config) with a local log at `~/Library/Application Support/StoraClaim/history.json`.

| Status | Meaning | Restorable |
|---|---|---|
| **Undoable** | Still in StoraClaim trash | Yes |
| **Restored** | Moved back to its original path | Already restored |
| **Permanently deleted** | Purged or removed from trash; original is gone | No |
| **Compacted** | Compacted in place; no trash copy | No |
| **Failed** | Clean failed for this entry; error is shown | No |
| **Skipped** | Not acted on by the CLI | No |

- Sessions with undoable entries show **Restore**. Mixed sessions show e.g. `1 undoable · 1 permanently deleted` and list each entry when expanded.
- When a trash folder is emptied or purged, the session stays in History and its entries become **Permanently deleted**.
- Restores done outside the app are detected when the trash payload is gone and the original path exists.
- Sessions already purged before the app first observed their manifest can't be reconstructed.

## OpenCode storage with ocsa

OpenCode stores conversations in a SQLite file that grows over time; [ocsa](https://github.com/fakihariefnoto/ocsa) owns its cleanup. When `ocsa` is installed (or `integrations.ocsa_binary` points to it), the scan includes an `ai.opencode.delegated` target shown as **OpenCode (managed by ocsa)**:

- Included in the **delegated** total and target list, with reclaimable database, WAL, and snapshot bytes from `ocsa status --json`.
- Report-only: GUI claim actions never touch it.
- Reclaim it with `ocsa` → **Claim storage**, or `ocsa claim`.

Configure detection in `~/.config/storaclaim/config.yaml`:

```yaml
integrations:
  ocsa: auto          # auto (default) or never
  ocsa_binary: ocsa   # custom path if not on PATH
```

## Safety

- Scanning is read-only; nothing changes without the in-app confirmation panel.
- All writes go through the CLI's guards and restorable trash (`~/.Trash/StoraClaim/<session>/`).
- The app never passes `--ignore-lock`, never claims danger-risk targets, and rejects protected, report-only, and delegated targets inside `AppModel` as well.
- Target IDs are validated as hex before `clean --id`; session names are validated before `restore --session`.
- Commands pass argument arrays, never `/bin/sh -c`.
- Local only: no network, no telemetry.
- The app is not sandboxed because it invokes the CLI and reads trash/config paths. Release builds should be Developer ID signed and notarized.

## Files and settings

| Path | Purpose |
|---|---|
| `~/.config/storaclaim/config.yaml` | CLI config: roots, ignores, keep rules, trash retention. Open with `⋯` → **Open Config File…** |
| `~/.Trash/StoraClaim/<session>/` | Restorable trash and `manifest.json` managed by the CLI |
| `~/Library/Application Support/StoraClaim/report-cache.json` | Last successful scan; display only |
| `~/Library/Application Support/StoraClaim/history.json` | Durable action history merged with trash manifests |

Settings (`⋯` → **Settings…**):

- **CLI binary path**: empty auto-detects, or set a custom path and press **Test**.
- **Refresh on popover open**: 5 minutes, 15 minutes (default), hourly, or manually. Cached stats open instantly; stale cache starts a background scan.
- **Show reclaimable size next to menu bar icon**: optional text beside the icon.

## Development

Run from the repository root:

```sh
make gui-build    # debug build
make gui-test     # 58 Swift Testing tests
make gui-run      # launch from source
make gui-app      # build gui/dist/StoraClaim.app (ad-hoc signed)
make gui-clean    # remove gui/.build and gui/dist
```

Run `make build`, `make test`, `make run`, `make app`, or `make clean` inside `gui/` for the same targets.

```text
Sources/StoraClaimCore/    Models (scan report, manifest, history), CLI runner, locator,
                           report cache, action history, preferences, AppModel
Sources/StoraClaimGUI/     AppKit status item, SwiftUI popover, settings window
Tests/StoraClaimCoreTests/ 58 tests and JSON fixtures
Resources/Info.plist       LSUIElement, bundle id net.fakih.storaclaim, macOS 14+
scripts/package.sh         Release build, app bundle assembly, signing
```

- Swift 6 and SwiftPM only; no third-party Swift dependencies.
- Developer ID signing: `SIGN_IDENTITY="Developer ID Application: …" ./gui/scripts/package.sh release` from the repo root.
- App icon, notarized DMG, and launch at login are planned.

## Links

- [storaclaim repository](https://github.com/fakihariefnoto/storaclaim)
- [storaclaim CLI README](../README.md)
- [ocsa: OpenCode Storage Analytics](https://github.com/fakihariefnoto/ocsa)
- [Design notes and roadmap](PLAN.md)
- [License](../LICENSE): MIT
