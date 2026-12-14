package gittaginc

import "fmt"

// IsStable reports whether a tag has no stage, environment or release counter.
func (t *Tag) IsStable() bool {
	return t != nil && t.Stage == nil && t.Test == nil && t.Uat == nil && t.Release == nil
}

// HighestTag selects a parsed version using the existing tag ordering and
// naming state. Stable selection is opt-in; unrecognised tags are ignored.
func HighestTag(names []string, mode string, stable bool) *Tag {
	startMode := mode
	if startMode == "" || startMode == "auto" {
		startMode = ModeSemver
	}
	highest := &Tag{Mode: startMode}
	for _, name := range names {
		t, err := ParseTag(name)
		if err != nil || (stable && !t.IsStable()) {
			continue
		}
		if mode != "" && mode != "auto" {
			t.Mode = mode
		}
		if highest.LessThan(t) || (!t.LessThan(highest) && t.String() > highest.String()) {
			highest = t
		}
	}
	return highest
}

// PlanRelease is the optional stable-based selection policy. It takes the
// same parsed command state as ordinary increments and delegates transitions
// to Tag.Increment. For an implicit suffix, continue the matching series on
// the selected next version rather than restarting its counter.
func PlanRelease(names []string, flags CmdFlags, allowBackwards, skipForwards bool) (*Tag, error) {
	if !flags.Valid {
		return nil, fmt.Errorf("invalid increment commands")
	}
	base := HighestTag(names, flags.Mode, true)
	if err := base.Increment(flags, allowBackwards, skipForwards); err != nil {
		return nil, err
	}
	if flags.Stage == "" && flags.Env == "" || flags.Release ||
		flags.StageValue != nil || flags.EnvValue != nil {
		return base, nil
	}
	var series *Tag
	for _, name := range names {
		t, err := ParseTag(name)
		if err != nil || t.Major != base.Major || t.Minor != base.Minor || t.Patch != base.Patch ||
			t.Release != nil || t.StageName != base.StageName ||
			(t.Stage == nil) != (base.Stage == nil) ||
			(t.Test == nil) != (base.Test == nil) || (t.Uat == nil) != (base.Uat == nil) {
			continue
		}
		if series == nil || series.LessThan(t) || (!t.LessThan(series) && t.String() > series.String()) {
			series = t
		}
	}
	if series == nil {
		return base, nil
	}
	if flags.Mode != "" && flags.Mode != "auto" {
		series.Mode = flags.Mode
	}
	// The core version was already selected. Continue only the suffix
	// transitions using the existing increment implementation.
	flags.Major, flags.Minor, flags.Patch = false, false, false
	flags.MajorValue, flags.MinorValue, flags.PatchValue = nil, nil, nil
	if err := series.Increment(flags, allowBackwards, skipForwards); err != nil {
		return nil, err
	}
	return series, nil
}
