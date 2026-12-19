package authormeshchair

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mdefTestBuilt(name string, pos []math3d.Vec3, nrm []math3d.Vec3, idx []uint32) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode(name)
	_ = root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: name,
			Parts:  []scenemodel.Part{{Mesh: render3d.Mesh{Positions: pos, Normals: nrm, Indices: idx}, MeshID: 1, MaterialID: 1}},
		}},
		Meshes:    1,
		Materials: 1,
	}
}

// mdefTestSphere is a UV sphere of radius r with (rings+1)*(segs+1) vertices.
func mdefTestSphere(r float64, rings, segs int) *scenemodel.Built {
	var pos, nrm []math3d.Vec3
	for i := 0; i <= rings; i++ {
		th := math.Pi * float64(i) / float64(rings)
		for j := 0; j <= segs; j++ {
			ph := 2 * math.Pi * float64(j) / float64(segs)
			n := math3d.Vec3{X: float32(math.Sin(th) * math.Cos(ph)), Y: float32(math.Cos(th)), Z: float32(math.Sin(th) * math.Sin(ph))}
			nrm = append(nrm, n)
			pos = append(pos, n.Scale(float32(r)))
		}
	}
	var idx []uint32
	for i := range rings {
		for j := range segs {
			a := uint32(i*(segs+1) + j)
			b := a + uint32(segs+1)
			idx = append(idx, a, b, a+1, a+1, b, b+1)
		}
	}
	return mdefTestSphere0(pos, nrm, idx)
}

func mdefTestSphere0(pos, nrm []math3d.Vec3, idx []uint32) *scenemodel.Built {
	return mdefTestBuilt("target", pos, nrm, idx)
}

