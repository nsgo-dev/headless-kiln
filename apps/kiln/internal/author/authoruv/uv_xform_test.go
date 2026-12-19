package authoruv

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func uvxfTestBoxMesh(withUV2 bool) render3d.Mesh {
	// Unit quad/box faces with [0,1]x[0,1] UVs on front and back faces.
	positions := []math3d.Vec3{
		// Front face (z = +0.5)
		{X: -0.5, Y: -0.5, Z: 0.5},
		{X: 0.5, Y: -0.5, Z: 0.5},
		{X: 0.5, Y: 0.5, Z: 0.5},
		{X: -0.5, Y: 0.5, Z: 0.5},
		// Back face (z = -0.5)
		{X: 0.5, Y: -0.5, Z: -0.5},
		{X: -0.5, Y: -0.5, Z: -0.5},
		{X: -0.5, Y: 0.5, Z: -0.5},
		{X: 0.5, Y: 0.5, Z: -0.5},
	}
	normals := []math3d.Vec3{
		{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
		{Z: -1}, {Z: -1}, {Z: -1}, {Z: -1},
	}
	uvs := []math3d.Vec2{
		{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1},
		{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1},
	}
	indices := []uint32{
		0, 1, 2, 0, 2, 3,
		4, 5, 6, 4, 6, 7,
	}
	m := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}
	if withUV2 {
		m.UV2s = []math3d.Vec2{
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1},
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1},
		}
	}
	return m
}

func uvxfTestBuilt(parts ...scenemodel.Part) *scenemodel.Built {
	root := scene3d.NewNode("root")
	n := scene3d.NewNode("mesh")
	root.AddChild(n)
	b := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{
				Object: "box",
				Node:   n,
				Parts:  parts,
			},
		},
	}
	b.Layers = map[string]*scene3d.Node{"main": root}
	b.Objects = map[string]*scene3d.Node{"box": n}
	return b
}

func uvxfAssertNear(t *testing.T, label string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s = %.6f, want %.6f (tol %.1e)", label, got, want, tol)
	}
}

func TestUVXformScaleDefaultAndZeroPivot(t *testing.T) {
	// Default pivot (0.5, 0.5) with scale (2, 3) -> [-0.5, 1.5] x [-1.0, 2.0].
	b1 := uvxfTestBuilt(scenemodel.Part{
		Mesh:       uvxfTestBoxMesh(false),
		Material:   scenemodel.Material{Name: "mat0", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}},
		MaterialID: 0,
	})
	opts1 := DefaultUVXformOptions()
	opts1.ScaleU = 2
	opts1.ScaleV = 3
	rep1, err := TransformUVsBuilt(b1, opts1)
	if err != nil {
		t.Fatalf("TransformUVsBuilt default pivot: %v", err)
	}
	if rep1.VerticesTransformed != 8 || rep1.PrimitivesTransformed != 1 {
		t.Fatalf("unexpected counts: %+v", rep1)
	}
	uvxfAssertNear(t, "before.MinU", rep1.BoundsBefore.MinU, 0, 1e-6)
	uvxfAssertNear(t, "before.MaxU", rep1.BoundsBefore.MaxU, 1, 1e-6)
	uvxfAssertNear(t, "after.MinU", rep1.BoundsAfter.MinU, -0.5, 1e-6)
	uvxfAssertNear(t, "after.MaxU", rep1.BoundsAfter.MaxU, 1.5, 1e-6)
	uvxfAssertNear(t, "after.MinV", rep1.BoundsAfter.MinV, -1.0, 1e-6)
	uvxfAssertNear(t, "after.MaxV", rep1.BoundsAfter.MaxV, 2.0, 1e-6)
	if len(b1.Drawables[0].Parts[0].Mesh.Tangents) != 8 {
		t.Fatalf("expected 8 recomputed tangents, got %d", len(b1.Drawables[0].Parts[0].Mesh.Tangents))
	}

	// Pivot (0, 0) with scale (2, 3) -> [0, 2] x [0, 3].
	b2 := uvxfTestBuilt(scenemodel.Part{
		Mesh:       uvxfTestBoxMesh(false),
		Material:   scenemodel.Material{Name: "mat0", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}},
		MaterialID: 0,
	})
	opts2 := DefaultUVXformOptions()
	opts2.ScaleU = 2
	opts2.ScaleV = 3
	opts2.PivotU = 0
	opts2.PivotV = 0
	rep2, err := TransformUVsBuilt(b2, opts2)
	if err != nil {
		t.Fatalf("TransformUVsBuilt zero pivot: %v", err)
	}
	uvxfAssertNear(t, "after.MinU", rep2.BoundsAfter.MinU, 0, 1e-6)
	uvxfAssertNear(t, "after.MaxU", rep2.BoundsAfter.MaxU, 2, 1e-6)
	uvxfAssertNear(t, "after.MinV", rep2.BoundsAfter.MinV, 0, 1e-6)
	uvxfAssertNear(t, "after.MaxV", rep2.BoundsAfter.MaxV, 3, 1e-6)
}

