package authorsolidify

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

// cubeFace is one face of profileTestCube: its corner indices into the cube corners, wound outward, and its normal.
type cubeFace struct {
	v [4]int
	n math3d.Vec3
}

var profileCubeFaces = []cubeFace{
	{[4]int{0, 3, 2, 1}, math3d.Vec3{Z: -1}},
	{[4]int{4, 5, 6, 7}, math3d.Vec3{Z: 1}},
	{[4]int{0, 1, 5, 4}, math3d.Vec3{Y: -1}},
	{[4]int{3, 7, 6, 2}, math3d.Vec3{Y: 1}},
	{[4]int{0, 4, 7, 3}, math3d.Vec3{X: -1}},
	{[4]int{1, 2, 6, 5}, math3d.Vec3{X: 1}},
}

func profileCubeCorner(h float32, i int) math3d.Vec3 {
	c := [8]math3d.Vec3{{X: -h, Y: -h, Z: -h}, {X: h, Y: -h, Z: -h}, {X: h, Y: h, Z: -h}, {X: -h, Y: h, Z: -h}, {X: -h, Y: -h, Z: h}, {X: h, Y: -h, Z: h}, {X: h, Y: h, Z: h}, {X: -h, Y: h, Z: h}}
	return c[i]
}

// profileTestCube is a cube of half size h with split face vertices, normals and UVs, holding the faces keep picks.
func profileTestCube(h float32, keep func(f cubeFace) bool) render3d.Mesh {
	uvQuad := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	var m render3d.Mesh
	for _, f := range profileCubeFaces {
		if keep != nil && !keep(f) {
			continue
		}
		off := uint32(len(m.Positions))
		for k, ci := range f.v {
			m.Positions = append(m.Positions, profileCubeCorner(h, ci))
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, uvQuad[k])
		}
		m.Indices = append(m.Indices, off, off+1, off+2, off, off+2, off+3)
	}
	return m
}

func signedVolume(meshes ...render3d.Mesh) float64 {
	var vol6 float64
	for _, m := range meshes {
		for i := 0; i+2 < len(m.Indices); i += 3 {
			a, b, c := m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]]
			ax, ay, az := float64(a.X), float64(a.Y), float64(a.Z)
			bx, by, bz := float64(b.X), float64(b.Y), float64(b.Z)
			cx, cy, cz := float64(c.X), float64(c.Y), float64(c.Z)
			vol6 += ax*(by*cz-bz*cy) + ay*(bz*cx-bx*cz) + az*(bx*cy-by*cx)
		}
	}
	return vol6 / 6
}

// openEdges counts position edges used by one triangle (holes) and by more than two (non-manifold) over all meshes together.
func openEdges(meshes ...render3d.Mesh) (boundary, nonManifold int) {
	var all []math3d.Vec3
	var tris [][3]uint32
	for _, m := range meshes {
		off := uint32(len(all))
		all = append(all, m.Positions...)
		for i := 0; i+2 < len(m.Indices); i += 3 {
			tris = append(tris, [3]uint32{off + m.Indices[i], off + m.Indices[i+1], off + m.Indices[i+2]})
		}
	}
	posID := authormeshchair.BuildPositionIDs(all)
	counts := make(map[[2]uint32]int)
	for _, t := range tris {
		for k := range 3 {
			if a, b := posID[t[k]], posID[t[(k+1)%3]]; a != b {
				counts[authormeshchair.U32EdgeKey(a, b)]++
			}
		}
	}
	for _, c := range counts {
		switch {
		case c == 1:
			boundary++
		case c > 2:
			nonManifold++
		}
	}
	return boundary, nonManifold
}

// oneEdge selects the cube edge x = h, y = h by its end positions.
func oneEdge(h float64) []authormeshselect.EdgeList {
	return []authormeshselect.EdgeList{{File: "edge.txt", Edges: []authormeshselect.Edge{{ByPos: true, Pos: [2][3]float64{{h, h, -h}, {h, h, h}}}}}}
}

// profileUV is each output vertex near the beveled edge x = y = h in the profile frame around (h-w, h-w), u along x and v along y.
func profileUV(m render3d.Mesh, h, w float64) [][2]float64 {
	var out [][2]float64
	for _, p := range m.Positions {
		x, y := float64(p.X), float64(p.Y)
		if x > h-w-1e-5 && y > h-w-1e-5 {
			out = append(out, [2]float64{(x - (h - w)) / w, (y - (h - w)) / w})
		}
	}
	return out
}

