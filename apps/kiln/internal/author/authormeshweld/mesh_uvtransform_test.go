package authormeshweld

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func muvtMakeTestQuadBuilt(withUV2, withTangents bool) *scenemodel.Built {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 1, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0.0, Y: 0.0},
			{X: 1.0, Y: 0.0},
			{X: 1.0, Y: 1.0},
			{X: 0.0, Y: 1.0},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
	if withUV2 {
		m.UV2s = []math3d.Vec2{
			{X: 0.1, Y: 0.2},
			{X: 0.5, Y: 0.2},
			{X: 0.5, Y: 0.8},
			{X: 0.1, Y: 0.8},
		}
	}
	if withTangents {
		_ = authorcore.GenerateGLTFAwareTangents(&m)
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("quad")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"quad": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "quad",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "mat",
							BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1},
							Roughness: 0.5,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func muvtAssertClose(t *testing.T, label string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s: got %.6f, want %.6f (tol %.1e)", label, got, want, tol)
	}
}

func TestMeshUVTransformScale(t *testing.T) {
	built := muvtMakeTestQuadBuilt(false, false)
	opts := DefaultMeshUVTransformOptions()
	opts.ScaleU = 2
	opts.ScaleV = 3

	rep, err := UVTransformMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("UVTransformMeshBuilt: %v", err)
	}
	if rep.PrimitivesProcessed != 1 || rep.UVsTransformed != 4 || rep.Channel != 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	// Around default pivot (0.5, 0.5):
	// u in [0, 1] -> [-0.5, 1.5], v in [0, 1] -> [-1.0, 2.0].
	muvtAssertClose(t, "UVMinBefore.U", rep.UVMinBefore[0], 0.0, 1e-6)
	muvtAssertClose(t, "UVMaxBefore.V", rep.UVMaxBefore[1], 1.0, 1e-6)
	muvtAssertClose(t, "UVMinAfter.U", rep.UVMinAfter[0], -0.5, 1e-6)
	muvtAssertClose(t, "UVMaxAfter.U", rep.UVMaxAfter[0], 1.5, 1e-6)
	muvtAssertClose(t, "UVMinAfter.V", rep.UVMinAfter[1], -1.0, 1e-6)
	muvtAssertClose(t, "UVMaxAfter.V", rep.UVMaxAfter[1], 2.0, 1e-6)

	uvs := built.Drawables[0].Parts[0].Mesh.UVs
	muvtAssertClose(t, "uv[0].X", float64(uvs[0].X), -0.5, 1e-6)
	muvtAssertClose(t, "uv[0].Y", float64(uvs[0].Y), -1.0, 1e-6)
	muvtAssertClose(t, "uv[2].X", float64(uvs[2].X), 1.5, 1e-6)
	muvtAssertClose(t, "uv[2].Y", float64(uvs[2].Y), 2.0, 1e-6)
}

func TestMeshUVTransformOffset(t *testing.T) {
	built := muvtMakeTestQuadBuilt(false, false)
	opts := DefaultMeshUVTransformOptions()
	opts.OffsetU = 0.5
	opts.OffsetV = -0.25

	rep, err := UVTransformMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("UVTransformMeshBuilt: %v", err)
	}
	muvtAssertClose(t, "UVMinAfter.U", rep.UVMinAfter[0], 0.5, 1e-6)
	muvtAssertClose(t, "UVMaxAfter.U", rep.UVMaxAfter[0], 1.5, 1e-6)
	muvtAssertClose(t, "UVMinAfter.V", rep.UVMinAfter[1], -0.25, 1e-6)
	muvtAssertClose(t, "UVMaxAfter.V", rep.UVMaxAfter[1], 0.75, 1e-6)
}

func TestMeshUVTransformRotate90(t *testing.T) {
	built := muvtMakeTestQuadBuilt(false, false)
	opts := DefaultMeshUVTransformOptions()
	opts.RotateDeg = 90
	opts.PivotU = 0.5
	opts.PivotV = 0.5

	_, err := UVTransformMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("UVTransformMeshBuilt: %v", err)
	}

	uvs := built.Drawables[0].Parts[0].Mesh.UVs
	// CCW 90 deg around (0.5, 0.5):
	// (0,0) -> (1,0), (1,0) -> (1,1), (1,1) -> (0,1), (0,1) -> (0,0)
	want := []math3d.Vec2{
		{X: 1, Y: 0},
		{X: 1, Y: 1},
		{X: 0, Y: 1},
		{X: 0, Y: 0},
	}
	for i := range want {
		muvtAssertClose(t, "rot.X", float64(uvs[i].X), float64(want[i].X), 1e-5)
		muvtAssertClose(t, "rot.Y", float64(uvs[i].Y), float64(want[i].Y), 1e-5)
	}
}

