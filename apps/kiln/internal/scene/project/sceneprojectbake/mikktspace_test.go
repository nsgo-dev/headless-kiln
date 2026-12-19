package sceneprojectbake

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// mikkTestSphere is a UV sphere of radius r with a seam at u = 0/1, laid out as glTF reads an image: u grows with longitude seen from outside, v grows from the north pole down, so every tangent should have W = +1.
func mikkTestSphere(segs, rings int, r float32) render3d.Mesh {
	var m render3d.Mesh
	for i := 0; i <= rings; i++ {
		theta := math.Pi * float64(i) / float64(rings)
		for j := 0; j <= segs; j++ {
			phi := 2 * math.Pi * float64(j) / float64(segs)
			n := math3d.Vec3{X: float32(math.Sin(theta) * math.Cos(phi)), Y: float32(math.Cos(theta)), Z: float32(-math.Sin(theta) * math.Sin(phi))}
			m.Positions = append(m.Positions, n.Scale(r))
			m.Normals = append(m.Normals, n)
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(j) / float32(segs), Y: float32(i) / float32(rings)})
		}
	}
	row := uint32(segs + 1)
	for i := range uint32(rings) {
		for j := range uint32(segs) {
			a, b, c, d := i*row+j, i*row+j+1, (i+1)*row+j, (i+1)*row+j+1
			if i > 0 {
				m.Indices = append(m.Indices, a, c, b)
			}
			if i < uint32(rings)-1 {
				m.Indices = append(m.Indices, b, c, d)
			}
		}
	}
	return m
}

func mikkVec3(t math3d.Vec4) math3d.Vec3 { return math3d.Vec3{X: t.X, Y: t.Y, Z: t.Z} }

func mikkCheckFrame(t *testing.T, label string, m render3d.Mesh) {
	t.Helper()
	for i, tg := range m.Tangents {
		tv := mikkVec3(tg)
		if d := math.Abs(float64(tv.Dot(m.Normals[i]))); d > 1e-5 {
			t.Fatalf("%s vertex %d: tangent %+v not orthogonal to normal %+v (dot %g)", label, i, tg, m.Normals[i], d)
		}
		if l := float64(tv.Len()); math.Abs(l-1) > 1e-5 {
			t.Fatalf("%s vertex %d: tangent length %g", label, i, l)
		}
		if tg.W != 1 && tg.W != -1 {
			t.Fatalf("%s vertex %d: W = %g", label, i, tg.W)
		}
	}
}

func TestMikkTSpaceCube(t *testing.T) {
	m := makeUnitBoxMesh(0.5, 0.5, 0.5)
	if err := scenemesh.MikkTSpaceTangents(&m); err != nil {
		t.Fatal(err)
	}
	mikkCheckFrame(t, "cube", m)
	// Each face's corners 0..3 carry UVs (0,1) (1,1) (1,0) (0,0): +U runs from corner 0 to 1, and up the image (decreasing V) from corner 0 to 3.
	for f := range 6 {
		base := 4 * f
		wantT := m.Positions[base+1].Sub(m.Positions[base]).Norm()
		wantB := m.Positions[base+3].Sub(m.Positions[base]).Norm()
		for k := range 4 {
			tg := m.Tangents[base+k]
			if mikkVec3(tg).Sub(wantT).Len() > 1e-6 || tg.W != 1 {
				t.Fatalf("face %d corner %d: tangent %+v, want %+v W=+1", f, k, tg, wantT)
			}
			if b := m.Normals[base+k].Cross(mikkVec3(tg)).Scale(tg.W); b.Sub(wantB).Len() > 1e-6 {
				t.Fatalf("face %d corner %d: bitangent %+v, want %+v", f, k, b, wantB)
			}
		}
	}

	// The handedness is NSGo Game's: Build's own tangents for a normal-mapped part (GenerateTangents with W negated) agree on every vertex.
	g := makeUnitBoxMesh(0.5, 0.5, 0.5)
	if err := g.GenerateTangents(); err != nil {
		t.Fatal(err)
	}
	for i := range g.Tangents {
		if -g.Tangents[i].W != m.Tangents[i].W {
			t.Fatalf("vertex %d: W %g, NSGo Game's convention gives %g", i, m.Tangents[i].W, -g.Tangents[i].W)
		}
	}
}

