package sceneuvminimize

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenemask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvabf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvaudit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvtransform"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func makeTestQuadMesh(u0, v0, u1, v1 float32) render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 1, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: u0, Y: v0},
			{X: u1, Y: v0},
			{X: u1, Y: v1},
			{X: u0, Y: v1},
		},
		UV2s: []math3d.Vec2{
			{X: u0, Y: v0},
			{X: u1, Y: v0},
			{X: u1, Y: v1},
			{X: u0, Y: v1},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
}

func assertUVClose(t *testing.T, label string, got math3d.Vec2, wantX, wantY float64) {
	t.Helper()
	if math.Abs(float64(got.X)-wantX) > 1e-4 || math.Abs(float64(got.Y)-wantY) > 1e-4 {
		t.Errorf("%s = (%v, %v), want (%v, %v)", label, got.X, got.Y, wantX, wantY)
	}
}

func TestUVTransformScaleOffsetRotate(t *testing.T) {
	// Scale 2x, 0.5y around default pivot (0.5, 0.5) and offset by (+1, -0.25).
	b := makeBuiltSingle("quad", makeTestQuadMesh(0, 0, 1, 1))
	rep, err := sceneuvtransform.TransformBuiltUVs(b, "", sceneuvtransform.UVTransformOptions{
		Scale:  [2]float64{2, 0.5},
		Offset: [2]float64{1, -0.25},
	})
	if err != nil {
		t.Fatalf("TransformBuiltUVs scale+offset: %v", err)
	}
	if rep.Parts != 1 || rep.Vertices != 4 {
		t.Errorf("unexpected report: %+v", rep)
	}
	m := b.Drawables[0].Parts[0].Mesh
	// (0,0) -> scale around (0.5,0.5) => (-0.5, 0.25) -> offset => (0.5, 0.0)
	// (1,1) -> scale around (0.5,0.5) => (1.5, 0.75) -> offset => (2.5, 0.5)
	assertUVClose(t, "uv[0]", m.UVs[0], 0.5, 0.0)
	assertUVClose(t, "uv[2]", m.UVs[2], 2.5, 0.5)
	assertUVClose(t, "uv2[2]", m.UV2s[2], 2.5, 0.5)
	if len(m.Tangents) != len(m.Positions) {
		t.Errorf("tangents not regenerated: got %d, want %d", len(m.Tangents), len(m.Positions))
	}

	// Rotate 90 degrees CCW around (0.5, 0.5).
	bRot := makeBuiltSingle("quad", makeTestQuadMesh(0, 0, 1, 1))
	if _, err := sceneuvtransform.TransformBuiltUVs(bRot, "", sceneuvtransform.UVTransformOptions{RotateDeg: 90}); err != nil {
		t.Fatalf("TransformBuiltUVs rotate: %v", err)
	}
	mr := bRot.Drawables[0].Parts[0].Mesh
	// (0,0) -> (-0.5,-0.5) rotated +90 => (+0.5,-0.5) -> (1, 0)
	// (1,0) -> (+0.5,-0.5) rotated +90 => (+0.5,+0.5) -> (1, 1)
	assertUVClose(t, "rot uv[0]", mr.UVs[0], 1, 0)
	assertUVClose(t, "rot uv[1]", mr.UVs[1], 1, 1)
	assertUVClose(t, "rot uv[2]", mr.UVs[2], 0, 1)
	assertUVClose(t, "rot uv[3]", mr.UVs[3], 0, 0)
	if len(mr.Tangents) != len(mr.Positions) {
		t.Errorf("rotate tangents not regenerated: got %d, want %d", len(mr.Tangents), len(mr.Positions))
	}
}

func TestUVTransformFlipUAndFlipV(t *testing.T) {
	b := makeBuiltSingle("quad", makeTestQuadMesh(0.1, 0.2, 0.7, 0.8))
	if _, err := sceneuvtransform.TransformBuiltUVs(b, "", sceneuvtransform.UVTransformOptions{FlipU: true, FlipV: true}); err != nil {
		t.Fatalf("TransformBuiltUVs flip: %v", err)
	}
	m := b.Drawables[0].Parts[0].Mesh
	assertUVClose(t, "flip uv[0]", m.UVs[0], 0.9, 0.8)
	assertUVClose(t, "flip uv[1]", m.UVs[1], 0.3, 0.8)
	assertUVClose(t, "flip uv[2]", m.UVs[2], 0.3, 0.2)
	assertUVClose(t, "flip uv[3]", m.UVs[3], 0.9, 0.2)
	if len(m.Tangents) != len(m.Positions) {
		t.Errorf("flip tangents not regenerated: got %d, want %d", len(m.Tangents), len(m.Positions))
	}

	// Flipping again restores original UVs.
	if _, err := sceneuvtransform.TransformBuiltUVs(b, "", sceneuvtransform.UVTransformOptions{FlipU: true, FlipV: true}); err != nil {
		t.Fatalf("TransformBuiltUVs flip back: %v", err)
	}
	assertUVClose(t, "roundtrip uv[0]", m.UVs[0], 0.1, 0.2)
	assertUVClose(t, "roundtrip uv[2]", m.UVs[2], 0.7, 0.8)
}

