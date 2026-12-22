# storaclaim

`storaclaim` finds developer storage on macOS that can be regenerated, explains what each byte costs to lose, and moves it to a restorable trash.

It scans build trees, package caches, simulators, editor leftovers, and agent sessions across common toolchains, then delegates OpenCode's SQLite storage to [ocsa](https://github.com/fakihariefnoto/ocsa). Use it from the terminal as a TUI or from the macOS menu bar with the [GUI](gui/README.md).

## Screenshots

### macOS menu bar app

<p align="center">
  <a href="gui/docs/screenshots/popover.png"><img src="gui/docs/screenshots/popover.png" alt="StoraClaim popover overview" width="300"></a>
  &nbsp;&nbsp;
  <a href="gui/docs/screenshots/claim-detail.png"><img src="gui/docs/screenshots/claim-detail.png" alt="Claim confirmation" width="300"></a><br>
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

### 1. Install the CLI

With Homebrew:

```sh
brew install fakihariefnoto/tap/storaclaim
```

Or with Go:

```sh
go install github.com/fakihariefnoto/storaclaim@latest
```

Verify:

```sh
storaclaim version
```

### 2. Optional: install ocsa for OpenCode

If you use [OpenCode](https://opencode.ai), install [ocsa](https://github.com/fakihariefnoto/ocsa) so the scan reports OpenCode's reclaimable SQLite storage:

```sh
brew tap fakihariefnoto/tap
brew install fakihariefnoto/tap/ocsa
# or: go install github.com/fakihariefnoto/ocsa@latest
```

`ocsa` is optional; without it, everything else works and the OpenCode row is omitted.

### 3. Build the macOS menu bar app

The native GUI shows the same scan in a popover with risk breakdown, ecosystem bars, targets, and action history. Requirements: macOS 14 or newer, Xcode or Swift 6 command line tools.

```sh
git clone https://github.com/fakihariefnoto/storaclaim.git
cd storaclaim
make gui-app
cp -R gui/dist/StoraClaim.app /Applications/
open /Applications/StoraClaim.app
```

From inside `gui/`, run `make app` instead. See [`gui/README.md`](gui/README.md) for GUI setup, usage, history, and safety details.

## Using storaclaim

Run `storaclaim` with no arguments. On first run it starts a setup wizard that looks through your home folder three levels deep, counts project manifests, and suggests scan roots that contain projects. Choose `e` to enter your own list. The wizard saves `~/.config/storaclaim/config.yaml` with `~` paths; rerun it with `storaclaim init`. Non-interactive commands such as `scan --json` use defaults and never prompt.

After a scan, the TUI opens on the decisions screen. Press `c` to claim the safe bytes, `enter` to review every target, and `y` / `n` to confirm. A plan that touches danger-risk data requires typing `RECLAIM`, so a stray keypress cannot remove transcripts.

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

## What it scans

| Ecosystem | Examples |
|---|---|
| Apple / Xcode | Simulator devices and runtimes, `iOS DeviceSupport`, `DerivedData`, Previews, Archives, SwiftPM caches |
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

## Roadmap

The scanner currently covers the ecosystems listed above. Future development focuses on broader language and container coverage:

- **Docker**: images, stopped containers, build cache, dangling layers, and unused volumes.
- **Containers**: Podman, OrbStack, containerd, kind/k3d clusters, and Helm caches.
- **More languages**: Python (`venv`, pip, uv, poetry), Java/Kotlin (Gradle, Maven), .NET/NuGet, PHP/Composer, Ruby/Bundler, Elixir, and C/C++ toolchains.
- **Editors and AI tools**: JetBrains IDEs, Zed, Neovim plugin caches, Ollama models, Hugging Face caches, and PyTorch artifacts.
- **GUI**: app icon, notarized DMG, launch at login, and a danger-claim flow with typed confirmation.

## OpenCode storage with ocsa

OpenCode stores conversations in a SQLite file that grows over time; [ocsa](https://github.com/fakihariefnoto/ocsa) owns its cleanup. When `ocsa` is installed (or `integrations.ocsa_binary` points to it), the scan includes an `ai.opencode.delegated` target shown as **OpenCode (managed by ocsa)** in the TUI and GUI:

- Included in the **delegated** total, with reclaimable database, WAL, and snapshot bytes from `ocsa status --json`.
- Report-only: `storaclaim` guards reject OpenCode paths and never modify them.
- Reclaim it with `ocsa` → **Claim storage**, or `ocsa claim`.

Control detection in `~/.config/storaclaim/config.yaml`:

```yaml
integrations:
  ocsa: auto          # auto (default) or never
  ocsa_binary: ocsa   # custom path if not on PATH
```

## Safety

- **Dry run by default**: `clean` prints the plan; nothing moves without `--apply`.
- **Guards**: every target declares allowed roots, a required base name, and forbidden segments. The planner validates all of it before work starts.
- **Trash, not delete**: targets move to `~/.Trash/StoraClaim/<session>/` with a manifest. `storaclaim restore --session latest` puts them back.
- **Protected devices**: the simulator, AVD, or Genymotion device you actually use is resolved from four signals (running now, pinned, most recently used, referenced by a project) and never reclaimed. Booted-now is absolute.
- **Local only**: no sudo, no telemetry, no network.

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

From the repository root:

```sh
make build      # build ./storaclaim
make test       # go test -race ./...
make check      # fmt, vet, lint, test
make snapshot   # GoReleaser dry run into dist/

make gui-build  # debug build of the macOS GUI
make gui-test   # 58 Swift Testing tests
make gui-run    # launch the GUI from source
make gui-app    # build gui/dist/StoraClaim.app
```

```text
cmd/        CLI commands and TUI entrypoint
internal/   Scanner, rules, planner, trash, render, UI
gui/        Native macOS menu bar app (see gui/README.md)
docs/       README screenshots
scripts/    Release helpers
```

Requires Go 1.26 for the CLI (Charm v2 stack) and Swift 6 with Xcode tools for the GUI.

## Links

- [macOS GUI README](gui/README.md)
- [ocsa: OpenCode Storage Analytics](https://github.com/fakihariefnoto/ocsa)
- [Design notes](PLAN.md)
- [Release process](RELEASING.md)
- [License](LICENSE): MIT