func TestMikkTSpaceSphereSeam(t *testing.T) {
	const segs, rings = 24, 12
	m := mikkTestSphere(segs, rings, 1)
	if err := scenemesh.MikkTSpaceTangents(&m); err != nil {
		t.Fatal(err)
	}
	mikkCheckFrame(t, "sphere", m)
	maxDev := math.Cos(math.Pi/segs) - 1e-4
	row := segs + 1
	for i := 1; i < rings; i++ {
		for j := 0; j <= segs; j++ {
			v := i*row + j
			tg := m.Tangents[v]
			if tg.W != 1 {
				t.Fatalf("vertex %d,%d: W = %g, want +1", i, j, tg.W)
			}
			// +U is increasing longitude, d/dphi of the parameterization.
			phi := 2 * math.Pi * float64(j) / segs
			want := math3d.Vec3{X: float32(-math.Sin(phi)), Z: float32(-math.Cos(phi))}
			if d := float64(mikkVec3(tg).Dot(want)); d < maxDev {
				t.Fatalf("vertex %d,%d: tangent %+v is %.2f degrees off +U %+v", i, j, tg, math.Acos(d)*180/math.Pi, want)
			}
		}
		// The seam's two copies share position and normal but not UV, so each takes only its own side's triangles; on a sphere those mirror each other about +U.
		a, b := mikkVec3(m.Tangents[i*row]), mikkVec3(m.Tangents[i*row+segs])
		if a.Sub(b).Len() > 2e-6 && math.Abs(float64(a.Y+b.Y)) > 1e-5 {
			t.Fatalf("ring %d: seam tangents %+v and %+v are not mirror images", i, a, b)
		}
	}

	// Vertices that share position, normal and UV share a tangent: the same sphere unindexed, one vertex per corner, gives every corner its indexed vertex's tangent bit for bit.
	idx := mikkTestSphere(segs, rings, 1)
	var flat render3d.Mesh
	for _, vi := range idx.Indices {
		flat.Positions = append(flat.Positions, idx.Positions[vi])
		flat.Normals = append(flat.Normals, idx.Normals[vi])
		flat.UVs = append(flat.UVs, idx.UVs[vi])
	}
	if err := scenemesh.MikkTSpaceTangents(&flat); err != nil {
		t.Fatal(err)
	}
	for c, vi := range idx.Indices {
		if flat.Tangents[c] != m.Tangents[vi] {
			t.Fatalf("corner %d: unindexed tangent %+v, indexed vertex %d has %+v", c, flat.Tangents[c], vi, m.Tangents[vi])
		}
	}

	// Deterministic: a second run is bit-identical.
	again := mikkTestSphere(segs, rings, 1)
	if err := scenemesh.MikkTSpaceTangents(&again); err != nil {
		t.Fatal(err)
	}
	for i := range m.Tangents {
		if again.Tangents[i] != m.Tangents[i] {
			t.Fatalf("vertex %d: run 2 gave %+v, run 1 %+v", i, again.Tangents[i], m.Tangents[i])
		}
	}
}

// mikkTestStrip is two unit quads side by side in the XY plane facing +Z; the left one is laid out as glTF reads an image (u along +X, v down -Y) and the right one mirrors U back across x = 1. shared welds the middle column, whose UVs match on both sides.
func mikkTestStrip(shared bool) render3d.Mesh {
	var m render3d.Mesh
	add := func(x, y, u, v float32) uint32 {
		m.Positions = append(m.Positions, math3d.Vec3{X: x, Y: y})
		m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
		m.UVs = append(m.UVs, math3d.Vec2{X: u, Y: v})
		return uint32(len(m.Positions) - 1)
	}
	l0, l1, l2, l3 := add(0, 0, 0, 1), add(1, 0, 1, 1), add(1, 1, 1, 0), add(0, 1, 0, 0)
	r0, r3 := l1, l2
	if !shared {
		r0, r3 = add(1, 0, 1, 1), add(1, 1, 1, 0)
	}
	r1, r2 := add(2, 0, 0, 1), add(2, 1, 0, 0)
	m.Indices = []uint32{l0, l1, l2, l0, l2, l3, r0, r1, r2, r0, r2, r3}
	return m
}