func TestUVTransformNormalize(t *testing.T) {
	// Rectangle [2, 6] x [-1, 1] -> aspect ratio 4:2 (2:1).
	b := makeBuiltSingle("quad", makeTestQuadMesh(2, -1, 6, 1))
	if _, err := sceneuvtransform.TransformBuiltUVs(b, "", sceneuvtransform.UVTransformOptions{Normalize: true}); err != nil {
		t.Fatalf("TransformBuiltUVs normalize: %v", err)
	}
	m := b.Drawables[0].Parts[0].Mesh
	// Width 4 maps to [0, 1], height 2 maps to [0.25, 0.75] (centered, aspect preserved).
	assertUVClose(t, "norm uv[0]", m.UVs[0], 0, 0.25)
	assertUVClose(t, "norm uv[2]", m.UVs[2], 1, 0.75)

	// Normalize with margin=32 on 1024px atlas -> pad = 32/1024 = 0.03125.
	bPad := makeBuiltSingle("quad", makeTestQuadMesh(-2, -2, 2, 2))
	if _, err := sceneuvtransform.TransformBuiltUVs(bPad, "", sceneuvtransform.UVTransformOptions{
		Normalize: true,
		Margin:    32,
		Size:      1024,
	}); err != nil {
		t.Fatalf("TransformBuiltUVs normalize with margin: %v", err)
	}
	mp := bPad.Drawables[0].Parts[0].Mesh
	pad := 32.0 / 1024.0
	assertUVClose(t, "norm+margin uv[0]", mp.UVs[0], pad, pad)
	assertUVClose(t, "norm+margin uv[2]", mp.UVs[2], 1-pad, 1-pad)
}

func TestUVUDIMPackAreaBalanced(t *testing.T) {
	// Smart-project a box (6 separate islands) then pack across 4 UDIM tiles.
	makeScene := func() *scenemodel.Built {
		b := makeBuiltSingle("box", makeTestBoxMesh(1, 1, 1))
		if _, err := sceneuvabf.ProjectBuiltUVs(b, "", sceneuvproject.UVProjectOptions{
			Mode:     sceneuvproject.UVProjectSmart,
			PackOpts: sceneuvpack.UVPackOptions{Size: 1024, Margin: 4},
		}); err != nil {
			t.Fatalf("ProjectBuiltUVs: %v", err)
		}
		return b
	}

	b1 := makeScene()
	rep1, err := sceneuvtransform.PackBuiltUDIM(b1, "", sceneuvtransform.UDIMPackOptions{
		Tiles:    4,
		PackOpts: sceneuvpack.UVPackOptions{Size: 1024, Margin: 4},
	})
	if err != nil {
		t.Fatalf("PackBuiltUDIM 4 tiles: %v", err)
	}
	wantTiles := []int{1001, 1002, 1003, 1004}
	if !slices.Equal(rep1.UDIMTiles, wantTiles) {
		t.Errorf("UDIMTiles = %v, want %v", rep1.UDIMTiles, wantTiles)
	}
	if rep1.Charts != 6 || rep1.TexelDensity <= 0 {
		t.Errorf("unexpected UDIM report: %+v", rep1)
	}
	m1 := b1.Drawables[0].Parts[0].Mesh
	if len(m1.Tangents) != len(m1.Positions) {
		t.Errorf("tangents not regenerated: got %d, want %d", len(m1.Tangents), len(m1.Positions))
	}

	// Verify audit detects all 4 UDIM tiles.
	_, stats, err := scenemask.RenderUVLayoutWithOptions(&sceneclothedit1.Scene{Built: b1}, "", sceneuvaudit.UVLayoutOptions{Size: 128, UVSize: 1024})
	if err != nil {
		t.Fatalf("RenderUVLayoutWithOptions: %v", err)
	}
	if !slices.Equal(stats["box"].UDIMTiles, wantTiles) {
		t.Errorf("audit UDIMTiles = %v, want %v", stats["box"].UDIMTiles, wantTiles)
	}

	// Determinism check.
	b2 := makeScene()
	if _, err := sceneuvtransform.PackBuiltUDIM(b2, "", sceneuvtransform.UDIMPackOptions{
		Tiles:    4,
		PackOpts: sceneuvpack.UVPackOptions{Size: 1024, Margin: 4},
	}); err != nil {
		t.Fatalf("PackBuiltUDIM second run: %v", err)
	}
	m2 := b2.Drawables[0].Parts[0].Mesh
	for i := range m1.UVs {
		if m1.UVs[i] != m2.UVs[i] {
			t.Fatalf("UDIM pack not deterministic at vert %d: %v vs %v", i, m1.UVs[i], m2.UVs[i])
		}
	}

	// Multi-row UDIM numbering (> 10 tiles wraps to row 2: 1011, 1012).
	node := scene3d.NewNode("multi")
	parts := make([]scenemodel.Part, 12)
	for i := range 12 {
		parts[i] = scenemodel.Part{Mesh: makeTestQuadMesh(0, 0, 1, 1)}
	}
	b12 := &scenemodel.Built{
		Objects:   map[string]*scene3d.Node{"multi": node},
		Drawables: []*scenemodel.Drawable{{Object: "multi", Node: node, Parts: parts}},
	}
	rep12, err := sceneuvtransform.PackBuiltUDIM(b12, "", sceneuvtransform.UDIMPackOptions{
		Tiles:    12,
		PackOpts: sceneuvpack.UVPackOptions{Size: 512, Margin: 4},
	})
	if err != nil {
		t.Fatalf("PackBuiltUDIM 12 tiles: %v", err)
	}
	want12 := []int{1001, 1002, 1003, 1004, 1005, 1006, 1007, 1008, 1009, 1010, 1011, 1012}
	if !slices.Equal(rep12.UDIMTiles, want12) {
		t.Errorf("12-tile UDIMTiles = %v, want %v", rep12.UDIMTiles, want12)
	}
	_, st12, err := scenemask.RenderUVLayoutWithOptions(&sceneclothedit1.Scene{Built: b12}, "", sceneuvaudit.UVLayoutOptions{Size: 128, UVSize: 512})
	if err != nil {
		t.Fatalf("audit 12 tiles: %v", err)
	}
	if !slices.Equal(st12["multi"].UDIMTiles, want12) {
		t.Errorf("audit 12-tile UDIMTiles = %v, want %v", st12["multi"].UDIMTiles, want12)
	}
}

