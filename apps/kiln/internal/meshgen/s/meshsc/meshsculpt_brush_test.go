package meshsc

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// msculptTestBuilt wraps meshes as the parts of one visible object.
func msculptTestBuilt(meshes ...render3d.Mesh) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("clay")
	root.AddChild(node)
	d := &scenemodel.Drawable{Node: node, Object: "clay"}
	for i, m := range meshes {
		d.Parts = append(d.Parts, scenemodel.Part{
			Mesh:     m,
			MeshID:   uint32(i),
			Material: scenemodel.Material{Name: "clay", BaseColor: math3d.Vec4{X: 0.8, Y: 0.6, Z: 0.5, W: 1}, Roughness: 0.8},
		})
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"clay": node},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    len(meshes),
		Materials: 1,
	}
}

// msculptTestGrid is an n by n quad grid over [-1, 1]^2 in the XY plane at height h(x, y), facing +Z, whose quad diagonals mirror across x = 0 so the grid's triangulation is symmetric too.
func msculptTestGrid(n int, z float64, h func(x, y float64) float64) render3d.Mesh {
	var m render3d.Mesh
	for j := 0; j <= n; j++ {
		for i := 0; i <= n; i++ {
			x, y := -1+2*float64(i)/float64(n), -1+2*float64(j)/float64(n)
			zz := z
			if h != nil {
				zz += h(x, y)
			}
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(zz)})
			m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(i) / float32(n), Y: float32(j) / float32(n)})
		}
	}
	row := uint32(n + 1)
	for j := range uint32(n) {
		for i := range uint32(n) {
			a, b, c, d := j*row+i, j*row+i+1, (j+1)*row+i+1, (j+1)*row+i
			if 2*i < uint32(n) {
				m.Indices = append(m.Indices, a, b, c, a, c, d)
			} else {
				m.Indices = append(m.Indices, a, b, d, b, c, d)
			}
		}
	}
	return m
}

