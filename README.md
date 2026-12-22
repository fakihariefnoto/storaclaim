# storaclaim

**A CLI helper tool to claim storage and any related to development, made for a
Developer who use Mac.**

Generic cleaners see bytes. `storaclaim` sees intent: it knows which 3.6G `build/`
directory is regenerable by `flutter build`, which iOS `DeviceSupport` bundle is
stale, which editor extension versions were left behind by an update, and which
simulator you are actually using — so it never takes that one away.

```
███████╗████████╗ ██████╗ ██████╗  █████╗  ██████╗██╗      █████╗ ██╗███╗   ███╗
██╔════╝╚══██╔══╝██╔═══██╗██╔══██╗██╔══██╗██╔════╝██║     ██╔══██╗██║████╗ ████║
███████╗   ██║   ██║   ██║██████╔╝███████║██║     ██║     ███████║██║██╔████╔██║
╚════██║   ██║   ██║   ██║██╔══██╗██╔══██║██║     ██║     ██╔══██║██║██║╚██╔╝██║
███████║   ██║   ╚██████╔╝██║  ██║██║  ██║╚██████╗███████╗██║  ██║██║██║ ╚═╝ ██║
╚══════╝   ╚═╝    ╚═════╝ ╚═╝  ╚═╝╚═╝  ╚═╝ ╚═════╝╚══════╝╚═╝  ╚═╝╚═╝╚═╝     ╚═╝
```

## What it covers

