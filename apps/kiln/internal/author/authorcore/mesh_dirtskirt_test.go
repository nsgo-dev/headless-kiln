package authorcore

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo-game/pkg/world3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneworldmesh"
)

// dskrTestPrism is the side walls of the polygon poly (x, z) from y0 to y1, facing out of its right side: out of a counter-clockwise polygon, into a clockwise one. The caps never cross the cut, so walls are all the slice sees.
func dskrTestPrism(poly [][2]float64, y0, y1 float64) sceneworldmesh.WorldMesh {
	var m sceneworldmesh.WorldMesh
	n := len(poly)
	for _, p := range poly {
		m.Verts = append(m.Verts, [3]float64{p[0], y0, p[1]})
	}
	for _, p := range poly {
		m.Verts = append(m.Verts, [3]float64{p[0], y1, p[1]})
	}
	for i := range n {
		j := (i + 1) % n
		a0, b0, a1, b1 := int32(i), int32(j), int32(n+i), int32(n+j)
		dx, dz := poly[j][0]-poly[i][0], poly[j][1]-poly[i][1]
		for _, t := range [][3]int32{{a0, b1, b0}, {a0, a1, b1}} {
			nrm, _ := mgndTriangleNormalArea(m.Verts[t[0]], m.Verts[t[1]], m.Verts[t[2]])
			if nrm[0]*dz-nrm[2]*dx < 0 {
				t[1], t[2] = t[2], t[1]
			}
			m.Tris = append(m.Tris, t)
		}
	}
	return m
}

func dskrTestBox(x0, x1, y0, y1, z0, z1 float64) sceneworldmesh.WorldMesh {
	return dskrTestPrism([][2]float64{{x0, z0}, {x1, z0}, {x1, z1}, {x0, z1}}, y0, y1)
}

// dskrTestPolyDist is the distance from (x, z) to the polygon's outline.
func dskrTestPolyDist(poly [][2]float64, x, z float64) float64 {
	best := math.Inf(1)
	for i := range poly {
		a, b := poly[i], poly[(i+1)%len(poly)]
		abx, abz := b[0]-a[0], b[1]-a[1]
		t := mgndClamp(((x-a[0])*abx+(z-a[1])*abz)/(abx*abx+abz*abz), 0, 1)
		best = min(best, math.Hypot(x-a[0]-t*abx, z-a[1]-t*abz))
	}
	return best
}

func dskrTestPolyInside(poly [][2]float64, x, z float64) bool {
	in := false
	for i := range poly {
		a, b := poly[i], poly[(i+1)%len(poly)]
		if (a[1] > z) != (b[1] > z) && x < a[0]+(z-a[1])*(b[0]-a[0])/(b[1]-a[1]) {
			in = !in
		}
	}
	return in
}

// dskrTestOverlaps counts pairs of skirt triangles whose interiors overlap seen from above.
func dskrTestOverlaps(t *testing.T, m render3d.Mesh) int {
	t.Helper()
	type tri [3][2]float64
	var tris []tri
	for i := 0; i+2 < len(m.Indices); i += 3 {
		var tr tri
		var cx, cz float64
		for k := range 3 {
			p := m.Positions[m.Indices[i+k]]
			tr[k] = [2]float64{float64(p.X), float64(p.Z)}
			cx += tr[k][0] / 3
			cz += tr[k][1] / 3
		}
		// Shrink toward the centroid so triangles that only share an edge or a corner do not count.
		for k := range 3 {
			tr[k][0] = cx + (tr[k][0]-cx)*(1-1e-4)
			tr[k][1] = cz + (tr[k][1]-cz)*(1-1e-4)
		}
		tris = append(tris, tr)
	}
	separated := func(a, b tri) bool {
		for _, s := range []tri{a, b} {
			for k := range 3 {
				p, q := s[k], s[(k+1)%3]
				ax, az := q[1]-p[1], p[0]-q[0]
				minA, maxA := math.Inf(1), math.Inf(-1)
				minB, maxB := math.Inf(1), math.Inf(-1)
				for _, v := range a {
					d := v[0]*ax + v[1]*az
					minA, maxA = min(minA, d), max(maxA, d)
				}
				for _, v := range b {
					d := v[0]*ax + v[1]*az
					minB, maxB = min(minB, d), max(maxB, d)
				}
				if maxA <= minB+1e-12 || maxB <= minA+1e-12 {
					return true
				}
			}
		}
		return false
	}
	n := 0
	for i := range tris {
		for j := i + 1; j < len(tris); j++ {
			if !separated(tris[i], tris[j]) {
				n++
				t.Logf("overlap %v %v", tris[i], tris[j])
			}
		}
	}
	return n
}

