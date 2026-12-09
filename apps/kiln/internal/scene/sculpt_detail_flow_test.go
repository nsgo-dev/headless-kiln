package scene

import (
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
)

// flowLayer compiles one detail layer written as YAML flow mapping body on the primitive prim of a sculpt, and returns the field.
func flowSculpt(t *testing.T, prim, layer string) *SculptField {
	t.Helper()
	return detailSculpt(t, fmt.Sprintf("version: 1\nresolution: 48\nprimitives:\n%s    detail:\n      - %s\n", prim, layer), 0)
}

// TestDetailAxisFlowStretches checks that noise and cracks following an axis flow change about stretch times more slowly along the axis than across it.
func TestDetailAxisFlowStretches(t *testing.T) {
	for _, typ := range []string{"fbm", "ridged", "cracks"} {
		f := flowSculpt(t, "  - shape: sphere\n    radius: 0.3\n", fmt.Sprintf("{type: %s, amplitude: 0.01, scale: 0.05, flow: {axis: [0, 0, 2]}, stretch: 6}", typ))
		c := f.prims[0].detail
		l := &c.layers[0]
		rng := rand.New(rand.NewPCG(2, 7))
		along, across := 0.0, 0.0
		const h = 0.004
		for range 4000 {
			p := [3]float64{rng.Float64() - 0.5, rng.Float64() - 0.5, rng.Float64() - 0.5}
			v := l.at(p, p[0], p[1], p[2], 1)
			along += math.Abs(l.at([3]float64{p[0], p[1], p[2] + h}, p[0], p[1], p[2]+h, 1) - v)
			across += math.Abs(l.at([3]float64{p[0] + h, p[1], p[2]}, p[0]+h, p[1], p[2], 1) - v)
		}
		if ratio := across / along; ratio < 3 || ratio > 12 {
			t.Errorf("%s: the pattern changes %.2f times faster across the flow than along it, want about the stretch, 6", typ, ratio)
		}
	}
}

// TestDetailTubeFlowFollowsTheBend checks that stripes along a curved tube's flow are bands across it: points at the same length along the centre line take the same value on every side of the tube, and the value repeats every scale along it.
func TestDetailTubeFlowFollowsTheBend(t *testing.T) {
	f := flowSculpt(t, "  - shape: tube\n    points:\n      - {pos: [0, 0, 0], radius: 0.05}\n      - {pos: [0.3, 0.1, 0], radius: 0.05}\n      - {pos: [0.4, 0.4, 0], radius: 0.05}\n", "{type: stripes, amplitude: 0.004, scale: 0.04, flow: {tube: true}}")
	cp := &f.prims[0]
	l := &cp.detail.layers[0]
	tb := cp.tube
	checked := 0
	for j := 2; j < len(tb.segs)-2; j += 3 {
		sg := &tb.segs[j]
		mid := vec3Add(sg.a, scale3(sg.ba, 0.5))
		tan := unit3(sg.ba)
		side := vec3Add(sg.sa, sg.sb)
		side = unit3(sub3(side, scale3(tan, dot3(side, tan))))
		bin := cross3(tan, side)
		want := math.Sin(2 * math.Pi * (l.arc[j] + 0.5*math.Sqrt(sg.b2)) / 0.04)
		for _, off := range [][3]float64{scale3(side, 0.05), scale3(side, -0.05), scale3(bin, 0.05), scale3(bin, -0.05)} {
			p := vec3Add(mid, off)
			lp := cp.detail.local(p[0], p[1], p[2])
			if got := l.at(lp, p[0], p[1], p[2], cp.detail.s); math.Abs(got-want) > 1e-6 {
				t.Fatalf("sub-segment %d, offset %v: stripes %v, want %v from the length along the centre line", j, off, got, want)
			}
			checked++
		}
	}
	if checked < 8 {
		t.Fatalf("checked only %d points", checked)
	}
	// Noise along a tube stretches along its centre line: around the bend the value changes faster across the tube than along it.
	g := flowSculpt(t, "  - shape: tube\n    points:\n      - {pos: [0, 0, 0], radius: 0.05}\n      - {pos: [0.3, 0.1, 0], radius: 0.05}\n      - {pos: [0.4, 0.4, 0], radius: 0.05}\n", "{type: fbm, amplitude: 0.004, scale: 0.03, flow: {tube: true}, stretch: 8}")
	gp := &g.prims[0]
	gl := &gp.detail.layers[0]
	along, across := 0.0, 0.0
	for j := range gp.tube.segs {
		sg := &gp.tube.segs[j]
		tan := unit3(sg.ba)
		side := unit3(vec3Add(sg.sa, sg.sb))
		for _, h := range []float64{0.2, 0.5, 0.8} {
			p := vec3Add(vec3Add(sg.a, scale3(sg.ba, h)), scale3(cross3(tan, side), 0.05))
			at := func(q [3]float64) float64 {
				lp := gp.detail.local(q[0], q[1], q[2])
				return gl.at(lp, q[0], q[1], q[2], gp.detail.s)
			}
			v := at(p)
			along += math.Abs(at(vec3Add(p, scale3(tan, 0.002))) - v)
			across += math.Abs(at(vec3Add(p, scale3(side, 0.002))) - v)
		}
	}
	if across < 3*along {
		t.Fatalf("noise along the tube changes %.3g along and %.3g across, want it stretched along the centre line", along, across)
	}
}