func TestUVUDIMPackByMaterial(t *testing.T) {
	node := scene3d.NewNode("hero")
	b := &scenemodel.Built{
		Objects: map[string]*scene3d.Node{"hero": node},
		Drawables: []*scenemodel.Drawable{
			{
				Object: "hero",
				Node:   node,
				Parts: []scenemodel.Part{
					{Mesh: makeTestQuadMesh(0, 0, 1, 1), MaterialID: 1, Material: scenemodel.Material{Name: "skin"}},
					{Mesh: makeTestQuadMesh(0, 0, 1, 1), MaterialID: 2, Material: scenemodel.Material{Name: "armor"}},
					{Mesh: makeTestQuadMesh(0, 0, 1, 1), MaterialID: 1, Material: scenemodel.Material{Name: "skin"}},
					{Mesh: makeTestQuadMesh(0, 0, 1, 1), MaterialID: 3, Material: scenemodel.Material{Name: "cloth"}},
				},
			},
		},
	}

	rep, err := sceneuvtransform.PackBuiltUDIM(b, "", sceneuvtransform.UDIMPackOptions{
		ByMaterial: true,
		PackOpts:   sceneuvpack.UVPackOptions{Size: 512, Margin: 4},
	})
	if err != nil {
		t.Fatalf("PackBuiltUDIM by-material: %v", err)
	}
	wantTiles := []int{1001, 1002, 1003}
	if !slices.Equal(rep.UDIMTiles, wantTiles) {
		t.Errorf("by-material UDIMTiles = %v, want %v", rep.UDIMTiles, wantTiles)
	}
	if len(rep.Tiles) != 3 || rep.Tiles[0].Material != "skin" || rep.Tiles[1].Material != "armor" || rep.Tiles[2].Material != "cloth" {
		t.Errorf("unexpected material tiles: %+v", rep.Tiles)
	}

	// Verify each part's UVs lie strictly in its material's UDIM tile.
	wantUOff := []float32{0, 1, 0, 2}
	for pi, p := range b.Drawables[0].Parts {
		for vi, uv := range p.Mesh.UVs {
			if uv.X < wantUOff[pi] || uv.X > wantUOff[pi]+1 || uv.Y < 0 || uv.Y > 1 {
				t.Errorf("part %d vert %d uv=%v outside expected tile u=[%v,%v]", pi, vi, uv, wantUOff[pi], wantUOff[pi]+1)
			}
		}
		if len(p.Mesh.Tangents) != len(p.Mesh.Positions) {
			t.Errorf("part %d tangents not regenerated", pi)
		}
	}

	_, stats, err := scenemask.RenderUVLayoutWithOptions(&sceneclothedit1.Scene{Built: b}, "", sceneuvaudit.UVLayoutOptions{Size: 128, UVSize: 512})
	if err != nil {
		t.Fatalf("audit by-material: %v", err)
	}
	if !slices.Equal(stats["hero"].UDIMTiles, wantTiles) {
		t.Errorf("audit by-material UDIMTiles = %v, want %v", stats["hero"].UDIMTiles, wantTiles)
	}
}
