# storaclaim

`storaclaim` finds developer storage on macOS that can be regenerated, explains what each byte costs to lose, and moves it to a restorable trash. It covers build trees, package caches, simulators, editor leftovers, and agent sessions, then delegates OpenCode's SQLite storage to [ocsa](https://github.com/fakihariefnoto/ocsa).

## Screenshots

### macOS menu bar app

<p align="center">
  <a href="gui/docs/screenshots/popover.png"><img src="gui/docs/screenshots/popover.png" alt="StoraClaim popover overview" width="280"></a>
  &nbsp;&nbsp;
  <a href="gui/docs/screenshots/claim-detail.png"><img src="gui/docs/screenshots/claim-detail.png" alt="Claim confirmation" width="280"></a><br>
  <sub>Popover overview &nbsp;·&nbsp; Claim confirmation</sub>
</p>

### Terminal UI

<p align="center">
  <a href="docs/screenshots/cli-menu.png"><img src="docs/screenshots/cli-menu.png" alt="storaclaim decisions screen" width="700"></a><br>
  <sub>Menu: targets that can be reclaimed, split by risk</sub>
</p>

<p align="center">
  <a href="docs/screenshots/cli-scanning.png"><img src="docs/screenshots/cli-scanning.png" alt="storaclaim scanning developer storage" width="700"></a><br>
  <sub>Scanning: read-only discovery and sizing</sub>
</p>

<p align="center">
  <a href="docs/screenshots/cli-review.png"><img src="docs/screenshots/cli-review.png" alt="storaclaim target review screen" width="700"></a><br>
  <sub>Review: categories, targets, and target detail</sub>
</p>

## Install

Install the CLI with Homebrew:

```sh
brew install fakihariefnoto/tap/storaclaim
```

Or with Go:

```sh
go install github.com/fakihariefnoto/storaclaim@latest
```

For OpenCode cleanup, optionally install [ocsa](https://github.com/fakihariefnoto/ocsa):

```sh
brew tap fakihariefnoto/tap
brew install fakihariefnoto/tap/ocsa
```

### macOS menu bar app

The native GUI lives in [`gui/`](gui/README.md). It shows disk usage, reclaimable totals, risk breakdown, ecosystem bars, targets, and action history (undoable vs permanently deleted) from `storaclaim scan --json`. OpenCode storage stays delegated to `ocsa` and is never touched by the GUI.

Build and install from the repo root (macOS 14+, Swift 6):

```sh
make gui-app
cp -R gui/dist/StoraClaim.app /Applications/
open /Applications/StoraClaim.app
```

See [`gui/README.md`](gui/README.md) for setup, usage, and safety details.

## What it scans

| Ecosystem | Examples |
|---|---|
| Apple / Xcode | Simulator devices and runtimes, `iOS DeviceSupport`, `DerivedData`, `Previews`, Archives, SwiftPM caches |
| Flutter / Dart | `build/`, `.dart_tool/`, `ios/Pods`, `android/.gradle`, pub cache, dart server |
| React Native / Expo | `ios/Pods`, `ios/build`, Android build, Metro cache, `.expo`, watchman |
| Android | SDK NDK, platforms, build-tools, AVD snapshots, Gradle caches, Genymotion images |
| Go | Module cache, build cache |
| Node / JS | `node_modules`, `.next`, `.nuxt`, `.svelte-kit`, npm, pnpm, bun, and yarn caches |
| Rust | `target/`, cargo registry, git checkouts |
| Editors | VS Code, Cursor, Windsurf obsolete extension versions and caches |
| AI agents | Claude Code, Codex, pi, and Kilo leftovers; transcripts are danger-risk and age-bounded |
| OpenCode | Delegated to [`ocsa`](https://github.com/fakihariefnoto/ocsa); reported, never touched |
| Containers | Rancher Desktop VM, Colima, minikube cache |

## First run

Running `storaclaim` with no config starts a setup wizard. It looks through your home folder three levels deep, counts project manifests, and suggests scan roots that actually contain projects. Choose `e` to enter your own list. The wizard saves `~/.config/storaclaim/config.yaml` with `~` paths; rerun it with `storaclaim init`. Non-interactive commands such as `scan --json` use defaults and never prompt.

## Usage

Run `storaclaim` with no arguments to open the TUI. After a scan it opens on the decisions screen: `c` claims the safe bytes, `enter` reviews every target, and `y` / `n` confirms. A plan that touches danger-risk data requires typing `RECLAIM`, so a stray keypress cannot remove transcripts.

```sh
storaclaim                         # interactive TUI
storaclaim scan                    # report only
storaclaim scan --json             # machine-readable report, schema v1
storaclaim clean                   # dry run of the selection
storaclaim clean --safe-only --apply
storaclaim restore --session latest
storaclaim doctor                  # toolchains, agents, protected devices
```

Flags: `--root`, `--category`, `--platform ios|android`, `--min-size 500MB`, `--older-than 30d`, `--all`.

### TUI keys

| Key | Action |
|---|---|
| `↑` `↓` `j` `k` | Move |
| `tab` | Switch between categories and targets |
| `enter` | Open details; then `c` claims the focused target |
| `space` | Select or unselect |
| `c` | Claim the selection, or the focused target |
| `s` / `a` | Select safe targets in the category / everywhere |
| `u` | Clear the selection |
| `o` | Open the owning tool (`ocsa`) |
| `r` | Rescan |
| `?` | Help |
| `q` | Quit |

The TUI runs in the alternate screen, so it owns the window and your shell history stays intact.

## Safety model

1. **Dry run by default**: `clean` prints the plan; nothing moves without `--apply`.
2. **Guards**: every target declares allowed roots, a required base name, and forbidden segments. The planner validates all of it before work starts.
3. **Trash, not delete**: targets move to `~/.Trash/StoraClaim/<session>/` with a manifest. `storaclaim restore --session latest` puts them back.
4. **Protected devices**: the simulator, AVD, or Genymotion device you actually use is resolved from four signals (running now, pinned, most recently used, referenced by a project) and never reclaimed. Booted-now is absolute.
5. **Delegated data is untouched**: guards reject OpenCode paths; `storaclaim` only hands off to `ocsa`.
6. **Local only**: no sudo, no telemetry, no network.

## Configuration

`~/.config/storaclaim/config.yaml`:

```yaml
roots: [~/Projects, ~/Documents, ~/go]
depth: 6
min_size: 500MB
ignore:
  - ~/Library/CloudStorage/**
  - ~/Documents/archive/**
device_keep:
  ios_udids: []
  avds: []
  genymotion: []
  recent_days: 30
platforms:
  keep_ndk: 1
  keep_platforms: 2
integrations:
  ocsa: auto
trash:
  dir: ~/.Trash/StoraClaim
  retention_days: 14
```

## Development

```sh
make build      # build ./storaclaim
make test       # go test -race ./...
make check      # fmt, vet, lint, test
make snapshot   # GoReleaser dry run into dist/
make gui-app    # build gui/dist/StoraClaim.app
make gui-test   # run the Swift GUI tests
```

Requires Go 1.26 for the CLI (Charm v2 stack) and Swift 6 with Xcode tools for the GUI. See [PLAN.md](PLAN.md), [RELEASING.md](RELEASING.md), and [gui/PLAN.md](gui/PLAN.md).

## License

MIT