// dskrTestCovered reports whether a skirt triangle covers q seen from above.
func dskrTestCovered(m render3d.Mesh, q dskrVec2) bool {
	for i := 0; i+2 < len(m.Indices); i += 3 {
		var p [3]dskrVec2
		for k := range 3 {
			v := m.Positions[m.Indices[i+k]]
			p[k] = dskrVec2{float64(v.X), float64(v.Z)}
		}
		s0 := p[1].sub(p[0]).cross(q.sub(p[0]))
		s1 := p[2].sub(p[1]).cross(q.sub(p[1]))
		s2 := p[0].sub(p[2]).cross(q.sub(p[2]))
		if (s0 <= 1e-12 && s1 <= 1e-12 && s2 <= 1e-12) || (s0 >= -1e-12 && s1 >= -1e-12 && s2 >= -1e-12) {
			return true
		}
	}
	return false
}

// dskrTestCoverage checks the skirt covers every point within most of its width of the footprint, sampled every 2 cm.
func dskrTestCoverage(t *testing.T, m render3d.Mesh, polys [][][2]float64, w float64) {
	t.Helper()
	minX, minZ, maxX, maxZ := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, poly := range polys {
		for _, p := range poly {
			minX, maxX, minZ, maxZ = min(minX, p[0]), max(maxX, p[0]), min(minZ, p[1]), max(maxZ, p[1])
		}
	}
	for x := minX - w; x <= maxX+w; x += 0.02 {
		for z := minZ - w; z <= maxZ+w; z += 0.02 {
			d := math.Inf(1)
			inside := false
			for _, poly := range polys {
				d = min(d, dskrTestPolyDist(poly, x, z))
				inside = inside || dskrTestPolyInside(poly, x, z)
			}
			if inside || d < 0.01 || d > 0.8*w {
				continue
			}
			if !dskrTestCovered(m, dskrVec2{x, z}) {
				t.Fatalf("(%.3f, %.3f), %.3f m from the footprint, is not covered", x, z, d)
			}
		}
	}
}

// dskrTestBoundaryLoops counts the loops of the mesh's open edges, its vertices welded by position.
func dskrTestBoundaryLoops(m render3d.Mesh) int {
	weld := map[[3]int64]int{}
	id := make([]int, len(m.Positions))
	for i, p := range m.Positions {
		k := [3]int64{int64(math.Round(float64(p.X) * 1e5)), int64(math.Round(float64(p.Y) * 1e5)), int64(math.Round(float64(p.Z) * 1e5))}
		if v, ok := weld[k]; ok {
			id[i] = v
		} else {
			weld[k] = len(weld)
			id[i] = weld[k]
		}
	}
	count := map[[2]int]int{}
	for i := 0; i+2 < len(m.Indices); i += 3 {
		for k := range 3 {
			a, b := id[m.Indices[i+k]], id[m.Indices[i+(k+1)%3]]
			if a > b {
				a, b = b, a
			}
			count[[2]int{a, b}]++
		}
	}
	parent := make([]int, len(weld))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			x = parent[x]
		}
		return x
	}
	onBoundary := map[int]bool{}
	for e, c := range count {
		if c == 1 {
			onBoundary[e[0]], onBoundary[e[1]] = true, true
			parent[find(e[0])] = find(e[1])
		}
	}
	roots := map[int]bool{}
	for v := range onBoundary {
		roots[find(v)] = true
	}
	return len(roots)
}

