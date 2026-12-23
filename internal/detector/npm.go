package detector

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Masterminds/semver/v3"

	"github.com/dipto0321/nodeup/internal/platform"
)

// NpmFor runs npm in a specific managed runtime. Changing the default
// doesn't replace the PATH, project pin or session override we inherited.
func NpmFor(m Manager, v semver.Version) func(context.Context, ...string) (*platform.RunResult, error) {
	return func(ctx context.Context, args ...string) (*platform.RunResult, error) {
		version := v.String()
		switch m.Name() {
		case "vite-plus":
			return runShell(ctx, "vp", append([]string{"env", "exec", "--node", version, "npm"}, args...)...)
		case "fnm":
			return runShell(ctx, "fnm", append([]string{"exec", "--using=" + version, "npm"}, args...)...)
		case "mise":
			return runShell(ctx, "mise", append([]string{"exec", "node@" + version, "--", "npm"}, args...)...)
		case "volta", "nvm", "asdf", "nodenv", "n":
			// Invoke the bundled CLI directly. Volta intercepts npm install
			// -g and puts those tools in a separate Volta-managed inventory.
			// n copies the active Node into one shared prefix. The other
			// managers expose a separate lib/node_modules under each install.
			var root string
			switch m.Name() {
			case "n":
				root = nPrefix()
			case "volta":
				root = filepath.Join(voltaHome(), "tools", "image", "node", version)
			default:
				modules, err := m.GlobalNpmPrefix(v)
				if err != nil {
					return nil, err
				}
				root = filepath.Dir(filepath.Dir(modules))
			}
			bin := filepath.Join(root, "bin")
			node := filepath.Join(bin, "node")
			cli := filepath.Join(root, "lib", "node_modules", "npm", "bin", "npm-cli.js")
			if platform.IsWindows() {
				bin = root
				node = filepath.Join(bin, "node.exe")
				cli = filepath.Join(root, "node_modules", "npm", "bin", "npm-cli.js")
			}
			if !filepath.IsAbs(bin) {
				return nil, fmt.Errorf("invalid %s Node bin directory %q", m.Name(), bin)
			}
			// npm uses #!/usr/bin/env node. Pin its interpreter as well
			// as the lifecycle scripts' PATH, only in this subprocess.
			path := "PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH")
			return platform.RunShellEnv(ctx, []string{path}, node, append([]string{cli}, args...)...)
		default:
			return nil, fmt.Errorf("version-specific npm is unsupported for %s", m.Name())
		}
	}
}
