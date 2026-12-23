package detector

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Masterminds/semver/v3"

	"github.com/dipto0321/nodeup/internal/platform"
)

func TestNpmForManagerExec(t *testing.T) {
	for _, tc := range []struct{ manager, prefix string }{
		{"vite-plus", "vp env exec --node 24.1.0 npm"},
		{"fnm", "fnm exec --using=24.1.0 npm"},
		{"mise", "mise exec node@24.1.0 -- npm"},
	} {
		t.Run(tc.manager, func(t *testing.T) {
			m, ok := ByName(tc.manager)
			if !ok {
				t.Fatal(tc.manager)
			}
			withStubShell(t, nil, func(req string) (*platform.RunResult, error) {
				if req != tc.prefix+" install -g @test/cli@1.2.3" {
					t.Errorf("wrong npm command %q", req)
				}
				return &platform.RunResult{}, nil
			})
			npm := NpmFor(m, *semver.MustParse("24.1.0"))
			if _, err := npm(t.Context(), "install", "-g", "@test/cli@1.2.3"); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNpmForUsesManagedNodeAndChildPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX node fixture")
	}
	for _, tc := range []struct{ manager, env, dir string }{
		{"nvm", "NVM_DIR", "versions/node/v24.1.0"},
		{"asdf", "ASDF_DATA_DIR", "installs/nodejs/24.1.0"},
		{"nodenv", "NODENV_ROOT", "versions/24.1.0"},
		{"n", "N_PREFIX", ""},
		{"volta", "VOLTA_HOME", "tools/image/node/24.1.0"},
	} {
		t.Run(tc.manager, func(t *testing.T) {
			home := filepath.Join(t.TempDir(), "manager home")
			t.Setenv(tc.env, home)
			root := filepath.Join(home, tc.dir)
			bin := filepath.Join(root, "bin")
			for _, dir := range []string{bin, filepath.Join(root, "lib", "node_modules")} {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			const node = `#!/bin/sh
echo "${PATH%%:*}|$1|$2|$3"
`
			if err := os.WriteFile(filepath.Join(bin, "node"), []byte(node), 0o700); err != nil {
				t.Fatal(err)
			}
			m, ok := ByName(tc.manager)
			if !ok {
				t.Fatal(tc.manager)
			}
			path := os.Getenv("PATH")
			res, err := NpmFor(m, *semver.MustParse("24.1.0"))(t.Context(), "ls", "-g")
			if err != nil {
				t.Fatal(err)
			}
			if res.Stdout != bin+"|"+root+"/lib/node_modules/npm/bin/npm-cli.js|ls|-g\n" || os.Getenv("PATH") != path {
				t.Fatalf("wrong runtime or parent PATH changed: %q", res.Stdout)
			}
		})
	}
}