// dskrTestAlphaFollowsDistance checks every vertex lies outside the footprint and fades by its distance to it.
func dskrTestAlphaFollowsDistance(t *testing.T, m render3d.Mesh, polys [][][2]float64, w float64) {
	t.Helper()
	for i, p := range m.Positions {
		x, z := float64(p.X), float64(p.Z)
		d := math.Inf(1)
		for _, poly := range polys {
			if dskrTestPolyInside(poly, x, z) && dskrTestPolyDist(poly, x, z) > 1e-4 {
				t.Fatalf("vertex %d (%.4f, %.4f) lies inside the footprint", i, x, z)
			}
			d = min(d, dskrTestPolyDist(poly, x, z))
		}
		want := mgndClamp(1-d/w, 0, 1)
		if got := float64(m.LinearColors[i].W); math.Abs(got-want) > 2e-3 {
			t.Fatalf("vertex %d (%.4f, %.4f): alpha %.4f, want %.4f for distance %.4f", i, x, z, got, want, d)
		}
	}
}

func TestDirtSkirtCubeOnPlane(t *testing.T) {
	opts := DefaultDirtSkirtOptions()
	mesh, rep, ds, err := BuildDirtSkirt([]sceneworldmesh.WorldMesh{dskrTestBox(-0.5, 0.5, 0, 1, -0.5, 0.5)}, FlatDirtSkirtGround(0), opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 0 {
		t.Fatalf("diagnostics: %+v", ds)
	}
	if rep.Contours != 1 || rep.Holes != 0 || rep.Strips != 1 || rep.ClosedStrips != 1 || rep.ClampedVertices != 0 || rep.Triangles == 0 {
		t.Fatalf("report: %+v", rep)
	}
	if math.Abs(rep.ContactLength-4) > 1e-6 {
		t.Fatalf("contact length %v, want 4", rep.ContactLength)
	}
	if err := mesh.Validate(); err != nil {
		t.Fatal(err)
	}
	if n := dskrTestBoundaryLoops(mesh); n != 2 {
		t.Fatalf("open edges form %d loops, want a closed ring's inner and outer edge", n)
	}
	square := [][2]float64{{-0.5, -0.5}, {0.5, -0.5}, {0.5, 0.5}, {-0.5, 0.5}}
	dskrTestAlphaFollowsDistance(t, mesh, [][][2]float64{square}, opts.Width)
	var inner, outer int
	for i, p := range mesh.Positions {
		if math.Abs(float64(p.Y)-opts.Lift) > 1e-6 {
			t.Fatalf("vertex %d at y %v, want the lift %v", i, p.Y, opts.Lift)
		}
		if n := mesh.Normals[i]; n.Y < 0.999 {
			t.Fatalf("vertex %d normal %+v does not face up", i, n)
		}
		a := mesh.LinearColors[i].W
		uv := mesh.UVs[i]
		if math.Abs(float64(uv.Y)-(1-float64(a))*opts.Width) > 1e-5 {
			t.Fatalf("vertex %d: v %v is not its distance %v from the contact line", i, uv.Y, (1-float64(a))*opts.Width)
		}
		switch {
		case a == 1:
			inner++
		case a == 0:
			outer++
		}
	}
	if inner == 0 || outer == 0 {
		t.Fatalf("%d vertices at alpha 1 and %d at alpha 0, want both", inner, outer)
	}
	maxU := float32(0)
	for _, uv := range mesh.UVs {
		maxU = max(maxU, uv.X)
	}
	if math.Abs(float64(maxU)-math.Round(float64(maxU))) > 1e-4 || maxU < 4 {
		t.Fatalf("ring spans u up to %v, want a whole number of metres near its length", maxU)
	}
	if n := dskrTestOverlaps(t, mesh); n != 0 {
		t.Fatalf("%d overlapping triangle pairs", n)
	}
}

func TestDirtSkirtCylinderOnBumpySlope(t *testing.T) {
	height := func(x, z float64) float64 { return 0.25*x + 0.06*math.Sin(3*x)*math.Cos(2*z) }
	var gv [][3]float64
	var gt [][3]int32
	const cells = 48
	for r := 0; r <= cells; r++ {
		for c := 0; c <= cells; c++ {
			x, z := -2+4*float64(c)/cells, -2+4*float64(r)/cells
			gv = append(gv, [3]float64{x, height(x, z), z})
		}
	}
	for r := range cells {
		for c := range cells {
			i := int32(r*(cells+1) + c)
			gt = append(gt, [3]int32{i, i + cells + 1, i + 1}, [3]int32{i + 1, i + cells + 1, i + cells + 2})
		}
	}
	ground, err := MeshDirtSkirtGround(gv, gt)
	if err != nil {
		t.Fatal(err)
	}
	var circle [][2]float64
	for i := range 32 {
		a := 2 * math.Pi * float64(i) / 32
		circle = append(circle, [2]float64{0.3 + 0.4*math.Cos(a), -0.2 + 0.4*math.Sin(a)})
	}
	opts := DefaultDirtSkirtOptions()
	opts.Width, opts.Segments = 0.6, 6
	mesh, rep, ds, err := BuildDirtSkirt([]sceneworldmesh.WorldMesh{dskrTestPrism(circle, -1.5, 2)}, ground, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 0 || rep.Contours != 1 || rep.ClosedStrips != 1 || rep.Triangles == 0 {
		t.Fatalf("report %+v, diagnostics %+v", rep, ds)
	}
	for i, p := range mesh.Positions {
		g, ok := ground.Height(float64(p.X), float64(p.Z))
		if !ok {
			t.Fatalf("vertex %d off the ground", i)
		}
		// Vertices sit at the lift, a little higher where the terrain rises between them.
		if above := float64(p.Y) - g; above < opts.Lift-1e-5 || above > 2*opts.Lift {
			t.Fatalf("vertex %d is %.6f m above the terrain, want %v", i, above, opts.Lift)
		}
		if mesh.Normals[i].Y <= 0 {
			t.Fatalf("vertex %d normal %+v faces down", i, mesh.Normals[i])
		}
	}
	if rep.RaisedVertices == 0 {
		t.Fatal("no vertex rose over the bumps between them")
	}
	// Nowhere inside a triangle does the terrain come through the skirt.
	for i := 0; i+2 < len(mesh.Indices); i += 3 {
		a, b, c := mesh.Positions[mesh.Indices[i]], mesh.Positions[mesh.Indices[i+1]], mesh.Positions[mesh.Indices[i+2]]
		for _, w := range [][3]float64{{1. / 3, 1. / 3, 1. / 3}, {0.6, 0.2, 0.2}, {0.2, 0.6, 0.2}, {0.2, 0.2, 0.6}, {0.5, 0.5, 0}, {0, 0.5, 0.5}, {0.5, 0, 0.5}} {
			x := w[0]*float64(a.X) + w[1]*float64(b.X) + w[2]*float64(c.X)
			y := w[0]*float64(a.Y) + w[1]*float64(b.Y) + w[2]*float64(c.Y)
			z := w[0]*float64(a.Z) + w[1]*float64(b.Z) + w[2]*float64(c.Z)
			if g, ok := ground.Height(x, z); ok && y < g+opts.Lift-1e-5 {
				t.Fatalf("triangle %d dips %.6f m under the lift at (%.3f, %.3f)", i/3, g+opts.Lift-y, x, z)
			}
		}
	}
	if n := dskrTestOverlaps(t, mesh); n != 0 {
		t.Fatalf("%d overlapping triangle pairs", n)
	}
}

func TestDirtSkirtHeightmapGround(t *testing.T) {
	const n = 33
	hm := &world3d.Heightmap{Cols: n, Rows: n, CellSize: 0.125, HeightScale: 1, Origin: math3d.Vec3{X: -2, Z: -2}, Heights: make([]float32, n*n)}
	for r := range n {
		for c := range n {
			hm.Heights[r*n+c] = float32(0.05 * math.Sin(float64(c)*0.5) * math.Cos(float64(r)*0.4))
		}
	}
	node := scene3d.NewNode("hills")
	node.SetPosition(math3d.Vec3{X: 0.3, Y: 1, Z: -0.2})
	ground := heightmapDirtSkirtGround(&scenemodel.Terrain{Node: node, Heightmap: hm})
	if h, ok := ground.Height(0.3, -0.2); !ok || math.Abs(h-1-float64(hm.Heights[16*n+16])) > 1e-5 {
		t.Fatalf("height at the terrain's centre %v %v, want %v", h, ok, 1+hm.Heights[16*n+16])
	}
	opts := DefaultDirtSkirtOptions()
	mesh, rep, ds, err := BuildDirtSkirt([]sceneworldmesh.WorldMesh{dskrTestBox(0, 0.6, 0.5, 2, -0.5, 0.1)}, ground, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 0 || rep.ClosedStrips != 1 || rep.Triangles == 0 {
		t.Fatalf("report %+v, diagnostics %+v", rep, ds)
	}
	for i, p := range mesh.Positions {
		g, ok := ground.Height(float64(p.X), float64(p.Z))
		// Vertices rise over the lift where the terrain bends between them.
		if above := float64(p.Y) - g; !ok || above < opts.Lift-1e-5 || above > opts.Lift+0.02 {
			t.Fatalf("vertex %d is %.6f m above the terrain, want %v", i, above, opts.Lift)
		}
	}
}

func TestDirtSkirtConcaveFootprint(t *testing.T) {
	ell := [][2]float64{{0, 0}, {2, 0}, {2, 1}, {1, 1}, {1, 2}, {0, 2}}
	cases := []struct {
		name    string
		objects []sceneworldmesh.WorldMesh
		strips  int
		closed  int
	}{
		{"one L-shaped mesh", []sceneworldmesh.WorldMesh{dskrTestPrism(ell, 0, 1)}, 1, 1},
		// Two overlapping boxes make the same L; where one footprint covers the other's contact line the strips stop.
		{"two overlapping boxes", []sceneworldmesh.WorldMesh{dskrTestBox(0, 2, 0, 1, 0, 1), dskrTestBox(0, 1, 0, 1.5, 0, 2)}, 2, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultDirtSkirtOptions()
			opts.Width = 0.7
			mesh, rep, _, err := BuildDirtSkirt(tc.objects, FlatDirtSkirtGround(0), opts)
			if err != nil {
				t.Fatal(err)
			}
			if rep.Strips != tc.strips || rep.ClosedStrips != tc.closed || rep.ClampedVertices == 0 || rep.Triangles == 0 {
				t.Fatalf("report: %+v", rep)
			}
			if math.Abs(rep.ContactLength-8) > 1e-3 {
				t.Fatalf("contact length %v, want the L's perimeter 8", rep.ContactLength)
			}
			if n := dskrTestOverlaps(t, mesh); n != 0 {
				t.Fatalf("%d overlapping triangle pairs", n)
			}
			dskrTestAlphaFollowsDistance(t, mesh, [][][2]float64{ell}, opts.Width)
			dskrTestCoverage(t, mesh, [][][2]float64{ell}, opts.Width)
		})
	}
}

func TestDirtSkirtIslandsAndCourtyard(t *testing.T) {
	opts := DefaultDirtSkirtOptions()
	// Two boxes 0.3 m apart: their skirts meet halfway instead of crossing.
	a, b := dskrTestBox(0, 1, 0, 1, 0, 1), dskrTestBox(1.3, 2.3, 0, 1, 0, 1)
	mesh, rep, _, err := BuildDirtSkirt([]sceneworldmesh.WorldMesh{a, b}, FlatDirtSkirtGround(0), opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Contours != 2 || rep.ClosedStrips != 2 || rep.ClampedVertices == 0 {
		t.Fatalf("report: %+v", rep)
	}
	if n := dskrTestOverlaps(t, mesh); n != 0 {
		t.Fatalf("islands: %d overlapping triangle pairs", n)
	}
	dskrTestAlphaFollowsDistance(t, mesh, [][][2]float64{{{0, 0}, {1, 0}, {1, 1}, {0, 1}}, {{1.3, 0}, {2.3, 0}, {2.3, 1}, {1.3, 1}}}, opts.Width)

	// A walled yard: the inner walls face into the courtyard, which gets a skirt of its own.
	outer := dskrTestPrism([][2]float64{{0, 0}, {4, 0}, {4, 4}, {0, 4}}, 0, 2)
	inner := dskrTestPrism([][2]float64{{1, 1}, {1, 3}, {3, 3}, {3, 1}}, 0, 2)
	mesh, rep, _, err = BuildDirtSkirt([]sceneworldmesh.WorldMesh{outer, inner}, FlatDirtSkirtGround(0), opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Contours != 2 || rep.Holes != 1 || rep.ClosedStrips != 2 {
		t.Fatalf("courtyard report: %+v", rep)
	}
	yard := [][2]float64{{1, 1}, {3, 1}, {3, 3}, {1, 3}}
	for i, p := range mesh.Positions {
		x, z := float64(p.X), float64(p.Z)
		if dskrTestPolyInside(yard, x, z) || dskrTestPolyDist(yard, x, z) < 1e-4 {
			continue
		}
		if x > 1e-4 && x < 4-1e-4 && z > 1e-4 && z < 4-1e-4 {
			t.Fatalf("vertex %d (%.3f, %.3f) lies inside the wall", i, x, z)
		}
	}
	if n := dskrTestOverlaps(t, mesh); n != 0 {
		t.Fatalf("courtyard: %d overlapping triangle pairs", n)
	}
}

func TestDirtSkirtNoContact(t *testing.T) {
	_, rep, ds, err := BuildDirtSkirt([]sceneworldmesh.WorldMesh{dskrTestBox(-0.5, 0.5, 0.5, 1.5, -0.5, 0.5)}, FlatDirtSkirtGround(0), DefaultDirtSkirtOptions())
	if err != nil {
		t.Fatal(err)
	}
	if rep.Triangles != 0 || len(ds) != 1 || ds[0].Code != diag.CodeSkirtNoContact || ds[0].Severity != diag.Warning {
		t.Fatalf("report %+v, diagnostics %+v", rep, ds)
	}
}

func TestDirtSkirtOffGround(t *testing.T) {
	// A 2 m ground square with the box at its edge: the skirt past the edge is left out.
	ground, err := MeshDirtSkirtGround([][3]float64{{-1, 0, -1}, {1, 0, -1}, {1, 0, 1}, {-1, 0, 1}}, [][3]int32{{0, 2, 1}, {0, 3, 2}})
	if err != nil {
		t.Fatal(err)
	}
	mesh, rep, ds, err := BuildDirtSkirt([]sceneworldmesh.WorldMesh{dskrTestBox(0.3, 0.8, -1, 1, -0.2, 0.2)}, ground, DefaultDirtSkirtOptions())
	if err != nil {
		t.Fatal(err)
	}
	if rep.OffGroundVertices == 0 || rep.Triangles == 0 || len(ds) != 1 || ds[0].Code != diag.CodeSkirtOffGround {
		t.Fatalf("report %+v, diagnostics %+v", rep, ds)
	}
	for _, p := range mesh.Positions {
		if p.X > 1+1e-6 {
			t.Fatalf("vertex %+v past the ground's edge", p)
		}
	}
}

func TestDirtSkirtDeterministic(t *testing.T) {
	objects := []sceneworldmesh.WorldMesh{
		dskrTestPrism([][2]float64{{0, 0}, {2, 0}, {2, 1}, {1, 1}, {1, 2}, {0, 2}}, -0.2, 1),
		dskrTestBox(2.4, 3, 0, 1, 0, 0.6),
	}
	opts := DefaultDirtSkirtOptions()
	opts.UV = "world"
	m1, r1, _, err := BuildDirtSkirt(objects, FlatDirtSkirtGround(0), opts)
	if err != nil {
		t.Fatal(err)
	}
	m2, r2, _, err := BuildDirtSkirt(objects, FlatDirtSkirtGround(0), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(m1, m2) || !reflect.DeepEqual(r1, r2) {
		t.Fatal("two builds differ")
	}
	for i, p := range m1.Positions {
		if m1.UVs[i].X != p.X || m1.UVs[i].Y != p.Z {
			t.Fatalf("vertex %d: world UV %+v, want its X and Z %v %v", i, m1.UVs[i], p.X, p.Z)
		}
	}
}

func TestDirtSkirtFileGLB(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "rock.glb")
	writeGLB := func(path string, b *scenemodel.Built) {
		raw, _, err := sceneexportglb.ExportGLB(b, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeGLB(in, mgndTestBuiltFromMesh("rock", mgndTestCubeMesh(-0.5, 0.5, -0.2, 1, -0.5, 0.5)))
	terrain := filepath.Join(dir, "terrain.glb")
	writeGLB(terrain, mgndTestBuiltFromMesh("terrain", mgndTestCubeMesh(-3, 3, -1, 0, -3, 3)))

	load := func(path string) *scenemodel.Built {
		sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), filepath.Base(path), scenecore2.ImportOptions{})
		if err != nil || diag.HasErrors(ds) {
			t.Fatalf("reload %s: %v %+v", path, err, ds)
		}
		return sc.Built
	}
	skirtParts := func(b *scenemodel.Built) (skirt, other int, part scenemodel.Part) {
		for _, d := range b.Drawables {
			for _, p := range d.Parts {
				if p.Material.AlphaMode == render3d.AlphaBlend {
					skirt++
					part = p
				} else {
					other++
				}
			}
		}
		return
	}

	out := filepath.Join(dir, "rock-skirt.glb")
	opts := DefaultDirtSkirtOptions()
	opts.Ground = terrain
	rep, ds, err := DirtSkirtFile(in, out, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 0 || rep.Output != out || rep.GroundKind != "mesh" || rep.Triangles == 0 {
		t.Fatalf("report %+v, diagnostics %+v", rep, ds)
	}
	skirt, other, part := skirtParts(load(out))
	if skirt != 1 || other != 1 {
		t.Fatalf("output has %d skirt and %d other parts, want the rock and its skirt", skirt, other)
	}
	if part.Material.AlphaMode != render3d.AlphaBlend || len(part.VertexColors) != len(part.Mesh.Positions) {
		t.Fatalf("skirt material %+v with %d vertex colours for %d vertices", part.Material.AlphaMode, len(part.VertexColors), len(part.Mesh.Positions))
	}
	minA, maxA := float32(1), float32(0)
	for _, c := range part.VertexColors {
		minA, maxA = min(minA, c.W), max(maxA, c.W)
	}
	if minA > 1e-3 || maxA < 1-1e-3 {
		t.Fatalf("COLOR_0 alpha spans [%v, %v], want 0 to 1", minA, maxA)
	}

	only := filepath.Join(dir, "skirt-only.glb")
	opts.Only = true
	if _, _, err := DirtSkirtFile(in, only, opts); err != nil {
		t.Fatal(err)
	}
	if skirt, other, _ := skirtParts(load(only)); skirt != 1 || other != 0 {
		t.Fatalf("-only output has %d skirt and %d other parts", skirt, other)
	}

	// Floating above the ground: a warning and no file.
	opts.Only, opts.Ground, opts.GroundY = false, "", -1
	missing := filepath.Join(dir, "none.glb")
	rep, ds, err = DirtSkirtFile(in, missing, opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Output != "" || len(ds) != 1 || ds[0].Code != diag.CodeSkirtNoContact {
		t.Fatalf("report %+v, diagnostics %+v", rep, ds)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("wrote %s for an object off the ground", missing)
	}
}

func TestDirtSkirtFileScene(t *testing.T) {
	dir := t.TempDir()
	doc := `version: 4
name: yard
layers:
  - name: main
    objects:
      - id: cam
        "y": 3
        posZ: 6
        rotX: -0.4
        camera:
          fov: 45
          current: true
      - id: ground
        scaleX: 8
        scaleZ: 8
        mesh: plane
      - id: crate
        "y": 0.4
        mesh: box
`
	path := filepath.Join(dir, "yard.scene.yaml")
	if err := os.WriteFile(path, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "yard-skirt.glb")
	opts := DefaultDirtSkirtOptions()
	opts.Ground = "ground"
	rep, ds, err := DirtSkirtFile(path, out, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 0 || rep.GroundKind != "mesh" || rep.Objects != 1 || rep.Contours != 1 || rep.Triangles == 0 {
		t.Fatalf("report %+v, diagnostics %+v", rep, ds)
	}
	opts.Ground = "nothing"
	if _, _, err := DirtSkirtFile(path, out, opts); err == nil || !strings.Contains(err.Error(), "neither an object") {
		t.Fatalf("unknown ground: %v", err)
	}
}
