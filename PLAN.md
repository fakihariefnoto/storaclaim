# StoraClaim — Developer Storage Reclaimer (macOS CLI + TUI)

Status: planning
Owner: Fakih
Location: `~/Projects/fakih.net/storaclaim`
Repo: https://github.com/fakihariefnoto/storaclaim
Module: `github.com/fakihariefnoto/storaclaim`
Language: Go 1.26 (single static binary, darwin/arm64 primary)
License: MIT

**Release reference:** `~/Projects/fakih.net/omssh` — same author, same GoReleaser v2 +
Homebrew tap pipeline, same CI shape. Reuse its `.goreleaser.yaml`, `Makefile`,
`.golangci.yml`, `.github/workflows/`, `scripts/release.sh` and `RELEASING.md`
structure with only the names changed. Stack is also lifted from there:
`charm.land/bubbletea/v2` + `charm.land/lipgloss/v2` (not the v1 modules).

**Sibling tool:** `ocsa` (`~/Projects/fakih.net/ocsa`, `github.com/fakihariefnoto/ocsa`) already
owns OpenCode storage analytics and vacuuming. StoraClaim delegates to it rather than
reimplementing — see §6.12. Same author, same tap.

---

## 1. Problem statement

Developer machines accumulate regenerable junk that no generic cleaner understands:
Flutter/Native build trees, `.dart_tool`, Gradle/Kotlin caches, Go module cache,
`node_modules` across dozens of repos, Rust `target/`, iOS Simulator device data,
Xcode `iOS DeviceSupport` per-iOS-version symbol bundles, VS Code/Cursor extension
version leftovers, Docker/Colima/Rancher VM images, `~/.pub-cache`, `~/.bun`, `~/Library/pnpm`,
Android AVDs, `~/Library/Caches`.

Generic tools (CleanMyMac, DaisyDisk) see bytes but not *intent*. They cannot tell you:
- "This 3.6G `build/` is regenerable by `flutter build ios`."
- "This 2.6G iOS DeviceSupport dir belongs to iOS 26.6; you only debug iOS 27.0.1."
- "These 6 ChatGPT extension versions are obsolete; VS Code left them behind."

**StoraClaim** is a rule-based, project-aware reclaimer. It scans, explains, ranks by
safe reclaimable bytes, and reclaims with undo.

### Success criteria

| Metric | Target |
|---|---|
| Full scan on this machine (433G used, ~1.5M files) | < 12s warm |
| False-positive deletion (user data destroyed) | 0 |
| Undo coverage | 100% of cleaned targets restorable from trash |
| Binary size | < 25MB |
| Startup to interactive TUI | < 150ms |

---

## 2. Baseline: measured ground truth from this machine

Used to calibrate rules, categories and expected yields. Reproduce these in tests as fixtures.

| Area | Measured | Notes |
|---|---|---|
| Disk | 433G used / 460G, dropped to 2.2G free | Trigger for this tool |
| `~/Projects` | 33G, ~33G of it build artifacts (85 dirs) | `build/`, `.dart_tool/`, `node_modules/` |
| Flutter build trees | wishprey 3.6G, transport-owner 1.9G, centralpass 1.4G, travel-app 1.3G, markdownia 1.2G, fitness-tracker 574M | Safe: `flutter clean` / re-build |
| `~/Documents/tutorial` | 54G | Course archives — **not** our target (user data, risk=review) |
| `~/Airdrop Tempo` | 30G | Archive — not our target |
| `~/Library/Developer` | 24G | Xcode 12G (DeviceSupport 9.0G), CoreSimulator 12G |
| iOS Simulator `Devices/` | 12G; 3 devices held 11.4G, rest 17M fresh | Fastest big win |
| Xcode `iOS DeviceSupport` | 9.0G in 2 versions (6.4G current, 2.6G stale) | Per-iOS-version, auto-regenerates |
| `~/.vscode/extensions` | 15.9G → 3.3G after obsolete purge (**11.86G freed, 84 dirs**) | Biggest ratio win; ChatGPT ext 7 versions = 6.0G |
| `~/go/pkg/mod` | 2.6G (GOPATH=`~/Projects/go`) | `go clean -modcache` |
| `~/.gradle` | 4.3G (caches 3.2G, wrapper 899M) | Android/Kotlin |
| `~/.pub-cache` | 1.7G | Dart packages |
| `~/.bun` + `~/Library/pnpm` | 2.6G | JS toolchains |
| `~/.cache/uv` | 1.2G | Python |
| Rancher Desktop | 3.2G (lima 3.1G) | Docker VM |
| `~/.Genymobile` | 5.2G | Android emulator images |
| `~/.dartServer` | 739M | Dart analysis server |
| `~/.minikube` | 768M | |
| `~/Library/Application Support/Code` | 7.8G | Editor caches/history |
| opencode | 1.2G (`opencode.db` 659M, `snapshot` 226M, `log` 43M) | **Delegated to `ocsa`** — storaclaim reports, never touches |
| Codex | 1.2G (`~/.codex/packages/standalone` 1.1G) | Versioned app packages |
| Claude Code | 231M (`~/.claude/downloads` 183M, `telemetry` 24M) | Installer leftovers |
| Windsurf / Cursor extensions | 1.4G / 856M | Same stale-version problem as VS Code |
| Kilo | 15M (`kilo.db` 14M) | Session DB |
| Xcode `UserData/Previews` | 3.3G | SwiftUI preview build cache |
| Simulator **runtime image** | 16G (`/Library/Developer/CoreSimulator/Volumes/iOS_23F77`) | Not `Devices/`; per-runtime system image |
| Android SDK | 5.3G (NDK 2.8G, emulator 1.1G, platforms 678M) | Multiple NDK/platform/build-tools versions |
| Genymotion | 5.2G (`~/.Genymobile/Genymotion`) | Deployed VM images |
| Android AVD | 512M (`Pixel_8.avd`) | userdata + snapshots |
| In-project Android `.gradle` | ~80M across 8 repos | Per-project Gradle state |
| CocoaPods `Pods/` | ~0.5M | Flutter repos here are cleaned; other machines dwarf this |

Validation: tool must detect ≥ 90% of the reclaimable bytes above on a fresh scan.

---

## 3. Product surface

### 3.1 Commands

```
storaclaim                      # interactive TUI (default)
storaclaim scan [flags]         # plain report, no mutation
storaclaim clean [flags]        # reclaim; dry-run by default
storaclaim restore [flags]      # undo a previous clean session
storaclaim rules                # list detectors, paths, risk, restore cmd
storaclaim doctor               # detect installed toolchains + suggest rules
storaclaim config               # show/edit config, add roots/ignore globs
storaclaim usage                # disk gauge + top consumers (no rules)
```

### 3.2 Flags

`scan`
- `--root PATH` (repeatable; default `~/Projects`, `~/Documents`, `~/go`, `$HOME/Library/Developer`)
- `--category flutter,go,node,rust,apple,editor,ai,reactnative,container,android,python,misc`
- `--platform ios|android|all` (filters by what a target builds for, §6.13)
- `--min-size 500MB`
- `--risk safe|review|danger`
- `--json` (stable schema, for scripts/CI)
- `--no-color`
- `--depth 6` (project walk depth)

`clean`
- `--dry-run` (default true; must pass `--apply` to mutate)
- `--id ID` (repeatable) / `--category` / `--safe-only`
- `--to-trash` (default) | `--hard` (permanent, requires `--yes` twice)
- `--yes` (skip prompt)
- `--older-than 30d`
- `--manifest PATH`

`restore`
- `--session latest|<id>`
- `--id ID`

### 3.3 Exit codes

| Code | Meaning |
|---|---|
| 0 | ok |
| 1 | generic error |
| 2 | usage error |
| 3 | nothing reclaimable found |
| 4 | user aborted |
| 5 | partial failure (some targets skipped) |

---

## 4. Architecture