func TestMikkTSpaceMirroredUV(t *testing.T) {
	m := mikkTestStrip(false)
	if err := scenemesh.MikkTSpaceTangents(&m); err != nil {
		t.Fatal(err)
	}
	mikkCheckFrame(t, "strip", m)
	for i, tg := range m.Tangents {
		want := math3d.Vec4{X: 1, W: 1}
		if i >= 4 {
			want = math3d.Vec4{X: -1, W: -1} // +U runs along -X and the UVs are mirrored
		}
		if tg != want {
			t.Fatalf("vertex %d: tangent %+v, want %+v", i, tg, want)
		}
	}

	// Shared mirror-line vertices: MikkTSpace gives their corners on each side that side's space, and the vertex keeps the first.
	s := mikkTestStrip(true)
	mm := &scenemesh.MikkMesh{Idx: s.Indices}
	for i := range s.Positions {
		p, n := s.Positions[i], s.Normals[i]
		mm.Pos = append(mm.Pos, scenemesh.MikkVec{X: p.X, Y: p.Y, Z: p.Z})
		mm.Nrm = append(mm.Nrm, scenemesh.MikkVec{X: n.X, Y: n.Y, Z: n.Z})
		mm.Uv = append(mm.Uv, [2]float32{s.UVs[i].X, s.UVs[i].Y})
	}
	corners := scenemesh.MikkCorners(mm, len(s.Indices)/3)
	for c, ts := range corners {
		wantOrient := c >= 6 // mirrored triangles preserve orientation in raw glTF UVs, so their glTF W is -1
		if !ts.Assigned || ts.Orient != wantOrient {
			t.Fatalf("corner %d: assigned=%v orient=%v, want orient %v", c, ts.Assigned, ts.Orient, wantOrient)
		}
	}
	if err := scenemesh.MikkTSpaceTangents(&s); err != nil {
		t.Fatal(err)
	}
	if s.Tangents[1].W != 1 || s.Tangents[2].W != 1 || s.Tangents[4].W != -1 {
		t.Fatalf("shared strip tangents %+v", s.Tangents)
	}
}

func TestMikkTSpaceDegenerateTriangles(t *testing.T) {
	plain := makeUnitBoxMesh(0.5, 0.5, 0.5)
	if err := scenemesh.MikkTSpaceTangents(&plain); err != nil {
		t.Fatal(err)
	}

	m := makeUnitBoxMesh(0.5, 0.5, 0.5)
	n := uint32(len(m.Positions))
	// dup welds to vertex 0 (same position, normal and UV) and is only drawn by a zero-area triangle, which copies vertex 0's space.
	m.Positions = append(m.Positions, m.Positions[0])
	m.Normals = append(m.Normals, m.Normals[0])
	m.UVs = append(m.UVs, m.UVs[0])
	m.Indices = append(m.Indices, 0, n, 1)
	// An isolated triangle with two coincident corners and its own UVs has no good triangle to copy from.
	for k := range 3 {
		m.Positions = append(m.Positions, math3d.Vec3{X: 3, Y: float32(k / 2)})
		m.Normals = append(m.Normals, math3d.Vec3{X: 0.6, Z: 0.8})
		m.UVs = append(m.UVs, math3d.Vec2{X: float32(k) * 0.1})
	}
	m.Indices = append(m.Indices, n+1, n+2, n+3)
	// An isolated triangle with zero UV area groups with anything and has nothing to group with.
	for k := range 3 {
		m.Positions = append(m.Positions, math3d.Vec3{X: 5 + float32(k%2), Y: float32(k / 2)})
		m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
		m.UVs = append(m.UVs, math3d.Vec2{X: 0.5, Y: 0.5})
	}
	m.Indices = append(m.Indices, n+4, n+5, n+6)
	if err := scenemesh.MikkTSpaceTangents(&m); err != nil {
		t.Fatal(err)
	}
	mikkCheckFrame(t, "degenerate", m)
	for i := range plain.Tangents {
		if m.Tangents[i] != plain.Tangents[i] {
			t.Fatalf("vertex %d changed by degenerate triangles: %+v, was %+v", i, m.Tangents[i], plain.Tangents[i])
		}
	}
	if m.Tangents[n] != m.Tangents[0] {
		t.Fatalf("welded degenerate vertex: %+v, want vertex 0's %+v", m.Tangents[n], m.Tangents[0])
	}
	for v := n + 1; v <= n+6; v++ {
		if m.Tangents[v].W != 1 {
			t.Fatalf("unassigned vertex %d: W = %g, want +1", v, m.Tangents[v].W)
		}
	}
}

