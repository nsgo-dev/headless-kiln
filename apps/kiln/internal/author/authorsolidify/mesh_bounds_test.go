package authorsolidify

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mbndTestBoxMesh(minP, maxP math3d.Vec3) render3d.Mesh {
	type faceSpec struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []faceSpec{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: minP.X, Y: minP.Y, Z: maxP.Z}, {X: maxP.X, Y: minP.Y, Z: maxP.Z}, {X: maxP.X, Y: maxP.Y, Z: maxP.Z}, {X: minP.X, Y: maxP.Y, Z: maxP.Z}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: maxP.X, Y: minP.Y, Z: minP.Z}, {X: minP.X, Y: minP.Y, Z: minP.Z}, {X: minP.X, Y: maxP.Y, Z: minP.Z}, {X: maxP.X, Y: maxP.Y, Z: minP.Z}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: maxP.X, Y: minP.Y, Z: maxP.Z}, {X: maxP.X, Y: minP.Y, Z: minP.Z}, {X: maxP.X, Y: maxP.Y, Z: minP.Z}, {X: maxP.X, Y: maxP.Y, Z: maxP.Z}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: minP.X, Y: minP.Y, Z: minP.Z}, {X: minP.X, Y: minP.Y, Z: maxP.Z}, {X: minP.X, Y: maxP.Y, Z: maxP.Z}, {X: minP.X, Y: maxP.Y, Z: minP.Z}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: minP.X, Y: maxP.Y, Z: maxP.Z}, {X: maxP.X, Y: maxP.Y, Z: maxP.Z}, {X: maxP.X, Y: maxP.Y, Z: minP.Z}, {X: minP.X, Y: maxP.Y, Z: minP.Z}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: minP.X, Y: minP.Y, Z: minP.Z}, {X: maxP.X, Y: minP.Y, Z: minP.Z}, {X: maxP.X, Y: minP.Y, Z: maxP.Z}, {X: minP.X, Y: minP.Y, Z: maxP.Z}}},
	}
	m := render3d.Mesh{}
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i := range 4 {
			m.Positions = append(m.Positions, f.p[i])
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(i % 2), Y: float32(i / 2)})
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func mbndTestBuiltFromMeshes(parts []struct {
	obj  string
	mat  string
	mesh render3d.Mesh
	pos  math3d.Vec3
	rotY float32
}) *scenemodel.Built {
	root := scene3d.NewNode("root")
	objs := make(map[string]*scene3d.Node)
	drawables := make([]*scenemodel.Drawable, 0, len(parts))
	for i, spec := range parts {
		node := scene3d.NewNode(spec.obj)
		node.SetPosition(spec.pos)
		if spec.rotY != 0 {
			node.SetRotation(math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, spec.rotY))
		}
		root.AddChild(node)
		objs[spec.obj] = node
		drawables = append(drawables, &scenemodel.Drawable{
			Node:   node,
			Object: spec.obj,
			Parts: []scenemodel.Part{
				{
					Mesh:       spec.mesh,
					MeshID:     uint32(i),
					MaterialID: uint32(i),
					Material: scenemodel.Material{
						Name:      spec.mat,
						BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
						Roughness: 0.5,
					},
				},
			},
		})
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   objs,
		Drawables: drawables,
		Meshes:    len(parts),
		Materials: len(parts),
	}
}

func mbndAssertNear(t *testing.T, label string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s = %.6f, want %.6f (tol=%.1e)", label, got, want, tol)
	}
}

func mbndAssertVec3Near(t *testing.T, label string, got, want [3]float64, tol float64) {
	t.Helper()
	for i := range 3 {
		if math.Abs(got[i]-want[i]) > tol {
			t.Fatalf("%s[%d] = %.6f, want %.6f (got=%v want=%v)", label, i, got[i], want[i], got, want)
		}
	}
}

