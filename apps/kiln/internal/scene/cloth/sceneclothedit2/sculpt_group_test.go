package sceneclothedit2

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// groupedSculptSrc is a valid sculpt with two groups, for the error tests to break one key at a time.
const groupedSculptSrc = `version: 1
name: duo
smoothness: 0.04
groups:
  - name: fins
    op: union
    k: 0.01
  - name: cut
    op: subtract
primitives:
  - shape: sphere
    radius: 0.3
  - shape: sphere
    pos: [0.3, 0, 0]
    radius: 0.1
    group: fins
  - shape: sphere
    pos: [0, 0.3, 0]
    radius: 0.05
    group: cut
`

// TestSculptGroupErrors checks that every invalid group is an error on the key at fault, with its line, and that a group key on a group is a schema error.
func TestSculptGroupErrors(t *testing.T) {
	for _, c := range []struct {
		name, old, new, field string
		line                  int
	}{
		{"no name", "  - name: cut\n", "  - name: ''\n", "groups[1].name", 8},
		{"twice", "  - name: cut\n", "  - name: fins\n", "groups[1].name", 8},
		{"op", "    op: subtract\n", "    op: xor\n", "groups[1].op", 9},
		{"negative k", "    k: 0.01\n", "    k: -0.01\n", "groups[0].k", 7},
		{"infinite k", "    k: 0.01\n", "    k: .inf\n", "groups[0].k", 7},
		{"negative colorBlend", "    k: 0.01\n", "    k: 0.01\n    colorBlend: -1\n", "groups[0].colorBlend", 8},
		{"NaN colorBlend", "    k: 0.01\n", "    k: 0.01\n    colorBlend: .nan\n", "groups[0].colorBlend", 8},
		{"undeclared", "    group: cut\n", "    group: mouth\n", "primitives[2].group", 20},
		{"first member a cut", "    group: cut\n", "    group: cut\n    op: subtract\n", "primitives[2].op", 21},
		{"first primitive in a cut", "    radius: 0.3\n", "    radius: 0.3\n    group: cut\n", "groups[1].op", 9},
	} {
		src := strings.Replace(groupedSculptSrc, c.old, c.new, 1)
		doc, diags := sceneparams.ParseSculpt("duo.sculpt.yaml", []byte(src))
		if len(diags) > 0 {
			t.Fatalf("%s: %v", c.name, diags)
		}
		_, err := CompileSculpt(doc, 0)
		if err == nil {
			t.Errorf("%s: compiled", c.name)
			continue
		}
		if d := scenesculpt.SculptDiagnostic("duo.sculpt.yaml", []byte(src), err); d.Field != c.field || d.Line != c.line {
			t.Errorf("%s: diagnostic on %s line %d (%s), want %s line %d", c.name, d.Field, d.Line, d.Message, c.field, c.line)
		}
	}

	src := strings.Replace(groupedSculptSrc, "    op: subtract\n", "    op: subtract\n    group: fins\n", 1)
	if _, diags := sceneparams.ParseSculpt("duo.sculpt.yaml", []byte(src)); len(diags) != 1 || diags[0].Code != diag.CodeSchema || diags[0].Line != 10 {
		t.Errorf("a group key on a group gives %v, want one schema error on line 10", diags)
	}

	var many scenesculpt.SculptDoc
	if doc, _ := sceneparams.ParseSculpt("duo.sculpt.yaml", []byte(groupedSculptSrc)); doc != nil {
		many = *doc
	}
	for i := range scenesculpt.SculptMaxGroups {
		many.Groups = append(many.Groups, scenesculpt.SculptGroup{Name: fmt.Sprintf("extra%d", i)})
	}
	if _, err := CompileSculpt(&many, 0); err == nil || err.(*scenesculpt.SculptFieldError).Field != "groups" {
		t.Errorf("%d groups: err = %v, want an error on groups", len(many.Groups), err)
	}
}

