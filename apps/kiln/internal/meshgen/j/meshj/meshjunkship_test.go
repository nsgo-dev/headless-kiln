package meshj

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshJunkShipAllStylesAndValidity(t *testing.T) {
	wantMaterials := []string{
		"junkship_hull_timber",
		"junkship_deck_plank",
		"junkship_lacquer_trim",
		"junkship_roof_tile",
		"junkship_bamboo",
		"junkship_sail_cloth",
		"junkship_banner_crimson",
		"junkship_rope_cargo",
		"junkship_metal",
		"junkship_lantern_glow",
	}

	styles := []string{mjnksStyleMerchant, mjnksStyleRiver, mjnksStyleWar}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mjnksBuildJunkShip(mjnksOptions{
				Style:  style,
				Width:  mjnksDefaultWidth,
				Depth:  mjnksDefaultDepth,
				Height: mjnksDefaultHeight,
				Sail:   mjnksDefaultSail,
				Lit:    true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mjnksBuildJunkShip(%s) error: %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("style %s: empty geometry verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes != len(wantMaterials) {
				t.Fatalf("style %s: got %d submeshes (%v), want %d (%v)", style, rep.Submeshes, rep.Materials, len(wantMaterials), wantMaterials)
			}
			for i, want := range wantMaterials {
				if rep.Materials[i] != want {
					t.Fatalf("style %s: material[%d] = %q, want %q", style, i, rep.Materials[i], want)
				}
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: not grounded on y=0, minY=%v", style, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] < mjnksDefaultHeight*0.85 {
				t.Fatalf("style %s: maxY=%v smaller than expected height %v", style, rep.BoundsMax[1], mjnksDefaultHeight)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("style %s part %s: mismatched attribute lengths", style, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s: invalid index count %d", style, p.Material.Name, len(p.Mesh.Indices))
					}
					for i, pos := range p.Mesh.Positions {
						if !mjnksIsFinite(float64(pos.X)) || !mjnksIsFinite(float64(pos.Y)) || !mjnksIsFinite(float64(pos.Z)) {
							t.Fatalf("style %s part %s vert %d: non-finite position %v", style, p.Material.Name, i, pos)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s part %s normal %d: non-unit length %v", style, p.Material.Name, i, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if !mjnksIsFinite(float64(uv.X)) || !mjnksIsFinite(float64(uv.Y)) {
							t.Fatalf("style %s part %s uv %d: non-finite uv %v", style, p.Material.Name, i, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("style %s part %s: index %d out of range %d", style, p.Material.Name, idx, nPos)
						}
					}
				}
			}

			// Verify GLB roundtrip validity.
			dir := t.TempDir()
			outPath := filepath.Join(dir, style+".glb")
			if _, err := mjnksWriteGLB(outPath, mjnksOptions{
				Style:  style,
				Width:  mjnksDefaultWidth,
				Depth:  mjnksDefaultDepth,
				Height: mjnksDefaultHeight,
				Sail:   mjnksDefaultSail,
				Lit:    true,
				Seed:   7,
			}); err != nil {
				t.Fatalf("mjnksWriteGLB(%s) error: %v", style, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", style, err)
			}
			if len(g.Materials) != len(wantMaterials) {
				t.Fatalf("style %s: gltf materials=%d, want %d", style, len(g.Materials), len(wantMaterials))
			}
		})
	}
}