func TestMeshBoundsAxisAlignedBox(t *testing.T) {
	// Grounded 2x4x2 box: X in [-1, 1], Y in [0, 4], Z in [-1, 1].
	box := mbndTestBoxMesh(math3d.Vec3{X: -1, Y: 0, Z: -1}, math3d.Vec3{X: 1, Y: 4, Z: 1})
	built := mbndTestBuiltFromMeshes([]struct {
		obj  string
		mat  string
		mesh render3d.Mesh
		pos  math3d.Vec3
		rotY float32
	}{
		{obj: "crate", mat: "wood", mesh: box},
	})

	rep, err := AnalyzeMeshBoundsBuilt(built, DefaultMeshBoundsOptions())
	if err != nil {
		t.Fatalf("AnalyzeMeshBoundsBuilt: %v", err)
	}

	if rep.VertexCount != 24 || rep.TriangleCount != 12 || rep.PrimitiveCount != 1 {
		t.Fatalf("counts = (%d, %d, %d), want (24, 12, 1)", rep.VertexCount, rep.TriangleCount, rep.PrimitiveCount)
	}
	mbndAssertVec3Near(t, "Min", rep.Min, [3]float64{-1, 0, -1}, 1e-6)
	mbndAssertVec3Near(t, "Max", rep.Max, [3]float64{1, 4, 1}, 1e-6)
	mbndAssertVec3Near(t, "Size", rep.Size, [3]float64{2, 4, 2}, 1e-6)
	mbndAssertVec3Near(t, "Center", rep.Center, [3]float64{0, 2, 0}, 1e-6)
	mbndAssertNear(t, "Diagonal", rep.Diagonal, math.Sqrt(4+16+4), 1e-6)
	mbndAssertNear(t, "AABBVolume", rep.AABBVolume, 16, 1e-6)
	if !rep.Grounded {
		t.Fatalf("Grounded = false, want true")
	}

	// Sphere: center (0,2,0), radius sqrt(1+4+1) = sqrt(6).
	mbndAssertVec3Near(t, "Sphere.Center", rep.Sphere.Center, [3]float64{0, 2, 0}, 1e-6)
	mbndAssertNear(t, "Sphere.Radius", rep.Sphere.Radius, math.Sqrt(6), 1e-6)
	for _, p := range box.Positions {
		v := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
		d := math.Sqrt(mbndDistSq(v, rep.Sphere.Center))
		if d > rep.Sphere.Radius+1e-12 {
			t.Fatalf("vertex %v outside sphere (d=%v > r=%v)", v, d, rep.Sphere.Radius)
		}
	}

	// OBB: volume 16, fillRatio 1.0, orthonormal right-handed axes.
	mbndAssertNear(t, "OBB.Volume", rep.OBB.Volume, 16, 1e-5)
	mbndAssertNear(t, "OBB.FillRatio", rep.OBB.FillRatio, 1.0, 1e-5)
	det := mbndDot(rep.OBB.Axes[0], mbndCross(rep.OBB.Axes[1], rep.OBB.Axes[2]))
	mbndAssertNear(t, "OBB det", det, 1.0, 1e-6)

	// Footprint & capsule.
	mbndAssertNear(t, "FootprintArea", rep.FootprintArea, 4, 1e-6)
	mbndAssertNear(t, "FootprintRadius", rep.FootprintRadius, math.Sqrt(2), 1e-6)
	mbndAssertNear(t, "CapsuleRadius", rep.CapsuleRadius, math.Sqrt(2), 1e-6)
	mbndAssertNear(t, "CapsuleHeight", rep.CapsuleHeight, 4.0+2.0*math.Sqrt(2), 1e-6)

	// Mass / geometry properties.
	mbndAssertNear(t, "SurfaceArea", rep.SurfaceArea, 40, 1e-5)
	mbndAssertNear(t, "SignedVolume", rep.SignedVolume, 16, 1e-5)
	mbndAssertVec3Near(t, "VolumeCentroid", rep.VolumeCentroid, [3]float64{0, 2, 0}, 1e-5)
	if !rep.Pass || len(rep.Violations) != 0 {
		t.Fatalf("expected pass with no violations, got pass=%v violations=%v", rep.Pass, rep.Violations)
	}
}