// TestSculptGroupDiagnostics checks that a group no primitive joins is a sculpt-empty-group warning on its line, a group colorBlend with no edge is sculpt-color-blend-ignored, and the valid groups report nothing.
func TestSculptGroupDiagnostics(t *testing.T) {
	data := []byte(groupedSculptSrc)
	doc, _ := sceneparams.ParseSculpt("duo.sculpt.yaml", data)
	f, err := CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	if ds := append(SculptGroupDiagnostics("duo.sculpt.yaml", data, f), SculptColorBlendDiagnostics("duo.sculpt.yaml", data, f)...); len(ds) != 0 {
		t.Errorf("the valid groups report %v", ds)
	}

	data = []byte(strings.Replace(groupedSculptSrc, "    group: cut\n", "", 1) + "  - shape: sphere\n    pos: [0, -0.3, 0]\n    radius: 0.05\n    group: fins\n    colorBlend: 0.01\n")
	data = []byte(strings.Replace(string(data), "    op: subtract\n", "    op: subtract\n    colorBlend: 0.02\n", 1))
	doc, diags := sceneparams.ParseSculpt("duo.sculpt.yaml", data)
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if f, err = CompileSculpt(doc, 0); err != nil {
		t.Fatal(err)
	}
	ds := SculptGroupDiagnostics("duo.sculpt.yaml", data, f)
	if len(ds) != 1 || ds[0].Code != diag.CodeSculptEmptyGroup || ds[0].Field != "groups[1]" || ds[0].Line != 8 || ds[0].Severity != diag.Warning {
		t.Errorf("an empty group gives %v, want one sculpt-empty-group warning on groups[1], line 8", ds)
	}
	// The empty cut group's colorBlend is not reported twice; the second fins member's colorBlend has an edge against the first.
	if ds := SculptColorBlendDiagnostics("duo.sculpt.yaml", data, f); len(ds) != 0 {
		t.Errorf("colorBlend diagnostics %v, want none", ds)
	}

	data = []byte(strings.Replace(groupedSculptSrc, "    op: subtract\n", "    op: subtract\n    colorBlend: 0.02\n", 1))
	doc, _ = sceneparams.ParseSculpt("duo.sculpt.yaml", data)
	if f, err = CompileSculpt(doc, 0); err != nil {
		t.Fatal(err)
	}
	ds = SculptColorBlendDiagnostics("duo.sculpt.yaml", data, f)
	if len(ds) != 1 || ds[0].Field != "groups[1].colorBlend" || ds[0].Line != 10 {
		t.Errorf("a cut group that does not paint gives %v, want sculpt-color-blend-ignored on groups[1].colorBlend, line 10", ds)
	}

	// A union member of a subtract group that sets colorBlend but no colour: ignored, with the group as the reason, when no member paints, and kept when one does, since it then bounds that member's colour.
	member := groupedSculptSrc + "  - shape: sphere\n    pos: [0, 0.35, 0]\n    radius: 0.03\n    group: cut\n    colorBlend: 0.02\n"
	for _, paints := range []bool{false, true} {
		src := member
		if paints {
			src = strings.Replace(src, "    radius: 0.05\n    group: cut\n", "    radius: 0.05\n    group: cut\n    color: '#ff0000'\n", 1)
		}
		data = []byte(src)
		doc, diags = sceneparams.ParseSculpt("duo.sculpt.yaml", data)
		if len(diags) > 0 {
			t.Fatal(diags)
		}
		if f, err = CompileSculpt(doc, 0); err != nil {
			t.Fatal(err)
		}
		ds = SculptColorBlendDiagnostics("duo.sculpt.yaml", data, f)
		switch {
		case paints && len(ds) != 0:
			t.Errorf("a plain member of a painting cut group gives %v, want none", ds)
		case !paints && (len(ds) != 1 || ds[0].Field != "primitives[3].colorBlend" || !strings.Contains(ds[0].Message, `subtract group "cut"`) || strings.Contains(ds[0].Message, "a union")):
			t.Errorf("a plain member of a cut group that does not paint gives %v, want one warning on primitives[3].colorBlend naming the subtract group \"cut\"", ds)
		}
	}
}

// TestSculptGroupCutMemberColour checks that inside a subtract group a union member that sets no colour (or bone) gives the surface it cuts the colour (and bone) of the body it cuts, not that of an earlier member that paints, whichever of the two comes first in the file.
func TestSculptGroupCutMemberColour(t *testing.T) {
	for _, swap := range []bool{false, true} {
		red := scenesculpt.SculptPrimitive{Shape: "sphere", Pos: [3]float64{0.5, 0.2, 0}, Radius: 0.1, Color: "#ff0000", Group: "mouth", Bone: "jaw"}
		plain := scenesculpt.SculptPrimitive{Shape: "sphere", Pos: [3]float64{0.5, -0.2, 0}, Radius: 0.1, Group: "mouth"}
		redAt, plainAt := 1, 2
		members := []scenesculpt.SculptPrimitive{red, plain}
		if swap {
			members = []scenesculpt.SculptPrimitive{plain, red}
			redAt, plainAt = 2, 1
		}
		doc := &scenesculpt.SculptDoc{Version: scenesculpt.SculptVersion, Resolution: 48,
			Bones:      []scenesculpt.SculptBone{{Name: "body", Head: [3]float64{0, -0.5, 0}, Tail: [3]float64{0, 0.5, 0}}, {Name: "jaw", Parent: "body", Head: [3]float64{0.3, 0, 0}, Tail: [3]float64{0.5, 0, 0}}},
			Groups:     []scenesculpt.SculptGroup{{Name: "mouth", Op: "subtract", K: new(0.0)}},
			Primitives: append([]scenesculpt.SculptPrimitive{{Shape: "sphere", Radius: 0.5, Color: "#00ff00", Bone: "body"}}, members...),
		}
		f, err := CompileSculpt(doc, 0)
		if err != nil {
			t.Fatal(err)
		}
		w := make([]float64, f.Primitives())
		for _, weights := range []bool{false, true} {
			// On the plain member's cut the body owns the surface; on the red one's the red member does.
			for _, c := range []struct {
				p    [3]float64
				want int
			}{{[3]float64{0.4, -0.2, 0}, 0}, {[3]float64{0.4, 0.2, 0}, redAt}} {
				if d := f.SDF(c.p[0], c.p[1], c.p[2]); math.Abs(d) > 1e-9 {
					t.Fatalf("swap %v: %v is %v off the surface", swap, c.p, d)
				}
				f.Blend(c.p[0], c.p[1], c.p[2], 0, w, nil, weights)
				if w[c.want] != 1 {
					t.Errorf("swap %v, weights %v: at %v the weights are %v, want all on primitive %d (the plain member is %d)", swap, weights, c.p, w, c.want, plainAt)
				}
			}
		}
	}
}
