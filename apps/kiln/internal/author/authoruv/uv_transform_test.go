package authoruv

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
	"github.com/nsgo-dev/nsgo/core"
)

func uvfxTestQuadBuilt(uvs, uv2s []math3d.Vec2) *scenemodel.Built {
	pos := []math3d.Vec3{
		{X: 0, Y: 0, Z: 0},
		{X: 1, Y: 0, Z: 0},
		{X: 1, Y: 1, Z: 0},
		{X: 0, Y: 1, Z: 0},
	}
	norms := []math3d.Vec3{
		{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
	}
	idx := []uint32{0, 1, 2, 0, 2, 3}
	m := render3d.Mesh{
		Positions: pos,
		Normals:   norms,
		UVs:       append([]math3d.Vec2(nil), uvs...),
		UV2s:      append([]math3d.Vec2(nil), uv2s...),
		Indices:   idx,
		Colors: []core.Color{
			core.RGB(0xff0000),
			core.RGB(0x00ff00),
			core.RGB(0x0000ff),
			core.RGB(0xffffff),
		},
	}
	root := scene3d.NewNode("root")
	n := scene3d.NewNode("quad")
	n.SetParent(root, false)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"quad": n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: "quad",
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Material:   scenemodel.Material{Name: "albedo", BaseColor: math3d.Vec4{X: 0.8, Y: 0.6, Z: 0.4, W: 1}},
				Mesh:       m,
				VertexColors: []math3d.Vec4{
					{X: 1, Y: 0, Z: 0, W: 1},
					{X: 0, Y: 1, Z: 0, W: 1},
					{X: 0, Y: 0, Z: 1, W: 1},
					{X: 1, Y: 1, Z: 1, W: 1},
				},
				Skin: &scenemodel.PartSkin{
					Joints:  [][4]uint16{{0, 0, 0, 0}, {0, 0, 0, 0}, {0, 0, 0, 0}, {0, 0, 0, 0}},
					Weights: []math3d.Vec4{{X: 1}, {X: 1}, {X: 1}, {X: 1}},
				},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
}

func uvfxNear(a, b, tol float64) bool {
	return math.Abs(a-b) <= tol
}

func TestUVTransformFlipVInvolution(t *testing.T) {
	orig := []math3d.Vec2{
		{X: 0.1, Y: 0.2},
		{X: 0.9, Y: 0.2},
		{X: 0.9, Y: 0.75},
		{X: 0.1, Y: 0.75},
	}
	b := uvfxTestQuadBuilt(orig, nil)

	opts := DefaultUVTransformOptions()
	opts.FlipV = true
	rep1, err := TransformBuiltUV(b, opts)
	if err != nil {
		t.Fatalf("first FlipV: %v", err)
	}
	if rep1.VerticesUpdated != 4 {
		t.Fatalf("VerticesUpdated = %d, want 4", rep1.VerticesUpdated)
	}
	gotUVs := b.Drawables[0].Parts[0].Mesh.UVs
	if !uvfxNear(float64(gotUVs[0].Y), 0.8, 1e-6) {
		t.Fatalf("v after FlipV = %v, want 0.8", gotUVs[0].Y)
	}
	if !uvfxNear(float64(gotUVs[2].Y), 0.25, 1e-6) {
		t.Fatalf("v[2] after FlipV = %v, want 0.25", gotUVs[2].Y)
	}
	// Tangents should be recomputed on UV0 change.
	if len(b.Drawables[0].Parts[0].Mesh.Tangents) != 4 {
		t.Fatalf("expected 4 recomputed tangents, got %d", len(b.Drawables[0].Parts[0].Mesh.Tangents))
	}

	// Second FlipV is an involution (within float32 precision; exact for dyadic values like 0.75).
	if _, err := TransformBuiltUV(b, opts); err != nil {
		t.Fatalf("second FlipV: %v", err)
	}
	for i, want := range orig {
		got := b.Drawables[0].Parts[0].Mesh.UVs[i]
		if !uvfxNear(float64(got.X), float64(want.X), 1e-6) || !uvfxNear(float64(got.Y), float64(want.Y), 1e-6) {
			t.Fatalf("vert %d after double FlipV = (%v,%v), want (%v,%v)", i, got.X, got.Y, want.X, want.Y)
		}
	}
	if got := b.Drawables[0].Parts[0].Mesh.UVs[2].Y; got != orig[2].Y {
		t.Fatalf("dyadic vert 2 V after double FlipV = %v, want bit-exact %v", got, orig[2].Y)
	}
}

func TestUVTransformScaleAndOffset(t *testing.T) {
	orig := []math3d.Vec2{
		{X: 0.0, Y: 0.0},
		{X: 1.0, Y: 0.0},
		{X: 1.0, Y: 1.0},
		{X: 0.0, Y: 1.0},
	}
	b := uvfxTestQuadBuilt(orig, nil)

	scale, err := ParseUVScale("2,3")
	if err != nil {
		t.Fatalf("ParseUVScale: %v", err)
	}
	offset, err := ParseUVVec2("0.5,-0.25")
	if err != nil {
		t.Fatalf("ParseUVVec2: %v", err)
	}

	opts := DefaultUVTransformOptions()
	opts.Scale = scale
	opts.HasScale = true
	opts.Offset = offset

	rep, err := TransformBuiltUV(b, opts)
	if err != nil {
		t.Fatalf("TransformBuiltUV: %v", err)
	}
	// The scale is about the UV centre (0.5, 0.5), then the offset moves the result.
	want := []math3d.Vec2{
		{X: 0, Y: -1.25},
		{X: 2, Y: -1.25},
		{X: 2, Y: 1.75},
		{X: 0, Y: 1.75},
	}
	got := b.Drawables[0].Parts[0].Mesh.UVs
	for i := range want {
		if !uvfxNear(float64(got[i].X), float64(want[i].X), 1e-6) || !uvfxNear(float64(got[i].Y), float64(want[i].Y), 1e-6) {
			t.Fatalf("vert %d = %v, want %v", i, got[i], want[i])
		}
	}
	if rep.OutOfUnitBefore != 0 || rep.OutOfUnitAfter != 4 {
		t.Fatalf("outOfUnit = %d -> %d, want 0 -> 4", rep.OutOfUnitBefore, rep.OutOfUnitAfter)
	}
	if rep.BoundsAfterMin != [2]float64{0, -1.25} || rep.BoundsAfterMax != [2]float64{2, 1.75} {
		t.Fatalf("boundsAfter = %v..%v, want [0 -1.25]..[2 1.75]", rep.BoundsAfterMin, rep.BoundsAfterMax)
	}
}

func TestUVTransformRotate90CCW(t *testing.T) {
	// (1, 0.5) rotated +90 deg CCW around (0.5, 0.5) -> (0.5, 1.0).
	orig := []math3d.Vec2{
		{X: 1.0, Y: 0.5},
		{X: 0.5, Y: 1.0},
		{X: 0.0, Y: 0.5},
		{X: 0.5, Y: 0.0},
	}
	b := uvfxTestQuadBuilt(orig, nil)

	opts := DefaultUVTransformOptions()
	opts.RotateDeg = 90
	if _, err := TransformBuiltUV(b, opts); err != nil {
		t.Fatalf("TransformBuiltUV rotate: %v", err)
	}
	want := []math3d.Vec2{
		{X: 0.5, Y: 1.0},
		{X: 0.0, Y: 0.5},
		{X: 0.5, Y: 0.0},
		{X: 1.0, Y: 0.5},
	}
	got := b.Drawables[0].Parts[0].Mesh.UVs
	for i := range want {
		if !uvfxNear(float64(got[i].X), float64(want[i].X), 1e-5) || !uvfxNear(float64(got[i].Y), float64(want[i].Y), 1e-5) {
			t.Fatalf("vert %d after +90deg = (%v,%v), want (%v,%v)", i, got[i].X, got[i].Y, want[i].X, want[i].Y)
		}
	}
}

func TestUVTransformNormalizeOutOfBounds(t *testing.T) {
	// Bounding box [-2..4] in U (span 6) and [-1..2] in V (span 3) -> aspect 2:1.
	orig := []math3d.Vec2{
		{X: -2.0, Y: -1.0},
		{X: 4.0, Y: -1.0},
		{X: 4.0, Y: 2.0},
		{X: -2.0, Y: 2.0},
	}
	b := uvfxTestQuadBuilt(orig, nil)

	opts := DefaultUVTransformOptions()
	opts.Normalize = true
	rep, err := TransformBuiltUV(b, opts)
	if err != nil {
		t.Fatalf("TransformBuiltUV normalize: %v", err)
	}
	if rep.OutOfUnitBefore != 4 {
		t.Fatalf("OutOfUnitBefore = %d, want 4", rep.OutOfUnitBefore)
	}
	if rep.OutOfUnitAfter != 0 {
		t.Fatalf("OutOfUnitAfter = %d, want 0", rep.OutOfUnitAfter)
	}
	got := b.Drawables[0].Parts[0].Mesh.UVs
	for i, tc := range got {
		if tc.X < 0 || tc.X > 1 || tc.Y < 0 || tc.Y > 1 {
			t.Fatalf("vert %d UV %v out of [0,1]", i, tc)
		}
	}
	// Aspect ratio 2:1 preserved: U spans [0, 1], V spans [0, 0.5].
	if !uvfxNear(rep.BoundsAfterMin[0], 0, 1e-6) || !uvfxNear(rep.BoundsAfterMax[0], 1, 1e-6) {
		t.Fatalf("U bounds = [%v, %v], want [0, 1]", rep.BoundsAfterMin[0], rep.BoundsAfterMax[0])
	}
	if !uvfxNear(rep.BoundsAfterMin[1], 0, 1e-6) || !uvfxNear(rep.BoundsAfterMax[1], 0.5, 1e-6) {
		t.Fatalf("V bounds = [%v, %v], want [0, 0.5]", rep.BoundsAfterMin[1], rep.BoundsAfterMax[1])
	}
}

func TestUVTransformCopyToUV2SwapChannelsAndGLBRoundTrip(t *testing.T) {
	uv0 := []math3d.Vec2{
		{X: 0.1, Y: 0.2},
		{X: 0.6, Y: 0.2},
		{X: 0.6, Y: 0.7},
		{X: 0.1, Y: 0.7},
	}
	b := uvfxTestQuadBuilt(uv0, nil)

	// 1. FlipV + CopyToUV2 -> both TEXCOORD_0 and TEXCOORD_1 hold flipped UVs.
	opts := DefaultUVTransformOptions()
	opts.FlipV = true
	opts.CopyToUV2 = true
	if _, err := TransformBuiltUV(b, opts); err != nil {
		t.Fatalf("CopyToUV2: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}
	gd1, err := gltf.Load(glb1, nil)
	if err != nil {
		t.Fatalf("gltf.Load 1: %v", err)
	}
	prim1 := gd1.Meshes[0].Primitives[0]
	if len(prim1.TexCoords0) != 4 || len(prim1.TexCoords1) != 4 {
		t.Fatalf("expected 4 UV0 and 4 UV1, got %d and %d", len(prim1.TexCoords0), len(prim1.TexCoords1))
	}
	for i := range 4 {
		if prim1.TexCoords0[i] != prim1.TexCoords1[i] {
			t.Fatalf("vert %d UV0 %v != UV1 %v after CopyToUV2", i, prim1.TexCoords0[i], prim1.TexCoords1[i])
		}
		if !uvfxNear(float64(prim1.TexCoords0[i].Y), 1.0-float64(uv0[i].Y), 1e-5) {
			t.Fatalf("vert %d UV0.Y = %v, want %v", i, prim1.TexCoords0[i].Y, 1.0-float64(uv0[i].Y))
		}
	}

	// Verify attributes preserved: positions, normals, colors, skinning.
	if len(prim1.Positions) != 4 || len(prim1.Normals) != 4 {
		t.Fatalf("positions/normals lost: %d/%d", len(prim1.Positions), len(prim1.Normals))
	}
	if len(b.Drawables[0].Parts[0].VertexColors) != 4 {
		t.Fatalf("vertex colors lost")
	}
	if b.Drawables[0].Parts[0].Skin == nil || len(b.Drawables[0].Parts[0].Skin.Joints) != 4 {
		t.Fatalf("skinning lost")
	}

	// 2. Transform only channel 1, then swap channels and verify via GLB round-trip.
	ch1Opts := DefaultUVTransformOptions()
	ch1Opts.Channel = 1
	ch1Opts.Offset = [2]float64{0.25, 0.1}
	if _, err := TransformBuiltUV(b, ch1Opts); err != nil {
		t.Fatalf("Channel 1 offset: %v", err)
	}
	beforeUV0 := append([]math3d.Vec2(nil), b.Drawables[0].Parts[0].Mesh.UVs...)
	beforeUV1 := append([]math3d.Vec2(nil), b.Drawables[0].Parts[0].Mesh.UV2s...)

	swapOpts := DefaultUVTransformOptions()
	swapOpts.SwapChannels = true
	if _, err := TransformBuiltUV(b, swapOpts); err != nil {
		t.Fatalf("SwapChannels: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	gd2, err := gltf.Load(glb2, nil)
	if err != nil {
		t.Fatalf("gltf.Load 2: %v", err)
	}
	prim2 := gd2.Meshes[0].Primitives[0]
	for i := range 4 {
		if !uvfxNear(float64(prim2.TexCoords0[i].X), float64(beforeUV1[i].X), 1e-5) ||
			!uvfxNear(float64(prim2.TexCoords0[i].Y), float64(beforeUV1[i].Y), 1e-5) {
			t.Fatalf("after swap vert %d UV0 = %v, want old UV1 %v", i, prim2.TexCoords0[i], beforeUV1[i])
		}
		if !uvfxNear(float64(prim2.TexCoords1[i].X), float64(beforeUV0[i].X), 1e-5) ||
			!uvfxNear(float64(prim2.TexCoords1[i].Y), float64(beforeUV0[i].Y), 1e-5) {
			t.Fatalf("after swap vert %d UV1 = %v, want old UV0 %v", i, prim2.TexCoords1[i], beforeUV0[i])
		}
	}
}

func TestUVTransformByteDeterminism(t *testing.T) {
	uv0 := []math3d.Vec2{
		{X: -0.5, Y: 0.2},
		{X: 1.5, Y: 0.2},
		{X: 1.5, Y: 1.8},
		{X: -0.5, Y: 1.8},
	}
	run := func() []byte {
		b := uvfxTestQuadBuilt(uv0, nil)
		opts := DefaultUVTransformOptions()
		opts.FlipV = true
		opts.Scale = [2]float64{2, 1.5}
		opts.HasScale = true
		opts.RotateDeg = 45
		opts.Offset = [2]float64{0.1, -0.2}
		opts.Normalize = true
		opts.Margin = 0.02
		opts.CopyToUV2 = true
		if _, err := TransformBuiltUV(b, opts); err != nil {
			t.Fatalf("TransformBuiltUV: %v", err)
		}
		raw, _, err := sceneexportglb.ExportGLB(b, nil)
		if err != nil {
			t.Fatalf("ExportGLB: %v", err)
		}
		return raw
	}
	a := run()
	b := run()
	if !bytes.Equal(a, b) {
		t.Fatalf("GLB output is not byte-deterministic (len %d vs %d)", len(a), len(b))
	}
}

// TestUVTransformStretchNormalize fills each axis on its own when Stretch is set, as the former kiln meshuvtransform -keep-aspect=false and kiln uvxform -normalize did.
func TestUVTransformStretchNormalize(t *testing.T) {
	orig := []math3d.Vec2{{X: 0, Y: 0}, {X: 2, Y: 0}, {X: 2, Y: 0.5}, {X: 0, Y: 0.5}}
	b := uvfxTestQuadBuilt(orig, nil)
	if _, err := TransformBuiltUV(b, UVTransformOptions{Normalize: true, Margin: 0.1, Stretch: true}); err != nil {
		t.Fatal(err)
	}
	want := []math3d.Vec2{{X: 0.1, Y: 0.1}, {X: 0.9, Y: 0.1}, {X: 0.9, Y: 0.9}, {X: 0.1, Y: 0.9}}
	for i, got := range b.Drawables[0].Parts[0].Mesh.UVs {
		if !uvfxNear(float64(got.X), float64(want[i].X), 1e-6) || !uvfxNear(float64(got.Y), float64(want[i].Y), 1e-6) {
			t.Fatalf("UV %d = %v, want %v", i, got, want[i])
		}
	}

	// Without Stretch the aspect ratio holds: V spans a quarter of U.
	b = uvfxTestQuadBuilt(orig, nil)
	if _, err := TransformBuiltUV(b, UVTransformOptions{Normalize: true, Margin: 0.1}); err != nil {
		t.Fatal(err)
	}
	if got := b.Drawables[0].Parts[0].Mesh.UVs[2]; !uvfxNear(float64(got.X), 0.9, 1e-6) || !uvfxNear(float64(got.Y), 0.3, 1e-6) {
		t.Fatalf("aspect-preserving UV 2 = %v, want (0.9, 0.3)", got)
	}
}

// TestUVTransformMaterialAndLODs transforms only the primitives of one material, together with their levels of detail.
func TestUVTransformMaterialAndLODs(t *testing.T) {
	orig := []math3d.Vec2{{X: 0.1, Y: 0.2}, {X: 0.9, Y: 0.2}, {X: 0.9, Y: 0.8}, {X: 0.1, Y: 0.8}}
	b := uvfxTestQuadBuilt(orig, nil)
	other := b.Drawables[0].Parts[0]
	other.MaterialID = 2
	other.Mesh.UVs = append([]math3d.Vec2(nil), orig...)
	b.Drawables[0].Parts = append(b.Drawables[0].Parts, other)
	lod := b.Drawables[0].Parts[0].Mesh
	lod.UVs = append([]math3d.Vec2(nil), orig...)
	// Level 0 shares the primitive's arrays, as scenemodel builds it, so it must not be flipped twice.
	b.Drawables[0].Parts[0].LODs = []scenemodel.PartLOD{{Mesh: b.Drawables[0].Parts[0].Mesh}, {Mesh: lod}}

	rep, err := TransformBuiltUV(b, UVTransformOptions{FlipV: true, HasMaterial: true, MaterialIndex: 1})
	if err != nil {
		t.Fatal(err)
	}
	if rep.VerticesUpdated != 4 {
		t.Fatalf("VerticesUpdated = %d, want the 4 of the material 1 primitive", rep.VerticesUpdated)
	}
	parts := b.Drawables[0].Parts
	for i := range orig {
		if got := parts[0].Mesh.UVs[i].Y; !uvfxNear(float64(got), 1-float64(orig[i].Y), 1e-6) {
			t.Fatalf("material 1 V %d = %v, want %v", i, got, 1-orig[i].Y)
		}
		if got := parts[0].LODs[1].Mesh.UVs[i].Y; !uvfxNear(float64(got), 1-float64(orig[i].Y), 1e-6) {
			t.Fatalf("material 1 LOD V %d = %v, want it flipped with its primitive", i, got)
		}
		if got := parts[1].Mesh.UVs[i]; got != orig[i] {
			t.Fatalf("material 2 UV %d = %v, want it untouched", i, got)
		}
	}

	if _, err := TransformBuiltUV(uvfxTestQuadBuilt(orig, nil), UVTransformOptions{FlipV: true, HasMaterial: true, MaterialIndex: 7}); err == nil {
		t.Fatal("expected an error for a material no primitive uses")
	}
}