```
storaclaim/
├── main.go                      # thin: version vars (-X main.version), cobra Execute
├── PLAN.md
├── README.md
├── RELEASING.md                 # copied pattern from omssh
├── LICENSE
├── Makefile                     # build, run, test, cover, lint, check, snapshot, release, help
├── .golangci.yml                # same strict small set as omssh
├── .goreleaser.yaml             # v2, mirrors omssh (brews → homebrew-tap)
├── .gitignore
├── go.mod / go.sum
├── .github/
│   └── workflows/
│       ├── ci.yml               # build/vet/gofmt/test -race/lint + coverage, Ubuntu+macOS
│       └── release.yml          # tag + workflow_dispatch, needs TAP_GITHUB_TOKEN
├── scripts/
│   └── release.sh               # version from highest v* tag, tap token from keychain
├── cmd/
│   ├── root.go                  # persistent flags, config load, wire deps
│   ├── scan.go
│   ├── clean.go
│   ├── restore.go
│   ├── rules.go
│   ├── doctor.go
│   ├── config.go
│   └── usage.go
└── internal/
    ├── version/version.go       # Version/Commit/Date set from main
    ├── model/                   # pure types, no I/O
    │   ├── target.go            # Target, Risk, Category, Guard
    │   ├── session.go           # CleanSession, ManifestEntry
    │   └── report.go            # ScanReport aggregates
    ├── rules/
    │   ├── registry.go           # Register(), All(), ByCategory()
    │   ├── rule.go               # Rule interface + helpers (GlobDirs, toolchainPresent)
    │   ├── apple.go              # sim runtimes+devices, DeviceSupport, DerivedData, Previews, SPM
    │   ├── flutter.go            # build/, .dart_tool/, pub-cache, dartServer
    │   ├── golang.go             # modcache, go-build, bench
    │   ├── node.go               # node_modules, .next, dist, bun/pnpm/npm/yarn
    │   ├── rust.go               # target/, cargo registry/git
    │   ├── editors.go            # vscode/cursor/windsurf extension leftovers
    │   ├── ai.go                 # claude-code, codex, pi, kilo, amp: prune/compact
    │   ├── containers.go         # docker/colima/rancher/minikube
    │   ├── android.go            # sdk components, avd snapshots, gradle, genymobile
    │   ├── reactnative.go       # Pods, ios/build, metro/expo/watchman caches (RN + Expo)
    │   ├── python.go             # uv, pip, pyenv, poetry
    │   └── misc.go               # Trash, generic caches
    ├── scan/
    │   ├── scanner.go           # orchestration, worker pool, progress events
    │   ├── size.go              # disk-usage walker (stat blocks, hardlink dedupe)
    │   └── progress.go          # chan of ProgressEvent for TUI/plain
    ├── clean/
    │   ├── planner.go           # selection → plan, guard validation
    │   ├── executor.go          # trash move, hard delete, concurrency
    │   ├── trash.go             # ~/.Trash/StoraClaim/<session>/… + manifest
    │   └── restore.go
    ├── config/
    │   ├── config.go            # ~/.config/storaclaim/config.yaml (goccy/go-yaml)
    │   └── default.yaml         # embedded defaults (go:embed)
    ├── devices/
    │   ├── keeper.go             # DeviceKeeper: resolve protected iOS/AVD/Genymotion (§6.14)
    │   ├── ios.go                # simctl booted/pinned/lastBootedAt, runtime mapping
    │   ├── android.go            # adb, qemu -avd, runConfigurations, platform/system-image map
    │   └── genymotion.go         # deployed/ mtimes + processes; never reads settings.json
    ├── integrations/
    │   ├── integrations.go      # Tool contract: Status(ctx) ([]Target, error)
    │   └── ocsa.go              # `ocsa status --json` → delegated targets + hand-off
    ├── ui/
    │   ├── app.go               # bubbletea v2 root model, state machine
    │   ├── dashboard.go         # disk gauge + category summary + logo
    │   ├── list.go              # targets table, cursor, selection
    │   ├── confirm.go           # destructive-action modal (type-to-confirm)
    │   ├── clean.go             # live progress + result summary
    │   ├── help.go              # keymap overlay
    │   ├── logo.go              # ASCII wordmark + category glyphs
    │   ├── styles.go            # lipgloss/v2 theme tokens
    │   └── keys.go              # key.Binding map
    └── render/
        ├── table.go             # plain scan report
        ├── json.go              # stable JSON schema v1
        └── humanize.go          # bytes, duration, path shortening
```

### 4.1 Dependencies (mirror omssh; keep small, pinned)

| Module | Use |
|---|---|
| `github.com/spf13/cobra` v1.10.x | CLI |
| `charm.land/bubbletea/v2` v2.1.x | TUI runtime |
| `charm.land/lipgloss/v2` v2.0.x | styling |
| `github.com/charmbracelet/x/ansi` | width/truncation |
| `github.com/goccy/go-yaml` v1.19.x | config (same as omssh, not yaml.v3) |
| `github.com/mattn/go-isatty` | TTY detection |

Note: bubbletea v2 provides table/viewport/spinner/progress-equivalent primitives via
`github.com/charmbracelet/bubbles` v2-compatible modules — confirm exact import path
(`charm.land/bubbles/v2`) at P0; omit if a pane cannot be sourced cleanly and hand-roll
the list widget (the target list is simple enough).

No network calls. No telemetry. No external binaries required (never shell out to `du`;
`xcrun simctl` only as optional fast-path — see §6.1).


---

## 5. Core model

```go
type Risk int

const (
    RiskSafe   Risk = iota // regenerable from source, no user data lost
    RiskReview             // regenerable but costs time / bandwidth to restore
    RiskDanger             // may contain user data — never selected by default
)

type Category string // "flutter" | "go" | "node" | "rust" | "apple" | "editor" | "ai" | "reactnative" | "container" | "android" | "python" | "misc"

type Platform string // "ios" | "android" | "cross" | "none" — what a target builds for

type Action int // how bytes are reclaimed — matters for AI agents

const (
    ActionDelete   Action = iota // remove the tree
    ActionCompact                // keep data, reclaim slack: SQLite VACUUM, log truncate
    ActionPrune                  // keep N newest, delete the rest (versions, snapshots)
    ActionDelegate               // another tool owns this: hand off, never touch (see §6.12)
)

type Target struct {
    ID       string    // stable: sha1(ruleID + path)[:12]
    RuleID   string
    Category Category
    Platform Platform  // ios | android | cross | none (see §6.13)
    Risk     Risk
    Action   Action
    DelegatedTo string // "ocsa" for ActionDelegate; empty otherwise
    Reclaimable int64   // for delegated targets: what the owning tool can free
    Path     string
    Resolved string    // symlinks resolved, must stay inside an allowed root
    Size     int64     // disk usage (blocks*512), not apparent
    Files    int64
    Modified time.Time
    Protected bool      // device keep-list says: this is the one in use (§6.14)
    ProtectReason string // "booted now", "last used 2h ago", "pinned in config", ...
    Title    string    // human label: "wishprey mobile build tree"
    Hint     string    // why safe
    Restore  string    // "flutter pub get && flutter build ios"
    Guard    Guard     // validation contract
}

type Guard struct {
    AllowedRoots []string  // path must be under one of these
    MustMatch    []string  // final path element must equal one of these
    NeverDelete  []string  // refuse if path contains any of these
    MaxDepth     int
    RequireEmpty bool      // only delete if all children are inside the target
}
```

### 5.1 Rule contract

```go
type Rule interface {
    ID() string
    Title() string
    Category() Category
    DefaultRisk() Risk
    Detect(ctx *DetectContext) ([]Target, error) // no mutation, no size walk beyond discovery
}
```

Helpers: `DetectContext` carries `Roots`, `Config`, `Toolchains` (presence map), and a `Walk`
utility that respects ignore globs and depth. Rules only **discover**; sizing is the scanner's job.

---

## 6. Detection catalog (v1 rules)

Risk legend: S = safe, R = review, D = danger (never auto-selected).

### 6.1 Apple / iOS / Xcode

Full surface — Xcode hides data in five separate trees, and the biggest one is not
`Devices/` but the immutable runtime image.

