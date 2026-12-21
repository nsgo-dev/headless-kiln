package authormeshdecimate

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshselect"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// dissolveCylinder is a closed cylinder of radius 1 around Z with segs sides and one ring of vertices at each height, a UV seam down the side and fan caps with their own vertices.
func dissolveCylinder(segs int, heights []float32) render3d.Mesh {
	var m render3d.Mesh
	ring := uint32(segs + 1)
	for r, z := range heights {
		for s := 0; s <= segs; s++ {
			th := 2 * math.Pi * float64(s%segs) / float64(segs)
			c, sn := float32(math.Cos(th)), float32(math.Sin(th))
			m.Positions = append(m.Positions, math3d.Vec3{X: c, Y: sn, Z: z})
			m.Normals = append(m.Normals, math3d.Vec3{X: c, Y: sn})
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(s) / float32(segs), Y: float32(r) / float32(len(heights)-1)})
		}
	}
	for r := range len(heights) - 1 {
		for s := range segs {
			i0 := uint32(r)*ring + uint32(s)
			i1 := i0 + ring
			m.Indices = append(m.Indices, i0, i0+1, i1+1, i0, i1+1, i1)
		}
	}
	for _, top := range []bool{false, true} {
		z, nz := heights[0], float32(-1)
		if top {
			z, nz = heights[len(heights)-1], 1
		}
		c := uint32(len(m.Positions))
		m.Positions = append(m.Positions, math3d.Vec3{Z: z})
		m.Normals = append(m.Normals, math3d.Vec3{Z: nz})
		m.UVs = append(m.UVs, math3d.Vec2{X: 0.5, Y: 0.5})
		for s := range segs {
			th := 2 * math.Pi * float64(s) / float64(segs)
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(math.Cos(th)), Y: float32(math.Sin(th)), Z: z})
			m.Normals = append(m.Normals, math3d.Vec3{Z: nz})
			m.UVs = append(m.UVs, math3d.Vec2{X: 0.5 + 0.5*float32(math.Cos(th)), Y: 0.5 + 0.5*float32(math.Sin(th))})
		}
		for s := range uint32(segs) {
			a, b := c+1+s, c+1+(s+1)%uint32(segs)
			if top {
				m.Indices = append(m.Indices, c, a, b)
			} else {
				m.Indices = append(m.Indices, c, b, a)
			}
		}
	}
	return m
}

// dissolveGrid is a flat cols x rows grid of unit quads in the XY plane, facing +Z.
func dissolveGrid(cols, rows int) render3d.Mesh {
	var m render3d.Mesh
	for r := 0; r <= rows; r++ {
		for c := 0; c <= cols; c++ {
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(c), Y: float32(r)})
			m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
		}
	}
	stride := uint32(cols + 1)
	for r := range rows {
		for c := range cols {
			i0 := uint32(r)*stride + uint32(c)
			m.Indices = append(m.Indices, i0, i0+1, i0+stride+1, i0, i0+stride+1, i0+stride)
		}
	}
	return m
}

// weldedStats counts m's distinct positions, its position edges used by one triangle and by more than two, and its signed volume and area.
func weldedStats(m render3d.Mesh) (verts, boundary, nonManifold int, volume, area float64) {
	posID := authormeshchair.BuildPositionIDs(m.Positions)
	distinct := map[uint32]bool{}
	counts := map[[2]uint32]int{}
	for i := 0; i+2 < len(m.Indices); i += 3 {
		t := [3]uint32{m.Indices[i], m.Indices[i+1], m.Indices[i+2]}
		for k := range 3 {
			distinct[posID[t[k]]] = true
			if a, b := posID[t[k]], posID[t[(k+1)%3]]; a != b {
				counts[authormeshchair.U32EdgeKey(a, b)]++
			}
		}
		a, b, c := m.Positions[t[0]], m.Positions[t[1]], m.Positions[t[2]]
		volume += float64(a.Dot(b.Cross(c))) / 6
		area += float64(b.Sub(a).Cross(c.Sub(a)).Len()) / 2
	}
	for _, c := range counts {
		switch {
		case c == 1:
			boundary++
		case c > 2:
			nonManifold++
		}
	}
	return len(distinct), boundary, nonManifold, volume, area
}

func edgeAt(a, b [3]float64) []authormeshselect.EdgeList {
	return []authormeshselect.EdgeList{{File: "edges.txt", Edges: []authormeshselect.Edge{{ByPos: true, Pos: [2][3]float64{a, b}}}}}
}

