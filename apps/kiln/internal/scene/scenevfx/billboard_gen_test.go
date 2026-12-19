package scenevfx

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func testBillboardTexture(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func TestBuildBillboardMeshModesAndGLBExport(t *testing.T) {
	cases := []struct {
		mode      string
		wantCards int
		wantVerts int
		wantTris  int
	}{
		{BillboardModeQuad, 1, 4, 2},
		{BillboardModeCross, 2, 8, 4},
		{BillboardModeTri, 3, 12, 6},
		{BillboardModeImpostor, 1, 4, 2},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.mode, func(t *testing.T) {
			albedo := testBillboardTexture(16*tc.wantCards, 16, color.RGBA{80, 180, 60, 255})
			normal := testBillboardTexture(16*tc.wantCards, 16, color.RGBA{128, 128, 255, 255})

			spec := BillboardSpec{
				Mode:       tc.mode,
				Name:       "tree_" + tc.mode,
				Center:     math3d.Vec3{X: 0, Y: 1.5, Z: 0},
				Width:      2.0,
				Height:     3.0,
				Albedo:     albedo,
				AlbedoName: "albedo.png",
				Normal:     normal,
				NormalName: "normal.png",
			}
			sc, stats, err := BuildBillboardMesh(spec)
			if err != nil {
				t.Fatalf("BuildBillboardMesh(%s): %v", tc.mode, err)
			}
			if stats.Cards != tc.wantCards || stats.Vertices != tc.wantVerts || stats.Triangles != tc.wantTris {
				t.Fatalf("stats = %+v, want cards=%d verts=%d tris=%d", stats, tc.wantCards, tc.wantVerts, tc.wantTris)
			}
			if !stats.DoubleSided || stats.AlphaMode != "mask" || math.Abs(stats.AlphaCutoff-0.5) > 1e-6 {
				t.Fatalf("unexpected material stats: %+v", stats)
			}

			part := sc.Built.Drawables[0].Parts[0]
			if len(part.Mesh.Tangents) != tc.wantVerts {
				t.Fatalf("tangents len = %d, want %d", len(part.Mesh.Tangents), tc.wantVerts)
			}
			if part.Material.AlphaMode != render3d.AlphaMask || !part.Material.DoubleSided {
				t.Fatalf("unexpected material flags: alpha=%v doubleSided=%v", part.Material.AlphaMode, part.Material.DoubleSided)
			}
			if part.Material.BaseColorTexture == nil || part.Material.NormalTexture == nil {
				t.Fatal("expected both BaseColorTexture and NormalTexture to be set")
			}

			glb1, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", tc.mode, err)
			}
			if len(glb1) < 100 {
				t.Fatalf("GLB too small: %d bytes", len(glb1))
			}

			// Verify determinism.
			sc2, _, err := BuildBillboardMesh(spec)
			if err != nil {
				t.Fatalf("BuildBillboardMesh 2: %v", err)
			}
			glb2, _, err := sceneexportglb.ExportGLB(sc2.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB 2: %v", err)
			}
			if !bytes.Equal(glb1, glb2) {
				t.Fatalf("non-deterministic GLB output for mode %s", tc.mode)
			}

			// Write and reload to confirm valid glTF 2.0 geometry.
			glbPath := filepath.Join(dir, tc.mode+".glb")
			if err := os.WriteFile(glbPath, glb1, 0o644); err != nil {
				t.Fatalf("write glb: %v", err)
			}
			reloaded, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), tc.mode+".glb", scenecore2.ImportOptions{})
			if err != nil {
				t.Fatalf("reload %s: %v (diags: %v)", glbPath, err, ds)
			}
			var totalTris int
			for _, d := range reloaded.Built.Drawables {
				for _, p := range d.Parts {
					totalTris += len(p.Mesh.Indices) / 3
				}
			}
			if totalTris != tc.wantTris {
				t.Errorf("reloaded GLB triangles = %d, want %d", totalTris, tc.wantTris)
			}
		})
	}
}

func TestBuildBillboardMeshValidation(t *testing.T) {
	if _, _, err := BuildBillboardMesh(BillboardSpec{Mode: "hex", Width: 1, Height: 1}); err == nil {
		t.Error("expected error for unsupported mode")
	}
	if _, _, err := BuildBillboardMesh(BillboardSpec{Mode: BillboardModeQuad, Width: 0, Height: 1}); err == nil {
		t.Error("expected error for zero width")
	}
	if _, _, err := BuildBillboardMesh(BillboardSpec{Mode: BillboardModeQuad, Width: 1, Height: -2}); err == nil {
		t.Error("expected error for negative height")
	}
	if _, _, err := BuildBillboardMesh(BillboardSpec{
		Mode:    BillboardModeCross,
		Width:   1,
		Height:  1,
		UVRects: [][4]float64{{0, 0, 1, 1}},
	}); err == nil {
		t.Error("expected error for mismatched UVRects length")
	}
	if _, _, err := BuildBillboardMesh(BillboardSpec{
		Mode:        BillboardModeQuad,
		Width:       1,
		Height:      1,
		AlphaCutoff: 1.5,
	}); err == nil {
		t.Error("expected error for alpha cutoff > 1")
	}
}