| ID | Path | Action | Risk | Restore / note |
|---|---|---|---|---|
| `apple.sim.runtimeImage` | `/Library/Developer/CoreSimulator/Volumes/iOS_*` | Prune (keep newest) | R | `xcodebuild -downloadPlatform iOS` (~7G). **16G here.** Requires sudo only if deleting; report-only without |
| `apple.sim.deviceData` | `~/Library/Developer/CoreSimulator/Devices/*` | Prune (keep active UDID) | S | `xcrun simctl erase <udid>` preferred; whole device can be recreated |
| `apple.sim.unavailable` | devices where `simctl list` says unavailable | Delete | S | `xcrun simctl delete unavailable` |
| `apple.sim.caches` | `~/Library/Developer/CoreSimulator/Caches`, `~/Library/Logs/CoreSimulator/*` | Delete | S | |
| `apple.xcode.deviceSupport` | `~/Library/Developer/Xcode/iOS DeviceSupport/*` | Prune (keep newest) | S | auto-redownload on next device attach. **9G here** |
| `apple.xcode.derivedData` | `~/Library/Developer/Xcode/DerivedData/*` | Delete | S | rebuild; per-project `-<hash>` dirs |
| `apple.xcode.archives` | `~/Library/Developer/Xcode/Archives/*` | Prune `--older-than` | **D** | needed to re-submit a shipped build — never auto-select |
| `apple.xcode.previews` | `~/Library/Developer/Xcode/UserData/Previews` | Delete | S | **3.3G here**; SwiftUI preview cache |
| `apple.xcode.userDataMisc` | `UserData/IB Support`, `Documentation Cache`, `DerivedSources` | Delete | S | keep `KeyBindings`, `Provisioning Profiles` |
| `apple.xcode.caches` | `~/Library/Caches/com.apple.dt.Xcode` | Delete | S | module cache, index store |
| `apple.spm.cache` | `~/Library/Caches/org.swift.swiftpm`, `.../org.swift.swiftpm` | Delete | R | re-resolves packages |
| `apple.spm.projectBuild` | `<root>/**/.build/` (sibling `Package.swift`) | Delete | S | same semantics as Rust `target/` |
| `apple.spm.sourcePackages` | `*/SourcePackages/` inside DerivedData | Delete | S | covered by derivedData, listed for clarity |
| `apple.xcodebuild.logs` | `~/Library/Developer/Xcode/UserData/*.xcactivitylog`, `~/Library/Developer/Xcode/DerivedData/*/Logs` | Delete | S | |
| `apple.provisioningProfiles` | `~/Library/MobileDevice/Provisioning Profiles` | **never** | — | reported as size only, signing material |

Smart ranking: when multiple DeviceSupport versions or simulator runtimes exist, keep the newest
and mark it `R`, everything older `S` — hint "you only debug iOS <newest>".

Sudo policy: `apple.sim.runtimeImage` lives under `/Library`; without write access the target is
shown but the action is disabled with "requires sudo — run `sudo xcodebuild -deleteSimulatorRuntime`…".

### 6.2 Flutter / Dart
| ID | Path | Action | Risk |
|---|---|---|---|
| `flutter.build` | `<root>/**/build/` (only if sibling `pubspec.yaml` exists) | Delete | S |
| `flutter.dartTool` | `<root>/**/.dart_tool/` | Delete | S |
| `flutter.pubCache` | `~/.pub-cache/hosted/*` | Prune/Delete | R |
| `flutter.dartServer` | `~/.dartServer/*` | Delete | S |
| `flutter.ephemeral` | `<root>/**/ios/Flutter/ephemeral`, `macos/Flutter/ephemeral` | Delete | S |
| `flutter.plugins` | `<root>/**/.flutter-plugins`, `.flutter-plugins-dependencies` | Delete | S |
| `flutter.iosSymlinks` | `<root>/**/ios/.symlinks/` | Delete | S |
| `flutter.iosPods` | `<root>/**/ios/Pods/` (when `Podfile.lock` exists) | Delete | S |
| `flutter.androidGradleState` | `<root>/**/android/.gradle/` | Delete | S |
| `flutter.androidNativeBuild` | `<root>/**/android/app/.cxx/`, `.externalNativeBuild/` | Delete | S |
| `flutter.androidLocalProps` | `<root>/**/android/local.properties` | **never** | — |
| `flutter.podCache` | `~/Library/Caches/CocoaPods` | Delete | R |

Guard: `build/` only counts when a `pubspec.yaml` is found within 2 parents (avoids deleting
non-Flutter `build/` dirs like Go binaries or Rust). Flutter and React Native share the
`android/` + `ios/` layout, so both rule sets use the same *project-type probe*: `pubspec.yaml`
→ Flutter, `package.json` with `react-native`/`expo` dep → RN (§6.13), `settings.gradle` only →
plain Android.

### 6.3 Go
| ID | Path | Risk |
|---|---|---|
| `go.modcache` | `$GOMODCACHE` (2.6G here) | R |
| `go.buildcache` | `$GOCACHE` (`go clean -cache`) | S |
| `go.fuzzcache` | `$GOCACHE/fuzz` | S |

Read `go env` once; fall back to `$HOME/go/pkg/mod`.

### 6.4 Node / JS frameworks
| ID | Path | Risk |
|---|---|---|
| `node.nodeModules` | `<root>/**/node_modules/` (depth ≤ 6, pruned) | S |
| `node.frameworkBuild` | `.next/`, `.nuxt/`, `.svelte-kit/`, `.turbo/`, `.parcel-cache/`, `dist/` (only with `package.json` sibling) | S |
| `node.bunCache` | `~/.bun/install/cache` | R |
| `node.pnpmStore` | `~/Library/pnpm/store` | R |
| `node.npmCache` | `~/.npm/_cacache` | R |
| `node.yarnCache` | `~/Library/Caches/Yarn` | R |

`dist/` is risky if committed — guard checks `git check-ignore`/`git ls-files dist` and skips if tracked (danger).

### 6.5 Rust
| ID | Path | Risk |
|---|---|---|
| `rust.target` | `<root>/**/target/` (sibling `Cargo.toml`) | S |
| `rust.registry` | `~/.cargo/registry/cache`, `.../src` | R |
| `rust.git` | `~/.cargo/git/checkouts` | R |
| `rust.toolchains` | `~/.rustup/toolchains/*` (all but active) | R |

### 6.6 Editors
| ID | Path | Risk |
|---|---|---|
| `editor.vscode.obsolete` | `~/.vscode/extensions/.obsolete` entries | S |
| `editor.vscode.oldVersions` | any `<publisher>.<ext>-<ver>*` dir not in `extensions.json` | S |
| `editor.cursor.obsolete` | `~/.cursor/extensions` same logic | S |
| `editor.windsurf.obsolete` | `~/.windsurf/extensions` | S |
| `editor.vscode.cache` | `~/Library/Application Support/Code/{Cache,CachedData,GPUCache}` | S |
| `editor.vscode.history` | `.../Code/User/History` (older-than configurable) | D |

This is the highest-yield rule on this machine (11.86G proven).

### 6.7 Containers / VMs
| ID | Path | Risk |
|---|---|---|
| `container.docker.images` | report only: `docker system df --json` (requires daemon) | R |
| `container.rancher.lima` | `~/Library/Application Support/rancher-desktop/lima` | R |
| `container.colima` | `~/.colima` | R |
| `container.minikube` | `~/.minikube/cache` | R |

Daemon-dependent rules degrade gracefully: if socket unreachable → skip with reason.

### 6.8 Android