func ringsAt(m render3d.Mesh) map[float32]int {
	posID := authormeshchair.BuildPositionIDs(m.Positions)
	seen := map[uint32]bool{}
	out := map[float32]int{}
	for i, p := range m.Positions {
		if seen[posID[i]] || p.X*p.X+p.Y*p.Y < 0.5 {
			continue
		}
		seen[posID[i]] = true
		out[float32(math.Round(float64(p.Z)*1e4)/1e4)]++
	}
	return out
}

func TestDissolveLoopOnCylinderRemovesExactlyThatLoop(t *testing.T) {
	const segs = 16
	heights := []float32{0, 0.5, 1, 1.5, 2}
	in := dissolveCylinder(segs, heights)
	th := 2 * math.Pi / segs
	seed := edgeAt([3]float64{1, 0, 1}, [3]float64{math.Cos(th), math.Sin(th), 1})
	out, rep, err := DissolveMesh(in, DissolveOptions{Loops: seed})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Loops != 1 || rep.DissolvedEdges != segs || rep.DissolvedVertices != segs || rep.KeptEdges != 0 {
		t.Fatalf("report %+v, want one loop of %d edges and %d vertices dissolved", rep, segs, segs)
	}
	// The ring at z = 1 is gone and every other ring keeps all its vertices.
	rings := ringsAt(out)
	if _, ok := rings[1]; ok || len(rings) != len(heights)-1 {
		t.Fatalf("rings by height %v, want every ring but z = 1", rings)
	}
	for _, z := range []float32{0, 0.5, 1.5, 2} {
		if rings[z] != segs {
			t.Fatalf("ring z = %v has %d vertices, want %d", z, rings[z], segs)
		}
	}
	// One fewer band of quads, the seam column's duplicate ring vertex gone too.
	if got, want := len(out.Indices)/3, len(in.Indices)/3-2*segs; got != want {
		t.Fatalf("%d triangles, want %d", got, want)
	}
	if got, want := len(out.Positions), len(in.Positions)-(segs+1); got != want {
		t.Fatalf("%d vertices, want %d", got, want)
	}
	_, b, nm, vol, _ := weldedStats(out)
	_, _, _, volIn, _ := weldedStats(in)
	if b != 0 || nm != 0 {
		t.Fatalf("%d boundary and %d non-manifold edges, want a closed manifold", b, nm)
	}
	if math.Abs(vol-volIn) > 1e-5 {
		t.Fatalf("volume %.6f, want %.6f unchanged", vol, volIn)
	}
	if len(out.UVs) != len(out.Positions) || len(out.Normals) != len(out.Positions) {
		t.Fatal("dissolve dropped UVs or normals")
	}
}

