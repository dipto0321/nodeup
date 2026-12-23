package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/Masterminds/semver/v3"
	"github.com/spf13/cobra"

	"github.com/dipto0321/nodeup/internal/detector"
	"github.com/dipto0321/nodeup/internal/node"
	"github.com/dipto0321/nodeup/internal/packages"
	"github.com/dipto0321/nodeup/internal/platform"
	"github.com/dipto0321/nodeup/internal/ui"
)

// newUpgradeCmd implements `nodeup upgrade` — upgrade LTS and/or Current versions.
// Wires the full flow: detect → resolve → fetch → snapshot → install → migrate → cleanup.
func newUpgradeCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "upgrade",
		Aliases: []string{"update"},
		Args:    cobra.NoArgs,
		Short:   "Upgrade Node.js LTS and/or Current versions",
		Long: `Choose LTS, Current or both and migrate global npm packages to each new version.
When upgrading both, choose which release should be the default.
With --yes and no release flags, upgrade both and default to the last new install.`,
		RunE: runUpgrade,
	}

	cmd.Flags().Bool("lts", false, "upgrade LTS only")
	cmd.Flags().Bool("current", false, "upgrade Current only")
	cmd.Flags().Bool("both", false, "upgrade both LTS and Current")
	cmd.Flags().String("default", "", "default release for a dual upgrade (lts or current)")
	cmd.MarkFlagsMutuallyExclusive("both", "lts")
	cmd.MarkFlagsMutuallyExclusive("both", "current")
	cmd.Flags().Bool("dry-run", false, "show the plan without making changes")
	cmd.Flags().String("migrate-from", "", "copy globals from an installed Node version, including to already installed targets")
	cmd.Flags().Bool("no-migrate", false, "skip global package migration")
	cmd.MarkFlagsMutuallyExclusive("migrate-from", "no-migrate")
	cmd.Flags().Bool("keep-snapshots", false, "keep the package snapshots written during the upgrade (they are deleted once the migration succeeds)")
	cmd.Flags().Bool("no-cleanup", false, "skip the prompt to remove old versions")
	cmd.Flags().Bool("cleanup", false, "auto-confirm the post-upgrade cleanup of old versions")
	cmd.Flags().StringSlice("cleanup-version", nil, "specify version(s) to delete (repeatable; pairs with --cleanup)")
	cmd.Flags().String("manager", "", "force a specific manager (fnm, nvm, volta, asdf, mise, n, nodenv, vite-plus)")
	cmd.Flags().BoolP("yes", "y", false, "non-interactive, assume yes to all prompts")
	cmd.Flags().Bool("offline", false, "use cached data, don't hit nodejs.org")

	return cmd
}