func TestBevelSuperellipseProfileMatchesCurve(t *testing.T) {
	const h, w = 1.0, 0.25
	for _, shape := range []float64{0.1, 0.25, 0.5, 0.7, 0.9, 1} {
		m, rep, err := BevelMesh(profileTestCube(h, nil), BevelOptions{
			Width:    w,
			Segments: 8,
			AngleDeg: DefaultBevelAngleDeg,
			Profile:  BevelProfile{Kind: BevelProfileSuperellipse, Shape: shape},
			Select:   BevelSelect{Edges: oneEdge(h)},
		})
		if err != nil {
			t.Fatal(err)
		}
		if rep.BeveledEdges != 1 {
			t.Fatalf("shape %v: beveled %d edges, want 1", shape, rep.BeveledEdges)
		}
		if b, nm := openEdges(m); b != 0 || nm != 0 {
			t.Fatalf("shape %v: %d boundary and %d non-manifold edges, want a closed manifold", shape, b, nm)
		}
		r := BevelProfile{Kind: BevelProfileSuperellipse, Shape: shape}.superExponent()
		uvs := profileUV(m, h, w)
		if len(uvs) < 9 {
			t.Fatalf("shape %v: %d profile vertices, want at least 9", shape, len(uvs))
		}
		for _, q := range uvs {
			var got float64
			if math.IsInf(r, 1) {
				got = max(q[0], q[1])
			} else {
				got = math.Pow(max(q[0], 0), r) + math.Pow(max(q[1], 0), r)
			}
			if math.Abs(got-1) > 1e-4 {
				t.Fatalf("shape %v (r = %v): profile point (%.6f, %.6f) gives %.6f, want 1", shape, r, q[0], q[1], got)
			}
		}
	}
}