// TestBakeMapsNormalRoundTripMikkTSpace bakes a tangent-space normal map onto a low-poly sphere and decodes it as a renderer does, with the tangents the bake leaves on the low-poly mesh (the ones a GLB export writes): it must give back the high-poly normals, and they must be MikkTSpace's.
func TestBakeMapsNormalRoundTripMikkTSpace(t *testing.T) {
	// The high-poly normals lean toward +X+Y, a field the low-poly sphere's own normals do not have, so a wrong tangent frame or handedness shows.
	lean := math3d.Vec3{X: 0.5, Y: 0.4}
	field := func(p math3d.Vec3) math3d.Vec3 { return p.Norm().Add(lean).Norm() }
	hm := mikkTestSphere(96, 48, 1)
	for i, p := range hm.Positions {
		hm.Normals[i] = field(p)
	}
	mkBuilt := func(name string, m render3d.Mesh) *scenemodel.Built {
		b := makeBoxBuilt(name, 1, 1, 1, scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}})
		b.Drawables[0].Parts[0].Mesh = m
		return b
	}
	high := mkBuilt("high", hm)
	low := mkBuilt("low", mikkTestSphere(16, 8, 1))

	const size = 256
	res, err := sceneassembly.BakeMaps(high, low, sceneassembly.BakeMapsOptions{Size: size, Maps: sceneassembly.BakeMapSet{Normal: true}, AA: 1, CageOffset: 0.1, MaxRayDist: 0.2, Name: "mikk"})
	if err != nil {
		t.Fatal(err)
	}
	lm := low.Drawables[0].Parts[0].Mesh
	want := mikkTestSphere(16, 8, 1)
	if err := scenemesh.MikkTSpaceTangents(&want); err != nil {
		t.Fatal(err)
	}
	for i := range want.Tangents {
		if lm.Tangents[i] != want.Tangents[i] {
			t.Fatalf("low-poly vertex %d: baked against %+v, MikkTSpace gives %+v", i, lm.Tangents[i], want.Tangents[i])
		}
	}

	img := res.Images["normal"]
	worst := 1.0
	for tri := 0; tri < len(lm.Indices); tri += 3 {
		vs := [3]uint32{lm.Indices[tri], lm.Indices[tri+1], lm.Indices[tri+2]}
		var p, n, tg math3d.Vec3
		var uv math3d.Vec2
		var w float32
		for _, v := range vs {
			p = p.Add(lm.Positions[v].Scale(1.0 / 3))
			n = n.Add(lm.Normals[v].Scale(1.0 / 3))
			tg = tg.Add(mikkVec3(lm.Tangents[v]).Scale(1.0 / 3))
			uv = math3d.Vec2{X: uv.X + lm.UVs[v].X/3, Y: uv.Y + lm.UVs[v].Y/3}
			w += lm.Tangents[v].W
		}
		// Decode as a renderer does: the interpolated tangent made orthogonal to the interpolated normal, the bitangent cross(normal, tangent) * W.
		n = n.Norm()
		tg = tg.Sub(n.Scale(n.Dot(tg))).Norm()
		b := n.Cross(tg)
		if w < 0 {
			b = b.Scale(-1)
		}
		x, y := int(uv.X*size), int(uv.Y*size)
		px := img.Pix[img.PixOffset(x, y):]
		dec := func(c uint8) float32 { return float32(c)/255*2 - 1 }
		got := tg.Scale(dec(px[0])).Add(b.Scale(dec(px[1]))).Add(n.Scale(dec(px[2]))).Norm()
		// The ray from the centroid along its normal meets the high-poly sphere almost radially.
		d := float64(got.Dot(field(p)))
		worst = min(worst, d)
		if d < math.Cos(3*math.Pi/180) {
			t.Fatalf("triangle %d: decoded normal %+v is %.2f degrees from the high-poly %+v", tri/3, got, math.Acos(d)*180/math.Pi, field(p))
		}
	}
	t.Logf("worst round-trip error %.3f degrees", math.Acos(worst)*180/math.Pi)
}