func runUpgrade(cmd *cobra.Command, args []string) error {
	dryRun, _ := cmd.Flags().GetBool("dry-run")
	noMigrate, _ := cmd.Flags().GetBool("no-migrate")
	keepSnapshots, _ := cmd.Flags().GetBool("keep-snapshots")
	noCleanup, _ := cmd.Flags().GetBool("no-cleanup")
	autoCleanup, _ := cmd.Flags().GetBool("cleanup")
	cleanupVersionsRaw, _ := cmd.Flags().GetStringSlice("cleanup-version")
	managerFlag, _ := cmd.Flags().GetString("manager")
	yes, _ := cmd.Flags().GetBool("yes")
	offline, _ := cmd.Flags().GetBool("offline")

	// --cleanup-version must be parseable semvers — fail fast if not,
	// so a typo doesn't silently delete nothing.
	cleanupVersions := make([]semver.Version, 0, len(cleanupVersionsRaw))
	for _, raw := range cleanupVersionsRaw {
		v, err := parseVersion(raw)
		if err != nil {
			return fmt.Errorf("--cleanup-version %q: %w", raw, err)
		}
		cleanupVersions = append(cleanupVersions, *v)
	}

	// Load the effective config (defaults < file < env). The --manager
	// CLI flag, if provided, takes precedence over everything else.
	cfg, err := loadConfigOrDefault()
	if err != nil {
		return err
	}
	managerPref := managerFlag
	if managerPref == "" {
		managerPref = cfg.Manager
	}
	// --no-migrate / --no-cleanup flags beat config; otherwise follow cfg.
	from, _ := cmd.Flags().GetString("migrate-from")
	skipMigrate := noMigrate || (!cfg.Packages.Migrate && from == "")

	// Resolve the cleanup behavior. The full precedence table lives
	// on resolveCleanupConfig; the key contract is that --no-cleanup
	// beats --yes ("never prompt, never delete" must not be silently
	// overridden by a CI script's -y). See #57.
	cleanupCfg := resolveCleanupConfig(noCleanup, autoCleanup, yes, cleanupVersions, cfg.Cleanup)

	keepSnapshots = keepSnapshots || cfg.Packages.KeepSnapshots

	// Detect managers. ResolveManagerAuto returns
	// ErrInteractiveRequired when multiple managers were detected
	// and no preference (CLI flag / config / env) is set; we
	// hand off to ResolveInteractive in that case. The
	// nonInteractive flag is true when --yes was passed, which
	// makes ResolveInteractive surface a "use --manager" hint
	// rather than blocking on stdin (CI scripts that ran without
	// either --yes-suppressing manager selection OR
	// --manager=picking-one end up here).
	installed := detector.DetectAll()
	m, err := detector.ResolveManagerAuto(installed, managerPref)
	if errors.Is(err, detector.ErrInteractiveRequired) {
		// Hand off to the picker. We deliberately pass nil for
		// the ui.Prompt — ResolveInteractive falls back to a
		// built-in plain prompt against the cmd streams, which
		// matches what upgrade.go already does for the cleanup
		// prompts (same migration lives in PR3 / #105).
		m, err = detector.ResolveInteractive(
			installed, nil, yes,
			cmd.InOrStdin(), cmd.OutOrStdout(),
		)
	}
	if err != nil {
		return fmt.Errorf("resolve manager: %w", err)
	}
	writerFromCmd(cmd).Info(fmt.Sprintf("Using manager: %s", m.Name()))

	// Probe the system Node BEFORE we start touching anything. If it
	// turns out `node` on PATH is owned by the OS package manager, snap,
	// flatpak, or homebrew-core (i.e., NOT inside the manager's data
	// directory), surface a warning so the user understands nodeup will
	// leave that binary alone and what tool to use instead.
	//
	// We print to stderr, not stdout, so machine-readable consumers
	// (e.g., `nodeup upgrade | jq`) don't get the prose mixed into their
	// JSON / table output.
	warnSystemNodeIfNeeded(cmd.Context(), m, os.Stderr)

	// Fetch versions. In PlainMode (CI, piped output, --no-color),
	// the spinner is a one-shot "Fetching versions ..." line so log
	// aggregators see one record per operation. In FancyMode (real
	// terminal), bubbletea animates a braille-frame spinner while
	// nodejs.org responds. The spinner Stop() call after work returns
	// is idempotent in PlainMode; in FancyMode it asks tea to drain
	// and exits.
	var manifest node.Manifest
	if offline {
		manifest, err = node.LoadCached()
		if err != nil {
			return fmt.Errorf("load cached manifest: %w", err)
		}
	} else {
		// Use the ctx-aware variant so Ctrl-C cancels an in-flight
		// nodejs.org fetch. The package-level httpClient.Timeout (30s,
		// set in dist.go) covers the case where nodejs.org simply
		// hangs without ever acknowledging cancellation. See #48.
		fetch := func() error {
			m, ferr := node.FetchManifestCtx(cmd.Context())
			if ferr == nil {
				manifest = m
			}
			return ferr
		}
		if serr := ui.WaitWithSpinner(cmd.Context(), spinnerFor(cmd, "Fetching versions"), fetch); serr != nil {
			return fmt.Errorf("fetch versions: %w", serr)
		}
	}

	installedVersions, err := m.ListInstalled(cmd.Context())
	if err != nil {
		return fmt.Errorf("list installed versions: %w", err)
	}
	plan, err := planUpgrade(cmd, manifest, installedVersions)
	if err != nil {
		return err
	}
	writer := writerFromCmd(cmd)
	destinations := plan.install
	var source *semver.Version
	if from != "" {
		source, err = parseVersion(from)
		if err != nil {
			return fmt.Errorf("--migrate-from: %w", err)
		}
		if !hasVersion(installedVersions, source) {
			return fmt.Errorf("--migrate-from: Node %s is not installed with %s", source, m.Name())
		}
		if m.Name() == "n" {
			return errors.New("n shares one global prefix across versions, so --migrate-from cannot select a separate source")
		}
		destinations = nil
		for _, v := range plan.targets {
			if !v.Equal(source) {
				destinations = append(destinations, v)
			}
		}
		writer.Info(fmt.Sprintf("Global package source: %s, targets: %v", source, destinations))
	}
	if len(destinations) == 0 && !plan.changeDefault {
		writer.Info("Selected Node.js versions are already installed.")
		return nil
	}
	if dryRun {
		writer.Println("Dry run - would install:")
		for _, v := range plan.install {
			writer.Info(fmt.Sprintf("  - %s", v))
		}
		writer.Info(fmt.Sprintf("Would set default to %s", plan.defaultVersion))
		return nil
	}

	// Acquire the nodeup concurrency lock. Two `nodeup upgrade` (or
	// `nodeup upgrade` + `nodeup config set`) invocations running in
	// parallel would otherwise snapshot/install/migrate against the
	// same data dir with no guard between them — see #44. We acquire
	// AFTER the dry-run early-return because dry-run is read-only
	// (no disk mutation, no shell-out) and we don't want a
	// concurrent read-only query to hold a lock a real mutation is
	// waiting on.
	upgradeLock, err := platform.AcquireLock()
	if err != nil {
		if errors.Is(err, platform.ErrAlreadyLocked) {
			return fmt.Errorf("refusing to upgrade: %w\n  (another nodeup process holds the lock; wait for it to finish, or kill the stale process)", err)
		}
		return fmt.Errorf("acquire upgrade lock: %w", err)
	}
	defer func() {
		if rerr := upgradeLock.Release(); rerr != nil {
			writerFromCmd(cmd).Warn(fmt.Sprintf("Warning: failed to release upgrade lock: %v", rerr))
		}
	}()

	// Capture the active runtime once, before any manager changes its
	// default. Never replay a stale snapshot after a failed capture.
	ctx := cmd.Context()
	var marker packages.UpgradeSentinel
	if !skipMigrate && len(destinations) > 0 && len(installedVersions) > 0 {
		if source == nil {
			active, currentErr := m.Current(ctx)
			if currentErr == nil && hasVersion(installedVersions, &active) {
				source = &active
			} else if len(installedVersions) == 1 {
				source = &installedVersions[0]
				writer.Warn(fmt.Sprintf("Active Node unknown. Using the only installed version (%s) for globals.", source))
			} else {
				return errors.New("cannot identify the active managed Node for globals. Select a version, pass --migrate-from or use --no-migrate")
			}
		}
		path, err := packages.SnapshotPath(m.Name(), source.String())
		if err != nil {
			return err
		}
		take := func() error {
			return packages.SnapshotWith(ctx, m.Name(), *source, detector.NpmFor(m, *source))
		}
		if err := ui.WaitWithSpinner(ctx, spinnerFor(cmd, fmt.Sprintf("Snapshotting globals (%s)", source)), take); err != nil {
			return fmt.Errorf("snapshot globals for %s: %w", source, err)
		}
		marker = packages.UpgradeSentinel{
			Manager: m.Name(), OldVersion: source.String(),
			NewVersion: plan.defaultVersion.String(), SnapshotPath: path,
		}
		// n activates every version under a single shared prefix.
		if m.Name() == "n" {
			marker.Targets = []string{marker.NewVersion}
		} else {
			for _, v := range destinations {
				marker.Targets = append(marker.Targets, v.String())
			}
		}
		if err := packages.WriteSentinel(marker); err != nil {
			return fmt.Errorf("record migration: %w", err)
		}
	}

	for _, v := range plan.install {
		install := func() error { return m.Install(v) }
		if err := ui.WaitWithSpinner(ctx, spinnerFor(cmd, fmt.Sprintf("Installing %s", v)), install); err != nil {
			return fmt.Errorf("install %s: %w", v, err)
		}
	}

	setDefault := func() error {
		// These managers activate the last install implicitly. Re-select
		// an already-installed default if it was absent from the install list.
		if m.Name() == "volta" || m.Name() == "n" {
			if len(plan.install) != 0 && plan.defaultVersion.Equal(&plan.install[len(plan.install)-1]) {
				return nil
			}
			return m.Install(plan.defaultVersion)
		}
		return m.SetDefault(plan.defaultVersion)
	}
	label := fmt.Sprintf("Setting default to %s", plan.defaultVersion)
	if err := ui.WaitWithSpinner(ctx, spinnerFor(cmd, label), setDefault); err != nil {
		return fmt.Errorf("set default: %w", err)
	}

	if marker.SnapshotPath != "" {
		if err := migrateTargets(cmd, m, marker); err != nil {
			return fmt.Errorf("migration incomplete (snapshot retained at %s): %w", marker.SnapshotPath, err)
		}
		if err := packages.RemoveSentinel(); err != nil {
			writer.Warn(fmt.Sprintf("Warning: failed to remove upgrade sentinel: %v", err))
		}
		if !keepSnapshots {
			reclaimSnapshots(cmd, []string{marker.SnapshotPath})
		}
	}

	// Post-upgrade cleanup prompt. Phase 7: after a successful
	// upgrade, ask the user whether to delete old versions. We
	// exclude the versions we just installed and the currently-
	// active version (if we can detect it).
	if len(plan.install) > 0 && !cleanupCfg.NonInteractive {
		// Best-effort detection of the currently-active version.
		// A failure here is NOT just "skip the exclusion" — without
		// knowing the active version, every candidate becomes a
		// potential mass-delete of the Node.js powering the user's
		// shell. We fail closed: force per-version confirmation
		// (overriding --cleanup / --yes / cfg.Cleanup.Auto) so
		// nothing gets auto-deleted, and warn so the user knows
		// why the prompt is now per-version. See #58.
		var active semver.Version
		var currentErr error
		if cur, cerr := m.Current(cmd.Context()); cerr == nil {
			active = cur
		} else {
			currentErr = cerr
			cleanupCfg.ForcePerVersion = true
			// Surface the failure so the user knows why their
			// --cleanup / --yes shortcut was overridden. Without
			// this, a user running `--cleanup` would suddenly see
			// per-version y/N prompts for the very first time and
			// have no idea why. See #58.
			writerFromCmd(cmd).Warn(fmt.Sprintf("Warning: could not determine the currently-active Node version (%v); cleanup will require per-version confirmation for safety.", currentErr))
		}

		// Protect both selected releases, including an existing default.
		prompt := ui.NewPrompt(writer.Mode(), cmd.InOrStdin(), cmd.OutOrStdout())
		result, cerr := runCleanupPrompt(
			prompt,
			writer,
			cleanupCfg,
			plan.targets,
			installedVersions,
			active,
			m,
		)
		if cerr != nil {
			// Non-fatal: log and proceed to the success message.
			writerFromCmd(cmd).Warn(fmt.Sprintf("Warning: cleanup encountered an error: %v", cerr))
		}
		if summary := formatCleanupResult(result); summary != "" {
			writerFromCmd(cmd).Info(fmt.Sprintf("Cleanup: %s", summary))
		}
	}

	writerFromCmd(cmd).Success("Upgrade complete!")
	return nil
}

