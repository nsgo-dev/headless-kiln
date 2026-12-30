package authorsolidify

import (
	"math"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// flatMesh builds a flat-shaded mesh of polygons, each a loop of points counter-clockwise from outside.
func flatMesh(polys ...[]math3d.Vec3) render3d.Mesh {
	var m render3d.Mesh
	for _, p := range polys {
		base := uint32(len(m.Positions))
		var n [3]float64
		for i := range p {
			a, b := p[i], p[(i+1)%len(p)]
			c := authormeshchair.Cross64(posOf(a), posOf(b))
			n = vec3Add64(n, c)
		}
		n, _ = vec3Norm64(n)
		for _, v := range p {
			m.Positions = append(m.Positions, v)
			m.Normals = append(m.Normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
		}
		for i := 1; i+1 < len(p); i++ {
			m.Indices = append(m.Indices, base, base+uint32(i), base+uint32(i+1))
		}
	}
	return m
}

// prism is a flat-shaded prism along Y over the loop in x and z, from bottom to top.
func prism(loop [][2]float64, bottom, top float64) [][]math3d.Vec3 {
	at := func(i int, y float64) math3d.Vec3 {
		p := loop[(i+len(loop))%len(loop)]
		return math3d.Vec3{X: float32(p[0]), Y: float32(y), Z: float32(p[1])}
	}
	var lid, base []math3d.Vec3
	var polys [][]math3d.Vec3
	for i := range loop {
		lid = append(lid, at(-i, top))
		base = append(base, at(i, bottom))
		polys = append(polys, []math3d.Vec3{at(i, bottom), at(i, top), at(i+1, top), at(i+1, bottom)})
	}
	return append(polys, lid, base)
}

func ring(n int, r float64) [][2]float64 {
	loop := make([][2]float64, n)
	for i := range loop {
		s, c := math.Sincos(2 * math.Pi * float64(i) / float64(n))
		loop[i] = [2]float64{r * c, r * s}
	}
	return loop
}

func builtOf(meshes ...render3d.Mesh) *scenemodel.Built {
	b := &scenemodel.Built{}
	d := &scenemodel.Drawable{Node: scene3d.NewNode("model")}
	for _, m := range meshes {
		d.Parts = append(d.Parts, scenemodel.Part{Mesh: m})
	}
	b.Drawables = append(b.Drawables, d)
	return b
}

func boxLoop(w, d float64) [][2]float64 {
	return [][2]float64{{-w, -d}, {w, -d}, {w, d}, {-w, d}}
}

// chamferedBox is a box of half sizes w and d and height h whose edges along its top and bottom are cut at 45 degrees c wide, as many generators make them.
func chamferedBox(w, h, d, c float64) render3d.Mesh {
	level := func(y, in float64) []math3d.Vec3 {
		var out []math3d.Vec3
		for _, p := range boxLoop(w-in, d-in) {
			out = append(out, math3d.Vec3{X: float32(p[0]), Y: float32(y), Z: float32(p[1])})
		}
		return out
	}
	levels := [][]math3d.Vec3{level(0, c), level(c, 0), level(h-c, 0), level(h, c)}
	var polys [][]math3d.Vec3
	for i := range 3 {
		for k := range 4 {
			a, b := levels[i], levels[i+1]
			polys = append(polys, []math3d.Vec3{a[k], b[k], b[(k+1)%4], a[(k+1)%4]})
		}
	}
	top, bottom := levels[3], levels[0]
	polys = append(polys, []math3d.Vec3{top[3], top[2], top[1], top[0]}, bottom)
	return flatMesh(polys...)
}

func TestRefineFlatFacesStayFlat(t *testing.T) {
	for name, m := range map[string]render3d.Mesh{
		"box":       flatMesh(prism(boxLoop(0.5, 0.3), 0, 0.4)...),
		"chamfered": chamferedBox(0.42, 0.005, 0.25, 0.0015),
		"hexagon":   flatMesh(prism(ring(6, 0.3), 0, 0.5)...),
	} {
		t.Run(name, func(t *testing.T) {
			b := builtOf(m)
			before := measureParts(b)
			rep, err := RefineBuilt(b)
			if err != nil {
				t.Fatal(err)
			}
			after := measureParts(b)
			for i := range 3 {
				if after.lo[i] < before.lo[i]-1e-5 || after.hi[i] > before.hi[i]+1e-5 {
					t.Errorf("%+v: bounds %v to %v, want within %v to %v", rep, after.lo, after.hi, before.lo, before.hi)
				}
			}
			if open, crowded := openEdges(b.Drawables[0].Parts[0].Mesh); open != 0 || crowded != 0 {
				t.Errorf("%d open and %d crowded edges, want a closed surface", open, crowded)
			}
		})
	}
}

type partBounds struct{ lo, hi [3]float64 }

func measureParts(b *scenemodel.Built) partBounds {
	var sm authormeshchair.SeamMesh
	for _, d := range b.Drawables {
		for i := range d.Parts {
			sm.Positions = append(sm.Positions, d.Parts[i].Mesh.Positions...)
		}
	}
	m := measureBevelMetrics(&sm)
	return partBounds{m.BoundsMin, m.BoundsMax}
}

// tube is a flat-shaded tube of n sides along Y with inner radius in and outer radius out, whose two ends are rings.
func tube(n int, in, out, height float64) render3d.Mesh {
	polys := prism(ring(n, out), 0, height)[:n]
	for _, p := range prism(ring(n, in), 0, height)[:n] {
		polys = append(polys, []math3d.Vec3{p[3], p[2], p[1], p[0]})
	}
	outer, inner := ring(n, out), ring(n, in)
	at := func(p [2]float64, y float64) math3d.Vec3 {
		return math3d.Vec3{X: float32(p[0]), Y: float32(y), Z: float32(p[1])}
	}
	for i := range n {
		j := (i + 1) % n
		polys = append(polys,
			[]math3d.Vec3{at(outer[i], height), at(inner[i], height), at(inner[j], height), at(outer[j], height)},
			[]math3d.Vec3{at(outer[i], 0), at(outer[j], 0), at(inner[j], 0), at(inner[i], 0)})
	}
	return flatMesh(polys...)
}

// TestBevelKeepsTubeOpen checks the end of a tube, a flat ring with as many corners inside as outside, which stays a ring.
func TestBevelKeepsTubeOpen(t *testing.T) {
	m := tube(16, 0.2, 0.3, 0.5)
	if open, crowded := openEdges(m); open != 0 || crowded != 0 {
		t.Fatalf("the tube has %d open and %d crowded edges", open, crowded)
	}
	got, rep, err := BevelMesh(m, BevelOptions{Width: 0.01, AngleDeg: 40, ClampOverlap: true})
	if err != nil || rep.BeveledEdges != 64 {
		t.Fatalf("beveled %d edges, want 64: %v", rep.BeveledEdges, err)
	}
	if open, crowded := openEdges(got); open != 0 || crowded != 0 {
		t.Errorf("%d open and %d crowded edges, want a closed surface", open, crowded)
	}
	for i := 0; i < len(got.Indices); i += 3 {
		var c [3]float64
		for _, v := range got.Indices[i : i+3] {
			c = vec3Add64(c, vec3Scale64(posOf(got.Positions[v]), 1.0/3))
		}
		if r := math.Hypot(c[0], c[2]); r < 0.19 {
			t.Fatalf("a triangle %.3f from the axis closes the tube", r)
		}
	}
}

// TestBevelWithTangents bevels a mesh whose tangents the bevel replaces.
func TestBevelWithTangents(t *testing.T) {
	m := flatMesh(prism(boxLoop(0.5, 0.3), 0, 0.4)...)
	for range m.Positions {
		m.UVs = append(m.UVs, math3d.Vec2{})
		m.Tangents = append(m.Tangents, math3d.Vec4{X: 1, W: 1})
	}
	for i, p := range m.Positions {
		m.UVs[i] = math3d.Vec2{X: p.X + p.Y, Y: p.Z + p.Y}
	}
	for _, affect := range []BevelAffect{"", BevelAffectVertices} {
		got, _, err := BevelMesh(m, BevelOptions{Width: 0.01, Segments: 2, AngleDeg: 30, ClampOverlap: true, WeightedNormals: true, Affect: affect})
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Tangents) != len(got.Positions) {
			t.Errorf("affect %q: %d tangents for %d vertices", affect, len(got.Tangents), len(got.Positions))
		}
	}
}

// roundness is how far, at most, the middles of the sides of a mesh around Y between heights lo and hi lie inside radius r.
func roundness(m render3d.Mesh, r, lo, hi float64) float64 {
	worst := 0.0
	for i := 0; i < len(m.Indices); i += 3 {
		for k := range 3 {
			a, b := posOf(m.Positions[m.Indices[i+k]]), posOf(m.Positions[m.Indices[i+(k+1)%3]])
			if min(a[1], b[1]) < lo || max(a[1], b[1]) > hi || math.Hypot(a[0], a[2]) < 0.99*r || math.Hypot(b[0], b[2]) < 0.99*r {
				continue
			}
			worst = max(worst, r-math.Hypot(a[0]+b[0], a[2]+b[2])/2)
		}
	}
	return worst
}

// TestRefineRoundsCurves checks that a cylinder of 12 flat sides gets round, with its lid in a part of its own and no gap between the two, and that a hexagon does not.
func TestRefineRoundsCurves(t *testing.T) {
	polys := prism(ring(12, 0.5), 0, 1)
	b := builtOf(flatMesh(polys[:12]...), flatMesh(polys[12:]...))
	before := roundness(b.Drawables[0].Parts[0].Mesh, 0.5, 0.1, 0.9)
	rep, err := RefineBuilt(b)
	if err != nil {
		t.Fatal(err)
	}
	parts := b.Drawables[0].Parts
	if after := roundness(parts[0].Mesh, 0.5, 0.01, 0.99); after > 0.0015 {
		t.Errorf("the sides lie %.4f inside the circle, %.4f before", after, before)
	}
	if open, crowded := openEdges(parts[0].Mesh, parts[1].Mesh); open != 0 || crowded != 0 {
		t.Errorf("%d open and %d crowded edges between the sides and the lids", open, crowded)
	}
	if rep.BeveledEdges != 24 || rep.Before != 44 || rep.After < 200 || rep.After > 4000 {
		t.Errorf("report %+v", rep)
	}
	for _, p := range parts {
		for _, n := range p.Mesh.Normals {
			if l := vec3Len64(posOf(n)); math.Abs(l-1) > 1e-4 {
				t.Fatalf("a normal of length %v", l)
			}
		}
	}
}

// TestRefineSharesMeshes checks that two drawables of one mesh still share it, and that the result is the same each time.
func TestRefineSharesMeshes(t *testing.T) {
	refined := func() *scenemodel.Built {
		m := flatMesh(prism(ring(12, 0.5), 0, 1)...)
		b := builtOf(m)
		b.Drawables = append(b.Drawables, builtOf(m).Drawables...)
		if _, err := RefineBuilt(b); err != nil {
			t.Fatal(err)
		}
		return b
	}
	a, b := refined(), refined()
	if &a.Drawables[0].Parts[0].Mesh.Positions[0] != &a.Drawables[1].Parts[0].Mesh.Positions[0] {
		t.Error("two drawables of one mesh have a mesh each after refinement")
	}
	if !reflect.DeepEqual(a.Drawables[0].Parts[0].Mesh, b.Drawables[0].Parts[0].Mesh) {
		t.Error("two refinements of one mesh differ")
	}
}

// TestRefineLeavesSeams checks that two boxes that make up one wall get no groove where they meet.
func TestRefineLeavesSeams(t *testing.T) {
	left, right := [][2]float64{{-0.5, -0.1}, {0, -0.1}, {0, 0.1}, {-0.5, 0.1}}, [][2]float64{{0, -0.1}, {0.5, -0.1}, {0.5, 0.1}, {0, 0.1}}
	b := builtOf(flatMesh(append(prism(left, 0, 1), prism(right, 0, 1)...)...))
	if _, err := RefineBuilt(b); err != nil {
		t.Fatal(err)
	}
	m := b.Drawables[0].Parts[0].Mesh
	onSeam := 0
	for _, p := range m.Positions {
		if math.Abs(float64(p.X)) < 1e-5 && math.Abs(math.Abs(float64(p.Z))-0.1) < 1e-5 {
			onSeam++
		} else if math.Abs(float64(p.X)) < 0.05 && math.Abs(float64(p.Z)) < 0.1-1e-5 && float64(p.Y) > 0.1 && float64(p.Y) < 0.9 {
			t.Fatalf("the wall is cut at %v", p)
		}
	}
	if onSeam == 0 {
		t.Error("the corners at the seam moved")
	}
}

// TestRefineStraightRail checks a rail between two bends, whose normals tilt with the bends.
func TestRefineStraightRail(t *testing.T) {
	b := builtOf(flatMesh(prism(boxLoop(0.5, 0.005), 0, 0.01)...))
	m := &b.Drawables[0].Parts[0].Mesh
	for i, p := range m.Positions {
		tilt := math3d.Vec3{X: 0.35, Y: 0.93}
		if p.X < 0 {
			tilt.X = -tilt.X
		}
		if m.Normals[i].Y > 0.9 {
			m.Normals[i] = tilt
		}
	}
	if _, err := RefineBuilt(b); err != nil {
		t.Fatal(err)
	}
	if hi := measureParts(b).hi[1]; hi > 0.011 {
		t.Errorf("the rail bulges to %.3f", hi)
	}
}

// TestRefineKeepsRimsLevel checks that the rims of an open cone, whose normals lean up, get round without getting wavy.
func TestRefineKeepsRimsLevel(t *testing.T) {
	const n, height = 16, 0.3
	low, high := ring(n, 0.5), ring(n, 0.2)
	var polys [][]math3d.Vec3
	for i := range n {
		j := (i + 1) % n
		at := func(p [2]float64, y float64) math3d.Vec3 {
			return math3d.Vec3{X: float32(p[0]), Y: float32(y), Z: float32(p[1])}
		}
		polys = append(polys, []math3d.Vec3{at(low[i], 0), at(high[i], height), at(high[j], height), at(low[j], 0)})
	}
	b := builtOf(flatMesh(polys...))
	if _, err := RefineBuilt(b); err != nil {
		t.Fatal(err)
	}
	m := b.Drawables[0].Parts[0].Mesh
	low1, high1 := 0, 0
	for _, p := range m.Positions {
		switch y, r := float64(p.Y), math.Hypot(float64(p.X), float64(p.Z)); {
		case y < -1e-5 || y > height+1e-5:
			t.Fatalf("a vertex at height %.5f, outside the cone's rims", y)
		case y < 1e-5 && math.Abs(r-0.5) < 0.002:
			low1++
		case y > height-1e-5 && math.Abs(r-0.2) < 0.002:
			high1++
		case math.Abs(r-(0.5-y)) > 0.008:
			t.Fatalf("a vertex %.4f from the axis at height %.4f, off the cone", r, y)
		}
	}
	if low1 < 3*n || high1 < 2*n {
		t.Errorf("%d and %d vertices on the rims, want them split", low1, high1)
	}
}

// TestRefineKeepsFlatRoof checks that the eaves of a flat six-sided roof, whose sides turn little from one another, stay straight.
func TestRefineKeepsFlatRoof(t *testing.T) {
	const n = 6
	eaves := ring(n, 1)
	at := func(p [2]float64, y float64) math3d.Vec3 {
		return math3d.Vec3{X: float32(p[0]), Y: float32(y), Z: float32(p[1])}
	}
	polys := prism(eaves, 0, 0.1)[:n]
	var floor []math3d.Vec3
	for i := range n {
		j := (i + 1) % n
		polys = append(polys, []math3d.Vec3{at(eaves[i], 0.1), {Y: 0.3}, at(eaves[j], 0.1)})
		floor = append(floor, at(eaves[i], 0))
	}
	b := builtOf(flatMesh(append(polys, floor)...))
	if open, crowded := openEdges(b.Drawables[0].Parts[0].Mesh); open != 0 || crowded != 0 {
		t.Fatalf("the roof has %d open and %d crowded edges", open, crowded)
	}
	if _, err := RefineBuilt(b); err != nil {
		t.Fatal(err)
	}
	// The distance from the axis square to a side of the hexagon.
	side := math.Cos(math.Pi / n)
	for _, p := range b.Drawables[0].Parts[0].Mesh.Positions {
		out := 0.0
		for i := range n {
			j := (i + 1) % n
			mx, mz := eaves[i][0]+eaves[j][0], eaves[i][1]+eaves[j][1]
			out = max(out, (float64(p.X)*mx+float64(p.Z)*mz)/math.Hypot(mx, mz))
		}
		if y := float64(p.Y); out > side+1e-5 || y > 0.3-out*0.2/side+1e-5 {
			t.Fatalf("a vertex %.4f out at height %.4f bulges", out, y)
		}
	}
}