func TestBevelSuperellipseCornerOnSuperellipsoid(t *testing.T) {
	const h, w = 1.0, 0.3
	shape := 0.8
	m, rep, err := BevelMesh(profileTestCube(h, nil), BevelOptions{
		Width:    w,
		Segments: 6,
		AngleDeg: DefaultBevelAngleDeg,
		Profile:  BevelProfile{Kind: BevelProfileSuperellipse, Shape: shape},
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.BeveledEdges != 12 || rep.BeveledCorners != 8 {
		t.Fatalf("beveled %d edges and %d corners, want 12 and 8", rep.BeveledEdges, rep.BeveledCorners)
	}
	if b, nm := openEdges(m); b != 0 || nm != 0 {
		t.Fatalf("%d boundary and %d non-manifold edges, want a closed manifold", b, nm)
	}
	r := BevelProfile{Kind: BevelProfileSuperellipse, Shape: shape}.superExponent()
	n := 0
	for _, p := range m.Positions {
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
		if x < h-w+1e-5 || y < h-w+1e-5 || z < h-w+1e-5 {
			continue
		}
		n++
		u, v, s := (x-(h-w))/w, (y-(h-w))/w, (z-(h-w))/w
		if got := math.Pow(u, r) + math.Pow(v, r) + math.Pow(s, r); math.Abs(got-1) > 1e-4 {
			t.Fatalf("corner point (%.5f, %.5f, %.5f) gives %.6f on the superellipsoid, want 1", u, v, s, got)
		}
	}
	if n == 0 {
		t.Fatal("no corner patch vertex inside the +x+y+z corner")
	}
}

func TestBevelCustomProfileMatchesPolyline(t *testing.T) {
	const h, w = 1.0, 0.2
	step := [][2]float64{{1, 0}, {1, 0.5}, {0.5, 0.5}, {0.5, 1}, {0, 1}}
	onPolyline := func(q [2]float64) bool {
		for i := 0; i+1 < len(step); i++ {
			a, b := step[i], step[i+1]
			dx, dy := b[0]-a[0], b[1]-a[1]
			t := max(0, min(1, ((q[0]-a[0])*dx+(q[1]-a[1])*dy)/(dx*dx+dy*dy)))
			if math.Hypot(a[0]+t*dx-q[0], a[1]+t*dy-q[1]) < 1e-5 {
				return true
			}
		}
		return false
	}
	for _, segs := range []int{4, 9} {
		m, _, err := BevelMesh(profileTestCube(h, nil), BevelOptions{
			Width:    w,
			Segments: segs,
			AngleDeg: DefaultBevelAngleDeg,
			Profile:  BevelProfile{Kind: BevelProfileCustom, Points: step},
			Select:   BevelSelect{Edges: oneEdge(h)},
		})
		if err != nil {
			t.Fatal(err)
		}
		if b, nm := openEdges(m); b != 0 || nm != 0 {
			t.Fatalf("segments %d: %d boundary and %d non-manifold edges", segs, b, nm)
		}
		uvs := profileUV(m, h, w)
		seen := map[[2]float64]bool{}
		for _, q := range uvs {
			if !onPolyline(q) {
				t.Fatalf("segments %d: profile point (%.6f, %.6f) is off the custom profile", segs, q[0], q[1])
			}
			seen[[2]float64{math.Round(q[0] * 1e4), math.Round(q[1] * 1e4)}] = true
		}
		if segs == 4 {
			// With Segments+1 points the profile is used as given, so the inner step corner (0.5, 0.5) is a vertex.
			if !seen[[2]float64{5000, 5000}] {
				t.Fatalf("segments 4: the step corner (0.5, 0.5) is not a vertex; got %v", uvs)
			}
		}
	}
}

func TestBevelEdgeListBevelsOnlyChosenEdge(t *testing.T) {
	const h, w = 1.0, 0.2
	m, rep, err := BevelMesh(profileTestCube(h, nil), BevelOptions{Width: w, Segments: 1, AngleDeg: DefaultBevelAngleDeg, Select: BevelSelect{Edges: oneEdge(h)}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.BeveledEdges != 1 || rep.BeveledCorners != 0 {
		t.Fatalf("beveled %d edges and %d corners, want 1 and 0", rep.BeveledEdges, rep.BeveledCorners)
	}
	if b, nm := openEdges(m); b != 0 || nm != 0 {
		t.Fatalf("%d boundary and %d non-manifold edges, want a closed manifold", b, nm)
	}
	// A chamfer of width w along one edge of length 2h removes a prism of section w^2/2.
	want := 8*h*h*h - w*w/2*2*h
	if got := signedVolume(m); math.Abs(got-want) > 1e-5 {
		t.Fatalf("volume %.6f, want %.6f", got, want)
	}
	for _, p := range m.Positions {
		if float64(p.X) > h-1e-6 && float64(p.Y) > h-1e-6 {
			t.Fatalf("vertex %v remains on the chosen edge", p)
		}
	}
	// The other eleven edges stay sharp: the corner (h, -h, h) is still a vertex.
	if !hasVertex(m, math3d.Vec3{X: h, Y: -h, Z: h}) || !hasVertex(m, math3d.Vec3{X: -h, Y: h, Z: -h}) {
		t.Fatal("an unselected cube corner was cut")
	}
}

func hasVertex(m render3d.Mesh, p math3d.Vec3) bool {
	for _, q := range m.Positions {
		if q.Sub(p).Len() < 1e-6 {
			return true
		}
	}
	return false
}

// topRimVolume is the volume of a cube of half size h whose four top edges are chamfered by w: the top slab of height w is a frustum.
func topRimVolume(h, w float64) float64 {
	a1, a2 := 4*h*h, (2*h-2*w)*(2*h-2*w)
	return 4*h*h*(2*h-w) + w/3*(a1+a2+math.Sqrt(a1*a2))
}

func cubeBuilt(parts ...scenemodel.Part) *scenemodel.Built {
	node := scene3d.NewNode("cube")
	d := &scenemodel.Drawable{Object: "cube", Node: node, Parts: parts}
	return &scenemodel.Built{Objects: map[string]*scene3d.Node{"cube": node}, Drawables: []*scenemodel.Drawable{d}}
}

func TestBevelVertexGroupBevelsOnlyGroupEdges(t *testing.T) {
	const h, w = 1.0, 0.2
	m := profileTestCube(h, nil)
	cols := make([]math3d.Vec4, len(m.Positions))
	for i, p := range m.Positions {
		if p.Z > 0 {
			cols[i] = math3d.Vec4{X: 1, W: 1}
		} else {
			cols[i] = math3d.Vec4{W: 1}
		}
	}
	b := cubeBuilt(scenemodel.Part{Mesh: m, VertexColors: cols})
	rep, err := BevelBuilt(b, BevelOptions{Width: w, Segments: 1, AngleDeg: DefaultBevelAngleDeg, Select: BevelSelect{VGroups: []string{"color:r"}}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.BeveledEdges != 4 {
		t.Fatalf("beveled %d edges, want the 4 edges of the top face", rep.BeveledEdges)
	}
	out := b.Drawables[0].Parts[0].Mesh
	if bd, nm := openEdges(out); bd != 0 || nm != 0 {
		t.Fatalf("%d boundary and %d non-manifold edges", bd, nm)
	}
	if got, want := signedVolume(out), topRimVolume(h, w); math.Abs(got-want) > 1e-5 {
		t.Fatalf("volume %.6f, want %.6f", got, want)
	}
	if _, err := BevelBuilt(cubeBuilt(scenemodel.Part{Mesh: profileTestCube(h, nil)}), BevelOptions{Width: w, Select: BevelSelect{VGroups: []string{"color:r"}}}); err == nil || !strings.Contains(err.Error(), "vertex group") {
		t.Fatalf("a missing vertex group gave %v, want an error naming it", err)
	}
}

func TestBevelMaterialBoundaryBevelsBetweenParts(t *testing.T) {
	const h, w = 1.0, 0.2
	top := profileTestCube(h, func(f cubeFace) bool { return f.n.Z > 0 })
	rest := profileTestCube(h, func(f cubeFace) bool { return f.n.Z <= 0 })
	b := cubeBuilt(scenemodel.Part{Mesh: rest, MaterialID: 0}, scenemodel.Part{Mesh: top, MaterialID: 1})
	rep, err := BevelBuilt(b, BevelOptions{Width: w, Segments: 3, AngleDeg: DefaultBevelAngleDeg, Select: BevelSelect{Material: true}, Profile: BevelProfile{Kind: BevelProfileSuperellipse, Shape: 0.25}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.BeveledEdges != 4 || rep.Parts != 2 {
		t.Fatalf("beveled %d edges over %d parts, want 4 edges over 2 parts", rep.BeveledEdges, rep.Parts)
	}
	parts := b.Drawables[0].Parts
	if len(parts[0].Mesh.Indices) == 0 || len(parts[1].Mesh.Indices) == 0 {
		t.Fatal("a part lost all its triangles")
	}
	for _, p := range parts[1].Mesh.Positions {
		if float64(p.Z) < h-w-1e-6 {
			t.Fatalf("top part vertex %v left the top rim", p)
		}
	}
	if bd, nm := openEdges(parts[0].Mesh, parts[1].Mesh); bd != 0 || nm != 0 {
		t.Fatalf("%d boundary and %d non-manifold edges across both parts", bd, nm)
	}
	// Shape 0.25 is a straight chamfer whatever the segment count.
	if got, want := signedVolume(parts[0].Mesh, parts[1].Mesh), topRimVolume(h, w); math.Abs(got-want) > 1e-5 {
		t.Fatalf("volume %.6f, want %.6f", got, want)
	}
	if len(parts[0].Mesh.UVs) != len(parts[0].Mesh.Positions) || len(parts[1].Mesh.UVs) != len(parts[1].Mesh.Positions) {
		t.Fatal("a part lost its UVs")
	}
}

func TestBevelDefaultSelectMatchesAngle(t *testing.T) {
	cube := profileTestCube(1, nil)
	a, _, err := BevelMesh(cube, BevelOptions{Width: 0.1, Segments: 3, AngleDeg: 30})
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := BevelMesh(cube, BevelOptions{Width: 0.1, Segments: 3, AngleDeg: 30, Select: BevelSelect{Angle: true}, Profile: BevelProfile{Kind: BevelProfileCircle}})
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Positions) != len(b.Positions) || len(a.Indices) != len(b.Indices) {
		t.Fatal("explicit angle selection and circle profile differ from the defaults")
	}
	for i := range a.Positions {
		if a.Positions[i] != b.Positions[i] {
			t.Fatal("explicit angle selection and circle profile differ from the defaults")
		}
	}
}

func TestParseBevelProfileAndSelect(t *testing.T) {
	read := func(name string) ([]byte, error) {
		switch name {
		case "p.txt":
			return []byte("# step\n1 0\n1 0.5\n0.5,0.5\n0.5 1\n0 1\n"), nil
		case "e.json":
			return []byte(`[[0, 1], [[1, 1, -1], [1, 1, 1]]]`), nil
		}
		return []byte("[[1, 0], [0.2, 0.2]]"), nil
	}
	p, err := ParseBevelProfile("superellipse:0.8", read)
	if err != nil || p.Kind != BevelProfileSuperellipse || p.Shape != 0.8 {
		t.Fatalf("superellipse:0.8 = %+v, %v", p, err)
	}
	if p, err = ParseBevelProfile("custom:p.txt", read); err != nil || len(p.Points) != 5 {
		t.Fatalf("custom:p.txt = %+v, %v", p, err)
	}
	for _, bad := range []string{"superellipse:1.5", "custom:bad.json", "custom:", "round", "circle:1"} {
		if _, err := ParseBevelProfile(bad, read); err == nil {
			t.Fatalf("%q parsed, want an error", bad)
		}
	}
	s, err := ParseBevelSelect("angle, material, vgroup:color:r, edges:e.json", read)
	if err != nil || !s.Angle || !s.Material || len(s.VGroups) != 1 || s.VGroups[0] != "color:r" || len(s.Edges) != 1 || len(s.Edges[0].Edges) != 2 {
		t.Fatalf("select list = %+v, %v", s, err)
	}
	if s, err := ParseBevelSelect("", read); err != nil || !s.Angle || s.Explicit() {
		t.Fatalf("empty select = %+v, %v", s, err)
	}
	if _, err := ParseBevelSelect("sharp", read); err == nil {
		t.Fatal("unknown source parsed")
	}
	if err := (&BevelOptions{Width: 0.1, Affect: BevelAffectVertices, Profile: BevelProfile{Kind: BevelProfileSuperellipse, Shape: 0.3}}).Normalize(); err == nil {
		t.Fatal("a superellipse vertex bevel normalized, want an error")
	}
}