// mdefTestBoxCage is the cube [-h, h]^3 with k x k quads per face, each face with its own vertices as a glTF export splits them, wound outward.
func mdefTestBoxCage(h float64, k int, f func([3]float64) [3]float64) *scenemodel.Built {
	var pos []math3d.Vec3
	var idx []uint32
	for axis := range 3 {
		for _, sgn := range []float64{-1, 1} {
			b, c := (axis+1)%3, (axis+2)%3
			base := uint32(len(pos))
			for i := 0; i <= k; i++ {
				for j := 0; j <= k; j++ {
					var p [3]float64
					p[axis] = sgn * h
					p[b] = -h + 2*h*float64(i)/float64(k)
					p[c] = -h + 2*h*float64(j)/float64(k)
					if f != nil {
						p = f(p)
					}
					pos = append(pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
				}
			}
			for i := range k {
				for j := range k {
					a := base + uint32(i*(k+1)+j)
					bb := a + uint32(k+1)
					// (b, c, axis) is right-handed, so b x c points along +axis.
					if sgn > 0 {
						idx = append(idx, a, bb, bb+1, a, bb+1, a+1)
					} else {
						idx = append(idx, a, bb+1, bb, a, a+1, bb+1)
					}
				}
			}
		}
	}
	return mdefTestBuilt("cage", pos, nil, idx)
}

func mdefTestPositions(b *scenemodel.Built) []math3d.Vec3 {
	return append([]math3d.Vec3(nil), b.Drawables[0].Parts[0].Mesh.Positions...)
}

func mdefTestRun(t *testing.T, target *scenemodel.Built, f func([3]float64) [3]float64, opts MeshDeformOptions) MeshDeformReport {
	t.Helper()
	cage, err := NewMeshDeformCage(mdefTestBoxCage(1, 3, nil), mdefTestBoxCage(1, 3, f))
	if err != nil {
		t.Fatal(err)
	}
	rep, err := MeshDeformBuilt(target, cage, opts)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func TestMeshDeformCageWeldsAndCloses(t *testing.T) {
	cage, err := NewMeshDeformCage(mdefTestBoxCage(1, 3, nil), mdefTestBoxCage(1, 3, nil))
	if err != nil {
		t.Fatal(err)
	}
	// A 3x3 subdivided cube has 6*4*4 face vertices, 6*9*2 triangles and 6*3*3+2 distinct vertices (Euler: V - E + F = 2).
	if len(cage.Rest) != 56 || len(cage.Tris) != 108 || !cage.Closed || len(cage.Warnings) != 0 {
		t.Fatalf("cage: %d verts, %d tris, closed %v, warnings %v", len(cage.Rest), len(cage.Tris), cage.Closed, cage.Warnings)
	}
}

func TestMeshDeformIdentity(t *testing.T) {
	target := mdefTestSphere(0.8, 24, 32)
	before := mdefTestPositions(target)
	normals := append([]math3d.Vec3(nil), target.Drawables[0].Parts[0].Mesh.Normals...)
	rep := mdefTestRun(t, target, nil, DefaultMeshDeformOptions())
	if rep.VerticesMoved != 0 || rep.MaxDisplacement != 0 || rep.CageMoved != 0 || rep.VerticesOutside != 0 {
		t.Fatalf("identity cage changed geometry: %+v", rep)
	}
	after := mdefTestPositions(target)
	for i := range before {
		if d := after[i].Sub(before[i]).Len(); d > 1e-6 {
			t.Fatalf("vertex %d moved %g", i, d)
		}
	}
	for i, n := range target.Drawables[0].Parts[0].Mesh.Normals {
		if n != normals[i] {
			t.Fatalf("normal %d changed %v -> %v", i, normals[i], n)
		}
	}
}

func mdefAffine(m [9]float64, tr [3]float64) func([3]float64) [3]float64 {
	return func(p [3]float64) [3]float64 {
		q := latdMul(m, p)
		return [3]float64{q[0] + tr[0], q[1] + tr[1], q[2] + tr[2]}
	}
}

func TestMeshDeformAffinePrecision(t *testing.T) {
	sn, cs := math.Sincos(0.7)
	rot := [9]float64{cs, 0, sn, 0, 1, 0, -sn, 0, cs}
	// A second rotation about x composed with the y turn.
	sx, cx := math.Sincos(-0.4)
	rx := [9]float64{1, 0, 0, 0, cx, -sx, 0, sx, cx}
	var both [9]float64
	for r := range 3 {
		for c := range 3 {
			for k := range 3 {
				both[r*3+c] += rx[r*3+k] * rot[k*3+c]
			}
		}
	}
	cases := []struct {
		name string
		m    [9]float64
		tr   [3]float64
	}{
		{"translate", [9]float64{1, 0, 0, 0, 1, 0, 0, 0, 1}, [3]float64{0.3, -1.2, 2.5}},
		{"uniform-scale", [9]float64{1.7, 0, 0, 0, 1.7, 0, 0, 0, 1.7}, [3]float64{}},
		{"nonuniform-scale", [9]float64{0.5, 0, 0, 0, 2, 0, 0, 0, 1.3}, [3]float64{0.1, 0, 0}},
		{"rotate", both, [3]float64{}},
		{"general", [9]float64{1.2, 0.3, 0, -0.2, 0.9, 0.4, 0.1, 0, 1.1}, [3]float64{-0.5, 0.25, 1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Radius 1.3 puts the sphere's poles and equator outside the cube: affine precision holds there too.
			for _, r := range []float64{0.8, 1.3} {
				target := mdefTestSphere(r, 16, 24)
				before := mdefTestPositions(target)
				f := mdefAffine(tc.m, tc.tr)
				mdefTestRun(t, target, f, DefaultMeshDeformOptions())
				for i, p := range mdefTestPositions(target) {
					want := f(latdVec(before[i]))
					got := latdVec(p)
					if d := math.Sqrt((got[0]-want[0])*(got[0]-want[0]) + (got[1]-want[1])*(got[1]-want[1]) + (got[2]-want[2])*(got[2]-want[2])); d > 1e-5 {
						t.Fatalf("r=%v vertex %d at %v: got %v, want %v (off %g)", r, i, before[i], got, want, d)
					}
				}
			}
		})
	}
}

func TestMeshDeformPointsOnTheCage(t *testing.T) {
	// The cage itself as the target: every vertex sits on a cage vertex, edge or face and must land on the deformed cage.
	f := mdefAffine([9]float64{1.1, 0.2, 0, 0, 0.8, 0, 0.3, 0, 1.4}, [3]float64{0.2, 0.1, -0.3})
	target := mdefTestBoxCage(1, 3, nil)
	// Add face centres and edge midpoints that are not cage vertices.
	m := &target.Drawables[0].Parts[0].Mesh
	extra := []math3d.Vec3{{X: 1, Y: 1.0 / 6, Z: 1.0 / 6}, {X: -1, Y: 0.5, Z: -0.1}, {X: 1, Y: 1, Z: 0.25}, {X: 0.3, Y: -0.2, Z: -1}}
	// And points just inside and outside a face, an edge and a vertex, where the coordinates are nearly singular.
	for _, off := range []float32{1e-7, 1e-6, 1e-5, 1e-4, 1e-3} {
		for _, s := range []float32{-1, 1} {
			o := s * off
			extra = append(extra,
				math3d.Vec3{X: 1 + o, Y: 0.123, Z: -0.456},
				math3d.Vec3{X: 1 + o, Y: 1 + o, Z: 0.21},
				math3d.Vec3{X: 1 + o, Y: 1 + o, Z: 1 + o},
				math3d.Vec3{X: 0.05, Y: -1 - o, Z: 1.0/3 + o},
			)
		}
	}
	m.Positions = append(m.Positions, extra...)
	before := mdefTestPositions(target)
	mdefTestRun(t, target, f, DefaultMeshDeformOptions())
	for i, p := range mdefTestPositions(target) {
		want := f(latdVec(before[i]))
		got := latdVec(p)
		for a := range 3 {
			if math.Abs(got[a]-want[a]) > 1e-5 {
				t.Fatalf("vertex %d at %v: got %v, want %v", i, before[i], got, want)
			}
		}
	}
}

func TestMeshDeformLocalPull(t *testing.T) {
	target := mdefTestSphere(0.8, 16, 24)
	before := mdefTestPositions(target)
	pull := func(p [3]float64) [3]float64 {
		if p == [3]float64{1, 1, 1} {
			return [3]float64{1.5, 1.5, 1.5}
		}
		return p
	}
	rep := mdefTestRun(t, target, pull, DefaultMeshDeformOptions())
	if rep.CageMoved != 1 || rep.VerticesMoved == 0 {
		t.Fatalf("report: %+v", rep)
	}
	after := mdefTestPositions(target)
	near, far := -1, -1
	for i, p := range before {
		s := p.X + p.Y + p.Z
		if near < 0 || s > before[near].X+before[near].Y+before[near].Z {
			near = i
		}
		if far < 0 || s < before[far].X+before[far].Y+before[far].Z {
			far = i
		}
	}
	dn, df := after[near].Sub(before[near]).Len(), after[far].Sub(before[far]).Len()
	if !(dn > 4*df) || dn < 0.05 {
		t.Fatalf("near vertex moved %g, far vertex %g", dn, df)
	}
}

func TestMeshDeformStrengthAndVGroup(t *testing.T) {
	f := mdefAffine([9]float64{1, 0, 0, 0, 1, 0, 0, 0, 1}, [3]float64{0, 1, 0})

	target := mdefTestSphere(0.8, 12, 16)
	before := mdefTestPositions(target)
	opts := DefaultMeshDeformOptions()
	opts.Strength = 0
	if rep := mdefTestRun(t, target, f, opts); rep.VerticesMoved != 0 {
		t.Fatalf("strength 0 moved %d vertices", rep.VerticesMoved)
	}
	for i, p := range mdefTestPositions(target) {
		if p != before[i] {
			t.Fatalf("strength 0 moved vertex %d", i)
		}
	}

	opts.Strength = 0.25
	target = mdefTestSphere(0.8, 12, 16)
	mdefTestRun(t, target, f, opts)
	for i, p := range mdefTestPositions(target) {
		if d := float64(p.Y-before[i].Y) - 0.25; math.Abs(d) > 1e-5 {
			t.Fatalf("strength 0.25 vertex %d moved %v in y", i, p.Y-before[i].Y)
		}
	}

	// color:r is 1 on the upper half and 0 below, so only the upper half follows the cage.
	target = mdefTestSphere(0.8, 12, 16)
	part := &target.Drawables[0].Parts[0]
	part.VertexColors = make([]math3d.Vec4, len(part.Mesh.Positions))
	for i, p := range part.Mesh.Positions {
		if p.Y > 0 {
			part.VertexColors[i] = math3d.Vec4{X: 1, W: 1}
		}
	}
	opts = DefaultMeshDeformOptions()
	opts.VGroup = "color:r"
	mdefTestRun(t, target, f, opts)
	for i, p := range mdefTestPositions(target) {
		want := float32(0)
		if before[i].Y > 0 {
			want = 1
		}
		if math.Abs(float64(p.Y-before[i].Y-want)) > 1e-5 {
			t.Fatalf("vgroup vertex %d at y=%v moved %v, want %v", i, before[i].Y, p.Y-before[i].Y, want)
		}
	}

	opts.VGroup = "joint:Spine"
	cage, _ := NewMeshDeformCage(mdefTestBoxCage(1, 3, nil), mdefTestBoxCage(1, 3, f))
	if _, err := MeshDeformBuilt(mdefTestSphere(0.8, 4, 4), cage, opts); err == nil || !strings.Contains(err.Error(), "Spine") {
		t.Fatalf("missing joint: err %v", err)
	}
}

func TestMeshDeformOutsideCount(t *testing.T) {
	target := mdefTestSphere(1.3, 16, 24)
	want := 0
	for _, p := range target.Drawables[0].Parts[0].Mesh.Positions {
		if max(math.Abs(float64(p.X)), math.Abs(float64(p.Y)), math.Abs(float64(p.Z))) > 1 {
			want++
		}
	}
	rep := mdefTestRun(t, target, nil, DefaultMeshDeformOptions())
	if want == 0 || rep.VerticesOutside != want || rep.VerticesUnbound != 0 {
		t.Fatalf("outside %d (unbound %d), want %d", rep.VerticesOutside, rep.VerticesUnbound, want)
	}
	if len(rep.Warnings) == 0 || !strings.Contains(rep.Warnings[len(rep.Warnings)-1], "outside the cage") {
		t.Fatalf("warnings: %v", rep.Warnings)
	}
}

func TestMeshDeformDeterministicAndFast(t *testing.T) {
	pull := func(p [3]float64) [3]float64 {
		return [3]float64{p[0] * (1 + 0.3*p[1]), p[1] + 0.2*p[0]*p[2], p[2] - 0.1*p[1]*p[1]}
	}
	var first []math3d.Vec3
	for run := range 2 {
		// 71 x 71 = 5041 vertices against a 108-triangle cage.
		target := mdefTestSphere(0.9, 70, 70)
		start := time.Now()
		mdefTestRun(t, target, pull, DefaultMeshDeformOptions())
		elapsed := time.Since(start)
		t.Logf("run %d: %d vertices bound and deformed in %v", run, len(target.Drawables[0].Parts[0].Mesh.Positions), elapsed)
		if elapsed > 10*time.Second {
			t.Fatalf("bind took %v", elapsed)
		}
		pos := mdefTestPositions(target)
		if run == 0 {
			first = pos
			continue
		}
		for i := range pos {
			if pos[i] != first[i] {
				t.Fatalf("vertex %d differs between runs: %v vs %v", i, pos[i], first[i])
			}
		}
	}
}

func TestMeshDeformCageErrors(t *testing.T) {
	if _, err := NewMeshDeformCage(mdefTestBoxCage(1, 3, nil), mdefTestBoxCage(1, 2, nil)); err == nil || !strings.Contains(err.Error(), "topology mismatch") {
		t.Fatalf("topology mismatch: err %v", err)
	}

	open := mdefTestBoxCage(1, 2, nil)
	m := &open.Drawables[0].Parts[0].Mesh
	m.Indices = m.Indices[6*4:] // drop the -x face
	cage, err := NewMeshDeformCage(open, open)
	if err != nil {
		t.Fatal(err)
	}
	if cage.Closed || len(cage.Warnings) == 0 || !strings.Contains(cage.Warnings[0], "open") {
		t.Fatalf("open cage: closed %v warnings %v", cage.Closed, cage.Warnings)
	}

	flipped := mdefTestBoxCage(1, 2, nil)
	m = &flipped.Drawables[0].Parts[0].Mesh
	m.Indices[0], m.Indices[1] = m.Indices[1], m.Indices[0]
	if _, err := NewMeshDeformCage(flipped, flipped); err == nil || !strings.Contains(err.Error(), "wound") {
		t.Fatalf("inconsistent winding: err %v", err)
	}

	if _, err := ParseMeshDeformBind("harmonic"); err == nil {
		t.Fatal("harmonic bind accepted")
	}
	for _, bad := range []string{"bone", "joint:", "color:x", "color:rg"} {
		if err := ParseMeshDeformVGroup(bad); err == nil {
			t.Fatalf("vgroup %q accepted", bad)
		}
	}
}
