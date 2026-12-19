package authormeshweld

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func muvtlMakeQuadBuilt(size float32, matName string) *scenemodel.Built {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: size, Y: 0, Z: 0},
			{X: size, Y: size, Z: 0},
			{X: 0, Y: size, Z: 0},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0},
			{X: 1, Y: 0},
			{X: 1, Y: 1},
			{X: 0, Y: 1},
		},
		UV2s: []math3d.Vec2{
			{X: 0.25, Y: 0.25},
			{X: 0.75, Y: 0.25},
			{X: 0.75, Y: 0.75},
			{X: 0.25, Y: 0.75},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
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
							Name:      matName,
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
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

func muvtlApprox(a, b, eps float64) bool {
	return math.Abs(a-b) <= eps
}

func TestMeshUVTileTexelDensityCalibration(t *testing.T) {
	b := muvtlMakeQuadBuilt(2.0, "BrickWall")
	opts := DefaultMeshUVTileOptions()
	opts.TextureSize = 1024
	opts.TargetTexelDensity = 1024

	rep, err := TileMeshUVBuilt(b, opts)
	if err != nil {
		t.Fatalf("TileMeshUVBuilt failed: %v", err)
	}
	if rep.Vertices != 4 || rep.Triangles != 2 || rep.TextureSize != 1024 || rep.UVChannel != 0 {
		t.Fatalf("unexpected report metadata: %+v", rep)
	}
	if !muvtlApprox(rep.TexelDensityBefore, 512.0, 1e-4) {
		t.Fatalf("TexelDensityBefore = %v, want 512", rep.TexelDensityBefore)
	}
	if !muvtlApprox(rep.ScaleFactorApplied, 2.0, 1e-4) {
		t.Fatalf("ScaleFactorApplied = %v, want 2.0", rep.ScaleFactorApplied)
	}
	if !muvtlApprox(rep.TexelDensityAfter, 1024.0, 1e-3) {
		t.Fatalf("TexelDensityAfter = %v, want 1024", rep.TexelDensityAfter)
	}
	if !muvtlApprox(rep.UVMin[0], 0, 1e-5) || !muvtlApprox(rep.UVMin[1], 0, 1e-5) ||
		!muvtlApprox(rep.UVMax[0], 2.0, 1e-5) || !muvtlApprox(rep.UVMax[1], 2.0, 1e-5) {
		t.Fatalf("unexpected UV bounds: min=%v max=%v, want [0,0]..[2,2]", rep.UVMin, rep.UVMax)
	}
}

func TestMeshUVTileRepeat(t *testing.T) {
	b := muvtlMakeQuadBuilt(1.0, "Floor")
	opts := DefaultMeshUVTileOptions()
	opts.RepeatU = 3.0
	opts.RepeatV = 2.0

	rep, err := TileMeshUVBuilt(b, opts)
	if err != nil {
		t.Fatalf("TileMeshUVBuilt failed: %v", err)
	}
	if !muvtlApprox(rep.ScaleFactorApplied, 1.0, 1e-6) {
		t.Fatalf("ScaleFactorApplied = %v, want 1.0", rep.ScaleFactorApplied)
	}
	if !muvtlApprox(rep.UVMin[0], 0, 1e-5) || !muvtlApprox(rep.UVMin[1], 0, 1e-5) ||
		!muvtlApprox(rep.UVMax[0], 3.0, 1e-5) || !muvtlApprox(rep.UVMax[1], 2.0, 1e-5) {
		t.Fatalf("unexpected UV bounds: min=%v max=%v, want [0,0]..[3,2]", rep.UVMin, rep.UVMax)
	}
}

func TestMeshUVTileUDIMOffsets(t *testing.T) {
	// UDIM 1002 -> U += 1, V += 0
	b1 := muvtlMakeQuadBuilt(1.0, "Head")
	opts1 := DefaultMeshUVTileOptions()
	opts1.UDIM = 1002
	rep1, err := TileMeshUVBuilt(b1, opts1)
	if err != nil {
		t.Fatalf("UDIM 1002 failed: %v", err)
	}
	if rep1.UDIM != 1002 {
		t.Fatalf("UDIM = %d, want 1002", rep1.UDIM)
	}
	if !muvtlApprox(rep1.UVMin[0], 1.0, 1e-5) || !muvtlApprox(rep1.UVMin[1], 0.0, 1e-5) ||
		!muvtlApprox(rep1.UVMax[0], 2.0, 1e-5) || !muvtlApprox(rep1.UVMax[1], 1.0, 1e-5) {
		t.Fatalf("UDIM 1002 bounds: min=%v max=%v, want [1,0]..[2,1]", rep1.UVMin, rep1.UVMax)
	}

	// UDIM 1012 -> U += 1, V += 1
	b2 := muvtlMakeQuadBuilt(1.0, "Torso")
	opts2 := DefaultMeshUVTileOptions()
	opts2.UDIM = 1012
	rep2, err := TileMeshUVBuilt(b2, opts2)
	if err != nil {
		t.Fatalf("UDIM 1012 failed: %v", err)
	}
	if !muvtlApprox(rep2.UVMin[0], 1.0, 1e-5) || !muvtlApprox(rep2.UVMin[1], 1.0, 1e-5) ||
		!muvtlApprox(rep2.UVMax[0], 2.0, 1e-5) || !muvtlApprox(rep2.UVMax[1], 2.0, 1e-5) {
		t.Fatalf("UDIM 1012 bounds: min=%v max=%v, want [1,1]..[2,2]", rep2.UVMin, rep2.UVMax)
	}
}

func TestMeshUVTileChannel1LeavesUV0Untouched(t *testing.T) {
	b := muvtlMakeQuadBuilt(1.0, "Trim")
	origUV0 := append([]math3d.Vec2(nil), b.Drawables[0].Parts[0].Mesh.UVs...)

	opts := DefaultMeshUVTileOptions()
	opts.UVChannel = 1
	opts.RepeatU = 2.0
	opts.RepeatV = 2.0
	opts.UDIM = 1002

	rep, err := TileMeshUVBuilt(b, opts)
	if err != nil {
		t.Fatalf("channel 1 failed: %v", err)
	}
	if rep.UVChannel != 1 {
		t.Fatalf("UVChannel = %d, want 1", rep.UVChannel)
	}
	gotUV0 := b.Drawables[0].Parts[0].Mesh.UVs
	for i := range origUV0 {
		if gotUV0[i] != origUV0[i] {
			t.Fatalf("UV0[%d] modified: got %v, want %v", i, gotUV0[i], origUV0[i])
		}
	}
	// UV2s started in [0.25, 0.75], *2 -> [0.5, 1.5], +1 in U -> U in [1.5, 2.5], V in [0.5, 1.5].
	if !muvtlApprox(rep.UVMin[0], 1.5, 1e-5) || !muvtlApprox(rep.UVMin[1], 0.5, 1e-5) ||
		!muvtlApprox(rep.UVMax[0], 2.5, 1e-5) || !muvtlApprox(rep.UVMax[1], 1.5, 1e-5) {
		t.Fatalf("unexpected channel 1 bounds: min=%v max=%v", rep.UVMin, rep.UVMax)
	}
}

func TestMeshUVTileMaterialMatchAndPerIsland(t *testing.T) {
	b := muvtlMakeQuadBuilt(2.0, "Brick_Wall")
	// Add a second part with a different material.
	p2 := b.Drawables[0].Parts[0]
	p2.Material.Name = "Wood_Trim"
	p2.Mesh.UVs = append([]math3d.Vec2(nil), p2.Mesh.UVs...)
	b.Drawables[0].Parts = append(b.Drawables[0].Parts, p2)

	opts := DefaultMeshUVTileOptions()
	opts.Match = "brick"
	opts.TargetTexelDensity = 1024
	opts.PerIsland = true

	rep, err := TileMeshUVBuilt(b, opts)
	if err != nil {
		t.Fatalf("match + per-island failed: %v", err)
	}
	if rep.Vertices != 4 || rep.Triangles != 2 {
		t.Fatalf("expected only matched part processed, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
	}
	// Scaling [0,1]^2 by 2 around centroid (0.5, 0.5) yields [-0.5, 1.5]^2.
	if !muvtlApprox(rep.UVMin[0], -0.5, 1e-5) || !muvtlApprox(rep.UVMax[0], 1.5, 1e-5) {
		t.Fatalf("unexpected per-island bounds: min=%v max=%v, want [-0.5, -0.5]..[1.5, 1.5]", rep.UVMin, rep.UVMax)
	}
	// Unmatched part UVs must remain in [0, 1].
	for _, uv := range b.Drawables[0].Parts[1].Mesh.UVs {
		if uv.X < 0 || uv.X > 1 || uv.Y < 0 || uv.Y > 1 {
			t.Fatalf("unmatched part UV modified: %v", uv)
		}
	}
}

func TestMeshUVTileGLBRoundTripDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	glb, _, err := sceneexportglb.ExportGLB(muvtlMakeQuadBuilt(2.0, "Wall"), nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshUVTileOptions()
	opts.TargetTexelDensity = 1024
	opts.RepeatU = 2.0
	opts.RepeatV = 1.5
	opts.UDIM = 1002

	rep1, err := TileMeshUVGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("TileMeshUVGLB run 1: %v", err)
	}
	rep2, err := TileMeshUVGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("TileMeshUVGLB run 2: %v", err)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic GLB output across runs")
	}
	if rep1.TexelDensityBefore != rep2.TexelDensityBefore || rep1.TexelDensityAfter != rep2.TexelDensityAfter {
		t.Fatalf("non-deterministic report: %+v vs %+v", rep1, rep2)
	}

	loaded, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(loaded.Meshes) == 0 || len(loaded.Meshes[0].Primitives) == 0 {
		t.Fatalf("reloaded GLB missing mesh")
	}
	tc0 := loaded.Meshes[0].Primitives[0].TexCoords0
	if len(tc0) != 4 {
		t.Fatalf("reloaded TEXCOORD_0 len = %d, want 4", len(tc0))
	}
	// [0,1] * 2 (TD) * (2, 1.5) (Repeat) + (1, 0) (UDIM 1002) -> U in [1, 5], V in [0, 3].
	minU, maxU := float64(tc0[0].X), float64(tc0[0].X)
	minV, maxV := float64(tc0[0].Y), float64(tc0[0].Y)
	for _, uv := range tc0[1:] {
		minU = min(minU, float64(uv.X))
		maxU = max(maxU, float64(uv.X))
		minV = min(minV, float64(uv.Y))
		maxV = max(maxV, float64(uv.Y))
	}
	if !muvtlApprox(minU, 1.0, 1e-4) || !muvtlApprox(maxU, 5.0, 1e-4) ||
		!muvtlApprox(minV, 0.0, 1e-4) || !muvtlApprox(maxV, 3.0, 1e-4) {
		t.Fatalf("reloaded UV bounds = [%v,%v]..[%v,%v], want [1,0]..[5,3]", minU, minV, maxU, maxV)
	}
}

