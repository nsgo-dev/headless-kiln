package animcore

import "testing"

func TestMatchJoint(t *testing.T) {
	for _, c := range []struct {
		pattern, name string
		want          bool
	}{
		{"Hips", "Hips", true},
		{"hips", "HIPS", true},
		{"Hips", "Hips_end", false},
		{"*arm*", "LeftForeArm", true},
		{"Spine*", "Spine2", true},
		{"Spine*", "LowerSpine", false},
		{"Foot_?", "Foot_L", true},
		{"[", "[", true},
		{"mixamorig:*", "mixamorig:Hips", true},
	} {
		if got := MatchJoint(c.pattern, c.name); got != c.want {
			t.Errorf("MatchJoint(%q, %q) = %t, want %t", c.pattern, c.name, got, c.want)
		}
	}
	if got := SplitJoints(" Hips, ,Spine* "); len(got) != 2 || got[0] != "Hips" || got[1] != "Spine*" {
		t.Errorf("SplitJoints = %q", got)
	}
}
