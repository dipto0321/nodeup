//go:build !windows

package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dipto0321/nodeup/internal/packages"
	"github.com/dipto0321/nodeup/internal/platform"
)

// The mock manager deliberately reports success for a missing package.
// A stale shell npm, a single restore or an unchecked exit code would
// all leave at least one assertion below unsatisfied.
func TestUpgradeVersionScopedMigration(t *testing.T) {
	tmp := redirectCleanupDataDir(t)
	t.Setenv("PATH", tmp)
	t.Setenv("NODEUP_PACKAGES_MIGRATE", "true")
	t.Setenv("NODEUP_PACKAGES_KEEP_SNAPSHOTS", "false")
	t.Setenv("TRACE", filepath.Join(tmp, "trace"))
	cache, err := platform.CacheDir()
	if err != nil {
		t.Fatal(err)
	}
	const manifest = `[{"version":"v24.1.0","lts":"Krypton"},{"version":"v25.0.0","lts":false}]`
	if err := os.WriteFile(filepath.Join(cache, "node-dist-index.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	const vp = `#!/bin/sh
echo "$*" >> "$TRACE"
case "$*" in
  "env list node --json") echo '{"node":[{"version":"20.0.0"},{"version":"22.0.0"}]}' ;;
  "env current node --json") echo '{"node":{"version":"20.0.0","installed":true}}' ;;
  "env install "*|"env default "*) exit 0 ;;
  "env exec --node 24.1.0 npm ls "*)
    if [ "$RETRY" != yes ]; then echo '{}'; exit 0; fi
    echo '{"dependencies":{"@test/cli":{"version":"1.2.3"}}}' ;;
  "env exec --node "*" npm ls "*) echo '{"dependencies":{"@test/cli":{"version":"1.2.3"},"npm":{"version":"11.0.0"}}}' ;;
  "env exec --node "*" npm install -g @test/cli@1.2.3") exit 0 ;;
  *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(tmp, "vp"), []byte(vp), 0o700); err != nil {
		t.Fatal(err)
	}
	execute := func(args ...string) (string, error) {
		root := NewRootCmd("test", "", "")
		var buf bytes.Buffer
		root.SetOut(&buf)
		root.SetErr(&buf)
		root.SetIn(strings.NewReader("3\n2\n"))
		root.SetArgs(args)
		err := root.Execute()
		return buf.String(), err
	}
	trace := func() string {
		data, err := os.ReadFile(os.Getenv("TRACE"))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	t.Setenv("RETRY", "no")
	out, err := execute("update", "--manager", "vite-plus", "--offline", "--cleanup")
	if err == nil || !strings.Contains(err.Error(), "24.1.0") || strings.Contains(out, "Upgrade complete!") {
		t.Fatalf("expected partial failure, got %q, %v", out, err)
	}
	log := trace()
	for _, line := range []string{"env exec --node 20.0.0 npm ls", "env default node@25.0.0", "env exec --node 24.1.0 npm install -g @test/cli@1.2.3", "env exec --node 25.0.0 npm install -g @test/cli@1.2.3"} {
		if !strings.Contains(log, line) {
			t.Fatalf("missing %q in %s", line, log)
		}
	}
	if strings.Contains(log, "uninstall") || strings.Contains(log, "--node 22.0.0") {
		t.Fatal(log)
	}
	marker, err := packages.LoadSentinel()
	if err != nil || marker.OldVersion != "20.0.0" || strings.Join(marker.Targets, ",") != "24.1.0" || !packages.SentinelSnapshotExists(marker) {
		t.Fatalf("recovery state = %+v, err = %v", marker, err)
	}
	t.Setenv("RETRY", "yes")
	if out, err := execute("packages", "restore", "--from", marker.SnapshotPath); err != nil {
		t.Fatalf("resume: %v, %s", err, out)
	}
	if _, err := packages.LoadSentinel(); err == nil {
		t.Fatal("marker survived successful resume")
	}
	if strings.Count(trace(), "25.0.0 npm install") != 1 || strings.Count(trace(), "24.1.0 npm install") != 2 {
		t.Fatal(trace())
	}
}
