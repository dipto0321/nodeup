# nodeup

> Automated Node.js version upgrade + global package migration CLI.
> Cross-platform · Multi-manager · Zero manual steps.

[![CI](https://github.com/dipto0321/nodeup/actions/workflows/ci.yml/badge.svg)](https://github.com/dipto0321/nodeup/actions/workflows/ci.yml)
[![Release](https://github.com/dipto0321/nodeup/actions/workflows/release.yml/badge.svg)](https://github.com/dipto0321/nodeup/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Go Report Card](https://goreportcard.com/badge/github.com/dipto0321/nodeup)](https://goreportcard.com/report/github.com/dipto0321/nodeup)

Every time Node.js ships a new LTS or Current release, you need to:

1. Look up the new version on nodejs.org
2. `fnm install <version>` (or `nvm install`, or `volta install node@<ver>`, ...)
3. Snapshot your global `npm` packages from the old version
4. Switch to the new version and reinstall every package
5. Optionally clean up the old version

`nodeup` collapses all of that into a single command:

```bash
nodeup upgrade
```

Choose LTS, Current or both. If you choose both, pick the default before
installation begins. Nodeup snapshots the active version’s global npm
packages and verifies them on each new Node version before cleanup.

---

## Features

- 🔍 **Auto-detects** your Node.js version manager: `fnm`, `nvm`, `Volta`,
  `asdf`, `mise`, `n`, `nodenv`, `vite-plus`, `nvm-windows`
- 📦 **Migrates global npm packages** across Node versions automatically
- 🌍 **Cross-platform**: macOS, Linux, Windows (incl. ARM64)
- 💾 **Single static binary** — no runtime, no npm dependency
- 🛡️ **Resumable**: snapshots are written to disk before mutation
- 🧪 **Dry-run mode** — see the plan before anything changes
- 🔌 **Zero lock-in**: works on top of your existing manager, doesn't replace it

## Compatibility notes

A few things worth knowing before you run `nodeup`:

- **`nvm` is a shell function, not a binary** — `nodeup` transparently
  sources `~/.nvm/nvm.sh` (or `$NVM_DIR/nvm.sh`) before calling it. No
  setup required.
- **Multiple managers installed?** `nodeup` prompts you to pick one
  the first time and remembers it in `~/.nodeup/config.yaml`. You can
  override per-invocation with `--manager <name>`.
- **System Node (e.g. installed via Homebrew, apt, or the Windows
  installer) is detected but cannot be upgraded** — install a version
  manager first if you want `nodeup` to manage it.
- **Bundled packages are always skipped during migration**: `npm`,
  `corepack`, and `npx` ship with Node itself and are not reinstalled.
- **Native addons may need a rebuild** after a major Node version
  bump. If something like `node-sass` or `sharp` misbehaves, run
  `npm rebuild -g` against the new version.
- **Concurrent runs are blocked** via a lock file at the platform
  `DataDir` (resolved by `platform.LockPath()` — e.g.
  `~/.local/share/nodeup/nodeup.lock` on Linux,
  `~/Library/Application Support/nodeup/nodeup.lock` on macOS,
  `%APPDATA%\nodeup\nodeup.lock` on Windows). If a run crashes
  mid-upgrade, the next invocation offers to restore from the
  snapshot written at the start. If that snapshot is later deleted,
  the marker is cleared automatically rather than warning forever —
  see [The interrupted-upgrade marker](#the-interrupted-upgrade-marker).

## Installation

Pick the channel that matches how you manage other tools. Use the
matrix below as the entry point — the per-channel sections below it
spell out exactly what to run.

### Pick by who you are

| If you… | Use | Why |
|---|---|---|
| Already use Homebrew for dev tooling on macOS / Linux | **Homebrew** | One command, auto-updates with `brew upgrade`, lives outside any Node install, uninstalls cleanly with `brew uninstall`. |
| Already use Scoop on Windows | **Scoop** | Same shape as Homebrew on the Windows side — `scoop update nodeup` keeps it current, no admin shell needed. |
| Already manage dev tools via `npm install -g` and want a one-liner | **npm wrapper** (`nodeupx`) | No new package manager to set up; the install travels with the Node version it's installed against. Slight catch: a `nodeup` upgrade ships when the wrapper version bumps. The npm name is `nodeupx` because `nodeup` is taken. |
| Are blocked from system package installs but can `npm i -g` | **npm wrapper** | Sandboxed / corp-locked-down machines often allow npm globals where they block system installers. |
| Maintain `nodeup` itself, or want a version pinned to a specific tag without any postinstall network step | **Direct binary download** | You choose the exact release; no installer, no auto-update, no Node coupling. Best for reproducible CI installs. |
| Are a Go developer hacking on `nodeup` and want the latest commit | **`go install`** | Pulls the current source and builds it locally. Fastest iteration loop for contributors. |

### Channels

#### Homebrew (macOS, Linux)

```bash
brew install dipto0321/tap/nodeup
```

Best for: macOS / Linux users who already use Homebrew for tools. The
cask is auto-managed by GoReleaser from `homebrew_casks: {}` in
`.goreleaser.yaml`, so a `v*.*.*` tag updates the tap.

#### Scoop (Windows)

```powershell
scoop bucket add dipto0321 https://github.com/dipto0321/scoop-bucket
scoop install nodeup
```

Best for: Windows users who already use Scoop. The manifest is
auto-managed by GoReleaser from `scoop: {}` in `.goreleaser.yaml`.

#### npm wrapper (any platform with Node ≥ 18)

```bash
npm install -g nodeupx
```

The wrapper is published as **`nodeupx`**, not `nodeup`, because
the bare `nodeup` name on npmjs.com is owned by an unrelated,
dormant 2015 package (`romanmt/nodeup` — "a simple cluster
implementation for node"). The downloaded binary still installs
as the `nodeup` CLI on your `$PATH`.

> **npm 12+:** npm's `allowScripts` gate blocks install scripts for
> packages that aren't on an allowlist. `nodeupx` needs its
> `postinstall` to download the binary, so approve it once:
> `npm install-scripts approve nodeupx && npm install -g nodeupx`.
> See [`nodeup-npm/README.md`](./nodeup-npm/README.md#npm-12-approve-the-install-script).

Best for: anyone who treats their global npm install as the source
of truth for CLI tools — typical in JavaScript / TypeScript projects.
The wrapper is a thin downloader (`scripts/install.js`) that fetches
the matching static Go binary from the GitHub release tagged by this
package's `binaryVersion` field. See
[`nodeup-npm/README.md`](./nodeup-npm/README.md) for the install
mechanics, updating behavior, and uninstall behavior.

#### Direct binary download

Best for: CI pipelines, lock-down environments, and anyone who wants
zero install ceremony. Grab the archive for your OS/arch from the
[Releases page](https://github.com/dipto0321/nodeup/releases):

```bash
# macOS Apple Silicon
curl -L https://github.com/dipto0321/nodeup/releases/latest/download/nodeup_$(curl -s https://api.github.com/repos/dipto0321/nodeup/releases/latest | grep tag_name | cut -d'"' -f4 | tr -d v)_darwin_arm64.tar.gz | tar xz
sudo mv nodeup /usr/local/bin/

# Linux x86_64
curl -L https://github.com/dipto0321/nodeup/releases/latest/download/nodeup_*_linux_amd64.tar.gz | tar xz
sudo mv nodeup /usr/local/bin/

# Windows (PowerShell)
curl -L https://github.com/dipto0321/nodeup/releases/latest/download/nodeup_$(curl -s https://api.github.com/repos/dipto0321/nodeup/releases/latest | grep tag_name | cut -d'"' -f4 | tr -d v)_windows_amd64.zip -OutFile nodeup.zip
Expand-Archive nodeup.zip -DestinationPath .
```

#### From source

```bash
go install github.com/dipto0321/nodeup/cmd/nodeup@latest
```

Requires Go 1.24+ (matches `go.mod` and the CI pin). Best for:
`nodeup` contributors and anyone who wants to track `main` between
releases.

## Quickstart

```bash
# See what's available without installing anything
nodeup check

# Choose releases interactively. The upgrade command also accepts update.
nodeup update

# Choose both and set LTS as the default without a release prompt
nodeup upgrade --both --default lts

# Just LTS
nodeup upgrade --lts

# Just Current
nodeup upgrade --current

# Plan only — no changes
nodeup upgrade --dry-run

# Unattended, with explicit choices and no deletion of old versions
nodeup upgrade --both --default current --yes --no-cleanup
```

With `--yes` alone, nodeup preserves the previous unattended behavior.
It selects both and defaults to the last newly installed version (Current
when both are new). Use `--no-cleanup` to keep older versions with `--yes`.

### Recover missing globals after an earlier upgrade

Normal upgrades only migrate to newly installed versions. If an earlier
upgrade left you with empty globals, identify an installed source version
that still has your packages. For example, with Vite+ and Node 22.16.0
as the source, run the following commands, substituting your actual version.

```bash
vp env list node
vp env exec --node 22.16.0 npm ls -g --depth=0
nodeup update --manager vite-plus --migrate-from 22.16.0 --no-cleanup
```

Select the releases you want to repair. This explicitly replays the
source package versions even onto already installed targets and can
replace a different version of the same package. Use `--dry-run` to see
the targets first. The source must still be installed. The `n` manager
shares a single prefix and does not support `--migrate-from`.

Check a specific Vite+ runtime with `vp env exec --node <version> npm ls -g --depth=0`.
A project pin or shell override can keep your terminal on a different
version from the new default. Only npm globals are migrated. Tools managed
separately by `vp install -g` or Volta stay in their own inventories.

### Cleanup

After a successful upgrade, `nodeup upgrade` prompts you about removing old
Node.js versions — answering **y** deletes all of them, typing a specific
version (e.g. `20.18.0`) deletes only that one, and **N** (or empty enter)
keeps everything. The candidates exclude the new LTS / Current we just
installed plus the version that's currently active on your shell. Skip
the prompt entirely with `--no-cleanup` or pre-decide with `--cleanup`.
See [docs/managers.md](docs/managers.md#post-upgrade-cleanup) for the
full set of cleanup flags and per-manager behavior.

If you have multiple managers installed, `nodeup` will prompt you to pick one
the first time and remember it in `~/.nodeup/config.yaml`.

## Commands

```
nodeup upgrade              Choose LTS, Current or both (alias: update)
nodeup check                Show what's available, install nothing
nodeup list                 List installed versions via your manager
nodeup packages             Manage global package snapshots
nodeup config               Manage nodeup configuration
nodeup version              Print version info
```

Run `nodeup <command> --help` for the full flag reference.

### Reclaiming snapshot space

`nodeup upgrade` writes a snapshot of your global npm packages before it
migrates them, so it can roll back if something goes wrong. Once the
migration has replayed those packages onto the new Node version, the
snapshot has served its purpose — and nodeup deletes it automatically.

Snapshots that survive a *failed* migration are deliberate: they're the
rollback payload the interrupted-upgrade warning points at, and they stay
on disk until you deal with them. `nodeup packages cleanup` is how you
deal with them:

```bash
nodeup packages cleanup              # pick files to delete (multi-select)
nodeup packages cleanup --list       # show what would be deleted, delete nothing
nodeup packages cleanup --all --yes  # delete every snapshot, no prompt
nodeup packages cleanup --reports    # clean up migration reports instead
```

Pass `--keep-snapshots` to `nodeup upgrade` (or set
`packages.keep_snapshots: true` in the config) if you'd rather keep the
rollback payloads around for manual replays.

### The interrupted-upgrade marker

When `nodeup upgrade` starts a migration it writes an *upgrade marker*
(`~/.nodeup/upgrade-in-progress.json`) so an interrupted run can be
detected and replayed. While the marker's snapshot is still on disk, every
`nodeup` command tells you how to resume:

```
⚠ Detected an interrupted upgrade (snapshot: .../fnm-26.10.0.json, started: 2026-10-22T10:28:49+06:00).
⚠ To resume: `nodeup packages restore --from .../fnm-26.10.0.json`
```

If the snapshot is deleted — by the auto-reclaim after a successful
migration, or by `nodeup packages cleanup` — the marker is *stale*: there
is nothing left to resume, and the hint it prints cannot work. nodeup
detects that and clears the marker on the next run, so the warning stops
rather than repeating forever.

You can also clear one by hand:

```bash
nodeup packages cleanup --stale-sentinel
```

That only ever clears a **stale** marker. A marker whose snapshot still
exists represents a genuine interrupted migration, and nodeup refuses to
throw it away — replay it with the `nodeup packages restore --from ...`
command the warning prints.

## How it works

In short:

1. **Detect** which version manager(s) are installed
2. **Resolve** to a single manager (prompt if multiple)
3. **Fetch** the latest LTS and Current from `nodejs.org/dist/index.json`
4. **Diff** installed vs remote to compute the upgrade plan
5. **Snapshot** the active managed version’s npm globals once
6. **Install** missing releases and set the selected default
7. **Migrate** and verify globals for each new version using its own npm
8. **Clean up** old versions after successful verification

## Configuration

The optional config file lives at `~/.nodeup/config.yaml`:

```yaml
manager: fnm
track:
  lts: true
  current: false
packages:
  migrate: true
  strategy: exact   # exact | latest
  skip:
    - npm
    - corepack
  keep_snapshots: false  # true = never auto-delete upgrade snapshots
cleanup:
  auto: false
  prompt: true
cache:
  ttl: 3600
```

Flags override env vars (`NODEUP_MANAGER`, `NODEUP_TRACK_LTS`, `NODEUP_CACHE_TTL`)
override the file. Manage it with `nodeup config {show,get,set,init}` — for
example `nodeup config set manager fnm` writes through to the file (refuses
to write invalid values, refuses to overwrite on `init` without `--force`).
See [`docs/configuration.md`](./docs/configuration.md) for the full schema.

## Project status

Current release: **v1.2.5** (`nodeupx@1.2.5` on npm — the wrapper
publishes automatically alongside the tag). See `CHANGELOG.md` for the
v1.1.0 → v1.2.5 history.

| Phase | Status | What shipped |
|---|---|---|
| 1 — Detector engine | ✅ | 9/9 managers detected (`fnm`, `nvm`, `Volta`, `asdf`, `mise`, `n`, `nodenv`, `vite-plus`, `nvm-windows`) |
| 2 — Node version API | ✅ | `nodeup check` + nodejs.org/dist/index.json fetch + TTL cache + HTTP retry/backoff/timeout |
| 3 — Package snapshot/restore | ✅ | `nodeup packages {snapshot,restore,diff,cleanup}` + interrupted-upgrade sentinel + MigrationReport |
| 4 — Upgrade command | ✅ | End-to-end `nodeup upgrade` with snapshot → install → migrate → cleanup |
| 5 — Config subsystem | ✅ | YAML config at `~/.nodeup/config.yaml` + `config {show,get,set,init}` + env vars |
| 6 — Cross-platform polish | ✅ | `QuotePath`, interrupted-upgrade replay, system-node classifier, lock file |
| 7 — Distribution packaging | ✅ | GoReleaser + brew tap + Scoop bucket + npm wrapper (`nodeupx` via OIDC Trusted Publishing) |
| 8 — Tagged releases | ✅ | `v1.0.0` shipped (PR #35); `v1.1.0` shipped with the `internal/ui` rollout (`#117`/`#118`/`#119`); `v1.2.0` adds Vite+ support (`#124`); `v1.2.1` repairs the npm install path (`#126`); `v1.2.2` stops the snapshot leak (`#130`); `v1.2.3` fixes the wrapper's `tar` advisory (`#136`); `v1.2.4` stops the stale upgrade marker from warning forever (`#141`). `v1.2.5` adds release and default selection and verifies global package migration (`#146`). |

**Release train:** every `v*.*.*` tag triggers GoReleaser → brew cask
push → Scoop manifest push → `nodeupx` publish via OIDC. To ship a
new version: see `docs/release-checklist.md`.

## Docs index

| Topic | Doc |
|---|---|
| Supported version managers, detection, locking to one | [`docs/managers.md`](./docs/managers.md) |
| Config schema, precedence rules, env vars | [`docs/configuration.md`](./docs/configuration.md) |
| Install channels (Homebrew / Scoop / npm / binary / source) | [`docs/installation.md`](./docs/installation.md) |
| First-stable + patch release runbook | [`docs/release-checklist.md`](./docs/release-checklist.md) |

## Contributing

See [`CONTRIBUTING.md`](./CONTRIBUTING.md) for the working contract —
branching, Conventional Commits rules, local dev (`make ci`), PR
workflow, issue / security etiquette, and coding style.

## License

[MIT](./LICENSE) © dipto0321