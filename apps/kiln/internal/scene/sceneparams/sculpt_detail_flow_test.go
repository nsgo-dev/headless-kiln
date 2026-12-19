package sceneparams

import (
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// flowLayer compiles one detail layer written as YAML flow mapping body on the primitive prim of a sculpt, and returns the field.
func flowSculpt(t *testing.T, prim, layer string) *sceneclothedit2.SculptField {
	t.Helper()
	return detailSculpt(t, fmt.Sprintf("version: 1\nresolution: 48\nprimitives:\n%s    detail:\n      - %s\n", prim, layer), 0)
}

// TestDetailAxisFlowStretches checks that noise and cracks following an axis flow change about stretch times more slowly along the axis than across it.
func TestDetailAxisFlowStretches(t *testing.T) {
	for _, typ := range []string{"fbm", "ridged", "cracks"} {
		f := flowSculpt(t, "  - shape: sphere\n    radius: 0.3\n", fmt.Sprintf("{type: %s, amplitude: 0.01, scale: 0.05, flow: {axis: [0, 0, 2]}, stretch: 6}", typ))
		c := f.Prims[0].Detail
		l := &c.Layers[0]
		rng := rand.New(rand.NewPCG(2, 7))
		along, across := 0.0, 0.0
		const h = 0.004
		for range 4000 {
			p := [3]float64{rng.Float64() - 0.5, rng.Float64() - 0.5, rng.Float64() - 0.5}
			v := l.At(p, p[0], p[1], p[2], 1)
			along += math.Abs(l.At([3]float64{p[0], p[1], p[2] + h}, p[0], p[1], p[2]+h, 1) - v)
			across += math.Abs(l.At([3]float64{p[0] + h, p[1], p[2]}, p[0]+h, p[1], p[2], 1) - v)
		}
		if ratio := across / along; ratio < 3 || ratio > 12 {
			t.Errorf("%s: the pattern changes %.2f times faster across the flow than along it, want about the stretch, 6", typ, ratio)
		}
	}
}

// TestDetailTubeFlowFollowsTheBend checks that stripes along a curved tube's flow are bands across it: points at the same length along the centre line take the same value on every side of the tube, and the value repeats every scale along it.
func TestDetailTubeFlowFollowsTheBend(t *testing.T) {
	f := flowSculpt(t, "  - shape: tube\n    points:\n      - {pos: [0, 0, 0], radius: 0.05}\n      - {pos: [0.3, 0.1, 0], radius: 0.05}\n      - {pos: [0.4, 0.4, 0], radius: 0.05}\n", "{type: stripes, amplitude: 0.004, scale: 0.04, flow: {tube: true}}")
	cp := &f.Prims[0]
	l := &cp.Detail.Layers[0]
	tb := cp.Tube
	checked := 0
	for j := 2; j < len(tb.Segs)-2; j += 3 {
		sg := &tb.Segs[j]
		mid := scenecore3.Vec3Add(sg.A, scenesculpt.Scale3(sg.Ba, 0.5))
		tan := scenesculpt.Unit3(sg.Ba)
		side := scenecore3.Vec3Add(sg.Sa, sg.Sb)
		side = scenesculpt.Unit3(scenecore3.Sub3(side, scenesculpt.Scale3(tan, scenecore3.Dot3(side, tan))))
		bin := scenecore3.Cross3(tan, side)
		want := math.Sin(2 * math.Pi * (l.Arc[j] + 0.5*math.Sqrt(sg.B2)) / 0.04)
		for _, off := range [][3]float64{scenesculpt.Scale3(side, 0.05), scenesculpt.Scale3(side, -0.05), scenesculpt.Scale3(bin, 0.05), scenesculpt.Scale3(bin, -0.05)} {
			p := scenecore3.Vec3Add(mid, off)
			lp := cp.Detail.Local(p[0], p[1], p[2])
			if got := l.At(lp, p[0], p[1], p[2], cp.Detail.S); math.Abs(got-want) > 1e-6 {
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
	gp := &g.Prims[0]
	gl := &gp.Detail.Layers[0]
	along, across := 0.0, 0.0
	for j := range gp.Tube.Segs {
		sg := &gp.Tube.Segs[j]
		tan := scenesculpt.Unit3(sg.Ba)
		side := scenesculpt.Unit3(scenecore3.Vec3Add(sg.Sa, sg.Sb))
		for _, h := range []float64{0.2, 0.5, 0.8} {
			p := scenecore3.Vec3Add(scenecore3.Vec3Add(sg.A, scenesculpt.Scale3(sg.Ba, h)), scenesculpt.Scale3(scenecore3.Cross3(tan, side), 0.05))
			at := func(q [3]float64) float64 {
				lp := gp.Detail.Local(q[0], q[1], q[2])
				return gl.At(lp, q[0], q[1], q[2], gp.Detail.S)
			}
			v := at(p)
			along += math.Abs(at(scenecore3.Vec3Add(p, scenesculpt.Scale3(tan, 0.002))) - v)
			across += math.Abs(at(scenecore3.Vec3Add(p, scenesculpt.Scale3(side, 0.002))) - v)
		}
	}
	if across < 3*along {
		t.Fatalf("noise along the tube changes %.3g along and %.3g across, want it stretched along the centre line", along, across)
	}
}

// TestDetailTowardFlowRings checks that stripes toward a point are rings about it: equal at equal distances from the point.
func TestDetailTowardFlowRings(t *testing.T) {
	f := flowSculpt(t, "  - shape: ellipsoid\n    pos: [0.1, 0.2, 0]\n    radii: [0.3, 0.2, 0.25]\n    rot: [0.3, 0.5, 0]\n", "{type: stripes, amplitude: 0.003, scale: 0.03, flow: {toward: [0.25, 0, 0]}}")
	c := f.Prims[0].Detail
	l := &c.Layers[0]
	rng := rand.New(rand.NewPCG(4, 4))
	for range 200 {
		// A sculpt-space point at distance r from the flow's point, whose frame coordinates are lp.
		r := 0.05 + 0.3*rng.Float64()
		dir := scenesculpt.Unit3([3]float64{rng.NormFloat64(), rng.NormFloat64(), rng.NormFloat64()})
		lp := scenecore3.Vec3Add(l.Fdir, scenesculpt.Scale3(dir, r))
		if got, want := l.At(lp, 0, 0, 0, 1), math.Sin(2*math.Pi*r/0.03); math.Abs(got-want) > 1e-9 {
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
