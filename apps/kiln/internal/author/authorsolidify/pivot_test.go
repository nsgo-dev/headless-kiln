package authorsolidify

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func makePivotBoxMesh(lo, hi math3d.Vec3) render3d.Mesh {
	x0, y0, z0 := lo.X, lo.Y, lo.Z
	x1, y1, z1 := hi.X, hi.Y, hi.Z
	pos := []math3d.Vec3{
		// +X face (indices 0..3)
		{X: x1, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z1},
		// -X face (indices 4..7)
		{X: x0, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z1}, {X: x0, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z0},
		// +Y face (indices 8..11)
		{X: x0, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z0}, {X: x0, Y: y1, Z: z0},
		// -Y face (indices 12..15)
		{X: x0, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z1}, {X: x0, Y: y0, Z: z1},
		// +Z face (indices 16..19)
		{X: x0, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z1},
		// -Z face (indices 20..23)
		{X: x1, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z0}, {X: x0, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z0},
	}
	nrm := []math3d.Vec3{
		{X: 1}, {X: 1}, {X: 1}, {X: 1},
		{X: -1}, {X: -1}, {X: -1}, {X: -1},
		{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
		{Y: -1}, {Y: -1}, {Y: -1}, {Y: -1},
		{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
		{Z: -1}, {Z: -1}, {Z: -1}, {Z: -1},
	}
	uvs := make([]math3d.Vec2, 0, 24)
	var idx []uint32
	for f := range 6 {
		uvs = append(uvs,
			math3d.Vec2{X: 0, Y: 0},
			math3d.Vec2{X: 1, Y: 0},
			math3d.Vec2{X: 1, Y: 1},
			math3d.Vec2{X: 0, Y: 1},
		)
		base := uint32(f * 4)
		idx = append(idx, base, base+1, base+2, base, base+2, base+3)
	}
	m := render3d.Mesh{
		Positions: pos,
		Normals:   nrm,
		UVs:       uvs,
		Indices:   idx,
	}
	_ = m.GenerateTangents()
	return m
}

func makePivotBuilt(m render3d.Mesh, xform math3d.Transform) *scenemodel.Built {
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("cube")
	n.SetLocal(xform)
	_ = root.AddChild(n)
	vcols := make([]math3d.Vec4, len(m.Positions))
	for i := range vcols {
		vcols[i] = math3d.Vec4{X: 0.8, Y: 0.4, Z: 0.2, W: 1.0}
	}
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cube": n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: "cube",
			Parts: []scenemodel.Part{{
				Mesh:         m,
				MeshID:       1,
				Material:     scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
				MaterialID:   1,
				VertexColors: vcols,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
}

func assertPivotVec3Near(t *testing.T, label string, got, want [3]float64, tol float64) {
	t.Helper()
	for i := range 3 {
		if math.Abs(got[i]-want[i]) > tol {
			t.Fatalf("%s[%d] = %v, want %v (got=%v want=%v)", label, i, got[i], want[i], got, want)
		}
	}
}

func TestPivotOrigins(t *testing.T) {
	// Off-center cube at [10..12] x [5..7] x [3..5].
	lo := math3d.Vec3{X: 10, Y: 5, Z: 3}
	hi := math3d.Vec3{X: 12, Y: 7, Z: 5}

	cases := []struct {
		origin  PivotOrigin
		wantMin [3]float64
		wantMax [3]float64
	}{
		{PivotOriginBottomCenter, [3]float64{-1, 0, -1}, [3]float64{1, 2, 1}},
		{PivotOriginCenter, [3]float64{-1, -1, -1}, [3]float64{1, 1, 1}},
		{PivotOriginCentroid, [3]float64{-1, -1, -1}, [3]float64{1, 1, 1}},
		{PivotOriginTopCenter, [3]float64{-1, -2, -1}, [3]float64{1, 0, 1}},
		{PivotOriginFrontBottom, [3]float64{-1, 0, 0}, [3]float64{1, 2, 2}},
		{PivotOriginBackBottom, [3]float64{-1, 0, -2}, [3]float64{1, 2, 0}},
		{PivotOriginMinCorner, [3]float64{0, 0, 0}, [3]float64{2, 2, 2}},
		{PivotOriginMaxCorner, [3]float64{-2, -2, -2}, [3]float64{0, 0, 0}},
		{PivotOriginKeep, [3]float64{10, 5, 3}, [3]float64{12, 7, 5}},
	}

	for _, tc := range cases {
		t.Run(string(tc.origin), func(t *testing.T) {
			box := makePivotBoxMesh(lo, hi)
			opts := DefaultPivotOptions()
			opts.Origin = tc.origin

			out, rep, err := PivotMesh(box, opts)
			if err != nil {
				t.Fatalf("PivotMesh(%s): %v", tc.origin, err)
			}
			if rep.Origin != string(tc.origin) {
				t.Fatalf("origin = %q, want %q", rep.Origin, tc.origin)
			}
			assertPivotVec3Near(t, "boundsBefore.min", rep.BoundsBefore.Min, [3]float64{10, 5, 3}, 1e-4)
			assertPivotVec3Near(t, "boundsBefore.max", rep.BoundsBefore.Max, [3]float64{12, 7, 5}, 1e-4)
			assertPivotVec3Near(t, "boundsAfter.min", rep.BoundsAfter.Min, tc.wantMin, 1e-4)
			assertPivotVec3Near(t, "boundsAfter.max", rep.BoundsAfter.Max, tc.wantMax, 1e-4)
			if rep.Vertices != 24 || rep.Triangles != 12 {
				t.Fatalf("counts = (%d verts, %d tris), want (24, 12)", rep.Vertices, rep.Triangles)
			}
			if len(out.UVs) != 24 || len(out.Tangents) != 24 {
				t.Fatalf("attributes lost: uvs=%d tangents=%d", len(out.UVs), len(out.Tangents))
			}
		})
	}
}

func TestPivotOffsetAfterOrigin(t *testing.T) {
	box := makePivotBoxMesh(math3d.Vec3{X: 10, Y: 5, Z: 3}, math3d.Vec3{X: 12, Y: 7, Z: 5})
	opts := DefaultPivotOptions()
	opts.Origin = PivotOriginMinCorner
	opts.Offset = [3]float64{0.5, -0.25, 1.0}

	_, rep, err := PivotMesh(box, opts)
	if err != nil {
		t.Fatalf("PivotMesh: %v", err)
	}
	assertPivotVec3Near(t, "boundsAfter.min", rep.BoundsAfter.Min, [3]float64{0.5, -0.25, 1.0}, 1e-4)
	assertPivotVec3Near(t, "boundsAfter.max", rep.BoundsAfter.Max, [3]float64{2.5, 1.75, 3.0}, 1e-4)
}

func TestPivotFitHeight(t *testing.T) {
	// 2m cube -> -fit-height 4.0 -> exact height 4.0 (±1e-4).
	box := makePivotBoxMesh(math3d.Vec3{X: 10, Y: 5, Z: 3}, math3d.Vec3{X: 12, Y: 7, Z: 5})
	opts := DefaultPivotOptions()
	opts.Origin = PivotOriginBottomCenter
	opts.FitHeight = 4.0

	_, rep, err := PivotMesh(box, opts)
	if err != nil {
		t.Fatalf("PivotMesh(-fit-height): %v", err)
	}
	if math.Abs(rep.ScaleApplied-2.0) > 1e-4 {
		t.Fatalf("scaleApplied = %v, want 2.0", rep.ScaleApplied)
	}
	if math.Abs(rep.BoundsAfter.Size[1]-4.0) > 1e-4 {
		t.Fatalf("height = %v, want 4.0", rep.BoundsAfter.Size[1])
	}
	assertPivotVec3Near(t, "boundsAfter.min", rep.BoundsAfter.Min, [3]float64{-2, 0, -2}, 1e-4)
	assertPivotVec3Near(t, "boundsAfter.max", rep.BoundsAfter.Max, [3]float64{2, 4, 2}, 1e-4)
}

// TestPivotOriginY takes the height of the origin from -origin-y and the rest from -origin, so the box's X and Z follow one rule and its Y another.
func TestPivotOriginY(t *testing.T) {
	cases := []struct {
		origin           PivotOrigin
		originY          PivotOriginY
		wantMin, wantMax [3]float64
	}{
		{PivotOriginCenter, PivotOriginYKeep, [3]float64{-1, 5, -1}, [3]float64{1, 7, 1}},
		{PivotOriginKeep, PivotOriginYBottom, [3]float64{10, 0, 3}, [3]float64{12, 2, 5}},
		{PivotOriginCentroid, PivotOriginYBottom, [3]float64{-1, 0, -1}, [3]float64{1, 2, 1}},
		{PivotOriginBottomCenter, PivotOriginYTop, [3]float64{-1, -2, -1}, [3]float64{1, 0, 1}},
		{PivotOriginMinCorner, PivotOriginYCenter, [3]float64{0, -1, 0}, [3]float64{2, 1, 2}},
	}
	for _, tc := range cases {
		t.Run(string(tc.origin)+"/"+string(tc.originY), func(t *testing.T) {
			opts := DefaultPivotOptions()
			opts.Origin = tc.origin
			opts.OriginY = tc.originY
			_, rep, err := PivotMesh(makePivotBoxMesh(math3d.Vec3{X: 10, Y: 5, Z: 3}, math3d.Vec3{X: 12, Y: 7, Z: 5}), opts)
			if err != nil {
				t.Fatal(err)
			}
			if rep.OriginY != string(tc.originY) {
				t.Fatalf("originY = %q, want %q", rep.OriginY, tc.originY)
			}
			assertPivotVec3Near(t, "boundsAfter.min", rep.BoundsAfter.Min, tc.wantMin, 1e-4)
			assertPivotVec3Near(t, "boundsAfter.max", rep.BoundsAfter.Max, tc.wantMax, 1e-4)
		})
	}
	if _, err := ParsePivotOriginY("middle"); err == nil {
		t.Fatal("origin-y middle accepted")
	}
}

// TestPivotFitSize scales a 4x2x1 box so the chosen extent matches -fit-size, and refuses to combine it with -fit-height or to fit a flat axis.
func TestPivotFitSize(t *testing.T) {
	for _, tc := range []struct {
		axis  PivotFitAxis
		scale float64
	}{
		{PivotFitAxisMax, 0.25},
		{PivotFitAxisX, 0.25},
		{PivotFitAxisY, 0.5},
		{PivotFitAxisZ, 1},
	} {
		t.Run(string(tc.axis), func(t *testing.T) {
			opts := DefaultPivotOptions()
			opts.FitSize = 1
			opts.FitAxis = tc.axis
			_, rep, err := PivotMesh(makePivotBoxMesh(math3d.Vec3{}, math3d.Vec3{X: 4, Y: 2, Z: 1}), opts)
			if err != nil {
				t.Fatal(err)
			}
			if math.Abs(rep.ScaleApplied-tc.scale) > 1e-9 || rep.FitAxis != string(tc.axis) {
				t.Fatalf("scale %v on %q, want %v on %q", rep.ScaleApplied, rep.FitAxis, tc.scale, tc.axis)
			}
			assertPivotVec3Near(t, "boundsAfter.size", rep.BoundsAfter.Size, [3]float64{4 * tc.scale, 2 * tc.scale, tc.scale}, 1e-4)
		})
	}
	opts := DefaultPivotOptions()
	opts.FitSize, opts.FitHeight = 1, 1
	if _, _, err := PivotMesh(makePivotBoxMesh(math3d.Vec3{}, math3d.Vec3{X: 1, Y: 1, Z: 1}), opts); err == nil {
		t.Fatal("fit-size combined with fit-height")
	}
	opts = DefaultPivotOptions()
	opts.FitSize, opts.FitAxis = 1, PivotFitAxisZ
	if _, _, err := PivotMesh(makePivotBoxMesh(math3d.Vec3{}, math3d.Vec3{X: 1, Y: 1, Z: 0}), opts); err == nil {
		t.Fatal("fit a flat axis")
	}
}

func TestPivotUnitsAndScale(t *testing.T) {
	box := makePivotBoxMesh(math3d.Vec3{X: 0, Y: 0, Z: 0}, math3d.Vec3{X: 100, Y: 200, Z: 100})
	opts := DefaultPivotOptions()
	opts.Origin = PivotOriginBottomCenter
	opts.Units = "cm-to-m"

	_, rep, err := PivotMesh(box, opts)
	if err != nil {
		t.Fatalf("PivotMesh(cm-to-m): %v", err)
	}
	if math.Abs(rep.ScaleApplied-0.01) > 1e-6 {
		t.Fatalf("scaleApplied = %v, want 0.01", rep.ScaleApplied)
	}
	assertPivotVec3Near(t, "boundsAfter.size", rep.BoundsAfter.Size, [3]float64{1, 2, 1}, 1e-4)
	assertPivotVec3Near(t, "boundsAfter.min", rep.BoundsAfter.Min, [3]float64{-0.5, 0, -0.5}, 1e-4)
	assertPivotVec3Near(t, "boundsAfter.max", rep.BoundsAfter.Max, [3]float64{0.5, 2, 0.5}, 1e-4)
}

func TestPivotRotateY90Normals(t *testing.T) {
	box := makePivotBoxMesh(math3d.Vec3{X: -1, Y: 0, Z: -1}, math3d.Vec3{X: 1, Y: 2, Z: 1})
	opts := DefaultPivotOptions()
	opts.Origin = PivotOriginKeep
	opts.RotateYDeg = 90

	out, rep, err := PivotMesh(box, opts)
	if err != nil {
		t.Fatalf("PivotMesh(-rotate-y 90): %v", err)
	}
	if rep.RotateYDeg != 90 {
		t.Fatalf("rotateYDeg = %v, want 90", rep.RotateYDeg)
	}

	// Indices 0..3 were the +X face with normal (+1, 0, 0). After +90 deg around Y, it must be (0, 0, -1).
	for i := range 4 {
		n := out.Normals[i]
		assertPivotVec3Near(t, "+X face rotated normal", [3]float64{float64(n.X), float64(n.Y), float64(n.Z)}, [3]float64{0, 0, -1}, 1e-5)
		length := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
		if math.Abs(length-1.0) > 1e-5 {
			t.Fatalf("normal[%d] length = %v, want 1.0", i, length)
		}
	}
}

func TestPivotZUpToYUp(t *testing.T) {
	// Single triangle containing point (0, 0, 2) -> must map to (0, 2, 0).
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 2},
			{X: 1, Y: 0, Z: 0},
			{X: 0, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
		},
		Indices: []uint32{0, 1, 2},
	}
	opts := DefaultPivotOptions()
	opts.Origin = PivotOriginKeep
	opts.AxisConvert = "z-up-to-y-up"

	out, rep, err := PivotMesh(m, opts)
	if err != nil {
		t.Fatalf("PivotMesh(-axis-convert z-up-to-y-up): %v", err)
	}
	if rep.AxisConvert != "z-up-to-y-up" {
		t.Fatalf("axisConvert = %q, want z-up-to-y-up", rep.AxisConvert)
	}
	p0 := out.Positions[0]
	assertPivotVec3Near(t, "p0", [3]float64{float64(p0.X), float64(p0.Y), float64(p0.Z)}, [3]float64{0, 2, 0}, 1e-5)
	p2 := out.Positions[2]
	assertPivotVec3Near(t, "p2", [3]float64{float64(p2.X), float64(p2.Y), float64(p2.Z)}, [3]float64{0, 0, -1}, 1e-5)
	n0 := out.Normals[0]
	assertPivotVec3Near(t, "n0", [3]float64{float64(n0.X), float64(n0.Y), float64(n0.Z)}, [3]float64{0, 1, 0}, 1e-5)
}

func TestPivotBakeNodeTransformsAndGLBRoundTripDeterminism(t *testing.T) {
	buildInput := func() *scenemodel.Built {
		box := makePivotBoxMesh(math3d.Vec3{X: 0, Y: 0, Z: 0}, math3d.Vec3{X: 1, Y: 1, Z: 1})
		return makePivotBuilt(box, math3d.Transform{
			Pos:   math3d.Vec3{X: 10, Y: 5, Z: 3},
			Rot:   math3d.QuatIdentity(),
			Scale: math3d.Vec3{X: 2, Y: 2, Z: 2},
		})
	}

	opts := DefaultPivotOptions()
	opts.Origin = PivotOriginBottomCenter
	opts.RotateYDeg = 90

	b1 := buildInput()
	rep1, err := PivotBuilt(b1, opts)
	if err != nil {
		t.Fatalf("PivotBuilt run 1: %v", err)
	}
	if b1.Drawables[0].Node.WorldMatrix() != math3d.Mat4Identity() {
		t.Fatalf("node transform not reset to identity: %v", b1.Drawables[0].Node.WorldMatrix())
	}
	assertPivotVec3Near(t, "boundsBefore.min", rep1.BoundsBefore.Min, [3]float64{10, 5, 3}, 1e-4)
	assertPivotVec3Near(t, "boundsBefore.max", rep1.BoundsBefore.Max, [3]float64{12, 7, 5}, 1e-4)
	assertPivotVec3Near(t, "boundsAfter.min", rep1.BoundsAfter.Min, [3]float64{-1, 0, -1}, 1e-4)
	assertPivotVec3Near(t, "boundsAfter.max", rep1.BoundsAfter.Max, [3]float64{1, 2, 1}, 1e-4)
	if len(b1.Drawables[0].Parts[0].VertexColors) != 24 {
		t.Fatalf("vertex colors not preserved: got %d", len(b1.Drawables[0].Parts[0].VertexColors))
	}

	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB run 1: %v", err)
	}

	// Verify valid glTF/GLB round-trip via gltf.Load.
	doc, err := gltf.Load(glb1, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Meshes) == 0 {
		t.Fatal("reloaded GLB has no meshes")
	}

	// Verify byte determinism across independent runs.
	b2 := buildInput()
	if _, err := PivotBuilt(b2, opts); err != nil {
		t.Fatalf("PivotBuilt run 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB run 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("GLB output is not byte-deterministic (%d vs %d bytes)", len(glb1), len(glb2))
	}
}