| ID | Path | Action | Risk | Note |
|---|---|---|---|---|
| `android.sdk.ndk` | `$ANDROID_SDK/ndk/*` (keep active) | Prune | R | **2.8G here**; active NDK from `build.gradle`/`local.properties` |
| `android.sdk.systemImages` | `$ANDROID_SDK/system-images/*` (keep AVD in use) | Prune | R | large per API level |
| `android.sdk.platforms` | `$ANDROID_SDK/platforms/*` (keep 2 newest) | Prune | R | 678M here |
| `android.sdk.buildTools` | `$ANDROID_SDK/build-tools/*` (keep 2 newest) | Prune | R | 188M |
| `android.sdk.sources` | `$ANDROID_SDK/sources/android-*` (not used for building) | Prune | S | 240M here; IDE only |
| `android.sdk.cmake` | `$ANDROID_SDK/cmake/*` (keep active) | Prune | R | 94M |
| `android.sdk.emulator` | `$ANDROID_SDK/emulator` | **never** | — | reported only; reinstall is painful |
| `android.avd.snapshots` | `~/.android/avd/*.avd/snapshots/*` | Delete | S | boot snapshots; **not** `userdata-qemu.img` |
| `android.avd.userdata` | `~/.android/avd/*.avd/userdata-qemu.img` | Delete | **D** | installed apps + user state |
| `android.avd.orphans` | `.avd` dirs with no matching `.ini` | Delete | S | genuinely abandoned |
| `android.emulatorCache` | `~/.android/cache`, `~/.android/breakpad` | Delete | S | |
| `android.gradle.caches` | `~/.gradle/caches` | Delete | R | 3.2G here |
| `android.gradle.daemon` | `~/.gradle/daemon` | Delete | S | 62M |
| `android.gradle.wrapper` | `~/.gradle/wrapper/dists/*` (keep current) | Prune | R | 899M here |
| `android.gradle.projectState` | `<root>/**/android/.gradle/` | Delete | S | ~80M across repos |
| `android.gradle.nativeBuild` | `<root>/**/android/**/.cxx/`, `.externalNativeBuild/` | Delete | S | |
| `android.gradle.build` | `<root>/**/android/**/build/` | Delete | S | |
| `android.genymotion` | `~/.Genymobile/Genymotion` | Prune (keep used image) | **D** | **5.2G here**; deployed VM images, re-download |
| `android.adbLogs` | `~/.android/adb*.log`, `~/Library/Logs/AndroidStudio*` | Delete | S | |

`$ANDROID_SDK` resolution order: `ANDROID_HOME` → `ANDROID_SDK_ROOT` →
`~/Library/Android/sdk` → parse `local.properties` in a scanned project.

### 6.9 Python
`~/.cache/uv`, `~/Library/Caches/pip`, `~/.pyenv/versions` (danger), `~/.cache/pypoetry`.

### 6.10 Misc
`~/.Trash` (danger, prompts), `~/Library/Caches/*` (individual review).

### 6.11 AI coding agents

New `ai` category. These tools grow fast and are *stateful*: the bytes are often session
history, not cache. So most rules are `Prune` or `Compact`, not `Delete`, and the UI must say
what is lost. Category glyph `✻`.

Measured on this machine: opencode 931M (**delegated to `ocsa`**, §6.12), Codex 1.2G,
Claude Code 231M, Windsurf 1.4G, Cursor 856M, Kilo 15M, pi ~0 (installed, unused).

| ID | Path | Action | Risk | Notes |
|---|---|---|---|---|
| ~~opencode~~ | — | **delegated to `ocsa`** | — | See §6.12. StoraClaim never touches OpenCode internals |
| `ai.claude.downloads` | `~/.claude/downloads` | Prune (keep 0 — installer leftovers) | S | 183M, re-downloads on update |
| `ai.claude.telemetry` | `~/.claude/telemetry` | Delete | S | 24M |
| `ai.claude.plugins` | `~/.claude/plugins` | Compact | R | 16M |
| `ai.claude.projects` | `~/.claude/projects/*` | Prune `--older-than 30d` | **D** | JSONL transcripts; contain prompts + secrets in plaintext |
| `ai.claude.backups` | `~/.claude/backups` | Prune | R | |
| `ai.claude.history` | `~/.claude/history.jsonl` | Compact/rotate | R | |
| `ai.claude.versions` | `~/.local/share/claude` old versions | Prune (keep 1) | S | 639M here |
| `ai.codex.packages` | `~/.codex/packages/standalone` old builds | Prune (keep active) | S | **1.1G, biggest AI win** |
| `ai.codex.logdb` | `~/.codex/logs_2.sqlite` (+ `-wal`) | Compact (`VACUUM`, `wal_checkpoint`) | S | 32M here |
| `ai.codex.historydb` | `~/.codex/thread_history_1.sqlite` | Compact | R | 9.1M |
| `ai.codex.sessions` | `~/.codex/sessions/**` | Prune `--older-than 30d` | **D** | Rollout transcripts |
| `ai.pi.sessions` | `~/.pi/agent/sessions` | Prune `--older-than 30d` | **D** | pi agent; absent here → rule skips |
| `ai.pi.logs` | `~/.pi/agent/logs` | Delete | S | |
| `ai.pi.cache` | `~/.pi/agent/cache`, `~/.cache/pi` | Delete | S | |
| `ai.kilo.db` | `~/.local/share/kilo/kilo.db` | Compact + prune logs | R | 14M |
| `ai.windsurf.extensions` | `~/.windsurf/extensions` stale versions | Prune (keep active) | S | **1.4G, same algorithm as editor rules** |
| `ai.cursor.extensions` | `~/.cursor/extensions` stale versions | Prune | S | 856M |
| `ai.gemini.cache` | `~/.gemini/antigravity`, `~/Library/Caches/...gemini` | Delete | S | 30M |
| `ai.codeium.cache` | `~/.codeium/*/cache` | Delete | S | 19M |
| `ai.amp`/`ai.aider`/`ai.continue` | if present: `~/.amp`, `~/.aider`, `~/.continue` sessions+cache | Prune/Compact | R | detected generically |

Design notes:

1. **`ActionCompact` is a first-class operation.** For SQLite: `PRAGMA wal_checkpoint(TRUNCATE)`
   then `VACUUM` (copy-to-temp then swap, so an interrupted run never corrupts the DB), then
   report before/after. Never `VACUUM INTO` with the agent running — detect the process
   (`pgrep -f claude|codex|pi|kilo`) and refuse with a clear message.
2. **Transcripts are danger, always.** They are plaintext prompt history, may contain API keys,
   and are not regenerable. Never pre-selected; `--older-than` required for any bulk pruning;
   hint text warns: "deleting removes your conversation history, including any credentials
   pasted into prompts."
3. **Version pruning uses the running binary**, not mtime: read the active version from
   `<tool> --version` or the launcher symlink, keep exactly that, mark the rest `S`.
   Cross-check with the ships-with-app layouts (`packages/standalone/<ver>` for Codex).
4. **Detect by binary, not by folder.** `~/.pi` exists here with zero sessions; `~/.codex`
   exists without a CLI on PATH. Rules key off `exec.LookPath` + directory presence, and
   `doctor` reports "agent installed but inactive" so empty rules do not clutter the UI.
5. **Secrets in the report.** Paths and sizes only — never read transcript content during scan,
   and never print DB rows. Audit log records path + bytes, nothing else.

### 6.12 External tool delegation — OpenCode belongs to `ocsa`

`ocsa` (OpenCode Storage Analytics, `~/Projects/fakih.net/ocsa`,
`github.com/fakihariefnoto/ocsa`, `brew install fakihariefnoto/tap/ocsa`) already owns this
problem: it understands the SQLite page layout, WAL state, live holders, snapshots and logs,
and it vacuums safely against a running OpenCode. **StoraClaim must not duplicate any of it.**

Hard rule: every path under an OpenCode root is excluded from built-in deletion rules —
`~/.local/share/opencode`, `~/.cache/opencode`, `~/.config/opencode`, `~/.opencode`.
A guard (`Guard.NeverDelete`) rejects them even if a future rule tries.

What StoraClaim does instead — read-only discovery, explicit hand-off:

1. `exec.LookPath("ocsa")`; if absent, emit an informational row
   `✻ opencode  —  managed by ocsa, not installed  · brew install fakihariefnoto/tap/ocsa`
   and never offer to clean it ourselves.
2. If present, run `ocsa status --json` (single object, already defined upstream):
   ```json
   {"data_dir":"…","database":"…","bytes":987000000,"live_bytes":562000000,
    "frozen_bytes":410000000,"reclaimable_bytes":379000000,
    "open":true,"writing":false,"safe_to_run":true,"holders":["opencode"],"wal_bytes":132000}
   ```
   Map to a delegated target: `Category: ai`, `Action: ActionDelegate`,
   `Size: bytes`, `Reclaimable: reclaimable_bytes`, `Risk: safe` when `safe_to_run` else `review`,
   hint: "ocsa reclaims …; OpenCode is running — ocsa can vacuum live".