func TestMeshBoundsRotatedBoxOBB(t *testing.T) {
	// Long 10x1x1 beam rotated 45 degrees around Y: PCA OBB should fit tightly
	// with volume ~10 while AABB volume is much larger (~60.5).
	beam := mbndTestBoxMesh(math3d.Vec3{X: -5, Y: 0, Z: -0.5}, math3d.Vec3{X: 5, Y: 1, Z: 0.5})
	angle := float32(math.Pi / 4.0)
	built := mbndTestBuiltFromMeshes([]struct {
		obj  string
		mat  string
		mesh render3d.Mesh
		pos  math3d.Vec3
		rotY float32
	}{
		{obj: "beam", mat: "steel", mesh: beam, pos: math3d.Vec3{X: 3, Y: 0, Z: -2}, rotY: angle},
	})

	rep, err := AnalyzeMeshBoundsBuilt(built, DefaultMeshBoundsOptions())
	if err != nil {
		t.Fatalf("AnalyzeMeshBoundsBuilt: %v", err)
	}

	mbndAssertNear(t, "OBB.Volume", rep.OBB.Volume, 10.0, 1e-4)
	mbndAssertNear(t, "OBB.Extents[0]", rep.OBB.Extents[0], 5.0, 1e-4)
	mbndAssertNear(t, "SignedVolume", rep.SignedVolume, 10.0, 1e-4)
	mbndAssertNear(t, "SurfaceArea", rep.SurfaceArea, 42.0, 1e-4)
	if rep.OBB.FillRatio >= 0.25 || rep.OBB.FillRatio <= 0.10 {
		t.Fatalf("OBB.FillRatio = %.4f, want tightly fitted (~0.165)", rep.OBB.FillRatio)
	}

	// Verify OBB axes are orthonormal and right-handed.
	for i := range 3 {
		mbndAssertNear(t, "axis len", mbndLen(rep.OBB.Axes[i]), 1.0, 1e-6)
		for j := i + 1; j < 3; j++ {
			mbndAssertNear(t, "axis dot", mbndDot(rep.OBB.Axes[i], rep.OBB.Axes[j]), 0.0, 1e-6)
		}
	}
	mbndAssertNear(t, "axis det", mbndDot(rep.OBB.Axes[0], mbndCross(rep.OBB.Axes[1], rep.OBB.Axes[2])), 1.0, 1e-6)

	// Verify every world vertex lies inside both OBB and Sphere.
	wm := built.Drawables[0].Node.WorldMatrix()
	for _, p := range beam.Positions {
		wp := wm.TransformPoint(p)
		v := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
		d := math.Sqrt(mbndDistSq(v, rep.Sphere.Center))
		if d > rep.Sphere.Radius+1e-9 {
			t.Fatalf("rotated vertex %v outside sphere (d=%v > r=%v)", v, d, rep.Sphere.Radius)
		}
		rel := mbndSub(v, rep.OBB.Center)
		for k := range 3 {
			proj := math.Abs(mbndDot(rel, rep.OBB.Axes[k]))
			if proj > rep.OBB.Extents[k]+1e-6 {
				t.Fatalf("rotated vertex %v outside OBB axis %d (proj=%v > ext=%v)", v, k, proj, rep.OBB.Extents[k])
			}
		}
	}
}