func TestMeshJunkShipSailLitAndDimensions(t *testing.T) {
	// -lit=false switches lantern globes from emissive junkship_lantern_glow to junkship_lantern_paper.
	_, repLit, err := mjnksBuildJunkShip(mjnksOptions{
		Style:  mjnksStyleMerchant,
		Width:  4.8,
		Depth:  15.0,
		Height: 12.5,
		Sail:   0.8,
		Lit:    true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("merchant lit=true failed: %v", err)
	}
	_, repUnlit, err := mjnksBuildJunkShip(mjnksOptions{
		Style:  mjnksStyleMerchant,
		Width:  4.8,
		Depth:  15.0,
		Height: 12.5,
		Sail:   0.8,
		Lit:    false,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("merchant lit=false failed: %v", err)
	}
	if repUnlit.Vertices != repLit.Vertices || repUnlit.Triangles != repLit.Triangles {
		t.Fatalf("lit toggle changed mesh topology: lit=(%d,%d) unlit=(%d,%d)",
			repLit.Vertices, repLit.Triangles, repUnlit.Vertices, repUnlit.Triangles)
	}
	hasPaper := false
	for _, m := range repUnlit.Materials {
		if m == "junkship_lantern_glow" {
			t.Fatalf("lit=false should not emit junkship_lantern_glow")
		}
		if m == "junkship_lantern_paper" {
			hasPaper = true
		}
	}
	if !hasPaper {
		t.Fatalf("lit=false expected junkship_lantern_paper, got %v", repUnlit.Materials)
	}

	// -sail modulation: furled (0.0) vs full billow (1.0) changes lateral billow extent.
	_, repFurled, err := mjnksBuildJunkShip(mjnksOptions{
		Style:  mjnksStyleWar,
		Width:  5.0,
		Depth:  16.0,
		Height: 13.0,
		Sail:   0.0,
		Lit:    true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("war sail=0 failed: %v", err)
	}
	_, repFull, err := mjnksBuildJunkShip(mjnksOptions{
		Style:  mjnksStyleWar,
		Width:  5.0,
		Depth:  16.0,
		Height: 13.0,
		Sail:   1.0,
		Lit:    true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("war sail=1 failed: %v", err)
	}
	if math.Abs(repFurled.BoundsMin[1]) > 1e-4 || math.Abs(repFull.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded vessels for sail=0 and sail=1: furledMinY=%v fullMinY=%v", repFurled.BoundsMin[1], repFull.BoundsMin[1])
	}
	// Deployed sail billows laterally and hoists higher than furled sail.
	if repFull.BoundsMax[0] <= repFurled.BoundsMax[0] && repFull.BoundsMax[1] <= repFurled.BoundsMax[1] {
		t.Fatalf("expected sail=1 to expand sail envelope over sail=0: furledMax=%v fullMax=%v", repFurled.BoundsMax, repFull.BoundsMax)
	}

	// Custom dimensions scale vessel bounds proportionally while staying grounded.
	_, repSmall, err := mjnksBuildJunkShip(mjnksOptions{
		Style:  mjnksStyleRiver,
		Width:  3.2,
		Depth:  10.0,
		Height: 8.0,
		Sail:   0.7,
		Lit:    true,
		Seed:   9,
	})
	if err != nil {
		t.Fatalf("small river failed: %v", err)
	}
	_, repLarge, err := mjnksBuildJunkShip(mjnksOptions{
		Style:  mjnksStyleRiver,
		Width:  6.4,
		Depth:  20.0,
		Height: 16.0,
		Sail:   0.7,
		Lit:    true,
		Seed:   9,
	})
	if err != nil {
		t.Fatalf("large river failed: %v", err)
	}
	if repLarge.BoundsMax[1] <= repSmall.BoundsMax[1]*1.8 {
		t.Fatalf("expected taller vessel: small=%v large=%v", repSmall.BoundsMax[1], repLarge.BoundsMax[1])
	}
	smallLen := repSmall.BoundsMax[2] - repSmall.BoundsMin[2]
	largeLen := repLarge.BoundsMax[2] - repLarge.BoundsMin[2]
	if largeLen <= smallLen*1.8 {
		t.Fatalf("expected longer vessel: small=%v large=%v", smallLen, largeLen)
	}
	if math.Abs(repLarge.BoundsMin[1]) > 1e-4 {
		t.Fatalf("large river not grounded on y=0: minY=%v", repLarge.BoundsMin[1])
	}
}

func TestMeshJunkShipDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := mjnksOptions{
		Style:  mjnksStyleMerchant,
		Width:  5.2,
		Depth:  16.5,
		Height: 13.5,
		Sail:   0.85,
		Lit:    true,
		Seed:   42,
	}
	if _, err := mjnksWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mjnksWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := mjnksWriteGLB(outC, optsDiff); err != nil {
		t.Fatalf("write C: %v", err)
	}

	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	dataC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("same seed produced non-identical GLBs")
	}
	if bytes.Equal(dataA, dataC) {
		t.Fatalf("different seeds produced identical GLBs")
	}
}

func TestMeshJunkShipCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outJSON := filepath.Join(dir, "war.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "junkship",
		"-style", "war",
		"-width", "5.4",
		"-depth", "17.0",
		"-height", "14.0",
		"-sail", "0.9",
		"-lit",
		"-seed", "17",
		"-json",
		"-o", outJSON,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh junkship war exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mjnksResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJSON ||
		doc.Style != "war" || !doc.Lit || math.Abs(doc.Sail-0.9) > 1e-6 ||
		doc.Submeshes != 10 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected JSON doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-3 {
		t.Fatalf("expected grounded minY=0, got %v", doc.BoundsMin[1])
	}

	// Plain text run for river style with -lit=false.
	outPlain := filepath.Join(dir, "river.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "junkship",
		"-style", "river",
		"-sail", "0.5",
		"-lit=false",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh junkship river exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) ||
		!strings.Contains(stdout.String(), "style=river") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshJunkShipCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "junkship"},
		{"gen", "mesh", "junkship", "extra.glb", "-o", outPath},
		{"gen", "mesh", "junkship", "-style", "galleon", "-o", outPath},
		{"gen", "mesh", "junkship", "-width", "0", "-o", outPath},
		{"gen", "mesh", "junkship", "-width", "-4", "-o", outPath},
		{"gen", "mesh", "junkship", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "junkship", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "junkship", "-sail", "-0.1", "-o", outPath},
		{"gen", "mesh", "junkship", "-sail", "1.1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
