package gittaginc

import "testing"

func TestPlanRelease(t *testing.T) {
	tests := []struct {
		name     string
		tags     []string
		commands []string
		mode     string
		want     string
	}{
		{"initial minor", nil, []string{"minor"}, ModeLegacy, "v0.1.0"},
		{"stable base", []string{"v1.2.3", "v2.0.0-rc99", "unrelated"}, []string{"patch"}, ModeLegacy, "v1.2.4"},
		{"continue RC", []string{"v1.2.3", "v1.2.4-rc09", "v1.2.4-beta80", "v2.0.0-rc99"}, []string{"patch", "rc"}, ModeLegacy, "v1.2.4-rc10"},
		{"first RC", []string{"v1.2.3"}, []string{"patch", "rc"}, ModeLegacy, "v1.2.4-rc01"},
		{"continue test", []string{"v1.2.3", "v1.2.4-test09", "v1.2.4-uat20"}, []string{"patch", "test"}, ModeLegacy, "v1.2.4-test10"},
		{"semver naming", []string{"v1.2.3", "v1.3.0-rc.9"}, []string{"minor", "rc"}, ModeSemver, "v1.3.0-rc.10"},
		{"arraneous alias", []string{"v1.2.3"}, []string{"release"}, ModeArraneous, "v1.2.4"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := PlanRelease(tt.tags, CommandsToFlags(tt.commands, tt.mode), false, false)
			if err != nil || got.String() != tt.want {
				t.Fatalf("PlanRelease = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
	for _, commands := range [][]string{{"patch", "unknown"}, {"rc", "beta"}} {
		if _, err := PlanRelease(nil, CommandsToFlags(commands, ModeLegacy), false, false); err == nil {
			t.Errorf("accepted invalid commands %v", commands)
		}
	}
}