func TestMeshUVTransformFlipUV(t *testing.T) {
	built := muvtMakeTestQuadBuilt(false, true)
	origTangents := append([]math3d.Vec4(nil), built.Drawables[0].Parts[0].Mesh.Tangents...)
	if len(origTangents) != 4 {
		t.Fatalf("expected 4 initial tangents, got %d", len(origTangents))
	}

	opts := DefaultMeshUVTransformOptions()
	opts.FlipV = true
	opts.RecomputeTangents = true

	_, err := UVTransformMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("UVTransformMeshBuilt: %v", err)
	}

	m := built.Drawables[0].Parts[0].Mesh
	// (0,0)->(0,1), (1,0)->(1,1), (1,1)->(1,0), (0,1)->(0,0)
	muvtAssertClose(t, "flipV[0].Y", float64(m.UVs[0].Y), 1.0, 1e-6)
	muvtAssertClose(t, "flipV[1].Y", float64(m.UVs[1].Y), 1.0, 1e-6)
	muvtAssertClose(t, "flipV[2].Y", float64(m.UVs[2].Y), 0.0, 1e-6)
	muvtAssertClose(t, "flipV[3].Y", float64(m.UVs[3].Y), 0.0, 1e-6)

	if len(m.Tangents) != 4 {
		t.Fatalf("expected 4 refreshed tangents, got %d", len(m.Tangents))
	}
	// Flipping V inverts bitangent handedness (W flips sign).
	if m.Tangents[0].W == origTangents[0].W {
		t.Fatalf("expected tangent handedness W to flip after FlipV, got before=%v after=%v", origTangents[0], m.Tangents[0])
	}
}

func TestMeshUVTransformNormalizeWithMargin(t *testing.T) {
	built := muvtMakeTestQuadBuilt(false, false)
	// Give the quad an asymmetric, out-of-range UV box: U in [-2, 6] (span 8), V in [1, 5] (span 4).
	built.Drawables[0].Parts[0].Mesh.UVs = []math3d.Vec2{
		{X: -2, Y: 1},
		{X: 6, Y: 1},
		{X: 6, Y: 5},
		{X: -2, Y: 5},
	}

	opts := DefaultMeshUVTransformOptions()
	opts.Normalize = true
	opts.Margin = 0.05
	opts.KeepAspect = true

	rep, err := UVTransformMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("UVTransformMeshBuilt: %v", err)
	}
	if rep.UVMinAfter[0] < 0.05-1e-6 || rep.UVMaxAfter[0] > 0.95+1e-6 ||
		rep.UVMinAfter[1] < 0.05-1e-6 || rep.UVMaxAfter[1] > 0.95+1e-6 {
		t.Fatalf("normalized UVs escaped [0.05, 0.95]: min=%v max=%v", rep.UVMinAfter, rep.UVMaxAfter)
	}
	// U spans full [0.05, 0.95] (0.90), while V preserves 2:1 aspect (0.45 centered -> [0.275, 0.725]).
	muvtAssertClose(t, "keepAspect minU", rep.UVMinAfter[0], 0.05, 1e-5)
	muvtAssertClose(t, "keepAspect maxU", rep.UVMaxAfter[0], 0.95, 1e-5)
	muvtAssertClose(t, "keepAspect minV", rep.UVMinAfter[1], 0.275, 1e-5)
	muvtAssertClose(t, "keepAspect maxV", rep.UVMaxAfter[1], 0.725, 1e-5)

	// Without KeepAspect, both U and V stretch to [0.05, 0.95].
	built2 := muvtMakeTestQuadBuilt(false, false)
	built2.Drawables[0].Parts[0].Mesh.UVs = []math3d.Vec2{
		{X: -2, Y: 1},
		{X: 6, Y: 1},
		{X: 6, Y: 5},
		{X: -2, Y: 5},
	}
	opts.KeepAspect = false
	rep2, err := UVTransformMeshBuilt(built2, opts)
	if err != nil {
		t.Fatalf("UVTransformMeshBuilt (no keepAspect): %v", err)
	}
	muvtAssertClose(t, "stretch minU", rep2.UVMinAfter[0], 0.05, 1e-5)
	muvtAssertClose(t, "stretch maxU", rep2.UVMaxAfter[0], 0.95, 1e-5)
	muvtAssertClose(t, "stretch minV", rep2.UVMinAfter[1], 0.05, 1e-5)
	muvtAssertClose(t, "stretch maxV", rep2.UVMaxAfter[1], 0.95, 1e-5)
}

