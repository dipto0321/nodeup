package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Masterminds/semver/v3"

	"github.com/dipto0321/nodeup/internal/node"
)

func TestUpgradeSelections(t *testing.T) {
	name := "Krypton"
	manifest := node.Manifest{{Version: "v24.1.0", LTSCodename: &name}, {Version: "v25.0.0"}}
	for _, tc := range []struct {
		name, flags, input, installed, installs, def string
		prompts                                      int
	}{
		{"LTS only", "", "1\n", "", "24.1.0", "24.1.0", 1},
		{"Current only", "", "current\n", "", "25.0.0", "25.0.0", 1},
		{"Both prefer LTS", "", "3\n1\n", "", "25.0.0 24.1.0", "24.1.0", 2},
		{"Both prefer Current", "", "Both\nCurrent\n", "", "24.1.0 25.0.0", "25.0.0", 2},
		{"Existing default", "--both", "1\n", "24.1.0", "25.0.0", "24.1.0", 1},
		{"Both already installed", "--both", "1\n", "24.1.0 25.0.0", "", "24.1.0", 1},
		{"Explicit LTS", "--lts", "", "", "24.1.0", "24.1.0", 0},
		{"Explicit Current", "--current", "", "", "25.0.0", "25.0.0", 0},
		{"Both flags", "--lts --current --default current", "", "", "24.1.0 25.0.0", "25.0.0", 0},
		{"Automation", "--yes", "", "", "24.1.0 25.0.0", "25.0.0", 0},
		{"Automation LTS", "--both --yes --default lts", "", "", "25.0.0 24.1.0", "24.1.0", 0},
		{"EOF", "", "", "", "", "", 1},
		{"Abort second prompt", "", "3\n", "", "", "", 2},
		{"Invalid default", "--default invalid", "", "", "", "", 0},
		{"Incompatible release", "--current --default lts", "", "", "", "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := newUpgradeCmd()
			cmd.SetContext(t.Context())
			cmd.SetIn(strings.NewReader(tc.input))
			var buf bytes.Buffer
			cmd.SetOut(&buf)
			if err := cmd.ParseFlags(strings.Fields(tc.flags)); err != nil {
				t.Fatal(err)
			}
			var installed []semver.Version
			for _, raw := range strings.Fields(tc.installed) {
				installed = append(installed, *semver.MustParse(raw))
			}
			plan, err := planUpgrade(cmd, manifest, installed)
			if got := strings.Count(buf.String(), "1) LTS"); got != tc.prompts {
				t.Fatalf("expected %d prompts, got %q", tc.prompts, buf.String())
			}
			if tc.def == "" {
				if err == nil {
					t.Fatal("expected selection error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, v := range plan.install {
				got = append(got, v.String())
			}
			if strings.Join(got, " ") != tc.installs || plan.defaultVersion.String() != tc.def {
				t.Fatalf("install %v, default %s", got, plan.defaultVersion)
			}
		})
	}
}
