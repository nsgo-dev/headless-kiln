package scenesculpt

import (
	"testing"
)

// TestSculptTags checks the labels diagnostics and legends give primitives: the name, else the group or frame and the shape, a copy's index after it, sanitised to read back off the path.
func TestSculptTags(t *testing.T) {
	for _, tc := range []struct{ name, shape, group, frame, want string }{
		{"wing", "tube", "g", "f", "wing"},
		{"", "Ellipsoid", "crest", "head", "crest.ellipsoid"},
		{"", "sphere", "", "head", "head.sphere"},
		{"", "capsule", "", "", "capsule"},
		{"", "box", "my group", "", "my_group.box"},
		{"", "", "", "", "primitive"},
	} {
		if got := sculptTag(tc.name, tc.shape, tc.group, tc.frame); got != tc.want {
			t.Errorf("sculptTag(%q, %q, %q, %q) = %q, want %q", tc.name, tc.shape, tc.group, tc.frame, got, tc.want)
		}
	}
	if got := LabelSculptPath("primitives[1]#2.radius", []string{"a", "crest.ellipsoid"}); got != "primitives[1]#2(crest.ellipsoid#2).radius" {
		t.Errorf("labelled path %q", got)
	}
	if line, _ := SculptFindField([]byte("primitives:\n  - shape: sphere\n  - shape: box\n    radius: 1\n"), "primitives[1](my_group.box).radius"); line != 4 {
		t.Errorf("a tagged path is placed on line %d, want 4", line)
	}
}