func TestMeshBoundsPerPrimitiveAndGates(t *testing.T) {
	boxA := mbndTestBoxMesh(math3d.Vec3{X: 0, Y: 0.5, Z: 0}, math3d.Vec3{X: 1, Y: 1.5, Z: 1})
	boxB := mbndTestBoxMesh(math3d.Vec3{X: 2, Y: 0.5, Z: 0}, math3d.Vec3{X: 5, Y: 2.5, Z: 1})
	built := mbndTestBuiltFromMeshes([]struct {
		obj  string
		mat  string
		mesh render3d.Mesh
		pos  math3d.Vec3
		rotY float32
	}{
		{obj: "left", mat: "iron", mesh: boxA},
		{obj: "right", mat: "brass", mesh: boxB},
	})

	opts := DefaultMeshBoundsOptions()
	opts.PerPrimitive = true
	opts.MaxExtent = 4.0
	opts.MaxRadius = 2.0
	opts.RequireGrounded = true

	rep, err := AnalyzeMeshBoundsBuilt(built, opts)
	if err != nil {
		t.Fatalf("AnalyzeMeshBoundsBuilt: %v", err)
	}
	if rep.PrimitiveCount != 2 || len(rep.Primitives) != 2 {
		t.Fatalf("primitives = %d / %d, want 2", rep.PrimitiveCount, len(rep.Primitives))
	}
	if rep.Primitives[0].Object != "left" || rep.Primitives[0].Material != "iron" {
		t.Fatalf("prim 0 metadata = %+v", rep.Primitives[0])
	}
	if rep.Primitives[1].Object != "right" || rep.Primitives[1].Material != "brass" {
		t.Fatalf("prim 1 metadata = %+v", rep.Primitives[1])
	}
	mbndAssertNear(t, "prim0 vol", rep.Primitives[0].SignedVolume, 1.0, 1e-5)
	mbndAssertNear(t, "prim1 vol", rep.Primitives[1].SignedVolume, 6.0, 1e-5)
	mbndAssertNear(t, "total vol", rep.SignedVolume, 7.0, 1e-5)

	if rep.Grounded {
		t.Fatalf("Grounded = true, want false (minY=0.5)")
	}
	if rep.Pass || len(rep.Violations) != 3 {
		t.Fatalf("expected 3 gate violations, got pass=%v violations=%v", rep.Pass, rep.Violations)
	}
}

func TestMeshBoundsGLBRoundtripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	glbPath := filepath.Join(dir, "prop.glb")

	box := mbndTestBoxMesh(math3d.Vec3{X: -1, Y: 0, Z: -0.5}, math3d.Vec3{X: 1, Y: 2, Z: 0.5})
	built := mbndTestBuiltFromMeshes([]struct {
		obj  string
		mat  string
		mesh render3d.Mesh
		pos  math3d.Vec3
		rotY float32
	}{
		{obj: "prop", mat: "stone", mesh: box},
	})
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(glbPath, glb, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	opts := DefaultMeshBoundsOptions()
	opts.PerPrimitive = true
	rep1, err := AnalyzeMeshBoundsGLB(glbPath, opts)
	if err != nil {
		t.Fatalf("AnalyzeMeshBoundsGLB 1: %v", err)
	}
	rep2, err := AnalyzeMeshBoundsGLB(glbPath, opts)
	if err != nil {
		t.Fatalf("AnalyzeMeshBoundsGLB 2: %v", err)
	}
	if !reflect.DeepEqual(rep1, rep2) {
		t.Fatalf("non-deterministic output:\nrep1=%+v\nrep2=%+v", rep1, rep2)
	}
	if rep1.Input != glbPath {
		t.Fatalf("Input = %q, want %q", rep1.Input, glbPath)
	}
	mbndAssertNear(t, "SignedVolume", rep1.SignedVolume, 4.0, 1e-5)
	mbndAssertNear(t, "SurfaceArea", rep1.SurfaceArea, 16.0, 1e-5)
}

func TestMeshBoundsValidationErrors(t *testing.T) {
	if _, err := AnalyzeMeshBoundsBuilt(nil, DefaultMeshBoundsOptions()); err == nil {
		t.Fatal("expected error for nil built scene")
	}
	if _, err := AnalyzeMeshBoundsGLB("", DefaultMeshBoundsOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	badOpts := DefaultMeshBoundsOptions()
	badOpts.GroundTol = -0.1
	if _, err := AnalyzeMeshBoundsBuilt(&scenemodel.Built{}, badOpts); err == nil {
		t.Fatal("expected error for negative ground-tol")
	}
	badOpts = DefaultMeshBoundsOptions()
	badOpts.MaxExtent = math.NaN()
	if _, err := AnalyzeMeshBoundsBuilt(&scenemodel.Built{}, badOpts); err == nil {
		t.Fatal("expected error for NaN max-extent")
	}
	badOpts = DefaultMeshBoundsOptions()
	badOpts.MaxRadius = math.Inf(1)
	if _, err := AnalyzeMeshBoundsBuilt(&scenemodel.Built{}, badOpts); err == nil {
		t.Fatal("expected error for Inf max-radius")
	}
}
