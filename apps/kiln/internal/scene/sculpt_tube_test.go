package scene

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// compileOne compiles a sculpt of the given primitives at resolution res.
func compileOne(t *testing.T, res int, prims ...SculptPrimitive) *SculptField {
	t.Helper()
	doc := SculptDoc{Version: SculptVersion, Resolution: res, Primitives: prims}
	f, err := CompileSculpt(&doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// meshGenus is the genus of a closed, connected triangle mesh, from its Euler characteristic V - E + F = 2 - 2g over the vertices its triangles use.
func meshGenus(m render3d.Mesh) int {
	used := map[uint32]bool{}
	edges := map[[2]uint32]bool{}
	for t := 0; t+2 < len(m.Indices); t += 3 {
		for k := range 3 {
			a, b := m.Indices[t+k], m.Indices[t+(k+1)%3]
			used[a] = true
			if a > b {
				a, b = b, a
			}
			edges[[2]uint32{a, b}] = true
		}
	}
	chi := len(used) - len(edges) + len(m.Indices)/3
	return (2 - chi) / 2
}

// TestSculptTubeTwoPointsIsRoundCone checks that a two-point round tube is one sub-segment whose distance is, at 10,000 random points, the capsule's when its radii are equal and, when it tapers, the round cone's: the distance to the union of the balls swept from one end to the other, found by brute force over 4,000 of them, outside the tube.
func TestSculptTubeTwoPointsIsRoundCone(t *testing.T) {
	a, b := [3]float64{0.1, -0.2, 0.3}, [3]float64{-0.4, 0.5, 0.2}
	f := compileOne(t, 24,
		SculptPrimitive{Shape: "tube", Points: []SculptTubePoint{{Pos: a, Radius: 0.08}, {Pos: b, Radius: 0.08}}},
		SculptPrimitive{Shape: "capsule", A: a, B: b, Radius: 0.08},
		SculptPrimitive{Shape: "tube", Points: []SculptTubePoint{{Pos: a, Radius: 0.12}, {Pos: b, Radius: 0.03}}},
	)
	tube, capsule, cone := &f.prims[0], &f.prims[1], &f.prims[2]
	if n, m := len(tube.tube.segs), len(cone.tube.segs); n != 1 || m != 1 {
		t.Fatalf("straight two-point tubes have %d and %d sub-segments, want 1", n, m)
	}
	swept := func(x, y, z float64) float64 {
		d := math.Inf(1)
		for k := range 4001 {
			h := float64(k) / 4000
			c := [3]float64{a[0] + (b[0]-a[0])*h, a[1] + (b[1]-a[1])*h, a[2] + (b[2]-a[2])*h}
			d = math.Min(d, math.Sqrt(sq(x-c[0])+sq(y-c[1])+sq(z-c[2]))-(0.12+(0.03-0.12)*h))
		}
		return d
	}
	rng := rand.New(rand.NewPCG(1, 1))
	for n := range 10000 {
		x, y, z := rng.Float64()*2-1, rng.Float64()*2-1, rng.Float64()*2-1
		if dt, dc := evalPrim(tube, x, y, z), evalPrim(capsule, x, y, z); math.Abs(dt-dc) > 1e-12 {
			t.Fatalf("at (%v, %v, %v) the tube gives %v, the capsule %v", x, y, z, dt, dc)
		}
		if n%10 != 0 {
			continue
		}
		if dt := evalPrim(cone, x, y, z); dt > 0 {
			if ds := swept(x, y, z); math.Abs(dt-ds) > 1e-5 {
				t.Fatalf("at (%v, %v, %v) the tapered tube gives %v, the swept balls %v", x, y, z, dt, ds)
			}
		}
	}
}

// TestSculptTubeTaperHasNoRidges checks that a straight tube through four evenly spaced points whose radius tapers linearly is exactly one round cone, the two-point tube from its first point to its last: each sub-segment meets the next tangent to the ball at their shared end, where a radius lerped along each sub-segment left that ball standing proud of the thinner sub-segment after it, a ridge round the tube at every joint.
func TestSculptTubeTaperHasNoRidges(t *testing.T) {
	var pts []SculptTubePoint
	for k := range 4 {
		pts = append(pts, SculptTubePoint{Pos: [3]float64{0.1 * float64(k), 0, 0}, Radius: 0.08 - 0.02*float64(k)})
	}
	f := compileOne(t, 24,
		SculptPrimitive{Shape: "tube", Points: pts},
		SculptPrimitive{Shape: "tube", Points: []SculptTubePoint{pts[0], pts[3]}},
	)
	chain, cone := &f.prims[0], &f.prims[1]
	if n := len(chain.tube.segs); n < 3 {
		t.Fatalf("the four-point tube has %d sub-segments, want at least 3", n)
	}
	rng := rand.New(rand.NewPCG(5, 9))
	for range 10000 {
		x, y, z := rng.Float64()*0.5-0.1, rng.Float64()*0.3-0.15, rng.Float64()*0.3-0.15
		if dc, d1 := evalPrim(chain, x, y, z), evalPrim(cone, x, y, z); math.Abs(dc-d1) > 1e-9 {
			t.Fatalf("at (%v, %v, %v) the four-point tube gives %v, one round cone %v", x, y, z, dc, d1)
		}
	}
}

// TestSculptTubeClosedTorus checks a closed tube of constant radius through twelve points on a circle against a torus: every vertex lies within 0.3 voxel of the analytic torus, the mesh is closed and has genus 1, while an open S-curve has genus 0. A Catmull-Rom spline through points on a circle is not the circle: midway between four of them it cuts about 12% inside the circle, between twelve about 0.17%, under 0.1 voxel here.
func TestSculptTubeClosedTorus(t *testing.T) {
	const bigR, r = 0.5, 0.1
	var pts []SculptTubePoint
	for k := range 12 {
		a := float64(k) * math.Pi / 6
		pts = append(pts, SculptTubePoint{Pos: [3]float64{bigR * math.Cos(a), 0, bigR * math.Sin(a)}, Radius: r})
	}
	f := compileOne(t, 64, SculptPrimitive{Shape: "tube", Points: pts, Closed: true})
	m, _, err := f.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	var worst float64
	for _, p := range m.Positions {
		q := math.Hypot(float64(p.X), float64(p.Z)) - bigR
		worst = math.Max(worst, math.Abs(math.Hypot(q, float64(p.Y))-r))
	}
	if worst > 0.3*f.voxel {
		t.Errorf("a vertex lies %.3g m (%.2f voxels) from the torus, want within 0.3 voxel", worst, worst/f.voxel)
	}
	if b, nm := countOpenEdges(m.Indices); b != 0 || nm != 0 {
		t.Fatalf("the ring has %d boundary and %d non-manifold edges", b, nm)
	}
	if g := meshGenus(m); g != 1 {
		t.Errorf("the closed ring has genus %d, want 1", g)
	}
	t.Logf("worst vertex %.2f voxels from the torus", worst/f.voxel)

	s := compileOne(t, 48, SculptPrimitive{Shape: "tube", Points: []SculptTubePoint{
		{Pos: [3]float64{0, 0, 0}, Radius: 0.05},
		{Pos: [3]float64{0.2, 0.3, 0}, Radius: 0.04},
		{Pos: [3]float64{-0.1, 0.6, 0.1}, Radius: 0.04},
		{Pos: [3]float64{0.1, 0.9, 0}, Radius: 0.02},
	}})
	sm, _, err := s.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	if g := meshGenus(sm); g != 0 {
		t.Errorf("the open S-curve has genus %d, want 0", g)
	}
}

// TestSculptTubeFlatRibbon checks a straight flat ribbon: its section is a stadium 2*(width+radius) across and 2*radius thick, so it keeps that thickness out to its rounded edges.
func TestSculptTubeFlatRibbon(t *testing.T) {
	const w, r = 0.05, 0.005
	up := [3]float64{0, 1, 0}
	f := compileOne(t, 160, SculptPrimitive{Shape: "tube", Up: &up, Points: []SculptTubePoint{
		{Pos: [3]float64{0, 0, 0}, Radius: r, Width: w},
		{Pos: [3]float64{0, 0, 0.3}, Radius: r, Width: w},
	}})
	m, box, err := f.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	across, thick := float64(box.Max.X-box.Min.X), float64(box.Max.Y-box.Min.Y)
	if math.Abs(across-2*(w+r)) > f.voxel || math.Abs(thick-2*r) > f.voxel {
		t.Errorf("the ribbon is %.4g m across and %.4g m thick, want %.4g and %.4g within a voxel of %.3g m", across, thick, 2*(w+r), 2*r, f.voxel)
	}
	// Near its edge the ribbon is still as thick as in the middle: an ellipsoid would be thinning to nothing there.
	var edgeThick float64
	for _, p := range m.Positions {
		if math.Abs(float64(p.X)) > w*0.9 && math.Abs(float64(p.X)) < w && p.Z > 0.1 && p.Z < 0.2 {
			edgeThick = math.Max(edgeThick, 2*math.Abs(float64(p.Y)))
		}
	}
	if math.Abs(edgeThick-2*r) > f.voxel/2 {
		t.Errorf("the ribbon is %.4g m thick near its edge, want %.4g", edgeThick, 2*r)
	}
}

// TestSculptTubeFrameContinuity checks the side vectors along a twisted helix: each is perpendicular to its sub-segment's centre line, and neighbouring sub-segments' side vectors agree to a dot product above 0.99, with no flips; on a closed loop the seam's side vectors meet.
func TestSculptTubeFrameContinuity(t *testing.T) {
	var helix []SculptTubePoint
	for k := range 24 {
		a := float64(k) * math.Pi / 4
		helix = append(helix, SculptTubePoint{Pos: [3]float64{0.3 * math.Cos(a), 0.05 * float64(k), 0.3 * math.Sin(a)}, Radius: 0.02, Width: 0.04, Twist: 0.2 * float64(k)})
	}
	var loop []SculptTubePoint
	for k := range 7 {
		a := float64(k) * 2 * math.Pi / 7
		loop = append(loop, SculptTubePoint{Pos: [3]float64{0.4 * math.Cos(a), 0.1 * math.Sin(3*a), 0.4 * math.Sin(a)}, Radius: 0.02, Width: 0.03})
	}
	for _, c := range []struct {
		name   string
		pts    []SculptTubePoint
		closed bool
	}{{"helix", helix, false}, {"loop", loop, true}} {
		f := compileOne(t, 24, SculptPrimitive{Shape: "tube", Points: c.pts, Closed: c.closed})
		segs := f.prims[0].tube.segs
		minDot := 1.0
		for k := range segs {
			s := &segs[k]
			if d := math.Abs(dot3(unit3(s.ba), s.sa)); d > 0.05 {
				t.Errorf("%s: sub-segment %d's side vector is %.3f off perpendicular to it", c.name, k, d)
			}
			if k > 0 {
				minDot = math.Min(minDot, dot3(segs[k-1].sa, s.sa))
			}
		}
		if minDot <= 0.99 {
			t.Errorf("%s: neighbouring side vectors agree only to %.4f, want > 0.99", c.name, minDot)
		}
		if c.closed {
			if d := dot3(segs[len(segs)-1].sb, segs[0].sa); d < 0.999999 {
				t.Errorf("%s: the seam's side vectors meet at a dot product of %v, want 1", c.name, d)
			}
		}
		t.Logf("%s: %d sub-segments, neighbouring side vectors agree to %.5f", c.name, len(segs), minDot)
	}
}

// TestSculptTubeIntervalSound checks a tube's interval bound over random tubes, balls and points, and that the chunk-skipping evaluation is exactly the minimum over every sub-segment.
func TestSculptTubeIntervalSound(t *testing.T) {
	rng := rand.New(rand.NewPCG(21, 8))
	for n := range 150 {
		p := randomTube(rng, SculptPrimitive{Shape: "tube"})
		if rng.IntN(2) == 0 {
			p.Rot = [3]float64{rng.Float64()*6 - 3, rng.Float64()*6 - 3, rng.Float64()*6 - 3}
		}
		f, err := CompileSculpt(&SculptDoc{Version: SculptVersion, Resolution: 24, Primitives: []SculptPrimitive{p}}, 0)
		if err != nil {
			t.Fatalf("tube %d: %v", n, err)
		}
		cp := &f.prims[0]
		for range 20 {
			c := [3]float64{rng.Float64()*3 - 1.5, rng.Float64()*3 - 1.5, rng.Float64()*3 - 1.5}
			r := []float64{0.002, 0.02, 0.1, 0.5}[rng.IntN(4)]
			lo, hi := primInterval(cp, c[0], c[1], c[2], r)
			for range 20 {
				d := [3]float64{rng.NormFloat64(), rng.NormFloat64(), rng.NormFloat64()}
				s := r * math.Cbrt(rng.Float64()) / norm3(d)
				x, y, z := c[0]+d[0]*s, c[1]+d[1]*s, c[2]+d[2]*s
				v := evalPrim(cp, x, y, z)
				if v < lo || v > hi {
					t.Fatalf("tube %d: distance %v outside its bound [%v, %v] in the ball of radius %v about %v", n, v, lo, hi, r, c)
				}
				brute := math.Inf(1)
				for j := range cp.tube.segs {
					brute = math.Min(brute, cp.tube.segs[j].dist(x, y, z))
				}
				if v != brute {
					t.Fatalf("tube %d: the chunked distance %v differs from the minimum over every sub-segment %v", n, v, brute)
				}
			}
		}
	}
}

// tubeSculptYAML is a sculpt with a body, a tapered S-curved tail tube and a flat leaf ribbon, with bones for the skin test.
const tubeSculptYAML = `version: 1
name: tailed
resolution: 40
smoothness: 0.04
color: '#6e8c78'
bones:
  - name: body
    head: [0, 0.2, 0]
    tail: [0, 0.5, 0]
  - name: tail
    parent: body
    head: [0, 0.3, -0.2]
    tail: [0, 0.5, -0.7]
primitives:
  - shape: ellipsoid
    pos: [0, 0.35, 0]
    radii: [0.2, 0.2, 0.3]
    bone: body
  - shape: tube
    bone: tail
    color: '#c08040'
    points:
      - {pos: [0, 0.3, -0.2], radius: 0.08}
      - {pos: [0.1, 0.4, -0.45], radius: 0.05, twist: 0.4}
      - {pos: [-0.05, 0.55, -0.65], radius: 0.01}
  - shape: tube
    up: [0, 1, 0]
    points:
      - {pos: [0, 0.55, 0], radius: 0.01}
      - {pos: [0, 0.7, 0.1], radius: 0.008, width: 0.06}
      - {pos: [0, 0.75, 0.3], radius: 0.006, width: 0}
`

// buildTubeGLB parses, compiles, polygonises, paints and skins tubeSculptYAML as kiln sculpt does and returns the scene and its .glb bytes.
func buildTubeGLB(t *testing.T) (*Scene, []byte) {
	t.Helper()
	doc, ds := ParseSculpt("tailed.sculpt.yaml", []byte(tubeSculptYAML))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	f, err := CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	m, _, err := f.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	sc := WrapSculptAsScene(doc.Name, []scenemodel.Part{{Mesh: m, Material: f.BaseMaterial()}})
	if _, err := PaintSculpt(sc, f, math3d.Mat4Identity(), true); err != nil {
		t.Fatal(err)
	}
	if _, err := SkinSculpt(sc, f, math3d.Mat4Identity()); err != nil {
		t.Fatal(err)
	}
	data, err := EncodeGLBFull(sc.Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	return sc, data
}

// TestSculptTubeDeterministicSkinned checks that a sculpt with tubes gives the same .glb bytes twice, and that a tube bound to a bone skins as any primitive does: normalised weights, the tail's tip following its bone, and kiln inspect -skins finding nothing wrong.
func TestSculptTubeDeterministicSkinned(t *testing.T) {
	sc, a := buildTubeGLB(t)
	_, b := buildTubeGLB(t)
	if !bytes.Equal(a, b) {
		t.Fatal("two builds of the same sculpt give different .glb bytes")
	}
	skins := Skins(sc)
	if len(skins) != 1 || skins[0].Weights != (SkinWeightLog{}) {
		t.Fatalf("skins = %+v, want one skin with clean weights", skins)
	}
	tipFollowsTail := 0
	for _, p := range sc.Built.Drawables[0].Parts {
		for v, pos := range p.Mesh.Positions {
			w := p.Skin.Weights[v]
			if s := w.X + w.Y + w.Z + w.W; math.Abs(float64(s)-1) > 1e-5 {
				t.Fatalf("vertex %d weights %v sum to %v", v, w, s)
			}
			if pos.Z < -0.55 && boneWeight(&p, v, 1) > 0.99 {
				tipFollowsTail++
			}
		}
	}
	if tipFollowsTail == 0 {
		t.Error("no vertex at the tail's tip follows the tail bone")
	}
}

// TestSculptTubeThinTipInfo checks that an open tube tapering to a fine tip is reported as one sculpt-thin-feature info, not a warning, while a tube thin throughout is a warning.
func TestSculptTubeThinTipInfo(t *testing.T) {
	doc, ds := ParseSculpt("tailed.sculpt.yaml", []byte(tubeSculptYAML))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	f, err := CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := SculptThinDiagnostics("tailed.sculpt.yaml", []byte(tubeSculptYAML), f)
	// The tail tapers to 2 cm at its tip, under two voxels of about 2.5 cm; the leaf is 2 cm thick throughout, a warning.
	var infos, warnings []diag.Diagnostic
	for _, d := range got {
		switch d.Severity {
		case diag.Info:
			infos = append(infos, d)
		case diag.Warning:
			warnings = append(warnings, d)
		}
	}
	if len(infos) != 1 || infos[0].Field != "primitives[1]" || infos[0].Line != 19 || !strings.Contains(infos[0].Message, "last point") {
		t.Errorf("infos = %+v, want one on primitives[1] (line 19) about its last point", infos)
	}
	if len(warnings) != 1 || warnings[0].Field != "primitives[2]" {
		t.Errorf("warnings = %+v, want one on primitives[2]", warnings)
	}
}

// TestSculptTubeErrors checks every tube validation error: each is a field error on its own key, placed on its line.
func TestSculptTubeErrors(t *testing.T) {
	const head = "version: 1\nprimitives:\n"
	for _, c := range []struct {
		name, body, field string
		line              int
	}{
		{"one point", "  - shape: tube\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n", "primitives[0].points", 4},
		{"coincident points", "  - shape: tube\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [0, 0, 0.0000001], radius: 0.1}\n", "primitives[0].points[1].pos", 6},
		{"closed coincident", "  - shape: tube\n    closed: true\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [1, 0, 0], radius: 0.1}\n      - {pos: [0, 1, 0], radius: 0.1}\n      - {pos: [0, 0, 0], radius: 0.1}\n", "primitives[0].points[3].pos", 9},
		{"negative radius", "  - shape: tube\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [1, 0, 0], radius: -0.1}\n", "primitives[0].points[1].radius", 6},
		{"negative width", "  - shape: tube\n    points:\n      - {pos: [0, 0, 0], radius: 0.1, width: -1}\n      - {pos: [1, 0, 0], radius: 0.1}\n", "primitives[0].points[0].width", 5},
		{"infinite width", "  - shape: tube\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [1, 0, 0], radius: 0.1, width: .inf}\n", "primitives[0].points[1].width", 6},
		{"no volume", "  - shape: tube\n    points:\n      - {pos: [0, 0, 0]}\n      - {pos: [1, 0, 0]}\n", "primitives[0].points", 4},
		{"zero up", "  - shape: tube\n    up: [0, 0, 0]\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [1, 0, 0], radius: 0.1}\n", "primitives[0].up", 4},
		{"parallel up", "  - shape: tube\n    up: [2, 0, 0]\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [1, 0, 0], radius: 0.1}\n", "primitives[0].up", 4},
		{"closed two points", "  - shape: tube\n    closed: true\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [1, 0, 0], radius: 0.1}\n", "primitives[0].closed", 4},
		{"pos on a tube", "  - shape: tube\n    pos: [1, 0, 0]\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [1, 0, 0], radius: 0.1}\n", "primitives[0].pos", 4},
		{"radius on a tube", "  - shape: tube\n    radius: 0.1\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [1, 0, 0], radius: 0.1}\n", "primitives[0].radius", 4},
		{"a on a tube", "  - shape: tube\n    a: [1, 0, 0]\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [1, 0, 0], radius: 0.1}\n", "primitives[0].a", 4},
		{"radii on a tube", "  - shape: tube\n    radii: [1, 1, 1]\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [1, 0, 0], radius: 0.1}\n", "primitives[0].radii", 4},
		{"points on a sphere", "  - shape: sphere\n    radius: 0.1\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n", "primitives[0].points", 5},
		{"up on a capsule", "  - shape: capsule\n    a: [0, 0, 0]\n    b: [1, 0, 0]\n    radius: 0.1\n    up: [0, 1, 0]\n", "primitives[0].up", 7},
		{"closed on a box", "  - shape: box\n    size: [1, 1, 1]\n    closed: true\n", "primitives[0].closed", 5},
		// A key is refused when the file sets it, even to its zero value.
		{"zero pos on a tube", "  - shape: tube\n    pos: [0, 0, 0]\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [1, 0, 0], radius: 0.1}\n", "primitives[0].pos", 4},
		{"zero radius on a tube", "  - shape: tube\n    radius: 0\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [1, 0, 0], radius: 0.1}\n", "primitives[0].radius", 4},
		{"empty points on a sphere", "  - shape: sphere\n    radius: 0.2\n    points: []\n", "primitives[0].points", 5},
		{"closed false on a sphere", "  - shape: sphere\n    radius: 0.2\n    closed: false\n", "primitives[0].closed", 5},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := []byte(head + c.body)
			doc, ds := ParseSculpt("t.sculpt.yaml", data)
			if len(ds) > 0 {
				t.Fatal(ds)
			}
			_, err := CompileSculpt(doc, 0)
			var fe *SculptFieldError
			if !errors.As(err, &fe) || fe.Field != c.field {
				t.Fatalf("error = %v, want a field error on %s", err, c.field)
			}
			if d := SculptDiagnostic("t.sculpt.yaml", data, err); d.Line != c.line {
				t.Errorf("%s is placed on line %d, want %d", c.field, d.Line, c.line)
			}
		})
	}

	// With rot set, the up a parallel-up error suggests is perpendicular to the tube as the file writes it, so feeding it back compiles.
	rotUp := head + "  - shape: tube\n    rot: [-1.5707963267948966, -1.5707963267948966, 1.5707963267948966]\n    up: %s\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [1, 0, 0], radius: 0.1}\n"
	rdoc, ds := ParseSculpt("t.sculpt.yaml", []byte(fmt.Sprintf(rotUp, "[1, 0, 0]")))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	_, err := CompileSculpt(rdoc, 0)
	var ufe *SculptFieldError
	if !errors.As(err, &ufe) || ufe.Field != "primitives[0].up" {
		t.Fatalf("rotated parallel up: error %v, want a field error on primitives[0].up", err)
	}
	m := regexp.MustCompile(`such as (\[[^\]]*\])`).FindStringSubmatch(ufe.Msg)
	if m == nil {
		t.Fatalf("rotated parallel up: %q names no perpendicular", ufe.Msg)
	}
	if m[1] == "[1, 0, 0]" {
		t.Fatalf("rotated parallel up suggests the up already written: %q", ufe.Msg)
	}
	if rdoc, ds = ParseSculpt("t.sculpt.yaml", []byte(fmt.Sprintf(rotUp, m[1]))); len(ds) > 0 {
		t.Fatal(ds)
	}
	if _, err := CompileSculpt(rdoc, 0); err != nil {
		t.Errorf("the suggested up %s does not compile: %v", m[1], err)
	}

	// More than 256 points, and more sub-segments than the sculpt may have.
	many := make([]SculptTubePoint, SculptTubeMaxPoints+1)
	for j := range many {
		many[j] = SculptTubePoint{Pos: [3]float64{float64(j), 0, 0}, Radius: 0.1}
	}
	if _, err := CompileSculpt(&SculptDoc{Version: 1, Primitives: []SculptPrimitive{{Shape: "tube", Points: many}}}, 0); err == nil || !strings.Contains(err.Error(), "primitives[0].points: a tube needs 2 to 256 points") {
		t.Errorf("257 points: error %v", err)
	}
	var zigzag []SculptTubePoint
	for j := range 256 {
		zigzag = append(zigzag, SculptTubePoint{Pos: [3]float64{float64(j) * 0.1, float64(j%2) * 0.1, 0}, Radius: 0.01, Twist: float64(j%2) * 6})
	}
	doc := SculptDoc{Version: 1}
	for range 4 {
		doc.Primitives = append(doc.Primitives, SculptPrimitive{Shape: "tube", Points: zigzag})
	}
	var fe *SculptFieldError
	if _, err := CompileSculpt(&doc, 0); !errors.As(err, &fe) || !strings.HasSuffix(fe.Field, ".points") || !strings.Contains(fe.Msg, "65536") {
		t.Errorf("too many sub-segments: error %v, want a field error on a tube's points naming the limit", err)
	}
}
