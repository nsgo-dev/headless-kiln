package sceneparams

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewrinkle"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneclinic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenefloristry"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ownedSculpt compiles and polygonises src as kiln sculpt does without modifiers, and returns the field, its scene and the ownership of the mesh.
func ownedSculpt(t *testing.T, src string) (*sceneclothedit2.SculptField, *sceneclothedit1.Scene, *scenewrinkle.SculptOwnership) {
	t.Helper()
	doc, ds := ParseSculpt("o.sculpt.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	var sc *sceneclothedit1.Scene
	if f.HasShells() {
		sc, _, err = scenefloristry.BuildSculptShellScene("o", f, scenesculpt.SculptSurfaceOptions{})
		if err != nil {
			t.Fatal(err)
		}
	} else {
		m, _, err := f.Polygonize()
		if err != nil {
			t.Fatal(err)
		}
		sc = sceneclothedit2.WrapSculptAsScene("o", []scenemodel.Part{{Mesh: m, Material: f.BaseMaterial()}})
	}
	if _, err := sceneclinic.PaintSculpt(sc, f, math3d.Mat4Identity(), true); err != nil {
		t.Fatal(err)
	}
	o, err := scenewrinkle.AnalyzeSculptOwners(sc, f, math3d.Mat4Identity(), []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return f, sc, o
}

// whiskerSculpt is a ball with a tube standing 0.15 m off its surface, thick enough for the grid, so the tube comes out as a second piece of the main solid.
const whiskerSculpt = `version: 1
name: o
resolution: 48
primitives:
  - name: body
    shape: sphere
    pos: [0, 0, 0]
    radius: 0.4
  - name: whisker
    shape: tube
    points:
      - {pos: [0.55, 0, 0], radius: 0.05}
      - {pos: [0.9, 0.1, 0], radius: 0.05}
`

// TestSculptFragmentOnDetachedTube checks that a tube standing off the body gives exactly one sculpt-fragment warning, on the tube's line, naming it, its gap and the overlap that would join it, and that the ball and tube each own their vertices.
func TestSculptFragmentOnDetachedTube(t *testing.T) {
	f, _, o := ownedSculpt(t, whiskerSculpt)
	if len(o.Fragments) != 1 || o.Fragments[0].Owner != 1 {
		t.Fatalf("fragments = %+v, want one owned by the tube", o.Fragments)
	}
	if g := o.Fragments[0].Gap; g < 0.1 || g > 0.2 {
		t.Errorf("gap %v m, want about 0.15", g)
	}
	ds := o.Diagnostics("o.sculpt.yaml", []byte(whiskerSculpt), f, nil)
	var frags []diag.Diagnostic
	for _, d := range ds {
		if d.Code == diag.CodeSculptFragment {
			frags = append(frags, d)
		}
	}
	if len(frags) != 1 || frags[0].Severity != diag.Warning || frags[0].Line != paintLineOf(t, whiskerSculpt, "name: whisker") || frags[0].Field != "primitives[1]" {
		t.Fatalf("diagnostics = %+v, want one sculpt-fragment warning on the tube's line", ds)
	}
	if !strings.Contains(frags[0].Message, "primitives[1](whisker)") || !strings.Contains(frags[0].Fix, "overlaps the body") {
		t.Errorf("fragment = %+v, want the name in the message and the overlap in the fix", frags[0])
	}
	if len(ds) != 1 {
		t.Errorf("diagnostics = %+v, want only the fragment", ds)
	}
	sum := 0.0
	for i, u := range o.Owners {
		if u.Vertices == 0 {
			t.Errorf("owner %d = %+v owns no vertex", i, u)
		}
		sum += u.VertexShare
	}
	if math.Abs(sum-1) > 1e-5 || o.Owners[1].Name != "whisker" || o.Owners[1].Field != "primitives[1](whisker)" || o.Owners[1].Line != paintLineOf(t, whiskerSculpt, "name: whisker") {
		t.Errorf("owners = %+v, want shares summing to 1 and the tube's name and line", o.Owners)
	}

	// Joined to the ball, the tube makes one piece and no fragment.
	_, _, joined := ownedSculpt(t, strings.Replace(whiskerSculpt, "pos: [0.55, 0, 0]", "pos: [0.3, 0, 0]", 1))
	if len(joined.Fragments) != 0 {
		t.Errorf("joined tube: fragments = %+v, want none", joined.Fragments)
	}
}

// TestSculptFragmentSkipsSeparateShells checks that a surface: separate group's shell, apart from the body on purpose, is no fragment.
func TestSculptFragmentSkipsSeparateShells(t *testing.T) {
	src := strings.Replace(whiskerSculpt, "  - name: whisker\n", "  - name: whisker\n    group: hair\n", 1)
	src = strings.Replace(src, "primitives:\n", "groups:\n  - name: hair\n    surface: separate\nprimitives:\n", 1)
	_, _, o := ownedSculpt(t, src)
	if len(o.Fragments) != 0 || o.Owners[1].Vertices == 0 {
		t.Errorf("fragments = %+v, owners = %+v, want no fragment and the tube owning its shell", o.Fragments, o.Owners)
	}
}

// TestSculptBuriedAndThinSeverity checks that a union primitive inside the body is a sculpt-primitive-buried note and that sculpt-thin-feature stays a warning only for a primitive that came out in pieces or not at all: a thin nub that came out whole becomes a note, while a thin speck standing off the body, which comes out as a stray fragment, stays a warning next to its sculpt-fragment.
func TestSculptBuriedAndThinSeverity(t *testing.T) {
	src := `version: 1
name: o
resolution: 40
primitives:
  - name: body
    shape: sphere
    pos: [0, 0, 0]
    radius: 0.4
  - name: core
    shape: sphere
    pos: [0, 0, 0]
    radius: 0.1
  - name: nub
    shape: sphere
    pos: [0, 0.41, 0]
    radius: 0.018
  - name: speck
    shape: sphere
    pos: [0, 0, 0.6]
    radius: 0.004
`
	f, _, o := ownedSculpt(t, src)
	pre := sceneclothedit2.SculptThinDiagnostics("o.sculpt.yaml", []byte(src), f)
	if len(pre) != 2 {
		t.Fatalf("thin diagnostics = %+v, want the nub and the speck", pre)
	}
	ds := o.Diagnostics("o.sculpt.yaml", []byte(src), f, pre)
	got := map[string]string{}
	for _, d := range ds {
		got[d.Code+" "+d.Field] = d.Severity
		if d.Field != "" && !strings.Contains(d.Message, "(") {
			t.Errorf("%s: message %q does not name the primitive", d.Code, d.Message)
		}
	}
	want := map[string]string{
		diag.CodeSculptThinFeature + " primitives[2]":     diag.Info,
		diag.CodeSculptThinFeature + " primitives[3]":     diag.Warning,
		diag.CodeSculptPrimitiveBuried + " primitives[1]": diag.Info,
		diag.CodeSculptFragment + " primitives[3]":        diag.Warning,
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: severity %q, want %q (all: %v)", k, got[k], v, got)
		}
	}
	if len(got) != len(want) {
		t.Errorf("diagnostics = %v, want exactly %v", got, want)
	}
}

// TestSculptCutUnused checks that a subtract that misses the solid or is filled again, and an intersect the solid lies inside, are each a sculpt-cut-unused warning on their line, once for all copies of a repeated one, and that a cut that shapes any vertex, in any copy, is none.
func TestSculptCutUnused(t *testing.T) {
	ball := "version: 1\nname: o\nresolution: 32\nprimitives:\n  - {shape: sphere, radius: 0.2}\n"
	for _, c := range []struct {
		name, prims, field string
	}{
		{"both mirrored halves miss", "  - {shape: sphere, op: subtract, pos: [0.4, 0, 0], radius: 0.05}\nmirror: x\n", "primitives[1]"},
		{"misses", "  - {shape: sphere, op: subtract, pos: [2, 0, 0], radius: 0.1}\n", "primitives[1]"},
		{"inside", "  - {shape: sphere, op: intersect, radius: 3}\n", "primitives[1]"},
		{"filled", "  - {shape: sphere, op: subtract, pos: [0.2, 0, 0], radius: 0.05}\n  - {shape: sphere, pos: [0.2, 0, 0], radius: 0.12}\n", "primitives[1]"},
		{"every copy misses", "  - {shape: sphere, op: subtract, pos: [2, 0, 0], radius: 0.1, repeat: {count: 3, offset: [1, 0, 0]}}\n", "primitives[1]"},
		{"cuts", "  - {shape: sphere, op: subtract, pos: [0.2, 0, 0], radius: 0.1}\n", ""},
		{"trims", "  - {shape: box, op: intersect, size: [0.3, 1, 1]}\n", ""},
		{"one copy cuts", "  - {shape: sphere, op: subtract, pos: [0.2, 0, 0], radius: 0.1, repeat: {count: 3, offset: [1, 0, 0]}}\n", ""},
	} {
		src := ball + c.prims
		f, _, o := ownedSculpt(t, src)
		var got []diag.Diagnostic
		for _, d := range o.Diagnostics("o.sculpt.yaml", []byte(src), f, nil) {
			if d.Code == diag.CodeSculptCutUnused {
				got = append(got, d)
			}
		}
		if c.field == "" {
			if len(got) != 0 {
				t.Errorf("%s: %+v, want no warning", c.name, got)
			}
			continue
		}
		if len(got) != 1 || got[0].Severity != diag.Warning || !strings.HasPrefix(got[0].Field, c.field) || got[0].Line != 6 || got[0].Fix == "" {
			t.Errorf("%s: %+v, want one sculpt-cut-unused warning on %s, line 6", c.name, got, c.field)
		}
	}
}

// TestCutBetweenDecimatedVertices checks that a notch in the middle of a face counts as used on a mesh decimated to that face's corners, which are out of its reach, and that a cut beside the face still does not.
func TestCutBetweenDecimatedVertices(t *testing.T) {
	src := "version: 1\nname: o\nresolution: 32\nprimitives:\n  - {shape: box, size: [0.4, 0.4, 0.4]}\n  - {name: notch, shape: box, op: subtract, pos: [0, 0.2, 0], size: [0.1, 0.1, 0.1]}\n  - {name: stray, shape: box, op: subtract, pos: [2, 0.2, 0], size: [0.1, 0.1, 0.1]}\n"
	f, _, _ := ownedSculpt(t, src)
	face := render3d.Mesh{
		Positions: []math3d.Vec3{{X: -0.2, Y: 0.2, Z: -0.2}, {X: -0.2, Y: 0.2, Z: 0.2}, {X: 0.2, Y: 0.2, Z: 0.2}, {X: 0.2, Y: 0.2, Z: -0.2}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
	sc := sceneclothedit2.WrapSculptAsScene("o", []scenemodel.Part{{Mesh: face, Material: f.BaseMaterial()}})
	o, err := scenewrinkle.AnalyzeSculptOwners(sc, f, math3d.Mat4Identity(), []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range o.Diagnostics("o.sculpt.yaml", []byte(src), f, nil) {
		if d.Code == diag.CodeSculptCutUnused {
			got = append(got, d.Field)
		}
	}
	if len(got) != 1 || !strings.HasPrefix(got[0], "primitives[2]") {
		t.Errorf("sculpt-cut-unused on %v, want it on the stray cut alone", got)
	}
}

// TestSculptCutUnusedByGroup checks that a subtract group that misses the solid is one warning on the group's line, with nothing on its members, and that one that cuts is none.
func TestSculptCutUnusedByGroup(t *testing.T) {
	src := func(x string) string {
		return "version: 1\nname: o\nresolution: 32\ngroups:\n  - {name: bite, op: subtract}\nprimitives:\n  - {shape: sphere, radius: 0.2}\n  - {shape: sphere, group: bite, pos: [" + x + ", 0, 0], radius: 0.1}\n  - {shape: sphere, group: bite, op: subtract, pos: [" + x + ", 0.1, 0], radius: 0.05}\n"
	}
	f, _, o := ownedSculpt(t, src("2"))
	ds := o.Diagnostics("o.sculpt.yaml", []byte(src("2")), f, nil)
	if len(ds) != 1 || ds[0].Code != diag.CodeSculptCutUnused || ds[0].Field != "groups[0]" || ds[0].Line != 5 || !strings.Contains(ds[0].Message, "groups[0](bite)") {
		t.Errorf("a group that misses: %+v, want one sculpt-cut-unused on its line", ds)
	}
	f, _, o = ownedSculpt(t, src("0.2"))
	if ds := o.Diagnostics("o.sculpt.yaml", []byte(src("0.2")), f, nil); len(ds) != 0 {
		t.Errorf("a group that cuts: %+v", ds)
	}
}

// TestSculptCutUnusedTooThin leaves a cut the grid is too coarse for to its sculpt-thin-feature warning, which says how to make it show.
func TestSculptCutUnusedTooThin(t *testing.T) {
	src := "version: 1\nname: o\nresolution: 32\nprimitives:\n  - {shape: sphere, radius: 0.2}\n  - {shape: sphere, op: subtract, pos: [0.2, 0, 0], radius: 0.001, k: 0}\n"
	f, _, o := ownedSculpt(t, src)
	ds := o.Diagnostics("o.sculpt.yaml", []byte(src), f, sceneclothedit2.SculptThinDiagnostics("o.sculpt.yaml", []byte(src), f))
	if len(ds) != 1 || ds[0].Code != diag.CodeSculptThinFeature || ds[0].Severity != diag.Warning {
		t.Errorf("%+v, want only the sculpt-thin-feature warning", ds)
	}
}

// TestSculptNames checks that a primitive's name follows its path in diagnostics and reports, that a repeat's copies are named name#j, and that a name of the wrong form or a duplicate is an error on its line.
func TestSculptNames(t *testing.T) {
	src := `version: 1
name: o
primitives:
  - name: body
    shape: sphere
    radius: 0.3
  - name: toe.l
    op: paint
    shape: sphere
    pos: [2, 0, 0]
    radius: 0.05
    color: '#ff0000'
    repeat: {count: 3, offset: [0, 0, 0.3]}
`
	f, _, o := ownedSculpt(t, src)
	if got := o.Owners[2]; got.Name != "toe.l#1" || got.Field != "primitives[1]#1(toe.l#1)" {
		t.Errorf("copy 1 = %+v, want named toe.l#1", got)
	}
	paint, err := sceneclinic.PaintSculpt(sceneclothedit2.WrapSculptAsScene("o", []scenemodel.Part{{Mesh: mustPolygonize(t, f), Material: f.BaseMaterial()}}), f, math3d.Mat4Identity(), true)
	if err != nil {
		t.Fatal(err)
	}
	ds := scenesculpt.SculptPaintDiagnostics("o.sculpt.yaml", []byte(src), paint)
	if len(ds) != 3 || ds[1].Field != "primitives[1]#1" || !strings.Contains(ds[1].Message, "primitives[1]#1(toe.l#1) (op: paint)") || ds[1].Line != paintLineOf(t, src, "repeat:") {
		t.Errorf("paint diagnostics = %+v, want each copy named, on the repeat's line", ds)
	}
	if got := scenesculpt.LabelSculptPath("primitives[1]#12.points[0].pos", []string{"", "fin"}); got != "primitives[1]#12(fin#12).points[0].pos" {
		t.Errorf("label = %q", got)
	}

	for _, c := range []struct{ name, src, field string }{
		{"bad form", strings.Replace(src, "name: toe.l", "name: toe l", 1), "primitives[1].name"},
		{"duplicate", strings.Replace(src, "name: toe.l", "name: body", 1), "primitives[1].name"},
	} {
		doc, ds := ParseSculpt("o.sculpt.yaml", []byte(c.src))
		if len(ds) > 0 {
			t.Fatal(ds)
		}
		_, err := sceneclothedit2.CompileSculpt(doc, 0)
		d := scenesculpt.SculptDiagnostic("o.sculpt.yaml", []byte(c.src), err)
		if err == nil || d.Field != c.field || d.Line != 7 {
			t.Errorf("%s: %+v, want an error on %s, line 7", c.name, d, c.field)
		}
	}
	// A compile error names the primitive it is about.
	bad := strings.Replace(src, "radius: 0.3", "radius: -1", 1)
	doc, _ := ParseSculpt("o.sculpt.yaml", []byte(bad))
	_, err = sceneclothedit2.CompileSculpt(doc, 0)
	if d := scenesculpt.SculptDiagnostic("o.sculpt.yaml", []byte(bad), err); !strings.HasPrefix(d.Message, "primitives[0](body).radius") || d.Field != "primitives[0].radius" {
		t.Errorf("error = %+v, want the message to name body and the field to stay a path", d)
	}
}

func mustPolygonize(t *testing.T, f *sceneclothedit2.SculptField) render3d.Mesh {
	t.Helper()
	m, _, err := f.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// TestSculptOwnersIgnoreBoundPaint checks that ownership follows the shape alone: a paint bound to a bone, which takes its share of the bone weights where it covers the surface, owns no vertex, no group and no fragment, so the body under it stays the owner and is not reported buried, and a cut owns the surface it cuts whether or not it binds a bone.
func TestSculptOwnersIgnoreBoundPaint(t *testing.T) {
	src := `version: 1
name: o
resolution: 40
bones:
  - name: b
    head: [0, -0.5, 0]
    tail: [0, 0.5, 0]
groups:
  - name: torso
primitives:
  - name: body
    shape: sphere
    pos: [0, 0, 0]
    radius: 0.4
    bone: b
    group: torso
  - name: patch
    op: paint
    shape: sphere
    pos: [0, 0, 0]
    radius: 0.6
    color: "#ff0000"
    bone: b
  - name: notch
    op: subtract
    shape: sphere
    pos: [0, 0.45, 0]
    radius: 0.15
`
	for _, bound := range []bool{false, true} {
		s := src
		if bound {
			s += "    bone: b\n"
		}
		f, sc, o := ownedSculpt(t, s)
		if o.Owners[0].Vertices == 0 || o.Owners[1].Vertices != 0 || o.Owners[2].Vertices == 0 {
			t.Errorf("bound cut %v: owners = %+v, want the body and the notch owning vertices and the paint none", bound, o.Owners)
		}
		for _, d := range o.Diagnostics("o.sculpt.yaml", []byte(s), f, nil) {
			t.Errorf("bound cut %v: unexpected diagnostic %+v", bound, d)
		}
		ids, legend, err := o.View(sc, f, math3d.Mat4Identity(), []byte(s), scenesculpt.SculptOwnerGroup)
		if err != nil {
			t.Fatal(err)
		}
		// The ungrouped notch owns its cut face, which is the "(no group)" entry; the torso owns the rest.
		if len(ids) == 0 || len(legend) != 2 || legend[1].ID != 0 || legend[1].VertexShare < 0.9 {
			t.Errorf("bound cut %v: group legend = %+v, want the notch's cut as no group and the torso group the rest", bound, legend)
		}
	}
}

// TestSculptTipNoteFollowsFragments checks that the sculpt-thin-feature note about a tube tapering to a fine tip stays a note while the tube comes out in one piece, and becomes a warning that drops the "nothing" fix once the tip crumbles into stray fragments the tube owns.
func TestSculptTipNoteFollowsFragments(t *testing.T) {
	src := `version: 1
name: o
resolution: 40
primitives:
  - name: body
    shape: sphere
    pos: [0, 0, 0]
    radius: 0.4
  - name: spike
    shape: tube
    points:
      - {pos: [0.3, 0, 0], radius: 0.12}
      - {pos: [1.1, 0, 0], radius: 0.001}
`
	tip := func(src string) (diag.Diagnostic, int) {
		f, _, o := ownedSculpt(t, src)
		ds := o.Diagnostics("o.sculpt.yaml", []byte(src), f, sceneclothedit2.SculptThinDiagnostics("o.sculpt.yaml", []byte(src), f))
		var note diag.Diagnostic
		frags := 0
		for _, d := range ds {
			switch {
			case d.Code == diag.CodeSculptThinFeature && d.Field == "primitives[1]":
				note = d
			case d.Code == diag.CodeSculptFragment:
				frags++
			}
		}
		if note.Code == "" {
			t.Fatalf("diagnostics = %+v, want a tip note on the spike", ds)
		}
		return note, frags
	}
	if d, frags := tip(src); frags != 0 || d.Severity != diag.Info || !strings.HasPrefix(d.Fix, "nothing") {
		t.Errorf("whole tip: %+v with %d fragments, want an info whose fix is nothing", d, frags)
	}

	// A tip cut off by an unpainted slot past the body stands apart as a stray piece the spike owns.
	cut := src + `  - name: slot
    op: subtract
    shape: box
    pos: [0.65, 0, 0]
    size: [0.06, 0.4, 0.4]
    k: 0
`
	d, frags := tip(cut)
	if frags == 0 || d.Severity != diag.Warning || strings.HasPrefix(d.Fix, "nothing") || !strings.Contains(d.Message, "stray piece") {
		t.Errorf("crumbled tip: %+v with %d fragments, want a warning naming the stray pieces with a fix that is not nothing", d, frags)
	}
}