func TestUVXformOffsetRotateFlipV(t *testing.T) {
	// Offset (0.25, 0.5).
	bOff := uvxfTestBuilt(scenemodel.Part{Mesh: uvxfTestBoxMesh(false), MaterialID: 0})
	optsOff := DefaultUVXformOptions()
	optsOff.OffsetU = 0.25
	optsOff.OffsetV = 0.5
	repOff, err := TransformUVsBuilt(bOff, optsOff)
	if err != nil {
		t.Fatalf("offset: %v", err)
	}
	uvxfAssertNear(t, "offset.MinU", repOff.BoundsAfter.MinU, 0.25, 1e-6)
	uvxfAssertNear(t, "offset.MaxU", repOff.BoundsAfter.MaxU, 1.25, 1e-6)
	uvxfAssertNear(t, "offset.MinV", repOff.BoundsAfter.MinV, 0.5, 1e-6)
	uvxfAssertNear(t, "offset.MaxV", repOff.BoundsAfter.MaxV, 1.5, 1e-6)

	// Rotate 90 degrees CCW around (0.5, 0.5):
	// (0,0)->(1,0), (1,0)->(1,1), (1,1)->(0,1), (0,1)->(0,0).
	bRot := uvxfTestBuilt(scenemodel.Part{Mesh: uvxfTestBoxMesh(false), MaterialID: 0})
	optsRot := DefaultUVXformOptions()
	optsRot.RotateDeg = 90
	if _, err := TransformUVsBuilt(bRot, optsRot); err != nil {
		t.Fatalf("rotate: %v", err)
	}
	rotUVs := bRot.Drawables[0].Parts[0].Mesh.UVs
	wantRot := [][2]float64{{1, 0}, {1, 1}, {0, 1}, {0, 0}}
	for i, w := range wantRot {
		uvxfAssertNear(t, "rotU", float64(rotUVs[i].X), w[0], 1e-5)
		uvxfAssertNear(t, "rotV", float64(rotUVs[i].Y), w[1], 1e-5)
	}

	// FlipV (glTF/DirectX V-flip around default pivot 0.5): v' = 1 - v.
	bFlip := uvxfTestBuilt(scenemodel.Part{Mesh: uvxfTestBoxMesh(false), MaterialID: 0})
	optsFlip := DefaultUVXformOptions()
	optsFlip.FlipV = true
	if _, err := TransformUVsBuilt(bFlip, optsFlip); err != nil {
		t.Fatalf("flip-v: %v", err)
	}
	flipUVs := bFlip.Drawables[0].Parts[0].Mesh.UVs
	wantFlip := [][2]float64{{0, 1}, {1, 1}, {1, 0}, {0, 0}}
	for i, w := range wantFlip {
		uvxfAssertNear(t, "flipU", float64(flipUVs[i].X), w[0], 1e-6)
		uvxfAssertNear(t, "flipV", float64(flipUVs[i].Y), w[1], 1e-6)
	}
}