func TestDissolveVertexGroupMatchesLoop(t *testing.T) {
	const segs = 12
	m := dissolveCylinder(segs, []float32{0, 1, 2})
	cols := make([]math3d.Vec4, len(m.Positions))
	for i, p := range m.Positions {
		if p.Z == 1 {
			cols[i] = math3d.Vec4{X: 1, W: 1}
		}
	}
	node := scene3d.NewNode("cyl")
	b := &scenemodel.Built{Objects: map[string]*scene3d.Node{"cyl": node}, Drawables: []*scenemodel.Drawable{{Object: "cyl", Node: node, Parts: []scenemodel.Part{{Mesh: m, VertexColors: cols}}}}}
	rep, err := DissolveBuilt(b, DissolveOptions{VGroups: []string{"color:r"}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.DissolvedEdges != segs || rep.DissolvedVertices != segs {
		t.Fatalf("report %+v, want the %d ring edges and vertices dissolved", rep, segs)
	}
	out := b.Drawables[0].Parts[0]
	if rings := ringsAt(out.Mesh); rings[1] != 0 || rings[0] != segs || rings[2] != segs {
		t.Fatalf("rings by height %v, want z = 1 gone", rings)
	}
	if len(out.VertexColors) != len(out.Mesh.Positions) {
		t.Fatal("vertex colors no longer match the vertices")
	}
	if _, err := DissolveBuilt(b, DissolveOptions{VGroups: []string{"joint:Spine"}}); err == nil || !strings.Contains(err.Error(), "vertex group") {
		t.Fatalf("a missing vertex group gave %v, want an error naming it", err)
	}
}

func TestDissolveEdgeMergesFacesAndTwoEdgeVertices(t *testing.T) {
	in := dissolveGrid(2, 1)
	sel := edgeAt([3]float64{1, 0, 0}, [3]float64{1, 1, 0})
	out, rep, err := DissolveMesh(in, DissolveOptions{Edges: sel})
	if err != nil {
		t.Fatal(err)
	}
	if rep.DissolvedEdges != 1 || rep.DissolvedVertices != 2 || len(out.Positions) != 4 || len(out.Indices) != 6 {
		t.Fatalf("report %+v with %d vertices and %d triangles, want one quad", rep, len(out.Positions), len(out.Indices)/3)
	}
	if _, _, _, _, area := weldedStats(out); math.Abs(area-2) > 1e-6 {
		t.Fatalf("area %.6f, want 2", area)
	}
	kept, rep, err := DissolveMesh(in, DissolveOptions{Edges: sel, KeepVertices: true})
	if err != nil {
		t.Fatal(err)
	}
	if rep.DissolvedVertices != 0 || len(kept.Positions) != 6 || len(kept.Indices) != 12 {
		t.Fatalf("-keep-verts: report %+v with %d vertices and %d triangles, want a hexagon of 4 triangles", rep, len(kept.Positions), len(kept.Indices)/3)
	}
}

func TestDissolveVerticesMergesTheirFaces(t *testing.T) {
	in := dissolveGrid(2, 2)
	out, rep, err := DissolveMesh(in, DissolveOptions{Vertices: []authormeshselect.VertexList{{File: "v.txt", Vertices: []authormeshselect.Vertex{{Index: 4}}}}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.DissolvedVertices != 1 || len(out.Positions) != 8 || len(out.Indices) != 18 {
		t.Fatalf("report %+v with %d vertices and %d triangles, want an octagon of 6 triangles", rep, len(out.Positions), len(out.Indices)/3)
	}
	for _, p := range out.Positions {
		if p.X == 1 && p.Y == 1 {
			t.Fatal("the dissolved centre vertex remains")
		}
	}
	if _, b, nm, _, area := weldedStats(out); math.Abs(area-4) > 1e-6 || b != 8 || nm != 0 {
		t.Fatalf("area %.6f with %d boundary and %d non-manifold edges, want 4 with the 8 outline edges", area, b, nm)
	}
}

func TestDissolveKeepsTopologyValid(t *testing.T) {
	// A boundary edge has one face, so it stays.
	in := dissolveGrid(2, 1)
	out, rep, err := DissolveMesh(in, DissolveOptions{Edges: edgeAt([3]float64{0, 0, 0}, [3]float64{1, 0, 0})})
	if err != nil {
		t.Fatal(err)
	}
	if rep.DissolvedEdges != 0 || rep.KeptEdges != 1 || len(out.Indices) != len(in.Indices) {
		t.Fatalf("boundary edge: report %+v, want it kept", rep)
	}
	// Dissolving every edge between the eight faces around a 3x3 grid's centre would leave a ring-shaped face, so the last one stays.
	grid := dissolveGrid(3, 3)
	var ring []authormeshselect.Edge
	for _, e := range [][2][3]float64{{{1, 0, 0}, {1, 1, 0}}, {{2, 0, 0}, {2, 1, 0}}, {{2, 1, 0}, {3, 1, 0}}, {{2, 2, 0}, {3, 2, 0}}, {{2, 2, 0}, {2, 3, 0}}, {{1, 2, 0}, {1, 3, 0}}, {{0, 2, 0}, {1, 2, 0}}, {{0, 1, 0}, {1, 1, 0}}} {
		ring = append(ring, authormeshselect.Edge{ByPos: true, Pos: e})
	}
	out, rep, err = DissolveMesh(grid, DissolveOptions{Edges: []authormeshselect.EdgeList{{File: "ring.txt", Edges: ring}}, KeepVertices: true})
	if err != nil {
		t.Fatal(err)
	}
	if rep.KeptEdges == 0 {
		t.Fatalf("ring: report %+v, want an edge kept rather than a holed face", rep)
	}
	if _, b, nm, _, area := weldedStats(out); math.Abs(area-9) > 1e-6 || b != 12 || nm != 0 {
		t.Fatalf("ring: area %.6f with %d boundary and %d non-manifold edges, want 9 with the 12 outline edges", area, b, nm)
	}
	// An entry matching no edge is an error, not a silent no-op.
	if _, _, err := DissolveMesh(in, DissolveOptions{Edges: edgeAt([3]float64{5, 5, 5}, [3]float64{6, 6, 6})}); err == nil || !strings.Contains(err.Error(), "matches no connected pair") {
		t.Fatalf("an edge off the mesh gave %v", err)
	}
	if _, _, err := DissolveMesh(in, DissolveOptions{}); err == nil {
		t.Fatal("an empty selection dissolved")
	}
}

func TestDissolveBandOnCylinderStaysManifold(t *testing.T) {
	// Dissolving a band of a cylinder (both its rings and every edge between them) would merge faces round the curve until one folds back over itself; those edges stay so no triangulation cuts through the solid.
	const segs = 12
	m := dissolveCylinder(segs, []float32{0, 0.5, 1, 1.5, 2})
	cols := make([]math3d.Vec4, len(m.Positions))
	for i, p := range m.Positions {
		if p.X*p.X+p.Y*p.Y > 0.5 && (p.Z == 0.5 || p.Z == 1) {
			cols[i] = math3d.Vec4{X: 1, W: 1}
		}
	}
	node := scene3d.NewNode("cyl")
	b := &scenemodel.Built{Objects: map[string]*scene3d.Node{"cyl": node}, Drawables: []*scenemodel.Drawable{{Object: "cyl", Node: node, Parts: []scenemodel.Part{{Mesh: m, VertexColors: cols}}}}}
	rep, err := DissolveBuilt(b, DissolveOptions{VGroups: []string{"color:r"}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.DissolvedEdges == 0 || rep.KeptEdges == 0 {
		t.Fatalf("report %+v, want some band edges dissolved and the rest kept", rep)
	}
	_, bd, nm, vol, _ := weldedStats(b.Drawables[0].Parts[0].Mesh)
	_, _, _, volIn, _ := weldedStats(m)
	if bd != 0 || nm != 0 {
		t.Fatalf("%d boundary and %d non-manifold edges, want a closed manifold", bd, nm)
	}
	if vol <= 0.9*volIn || vol > volIn+1e-5 {
		t.Fatalf("volume %.4f, want close to %.4f", vol, volIn)
	}

	// Dissolving six neighbouring side edges merges seven quads round the curve: the faces that stay flat enough merge and nothing folds.
	var side []authormeshselect.Edge
	for s := range 6 {
		th := 2 * math.Pi * float64(s+1) / segs
		x, y := math.Cos(th), math.Sin(th)
		side = append(side, authormeshselect.Edge{ByPos: true, Pos: [2][3]float64{{x, y, 0.5}, {x, y, 1}}})
	}
	out, rep, err := DissolveMesh(m, DissolveOptions{Edges: []authormeshselect.EdgeList{{File: "side.txt", Edges: side}}, KeepVertices: true})
	if err != nil {
		t.Fatal(err)
	}
	_, bd, nm, vol, _ = weldedStats(out)
	if rep.DissolvedEdges == 0 || bd != 0 || nm != 0 || vol <= 0.95*volIn || vol > volIn+1e-5 {
		t.Fatalf("side edges: report %+v, %d boundary and %d non-manifold edges, volume %.4f (was %.4f), want a closed manifold that only flattens the band", rep, bd, nm, vol, volIn)
	}
	// No side triangle turns inward, as one folding across the solid would.
	for i := 0; i+2 < len(out.Indices); i += 3 {
		a, b, c := out.Positions[out.Indices[i]], out.Positions[out.Indices[i+1]], out.Positions[out.Indices[i+2]]
		n := b.Sub(a).Cross(c.Sub(a))
		if math.Abs(float64(n.Z)) > 0.5*float64(n.Len()) {
			continue
		}
		mid := a.Add(b).Add(c)
		if n.X*mid.X+n.Y*mid.Y <= 0 {
			t.Fatalf("side edges: triangle %v %v %v faces into the cylinder", a, b, c)
		}
	}
}

func TestDissolveStarAroundVertexLeavesOneQuad(t *testing.T) {
	// Each edge at the centre of a 2x2 grid: the last one goes with the dead end the third merge strips, and the vertices left between two edges go too.
	var star []authormeshselect.Edge
	for _, p := range [][3]float64{{1, 0, 0}, {0, 1, 0}, {2, 1, 0}, {1, 2, 0}} {
		star = append(star, authormeshselect.Edge{ByPos: true, Pos: [2][3]float64{{1, 1, 0}, p}})
	}
	out, rep, err := DissolveMesh(dissolveGrid(2, 2), DissolveOptions{Edges: []authormeshselect.EdgeList{{File: "star.txt", Edges: star}}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.DissolvedEdges != 4 || rep.KeptEdges != 0 || rep.DissolvedVertices != 5 || len(out.Positions) != 4 || len(out.Indices) != 6 {
		t.Fatalf("report %+v with %d vertices and %d triangles, want one quad", rep, len(out.Positions), len(out.Indices)/3)
	}
	if _, b, nm, _, area := weldedStats(out); math.Abs(area-4) > 1e-6 || b != 4 || nm != 0 {
		t.Fatalf("area %.6f with %d boundary and %d non-manifold edges, want a quad of area 4", area, b, nm)
	}
}

func TestDissolveLoopSeedAlsoListedAsEdge(t *testing.T) {
	// A loop seed also listed under Edges still walks its whole loop.
	seed := edgeAt([3]float64{0, 1, 0}, [3]float64{1, 1, 0})
	out, rep, err := DissolveMesh(dissolveGrid(3, 3), DissolveOptions{Edges: seed, Loops: seed})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Loops != 1 || rep.DissolvedEdges != 3 || rep.KeptEdges != 0 || rep.DissolvedVertices != 4 {
		t.Fatalf("report %+v, want the loop of 3 edges through the seed and its 4 vertices dissolved", rep)
	}
	// The outline loses the loop's two ends, leaving 10 edges round an area of 9.
	if _, b, nm, _, area := weldedStats(out); b != 10 || nm != 0 || math.Abs(area-9) > 1e-6 {
		t.Fatalf("%d boundary and %d non-manifold edges with area %.6f, want 10 outline edges round 9", b, nm, area)
	}
}

// dissolveCube is a closed cube from -1 to 1 with one quad per face, each face with its own vertices.
func dissolveCube() render3d.Mesh {
	var m render3d.Mesh
	for axis := range 3 {
		for _, s := range []float32{-1, 1} {
			// u, v span the face so that u x v points out along s on axis.
			u, v := (axis+1)%3, (axis+2)%3
			if s < 0 {
				u, v = v, u
			}
			base := uint32(len(m.Positions))
			for _, c := range [][2]float32{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
				var p, n [3]float32
				p[axis], p[u], p[v] = s, c[0], c[1]
				n[axis] = s
				m.Positions = append(m.Positions, math3d.Vec3{X: p[0], Y: p[1], Z: p[2]})
				m.Normals = append(m.Normals, math3d.Vec3{X: n[0], Y: n[1], Z: n[2]})
			}
			m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
		}
	}
	return m
}

func TestDissolveNeverCutsThroughTheSolid(t *testing.T) {
	// Three neighbouring vertical loops on an octagonal cylinder: the loops at 0 and 90 degrees each merge their two side columns into one flat face per row and the vertices left between two edges go too, while the loop at 45 degrees is kept, since merging across it would wrap the face half way round. That leaves the prism over the pentagon at -90, -45, 45, 135 and 180 degrees, with no triangle across a cap.
	cyl := dissolveCylinder(8, []float32{0, 0.5, 1, 1.5, 2})
	var loops []authormeshselect.Edge
	for s := range 3 {
		th := 2 * math.Pi * float64(s) / 8
		x, y := math.Cos(th), math.Sin(th)
		loops = append(loops, authormeshselect.Edge{ByPos: true, Pos: [2][3]float64{{x, y, 0.5}, {x, y, 1}}})
	}
	pentagon := 0.5 * (2*math.Sin(math.Pi/4) + 3)
	// A cube face bent round an edge or a corner has no triangulation on the surface, so the edges and the corner are kept rather than cut the cube or reuse an edge a neighbouring face has.
	l := edgeAt([3]float64{-1, -1, 1}, [3]float64{1, -1, 1})
	l[0].Edges = append(l[0].Edges, authormeshselect.Edge{ByPos: true, Pos: [2][3]float64{{1, -1, 1}, {1, 1, 1}}})
	for _, c := range []struct {
		name   string
		in     render3d.Mesh
		opts   DissolveOptions
		volume float64
		kept   int
	}{
		{"three neighbouring cylinder loops", cyl, DissolveOptions{Loops: []authormeshselect.EdgeList{{File: "loops.txt", Edges: loops}}}, 2 * pentagon, 4},
		{"one cube edge", dissolveCube(), DissolveOptions{Edges: edgeAt([3]float64{-1, -1, 1}, [3]float64{1, -1, 1})}, 8, 1},
		{"two neighbouring cube edges", dissolveCube(), DissolveOptions{Edges: l}, 8, 2},
		{"a cube corner", dissolveCube(), DissolveOptions{Vertices: []authormeshselect.VertexList{{File: "v.txt", Vertices: []authormeshselect.Vertex{{ByPos: true, Pos: [3]float64{1, 1, 1}}}}}}, 8, 1},
	} {
		out, rep, err := DissolveMesh(c.in, c.opts)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if _, bd, nm, vol, _ := weldedStats(out); bd != 0 || nm != 0 || math.Abs(vol-c.volume) > 1e-4 || rep.KeptEdges+rep.KeptVertices != c.kept {
			t.Errorf("%s: report %+v, %d boundary and %d non-manifold edges, volume %.4f, want a closed manifold of volume %.4f with %d edges or vertices kept", c.name, rep, bd, nm, vol, c.volume, c.kept)
		}
	}
}
