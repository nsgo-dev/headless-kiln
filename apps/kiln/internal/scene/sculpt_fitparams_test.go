package scene

import (
	"strings"
	"testing"
)

const fitParamSrc = `# A comment the splice keeps.
version: 1
resolution: 32   # trailing comment
primitives:
  - {shape: sphere, pos: [0.1, -0.2, 3], radius: 0.25}   # primitives[0]
  - shape: ellipsoid
    pos: [1, 2, 3]
    radii: [0.2, 0.3, 0.4]
    rot: [0, 0.5, 0]
  - shape: tube
    points:
      - {pos: [0, 0, 0], radius: 0.1}
      - {pos: [0.5, 0, 0], radius: 0.05, width: 0.01}
      - {pos: [1, 0, 0], radius: 0.02, snap: {gap: 0}}
  - {shape: sphere, pos: [0, 1, 0], radius: 0.2, snap: {gap: 0}}
  - {shape: sphere, pos: [0, 2, 0], radius: !!float 0.3}
  - &base {shape: sphere, pos: [0, 0, 0], radius: 0.1}
  - *base
  - {<<: *base, pos: [0, 3, 0]}
  - {shape: sphere, op: paint, pos: [0, 0, 0], radius: 0.2, color: '#ff0000'}
  - {shape: sphere, pos: [0, 4, 0], radius: 0.2, repeat: {count: 2, offset: [1, 0, 0]}}
`

func parseFitSrc(t *testing.T, src string) *SculptDoc {
	t.Helper()
	doc, ds := ParseSculpt("t.sculpt.yaml", []byte(src))
	if doc == nil || len(ds) > 0 {
		t.Fatal(ds)
	}
	return doc
}

func TestResolveSculptParams(t *testing.T) {
	doc := parseFitSrc(t, fitParamSrc)
	data := []byte(fitParamSrc)
	paths := func(path string) []string {
		ps, err := ResolveSculptParams(doc, data, path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		var out []string
		for _, p := range ps {
			out = append(out, p.Path)
		}
		return out
	}
	for _, c := range []struct {
		path string
		want string
	}{
		{"primitives[0].pos", "primitives[0].pos[0] primitives[0].pos[1] primitives[0].pos[2]"},
		{"primitives[0].pos[1]", "primitives[0].pos[1]"},
		{"primitives[0].radius", "primitives[0].radius"},
		{"primitives[1].rot[1]", "primitives[1].rot[1]"},
		{"primitives[2].points[*].radius", "primitives[2].points[0].radius primitives[2].points[1].radius primitives[2].points[2].radius"},
		{"primitives[2].points[1].width", "primitives[2].points[1].width"},
		{"primitives[2].points[1].pos[0]", "primitives[2].points[1].pos[0]"},
		{"primitives[3].radius", "primitives[3].radius"},
		{"primitives[5].radius", "primitives[5].radius"},
		{"primitives[9].pos[1]", "primitives[9].pos[1]"},
	} {
		if got := strings.Join(paths(c.path), " "); got != c.want {
			t.Errorf("%s expands to %q, want %q", c.path, got, c.want)
		}
	}
	ps, _ := ResolveSculptParams(doc, data, "primitives[0].pos[1]")
	if p := ps[0]; p.Line != 5 || p.Value != "-0.2" || p.Get(doc) != -0.2 || p.Angle || p.Size {
		t.Errorf("param %+v", p)
	}
	ps, _ = ResolveSculptParams(doc, data, "primitives[1].rot[1]")
	if p := ps[0]; !p.Angle || p.Get(doc) != 0.5 {
		t.Errorf("rot param %+v", p)
	}
	ps, _ = ResolveSculptParams(doc, data, "primitives[1].radii[2]")
	ps[0].Set(doc, 0.45)
	if !ps[0].Size || doc.Primitives[1].Radii[2] != 0.45 {
		t.Errorf("radii param %+v sets %v", ps[0], doc.Primitives[1].Radii)
	}

	for _, c := range []struct{ path, want string }{
		{"primitives[0].color", "cannot be fitted on a sphere"},
		{"primitives[0].radii", "cannot be fitted on a sphere"},
		{"primitives[0].rot", "cannot be fitted on a sphere"},
		{"primitives[1].k", "does not write k"},
		{"primitives[10].pos", "out of range"},
		{"primitives[2].points[3].radius", "out of range"},
		{"primitives[0].pos[3]", "out of range"},
		{"primitives[0].radius[0]", "single number"},
		{"primitives[2].points[0].twist", "cannot be fitted"},
		{"primitives[2].points[2].pos", "snapped"},
		{"primitives[3].pos", "anchor the primitive's snap moves"},
		{"primitives[4].radius", "not a plain number"},
		{"primitives[6].radius", "alias"},
		{"primitives[7].radius", "merge key"},
		{"primitives[8].radius", "paint primitive"},
		{"primitives[9]#1.pos", "repeat's copy"},
		{"primitives[0].points[0].radius", "no points"},
		{"primitives.pos", "not a field path"},
	} {
		_, err := ResolveSculptParams(doc, data, c.path)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want one containing %q", c.path, err, c.want)
		}
	}
}