// TestDetailTowardFlowRings checks that stripes toward a point are rings about it: equal at equal distances from the point.
func TestDetailTowardFlowRings(t *testing.T) {
	f := flowSculpt(t, "  - shape: ellipsoid\n    pos: [0.1, 0.2, 0]\n    radii: [0.3, 0.2, 0.25]\n    rot: [0.3, 0.5, 0]\n", "{type: stripes, amplitude: 0.003, scale: 0.03, flow: {toward: [0.25, 0, 0]}}")
	c := f.prims[0].detail
	l := &c.layers[0]
	rng := rand.New(rand.NewPCG(4, 4))
	for range 200 {
		// A sculpt-space point at distance r from the flow's point, whose frame coordinates are lp.
		r := 0.05 + 0.3*rng.Float64()
		dir := unit3([3]float64{rng.NormFloat64(), rng.NormFloat64(), rng.NormFloat64()})
		lp := vec3Add(l.fdir, scale3(dir, r))
		if got, want := l.at(lp, 0, 0, 0, 1), math.Sin(2*math.Pi*r/0.03); math.Abs(got-want) > 1e-9 {
			t.Fatalf("stripes at distance %v from the point = %v, want %v", r, got, want)
		}
	}
}

// TestSculptDetailFlowMatchesDense checks that the sparse extraction of sculpts with flowing and cellular detail, on tubes, rotated and mirrored primitives, repeat copies and groups, gives exactly the dense sweep's mesh, and that the detail changes it.
func TestSculptDetailFlowMatchesDense(t *testing.T) {
	body := `version: 1
resolution: 40
mirror: x
groups:
  - name: g
%s
primitives:
  - shape: ellipsoid
    pos: [0, 0.2, 0]
    radii: [0.25, 0.2, 0.3]
    rot: [0.2, 0.4, 0]
%s
  - shape: tube
    from: [0.15, 0.2, 0.1]
    to: [0.5, 0.35, 0.3]
    bend: [0, 0.1, 0]
    radius: [[0, 0.05], [1, 0.02]]
%s
  - shape: box
    pos: [0, 0.45, 0]
    size: [0.2, 0.1, 0.2]
    group: g
  - shape: sphere
    pos: [0.1, 0, 0.25]
    radius: 0.06
    repeat: {count: 3, offset: [0, 0, -0.2], scale: 0.9}
%s
`
	gdet := "    detail:\n      - {type: cracks, amplitude: 0.006, scale: 0.05, flow: {toward: [0, 1, 0]}, stretch: 2}"
	edet := "    detail:\n      - {type: cracks, amplitude: 0.008, scale: 0.08, flow: {axis: [0, 1, 0]}}\n      - {type: ridged, amplitude: 0.004, scale: 0.05, flow: {toward: [0, 0, 0.4]}, stretch: 3, seed: 2}"
	tdet := "    detail:\n      - {type: stripes, amplitude: 0.003, scale: 0.03, flow: {tube: true}}\n      - {type: fbm, amplitude: 0.004, scale: 0.04, flow: {tube: true}, stretch: 8}"
	rdet := "    detail:\n      - {type: cracks, amplitude: 0.004, scale: 0.03}"
	f := detailSculpt(t, fmt.Sprintf(body, gdet, edet, tdet, rdet), 0)
	got, gotBox, gotErr := f.Polygonize()
	want, wantBox, _, wantErr := densePolygonize(f)
	if gotErr != nil || fmt.Sprint(gotErr) != fmt.Sprint(wantErr) || !reflect.DeepEqual(got, want) || gotBox != wantBox {
		t.Fatalf("sparse extraction (%v, %d vertices) differs from the dense sweep (%v, %d vertices)", gotErr, len(got.Positions), wantErr, len(want.Positions))
	}
	plain := detailSculpt(t, fmt.Sprintf(body, "", "", "", ""), 0)
	pm, _, err := plain.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	if reflect.DeepEqual(pm, got) {
		t.Fatal("the detail changed nothing")
	}
	// The mesh stays exactly symmetric across the mirror plane.
	pos := map[[3]float32]bool{}
	for _, p := range got.Positions {
		pos[[3]float32{p.X, p.Y, p.Z}] = true
	}
	for _, p := range got.Positions {
		if !pos[[3]float32{-p.X, p.Y, p.Z}] {
			t.Fatalf("vertex %v has no mirror image", p)
		}
	}
}

