package scene

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// TestSculptThinInGroupSuggestsSeparate checks that a part too thin for the sculpt's grid inside a fused blend group is told it can become a separate surface at a resolution of its own, and that the resolution named samples it: with the fix applied, the part is no longer thin.
func TestSculptThinInGroupSuggestsSeparate(t *testing.T) {
	const src = `version: 1
resolution: 48
smoothness: 0.02
groups:
  - name: crest
    k: 0
primitives:
  - {shape: sphere, pos: [0, 0, 0], radius: 0.4}
  - {shape: ellipsoid, pos: [0, 0.45, 0], radii: [0.006, 0.1, 0.08], group: crest}
  - {shape: ellipsoid, pos: [0.03, 0.44, 0], radii: [0.006, 0.09, 0.07], group: crest}
`
	f := compileSnapSrc(t, src, 0)
	var fix string
	for _, d := range SculptThinDiagnostics("t.sculpt.yaml", []byte(src), f) {
		if d.Field == "primitives[1]" {
			fix = d.Fix
		}
	}
	m := regexp.MustCompile(`give it surface: separate and resolution: (\d+),`).FindStringSubmatch(fix)
	if m == nil {
		t.Fatalf("fix %q does not suggest a separate surface", fix)
	}
	if !strings.Contains(fix, `group "crest"`) {
		t.Errorf("fix %q does not name the group", fix)
	}
	res, _ := strconv.Atoi(m[1])
	fixed := strings.Replace(src, "    k: 0\n", "    k: 0\n    surface: separate\n    resolution: "+m[1]+"\n", 1)
	g := compileSnapSrc(t, fixed, 0)
	for _, d := range SculptThinDiagnostics("t.sculpt.yaml", []byte(fixed), g) {
		if d.Code == diag.CodeSculptThinFeature && d.Severity == diag.Warning {
			t.Errorf("with surface: separate and resolution: %d, still %s", res, d.Message)
		}
	}
	// A primitive outside any group, or in a separate one, gets no such hint.
	for _, d := range SculptThinDiagnostics("t.sculpt.yaml", []byte(fixed), g) {
		if strings.Contains(d.Fix, "surface: separate") {
			t.Errorf("a separate group's member is told to be separate: %s", d.Fix)
		}
	}
}

// TestSculptMirroredFragmentsMerge checks that the two stray pieces a mirrored primitive leaves, mirror images of each other, are one warning that says so.
func TestSculptMirroredFragmentsMerge(t *testing.T) {
	const src = `version: 1
name: o
resolution: 48
mirror: x
primitives:
  - {shape: sphere, pos: [0, 0, 0], radius: 0.3, mirror: false}
  - {shape: sphere, pos: [0.5, 0.1, 0], radius: 0.06, k: 0}
  - {shape: sphere, pos: [0, 0.5, 0], radius: 0.06, k: 0, mirror: false}
`
	f, _, o := ownedSculpt(t, src)
	if len(o.Fragments) != 3 {
		t.Fatalf("%d fragments, want the two mirrored spheres and the top one", len(o.Fragments))
	}
	var msgs []string
	for _, d := range o.Diagnostics("o.sculpt.yaml", []byte(src), f, nil) {
		if d.Code == diag.CodeSculptFragment {
			msgs = append(msgs, d.Field+": "+d.Message)
		}
	}
	if len(msgs) != 2 {
		t.Fatalf("fragment warnings %q, want one for the mirrored pair and one for the top sphere", msgs)
	}
	joined := strings.Join(msgs, "\n")
	if !strings.Contains(joined, "primitives[1]: primitives[1](sphere) owns two stray pieces of the surface, mirror images of each other across the x = 0 plane") {
		t.Errorf("no merged warning for the mirrored pair in\n%s", joined)
	}
	if !strings.Contains(joined, "primitives[2]: primitives[2](sphere) owns a stray piece of the surface, ") || !strings.Contains(joined, "so the mesh is 4 separate pieces") {
		t.Errorf("no plain warning for the centred sphere in\n%s", joined)
	}
}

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
	if got := labelSculptPath("primitives[1]#2.radius", []string{"a", "crest.ellipsoid"}); got != "primitives[1]#2(crest.ellipsoid#2).radius" {
		t.Errorf("labelled path %q", got)
	}
	if line, _ := sculptFindField([]byte("primitives:\n  - shape: sphere\n  - shape: box\n    radius: 1\n"), "primitives[1](my_group.box).radius"); line != 4 {
		t.Errorf("a tagged path is placed on line %d, want 4", line)
	}
}