func TestMeshUVTransformChannel1AndRoundTripDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	built := muvtMakeTestQuadBuilt(true, true)
	glbIn, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(inPath, glbIn, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	opts := DefaultMeshUVTransformOptions()
	opts.Channel = 1
	opts.FlipU = true
	opts.OffsetV = 0.1

	rep1, err := UVTransformMeshGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("UVTransformMeshGLB #1: %v", err)
	}
	rep2, err := UVTransformMeshGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("UVTransformMeshGLB #2: %v", err)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("ReadFile out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("ReadFile out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("GLB output is not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
	if rep1.Channel != 1 || rep1.UVsTransformed != 4 || rep2.UVsTransformed != 4 {
		t.Fatalf("unexpected reports: rep1=%+v rep2=%+v", rep1, rep2)
	}

	doc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Meshes) == 0 || len(doc.Meshes[0].Primitives) == 0 {
		t.Fatalf("reloaded GLB has no mesh primitives")
	}
	prim := doc.Meshes[0].Primitives[0]
	if len(prim.TexCoords0) != 4 || len(prim.TexCoords1) != 4 {
		t.Fatalf("expected 4 TEXCOORD_0 and 4 TEXCOORD_1, got %d and %d", len(prim.TexCoords0), len(prim.TexCoords1))
	}
	// TEXCOORD_0 must remain untouched: (0,0), (1,0), (1,1), (0,1).
	muvtAssertClose(t, "uv0[0].X", float64(prim.TexCoords0[0].X), 0.0, 1e-5)
	muvtAssertClose(t, "uv0[2].X", float64(prim.TexCoords0[2].X), 1.0, 1e-5)
	// TEXCOORD_1 had (0.1, 0.2) -> OffsetV +0.1 -> 0.3, FlipU -> 1 - 0.1 = 0.9.
	muvtAssertClose(t, "uv1[0].X", float64(prim.TexCoords1[0].X), 0.9, 1e-5)
	muvtAssertClose(t, "uv1[0].Y", float64(prim.TexCoords1[0].Y), 0.3, 1e-5)
}

func TestMeshUVTransformInvalidOptions(t *testing.T) {
	built := muvtMakeTestQuadBuilt(false, false)
	if _, err := UVTransformMeshBuilt(nil, DefaultMeshUVTransformOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}

	cases := []struct {
		name string
		edit func(*MeshUVTransformOptions)
	}{
		{"channel=-1", func(o *MeshUVTransformOptions) { o.Channel = -1 }},
		{"channel=2", func(o *MeshUVTransformOptions) { o.Channel = 2 }},
		{"scaleU=0", func(o *MeshUVTransformOptions) { o.ScaleU = 0 }},
		{"scaleV=0", func(o *MeshUVTransformOptions) { o.ScaleV = 0 }},
		{"scaleU=NaN", func(o *MeshUVTransformOptions) { o.ScaleU = math.NaN() }},
		{"scaleV=Inf", func(o *MeshUVTransformOptions) { o.ScaleV = math.Inf(1) }},
		{"offsetU=NaN", func(o *MeshUVTransformOptions) { o.OffsetU = math.NaN() }},
		{"offsetV=Inf", func(o *MeshUVTransformOptions) { o.OffsetV = math.Inf(-1) }},
		{"rotate=NaN", func(o *MeshUVTransformOptions) { o.RotateDeg = math.NaN() }},
		{"pivotU=Inf", func(o *MeshUVTransformOptions) { o.PivotU = math.Inf(1) }},
		{"pivotV=NaN", func(o *MeshUVTransformOptions) { o.PivotV = math.NaN() }},
		{"margin<0", func(o *MeshUVTransformOptions) { o.Margin = -0.01 }},
		{"margin>0.25", func(o *MeshUVTransformOptions) { o.Margin = 0.3 }},
		{"margin=NaN", func(o *MeshUVTransformOptions) { o.Margin = math.NaN() }},
	}
	for _, tc := range cases {
		opts := DefaultMeshUVTransformOptions()
		tc.edit(&opts)
		if _, err := UVTransformMeshBuilt(built, opts); err == nil {
			t.Errorf("case %s: expected error, got nil", tc.name)
		}
	}

	if _, err := UVTransformMeshGLB("", "out.glb", DefaultMeshUVTransformOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := UVTransformMeshGLB("in.glb", "", DefaultMeshUVTransformOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