func TestSpliceSculptNumbersYAML(t *testing.T) {
	src := "# café: a comment with non-ASCII text\nversion: 1\nprimitives:\n  - {material: \"é\", shape: sphere, pos: [0.1, -0.2, 3], radius: 0.25}   # keep me\n  - shape: capsule\n    a: [0, 0, 0]\n    b: [1, 0, 0]\n    radius: 1e-1\n"
	doc := parseFitSrc(t, src)
	var params []SculptParam
	for _, path := range []string{"primitives[0].pos", "primitives[0].radius", "primitives[1].radius", "primitives[1].b[0]"} {
		ps, err := ResolveSculptParams(doc, []byte(src), path)
		if err != nil {
			t.Fatal(err)
		}
		params = append(params, ps...)
	}
	values := []float64{0.15, -0.2, 3, 0.3, 0.125, 1.5}
	out, err := SpliceSculptNumbers("t.sculpt.yaml", []byte(src), params, values)
	if err != nil {
		t.Fatal(err)
	}
	want := "# café: a comment with non-ASCII text\nversion: 1\nprimitives:\n  - {material: \"é\", shape: sphere, pos: [0.15, -0.2, 3], radius: 0.3}   # keep me\n  - shape: capsule\n    a: [0, 0, 0]\n    b: [1.5, 0, 0]\n    radius: 0.125\n"
	if string(out) != want {
		t.Errorf("spliced:\n%s\nwant:\n%s", out, want)
	}
}

func TestSpliceSculptNumbersJSON(t *testing.T) {
	src := "# Generated: a JSON sculpt.\n{\n \"version\": 1,\n \"primitives\": [\n  {\n   \"shape\": \"sphere\",\n   \"pos\": [\n    0,\n    0.5,\n    0\n   ],\n   \"radius\": 0.25\n  }\n ]\n}\n"
	doc := parseFitSrc(t, src)
	var params []SculptParam
	for _, path := range []string{"primitives[0].pos[1]", "primitives[0].radius"} {
		ps, err := ResolveSculptParams(doc, []byte(src), path)
		if err != nil {
			t.Fatal(err)
		}
		params = append(params, ps...)
	}
	out, err := SpliceSculptNumbers("t.sculpt.yaml", []byte(src), params, []float64{-0.0625, 0.3001})
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(strings.Replace(src, "    0.5,", "    -0.0625,", 1), "\"radius\": 0.25", "\"radius\": 0.3001", 1)
	if string(out) != want {
		t.Errorf("spliced:\n%s\nwant:\n%s", out, want)
	}
	if got := parseFitSrc(t, string(out)).Primitives[0].Radius; got != 0.3001 {
		t.Errorf("reads back radius %v", got)
	}
}

func TestFormatSculptNumber(t *testing.T) {
	for v, want := range map[float64]string{0: "0", 0.1: "0.1", -0.0625: "-0.0625", 1e-4: "0.0001", 12: "12", 1234.5678: "1234.5678"} {
		if got := FormatSculptNumber(v); got != want {
			t.Errorf("FormatSculptNumber(%v) = %q, want %q", v, got, want)
		}
	}
}

const fitNestedSrc = `version: 1
primitives:
  - shape: panel
    pos: [0, 1, 0]
    thickness: 0.004
    conform: 0.003
    wrap: [[0.1, 0], [0.12, -0.2]]
    outline: [[-0.1, 0], [0.1, 0], [0, 0.1]]
  - shape: tube
    radius: 0.002
    locks: {pos: [0, 0, 0], radii: [0.08, 0.09, 0.085], count: 4, length: [0.1, 0.2], flare: 0.2, sway: [0.01, 2]}
  - shape: tube
    points: [{pos: [0, 0, 0], radius: 0.01}, {pos: [1, 0, 0], radius: 0.01}]
    gather: {count: 6, depth: 0.01}
  - {shape: sphere, radius: 0.1}
`