// reclaimSnapshots deletes the snapshot files an upgrade wrote once
// they have been consumed.
//
// A failure to delete one file does not stop the rest — we report
// every failure and keep going, because the alternative (aborting the
// upgrade over a stale file) is strictly worse. The user's actual
// goal — the upgrade — has already succeeded.
//
// The deletion itself is guarded by packages.DeleteSnapshotFile,
// which refuses to remove anything that doesn't resolve inside the
// snapshots directory. See #128.
func reclaimSnapshots(cmd *cobra.Command, paths []string) {
	for _, p := range paths {
		if err := packages.DeleteSnapshotFile(p); err != nil {
			writerFromCmd(cmd).Warn(fmt.Sprintf("Warning: failed to delete snapshot %s: %v", p, err))
		}
	}
}

func parseVersion(s string) (*semver.Version, error) {
	if s != "" && s[0] == 'v' {
		s = s[1:]
	}
	return semver.NewVersion(s)
}

// spinnerFor constructs a Spinner matching the active ui.Writer's
// mode, rendered to cmd's stderr. We deliberately route the spinner
// to stderr (not stdout) so plain-mode users can pipe `nodeup upgrade
// | jq` for machine-readable progress tracking and the spinner line
// still appears on the terminal — the human-side channel.
//
// In FancyMode, the bubbletea program gets its own pipe so its frames
// don't interleave with whatever the caller writes via Writer.Success
// during the same operation. See internal/ui/spinner.go for the
// pipe-isolation rationale.
//
// Per CLAUDE.md / #105 invariants, this is the only call site in
// internal/cli that knows about the spinner interface; the rest of
// the codebase talks to ui.WaitWithSpinner. Future PRs (PR3, PR4) can
// thread spinners into other long-running commands without revisiting
// this file.
func spinnerFor(cmd *cobra.Command, label string) ui.Spinner {
	w := writerFromCmd(cmd)
	stderr := cmd.ErrOrStderr()
	if stderr == nil {
		stderr = cmd.OutOrStdout()
	}
	return ui.NewSpinner(w.Mode(), label, stderr)
}

// warnSystemNodeIfNeeded is the upgrade-command hook for the
// system-node classifier. It calls ResolveSystemNode with the
// resolved manager, then prints the warning to w (typically
// os.Stderr) when the classifier flags the path as non-managed.
//
// Failure to locate `node` at all is treated as "nothing to warn
// about" — that's a separate concern handled by other code paths.
// Errors during the `which node` probe are silently swallowed
// because the worst case is "we don't print the warning" which is
// strictly better than aborting the upgrade over a path-resolution
// glitch.
func warnSystemNodeIfNeeded(ctx context.Context, m detector.Manager, w io.Writer) {
	info, err := detector.ResolveSystemNode(ctx, m)
	if err != nil {
		// No node on PATH, or `which` itself failed. Not a warning.
		return
	}
	detector.WarnSystemNode(w, info)
}