3. Action in TUI/CLI is a **hand-off, not a deletion**:
   - `enter` / `o` → `tea.ExecProcess(ocsa)` — yields the terminal to ocsa's dashboard, which is
     its own best UI, and returns to StoraClaim on exit.
   - batch/CI → `ocsa claim --yes` (its superset action: vacuum + prune log/tool output).
   - `storaclaim scan --json` reports `"delegated_to":"ocsa"` so scripts do not double-count.
4. Aggregate totals include the delegated reclaimable bytes, labelled separately
   (`opencode 931M · 379M reclaimable via ocsa`) so the dashboard does not overstate what
   StoraClaim itself will do.
5. Config: `integrations.ocsa: auto | always | never` (default `auto` = detect) and
   `integrations.ocsa_binary: ocsa`. `doctor` checks the version and warns on a stale ocsa.
6. The delegation protocol is generic (`internal/integrations`), so future sibling tools
   (e.g. a Codex equivalent) plug in the same way: `status --json` contract, hand-off,
   never reimplement.

This is a product decision, not a limitation: one tool per data model. ocsa knows SQLite
internals; StoraClaim knows the filesystem. Cleanest split is `ocsa` for OpenCode, `storaclaim`
for everything else, and a one-key hand-off between them.

### 6.13 React Native / Expo

RN is a *composite* project: JS toolchain + native iOS + native Android in one repo. Its
artifacts therefore overlap `node`, `apple` and `android` rules, but the probes are different
(`package.json` with `react-native`/`expo`), so it gets its own detector that emits targets with
a `Platform` badge (`ios`, `android`, `cross`) instead of a new category.

| ID | Path | Action | Risk | Note |
|---|---|---|---|---|
| `rn.iosPods` | `<root>/**/ios/Pods/` (when `Podfile.lock` exists) | Delete | S | `pod install` restores |
| `rn.iosBuild` | `<root>/**/ios/build/` | Delete | S | Xcode/RN CLI output |
| `rn.iosDerivedData` | `~/Library/Developer/Xcode/DerivedData/<App>-*` matched to project name | Delete | S | only when attributed to an RN workspace |
| `rn.podCache` | `~/Library/Caches/CocoaPods`, `~/.cocoapods/repos` | Prune | R | `~/.cocoapods/repos` re-clones (large); mark review |
| `rn.androidGradleState` | `<root>/**/android/.gradle/` | Delete | S | |
| `rn.androidBuild` | `<root>/**/android/app/build/`, `android/build/` | Delete | S | |
| `rn.androidNativeBuild` | `<root>/**/android/**/.cxx/`, `.externalNativeBuild/` | Delete | S | |
| `rn.hermesBuild` | `<root>/**/android/app/build/generated/assets/*`, `*.hbc` in build dirs | Delete | S | covered by build rule; listed for explainability |
| `rn.metroCache` | `$TMPDIR/metro-*`, `$TMPDIR/react-*`, `$TMPDIR/haste-map-*`, `node_modules/.cache/metro` | Delete | S | Metro bundler cache, often hundreds of MB |
| `rn.expoCache` | `~/.expo/versions`, `~/.expo/state.json`, `~/Library/Caches/Expo` | Prune | S | versioned Expo CLI copies |
| `rn.expoProject` | `<root>/**/.expo/` | Delete | S | dev-server state |
| `rn.expoDevices` | `~/.expo/devices.json` | **never** | — | login/device pairing |
| `rn.watchman` | `$TMPDIR/watchman-*`, `~/.watchman` (if `watchman` installed) | Delete | S | |
| `rn.fastlane` | `<root>/**/fastlane/{screenshots,test_output,report.xml}` | Prune | R | not build config |
| `rn.detox` | `<root>/**/artifacts/`, `e2e/**/*.png` | Prune | R | test artifacts |

Detection rule (shared with Flutter, §6.2): read only the manifests, never the whole project:

```
pubspec.yaml                                     → flutter project
package.json + deps have react-native|expo       → react-native project
settings.gradle(.kts) or build.gradle only       → plain android project
*.xcodeproj|xcworkspace with no package.json     → plain ios project
```

Targets carry `Platform`: `ios`, `android`, `cross`, `none`. This drives:
- `--platform ios|android|all` filter on `scan` / `clean`
- TUI badge next to the size (`⌬ ios`, `▣ android`, `⇄ cross`)
- the "you only have one simulator left" hint (§6.1 smart ranking) — this machine has a single
  iPhone 17e, so every RN iOS target gets "no other simulator to fall back on" recorded in its hint.

### 6.14 Device keep-list — never prune the simulator in use

The first question for any device rule is *which one do I actually use*. Getting this wrong
costs a reinstall and, on Android, a wiped AVD. So every simulator/emulator target resolves to
either **protected** (keep) or **candidate** (prunable), and protected always wins.

`DeviceKeeper` resolves one protected instance per ecosystem, in priority order. Evidence is
collected without guessing:

**iOS simulators**
1. Booted right now: `xcrun simctl list devices booted`.
2. Pinned in config: `device_keep.ios_udids`.
3. Most recently booted: `simctl list devices --json` → newest `lastBootedAt`; fallback to the
   newest `data/` mtime inside the device dir.
4. Its runtime is protected too: the `Volumes/iOS_*` image the protected device requires
   (`simctl list runtimes` maps UDID → runtime identifier → volume dir).
5. Newest `iOS DeviceSupport` version protected (§6.1).

**Android AVDs (Android Studio / SDK emulator)**
1. Running now: `adb devices` → `emulator-5554` ↔ `adb -s emulator-5554 emu avd name`;
   or a `qemu-system-*` process whose args contain `-avd <name>`.
2. Pinned: `device_keep.avds`.
3. Last launched: newest mtime among `*.avd/userdata-qemu.img`, `*.avd/config.ini`,
   `*.avd/snapshots/**`.
4. Referenced by a project: `.idea/runConfigurations/*.xml` `<option name="AVD_NAME">`, and any
   `local.properties`/`gradle.properties` hit.
5. Its `target=android-<N>` protects the matching `sdk/platforms/android-<N>` and the
   `sdk/system-images/...` API level it boots from.

**Genymotion**
1. Running now: `pgrep -f Genymotion|player --vm-name` and match the `deployed/<name>` path.
2. Pinned: `device_keep.genymotion`.
3. Last launched: newest mtime under `deployed/<name>`.
4. Protects the matching `system-images/<version>` (3.6.2 here) and never touches `ova/` unless
   the device itself is pruned.

**Hard rule:** `~/.Genymobile/Genymotion/settings.json` is never read. It contains account
credentials; StoraClaim uses only directory listings and process inspection there. Same policy
for Android `adbkey*` and Xcode provisioning profiles — size reported, contents never parsed.

Surfacing:

| Where | Behavior |
|---|---|
| `Target.Protected` / `ProtectReason` | set by the keep-list before sizing; e.g. "booted now", "last used 2h ago", "pinned in config", "used by `postify` run configuration" |
| TUI | `⚿` badge, row dimmed, hint line states the reason; `space` on it shows "protected — press `p` to pin/unpin config instead" |
| CLI | protected targets are listed but excluded from `--safe-only` and from `clean` unless `--ignore-lock` is passed; `--ignore-lock` requires a second confirmation and is refused for `--hard` |
| JSON | `"protected": true, "protect_reason": "booted now"` |
| `doctor` | prints the resolved keep-list per platform and how it was decided |
| Scan cache | keep-list is re-resolved on every scan (process state changes); sizes stay cached |

Config:

```yaml
device_keep:
  ios_udids: []            # empty = auto-detect
  avds: []
  genymotion: ["Genymotion Phone"]
  recent_days: 30          # a device unused for longer loses protection (never the booted one)
```

This machine resolves to: iOS = iPhone 17e (only device), Android = `Pixel_8` (only AVD),
Genymotion = "Genymotion Phone" (only deployed device, pinned). Everything else in those trees
becomes a candidate.

---

## 7. Sizing engine

- Walk with `filepath.WalkDir`; per-entry `DirEntry.Info()` → `syscall.Stat_t.Blocks * 512`
  (real APFS allocation, matches `du`), fallback `Size()`.
- Skip symlinks entirely (never follow, count link size only).
- Hardlink dedupe: `(dev, ino)` set; count once. Fixes the "du double-counts" artifact observed
  while measuring VS Code extensions.
