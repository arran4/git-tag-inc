package gittaginc

import (
	"fmt"
	"regexp"
)

// stableReleaseTag deliberately excludes prereleases and legacy build counters.
var stableReleaseTag = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// PlanRelease calculates a release from the highest stable version. A requested
// stage or environment continues the counter for that next release line only.
// It never inspects or changes a repository. Existing Increment rules determine
// the actual version arithmetic and naming.
func PlanRelease(tags []string, commands []string, mode string) (string, error) {
	switch mode {
	case "", "auto":
		mode = ModeLegacy
	case ModeLegacy, ModeSemver, ModeArraneous:
	default:
		return "", fmt.Errorf("unknown naming mode %q", mode)
	}
	if len(commands) < 1 || len(commands) > 2 {
		return "", fmt.Errorf("expected one version increment and optional stage or environment")
	}
	switch commands[0] {
	case "major", "minor", "patch":
	case "release":
		if mode != ModeArraneous {
			return "", fmt.Errorf("release is a patch alias only in arraneous mode")
		}
	default:
		return "", fmt.Errorf("expected major, minor or patch")
	}
	if len(commands) == 2 {
		switch commands[1] {
		case "alpha", "beta", "rc", "next", "test", "uat":
		default:
			return "", fmt.Errorf("unknown release stage or environment %q", commands[1])
		}
	}
	base := &Tag{Mode: mode}
	for _, name := range tags {
		if !stableReleaseTag.MatchString(name) {
			continue
		}
		t, err := ParseTag(name)
		if err != nil {
			return "", fmt.Errorf("parse stable tag %q: %w", name, err)
		}
		if base.LessThan(t) {
			base = t
			base.Mode = mode
		}
	}
	flags := CommandsToFlags(commands, mode)
	if !flags.Valid {
		return "", fmt.Errorf("invalid commands for naming mode %q", mode)
	}
	if err := base.Increment(flags, false, false); err != nil {
		return "", err
	}
	if len(commands) == 1 {
		return base.String(), nil
	}
	var highest *Tag
	for _, name := range tags {
		t, err := ParseTag(name)
		if err != nil || t.Major != base.Major || t.Minor != base.Minor || t.Patch != base.Patch ||
			t.Release != nil {
			continue
		}
		if !sameReleaseSeries(base, t) {
			continue
		}
		if highest == nil || highest.LessThan(t) || (!t.LessThan(highest) && t.String() > highest.String()) {
			highest = t
		}
	}
	if highest == nil {
		return base.String(), nil
	}
	highest.Mode = mode
	if err := highest.Increment(CommandsToFlags(commands[1:], mode), false, false); err != nil {
		return "", err
	}
	return highest.String(), nil
}

func sameReleaseSeries(a, b *Tag) bool {
	switch {
	case a.Stage != nil:
		return b.Stage != nil && a.StageName == b.StageName && b.Test == nil && b.Uat == nil
	case a.Test != nil:
		return b.Stage == nil && b.Test != nil && b.Uat == nil
	case a.Uat != nil:
		return b.Stage == nil && b.Uat != nil && b.Test == nil
	default:
		return false
	}
}