// TestResolveSculptParamsNested checks the panel, locks and gather numbers kiln fit reaches by key and index: a vector expands to its components, a wrap's radius alone stays non-negative, Set writes through to the document, and a field the shape does not list or the file does not write is refused.
func TestResolveSculptParamsNested(t *testing.T) {
	doc := parseFitSrc(t, fitNestedSrc)
	data := []byte(fitNestedSrc)
	for _, c := range []struct{ path, want string }{
		{"primitives[0].pos", "primitives[0].pos[0] primitives[0].pos[1] primitives[0].pos[2]"},
		{"primitives[0].wrap[1]", "primitives[0].wrap[1][0] primitives[0].wrap[1][1]"},
		{"primitives[0].outline[2][1]", "primitives[0].outline[2][1]"},
		{"primitives[0].conform", "primitives[0].conform"},
		{"primitives[1].locks.length", "primitives[1].locks.length[0] primitives[1].locks.length[1]"},
		{"primitives[1].locks.radii[1]", "primitives[1].locks.radii[1]"},
		{"primitives[2].gather.depth", "primitives[2].gather.depth"},
	} {
		ps, err := ResolveSculptParams(doc, data, c.path)
		if err != nil {
			t.Fatalf("%s: %v", c.path, err)
		}
		var got []string
		for _, p := range ps {
			got = append(got, p.Path)
		}
		if g := strings.Join(got, " "); g != c.want {
			t.Errorf("%s expands to %q, want %q", c.path, g, c.want)
		}
	}
	ps, _ := ResolveSculptParams(doc, data, "primitives[0].wrap[1]")
	if !ps[0].Size || ps[1].Size || ps[0].Get(doc) != 0.12 || ps[1].Get(doc) != -0.2 || ps[0].Line != 7 {
		t.Errorf("wrap params %+v", ps)
	}
	ps[1].Set(doc, -0.25)
	if doc.Primitives[0].Wrap[1][1] != -0.25 {
		t.Errorf("setting wrap[1][1] left the wrap %v", doc.Primitives[0].Wrap)
	}
	ps, _ = ResolveSculptParams(doc, data, "primitives[1].locks.flare")
	if !ps[0].Angle || ps[0].Get(doc) != 0.2 {
		t.Errorf("flare param %+v", ps[0])
	}
	ps, _ = ResolveSculptParams(doc, data, "primitives[1].locks.length[1]")
	ps[0].Set(doc, 0.25)
	if !ps[0].Size || doc.Primitives[1].Locks.Length[1] != 0.25 {
		t.Errorf("length param %+v leaves locks.length %v", ps[0], doc.Primitives[1].Locks.Length)
	}
	ps, _ = ResolveSculptParams(doc, data, "primitives[0].conform")
	ps[0].Set(doc, 0.005)
	if *doc.Primitives[0].Conform != 0.005 {
		t.Errorf("conform is %v", *doc.Primitives[0].Conform)
	}
	// A wildcard path resolves each primitive in its own grammar, whichever shape comes first.
	for _, src := range []string{"version: 1\nprimitives:\n  - {shape: panel, pos: [0, 1, 0], thickness: 0.004, outline: [[0, 0], [0.1, 0], [0, 0.1]]}\n  - {shape: sphere, pos: [0, 2, 0], radius: 0.1}\n",
		"version: 1\nprimitives:\n  - {shape: sphere, pos: [0, 2, 0], radius: 0.1}\n  - {shape: panel, pos: [0, 1, 0], thickness: 0.004, outline: [[0, 0], [0.1, 0], [0, 0.1]]}\n"} {
		ps, err := ResolveSculptParams(parseFitSrc(t, src), []byte(src), "primitives[*].pos[1]")
		if err != nil || len(ps) != 2 || ps[0].Path != "primitives[0].pos[1]" || ps[1].Path != "primitives[1].pos[1]" {
			t.Errorf("primitives[*].pos[1] over a panel and a sphere gives %+v, %v", ps, err)
		}
	}
	for _, c := range []struct{ path, want string }{
		{"primitives[0].roll", "does not write roll"},
		{"primitives[0].wrap", "name one with its index"},
		{"primitives[0].wrap[2]", "out of range"},
		{"primitives[1].locks.crown", "does not write crown"},
		{"primitives[2].locks.length", "does not write locks"},
		{"primitives[3].locks.length", "cannot be fitted on a sphere"},
	} {
		_, err := ResolveSculptParams(doc, data, c.path)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want one containing %q", c.path, err, c.want)
		}
	}
}