// TestSculptDetailFlowErrors checks every refused flow and stretch key, each on its own line.
func TestSculptDetailFlowErrors(t *testing.T) {
	sphere := "version: 1\nprimitives:\n  - shape: sphere\n    radius: 0.3\n    detail:\n"
	tube := "version: 1\nprimitives:\n  - shape: tube\n    from: [0, 0, 0]\n    to: [0.3, 0, 0]\n    radius: 0.05\n    detail:\n"
	group := "version: 1\ngroups:\n  - name: g\n    detail:\n"
	for _, c := range []struct {
		name, head, layer, field, msg string
	}{
		{"no flow kind", sphere, "      - {type: fbm, amplitude: 0.01, scale: 0.1, flow: {}}", "primitives[0].detail[0].flow", "exactly one of tube, axis and toward"},
		{"two flow kinds", sphere, "      - {type: fbm, amplitude: 0.01, scale: 0.1, flow: {axis: [0, 1, 0], toward: [0, 1, 0]}}", "primitives[0].detail[0].flow", "exactly one of"},
		{"tube flow off a tube", sphere, "      - {type: fbm, amplitude: 0.01, scale: 0.1, flow: {tube: true}}", "primitives[0].detail[0].flow.tube", "only a tube primitive"},
		{"zero axis", sphere, "      - {type: fbm, amplitude: 0.01, scale: 0.1, flow: {axis: [0, 0, 0]}}", "primitives[0].detail[0].flow.axis", "zero length"},
		{"stretch without flow", sphere, "      - {type: fbm, amplitude: 0.01, scale: 0.1, stretch: 4}", "primitives[0].detail[0].stretch", "needs a flow"},
		{"stretch on stripes", tube, "      - {type: stripes, amplitude: 0.01, scale: 0.1, flow: {tube: true}, stretch: 4}", "primitives[0].detail[0].stretch", "nothing to stretch"},
		{"stretch out of range", tube, "      - {type: fbm, amplitude: 0.01, scale: 0.1, flow: {tube: true}, stretch: 0.5}", "primitives[0].detail[0].stretch", "between 1 and 16"},
		{"stripes dir and flow", sphere, "      - {type: stripes, amplitude: 0.01, scale: 0.1, dir: [1, 0, 0], flow: {axis: [0, 1, 0]}}", "primitives[0].detail[0].dir", "not both"},
		{"cracks dir", sphere, "      - {type: cracks, amplitude: 0.01, scale: 0.1, dir: [1, 0, 0]}", "primitives[0].detail[0].dir", "not cracks"},
		{"group tube flow", group, "      - {type: fbm, amplitude: 0.01, scale: 0.1, flow: {tube: true}}", "groups[0].detail[0].flow.tube", "only a tube primitive"},
	} {
		t.Run(c.name, func(t *testing.T) {
			body := c.head + c.layer + "\n"
			if c.head == group {
				body += "primitives:\n  - {shape: sphere, radius: 0.3, group: g}\n"
			}
			data := []byte(body)
			doc, ds := ParseSculpt("t.sculpt.yaml", data)
			if len(ds) > 0 {
				t.Fatalf("parse: %v", ds)
			}
			_, err := CompileSculpt(doc, 0)
			if err == nil {
				t.Fatal("compiled")
			}
			d := SculptDiagnostic("t.sculpt.yaml", data, err)
			if d.Field != c.field || !strings.Contains(d.Message, c.msg) || d.Line < 4 {
				t.Fatalf("got %s (field %q, line %d), want field %q mentioning %q", d.Message, d.Field, d.Line, c.field, c.msg)
			}
		})
	}
}
