package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Masterminds/semver/v3"
	"github.com/spf13/cobra"

	"github.com/dipto0321/nodeup/internal/node"
	"github.com/dipto0321/nodeup/internal/ui"
)

const (
	trackLTS     = "LTS"
	trackCurrent = "Current"
	trackBoth    = "Both"
)

// Keep the desired default last. For n and Volta installation itself
// selects the default. Other managers also need SetDefault afterwards.
type upgradePlan struct {
	targets        []semver.Version
	install        []semver.Version
	defaultVersion semver.Version
	changeDefault  bool
}

func chooseTrack(p ui.Prompt, question string, options ...string) (string, error) {
	// Plain Select falls back to the default on EOF or malformed input.
	// Neither case should start a real install.
	const cancel = "Cancel"
	choice, err := p.Select(question, append(options, cancel), cancel)
	if err != nil {
		return "", err
	}
	if choice == cancel {
		return "", errors.New("upgrade canceled")
	}
	return choice, nil
}

func planUpgrade(cmd *cobra.Command, manifest node.Manifest, installed []semver.Version) (upgradePlan, error) {
	var plan upgradePlan
	flags := cmd.Flags()
	lts, _ := flags.GetBool("lts")
	current, _ := flags.GetBool("current")
	both, _ := flags.GetBool("both")
	yes, _ := flags.GetBool("yes")
	def, _ := flags.GetString("default")
	def = strings.ToLower(def)
	if def != "" && def != "lts" && def != "current" {
		return plan, errors.New("--default must be lts or current")
	}
	p := ui.NewPrompt(writerFromCmd(cmd).Mode(), cmd.InOrStdin(), cmd.OutOrStdout())
	if both || (!lts && !current && (yes || def != "")) {
		lts, current = true, true
	}
	if !lts && !current {
		choice, err := chooseTrack(p, "Which Node.js release do you want to upgrade?", trackLTS, trackCurrent, trackBoth)
		if err != nil {
			return plan, err
		}
		lts, current = choice != trackCurrent, choice != trackLTS
	}
	if (def == "lts" && !lts) || (def == "current" && !current) {
		return plan, errors.New("--default must match a selected release")
	}
	add := func(tv *node.ManifestVersion, err error) error {
		if err != nil {
			return err
		}
		v, err := parseVersion(tv.Version)
		if err != nil {
			return fmt.Errorf("parse target version %q: %w", tv.Version, err)
		}
		plan.targets = append(plan.targets, *v)
		if hasVersion(installed, v) {
			return nil
		}
		plan.install = append(plan.install, *v)
		return nil
	}
	if lts {
		if err := add(manifest.LatestLTS()); err != nil {
			return plan, err
		}
	}
	if current {
		if err := add(manifest.LatestCurrent()); err != nil {
			return plan, err
		}
	}
	if lts && current && def == "" && !yes {
		question := fmt.Sprintf("Which should be the default? LTS (%s) or Current (%s)", plan.targets[0], plan.targets[1])
		choice, err := chooseTrack(p, question, trackLTS, trackCurrent)
		if err != nil {
			return plan, err
		}
		def = strings.ToLower(choice)
	}
	plan.changeDefault = def != ""
	// Preserve the existing unattended policy for --yes without --default.
	plan.defaultVersion = plan.targets[len(plan.targets)-1]
	if def == "lts" {
		plan.defaultVersion = plan.targets[0]
		if len(plan.install) == 2 {
			plan.install[0], plan.install[1] = plan.install[1], plan.install[0]
		}
	} else if yes && def == "" && len(plan.install) != 0 {
		plan.defaultVersion = plan.install[len(plan.install)-1]
	}
	return plan, nil
}

func hasVersion(versions []semver.Version, v *semver.Version) bool {
	for _, version := range versions {
		if version.Equal(v) {
			return true
		}
	}
	return false
}