- Concurrency: worker pool `runtime.NumCPU()*4`, jobs are discovered targets; walk is sequential
  per target but targets run parallel. Emits `ProgressEvent{TargetID, Done, TotalFiles, Bytes}`.
- Cancellation via `context.Context`; partial results kept.
- Cache: `~/.cache/storaclaim/last-scan.json` keyed by path+mtime for instant re-open (< 200ms).
- Skip network volumes and `~/Library/CloudStorage` by default.

---

## 8. Safety model (the differentiator)

1. **Dry-run default.** `clean` prints the plan and exits 0 unless `--apply`.
2. **Guard validation per target**, before any mutation:
   - resolved path must be inside an allowed root, and not equal to that root
   - final element must match the rule's `MustMatch`
   - reject if path contains `/Documents` unless rule opts in, or contains `.git`, `/System`, `/usr`
   - reject if target is a mount point or has > 0 files modified in last 24h (configurable)
   - depth limit enforcement
3. **Trash-first.** Move to `~/.Trash/StoraClaim/<session-id>/<rel-path>` (same-volume rename,
   atomic and instant), write `manifest.json`:
   ```json
   {"version":1,"session":"20261103-164512","created":"…","entries":[
     {"id":"a1b2","rule":"editor.vscode.obsolete","from":"~/.vscode/extensions/openai.chatgpt-26.917…","to":"…/StoraClaim/…","bytes":700000000}]}
   ```
   `storaclaim restore --session latest` reverses everything.
4. **Type-to-confirm** for danger risk in TUI and for any `--hard`.
5. **Undo window.** Trash not purged by the tool; prints "empty Trash manually to finalize".
6. **No sudo, ever.** Anything requiring root is reported, not executed.
7. **Locking.** `~/.cache/storaclaim/lock` prevents concurrent clean runs.
8. **Audit log.** Append-only `~/.local/state/storaclaim/audit.log` (JSONL) of every mutation.
9. **Compact actions are never destructive.** SQLite path: refuse if the owning agent process is
   running (`pgrep -f claude|codex|pi|kilo`), copy DB → temp, `VACUUM`, atomic rename,
   keep the pre-compaction copy in trash for the session. Abort on any checksum mismatch.
10. **AI transcripts are never auto-selected and never counted as "safe".** `--older-than` is
    mandatory for any `ai.*` danger rule, even with `--safe-only`; hint text warns about
    plaintext prompts and pasted credentials.
11. **Trash restore for prune actions** works per version, not per rule: `restore --id` puts back
    the exact version dir, and `action=prune` entries record which version was kept.
12. **Delegated data is untouchable.** Any path under an OpenCode root (§6.12) is rejected by the
    guard regardless of rule or flag; `--hard --yes` cannot override it. The only operation is a
    hand-off to `ocsa`.
13. **Protected devices are untouchable too.** The keep-list (§6.14) marks the simulator, AVD and
    Genymotion device currently in use; the planner rejects them before any work. `--ignore-lock`
    overrides for dirs, prompts twice, and is refused for `--hard`. Booted-now is absolute: no flag
    removes a device that is running at scan time.

---

## 9. TUI specification

### 9.1 Identity

- Wordmark (block ASCII, 5 rows) rendered on dashboard + `--version`:

```
░█▀▀░▀█▀░█▀█░█▀▄░█▀█░█▀▀░█░░░█▀█░▀█▀░█▄█
░▀▀█░░█░░█░█░█▀▄░█▀█░█░░░█░░░█▀█░░█░░█░█
░▀▀▀░░▀░░▀▀▀░▀░▀░▀░▀░▀▀▀░▀▀▀░▀░▀░▀▀▀░▀░▀
```

- Category glyphs (single width, no Nerd Font dependency):
  `⌬` apple/iOS · `◆` flutter · `⬢` node · `◇` go · `⚙` rust · `▤` editor · `✻` ai agent ·
  `⬡` react-native · `◈` container · `▣` android · `⏣` python · `•` misc
- Platform badge inside a row: `⌬ ios` · `▣ android` · `⇄ cross` (only when target is platform-bound)
- Risk: `●` safe (green) · `◐` review (amber) · `○` danger (red/muted)
- Protected: `⚿` (kept simulator/emulator, row dimmed; reason shown in the inspector)
- Accent: lime `#A3E635` on charcoal `#111318`; secondary cyan `#22D3EE`; borders `#2A2F3A`.

### 9.2 Layout — Dashboard

```
┌─ STORACLAIM ───────────────────────────────────── v0.1.0 ─┐
│ ░█▀▀░▀█▀░█▀█░█▀▄░█▀█░█▀▀░█░░░█▀█░▀█▀░█▄█                   │
│ ░▀▀█░░█░░█░█░█▀▄░█▀█░█░░░█░░░█▀█░░█░░█░█                   │
│ ░▀▀▀░░▀░░▀▀▀░▀░▀░▀░▀░▀▀▀░▀▀▀░▀░▀░▀▀▀░▀░▀                   │
│                                                            │
│  433G / 460G used   ████████████████████████░░░░  94%      │
│  Free 30G  ·  Reclaimable 21.4G (safe 12.1G · review 9.3G) │
├────────────────────────────────────────────────────────────┤
│  ⌬ apple        12.4G   ●●●●●●○○○   6 safe · 2 review      │
│  ▤ editor        3.1G   ●●●●●●●●●● 10 safe                 │
│  ✻ ai agent      3.9G   ●●●●●●○○○○   8 safe · 3 review      │
│  ◆ flutter       4.8G   ●●●●●●●○○○   6 safe · 1 review      │
│  ⬢ node          6.2G   ●●●●●●●●●○   9 safe                │
│  ⬡ react-native  2.1G   ●●●●●●●○○○   6 safe · 2 review      │
│  ◇ go            2.6G   ●●●●●●●●●●  10 safe                 │
│  ⚙ rust          1.1G   ●●●●●●●●●●  10 safe                 │
│  ▣ android       4.3G   ●●●●●●○○○○   5 safe · 3 review      │
└────────────────────────────────────────────────────────────┘
 enter open · / filter · s select safe · c clean · ? help · q quit
```

### 9.3 Layout — Category / Detail

- Two-pane: left = target list (size, risk dot, title, path dimmed); right = inspector
  (hint, restore command, file count, last modified, guard status).
- Multi-select with `space`; header shows Σ selected.
- Sorting: `S` cycles size / modified / name.

### 9.4 Confirm modal (danger + apply)

```
┌─ CONFIRM ─────────────────────────────────────────────┐
│  Reclaim 12.1G · 41 targets → Trash/StoraClaim/…       │
│  Includes 2 review-risk items:                         │
│    ◐ ~/.pub-cache/hosted           1.7G  re-download   │
│    ◐ ~/Library/pnpm/store          742M  re-download   │
│  Restore: storaclaim restore --session latest          │
│                                                        │
│  type  RECLAIM  to continue:  _                        │
└────────────────────────────────────────────────────────┘
```

### 9.5 Cleaning view

Live rows per target (spinner → ✓ 3.6G in 120ms), aggregate bar, then summary panel with
before/after disk gauge and a copy-paste `restore` line.

### 9.6 Keymap

| Key | Action |
|---|---|
| `↑/↓ j/k` | move |
| `tab/shift+tab` | pane focus |
| `enter` | drill into category |
| `esc/backspace` | back |
| `space` | toggle select |
| `s` / `S` | select all safe / all in view |
| `u` | unselect all |
| `c` | clean selected |
| `o` | hand off to owning tool (`ocsa`) when the delegated target is focused |
| `p` | pin/unpin the focused device as protected (writes `device_keep`, §6.14) |
| `r` | rescan |
| `/` | filter |
| `S` | sort cycle (shift) |
| `?` | help |
| `g/G` | top/bottom |
| `q` / `ctrl+c` | quit (warns if cleaning) |

### 9.7 TUI engineering rules

- Single `tea.Model` state machine: `stateScanning → stateBrowse → stateDetail → stateConfirm → stateCleaning → stateResult`.
- All I/O in `tea.Cmd`s; scanner progress via channel + `tea.Program.Send`.
- Resize-aware; minimum 80×24; degrade to single-pane below 100 cols.
- `NO_COLOR` / non-TTY → fall back to plain report automatically.
- Alt-screen on exit restored on panic (`defer recover` + `tea.Exec` guard).

