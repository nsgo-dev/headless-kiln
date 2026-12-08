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
  - {shape: box, pos: [0, 5, 0], size: [0.2, 0.2, 0.2], k: 0, sharp: true}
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
		{"primitives[11].pos", "out of range"},
		{"primitives[10].k", "sharp primitive"},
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
