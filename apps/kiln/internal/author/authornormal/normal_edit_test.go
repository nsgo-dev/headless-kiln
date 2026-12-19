package authornormal

import (
	"math"
	"reflect"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// nedBox is a flat-shaded axis-aligned box, four vertices per face, wound outward.
func nedBox(lo, hi [3]float32) render3d.Mesh {
	x0, y0, z0, x1, y1, z1 := lo[0], lo[1], lo[2], hi[0], hi[1], hi[2]
	faces := []struct {
		v [4]math3d.Vec3
		n math3d.Vec3
	}{
		{[4]math3d.Vec3{{X: x1, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z1}}, math3d.Vec3{X: 1}},
		{[4]math3d.Vec3{{X: x0, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z1}, {X: x0, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z0}}, math3d.Vec3{X: -1}},
		{[4]math3d.Vec3{{X: x0, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z0}, {X: x0, Y: y1, Z: z0}}, math3d.Vec3{Y: 1}},
		{[4]math3d.Vec3{{X: x0, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z1}, {X: x0, Y: y0, Z: z1}}, math3d.Vec3{Y: -1}},
		{[4]math3d.Vec3{{X: x0, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z1}}, math3d.Vec3{Z: 1}},
		{[4]math3d.Vec3{{X: x1, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z0}, {X: x0, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z0}}, math3d.Vec3{Z: -1}},
	}
	var m render3d.Mesh
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for _, v := range f.v {
			m.Positions = append(m.Positions, v)
			m.Normals = append(m.Normals, f.n)
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func nedBuilt(m render3d.Mesh, at math3d.Vec3) *scenemodel.Built {
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("obj")
	n.SetPosition(at)
	_ = root.AddChild(n)
	return &scenemodel.Built{
		Objects:   map[string]*scene3d.Node{"obj": n},
		Drawables: []*scenemodel.Drawable{{Node: n, Object: "obj", Parts: []scenemodel.Part{{Mesh: m, MeshID: 1}}}},
	}
}

func nedVec(v math3d.Vec3) [3]float64 { return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)} }

func nedNear(t *testing.T, what string, got, want [3]float64, tol float64) {
	t.Helper()
	for a := range 3 {
		if math.Abs(got[a]-want[a]) > tol {
			t.Fatalf("%s: got %v, want %v", what, got, want)
		}
	}
}

func nedRun(t *testing.T, b *scenemodel.Built, o NormalEditOptions) NormalEditReport {
	t.Helper()
	if o.MixLimitDeg == 0 {
		o.MixLimitDeg = 180
	}
	rep, err := NormalEditBuilt(b, o)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func TestNormalEditRadialEllipsoid(t *testing.T) {
	// Default: object origin, size half the bounding box (2, 1, 0.5).
	b := nedBuilt(nedBox([3]float32{-2, -1, -0.5}, [3]float32{2, 1, 0.5}), math3d.Vec3{X: 5})
	rep := nedRun(t, b, NormalEditOptions{Mode: NormalEditRadial, MixFactor: 1})
	m := b.Drawables[0].Parts[0].Mesh
	if rep.VerticesEdited != len(m.Positions) || rep.FacesFlipped != 0 {
		t.Fatalf("report %+v", rep)
	}
	for i, p := range m.Positions {
		d := nedVec(p)
		want := nxferNorm3([3]float64{d[0] / 4, d[1] / 1, d[2] / 0.25}, [3]float64{})
		nedNear(t, "radial default", nedVec(m.Normals[i]), want, 1e-6)
	}

	// Explicit -offset and -size.
	b = nedBuilt(nedBox([3]float32{-1, -1, -1}, [3]float32{1, 1, 1}), math3d.Vec3{})
	nedRun(t, b, NormalEditOptions{Mode: NormalEditRadial, MixFactor: 1, Offset: [3]float64{0, -0.5, 0}, Size: &[3]float64{1, 3, 1}})
	m = b.Drawables[0].Parts[0].Mesh
	for i, p := range m.Positions {
		d := nxferSub3(nedVec(p), [3]float64{0, -0.5, 0})
		want := nxferNorm3([3]float64{d[0], d[1] / 9, d[2]}, [3]float64{})
		nedNear(t, "radial sized", nedVec(m.Normals[i]), want, 1e-6)
	}

	// A world-space center is carried into the object's space.
	b = nedBuilt(nedBox([3]float32{-1, -1, -1}, [3]float32{1, 1, 1}), math3d.Vec3{Y: 10})
	nedRun(t, b, NormalEditOptions{Mode: NormalEditRadial, MixFactor: 1, Center: &[3]float64{0, 9, 0}, Size: &[3]float64{1, 1, 1}})
	m = b.Drawables[0].Parts[0].Mesh
	for i, p := range m.Positions {
		want := nxferNorm3(nxferSub3(nedVec(p), [3]float64{0, -1, 0}), [3]float64{})
		nedNear(t, "radial center", nedVec(m.Normals[i]), want, 1e-5)
	}
}

func TestNormalEditDirectional(t *testing.T) {
	b := nedBuilt(nedBox([3]float32{-1, -1, -1}, [3]float32{1, 1, 1}), math3d.Vec3{})
	nedRun(t, b, NormalEditOptions{Mode: NormalEditDirectional, MixFactor: 1, Parallel: true, Center: &[3]float64{0, 10, 0}, Offset: [3]float64{0, 0, -10}, LockPolygons: true})
	m := b.Drawables[0].Parts[0].Mesh
	want := nxferNorm3([3]float64{0, 10, 10}, [3]float64{})
	for i := range m.Normals {
		n := nedVec(m.Normals[i])
		// Lock flips the normals of faces looking away from the direction, so each is ±want.
		if nxferDot3(n, want) < 0 {
			n = [3]float64{-n[0], -n[1], -n[2]}
		}
		nedNear(t, "parallel", n, want, 1e-6)
	}

	b = nedBuilt(nedBox([3]float32{-1, -1, -1}, [3]float32{1, 1, 1}), math3d.Vec3{})
	nedRun(t, b, NormalEditOptions{Mode: NormalEditDirectional, MixFactor: 1, Center: &[3]float64{0, 0, 10}})
	m = b.Drawables[0].Parts[0].Mesh
	for i, p := range m.Positions {
		nedNear(t, "toward target", nedVec(m.Normals[i]), nxferNorm3(nxferSub3([3]float64{0, 0, 10}, nedVec(p)), [3]float64{}), 1e-6)
	}
}

func TestNormalEditMixMath(t *testing.T) {
	old := [3]float64{0, 0, 1}
	neu := nxferNorm3([3]float64{1, 0, 1}, [3]float64{})
	cases := []struct {
		mix  NormalEditMix
		want [3]float64
	}{
		{NormalEditCopy, neu},
		{NormalEditAdd, nxferNorm3([3]float64{neu[0], 0, neu[2] + 1}, [3]float64{})},
		{NormalEditSubtract, nxferNorm3([3]float64{neu[0], 0, neu[2] - 1}, [3]float64{})},
		{NormalEditMultiply, [3]float64{0, 0, 1}},
	}
	for _, c := range cases {
		nedNear(t, string(c.mix), NormalEditMixNormal(c.mix, old, neu, 1, math.Pi), c.want, 1e-12)
	}
	// Multiply with a vector having all components.
	a, bv := nxferNorm3([3]float64{1, 2, 3}, [3]float64{}), nxferNorm3([3]float64{3, 2, 1}, [3]float64{})
	nedNear(t, "multiply", NormalEditMixNormal(NormalEditMultiply, a, bv, 1, math.Pi), nxferNorm3([3]float64{3, 4, 3}, [3]float64{}), 1e-12)
	// Half factor is the slerp midpoint.
	nedNear(t, "half", NormalEditMixNormal(NormalEditCopy, old, [3]float64{1, 0, 0}, 0.5, math.Pi), [3]float64{math.Sqrt2 / 2, 0, math.Sqrt2 / 2}, 1e-12)
	// Factor 0 keeps the old normal.
	nedNear(t, "zero", NormalEditMixNormal(NormalEditCopy, old, [3]float64{1, 0, 0}, 0, math.Pi), old, 0)
}

func TestNormalEditMixLimit(t *testing.T) {
	old := [3]float64{0, 0, 1}
	got := NormalEditMixNormal(NormalEditCopy, old, [3]float64{1, 0, 0}, 1, 30*math.Pi/180)
	if a := nxferAngleDeg(old, got); math.Abs(a-30) > 1e-9 {
		t.Fatalf("limited angle %v, want 30", a)
	}
	// A limit wider than the turn does not change it.
	got = NormalEditMixNormal(NormalEditCopy, old, [3]float64{1, 0, 0}, 1, 120*math.Pi/180)
	nedNear(t, "wide limit", got, [3]float64{1, 0, 0}, 1e-12)

	b := nedBuilt(nedBox([3]float32{-1, -1, -1}, [3]float32{1, 1, 1}), math3d.Vec3{})
	rep := nedRun(t, b, NormalEditOptions{Mode: NormalEditDirectional, MixFactor: 1, Parallel: true, Center: &[3]float64{0, 1, 0}, MixLimitDeg: 20, LockPolygons: true})
	if rep.MaxAngleDeltaDeg > 20+1e-3 || rep.MaxAngleDeltaDeg < 19 {
		t.Fatalf("max angle %v, want 20", rep.MaxAngleDeltaDeg)
	}
}

func TestNormalEditFactorZeroAndWeights(t *testing.T) {
	in := nedBox([3]float32{-1, -1, -1}, [3]float32{1, 1, 1})
	b := nedBuilt(in, math3d.Vec3{})
	rep := nedRun(t, b, NormalEditOptions{Mode: NormalEditRadial, MixFactor: 0})
	if rep.VerticesEdited != 0 || !reflect.DeepEqual(b.Drawables[0].Parts[0].Mesh, in) || b.Drawables[0].Parts[0].MeshID != 1 {
		t.Fatalf("factor 0 changed the mesh: %+v", rep)
	}

	for _, invert := range []bool{false, true} {
		b = nedBuilt(nedBox([3]float32{-1, -1, -1}, [3]float32{1, 1, 1}), math3d.Vec3{})
		p := &b.Drawables[0].Parts[0]
		w := make([]float64, len(p.Mesh.Positions))
		for i, pos := range p.Mesh.Positions {
			if pos.Y > 0 {
				w[i] = 1
			} else {
				w[i] = 0.5
			}
		}
		nedRun(t, b, NormalEditOptions{Mode: NormalEditRadial, MixFactor: 1, Weights: map[*scenemodel.Part][]float64{p: w}, InvertWeights: invert})
		for i, pos := range in.Positions {
			fac := w[i]
			if invert {
				fac = 1 - fac
			}
			radial := nxferNorm3(nedVec(pos), [3]float64{})
			want := nxferSlerpNormal(nedVec(in.Normals[i]), radial, fac)
			if fac == 0 {
				want = nedVec(in.Normals[i])
			}
			nedNear(t, "weighted", nedVec(p.Mesh.Normals[i]), want, 1e-6)
		}
	}

	// A part outside a non-nil weight map is untouched.
	b = nedBuilt(nedBox([3]float32{-1, -1, -1}, [3]float32{1, 1, 1}), math3d.Vec3{})
	rep = nedRun(t, b, NormalEditOptions{Mode: NormalEditRadial, MixFactor: 1, Weights: map[*scenemodel.Part][]float64{}})
	if rep.VerticesEdited != 0 {
		t.Fatalf("unweighted part edited: %+v", rep)
	}
}

func TestNormalEditPolygonNormals(t *testing.T) {
	// Every normal points to +Z, so the -Z face's normals face away from it.
	target := &[3]float64{0, 0, 10}
	opts := NormalEditOptions{Mode: NormalEditDirectional, Parallel: true, Center: target, MixFactor: 1}

	b := nedBuilt(nedBox([3]float32{-1, -1, -1}, [3]float32{1, 1, 1}), math3d.Vec3{})
	before := append([]uint32(nil), b.Drawables[0].Parts[0].Mesh.Indices...)
	opts.LockPolygons = true
	rep := nedRun(t, b, opts)
	m := b.Drawables[0].Parts[0].Mesh
	if rep.FacesFlipped != 0 || rep.NormalsFlipped != 4 || !reflect.DeepEqual(m.Indices, before) {
		t.Fatalf("lock: %+v", rep)
	}
	for tri := 0; tri < len(m.Indices); tri += 3 {
		i0, i1, i2 := m.Indices[tri], m.Indices[tri+1], m.Indices[tri+2]
		fn := nxferCross3(nxferSub3(nedVec(m.Positions[i1]), nedVec(m.Positions[i0])), nxferSub3(nedVec(m.Positions[i2]), nedVec(m.Positions[i0])))
		for _, v := range []uint32{i0, i1, i2} {
			if nxferDot3(nedVec(m.Normals[v]), fn) < -1e-9 {
				t.Fatalf("vertex %d normal %v faces away from its face %v", v, m.Normals[v], fn)
			}
		}
	}

	// Without the lock, Blender flips the two triangles of the -Z face instead.
	b = nedBuilt(nedBox([3]float32{-1, -1, -1}, [3]float32{1, 1, 1}), math3d.Vec3{})
	opts.LockPolygons = false
	rep = nedRun(t, b, opts)
	if rep.FacesFlipped != 2 || rep.NormalsFlipped != 0 {
		t.Fatalf("flip: %+v", rep)
	}
	if b.Drawables[0].Parts[0].MeshID != 2 {
		t.Fatalf("edited part kept mesh id %d", b.Drawables[0].Parts[0].MeshID)
	}
	if before[len(before)-5] == b.Drawables[0].Parts[0].Mesh.Indices[len(before)-5] {
		t.Fatalf("-Z face winding unchanged")
	}
}

func TestNormalEditDeterministicAndTargetExcluded(t *testing.T) {
	run := func() *scenemodel.Built {
		b := nedBuilt(nedBox([3]float32{-1, -1, -1}, [3]float32{1, 1, 1}), math3d.Vec3{})
		tn := scene3d.NewNode("target")
		tn.SetPosition(math3d.Vec3{X: 3, Y: 2})
		_ = b.Drawables[0].Node.Parent().AddChild(tn)
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{Node: tn, Object: "target", Parts: []scenemodel.Part{{Mesh: nedBox([3]float32{-0.1, -0.1, -0.1}, [3]float32{0.1, 0.1, 0.1}), MeshID: 2}}})
		rep := nedRun(t, b, NormalEditOptions{Mode: NormalEditDirectional, MixFactor: 0.7, Mix: NormalEditAdd, TargetNode: tn})
		if rep.Objects != 1 {
			t.Fatalf("target drawable edited: %+v", rep)
		}
		return b
	}
	a, c := run(), run()
	if !reflect.DeepEqual(a.Drawables[0].Parts[0].Mesh, c.Drawables[0].Parts[0].Mesh) {
		t.Fatal("non-deterministic normals")
	}
	if !reflect.DeepEqual(a.Drawables[1].Parts[0].Mesh, nedBox([3]float32{-0.1, -0.1, -0.1}, [3]float32{0.1, 0.1, 0.1})) {
		t.Fatal("target's own mesh changed")
	}
}

func TestNormalEditOptionErrors(t *testing.T) {
	b := nedBuilt(nedBox([3]float32{-1, -1, -1}, [3]float32{1, 1, 1}), math3d.Vec3{})
	for _, o := range []NormalEditOptions{
		{Mode: "spiral", MixLimitDeg: 180},
		{Mix: "divide", MixLimitDeg: 180},
		{MixFactor: 2, MixLimitDeg: 180},
		{MixLimitDeg: 200},
		{Mode: NormalEditDirectional, MixLimitDeg: 180},
		{Size: &[3]float64{1, 0, 1}, MixLimitDeg: 180},
	} {
		if _, err := NormalEditBuilt(b, o); err == nil {
			t.Fatalf("%+v: want error", o)
		}
	}
}