---

## 10. Report / JSON schema (v1)

```json
{
  "schema": 1,
  "generated_at": "2026-11-03T16:45:12Z",
  "disk": {"total": 494000000000, "used": 433000000000, "free": 32000000000},
  "totals": {"reclaimable": 22930000000, "safe": 12990000000, "review": 9940000000},
  "categories": [{"category":"apple","size":13300000000,"safe":6100000000,"targets":8}],
  "targets": [
    {"id":"3f1c2a9b7d10","rule":"apple.xcode.deviceSupport","category":"apple","risk":"safe",
     "action":"prune","path":"~/Library/Developer/Xcode/iOS DeviceSupport/iPhone15,2 26.6 (23G71)",
     "bytes":2791728742,"files":15234,"modified":"2026-09-12T10:03:00Z",
     "title":"iOS 26.6 device symbols (stale)","hint":"Only needed to debug a physical device on iOS 26.6",
     "restore":"auto-downloads when an iOS 26.6 device connects"},
    {"id":"9ad41c07be22","rule":"ai.opencode.delegated","category":"ai","risk":"safe",
     "action":"delegate","delegated_to":"ocsa",
     "path":"~/.local/share/opencode","bytes":930000000,"reclaimable_bytes":379000000,
     "title":"OpenCode (managed by ocsa)","hint":"Run ocsa to vacuum the database; storaclaim never touches it",
     "restore":"n/a - ocsa vacuums in place, no data lost"}
  ]
}
```

`reclaimable_bytes` on a delegated target is **excluded** from StoraClaim's own
`totals.reclaimable`; it is reported alongside as `totals.delegated`, so a script cannot
mistake ocsa's win for one storaclaim performed.

Device targets add `"protected": true|false` and `"protect_reason": "booted now"`. Protected
targets appear in the report (so the user can see what is being kept and why) but are excluded
from every automated selection.

Schema is versioned; `scan --json` is the integration point for CI/pre-commit health checks.

---

## 11. Config

`~/.config/storaclaim/config.yaml`

```yaml
roots:
  - ~/Projects
  - ~/Documents
  - ~/go
depth: 6
min_size: 500MB
ignore:
  - ~/Library/CloudStorage/**
  - ~/Documents/archive/**
rules:
  apple.xcode.deviceSupport:
    keep_versions: 1
  editor.vscode.oldVersions:
    enabled: true
  ai.codex.packages:
    keep_versions: 1
  ai.claude.projects:
    max_age: 30d        # danger rules need an age bound even to appear
  ai.*.sessions:
    max_age: 30d
platforms:
  android_sdk: auto     # auto = ANDROID_HOME → ANDROID_SDK_ROOT → ~/Library/Android/sdk
  xcode_path: auto      # auto = xcode-select -p
  keep_ndk: 1
  keep_platforms: 2
  keep_build_tools: 2
  keep_sim_udid: auto   # auto = most recently booted device
device_keep:
  ios_udids: []         # empty = auto-detect (booted > pinned > most recently booted)
  avds: []
  genymotion: ["Genymotion Phone"]
  recent_days: 30       # unused longer than this loses protection (never if booted now)
integrations:
  ocsa: auto            # auto | always | never
  ocsa_binary: ocsa
trash:
  dir: ~/.Trash/StoraClaim
  retention_days: 14
ui:
  theme: charcoal
  glyphs: unicode   # ascii | unicode
```

Precedence: flags > env (`STORACLAIM_*`) > project `.storaclaim.yaml` > user config > defaults.

---

## 12. Release & distribution (mirrors omssh)

Copy the omssh release machinery verbatim, changing only names. This is a proven
pipeline on the same machine and the same tap, so no new credentials or secrets.

### 12.1 Channels

| Channel | Mechanism |
|---|---|
| GitHub Releases | `.goreleaser.yaml` → `archives` (tar.gz) + `checksums.txt` |
| Homebrew | `brews:` block → `fakihariefnoto/homebrew-tap`, `Formula/storaclaim.rb` |
| `go install` | module path is the channel: `go install github.com/fakihariefnoto/storaclaim@latest` |

### 12.2 `.goreleaser.yaml` deltas from omssh

```yaml
version: 2
project_name: storaclaim

before:
  hooks: [go mod tidy, go test ./...]

builds:
  - id: storaclaim
    main: ./cmd/storaclaim        # omssh uses ./cmd/omssh
    binary: storaclaim
    env: [CGO_ENABLED=0]
    flags: [-trimpath]
    ldflags:
      - -s -w
      - -X main.version={{.Version}}
      - -X main.commit={{.FullCommit}}
      - -X main.date={{.Date}}
    goos: [darwin, linux]         # no Windows in v1: TUI + trash paths untested there
    goarch: [amd64, arm64]
    mod_timestamp: "{{ .CommitTimestamp }}"

brews:
  - name: storaclaim
    repository: {owner: fakihariefnoto, name: homebrew-tap, token: "{{ .Env.TAP_GITHUB_TOKEN }}"}
    directory: Formula
    homepage: "https://github.com/fakihariefnoto/storaclaim"
    description: "Developer storage reclaimer for macOS — scan, explain, safely claim"
    license: "MIT"
    install: |
      bin.install "storaclaim"
    test: |
      assert_match "storaclaim", shell_output("#{bin}/storaclaim version")

changelog:
  use: git                        # local history, not GitHub compare API
  groups:
    - {title: Features, regexp: '^.*?feat(\(.+\))??!?:.+$', order: 0}
    - {title: Fixes,    regexp: '^.*?fix(\(.+\))??!?:.+$',  order: 1}
    - {title: Other,    order: 999}
```

Carry over the two hard-won comments from omssh: **no `wrap_in_directory`** (the formula
does `bin.install "storaclaim"` and expects the binary at archive root) and
**`prerelease: false`** with a version check, because goreleaser skips the Homebrew
formula for prereleases.

### 12.3 Version command

`storaclaim version` must print project name + version/commit/date, exactly like
`omssh version` — that is what `brew test` asserts. Version vars live in `main.go` and are
copied into `internal/version` at startup (omssh pattern), never read from git at runtime.

### 12.4 Workflows

- `ci.yml`: matrix `ubuntu-latest` + `macos-latest`, Go `1.26.x`, steps
  `go mod tidy` diff check → `go build ./...` → `gofmt -l` → `go vet` →
  `go test -race -count=1` → `golangci-lint-action@v8`; separate coverage job uploading
  `coverage.txt`.
- `release.yml`: trigger on `v*` tag **and** `workflow_dispatch` (re-run without re-tagging),
  needs repo secret `TAP_GITHUB_TOKEN` (fine-grained PAT, Contents: read/write on the tap —
  `GITHUB_TOKEN` cannot push to a second repo).
- macOS-only caveat: CI runs on Linux too, so all Darwin-specific code paths (`syscall.Stat_t`,
  `~/Library/...` discovery, trash semantics) must stay behind build tags or
  runtime `GOOS` guards, and their tests must skip on Linux. This is the one structural
  difference from omssh and the main reason to keep `internal/scan` platform-split:
  `size_darwin.go` / `size_other.go`.

### 12.5 `.golangci.yml`

Reuse omssh's file as-is (v2 config: errcheck, govet, ineffassign, staticcheck, unused,
bodyclose, errname, errorlint, exhaustive, gocritic, gosec, misspell, nilerr, noctx,
nolintlint, prealloc, predeclared, revive, unconvert, unparam, whitespace; gofmt+goimports).
Add exclusion for `internal/clean/*` on `gosec` G304 only if justified (path is user-supplied
by design) — but prefer explicit `//nolint:gosec // reason` per call site, since this project
deletes files and the linter is the safety net.

### 12.6 Pre-release checklist (from omssh RELEASING.md)

1. `make check` green.
2. `make snapshot` → inspect `dist/` archives contain only `storaclaim`, `LICENSE`, `README.md`.
3. Dry-run the binary on a scratch HOME: `HOME=$(mktemp -d) ./storaclaim scan`.
4. Tag `v0.1.0`, push tags, let `release.yml` publish; verify formula PR lands in the tap.
5. `brew install fakihariefnoto/tap/storaclaim && storaclaim version`.

