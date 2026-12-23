package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/dipto0321/nodeup/internal/detector"
	"github.com/dipto0321/nodeup/internal/packages"
	"github.com/dipto0321/nodeup/internal/ui"
)

// migrateTargets is shared by upgrade and interrupted-upgrade replay.
// Keep a failed target pending even if a subsequent target succeeds.
func migrateTargets(cmd *cobra.Command, m detector.Manager, marker packages.UpgradeSentinel) error {
	ctx := cmd.Context()
	w := writerFromCmd(cmd)
	var failures error
	var pending []string
	for _, target := range marker.Targets {
		v, err := parseVersion(target)
		if err != nil {
			return err
		}
		var out packages.RestoreOutcome
		restore := func() error {
			var err error
			out, err = packages.RestoreTo(ctx, marker.SnapshotPath, detector.NpmFor(m, *v))
			return err
		}
		label := fmt.Sprintf("Migrating global packages to %s", target)
		err = ui.WaitWithSpinner(ctx, spinnerFor(cmd, label), restore)
		if len(out.Results) > 0 {
			report := packages.NewMigrationReport(m.Name(), marker.OldVersion, target)
			report.Interrupted = errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
			for _, result := range out.Results {
				report.AddResult(result)
			}
			if saveErr := report.Save(); saveErr != nil {
				w.Warn(fmt.Sprintf("Warning: failed to write migration report: %v", saveErr))
			} else if path, pathErr := report.Path(); pathErr == nil {
				w.Info(fmt.Sprintf("Migration report (%s): %s", target, path))
			}
		}
		if err != nil {
			pending = append(pending, target)
			failures = errors.Join(failures, fmt.Errorf("node %s: %w", target, err))
		} else {
			w.Info(fmt.Sprintf("Node %s: verified %d global package(s)", target, len(out.Results)))
		}
	}
	if len(pending) > 0 && len(pending) < len(marker.Targets) {
		marker.Targets = pending
		failures = errors.Join(failures, packages.WriteSentinel(marker))
	}
	return failures
}