// msculptTestSphere is a UV sphere of radius r whose seam column is duplicated with u = 1, wound outward.
func msculptTestSphere(r float64, lon, lat int) render3d.Mesh {
	var m render3d.Mesh
	add := func(p [3]float64, u, v float32) uint32 {
		m.Positions = append(m.Positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		n := msculptNorm(p)
		m.Normals = append(m.Normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
		m.UVs = append(m.UVs, math3d.Vec2{X: u, Y: v})
		return uint32(len(m.Positions) - 1)
	}
	north := add([3]float64{0, r, 0}, 0.5, 0)
	rings := make([][]uint32, lat-1)
	for j := 1; j < lat; j++ {
		theta := math.Pi * float64(j) / float64(lat)
		for i := 0; i <= lon; i++ {
			phi := 2 * math.Pi * float64(i%lon) / float64(lon)
			rings[j-1] = append(rings[j-1], add([3]float64{r * math.Sin(theta) * math.Cos(phi), r * math.Cos(theta), r * math.Sin(theta) * math.Sin(phi)}, float32(i)/float32(lon), float32(j)/float32(lat)))
		}
	}
	south := add([3]float64{0, -r, 0}, 0.5, 1)
	tri := func(a, b, c uint32) {
		pa, pb, pc := msculptVec64(m.Positions[a]), msculptVec64(m.Positions[b]), msculptVec64(m.Positions[c])
		centroid := msculptScale(msculptAdd(pa, msculptAdd(pb, pc)), 1.0/3)
		if msculptDot(msculptCross(msculptSub(pb, pa), msculptSub(pc, pa)), centroid) < 0 {
			b, c = c, b
		}
		m.Indices = append(m.Indices, a, b, c)
	}
	for i := range lon {
		tri(north, rings[0][i], rings[0][i+1])
		tri(south, rings[lat-2][i], rings[lat-2][i+1])
		for j := 0; j+1 < lat-1; j++ {
			tri(rings[j][i], rings[j+1][i], rings[j+1][i+1])
			tri(rings[j][i], rings[j+1][i+1], rings[j][i+1])
		}
	}
	return m
}

func msculptVec64(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}

func msculptRun(t *testing.T, b *scenemodel.Built, opts SculptOptions) SculptReport {
	t.Helper()
	if opts.Falloff == "" {
		opts.Falloff = "smooth"
	}
	if opts.Spacing == 0 {
		opts.Spacing = msculptDefaultSpacing
	}
	rep, err := SculptBuilt(b, opts)
	if err != nil {
		t.Fatalf("SculptBuilt: %v", err)
	}
	return rep
}

func msculptDab(p [3]float64, r, s float64) [][]SculptPoint {
	return [][]SculptPoint{{{Pos: p, Radius: r, Strength: s}}}
}

func msculptPositions(b *scenemodel.Built) []math3d.Vec3 {
	var out []math3d.Vec3
	for _, d := range b.Drawables {
		for _, p := range d.Parts {
			out = append(out, p.Mesh.Positions...)
		}
	}
	return out
}

// msculptAssertManifold welds every visible vertex by position and requires every edge to join exactly two triangles, none of them degenerate.
func msculptAssertManifold(t *testing.T, b *scenemodel.Built) {
	t.Helper()
	ids := map[[3]int64]int{}
	edges := map[[2]int]int{}
	for _, d := range b.Drawables {
		for pi, p := range d.Parts {
			m := p.Mesh
			if len(m.Indices)%3 != 0 {
				t.Fatalf("part %d has %d indices", pi, len(m.Indices))
			}
			if err := m.Validate(); err != nil {
				t.Fatalf("part %d: %v", pi, err)
			}
			id := func(i uint32) int {
				q := m.Positions[i]
				k := [3]int64{int64(math.Round(float64(q.X) * 1e5)), int64(math.Round(float64(q.Y) * 1e5)), int64(math.Round(float64(q.Z) * 1e5))}
				if v, ok := ids[k]; ok {
					return v
				}
				ids[k] = len(ids)
				return ids[k]
			}
			for t3 := 0; t3 < len(m.Indices); t3 += 3 {
				w := [3]int{id(m.Indices[t3]), id(m.Indices[t3+1]), id(m.Indices[t3+2])}
				if w[0] == w[1] || w[1] == w[2] || w[0] == w[2] {
					t.Fatalf("part %d triangle %d is degenerate", pi, t3/3)
				}
				for k := range 3 {
					a, c := w[k], w[(k+1)%3]
					edges[[2]int{min(a, c), max(a, c)}]++
				}
			}
		}
	}
	for e, n := range edges {
		if n != 2 {
			t.Fatalf("edge %v joins %d triangles, want 2", e, n)
		}
	}
}

func TestMeshSculptDrawStaysInRadiusAlongNormal(t *testing.T) {
	before := msculptTestGrid(20, 0, nil)
	b := msculptTestBuilt(msculptTestGrid(20, 0, nil))
	center := [3]float64{0.1, 0.05, 0}
	const r, s = 0.35, 0.5
	rep := msculptRun(t, b, SculptOptions{Brush: SculptDraw, Strokes: msculptDab(center, r, s)})
	after := msculptPositions(b)
	moved := 0
	for i, p0 := range before.Positions {
		p1 := after[i]
		d := msculptLen(msculptSub(msculptVec64(p0), center))
		if d >= r {
			if p1 != p0 {
				t.Fatalf("vertex %d at distance %.3f outside the radius moved from %v to %v", i, d, p0, p1)
			}
			continue
		}
		if p1.X != p0.X || p1.Y != p0.Y {
			t.Fatalf("vertex %d moved off the stroke normal: %v -> %v", i, p0, p1)
		}
		want := s * r * msculptFalloff("smooth", d/r)
		if math.Abs(float64(p1.Z)-want) > 1e-6 {
			t.Fatalf("vertex %d at distance %.3f rose %v, want %v", i, d, p1.Z, want)
		}
		if p1.Z > 0 {
			moved++
		}
	}
	if moved == 0 || rep.VerticesMoved != moved || rep.Stamps != 1 {
		t.Fatalf("moved %d vertices, report %+v", moved, rep)
	}

	// Inverted, draw pushes in by the same amount.
	inv := msculptTestBuilt(msculptTestGrid(20, 0, nil))
	msculptRun(t, inv, SculptOptions{Brush: SculptDraw, Invert: true, Strokes: msculptDab(center, r, s)})
	for i, p := range msculptPositions(inv) {
		if p.Z != -after[i].Z {
			t.Fatalf("inverted vertex %d at z %v, want %v", i, p.Z, -after[i].Z)
		}
	}
}

func TestMeshSculptStrokeDepthIndependentOfSpacing(t *testing.T) {
	stroke := [][]SculptPoint{{{Pos: [3]float64{-0.6, 0, 0}, Radius: 0.3, Strength: 0.4}, {Pos: [3]float64{0.6, 0, 0}, Radius: 0.3, Strength: 0.4}}}
	var heights []float32
	for _, spacing := range []float64{0.1, 0.25, 0.5} {
		b := msculptTestBuilt(msculptTestGrid(20, 0, nil))
		msculptRun(t, b, SculptOptions{Brush: SculptDraw, Spacing: spacing, Strokes: stroke})
		// Vertex (0, 0) lies mid-stroke: index 10*21+10.
		heights = append(heights, msculptPositions(b)[10*21+10].Z)
	}
	for _, h := range heights {
		if math.Abs(float64(h)-0.4*0.3) > 0.1*0.4*0.3 {
			t.Fatalf("mid-stroke heights %v, want each within 10%% of strength*radius %v", heights, 0.4*0.3)
		}
	}
}

func TestMeshSculptShortStrokeAppliesStrength(t *testing.T) {
	const r, s = 0.3, 0.5
	height := func(stroke [][]SculptPoint) float64 {
		b := msculptTestBuilt(msculptTestGrid(20, 0, nil))
		msculptRun(t, b, SculptOptions{Brush: SculptDraw, Strokes: stroke})
		// Vertex (0, 0) is index 10*21+10.
		return float64(msculptPositions(b)[10*21+10].Z)
	}
	dab := height(msculptDab([3]float64{}, r, s))
	if math.Abs(dab-s*r) > 1e-6 {
		t.Fatalf("one-point dab raised the centre %v, want %v", dab, s*r)
	}
	for _, l := range []float64{1e-9, 1e-6, 0.01, 0.1, 0.3, 0.6, 1.2} {
		stroke := [][]SculptPoint{{{Pos: [3]float64{-l / 2, 0, 0}, Radius: r, Strength: s}, {Pos: [3]float64{l / 2, 0, 0}, Radius: r, Strength: s}}}
		if h := height(stroke); math.Abs(h-dab) > 0.15*dab {
			t.Fatalf("a stroke %v long raised the centre %v, want within 15%% of the one-point dab's %v", l, h, dab)
		}
	}
}

func TestMeshSculptSymmetryMirrors(t *testing.T) {
	stroke := [][]SculptPoint{{{Pos: [3]float64{0.45, -0.3, 0}, Radius: 0.25, Strength: 0.5}, {Pos: [3]float64{0.55, 0.4, 0}, Radius: 0.2, Strength: 0.3}}}
	b := msculptTestBuilt(msculptTestGrid(20, 0, nil))
	rep := msculptRun(t, b, SculptOptions{Brush: SculptDraw, Symmetry: "x", Strokes: stroke})
	pos := msculptPositions(b)
	byXY := map[[2]int]float32{}
	for _, p := range pos {
		byXY[[2]int{int(math.Round(float64(p.X) * 10)), int(math.Round(float64(p.Y) * 10))}] = p.Z
	}
	rose := 0
	for k, z := range byXY {
		mz := byXY[[2]int{-k[0], k[1]}]
		if math.Abs(float64(z-mz)) > 1e-6 {
			t.Fatalf("vertex %v rose %v but its mirror rose %v", k, z, mz)
		}
		if z > 0 && k[0] < 0 {
			rose++
		}
	}
	if rose == 0 || rep.Symmetry != "x" {
		t.Fatalf("the mirrored stroke raised nothing on -x: %+v", rep)
	}

	plain := msculptTestBuilt(msculptTestGrid(20, 0, nil))
	msculptRun(t, plain, SculptOptions{Brush: SculptDraw, Strokes: stroke})
	for _, p := range msculptPositions(plain) {
		if p.X < 0 && p.Z != 0 {
			t.Fatalf("without -symmetry the stroke moved %v on the far side", p)
		}
	}
}

// TestMeshSculptSymmetryOnPlane strokes on and near the mirror plane, where the mirrored copies overlap: they must blend into one stroke's effect, not add up.
func TestMeshSculptSymmetryOnPlane(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts SculptOptions
	}{
		{"draw", SculptOptions{Brush: SculptDraw, Strokes: msculptDab([3]float64{0, 0, 0}, 0.3, 0.5)}},
		{"grab", SculptOptions{Brush: SculptGrab, Strokes: [][]SculptPoint{{{Pos: [3]float64{0, 0, 0}, Radius: 0.3, Strength: 1}, {Pos: [3]float64{0, 0.2, 0}, Radius: 0.3, Strength: 1}}}}},
		{"stroke", SculptOptions{Brush: SculptDraw, Strokes: [][]SculptPoint{{{Pos: [3]float64{0, -0.4, 0}, Radius: 0.25, Strength: 0.5}, {Pos: [3]float64{0, 0.4, 0}, Radius: 0.25, Strength: 0.5}}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plain := msculptTestBuilt(msculptTestGrid(20, 0, nil))
			msculptRun(t, plain, tc.opts)
			mirrored := msculptTestBuilt(msculptTestGrid(20, 0, nil))
			opts := tc.opts
			opts.Symmetry = "x"
			msculptRun(t, mirrored, opts)
			want, got := msculptPositions(plain), msculptPositions(mirrored)
			for i := range want {
				if msculptLen(msculptSub(msculptVec64(got[i]), msculptVec64(want[i]))) > 1e-6 {
					t.Fatalf("vertex %d: %v with -symmetry x, %v without; a stroke on the mirror plane must not move it twice", i, got[i], want[i])
				}
			}
		})
	}

	// Near the plane the copies overlap without coinciding: the surface stays symmetric and rises no higher than one dab raises it.
	const r, s = 0.3, 0.5
	b := msculptTestBuilt(msculptTestGrid(20, 0, nil))
	msculptRun(t, b, SculptOptions{Brush: SculptDraw, Symmetry: "x", Strokes: msculptDab([3]float64{0.05, 0, 0}, r, s)})
	byXY := map[[2]int]float32{}
	var top float32
	for _, p := range msculptPositions(b) {
		byXY[[2]int{int(math.Round(float64(p.X) * 10)), int(math.Round(float64(p.Y) * 10))}] = p.Z
		top = max(top, p.Z)
	}
	for k, z := range byXY {
		if mz := byXY[[2]int{-k[0], k[1]}]; math.Abs(float64(z-mz)) > 1e-6 {
			t.Fatalf("vertex %v rose %v but its mirror rose %v", k, z, mz)
		}
	}
	if top <= 0 || float64(top) > s*r+1e-6 {
		t.Fatalf("the overlapping copies raised the surface to %v, want above 0 and at most one dab's %v", top, s*r)
	}
}

// TestMeshSculptNormalsAcrossParts strokes over the boundary between two parts of a smooth surface: the welded boundary vertices must keep one shared normal.
func TestMeshSculptNormalsAcrossParts(t *testing.T) {
	grid := msculptTestGrid(20, 0, nil)
	var halves [2]render3d.Mesh
	for tri := 0; tri < len(grid.Indices); tri += 3 {
		var cx float32
		for k := range 3 {
			cx += grid.Positions[grid.Indices[tri+k]].X
		}
		h := &halves[0]
		if cx > 0 {
			h = &halves[1]
		}
		for k := range 3 {
			i := grid.Indices[tri+k]
			h.Positions = append(h.Positions, grid.Positions[i])
			h.Normals = append(h.Normals, grid.Normals[i])
			h.UVs = append(h.UVs, grid.UVs[i])
			h.Indices = append(h.Indices, uint32(len(h.Indices)))
		}
	}
	b := msculptTestBuilt(halves[0], halves[1])
	rep := msculptRun(t, b, SculptOptions{Brush: SculptDraw, Strokes: msculptDab([3]float64{0.1, 0.05, 0}, 0.4, 0.5)})
	if rep.VerticesMoved == 0 {
		t.Fatalf("the dab moved nothing: %+v", rep)
	}
	normals := map[[3]float32][]math3d.Vec3{}
	for _, p := range b.Drawables[0].Parts {
		for i, q := range p.Mesh.Positions {
			if q.X == 0 {
				normals[[3]float32{q.X, q.Y, q.Z}] = append(normals[[3]float32{q.X, q.Y, q.Z}], p.Mesh.Normals[i])
			}
		}
	}
	bent := false
	for q, ns := range normals {
		for _, n := range ns[1:] {
			if msculptLen(msculptSub(msculptVec64(n), msculptVec64(ns[0]))) > 1e-5 {
				t.Fatalf("boundary vertex %v has normals %v in its parts", q, ns)
			}
		}
		bent = bent || ns[0].Z < 0.999
	}
	if !bent {
		t.Fatalf("no boundary normal changed, so the test did not stroke across the boundary")
	}
}

// msculptRoughness sums how far each interior vertex of an (n+1)^2 grid sits from the mean of its four neighbours, a discrete curvature.
func msculptRoughness(pos []math3d.Vec3, n int, inside func(x, y float32) bool) float64 {
	row := n + 1
	var sum float64
	for j := 1; j < n; j++ {
		for i := 1; i < n; i++ {
			p := pos[j*row+i]
			if !inside(p.X, p.Y) {
				continue
			}
			mean := (pos[j*row+i-1].Z + pos[j*row+i+1].Z + pos[(j-1)*row+i].Z + pos[(j+1)*row+i].Z) / 4
			sum += math.Abs(float64(p.Z - mean))
		}
	}
	return sum
}

func TestMeshSculptSmoothReducesCurvature(t *testing.T) {
	bumps := func(x, y float64) float64 { return 0.04 * math.Sin(17*x+3) * math.Cos(13*y-1) }
	const n = 30
	b := msculptTestBuilt(msculptTestGrid(n, 0, bumps))
	before := append([]math3d.Vec3(nil), msculptPositions(b)...)
	near := func(x, y float32) bool { return math.Hypot(float64(x), float64(y)) < 0.2 }
	stroke := [][]SculptPoint{{{Pos: [3]float64{-0.1, 0, 0}, Radius: 0.4, Strength: 1}, {Pos: [3]float64{0.1, 0, 0}, Radius: 0.4, Strength: 1}}}
	for range 3 {
		msculptRun(t, b, SculptOptions{Brush: SculptSmooth, Strokes: stroke})
	}
	after := msculptPositions(b)
	r0, r1 := msculptRoughness(before, n, near), msculptRoughness(after, n, near)
	if !(r1 < 0.5*r0) {
		t.Fatalf("smoothing left roughness %v of %v", r1, r0)
	}
	far := func(x, y float32) bool {
		return math.Hypot(float64(x)+0.1, float64(y)) > 0.5 && math.Hypot(float64(x)-0.1, float64(y)) > 0.5
	}
	if msculptRoughness(before, n, far) != msculptRoughness(after, n, far) {
		t.Fatalf("smoothing changed the surface outside the stroke")
	}
}

func TestMeshSculptGrabMovesByDelta(t *testing.T) {
	before := msculptTestGrid(20, 0, nil)
	b := msculptTestBuilt(msculptTestGrid(20, 0, nil))
	start := [3]float64{0, 0, 0}
	delta := [3]float64{0.1, -0.05, 0.3}
	const r = 0.3
	stroke := [][]SculptPoint{{{Pos: start, Radius: r, Strength: 1}, {Pos: [3]float64{0.05, 0, 0.1}, Radius: r, Strength: 1}, {Pos: msculptAdd(start, delta), Radius: r, Strength: 1}}}
	rep := msculptRun(t, b, SculptOptions{Brush: SculptGrab, Strokes: stroke})
	after := msculptPositions(b)
	for i, p0 := range before.Positions {
		d := msculptLen(msculptSub(msculptVec64(p0), start))
		want := msculptVec64(p0)
		if d < r {
			want = msculptAdd(msculptVec64(p0), msculptScale(delta, msculptFalloff("smooth", d/r)))
		}
		if got := msculptVec64(after[i]); msculptLen(msculptSub(got, want)) > 1e-6 {
			t.Fatalf("vertex %d at distance %.3f is at %v, want %v", i, d, got, want)
		}
	}
	centre := msculptVec64(after[10*21+10])
	if msculptLen(msculptSub(centre, delta)) > 1e-6 || rep.Stamps != 1 {
		t.Fatalf("the vertex under the grab moved to %v, want the delta %v (report %+v)", centre, delta, rep)
	}
}

func TestMeshSculptBrushesOnSphere(t *testing.T) {
	const r = 0.5
	stroke := [][]SculptPoint{{{Pos: [3]float64{0.5, 0.1, 0}, Radius: 0.2, Strength: 0.5}, {Pos: [3]float64{0.35, 0.35, 0.05}, Radius: 0.2, Strength: 0.5}}}
	// Each check gets the total change in distance from the sphere's centre over all vertices, and that of the vertex under the stroke's start.
	for _, tc := range []struct {
		brush  string
		invert bool
		check  func(total, start float64) bool
	}{
		{SculptDraw, false, func(total, start float64) bool { return total > 0 && start > 0 }},
		{SculptDraw, true, func(total, start float64) bool { return total < 0 && start < 0 }},
		{SculptInflate, false, func(total, start float64) bool { return total > 0 && start > 0 }},
		{SculptClay, false, func(total, start float64) bool { return total > 0 && start > 0 }},
		{SculptCrease, false, func(total, start float64) bool { return start < 0 }},
		{SculptCrease, true, func(total, start float64) bool { return start > 0 }},
		{SculptFlatten, false, func(total, start float64) bool { return start < 0 }},
		{SculptFlatten, true, func(total, start float64) bool { return start > 0 }},
		{SculptPinch, false, func(total, start float64) bool { return true }},
		{SculptSmooth, false, func(total, start float64) bool { return total < 0 && start < 0 }},
	} {
		t.Run(tc.brush, func(t *testing.T) {
			before := msculptTestSphere(r, 32, 16)
			b := msculptTestBuilt(msculptTestSphere(r, 32, 16))
			rep := msculptRun(t, b, SculptOptions{Brush: tc.brush, Invert: tc.invert, Strokes: stroke})
			if rep.VerticesMoved == 0 {
				t.Fatalf("%s moved nothing: %+v", tc.brush, rep)
			}
			after := msculptPositions(b)
			var total, start float64
			nearest := math.Inf(1)
			for i, p0 := range before.Positions {
				dr := msculptLen(msculptVec64(after[i])) - msculptLen(msculptVec64(p0))
				total += dr
				if d := msculptLen(msculptSub(msculptVec64(p0), stroke[0][0].Pos)); d < nearest {
					nearest, start = d, dr
				}
			}
			if !tc.check(total, start) {
				t.Fatalf("%s (invert %v): radial change %v in total, %v under the stroke", tc.brush, tc.invert, total, start)
			}
			msculptAssertManifold(t, b)
			again := msculptTestBuilt(msculptTestSphere(r, 32, 16))
			msculptRun(t, again, SculptOptions{Brush: tc.brush, Invert: tc.invert, Strokes: stroke})
			if !reflect.DeepEqual(b.Drawables[0].Parts[0].Mesh, again.Drawables[0].Parts[0].Mesh) {
				t.Fatalf("%s is not deterministic", tc.brush)
			}
		})
	}
}

func TestMeshSculptPinchPullsTowardStroke(t *testing.T) {
	before := msculptTestGrid(20, 0, nil)
	b := msculptTestBuilt(msculptTestGrid(20, 0, nil))
	center := [3]float64{0, 0, 0}
	msculptRun(t, b, SculptOptions{Brush: SculptPinch, Strokes: msculptDab(center, 0.4, 0.5)})
	for i, p := range msculptPositions(b) {
		d0 := msculptLen(msculptSub(msculptVec64(before.Positions[i]), center))
		d1 := msculptLen(msculptSub(msculptVec64(p), center))
		if d1 > d0 || p.Z != 0 {
			t.Fatalf("vertex %d moved from %v to %v, away from the stroke or off the plane", i, before.Positions[i], p)
		}
	}
}

func TestMeshSculptFrontFacesAndConnected(t *testing.T) {
	// A thin double-sided sheet: the top faces +Z and the bottom, 1 cm below, faces -Z.
	top := msculptTestGrid(10, 0, nil)
	bottom := msculptTestGrid(10, -0.01, nil)
	for i := 0; i < len(bottom.Indices); i += 3 {
		bottom.Indices[i+1], bottom.Indices[i+2] = bottom.Indices[i+2], bottom.Indices[i+1]
	}
	for i := range bottom.Normals {
		bottom.Normals[i] = math3d.Vec3{Z: -1}
	}
	dab := msculptDab([3]float64{0, 0, 0}, 0.4, 0.5)
	bottomMoved := func(b *scenemodel.Built) bool {
		for _, p := range b.Drawables[0].Parts[1].Mesh.Positions {
			if p.Z != -0.01 {
				return true
			}
		}
		return false
	}

	all := msculptTestBuilt(top, bottom)
	msculptRun(t, all, SculptOptions{Brush: SculptDraw, Strokes: dab})
	if !bottomMoved(all) {
		t.Fatal("without -front-faces the stroke should reach the sheet's far side")
	}
	front := msculptTestBuilt(msculptTestGrid(10, 0, nil), bottom)
	msculptRun(t, front, SculptOptions{Brush: SculptDraw, FrontFaces: true, Strokes: dab})
	if bottomMoved(front) {
		t.Fatal("-front-faces moved the sheet's far side")
	}

	// Two parallel sheets both facing +Z: only -connected keeps the stroke off the lower one.
	lower := msculptTestGrid(10, -0.01, nil)
	conn := msculptTestBuilt(msculptTestGrid(10, 0, nil), lower)
	msculptRun(t, conn, SculptOptions{Brush: SculptDraw, Connected: true, FrontFaces: true, Strokes: dab})
	if bottomMoved(conn) {
		t.Fatal("-connected moved a sheet the stroke is not on")
	}
	loose := msculptTestBuilt(msculptTestGrid(10, 0, nil), msculptTestGrid(10, -0.01, nil))
	msculptRun(t, loose, SculptOptions{Brush: SculptDraw, FrontFaces: true, Strokes: dab})
	if !bottomMoved(loose) {
		t.Fatal("without -connected the stroke should reach the nearby sheet")
	}
}

func TestMeshSculptRemeshSplitsStretchedEdgesAndStaysManifold(t *testing.T) {
	grab := [][]SculptPoint{{{Pos: [3]float64{0.5, 0, 0}, Radius: 0.25, Strength: 1}, {Pos: [3]float64{0.9, 0, 0}, Radius: 0.25, Strength: 1}}}
	opts := SculptOptions{Brush: SculptGrab, Strokes: grab, Remesh: 1.5, Symmetry: "x"}
	run := func(o SculptOptions) (*scenemodel.Built, SculptReport) {
		b := msculptTestBuilt(msculptTestSphere(0.5, 24, 12))
		return b, msculptRun(t, b, o)
	}

	b, rep := run(opts)
	if rep.EdgesSplit == 0 || rep.TrianglesAfter <= rep.TrianglesBefore || rep.VerticesAfter <= rep.VerticesBefore {
		t.Fatalf("pulling a spike out of the sphere split nothing: %+v", rep)
	}
	msculptAssertManifold(t, b)
	m := b.Drawables[0].Parts[0].Mesh
	if len(m.UVs) != len(m.Positions) || len(m.Normals) != len(m.Positions) || rep.TrianglesAfter != len(m.Indices)/3 {
		t.Fatalf("attributes out of step: %d positions, %d UVs, %d normals, %d triangles (report %d)", len(m.Positions), len(m.UVs), len(m.Normals), len(m.Indices)/3, rep.TrianglesAfter)
	}
	// The pulled area keeps edges near the input's: none longer than the ratio times the input's longest.
	before := msculptTestSphere(0.5, 24, 12)
	longest := func(m render3d.Mesh) float64 {
		var l float64
		for i := 0; i < len(m.Indices); i += 3 {
			for k := range 3 {
				l = max(l, msculptLen(msculptSub(msculptVec64(m.Positions[m.Indices[i+k]]), msculptVec64(m.Positions[m.Indices[i+(k+1)%3]]))))
			}
		}
		return l
	}
	if got, limit := longest(m), 1.5*longest(before); got > limit {
		t.Fatalf("longest edge %v after remeshing, want at most %v", got, limit)
	}
	noRemesh := opts
	noRemesh.Remesh = 0
	plain, _ := run(noRemesh)
	if got := longest(plain.Drawables[0].Parts[0].Mesh); got <= 1.5*longest(before) {
		t.Fatalf("the grab should stretch edges to more than 1.5 times without -remesh, longest is %v", got)
	}

	again, rep2 := run(opts)
	if !reflect.DeepEqual(b.Drawables[0].Parts[0].Mesh, again.Drawables[0].Parts[0].Mesh) || !reflect.DeepEqual(rep, rep2) {
		t.Fatal("remeshing is not deterministic")
	}

	capped := opts
	capped.MaxTriangles = rep.TrianglesBefore + 4
	_, crep := run(capped)
	if !crep.RemeshCapped || crep.TrianglesAfter > capped.MaxTriangles {
		t.Fatalf("max-triangles %d not honoured: %+v", capped.MaxTriangles, crep)
	}
}

func TestMeshSculptRemeshKeepsSeamsSplit(t *testing.T) {
	// The sphere's UV seam is the meridian through +X; dragging its middle upward stretches the seam's own edges below the grab.
	b := msculptTestBuilt(msculptTestSphere(0.5, 24, 12))
	grab := [][]SculptPoint{{{Pos: [3]float64{0.5, 0, 0}, Radius: 0.3, Strength: 1}, {Pos: [3]float64{0.5, 0.4, 0}, Radius: 0.3, Strength: 1}}}
	rep := msculptRun(t, b, SculptOptions{Brush: SculptGrab, Strokes: grab, Remesh: 1.5})
	if rep.EdgesSplit == 0 {
		t.Fatalf("nothing split: %+v", rep)
	}
	m := b.Drawables[0].Parts[0].Mesh
	uvsAt := map[[3]float32][]float32{}
	for i, p := range m.Positions {
		k := [3]float32{p.X, p.Y, p.Z}
		uvsAt[k] = append(uvsAt[k], m.UVs[i].X)
	}
	seam := 0
	for _, us := range uvsAt {
		has0, has1 := false, false
		for _, u := range us {
			has0 = has0 || u == 0
			has1 = has1 || u == 1
		}
		if has0 != has1 {
			t.Fatalf("a seam position lost one side: u values %v", us)
		}
		if has0 {
			seam++
		}
	}
	// The input's seam has 11 positions between the poles; split seam edges add more.
	if seam <= 11 {
		t.Fatalf("%d seam positions, want the split seam edges to add some to the input's 11", seam)
	}
	msculptAssertManifold(t, b)
}

// msculptCapStroke places 1.5/(0.25*1e-4)+1 = 60,001 stamps, within the cap alone but over it once -symmetry x mirrors each one.
var msculptCapStroke = [][]SculptPoint{{{Pos: [3]float64{0, 0, 0}, Radius: 1e-4, Strength: 0.5}, {Pos: [3]float64{1.5, 0, 0}, Radius: 1e-4, Strength: 0.5}}}

func TestMeshSculptStampCapCountsMirrors(t *testing.T) {
	opts := SculptOptions{Brush: SculptDraw, Falloff: "smooth", Spacing: msculptDefaultSpacing, Strokes: msculptCapStroke}
	if err := msculptValidate(&opts); err != nil {
		t.Fatalf("unmirrored: %v", err)
	}
	opts.Symmetry = "x"
	if err := msculptValidate(&opts); err == nil || !strings.Contains(err.Error(), "stamps") {
		t.Fatalf("-symmetry x: error %v, want the stamp cap", err)
	}
	grab := SculptOptions{Brush: SculptGrab, Falloff: "smooth", Spacing: msculptDefaultSpacing, Symmetry: "xyz"}
	for range msculptMaxStamps/8 + 1 {
		grab.Strokes = append(grab.Strokes, []SculptPoint{{Radius: 0.1, Strength: 1}, {Pos: [3]float64{0, 0, 0.1}, Radius: 0.1, Strength: 1}})
	}
	if err := msculptValidate(&grab); err == nil || !strings.Contains(err.Error(), "stamps") {
		t.Fatalf("grab with -symmetry xyz: error %v, want the stamp cap", err)
	}
}

func TestMeshSculptRefusals(t *testing.T) {
	grid := func() *scenemodel.Built { return msculptTestBuilt(msculptTestGrid(4, 0, nil)) }
	dab := msculptDab([3]float64{0, 0, 0}, 0.6, 0.5)
	for _, tc := range []struct {
		opts SculptOptions
		want string
	}{
		{SculptOptions{Brush: "carve", Strokes: dab}, "unknown brush"},
		{SculptOptions{Brush: SculptSmooth, Invert: true, Strokes: dab}, "cannot be inverted"},
		{SculptOptions{Brush: SculptGrab, Strokes: dab}, "at least two points"},
		{SculptOptions{Brush: SculptFlatten, Strokes: msculptDab([3]float64{}, 0.6, 1.5)}, "at most 1"},
		{SculptOptions{Brush: SculptDraw, Strokes: dab, Remesh: 1}, "remesh"},
		{SculptOptions{Brush: SculptDraw, Strokes: dab, Symmetry: "w"}, "symmetry"},
		{SculptOptions{Brush: SculptDraw, Strokes: msculptDab([3]float64{5, 5, 5}, 0.1, 0.5)}, "no vertex lies within"},
		{SculptOptions{Brush: SculptDraw, Strokes: [][]SculptPoint{{{Pos: [3]float64{}, Radius: 0.05, Strength: 0.5}, {Pos: [3]float64{1e300, 0, 0}, Radius: 0.05, Strength: 0.5}}}}, "stamps"},
		{SculptOptions{Brush: SculptDraw, Strokes: [][]SculptPoint{{{Pos: [3]float64{}, Radius: 1e-7, Strength: 0.5}, {Pos: [3]float64{1, 0, 0}, Radius: 1e-7, Strength: 0.5}}}}, "stamps"},
		{SculptOptions{Brush: SculptDraw, Symmetry: "x", Strokes: msculptCapStroke}, "stamps"},
	} {
		opts := tc.opts
		opts.Falloff, opts.Spacing = "smooth", msculptDefaultSpacing
		if _, err := SculptBuilt(grid(), opts); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%+v: error %v, want one containing %q", tc.opts, err, tc.want)
		}
	}

	skinned := grid()
	d := skinned.Drawables[0]
	d.Skin = &scenemodel.Skin{}
	n := len(d.Parts[0].Mesh.Positions)
	d.Parts[0].Skin = &scenemodel.PartSkin{Joints: make([][4]uint16, n), Weights: make([]math3d.Vec4, n)}
	if _, err := SculptBuilt(skinned, SculptOptions{Brush: SculptDraw, Falloff: "smooth", Spacing: 0.25, Strokes: dab, Remesh: 1.5}); err == nil || !strings.Contains(err.Error(), "skinned") {
		t.Fatalf("-remesh on a skinned part: error %v", err)
	}
}

func TestParseSculptStroke(t *testing.T) {
	pts, err := ParseSculptStroke(" 0,1,2 ; 3,4,5,0.2  6,7,8,0.3,0.9 ", 0.05, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	want := []SculptPoint{{Pos: [3]float64{0, 1, 2}, Radius: 0.05, Strength: 0.5}, {Pos: [3]float64{3, 4, 5}, Radius: 0.2, Strength: 0.5}, {Pos: [3]float64{6, 7, 8}, Radius: 0.3, Strength: 0.9}}
	if !reflect.DeepEqual(pts, want) {
		t.Fatalf("got %+v, want %+v", pts, want)
	}
	for _, bad := range []string{"", "1,2", "1,2,3,4,5,6", "1,2,x", "1,2,NaN"} {
		if _, err := ParseSculptStroke(bad, 0.05, 0.5); err == nil {
			t.Fatalf("%q parsed", bad)
		}
	}
}