| Ecosystem | Examples |
|---|---|
| Apple / Xcode | simulator devices **and runtimes**, `iOS DeviceSupport`, `DerivedData`, `Previews`, Archives, SwiftPM caches |
| Flutter / Dart | `build/`, `.dart_tool/`, `ios/Pods`, `android/.gradle`, pub cache, dart server |
| React Native / Expo | `ios/Pods`, `ios/build`, Android build, Metro cache, `.expo`, watchman |
| Android | SDK NDK/platforms/build-tools, AVD snapshots, Gradle caches, Genymotion images |
| Go | module cache, build cache |
| Node / JS | `node_modules`, `.next`/`.nuxt`/`.svelte-kit`, npm/pnpm/bun/yarn caches |
| Rust | `target/`, cargo registry and git checkouts |
| Editors | VS Code / Cursor / Windsurf obsolete extension versions and caches |
| AI agents | Claude Code, Codex, pi, Kilo leftovers — transcripts are danger-risk and age-bounded |
| OpenCode | **delegated to [`ocsa`](https://github.com/fakihariefnoto/ocsa)** — reported, never touched |
| Containers | Rancher Desktop VM, Colima, minikube cache |

## Safety model

1. **Dry run is the default.** `clean` prints the plan; nothing moves without `--apply`.
2. **Guards.** Every target declares allowed roots, a required base name, and forbidden
   segments. The planner validates all of it before any work starts.
3. **Trash, not delete.** Targets move to `~/.Trash/StoraClaim/<session>/` with a manifest.
   `storaclaim restore --session latest` puts everything back.
4. **Protected devices.** The simulator/AVD/Genymotion device you actually use is resolved
   from four signals (running now, pinned, most recently used, referenced by a project) and
   never reclaimed. Booted-now is absolute.
5. **Delegated data is untouchable.** OpenCode paths are rejected by the guard; the only
   action is a hand-off to `ocsa`.
6. **No sudo, no telemetry, no network.**

## First run

The first time you run `storaclaim` with no config, it walks your home folder
three levels deep, counts project manifests, and asks where to look:

```
  Welcome to storaclaim.
  This is the first run, so let's find out what to scan.

  Looking through your home folder (3 levels deep)…

  Languages and tools in use:
    Flutter         6 projects
    Node / JS       9 projects
    React Native    3 projects
    Go              4 projects
    Android         2 projects
    iOS             2 projects

  Suggested scan roots:
    ~/Projects
    ~/Documents

  Scan these folders? [Y]es / [e]dit / [n]o:
```

Only folders that actually contain projects are proposed — `~/Documents` is not
suggested just because it exists. Answer `e` to type your own list. The result is
written to `~/.config/storaclaim/config.yaml` with `~` paths, and `storaclaim init`
re-runs it any time.

Non-interactive runs (`scan --json`, CI) never prompt; they use the defaults.

## Install

```sh
brew install fakihariefnoto/tap/storaclaim
```

or

```sh
go install github.com/fakihariefnoto/storaclaim@latest
```

## macOS GUI

A native menu bar app lives in [`gui/`](gui/README.md). It shows disk usage,
reclaimable totals, safe/review/danger breakdown, ecosystem bars, and targets
from `storaclaim scan --json` — claim safe storage or individual safe/review
targets, and review action history showing what is still undoable versus
permanently deleted. OpenCode's SQLite storage stays delegated to
[`ocsa`](https://github.com/fakihariefnoto/ocsa) and is never touched by the
GUI.

Build everything from the repo root (macOS 14+, Swift 6):

```sh
make gui-app      # builds gui/dist/StoraClaim.app
make gui-test     # Swift core tests
make gui-run      # launch from source
```

Install the CLI first, then copy the app to `/Applications`:

```sh
cp -R gui/dist/StoraClaim.app /Applications/
open /Applications/StoraClaim.app
```

Full setup, usage, history, and safety details: [`gui/README.md`](gui/README.md).

## The flow

The TUI opens on the **decisions screen** the moment a scan finishes — no menu
hunting:

```
  ███████╗████████╗ ██████╗ ██████╗  █████╗  ██████╗ ...
  developer storage reclaimer · v0.1.0

  ██████████████████████████████░░░░  430.0G / 460.0G · 93%
  free 30.0G

  28 targets can give back 40.6G

    ● safe    17.9G   regenerable, nothing lost
    ◐ review  22.7G   re-download or rebuild
    ○ danger   1.2G   user data, never preselected

  recommended: claim the 17.9G of safe items first.

  c claim safe now    enter review targets    q quit
```

- **`c`** — claim only the safe bytes, immediately.
- **`enter`** — browse every target with sizes, risk, action and a plain-language
  explanation of what each claim does.
- **`y` / `n`** in the confirmation dialog. A plan that touches danger-risk data
  requires typing `RECLAIM` instead, so a stray keypress cannot delete your
  transcripts.

## Use

```sh
storaclaim                     # interactive TUI
storaclaim scan                # report only
storaclaim scan --json         # machine-readable, schema v1
storaclaim clean               # dry run of the selection
storaclaim clean --safe-only --apply
storaclaim restore --session latest
storaclaim doctor              # toolchains, agents, protected devices
```

Useful flags: `--root`, `--category`, `--platform ios|android`, `--min-size 500MB`,
`--older-than 30d`, `--all`.

### TUI keys

| Key | Action |
|---|---|
| `↑ ↓ j k` | move |
| `tab` | switch pane (categories ↔ targets) |
| `enter` | open details (then `c` claims that target) |
| `space` | select / unselect |
| `c` | claim selected, or the focused target (type `RECLAIM`) |
| `s` / `a` | select safe in category / everywhere |
| `u` | clear selection |
| `o` | open the owning tool (`ocsa`) |
| `r` | rescan |
| `?` | help |
| `q` | quit |

The TUI runs in the alternate screen, so it owns the whole window and your
shell history stays where it was.

## Configuration

`~/.config/storaclaim/config.yaml`:

```yaml
roots: [~/Projects, ~/Documents, ~/go]
depth: 6
min_size: 500MB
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
make build      # ./storaclaim
make test       # go test -race ./...
make check      # fmt, vet, lint, test
make snapshot   # goreleaser dry run into dist/
```

Requires Go 1.26 (the Charm v2 stack). See [PLAN.md](PLAN.md) for the design and
[RELEASING.md](RELEASING.md) for the release process.

## Licence

MIT