func TestMeshUVTileInvalidOptions(t *testing.T) {
	b := muvtlMakeQuadBuilt(1.0, "Mat")

	if _, err := TileMeshUVBuilt(nil, DefaultMeshUVTileOptions()); err == nil {
		t.Errorf("expected error for nil built scene")
	}

	cases := []struct {
		name   string
		mutate func(*MeshUVTileOptions)
	}{
		{"udim_999", func(o *MeshUVTileOptions) { o.UDIM = 999 }},
		{"udim_1101", func(o *MeshUVTileOptions) { o.UDIM = 1101 }},
		{"repeat_u_zero", func(o *MeshUVTileOptions) { o.RepeatU = 0 }},
		{"repeat_v_zero", func(o *MeshUVTileOptions) { o.RepeatV = 0 }},
		{"repeat_u_nan", func(o *MeshUVTileOptions) { o.RepeatU = math.NaN() }},
		{"tex_size_small", func(o *MeshUVTileOptions) { o.TextureSize = 8 }},
		{"uv_channel_2", func(o *MeshUVTileOptions) { o.UVChannel = 2 }},
		{"negative_td", func(o *MeshUVTileOptions) { o.TargetTexelDensity = -10 }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshUVTileOptions()
			tc.mutate(&opts)
			if _, err := TileMeshUVBuilt(b, opts); err == nil {
				t.Errorf("%s: expected validation error, got nil", tc.name)
			}
		})
	}
}
