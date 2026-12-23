# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [1.2.5] - 2026-12-23

### Fixed
- Interactive upgrades now ask for LTS, Current or both, then ask for
  the default when both are selected. `update` is an alias for `upgrade`.
  Scripts can use `--both --default lts` or `--both --default current`.
- Migrate npm globals from the active managed Node to every new runtime.
  Verify installed versions and keep failed targets available for retry.
  Use `--migrate-from <version>` to repair previously installed targets.
- Recognize Volta's runtime rows and use the user-level default command
  for modern asdf versions.

## [1.2.4] - 2026-11-02

### Fixed
- The "Detected an interrupted upgrade" warning could fire forever,
  pointing at a file that no longer existed. The upgrade *marker*
  (`<DataDir>/upgrade-in-progress.json`) is deliberately left behind
  when a migration fails, so the user can replay it — but the
  *snapshot* it points at does not necessarily survive: v1.2.2's
  auto-reclaim (#130) deletes it once the migration has replayed the
  packages, and `nodeup packages cleanup` lets the user delete any
  snapshot by hand.

  When that happened the marker outlived its payload, and every
  `nodeup` invocation printed a warning whose own recovery command was
  guaranteed to fail:

  ```
  ⚠ Detected an interrupted upgrade (snapshot: .../fnm-26.10.0.json, started: 2026-10-22T10:28:49+06:00).
  ⚠ To resume: `nodeup packages restore --from .../snapshots/fnm-26.10.0.json`
  • No snapshot files found.
  ```

  The marker lives outside the snapshots directory, so
  `nodeup packages cleanup` never touched it and the user had no way
  to dismiss it.

  The warning now validates its own advice: if the snapshot is still
  on disk, this is a genuine interrupted upgrade and the warning and
  resume hint are unchanged (the #46 contract — a failed restore MUST
  leave the marker armed so the migration can be replayed). If the
  snapshot is gone, the marker is stale; nodeup says so and clears it
  instead of printing a hint that cannot work.

  Clearing is race-safe. The marker is claimed with an atomic rename
  before it is inspected, so a concurrent `nodeup upgrade` that arms a
  fresh marker in the meantime can never have it deleted out from
  under it — the fresh marker is put back untouched.

### Added
- `nodeup packages cleanup --stale-sentinel` clears a stale upgrade
  marker on demand. It refuses to clear a marker whose snapshot still
  exists: that one represents a genuine interrupted migration, and
  throwing it away would lose the only breadcrumb telling the user how
  to replay their global npm packages.
- `docs/release-checklist.md` now documents the full verification
  procedure for the npm wrapper's install path: the published-metadata
  check, `npm audit` against the published package, the npm 12
  `allowScripts` gate and its remedy, and the `xattr -p
  com.apple.quarantine` check on the downloaded binary. Also warns
  that the npm registry takes a few minutes to propagate, so the
  `publish-npm` job going green does not mean the version is visible
  on npmjs.com yet.

### Fixed (tests)
- A CLI test that built a root command ran against the developer's
  real `$HOME`, so it probed — and, after the marker fix above, could
  delete — the real upgrade marker. The test now redirects the data
  dir, and a new AST-based guard test fails any future test that
  constructs a root command without doing so.

## [1.2.3] - 2026-11-02

A wrapper-only release. The Go binary is unchanged from v1.2.2 — this
version republishes the npm wrapper with the dependency fix and the
documentation below.

### Fixed
- The npm wrapper's `tar` dependency was pinned to `6.2.1`, which npm
  itself flags as deprecated ("Old versions of tar are not supported,
  and contain widely publicized security vulnerabilities"). `npm audit`
  against the published wrapper reports **1 critical and 1 high**
  vulnerability, all of them in `tar` — the hardlink-path-traversal,
  symlink-poisoning, and file-smuggling advisories that apply to the
  archive-extraction path the wrapper uses to unpack the release
  tarball.

  Bumped to `tar@7.5.22`, which is past the advisory range
  (`<=7.5.20`). `npm audit` is now clean: **0 vulnerabilities**.

  The bump raises the wrapper's Node floor from 14 to 18, because
  `tar@7` declares `engines: { node: ">=18" }`. The wrapper's own
  code is unchanged and still runs on Node 14 — the floor comes from
  the dependency.

  Verified end-to-end: the wrapper's `extractTarGz` path (with its
  zip-slip `filter` guard) extracts the real v1.2.2 release archive
  correctly under `tar@7`, producing the binary at the expected size.

### Added
- The npm wrapper README (and the main README / installation docs) now
  explain npm 12's `allowScripts` gate. npm 12 **blocks install
  scripts** for packages that aren't on an allowlist, and `nodeupx`
  needs its `postinstall` to download the binary — so on npm 12+ a
  fresh `npm install -g nodeupx` finishes with the wrapper in place
  but **no binary** and `nodeup` missing from `$PATH`. The fix is
  `npm install-scripts approve nodeupx`, which the docs now spell
  out.

## [1.2.2] - 2026-11-01

A patch release that **stops the snapshot leak**, gives the user
explicit control over whatever is left on disk, and **unblocks macOS
Gatekeeper** so the CLI actually runs after installation.

Nothing in nodeup ever deleted a snapshot file. `nodeup upgrade`
writes one snapshot of the global npm packages per installed Node
version so the migration can be rolled back or replayed — and then
never removed it. The set only ever grew: one file per `(manager,
Node version)` pair the user had ever installed, plus the orphan
left behind by an upgrade that failed partway. The migration reports
in `<DataDir>/reports/` leaked the same way, with unbounded
random-suffixed filenames.

### Fixed
- The upgrade flow now reclaims the snapshots it wrote, once they
  have served their purpose. The snapshots are deleted only when the
  migration actually replayed them onto the new Node version — or
  when there was nothing to migrate at all, in which case they are
  redundant copies of the current state. A snapshot whose contents
  were **not** replayed survives, because on the failure path it is
  the only record of the user's globals and the "interrupted upgrade"
  warning points straight at it. Closes #128.
- The upgrade sentinel (`<DataDir>/upgrade-in-progress.json`) was
  armed even when there was nothing to install. `restoreSucceeded`
  then never became true, so the sentinel was never cleared — and
  *every* subsequent `nodeup` invocation warned about an interrupted
  upgrade that never happened. The sentinel is now armed only when
  there is actually something to install.
- `nodeup packages snapshot` captured the wrong version. It returned
  `versions[0]` — the **lowest** installed version, because
  `ListInstalled` sorts ascending. On a machine with Node 18 and
  Node 20 it captured the (usually empty) 18 install and filed it
  under the 20.x filename, producing a snapshot useless as a restore
  source. It now prefers the manager's *active* version
  (`Manager.Current`) and falls back to the **highest** installed
  version for managers that cannot report one (`nvm-windows` returns
  "not implemented").
- Snapshot writes are now atomic. A crash mid-write left a truncated
  file that the snapshot lister silently skipped — an invisible
  orphan that could never be cleaned up. Writes go through a `.tmp`
  file plus a rename.
- **macOS Gatekeeper could block `nodeup` from running at all.**
  macOS stamps files downloaded from the internet with the
  `com.apple.quarantine` extended attribute, and Gatekeeper refuses
  to execute an unsigned binary that still carries it — the kernel
  kills the process *before* `main()` ever runs:

  ```
  ASP: Security policy would not allow process: 82275, /opt/homebrew/Cellar/nodeup/1.2.1/bin/nodeup
  ```

  `nodeup` ships as an unsigned Go binary (no Apple Developer ID
  certificate), so this was fatal for it: the command produced no
  output and no error, it just died. Homebrew quarantines every
  artifact it downloads and propagates the attribute to the files it
  extracts, so `brew install dipto0321/tap/nodeup` produced a
  `nodeup` that could not be executed.

  The fix is at install time, in both download channels:

  - The Homebrew cask now carries a `postflight_steps` hook that runs
    `xattr -dr com.apple.quarantine` on the staged path, so the
    attribute is gone before the binary is linked into the prefix.
  - The npm wrapper's `install.js` strips the attribute from the
    extracted binary before it is moved into place.

  Both paths are best-effort — an install never fails because the
  attribute could not be removed — and both are no-ops on platforms
  without the attribute. The recovery command for an already-broken
  install is `xattr -dr com.apple.quarantine "$(command -v nodeup)"`;
  see `docs/installation.md` for the details, including the
  `chmod u+w` variant needed when the binary is not writable.

  Note that the fix **cannot** live inside the Go binary: a
  quarantined executable is killed before its first instruction, so
  `main()` never runs and no amount of self-repair code can strip the
  attribute. Closes #132.

### Added
- `nodeup packages cleanup` — delete the snapshot and migration-report
  files nodeup keeps on disk. It lists what's there (name, size, mtime)
  and lets you pick files one by one (multi-select) or delete them all
  at once. `--list` shows what would go without deleting anything,
  `--reports` targets the report files instead of the snapshots, and
  `--yes` skips the confirmation prompt (it implies `--all`).
- `--keep-snapshots` on `nodeup upgrade`, plus the
  `packages.keep_snapshots` config key and the
  `NODEUP_PACKAGES_KEEP_SNAPSHOTS` environment variable, to opt out of
  the automatic snapshot deletion.

### Changed
- The GoReleaser configuration no longer relies on deprecated keys
  (`archives[].format` → `formats`, `brews:` → `homebrew_casks:`), and
  the build metadata ldflags moved out of `builds[].flags` into the
  dedicated `builds[].ldflags` key. Passing ldflags through `flags`
  produced two `-ldflags` arguments on the `go build` command line,
  and Go takes the last one — so our `-X main.commit=…` was silently
  dropped and the shipped binary reported GoReleaser's defaults
  instead. Closes #129.

## [1.2.1] - 2026-11-01

A patch release that repairs the **npm install path**, which has been
broken for every user since v1.1.0.

`nodeup-npm/scripts/install.js` validates the redirect GitHub serves
for release-asset downloads against a host allowlist. GitHub now
serves release assets from `release-assets.githubusercontent.com`, but
the allowlist only listed `objects.githubusercontent.com` — so the
wrapper refused the redirect and `npm install -g nodeupx` aborted
before it could fetch the binary:

```
nodeup: refusing to follow redirect from
https://github.com/dipto0321/nodeup/releases/download/v1.2.0/checksums.txt
to https://release-assets.githubusercontent.com/...: host
release-assets.githubusercontent.com is not in the allowlist
```

The allowlist was introduced in #91 (`cb425a9`, 2026-07-04), when
GitHub was still redirecting to `objects.githubusercontent.com`. The CDN
host changed out from under the wrapper, and nothing failed loudly
until the next install — so the breakage was silent for four months.

Both hosts are GitHub-controlled, so allowing both preserves the
security property #91 was after: an attacker still cannot redirect
the download to a host they control.

The Homebrew tap, the Scoop bucket, and direct binary downloads were
never affected — they don't go through this redirect-validation path.

### Fixed
- `nodeup-npm/scripts/install.js`: accept
  `release-assets.githubusercontent.com` as a release-asset redirect
  target, alongside `objects.githubusercontent.com`. Restores
  `npm install -g nodeupx` on every platform. Closes #126.

## [1.2.0] - 2026-11-01

The headline of this release is **Vite+ support** — `nodeup` now
recognizes [Vite+](https://viteplus.dev), VoidZero's unified
toolchain, as a Node.js version manager. Vite+ users previously got
"no Node.js version manager detected" from `nodeup upgrade`; PR #124
adds a `VitePlus` manager that drives `vp env` directly, bringing the
supported-manager count from 8 to 9.

Vite+'s `vp env` subcommand exposes exactly the operations nodeup
needs from a version manager, so the integration is complete rather
than detection-only: `vp env list node --json` for the installed
set, `vp env current node --json` for the active version, and
`vp env {install,uninstall,use,default} node@<v>` for the mutations.
The global npm prefix resolves to
`<data>/js_runtime/node/<v>/lib/node_modules`.

The data-directory resolution mirrors upstream's own chain
(`VP_HOME` → `<home>/.vite-plus` → `VP_DATA_DIR` → the XDG/platform
default). All candidates are returned rather than just the first hit,
so nodeup can still find Node installs when the shell it runs in
doesn't carry the same Vite+ environment variables that `vp` itself
would resolve.

One subtlety is worth calling out for reviewers: Vite+ can run in
`system_first` mode, where the shims prefer the system Node over a
managed runtime. In that mode `vp env current` reports the *system*
version, so `Current()` returns an error instead of that version.
nodeup treats a failed `Current()` as "active version unknown" and
fails closed on cleanup (issue #58) rather than attributing a system
install to the Vite+-managed set.

Also included: the system-node classifier now treats
`<data>/js_runtime/node` as manager-managed, so a Vite+-managed `node`
on PATH no longer trips the "nodeup does not recognize this layout"
warning.

### Added
- Vite+ (`vp`) support as a ninth version manager
  (`internal/detector/viteplus.go`): detection (`vp` on PATH or
  `<data>/bin/vp` on disk, no subprocess), version parsing, installed-
  version listing, active-version query, install / uninstall / use /
  set-default, and global npm prefix resolution. Registered in the
  detector registry for both unix and Windows, with the per-manager
  detection order unchanged (fnm still wins). Closes #123.

### Fixed
- The Vite+ data-dir detection branch now checks for `vp.exe` as well
  as `vp`, so a Vite+ install whose binary isn't on PATH is detected
  on Windows. `exec.LookPath` applies `PATHEXT` for PATH lookups,
  but a direct filesystem stat has to apply the suffix itself.

## [1.1.0] - 2026-07-05

The headline of this release is the **`internal/ui` rollout** — the
SPEC.md `V2` invariant that every user-facing string in `internal/`
and `cmd/` flows through the `ui` package is now enforced (not just
aspirational). Three PRs shipped this: `#117` adds bubbletea-backed
spinners for long-running steps, `#118` adds huh-backed interactive
prompts (Confirm / Select), and `#119` migrates every remaining
`cmd.Printf` / `fmt.Fprintf` call site in `internal/cli/*` to
`ui.Writer.{Info,Success,Warn,Error,Println}`. FancyMode (lipgloss
glyphs + colors) and the animated braille-pattern spinner now
appear uniformly across every command when stdout and stdin are
both TTYs; PlainMode (no decoration) stays the default for pipes,
CI, and `--no-color`.

Also included: a `chore(ci)` relaxation of the commitlint
`footer-max-line-length` rule from 100 to 200 chars. Admin
squash-merge footers (the "Closes #N. ..." / "Part of #N. ..."
trailers) routinely exceed 100 chars when they summarize a PR body,
and the strict 100-char cap was breaking CI on every push-to-main
after such a merge. The relaxation unblocks the release pipeline
without weakening the body-length guard for hand-authored commits.

## [Unreleased]

### Added
- `internal/ui` package: the single source of truth for user-facing
  output. Two implementations of a `Writer` interface —
  `PlainWriter` (no ANSI, no decoration, used when stdout/stdin
  aren't TTYs or when `--no-color`/`NO_COLOR` is set) and
  `FancyWriter` (lipgloss-styled, used in real terminals). The mode
  decision lives in `ui.DecideMode` and is computed once per
  invocation in root.go's `PersistentPreRunE`, then stashed on
  `cmd.Context()` so subcommands read it via a tiny `writerFromCmd`
  helper rather than constructing their own. `nodeup version` is
  migrated as the proof-of-concept for the larger migration; the
  remaining commands (upgrade, check, list, packages, config) are
  migrated in follow-up PRs per #74's phasing. Spinners and
  interactive prompts (bubbletea + huh) ship in later PRs in the
  same series. Closes #74 (PR1 of 4).
- Post-upgrade cleanup prompt (`nodeup upgrade`): after a successful
  upgrade, nodeup asks whether to delete the old Node.js versions
  left behind. The prompt offers three options — `y` deletes every
  candidate, typing a specific version (e.g. `20.18.0`) deletes only
  that one, and `N` (or empty enter) skips. Candidates are computed
  as `installed \ {new LTS, new Current, currently active}`, where
  the active version is detected via `<manager> current` (or per-
  manager equivalent). The new `Manager.Current()` interface method
  backs the exclusion — nvm-windows returns the
  `ErrNVMWindowsNotImplemented` sentinel and the exclusion is
  skipped. New flags: `--cleanup` (auto-confirm), `--cleanup-version
  <v>` (repeatable, picks specific versions), plus the existing
  `--no-cleanup` to skip the prompt entirely. Config equivalents
  (`cleanup.auto`, `cleanup.prompt`) ship under the same names; see
  `docs/managers.md#post-upgrade-cleanup` for the full precedence
  table. Closes #41.
- Native mutation commands for all 7 working managers (fnm, nvm,
  Volta, asdf, mise, n, nodenv): `Install`, `Uninstall`, `Use`,
  `SetDefault`, and `GlobalNpmPrefix` are now real shell-outs rather
  than stubs returning `ErrXxxNotImplemented`. Volta's `SetDefault`
  and n's `SetDefault` are intentional no-ops (those managers pin
  per-project, not per-machine). `GlobalNpmPrefix` returns the
  per-version npm global modules directory for each manager's on-
  disk layout, which the migration step needs to enumerate packages.
  nvm-windows remains unsupported (no install/uninstall CLI on that
  platform); its stubs still return
  `ErrNVMWindowsNotImplemented` so callers can detect and skip.
  Per-manager cleanup behavior is documented in
  `docs/managers.md#post-upgrade-cleanup`.

### Added (continued)
- YAML config file support (`internal/config`): the documented schema
  from `docs/configuration.md` is now first-class. Settings live in
  `~/.nodeup/config.yaml` (override with `$NODEUP_CONFIG` or redirect
  `$NODEUP_HOME`) and are merged with env vars and built-in defaults
  using a four-layer precedence chain (defaults < file < env < CLI
  flags). Every field — including `track.lts: false` and other
  explicit-zero values — is preserved across round-trips via a per-
  field set-flag overlay so partial files don't clobber defaults.
  Saves are atomic (temp + rename, mode 0600) and refuse to persist
  invalid configs.
- `nodeup config` subcommands:
  - `show` — print the merged effective config as YAML (the output
    round-trips with the file format).
  - `get <key>` — read a single dotted key (e.g. `packages.skip`).
  - `set <key> <value>` — edit a key in the file layer and save it.
    Validates before writing; rejects unknown keys and bad values.
  - `init [--force]` — scaffold a fresh config at the default path;
    refuses to overwrite without `--force`.
- Environment variable overlay (`NODEUP_MANAGER`, `NODEUP_TRACK_LTS`,
  `NODEUP_TRACK_CURRENT`, `NODEUP_PACKAGES_MIGRATE`,
  `NODEUP_PACKAGES_STRATEGY`, `NODEUP_CACHE_TTL`). Parse errors
  include the variable name so env typos surface immediately.
- `nodeup upgrade` now reads its effective config from
  `loadConfigOrDefault()`: `--manager` flag still wins over the file
  value, and `cfg.Packages.Migrate` replaces the hard-coded `true`
  so users can opt out globally.
- System-node classifier (`internal/detector/system_node.go`):
  classifies the `node` binary on PATH into one of `os-package`,
  `snap`, `flatpak`, `homebrew-core`, `manager`, or `unknown`, and
  surfaces a one-paragraph warning when the binary is one nodeup
  cannot (or should not) manage. Wired into `nodeup upgrade`
  (warning to stderr, after manager resolution) and `nodeup check`
  (rendered into the table output and the `--json` envelope).
  Manager-data-dir overrides (e.g. `NVM_DIR=/usr/local/nvm`) take
  precedence so a manager install inside an OS-shaped directory is
  still classified as `manager`. Closes #27.
- Interrupted-upgrade detection and replay: when `nodeup upgrade`
  snapshots packages at the start of a run, it writes a sentinel
  file recording the manager, the pre-upgrade version, and the
  snapshot path. If a subsequent run finds a leftover sentinel, it
  prints a hint to stderr naming the snapshot path and the exact
  `nodeup packages restore --from <path>` invocation the user can
  copy to replay the migration (PR #29). `nodeup packages restore`
  accepts a `--from <snapshot-path>` flag for restoring from a
  non-default location, mirroring the sentinel's stored path.
- `internal/node`: manifest fetch from nodejs.org gained an HTTP
  timeout, context threading, retry-with-backoff for transient
  failures, and atomic cache writes. Previously `FetchManifest`
  called `http.Get(url)` against `http.DefaultClient`, which has no
  timeout — a hung nodejs.org (or a corporate proxy that drops the
  connection silently) could block `nodeup upgrade` / `nodeup check`
  forever, with no way out except Ctrl-C (and even Ctrl-C had no
  effect since no context was threaded through). The new
  `FetchManifestCtx(ctx)` (the existing `FetchManifest()` is kept
  as a `context.Background()`-using wrapper) builds the request via
  `http.NewRequestWithContext`, uses a package-level
  `http.Client{Timeout: 30s}`, and retries up to 3 times with
  exponential backoff (200ms, 400ms, 800ms, capped at 2s) for
  network errors and 5xx / 408 / 429 responses. Permanent 4xx errors
  are not retried. `saveToCache` now writes the data and meta files
  via temp-file + rename so two concurrent `nodeup` invocations
  refreshing the cache cannot leave a mismatched state. The cache
  helpers (`loadFromCacheAt`, `saveToCacheAt`) take explicit
  `cachePaths` so the new tests can drive them hermetically. Both
  CLI callers (`upgrade.go`, `check.go`) now pass
  `cmd.Context()` through. Closes #48.
- Cross-platform path handling: `internal/platform.QuotePath` now
  enforces consistent shell-quoting across all `RunShell` callsites,
  so paths containing spaces (e.g. `C:\Users\Dipto Karmakar\...`)
  are passed through unmodified on Windows and double-quoted on POSIX
  shells. The previous behavior leaked the un-quoted path through
  nvm's `RunShell` call on Windows, breaking installs into
  space-containing paths. Closes #25.

### Changed
- Consolidated the internal `nodeup.md` design doc into `README.md`
  (new "Compatibility notes" subsection, expanded Contributing
  conventions) and stripped the now-dangling `nodeup.md` references
  from source, config, docs, and issue templates. The file is removed.
- Dropped the stale "Placeholder doc" banners from
  `docs/managers.md`, `docs/configuration.md`, `docs/installation.md`,
  and `docs/release-checklist.md` and replaced them with concrete
  pointers to the source files or workflows that govern each doc's
  subject. No content removed; only stale phase references (Phase 5 /
  7 / 8) were rewritten to reflect actual state — Phase 1 (8/8
  managers detected) is now flagged as ✅ in the README's
  `Project status` table.
- `internal/node`: replaced the `(LTS bool, TS string)` pair on
  `ManifestVersion` with a single `LTSCodename *string` so the
  nodejs.org `lts` JSON union (`false` for Current, codename string
  for LTS) decodes cleanly via a custom `UnmarshalJSON`. The previous
  shape silently dropped the `TS` codename whenever `lts` was the JSON
  literal `false`, so `LatestLTS`/`LatestCurrent` could return the
  wrong row. Now both paths share one field and one decoder.

### Removed
- `scripts/issue-workflow.sh` (the bash issue→branch→PR→squash-merge
  orchestrator) has been replaced by the project-local
  `.claude/skills/issue-workflow/SKILL.md` skill. The skill encodes
  the same workflow as AI-orchestrated `TaskCreate` steps so the
  editor doesn't have to shell out to a 265-line bash script. The
  previous entry in this changelog referencing the bash script is
  intentionally not duplicated here — see the squash-merged commit
  `chore(ci): replace issue-workflow.sh shell script with an AI skill`
  for the full rationale.

### Fixed
- `nodeup-npm/package.json`: declare `tar` as an explicit
  runtime dependency. Pre-fix, `nodeup-npm/scripts/install.js`
  did `const tar = require('tar')` at module load time with a
  comment claiming "npm bundles tar; no extra dep" — that
  comment was incorrect. npm uses tar internally, but it is
  not guaranteed to be reachable from an installed package's
  script context: yarn/pnpm do not hoist npm's internals, and
  npm's modern flat-install behavior is incidental. Without
  the explicit dep, `require('tar')` failed immediately on
  every yarn / pnpm install with
  `Error: Cannot find module 'tar'` mid-`postinstall`, on
  every non-Windows platform. yarn/pnpm users were completely
  locked out of the npm install path
  (`docs/installation.md` lists yarn / pnpm alongside npm as
  supported install methods). Pinned to `^6.2.1` to match the
  package's `engines.node: ">=14"` floor (v7 requires Node 16+).
  The misleading comment in install.js is replaced with an
  explicit pointer to this issue + a note that the dependency
  is now declared. Also dropped the unused `zlib` import the
  pre-fix file carried (lint unused statics had not caught it
  because it's not a Go file). The transitive `npm audit`
  warning that surfaces against any unpinned `tar@^6.x` (re:
  #65 / node-tar GHSA advisories) is deferred to issue #65 —
  the v6→v7 bump also forces our `engines.node` floor up to
  16, which is a separate decision. Closes #63.
- `.golangci.yml` / `Makefile` / `.github/workflows/ci.yml`:
  migrated to the golangci-lint **v2** schema. The pre-fix file
  targeted the v1 schema (no `version:` field, flat
  `linters.enable`, `output.formats` as a slice), but the
  Makefile told contributors to `brew install golangci-lint` —
  which installs the current major version, v2.x, today. Any
  contributor with a current Homebrew got
  `Error: can't load config: ... 'output.formats' expected a
  map, got 'slice'` instead of a lint failure, blocking
  `make lint` and `make ci` end-to-end. CI was unaffected
  because `golangci-lint-action@v6` pinned to `version:
  v1.64.8`, but the local dev workflow documented in the
  Makefile was effectively broken. We migrated with
  `golangci-lint migrate` (preserving the original
  exclusions/presets/rationale in hand-written comments),
  bumped CI to `golangci/lint-action@v8` pinned to
  `v2.12.2` (matching what Homebrew ships today), and updated
  the Makefile `lint` target to refuse to run when
  golangci-lint isn't installed and point contributors at
  the exact `go install` command matching the CI pin. The
  same lint set + exclusion rules + presets that v1 ran
  with still apply (`bodyclose`, `contextcheck`, `errcheck`,
  `gocritic`, `govet`, `ineffassign`, `misspell`,
  `staticcheck`, `unused`; `gosimple` is folded into
  `staticcheck` in v2; formatters `gofmt` + `goimports`
  with `local-prefixes: github.com/dipto0321/nodeup`).
  Confirmed locally: `make ci` is now green on a Homebrew
  v2.12.2 install. Closes #62.
- `internal/detector/n.go`: `N.Current()` no longer shells out
  to `n current` — an undocumented subcommand that upstream
  `tj/n` resolves as a label equivalent to "latest" and
  side-effects a download of the newest available Node.js
  version. Pre-fix, every `Current()` invocation would have
  silently mutated the user's machine by running the
  catch-all arm `install "$1"` for "current", which fetches
  the latest semver from nodejs.org, downloads the tarball,
  extracts it, and activates it. Since callers treat
  `Current()` errors as "active version unknown, don't
  exclude it" (the safe-by-convention default per the
  `Manager` interface doc), every n-using machine ran the
  cleanup step without active-version exclusion on every
  invocation — and would now also have the latest version
  installed behind the user's back. The replacement reads
  the active version off `$N_PREFIX/bin/node --version`
  instead: n's `activate` function copies the active
  node binary into that path, so its `--version` is the
  authoritative source for "what's active". Side-effect-free,
  matches every supported n install, and the parser
  (`parseNNodeVersion`) handles both `vX.Y.Z` and bare
  `X.Y.Z` shapes. Doc comments at the top of `n.go` and
  the mutation-methods block both spell out the "do not
  use `n current`" reasoning. New tests in `n_test.go` pin
  the new path (`TestN_Current_InvokesNodeVersionNotNCurrent`
  explicitly fails if the literal `n current` request re-
  appears), parser cases (`TestParseNNodeVersion_*`), and
  error propagation (`TestN_Current_PropagatesRunShellError`,
  `TestN_Current_PropagatesParseError`). The pre-fix tests
  (`TestParseNCurrent_*`, `TestNCurrent_InvokesShell`) are
  deleted — they codified the buggy behavior. Closes #59.
- `internal/cli` (`upgrade.go`): `Manager.Current()` failure no
  longer leaves the active Node.js version unprotected from
  cleanup deletion. Pre-fix, the post-upgrade cleanup step
  silently swallowed `Current()` errors and proceeded with the
  zero `semver.Version` for "active" — which `cleanupCandidates`
  treats as "no active version to exclude" (by design, to avoid
  the zero value matching a real version). The practical effect
  was: a `Current()` failure (e.g. `nvm` after `nvm deactivate`,
  or any transient `node -p` parse hiccup) turned the version
  powering the user's shell into an ordinary cleanup candidate,
  and a `--cleanup` / `--yes` / `cfg.Cleanup.Auto` invocation
  would auto-delete it. We now fail closed: `currentErr != nil`
  sets a new `cleanupConfig.ForcePerVersion` flag (downgrading
  `AutoDeleteAll` to `false` and forcing `PerVersion=true` so
  nothing gets auto-deleted), and surfaces a stderr warning
  explaining why the per-version prompt is firing. The
  `NonInteractive` short-circuit still wins over `ForcePerVersion`
  (skipping cleanup is a stronger fail-closed stance than
  per-version prompting), and the active-version exclusion logic
  in `cleanupCandidates` is intentionally unchanged. New tests
  in `cleanup_test.go` pin the downgrade behavior end-to-end
  (`AutoDeleteAll=true → ForcePerVersion=true` requires per-
  version y/N, `PerVersion=false → ForcePerVersion=true` still
  requires per-version y/N, and `NonInteractive=true +
  ForcePerVersion=true` still skips entirely). Closes #58.
- `internal/cli` (`upgrade.go`): `--yes --no-cleanup` no longer
  silently auto-deletes every eligible old Node.js version. The
  `if yes { ... }` block at upgrade.go:107-111 ran unconditionally
  AFTER the `switch` that was supposed to make `--no-cleanup` win,
  so it flipped `NonInteractive` back to `false` and set
  `AutoDeleteAll=true`, regardless of `noCleanup`. A CI script
  that habitually passes `-y`/`--yes` (the documented
  `--no-cleanup` contract is "never prompt, never delete") would
  therefore lose Node installs it never asked to remove. The
  cleanup-toggle resolution is now factored into a pure helper
  `resolveCleanupConfig(noCleanup, autoCleanup, yes, versions, cfg)`
  in `cleanup.go` so it's testable in isolation; the `--yes`
  block is guarded by `&& !noCleanup`, restoring `--no-cleanup`'s
  precedence. New tests in `cleanup_config_test.go` pin the
  precedence table (including the negative-path matrix where
  `--no-cleanup` beats every other knob). Closes #57.
- `internal/cli/packages.go` (`runRestore` and `runDiff`): the
  `<manager>` positional argument is now validated against a
  canonical allowlist (`detector.IsAllowedManagerName`) before any
  filesystem path is constructed. Pre-fix, the manager name was
  interpolated verbatim into a snapshot filename
  (`fmt.Sprintf("%s-%s.json", managerName, version)`) and the
  result was `filepath.Join`'d into the snapshots dir — and
  `filepath.Join` collapses `..` segments, so a manager name like
  `../../tmp/evil` resolved outside the snapshots directory. An
  attacker with a local file-placement primitive (a shared temp
  directory, a cloned repo containing a payload filename like
  `<prefix>../../tmp/evil-1.0.0.json`) could have the resulting
  snapshot's `Packages` list piped straight into
  `npm install -g <name>@<version>` with no validation. The
  allowlist is built from `detector.AllowedManagerNames()` (a new
  helper that derives the list from `detector.All()`), so the
  set stays in sync with the per-platform build files; the match
  is byte-for-byte case-sensitive (matching the `--manager` flag),
  and the error message surfaces the offender and the allowlist
  so typos remain user-fixable. `internal/detector/manager_names.go`
  (new file) holds the helpers; `manager_names_test.go` pins
  AllowedManagerNames ↔ All() parity and IsAllowedManagerName
  behaviour (incl. traversal payloads, case-fold negativity, and
  near-miss strings). Closes #51.
- `internal/cli`: upgrade loop's restore step was looking up its
  snapshot by the **new** installed Node version
  (`packages.Restore(ctx, mgr, *v)` where `v` came from `toInstall`),
  but the upgrade flow only writes snapshots for the **previously**
  installed versions. The restore then read a non-existent
  `<DataDir>/snapshots/<mgr>-<newVersion>.json`, hit
  `read snapshot: open …: no such file or directory`, and the loop's
  blanket `cmd.Printf("Warning: restore failed: …")` swallowed the
  error — silently no-op'ing the package migration for every newly
  installed Node. The restore step now resolves the snapshot path the
  same way the sentinel does (latest-installed-version key) and
  replays via `packages.RestoreFromSnapshot(ctx, snapshotPath)`,
  carrying the user's globals forward to the new default exactly
  once. Added a regression test pinning the
  `RestoreFromSnapshot`-reads-source-path contract. Closes #42.
- `internal/platform/shell.go` (`QuotePath`): on POSIX the quoting
  rule for paths embedded in `bash -c` scripts now uses **single
  quotes** with `'\''` to escape embedded `'` bytes. The previous
  rule used double quotes and only escaped `"` and `\\`, so a path
  containing `$USER`, `$(...)`, or backticks was still subject to
  shell expansion. `NVM.Version()` builds a `source <path> && nvm
  --version` script using whatever `NVM_DIR` (or `~/.nvm`) provides,
  so setting `NVM_DIR='/tmp/$(touch /tmp/PWNED)'` would expand
  inside bash's double quotes before reaching nvm. Single-quote
  wrapping disables bash variable expansion, command substitution,
  and backtick substitution entirely. The Windows branch
  (cmd.exe-unaware double-quote wrapping for paths-with-spaces) is
  unchanged. The test table for `QuotePath` now expects single quotes
  on POSIX, plus a dedicated `TestQuotePathNeutralizesShellInjection`
  regression test, plus a `TestNVM_Version_NVMDirShellInjectionIsNeutralized`
  detector-level test that points `NVM_DIR` at a payload string and
  asserts no unquoted `$(touch` occurrence in the emitted script.
  Closes #43.
- `internal/cli`: the `platform.AcquireLock`/`Release` infrastructure
  (flock on POSIX, `LockFileEx` on Windows, stale-PID detection)
  existed but had zero call sites anywhere in the CLI, despite the
  README and `package` doc comments claiming concurrent runs are
  blocked. Two parallel `nodeup upgrade` invocations could snapshot,
  install, and migrate against the same data dir with no guard
  between them; two parallel `nodeup config set` invocations raced
  on read-modify-write of the YAML file (each Save is atomic on its
  own, but the second writer's atomic rename silently clobbers the
  first writer's in-memory changes — a lost update). `runUpgrade`,
  `config set`, and `config init` now `defer platform.AcquireLock()`
  around their critical sections and surface `ErrAlreadyLocked`
  with a "another nodeup process holds the lock" hint instead of
  silently racing. Dry-run is read-only and intentionally does NOT
  acquire the lock (it returns before any mutation). The README's
  stale lock-path documentation (`~/.nodeup/nodeup.lock`) is fixed
  to point at the actual `platform.LockPath()` resolution
  (`<DataDir>/nodeup.lock` per OS — Linux XDG, macOS
  `~/Library/Application Support/nodeup/nodeup.lock`, Windows
  `%APPDATA%\nodeup\nodeup.lock`). Closes #44.
- `internal/cli`: the upgrade-in-progress sentinel had a broken
  lifecycle in both directions. On the `nodeup upgrade` side, the
  deferred `RemoveSentinel()` fired unconditionally as long as the
  sentinel had been armed — even when the post-install package
  restore had failed and only logged a warning. That left the
  user with installed Node versions, unmigrated global packages,
  AND the "resume breadcrumb" silently deleted: there was no way to
  recover through the documented `--from <sentinel path>` path. We
  now track `restoreSucceeded` alongside the existing
  `sentinelArmed` and only remove the sentinel when both are true.
  On the manual `nodeup packages restore` side — the exact command
  `PersistentPreRunE` tells the user to run after an interrupted
  upgrade — a successful restore now calls `packages.RemoveSentinel()`
  so subsequent `nodeup` invocations stop printing the
  "interrupted upgrade" warning forever. Removal failures there are
  logged, not returned: the user's primary goal (restored packages)
  has been achieved and a stale sentinel is cosmetic. Also corrects
  the CHANGELOG claim that "next run prompts the user to replay" —
  the implementation only prints a two-line stderr hint
  (`To resume: nodeup packages restore --from <path>`); no
  interactive prompt is shown. Closes #46.
- `nodeup list` was a stub that printed "not yet implemented (Phase
  1)". It now does the obvious thing — resolve every detected
  manager, call each one's `ListInstalled()`, and render the union
  either as a JSON envelope (`--json`) or a one-line-per-manager
  table. Versions are sorted ascending per manager (semver, so
  pre-release tags order correctly); the currently active version
  (first manager that answers `Current()`) is surfaced alongside
  the listing in the JSON envelope and as a trailing line in the
  table. The new `--manager` flag narrows the listing to a single
  manager (case-insensitive), matching the `--manager` flag on
  `nodeup upgrade` and `nodeup check`. Errors from a single
  manager's `ListInstalled` are captured in the JSON envelope's
  per-entry `error` field rather than aborting the whole listing,
  mirroring the soft-fail policy of `nodeup check`. Adds a
  dedicated `internal/cli/list_test.go` covering the JSON envelope
  (omits-on-nil current/error), the table renderer (empty state,
  mixed empty/error/success), and the `--manager` resolution
  helper. Closes #45.
- `internal/cli/packages.go`: `runSnapshot` and `runRestore` now
  pass `cmd.Context()` to `packages.Snapshot` / `packages.Restore`
  (and to the `--from` branch via the same `ctx` local) instead of
  `context.Background()`. Both are cobra `RunE` functions with a
  live context available — using `context.Background()` meant
  Ctrl-C during `nodeup packages snapshot` or `nodeup packages
  restore` could not cancel the in-flight `npm ls -g` / `npm
  install -g` subprocess, so the child process kept running after
  the user aborted. The fix is the same contextcheck violation
  `internal/cli/upgrade.go` and `check.go` already addressed as
  part of #48 — `packages.go` was the last `RunE` file in the tree
  still using `context.Background()`. The unused `"context"`
  import is dropped. Closes #49.
- `internal/detector/system_node.go`: the asdf branch of
  `managerManagedRoots` was reading `$ASDF_DIR` to discover the
  manager's data dir, while `asdfDataDir()` (the function the
  detector's actual `Install`/`ListInstalled` paths shell out
  against) reads `$ASDF_DATA_DIR` — and `docs/managers.md`
  documented `$ASDF_DIR` in the supported-manager table. The three
  were inconsistent: a user with `ASDF_DIR=/path/to/asdf-source`
  (the source checkout from git-clone) would have `nodeup` classify
  the `node` binary under that source dir as `manager`-managed even
  though the manager's actual install location was elsewhere
  (typically `~/.asdf`), and a user with the canonical `ASDF_DATA_DIR`
  override would have it silently ignored by the path classifier.
  Unified all three on `$ASDF_DATA_DIR`, matching the variable
  `asdfDataDir()` already used and the official asdf docs.
  Updated `system_node_test.go`'s "asdf env wins" case to drive
  the new variable. Closes #50.
- `internal/cli/packages.go` (`runRestore` and `runDiff`): the
  `<manager>` positional argument is now validated against a
  canonical allowlist (`detector.IsAllowedManagerName`) before any
  filesystem path is constructed. Pre-fix, the manager name was
  interpolated verbatim into a snapshot filename
  (`fmt.Sprintf("%s-%s.json", managerName, version)`) and the
  result was `filepath.Join`'d into the snapshots dir — and
  `filepath.Join` collapses `..` segments, so a manager name like
  `../../tmp/evil` resolved outside the snapshots directory. An
  attacker with a local file-placement primitive (a shared temp
  directory, a cloned repo containing a payload filename like
  `<prefix>../../tmp/evil-1.0.0.json`) could have the resulting
  snapshot's `Packages` list piped straight into
  `npm install -g <name>@<version>` with no validation. The
  allowlist is built from `detector.AllowedManagerNames()` (a new
  helper that derives the list from `detector.All()`), so the
  set stays in sync with the per-platform build files; the match
  is byte-for-byte case-sensitive (matching the `--manager` flag),
  and the error message surfaces the offender and the allowlist
  so typos remain user-fixable. `internal/detector/manager_names.go`
  (new file) holds the helpers; `manager_names_test.go` pins
  AllowedManagerNames ↔ All() parity and IsAllowedManagerName
  behaviour (incl. traversal payloads, case-fold negativity, and
  near-miss strings). Closes #51.
- `nodeup-npm/scripts/install.js`: verify the downloaded binary
  archive against the SHA256 published in the release's
  `checksums.txt` before extracting. Pre-fix, the install script
  trusted whatever bytes came back from `github.com` /
  `objects.githubusercontent.com` and wrote them straight to
  `./bin/nodeup` — a TLS-stripping proxy, compromised CDN, or
  manipulated DNS could swap in an attacker-controlled binary
  and the user would have no way to know. Two independent fixes
  in this change:
  - **Redirect allowlist** (`followHops`): the one-hop redirect
    from `github.com` to `objects.githubusercontent.com` is now
    validated against `ALLOWED_REDIRECT_HOSTS` (`Set(['objects.
    githubusercontent.com'])`). Any redirect to a non-allowlisted
    host aborts the install with the offending hostname named.
    `MAX_REDIRECT_HOPS = 2` (the known GitHub chain length)
    bounds the walker; longer chains throw before any byte is
    written to disk.
  - **SHA256 verification**: `fetchExpectedHash(repo, tag,
    archiveName)` downloads `checksums.txt` first (fail fast —
    no point pulling a multi-MB archive we can't verify).
    `downloadTo(url, destPath)` then streams the archive to disk
    while piping it through `crypto.createHash('sha256')`, so
    the hash is computed as the bytes arrive (no second pass
    over the file). On mismatch, the half-saved archive is
    unlinked before the script dies — a forensic investigation
    of the failing install doesn't leave the
    (potentially attacker-controlled) bytes sitting in tmp.
  - `parseChecksumsTxt` accepts both GoReleaser's `<hash>  <filename>`
    (two-space) shape and the `sha256sum -b` / `--tag` `<hash>
    *<filename>` (binary-mode `*`) shape, with or without space
    between the `*` and the filename. Comment lines and blank
    lines are skipped; malformed lines are silently dropped.
  - `nodeup-npm/scripts/install_test.js` (new file): 12 pure-
    helper smoke tests covering `parseChecksumsTxt` (two-space,
    binary-mode-`*`, malformed-line skipping, basename keying),
    `followHops` (allow-listed redirect, off-CDN redirect
    rejection, hop-count ceiling, missing-Location-header
    rejection, unexpected-status rejection), and the end-to-end
    integrity path (missing-archive-in-checksums error names
    both the offender and the available set, hash mismatch is
    detected, streaming hash equals direct hash). Tests run
    via `node nodeup-npm/scripts/install_test.js` and exit 0
    on green; on failure they print the offending case and exit
    1. No JS test framework is introduced (the project already
    has a 1-line `require('tar')` check that didn't justify
    pulling in jest/mocha/vitest either; see #63). Closes #64.
- `nodeup-npm/scripts/check.js`: replace the per-axis platform /
  arch lookup with a single combined-key `Set` of (Node.js
  `process.platform` / `process.arch`) pairs that mirrors the
  GoReleaser build matrix. Pre-fix, the script checked
  `PLATFORM_TO_OS[platform]` and `ARCH_TO_GOARCH[arch]`
  independently — so `process.platform === 'win32'` plus
  `process.arch === 'arm64'` mapped to `(windows, arm64)` and
  both lookup tables returned non-null, the preinstall check
  passed, and `install.js` then 404'd trying to download a
  release archive that was never built (`.goreleaser.yaml`
  line 45-47 explicitly excludes `goos: windows, goarch: arm64`
  from the build matrix). The new lookup is one map keyed on
  the actual (platform, arch) pair: `linux/{amd64,arm64}`,
  `darwin/{amd64,arm64}`, `win32/amd64`. `win32/arm64` is
  intentionally absent so the preinstall check matches the
  release artifact set 1:1. Tests in `check_test.js` pin the
  SUPPORTED set contents and pin the rejection of the
  previously-buggy `win32/arm64` (and the partial-match /
  sibling-prefix / trailing-slash variants that an env-tampering
  user might try). Closes #65 (point 2).
- `nodeup-npm/scripts/install.js`: belt-and-suspenders zip-slip
  / tar-slip guards on archive extraction, plus a partial-state
  cleanup at the start of the install. Pre-fix, the install
  path trusted whatever entries the tar / zip extractor wrote —
  the `tar.x()` call has no `filter` argument, and the
  Windows-zip path shells out to `Expand-Archive` / `unzip -o`,
  neither of which validates that extracted entry paths stay
  inside the temp dir. The actual attack surface is bounded by
  the SHA256 verification added in #64 (a hostile archive would
  have to defeat that first), but a defensive check costs
  nothing and removes the dependency entirely:
  - `isPathInside(parent, child)` resolves both paths via
    `path.resolve` (sibling-prefix-safe — `/tmp/ab` is NOT
    inside `/tmp/a`) and uses `path.relative` to detect
    `..` traversal and absolute-path escapes.
  - `extractTarGz` now passes a `filter` callback that runs
    `isPathInside(outDir, entryPath)` for every entry and
    throws with the offending entry + resolved path if it
    escapes. tar 6.x already refuses `..`-containing entries
    by default (`node_modules/tar/lib/unpack.js:277-286`), so
    this is defense in depth — if a future regression flips
    the tar option, the install still refuses.
  - `extractZip` now goes through `safeExtractZip`, which
    lists the archive's entries first (`unzip -Z1` on POSIX,
    `[System.IO.Compression.ZipFile]::OpenRead(...).Entries`
    on Windows), validates each entry's resolved path against
    `outDir`, and only then runs the actual extraction. This
    is the real fix: `unzip -o` and `Expand-Archive` will
    both happily extract a `../escape.txt` if the archive
    contains one. tar doesn't have this problem; only the
    zip path does.
  - `main()` now `fs.rmSync(binaryDest, { force: true })` at
    the start of the install, before any download. Pre-fix,
    a late-stage failure (chmod throwing after renameSync
    succeeded, an OOM mid-extraction) left a non-executable
    `bin/nodeup` on disk; a retry's `renameSync` then either
    errored with EEXIST or silently overwrote a half-broken
    file. Cleaning up at the start makes the install path
    effectively transactional.
  - Tests in `install_test.js` cover `isPathInside` (inside /
    equals / parent / sibling-prefix / `..` traversal /
    absolute-outside / trailing-slash-normalisation) and the
    end-to-end filter callback (the good entry passes, the
    slip entry throws, the absolute-outside entry throws).
    No JS test framework introduced; same reasoning as #63.
    Closes #65 (points 1 and 3).
- `.github/workflows/release.yml`: bump the GoReleaser job's
  `go-version` pin from `'1.22'` to `'1.24'` to match
  `go.mod`'s `go 1.24.0` directive and `.github/workflows/ci.yml`'s
  lint job (the test jobs in ci.yml use `go-version-file: 'go.mod'`
  which auto-derives, so we have to keep the explicit pin here in
  sync by hand). Pre-fix, the comment at release.yml:6 claiming
  "same version pin as CI" was misleading — the divergence was
  masked by Go's default `GOTOOLCHAIN=auto` (which auto-downloads
  the missing toolchain), but that meant the release build
  silently depended on network access to proxy.golang.org during
  the release job — a step CI never exercises, since CI already
  has 1.24. If `GOTOOLCHAIN=local` is ever set (org policy,
  air-gapped runner), the release build would break outright at
  tag-push time, the one moment there's no opportunity to catch
  it in a normal PR-gated CI run. A multi-line inline comment
  next to the pin explains the parity-with-go.mod invariant so
  future bumps in either direction are caught in code review.
  Closes #66.
- `Makefile`: inject `-X main.version=... -X main.commit=...
  -X main.date=...` ldflags into the `build` and `install`
  targets so a locally-built binary's `nodeup version` output
  reports the actual git commit and build timestamp instead of
  the package-level defaults (`dev` / `none` / `unknown` per
  `cmd/nodeup/main.go:20,23,26`). Pre-fix, every `make build` and
  every `go install .../cmd/nodeup` (or `@latest`) shipped with
  the defaults — defeating the install-verification flow
  documented in `docs/installation.md#verifying` ("Should print a
  version, git commit, build date, and Go runtime info") and
  undermining the bug-report triage instructions in
  `CONTRIBUTING.md` that ask reporters to paste `nodeup version`
  output (a locally-built binary was indistinguishable from any
  other local build, so triage couldn't tell if the bug reproed
  on the latest commit or on a stale checkout). Three new
  Makefile vars capture the values at parse time:
  - `VERSION` from `git describe --tags --always --dirty` —
    closest semver tag (when the repo has tags) or short SHA +
    `-dirty` if the working tree is dirty; falls back to `dev`
    when git is unavailable (snapshot tarball build).
  - `COMMIT` from `git rev-parse --short HEAD` — falls back to
    `none` if git is unavailable.
  - `DATE` from `date -u +%Y-%m-%dT%H:%M:%SZ` — RFC3339 UTC,
    matches `.goreleaser.yaml:37`'s `{{.CommitDate}}` shape.
  Each shell call is wrapped with `|| echo <fallback>` so a build
  inside a snapshot tarball or vendored copy without `.git/`
  falls back to safe defaults rather than crashing the build.
  Combined into a single `LDFLAGS` variable so both targets share
  one source of truth, and the build target now echoes
  `(version=…, commit=…, date=…)` after a successful build so
  the operator can confirm the injected values without running
  the binary. `internal/cli/version_test.go` (new, 5 tests)
  pins the exact output shape of `nodeup version` (line-by-line
  format, multi-line output, `go1.X.Y` runtime pattern,
  `<goos>/<goarch>` platform pattern, and `--check` flag is a
  no-op not an error) so a future refactor can't silently drop
  a field. Closes #68.
- `internal/cli/cleanup.go`: confirmation at the post-upgrade
  cleanup's all-or-nothing prompt is now sticky — answering
  `y` (delete all) or a specific version at the "What would you
  like to do?" prompt no longer triggers a second, separate
  per-version `Delete vX? [y/N]` loop on top of the explicit
  confirmation. Pre-fix, the per-version loop fired unconditionally
  for every candidate in `toOffer`, because `cfg.PerVersion`
  defaults to `true` from `cfg.Cleanup.Prompt`'s config default —
  so a user who answered `y` once at the all-or-nothing prompt
  saw nothing deleted if their terminal session's input stream
  ended before they re-answered for every candidate (the
  `default:` branch of `promptPerVersion` returns `false`, and
  empty / non-`y` input landed each version in `result.Skipped`
  with no visible error). User reported live: answered `y` at
  the cleanup prompt during a real `nodeup upgrade`, then
  `fnm list` afterward still showed the old versions — no
  deletion occurred, with no surface indication of why.
  Fix: set `cfg.PerVersion = false` for the per-version loop
  once a higher-level confirmation has been recorded. Three
  classes of higher-level confirmation trigger this:
  1. **`decision.deleteAll`** — `y` / `yes` at the all-or-nothing
     prompt.
  2. **`decision.deleteOne`** — a specific version typed at the
     all-or-nothing prompt (the user's choice IS the per-version
     confirmation).
  3. **`AutoDeleteAll` (without `ForcePerVersion`)** — set by
     `--cleanup`, `--yes`, or `cfg.Cleanup.Auto`. The user's
     pre-flight opt-in counts; the per-version prompt is redundant.
  The `ForcePerVersion` downgrade from #58 is the only path that
  keeps `cfg.PerVersion = true` after Step 1b, because it
  represents an inability to safely exclude the active version
  — see `TestCleanupPrompt_ForcePerVersionDowngradesAutoDeleteAll`,
  `TestCleanupPrompt_ForcePerVersionIgnoresPerVersionFalse`, and
  `TestCleanupPrompt_ForcePerVersionWithNonInteractive` for the
  preservation. `TestCleanupPrompt_PerVersionConfirm` and
  `TestCleanupPrompt_SpecificVersion` (the tests that pinned
  the buggy double-prompt behavior) are updated to assert the
  new correct behavior; `TestCleanupPrompt_DeleteAllSkipsPerVersionPrompt`
  is the explicit regression test for #76. Closes #76.
- `CLAUDE.md`: refresh the stale sections that have drifted out
  of sync with the actual code and with `README.md` /
  `CHANGELOG.md`. The "Known bugs (do not re-introduce)" entry
  used to describe a `ManifestVersion.LTS bool` + useless
  `TS string \`json:"ts"\`` fallback — but the actual code at
  `internal/node/dist.go:25-62` already uses `LTSCodename *string`
  with a custom `UnmarshalJSON` that handles the nodejs.org `lts`
  JSON union correctly. The pre-fix shape is gone; the doc would
  have misled a future contributor or AI assistant into
  "fixing" something that isn't broken. The phase-status table
  listed Phase 5 (Config subsystem) and Phase 6 (Cross-platform
  polish) as "Not started" — both are fully implemented per the
  CHANGELOG's Unreleased section and per `README.md`'s own
  Project-status table, which marks Phases 1-6 done. Updated
  Phases 4-6 to "Done" and Phase 7 to "In progress" (the
  GoReleaser / brew / scoop / npm distribution work tracked by
  #17 / #18 is genuinely outstanding). The architecture
  diagram listed `internal/packages/restore.go` for `Restore`
  — that file doesn't exist; `Restore` and the additional
  `RestoreFromSnapshot` both live in `snapshot.go`. The
  dependencies line listed `gjson` and `yaml.v3` as "planned
  but not yet in go.mod" — `yaml.v3` is in go.mod (used by
  the config subsystem), `gjson` was never added. Closes #54.
- Post-upgrade cleanup docs inaccuracies introduced alongside PR
  #56 / issue #41: `CHANGELOG.md`'s "Native mutation commands"
  bullet cited `#40` (an unrelated `chore(ci): gitignore`
  issue) — the citation is dropped (the preceding bullet
  already closes #41). `docs/managers.md` described a
  fabricated nvm-windows-specific cleanup-suppression note
  that doesn't exist in the code — replaced with the real
  behavior: the cleanup prompt still runs against nvm-windows,
  each `Uninstall()` surfaces `ErrNVMWindowsNotImplemented`
  via the generic per-candidate failure line, and the
  `ForcePerVersion` downgrade (from #58) kicks in so even
  `--cleanup` / `--yes` / `cleanup.auto: true` fall back to
  y/N per candidate. The "Manager not on PATH" failure mode
  was described as "cleanup is skipped; upgrade still
  completes" — corrected to match `detector.ResolveManager`'s
  `ErrNoManager` abort, which fails the entire upgrade
  command before install/migrate/cleanup. README's
  "Phase 7 ✅" line was reconciled with
  `docs/managers.md`'s "Phase 7 in progress" banner:
  README now uses "Phase 7 🔧 (in progress)" and notes that
  cleanup + mutation have shipped while distribution
  packaging (#17 / #18) is the remaining Phase 7 work.
  Closes #60.
- Bundled cleanup-feature debris from PR #56 / issue #41:
  `internal/detector/fnm.go`'s `GlobalNpmPrefix` final error path
  now wraps the underlying `os.Stat` error with `%w` (matching
  every sibling manager's behavior — asdf, mise, n, nodenv, nvm,
  volta); previously the `err2` was discarded. Adds three
  `internal/detector/nvm_test.go` tests pinning `NVM.Current()`:
  `TestNVMCurrent_InvokesShell` (sources nvm.sh + runs `nvm
  current` + parses the output), `TestNVMCurrent_PropagatesShellError`
  (`runScript` failure surfaces with `%w`), and
  `TestNVMCurrent_SystemIsError` (`nvm current` printing "system"
  surfaces an error end-to-end, not just at the parse layer).
  `Current()` was the safety-critical gate protecting the active
  version from cleanup deletion, and was the only `Current()`
  method in the package without a test at the method layer. The
  dead `confirm := true` / `_ = confirm` lines in `cleanup.go`
  and the `_ = yes` line in `upgrade.go` flagged in #61 had
  already been removed by #76 / PR #95. Closes #61.
- Bundled CI/release tooling doc-accuracy fixes from issue #69:
  `CONTRIBUTING.md` claimed a 10-check matrix including a
  nonexistent "CoGitto status check" (contradicting its own
  later "Sign-off (future)" section, which correctly notes
  CoGitto-style enforcement is "not required today"). Dropped
  the bogus check and corrected the matrix count to 9 (5
  builds + 1 lint + 3 OS tests). The same paragraph's
  description of `make ci` was wrong (omitted `fmt`, misstated
  order); now correctly states `tidy fmt vet lint test` and
  warns that `fmt` rewrites the working tree in place. The
  `make ci` description in `CLAUDE.md` was already correct and
  is unchanged. `.goreleaser.yaml`, `.github/workflows/release.yml`,
  and `docs/release-checklist.md` all claimed "6 binaries"
  attached — the actual matrix (linux/windows/darwin ×
  amd64/arm64, minus the documented `windows/arm64` exclusion)
  produces 5 archives + checksums.txt; all three are corrected
  to say "5 binaries + checksums.txt." `.github/workflows/ci.yml`
  was uploading `coverage.txt` to Codecov while the documented
  `make test` produces `coverage.out`; renamed to `coverage.out`
  so a contributor running the documented `make test` sees the
  same filename CI consumes. Closes #69.
- CI/CD supply-chain hardening from issue #67:
  `.github/workflows/release.yml` now passes `--provenance` to
  `npm publish` so the published `nodeup-cli` package carries a
  SLSA-style attestation generated from the OIDC token (npm's
  "Built and signed on GitHub Actions" badge, which the
  release-checklist docs already called for — Option A).
  All 14 `uses:` lines in `.github/workflows/ci.yml` and
  `release.yml` are now pinned to commit SHAs with a
  `# v<N>` comment for readability, instead of mutable
  major-version tags. Action SHAs were resolved at pin time
  via `git/refs/tags/<v>` for each release. This closes the
  supply-chain class where a compromised or force-pushed
  action tag would silently pull unreviewed code into
  `release.yml` (which runs with `contents: write` and
  handles publish secrets). Closes #67.
- `internal/detector` `Manager` interface now takes a
  `context.Context` as the first parameter on `ListInstalled`
  and `Current`. Both methods were defined without `ctx`
  when the interface was first laid out, and the omission
  became user-visible when the post-upgrade cleanup feature
  (PR #56 / issue #41) added `Current()` and shipped across
  all 8 manager implementations: a Ctrl-C mid-`nodeup
  upgrade` would still wait for the underlying `manager list`
  / `fnm list` / `nvm current` subprocess to finish before
  returning, because cancellation had no path into the read
  paths. The 8 concrete implementations (`fnm`, `nvm`,
  `volta`, `asdf`, `mise`, `n`, `nodenv`, `nvm-windows`)
  plumb the new `ctx` into their existing `runShell` /
  `runScript` calls (both already ctx-aware via
  `internal/platform/shell.go`). The 6 production call-sites
  in `internal/cli/{check,list,upgrade,packages}.go` now
  pass `cmd.Context()` (or, for the new
  `getCurrentVersion(ctx, m)` helper, the caller's ctx) so
  the `contextcheck` linter is satisfied. The 3 mock/stub
  Manager types (`fakeManager`, `listTestStubManager`,
  `stubManager`) take a discarded `_ context.Context`
  parameter; their bodies are unchanged since they don't do
  real I/O. The 39 test call-sites across the per-manager
  `*_test.go` files now pass `t.Context()` (Go 1.24 added
  this; the project's `go.mod` is on `go 1.24`). Out of scope
  (per the issue title): the remaining `Manager` methods
  (`Install`, `Uninstall`, `Use`, `SetDefault`,
  `GlobalNpmPrefix`, `Version`) keep their no-ctx signatures
  for now — most have a pre-existing cancellation story (the
  platform lock + interrupted-upgrade sentinel from #46)
  and a follow-up can plumb `ctx` through them when the
  call-sites warrant it. Closes #53.

## [0.0.0] - 2024-07-01

### Added
- Project blueprint — internal design doc covering language choice, scope, detection engine, version resolution, package migration, architecture, CLI design, edge cases, git workflow, conventional commits, versioning, CI/CD, and distribution. (Superseded by `README.md`; the standalone doc was removed in the Unreleased section.)

[Unreleased]: https://github.com/dipto0321/nodeup/compare/v1.2.5...HEAD
[1.2.5]: https://github.com/dipto0321/nodeup/compare/v1.2.4...v1.2.5
[1.2.4]: https://github.com/dipto0321/nodeup/compare/v1.2.3...v1.2.4
[1.2.3]: https://github.com/dipto0321/nodeup/compare/v1.2.2...v1.2.3
[1.2.2]: https://github.com/dipto0321/nodeup/compare/v1.2.1...v1.2.2
[1.2.1]: https://github.com/dipto0321/nodeup/compare/v1.2.0...v1.2.1
[1.2.0]: https://github.com/dipto0321/nodeup/compare/v1.1.0...v1.2.0
[1.1.0]: https://github.com/dipto0321/nodeup/compare/v1.0.1...v1.1.0
[0.0.0]: https://github.com/dipto0321/nodeup/releases/tag/v0.0.0