---

## 13. Roadmap

| Phase | Scope | Deliverable |
|---|---|---|
| **P0** skeleton | go.mod (module `github.com/fakihariefnoto/storaclaim`, go 1.26), cobra root, `version`, model, config loader, `.golangci.yml`, Makefile, CI | `storaclaim version` + `rules` work, CI green |
| **P1** scan core | sizing engine (darwin/other split), worker pool, rules: **apple/Xcode (all 5 trees)**, **android SDK/AVD**, flutter, **react-native/expo**, editors, **codex+claude-code version/cache**, node, go, rust; **ocsa delegation** (§6.12), **device keep-list** (§6.14) | `scan --json` matches §2 baseline ≥ 90%, delegated opencode shown but never touched |
| **P2** clean + trash | planner, guards, trash move, manifest, restore | round-trip test: clean 1G → restore → byte-identical |
| **P3** TUI | dashboard, list, detail, confirm, cleaning, help (bubbletea v2) | 60fps resize, <150ms open with cache |
| **P4** breadth | remaining rules (android, python, containers, misc, **all AI agents + compact/prune actions**), doctor, config UX | `doctor` reports toolchains + installed agents |
| **P5** ship | `.goreleaser.yaml`, `scripts/release.sh`, `RELEASING.md`, brew tap, README + docs page on fakih.net | `brew install fakihariefnoto/tap/storaclaim` works |


### Testing

- Unit: guard validation table tests (must reject `/`, `~`, `~/.ssh`, symlink escapes, `/System`).
- Unit: size walker vs known fixtures (hardlinks, sparse files, symlinks).
- Golden: JSON schema snapshots.
- Integration: temp HOME with fabricated trees per rule (no touching real dirs).
- Safety harness: property test — for random target sets, `clean` never removes outside `AllowedRoots`.
- Keep-list matrix test (§6.14): fixtures for booted / pinned / recently-used / run-config-referenced /
  stale device, asserting the exact protected set per ecosystem; booted-now must always win.
- Security test: no rule or keep-list path opens `Genymotion/settings.json`, `adbkey*` or
  `Provisioning Profiles` — enforced by asserting a read-denylist in the fs layer.
- Manual QA checklist on this machine (documented expected numbers from §2).

### Definition of done (v1)

`storaclaim` (no args) opens TUI < 150ms with cached results, shows ≥ 90% of the 21G proven
reclaimable on this machine, cleans with type-to-confirm into Trash, and restores byte-for-byte
via `storaclaim restore --session latest`.

---

## 14. Risks & mitigations

| Risk | Mitigation |
|---|---|
| Deleting user data (`dist/`, `Archives`, AVDs) | danger risk + tracked-file check + never default-selected |
| APFS clones inflate reported savings | say "up to", report `Blocks` not apparent; note in UI |
| Slow full scan on huge trees | depth cap, ignore globs, parallel walks, cached last-scan |
| `~/.Trash` fills up | retention warning + `restore`/`empty` guidance; never auto-purge |
| Extension dirs locked while editor runs | detect running app, warn, offer `--force` |
| Rule drift (tool layout changes) | `doctor` + versioned rules + fixture tests |
| Duplicate logic with CleanMyMac | differentiation: dev-aware restore commands + undo + JSON |
| Pruning the wrong NDK / platform / build-tools breaks builds | active version read from `local.properties`, `build.gradle(.kts)`, `ndkVersion`; default keep 1 NDK, 2 platforms, 2 build-tools |
| Keep-list protects the wrong device (stale pin) | `recent_days` window + booted-now always wins + `doctor` prints the decision chain; `p` toggles a pin in seconds |
| Keep-list prunes the device you actually use | booted-now is absolute; AVD/Genymotion protected by process, mtime, run configs and explicit pins — four independent signals |
| Simulator runtime deletion needs sudo | report-only target; action disabled unless `--allow-sudo`, never auto-run |
| RN vs Flutter confusion on shared `android/`+`ios/` layout | project-type probe from manifests (§6.2/§6.13), never path alone |
| Metro/watchman caches are in `$TMPDIR`, wiped by OS | still report; low value but explains "disk full" panics |

---

## 15. Open questions

1. ~~Ship brew formula at v1?~~ **Decided:** yes — reuse omssh's tap (`fakihariefnoto/homebrew-tap`) at P5.
2. Should `clean` support a `--watch` daemon (auto-claim on interval)? (Recommend no for v1.)
3. Trash retention: 14 days default ok, or keep forever until manual?
4. Linux support in v1 (CI compiles it, but rules are macOS-path based) — advertise or gate behind a build tag?
5. First version number: `v0.1.0` (matches omssh's 0.x convention) — confirm.
6. ~~OpenCode rules?~~ **Decided:** delegate to `ocsa` (§6.12) — no OpenCode deletion code in storaclaim.
7. ocsa hand-off: `tea.ExecProcess` full dashboard, or a lightweight confirmation in-place then shell out
   `ocsa claim --yes` and return? (Recommend full dashboard — it is the better UI for that data.)
8. Sudo path for `/Library/Developer/CoreSimulator/Volumes` (16G here): add `--allow-sudo` with an
   explicit `sudo` prompt, or stay report-only forever? (Recommend `--allow-sudo` behind type-to-confirm.)
9. React Native: separate `reactnative` category (chosen) or fold targets into node/apple/android?
   (Separate keeps `--platform` filtering coherent and makes the TUI row meaningful.)

---

## 16. Implementation status (v0.1.0, P0–P3 delivered)

Built and running on this machine. `go test ./...` = 32 tests, `go vet` clean.

| Planned | Status |
|---|---|
| P0 skeleton, config, cobra, CI, goreleaser, release script | done |
| P1 scan core (apple, flutter, android, react-native, node, go, rust, editor, ai) | done — 33 rules + ocsa delegation |
| P2 clean + trash + manifest + restore | done — round-trip tested |
| P3 TUI (dashboard, panes, detail, confirm, cleaning, result, help) | done |
| P4 breadth (containers, python, misc, doctor) | done |
| P5 ship | files in place; tag/push not run |

### Deviations from the plan, and why

1. **Scan cache added as a necessity, not a P1 nicety.** Cold scan of this machine is
   ~40s; a second run is ~4s. Cache key is `path + directory mtime`, and it can only
   misreport a size — the planner re-validates every path, so a stale entry can never
   authorise a deletion. `--no-cache` forces a full measure.
2. **Per-scan filesystem memo.** Twenty rules walk the same project roots; memoising
   `ReadDir` and manifest probes (`rules.ResetFSMemo`) cut discovery from seconds to
   milliseconds. This was the single biggest performance fix.
3. **No SQLite driver.** `ActionCompact` shells out to `sqlite3` (VACUUM +
   wal_checkpoint) and refuses while an agent process is running. Avoids a cgo or a
   40MB pure-Go dependency for a rare action.
4. **Sudo paths are report-only.** Simulator runtimes under `/Library/Developer/...`
   are shown with their true size, never acted on; `--allow-sudo` from the plan is not
   implemented in v0.1.0.
5. **`dist/` is not a target.** It is too easy to commit it; only framework caches with
   an unambiguous owner (`.next`, `.nuxt`, `.svelte-kit`, ...) are offered.
6. **Min size default is 500MB.** Smaller residue is still scanned and visible in the
   TUI per category, but the plain report stays focused.
7. **Editor leftovers now below the threshold** after the 11.86G manual purge — the
   rule is correct, the machine is just clean.
8. **Config path:** `config` lives at `~/.config/storaclaim/config.yaml` on macOS
   despite `os.UserConfigDir` pointing at `~/Library/Application Support`, so docs,
   plan and behaviour agree.
9. **`--platform` accepts `ios|android|all`**, not `cross|none`; those are internal
   values only.

### Known gaps for v0.2

- `storaclaim doctor` does not yet verify rule fixtures against a versioned manifest.
- Simulator-runtime pruning (16G here) needs the sudo flow.
- TUI has no fuzzy filter yet (`/`).
- `clean --older-than` exists but is not wired into the TUI.
- History pruning for Claude/Codex is age-bounded but has no dry-run preview of which
  sessions would go.