func TestUVXformNormalizeAndClamp(t *testing.T) {
	m := uvxfTestBoxMesh(false)
	// Put UVs in [2, 6] x [-4, 0].
	for i, tc := range m.UVs {
		m.UVs[i] = math3d.Vec2{X: tc.X*4 + 2, Y: tc.Y*4 - 4}
	}
	b := uvxfTestBuilt(scenemodel.Part{Mesh: m, MaterialID: 0})
	opts := DefaultUVXformOptions()
	opts.Normalize = true
	opts.OffsetU = 0.25
	opts.Clamp = true
	rep, err := TransformUVsBuilt(b, opts)
	if err != nil {
		t.Fatalf("normalize+clamp: %v", err)
	}
	uvxfAssertNear(t, "before.MinU", rep.BoundsBefore.MinU, 2, 1e-6)
	uvxfAssertNear(t, "before.MaxU", rep.BoundsBefore.MaxU, 6, 1e-6)
	uvxfAssertNear(t, "before.MinV", rep.BoundsBefore.MinV, -4, 1e-6)
	uvxfAssertNear(t, "before.MaxV", rep.BoundsBefore.MaxV, 0, 1e-6)

	// Normalize -> [0,1]x[0,1], then OffsetU=+0.25 -> [0.25,1.25]x[0,1], then Clamp -> [0.25,1.0]x[0,1].
	uvxfAssertNear(t, "after.MinU", rep.BoundsAfter.MinU, 0.25, 1e-6)
	uvxfAssertNear(t, "after.MaxU", rep.BoundsAfter.MaxU, 1.0, 1e-6)
	uvxfAssertNear(t, "after.MinV", rep.BoundsAfter.MinV, 0.0, 1e-6)
	uvxfAssertNear(t, "after.MaxV", rep.BoundsAfter.MaxV, 1.0, 1e-6)
}

func TestUVXformChannel1PreservesChannel0(t *testing.T) {
	m := uvxfTestBoxMesh(true)
	origUV0 := append([]math3d.Vec2(nil), m.UVs...)
	b := uvxfTestBuilt(scenemodel.Part{Mesh: m, MaterialID: 0})

	opts := DefaultUVXformOptions()
	opts.Channel = 1
	opts.ScaleU = 2
	opts.ScaleV = 2
	opts.PivotU = 0
	opts.PivotV = 0
	rep, err := TransformUVsBuilt(b, opts)
	if err != nil {
		t.Fatalf("channel 1: %v", err)
	}
	if rep.Channel != 1 {
		t.Fatalf("channel = %d, want 1", rep.Channel)
	}
	got := b.Drawables[0].Parts[0].Mesh
	for i := range origUV0 {
		if got.UVs[i] != origUV0[i] {
			t.Fatalf("TEXCOORD_0[%d] modified: got %v, want %v", i, got.UVs[i], origUV0[i])
		}
	}
	uvxfAssertNear(t, "uv2.MaxU", rep.BoundsAfter.MaxU, 2.0, 1e-6)
	uvxfAssertNear(t, "uv2.MaxV", rep.BoundsAfter.MaxV, 2.0, 1e-6)
	if len(got.Tangents) != 0 {
		t.Fatalf("expected tangents untouched for channel 1, got %d", len(got.Tangents))
	}
}

func TestUVXformMaterialFilter(t *testing.T) {
	m0 := uvxfTestBoxMesh(false)
	m1 := uvxfTestBoxMesh(false)
	origM1 := append([]math3d.Vec2(nil), m1.UVs...)

	b := uvxfTestBuilt(
		scenemodel.Part{
			Mesh:       m0,
			Material:   scenemodel.Material{Name: "mat0", BaseColor: math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1}},
			MaterialID: 0,
		},
		scenemodel.Part{
			Mesh:       m1,
			Material:   scenemodel.Material{Name: "mat1", BaseColor: math3d.Vec4{X: 0, Y: 0, Z: 1, W: 1}},
			MaterialID: 1,
		},
	)

	opts := DefaultUVXformOptions()
	opts.MaterialIndex = 0
	opts.OffsetU = 0.5
	opts.OffsetV = 0.25
	rep, err := TransformUVsBuilt(b, opts)
	if err != nil {
		t.Fatalf("material filter: %v", err)
	}
	if rep.PrimitivesTransformed != 1 || rep.VerticesTransformed != 8 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	// Material 0 UVs shifted.
	uvxfAssertNear(t, "mat0.MinU", rep.BoundsAfter.MinU, 0.5, 1e-6)
	uvxfAssertNear(t, "mat0.MinV", rep.BoundsAfter.MinV, 0.25, 1e-6)

	// Material 1 UVs untouched.
	gotM1 := b.Drawables[0].Parts[1].Mesh.UVs
	for i := range origM1 {
		if gotM1[i] != origM1[i] {
			t.Fatalf("material 1 UV[%d] modified: got %v, want %v", i, gotM1[i], origM1[i])
		}
	}
}

func TestUVXformGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath1 := filepath.Join(dir, "out1.glb")
	outPath2 := filepath.Join(dir, "out2.glb")

	m := uvxfTestBoxMesh(true)
	vcols := make([]math3d.Vec4, len(m.Positions))
	for i := range vcols {
		vcols[i] = math3d.Vec4{X: 0.2, Y: 0.6, Z: 0.8, W: 1}
	}
	m.LinearColors = vcols
	b := uvxfTestBuilt(scenemodel.Part{
		Mesh:         m,
		VertexColors: vcols,
		Material:     scenemodel.Material{Name: "box_mat", BaseColor: math3d.Vec4{X: 0.9, Y: 0.8, Z: 0.7, W: 1}},
		MaterialID:   0,
	})
	inBytes, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB fixture: %v", err)
	}
	if err := os.WriteFile(inPath, inBytes, 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	opts := DefaultUVXformOptions()
	opts.ScaleU = 2
	opts.ScaleV = 3
	opts.PivotU = 0
	opts.PivotV = 0
	opts.OffsetU = 0.5
	opts.FlipV = true

	rep1, err := TransformUVsGLB(inPath, outPath1, opts)
	if err != nil {
		t.Fatalf("TransformUVsGLB #1: %v", err)
	}
	rep2, err := TransformUVsGLB(inPath, outPath2, opts)
	if err != nil {
		t.Fatalf("TransformUVsGLB #2: %v", err)
	}
	if rep1.VerticesTransformed != rep2.VerticesTransformed || rep1.BoundsAfter != rep2.BoundsAfter {
		t.Fatalf("non-deterministic reports: %+v vs %+v", rep1, rep2)
	}

	raw1, err := os.ReadFile(outPath1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	raw2, err := os.ReadFile(outPath2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(raw1, raw2) {
		t.Fatalf("GLB output is not byte-deterministic (%d vs %d bytes)", len(raw1), len(raw2))
	}

	gd, err := gltf.Load(raw1, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(gd.Meshes) == 0 || len(gd.Meshes[0].Primitives) == 0 {
		t.Fatalf("expected mesh primitive in output GLB")
	}
	prim := gd.Meshes[0].Primitives[0]
	if len(prim.Positions) != 8 || len(prim.Normals) != 8 || len(prim.TexCoords0) != 8 || len(prim.TexCoords1) != 8 || len(prim.Colors0) != 8 {
		t.Fatalf("expected geometry, normals, UV0, UV1, colors preserved; got pos=%d norm=%d uv0=%d uv1=%d col=%d",
			len(prim.Positions), len(prim.Normals), len(prim.TexCoords0), len(prim.TexCoords1), len(prim.Colors0))
	}
	if len(prim.Tangents) != 8 {
		t.Fatalf("expected 8 glTF tangents, got %d", len(prim.Tangents))
	}
	// Verify UV0 bounds match report: FlipV around 0 -> [-1,0], ScaleV=3 -> [-3,0]; ScaleU=2 + OffsetU=0.5 -> [0.5, 2.5].
	uvxfAssertNear(t, "roundtrip.MinU", rep1.BoundsAfter.MinU, 0.5, 1e-5)
	uvxfAssertNear(t, "roundtrip.MaxU", rep1.BoundsAfter.MaxU, 2.5, 1e-5)
	uvxfAssertNear(t, "roundtrip.MinV", rep1.BoundsAfter.MinV, -3.0, 1e-5)
	uvxfAssertNear(t, "roundtrip.MaxV", rep1.BoundsAfter.MaxV, 0.0, 1e-5)
}

func TestUVXformValidationErrors(t *testing.T) {
	b := uvxfTestBuilt(scenemodel.Part{Mesh: uvxfTestBoxMesh(false), MaterialID: 0})

	badCases := []struct {
		name string
		opts UVXformOptions
	}{
		{"bad channel", UVXformOptions{Channel: 2, ScaleU: 1, ScaleV: 1, MaterialIndex: -1}},
		{"bad material", UVXformOptions{Channel: 0, ScaleU: 1, ScaleV: 1, MaterialIndex: -2}},
		{"zero scaleU only", UVXformOptions{Channel: 0, ScaleU: 0, ScaleV: 2, MaterialIndex: -1}},
		{"nan rotate", UVXformOptions{Channel: 0, ScaleU: 1, ScaleV: 1, RotateDeg: math.NaN(), MaterialIndex: -1}},
		{"missing material", UVXformOptions{Channel: 0, ScaleU: 1, ScaleV: 1, MaterialIndex: 99}},
		{"missing channel 1", UVXformOptions{Channel: 1, ScaleU: 1, ScaleV: 1, MaterialIndex: -1}},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := TransformUVsBuilt(b, tc.opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}
