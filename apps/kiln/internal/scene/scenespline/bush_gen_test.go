package scenespline

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

func TestBushGenAllTypesAndGLBRoundTrip(t *testing.T) {
	cases := []struct {
		kind      string
		wantMats  []string
		wantBerry bool
	}{
		{BushTypeShrub, []string{"stem", "foliage"}, false},
		{BushTypeBerryBush, []string{"stem", "foliage", "berry"}, true},
		{BushTypeFernCluster, []string{"stem", "foliage"}, false},
		{BushTypeIvyWall, []string{"stem", "foliage"}, false},
		{BushTypeHangingVine, []string{"stem", "foliage"}, false},
		{BushTypeDesertCactus, []string{"cactus", "spine"}, false},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			sc, stats, err := BuildBush(BushSpec{
				Type:       tc.kind,
				Season:     BushSeasonSummer,
				Seed:       DefaultBushSeed,
				WindColors: true,
			})
			if err != nil {
				t.Fatalf("BuildBush(%s): %v", tc.kind, err)
			}
			if stats.Type != tc.kind || stats.Season != BushSeasonSummer {
				t.Fatalf("unexpected type/season: %+v", stats)
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 || stats.Stems <= 0 {
				t.Fatalf("expected non-empty geometry and stems: %+v", stats)
			}
			if !stats.HasTangents || !stats.HasWindColors {
				t.Fatalf("expected tangents and wind colors: %+v", stats)
			}
			if tc.wantBerry && stats.Berries <= 0 {
				t.Fatalf("expected berries > 0 for berry-bush, got %d", stats.Berries)
			}
			if !tc.wantBerry && stats.Berries != 0 {
				t.Fatalf("expected 0 berries for %s, got %d", tc.kind, stats.Berries)
			}
			if len(stats.Materials) != len(tc.wantMats) {
				t.Fatalf("materials = %v, want %v", stats.Materials, tc.wantMats)
			}
			for i, want := range tc.wantMats {
				if stats.Materials[i] != want {
					t.Fatalf("materials[%d] = %q, want %q", i, stats.Materials[i], want)
				}
			}

			parts := sc.Built.Drawables[0].Parts
			if len(parts) != len(tc.wantMats) {
				t.Fatalf("parts = %d, want %d", len(parts), len(tc.wantMats))
			}
			for pi, part := range parts {
				nVerts := len(part.Mesh.Positions)
				if len(part.Mesh.Normals) != nVerts || len(part.Mesh.UVs) != nVerts || len(part.Mesh.Tangents) != nVerts {
					t.Fatalf("part %d (%s) missing normals, UVs, or tangents", pi, tc.wantMats[pi])
				}
				if len(part.VertexColors) != nVerts || len(part.Mesh.LinearColors) != nVerts {
					t.Fatalf("part %d (%s) missing COLOR_0 wind/AO colors", pi, tc.wantMats[pi])
				}
				for vi := range nVerts {
					n := part.Mesh.Normals[vi]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("part %d vert %d normal not unit length: %.6f", pi, vi, nLen)
					}
					uv := part.Mesh.UVs[vi]
					if uv.X < -1e-5 || uv.X > 1+1e-5 || uv.Y < -1e-5 || uv.Y > 1+1e-5 {
						t.Fatalf("part %d vert %d UV out of [0,1]^2: %+v", pi, vi, uv)
					}
					c := part.VertexColors[vi]
					if c.X < -1e-5 || c.X > 1+1e-5 || c.Y < -1e-5 || c.Y > 1+1e-5 || c.Z < -1e-5 || c.Z > 1+1e-5 || c.W < -1e-5 || c.W > 1+1e-5 {
						t.Fatalf("part %d vert %d COLOR_0 out of [0,1]: %+v", pi, vi, c)
					}
				}
			}

			// GLB export and round-trip reload.
			glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", tc.kind, err)
			}
			if len(glb) == 0 || report.Materials != len(parts) {
				t.Fatalf("unexpected GLB export: bytes=%d materials=%d (want %d)", len(glb), report.Materials, len(parts))
			}
			glbPath := filepath.Join(dir, tc.kind+".glb")
			if err := os.WriteFile(glbPath, glb, 0o644); err != nil {
				t.Fatalf("write GLB: %v", err)
			}
			reloaded, _, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), tc.kind+".glb", scenecore2.ImportOptions{})
			if err != nil {
				t.Fatalf("reload GLB(%s): %v", tc.kind, err)
			}
			if reloaded == nil || reloaded.Built == nil || len(reloaded.Built.Drawables) == 0 {
				t.Fatalf("reloaded GLB(%s) has no drawables", tc.kind)
			}
			reloadedVerts := 0
			for _, d := range reloaded.Built.Drawables {
				for _, p := range d.Parts {
					reloadedVerts += len(p.Mesh.Positions)
				}
			}
			if reloadedVerts != stats.Vertices {
				t.Fatalf("reloaded vertex count = %d, want %d", reloadedVerts, stats.Vertices)
			}
		})
	}
}

func TestBushGenSeasonsTintFoliage(t *testing.T) {
	seenColors := map[[3]int]string{}
	for _, season := range BushSeasons() {
		sc, stats, err := BuildBush(BushSpec{
			Type:   BushTypeBerryBush,
			Season: season,
			Seed:   17,
		})
		if err != nil {
			t.Fatalf("BuildBush(season=%s): %v", season, err)
		}
		if stats.Season != season {
			t.Fatalf("stats.Season = %q, want %q", stats.Season, season)
		}
		// Part 1 is foliage.
		bc := sc.Built.Drawables[0].Parts[1].Material.BaseColor
		key := [3]int{
			int(math.Round(float64(bc.X) * 1000)),
			int(math.Round(float64(bc.Y) * 1000)),
			int(math.Round(float64(bc.Z) * 1000)),
		}
		if prev, dup := seenColors[key]; dup {
			t.Fatalf("season %q produced identical foliage color to %q: %+v", season, prev, bc)
		}
		seenColors[key] = season
	}
}

func TestBushGenIvyWallPlaneAlignment(t *testing.T) {
	sc, stats, err := BuildBush(BushSpec{
		Type:   BushTypeIvyWall,
		Width:  2.4,
		Height: 2.0,
		Seed:   9,
	})
	if err != nil {
		t.Fatalf("BuildBush(ivy-wall): %v", err)
	}
	if math.Abs(stats.Bounds.Min[1]) > 1e-4 {
		t.Fatalf("ivy-wall minY = %.6f, want 0 (bottom wall origin)", stats.Bounds.Min[1])
	}
	if math.Abs(stats.Bounds.Min[2]) > 1e-4 {
		t.Fatalf("ivy-wall minZ = %.6f, want 0 (flat-backed at wall plane z=0)", stats.Bounds.Min[2])
	}
	cx := 0.5 * (stats.Bounds.Min[0] + stats.Bounds.Max[0])
	if math.Abs(cx) > 1e-4 {
		t.Fatalf("ivy-wall center X = %.6f, want 0", cx)
	}
	for pi, part := range sc.Built.Drawables[0].Parts {
		for vi, p := range part.Mesh.Positions {
			if p.Z < -1e-4 {
				t.Fatalf("ivy-wall part %d vert %d behind wall plane: z=%.6f", pi, vi, p.Z)
			}
		}
	}
	// Foliage canopy normals must face outward (+Z) away from the wall.
	foliage := sc.Built.Drawables[0].Parts[1]
	for vi, n := range foliage.Mesh.Normals {
		if n.Z < 0.5 {
			t.Fatalf("ivy-wall foliage vert %d normal not wall-facing (+Z): %+v", vi, n)
		}
	}
}

func TestBushGenHangingVineTopPivot(t *testing.T) {
	sc, stats, err := BuildBush(BushSpec{
		Type:       BushTypeHangingVine,
		Width:      1.6,
		Height:     2.5,
		Seed:       13,
		WindColors: true,
	})
	if err != nil {
		t.Fatalf("BuildBush(hanging-vine): %v", err)
	}
	if math.Abs(stats.Bounds.Max[1]) > 1e-4 {
		t.Fatalf("hanging-vine maxY = %.6f, want 0 (ceiling-anchored top pivot)", stats.Bounds.Max[1])
	}
	if stats.Bounds.Min[1] > -1.0 {
		t.Fatalf("hanging-vine minY = %.3f, expected significant downward cascade", stats.Bounds.Min[1])
	}
	var hasTopPinned, hasBottomSway bool
	for pi, part := range sc.Built.Drawables[0].Parts {
		for vi, p := range part.Mesh.Positions {
			if p.Y > 1e-4 {
				t.Fatalf("hanging-vine part %d vert %d above ceiling pivot y=0: y=%.6f", pi, vi, p.Y)
			}
			c := part.VertexColors[vi]
			if float64(p.Y) > -0.05 && c.X < 0.08 {
				hasTopPinned = true
			}
			if float64(p.Y) < stats.Bounds.Min[1]*0.75 && c.X > 0.70 {
				hasBottomSway = true
			}
		}
	}
	if !hasTopPinned || !hasBottomSway {
		t.Fatalf("hanging-vine wind sway expected pinned top and swaying bottom: top=%v bottom=%v", hasTopPinned, hasBottomSway)
	}
}

func TestBushGenWindWeightsAndCoreAO(t *testing.T) {
	sc, _, err := BuildBush(BushSpec{
		Type:       BushTypeShrub,
		Width:      1.6,
		Height:     1.2,
		Density:    1.2,
		Seed:       21,
		WindColors: true,
	})
	if err != nil {
		t.Fatalf("BuildBush(shrub): %v", err)
	}

	var hasRootSway, hasTipSway, hasLowFlutter, hasHighFlutter, hasDarkCoreAO, hasBrightOuterAO bool
	phases := map[int]bool{}
	for _, part := range sc.Built.Drawables[0].Parts {
		for _, c := range part.VertexColors {
			if c.X < 0.05 {
				hasRootSway = true
			}
			if c.X > 0.85 {
				hasTipSway = true
			}
			if c.Y < 0.10 {
				hasLowFlutter = true
			}
			if c.Y > 0.90 {
				hasHighFlutter = true
			}
			if c.W < 0.50 {
				hasDarkCoreAO = true
			}
			if c.W > 0.90 {
				hasBrightOuterAO = true
			}
			phases[int(math.Round(float64(c.Z)*1000))] = true
		}
	}
	if !hasRootSway || !hasTipSway || !hasLowFlutter || !hasHighFlutter || !hasDarkCoreAO || !hasBrightOuterAO {
		t.Fatalf("incomplete COLOR_0 wind/AO range: rootSway=%v tipSway=%v lowFlut=%v highFlut=%v coreAO=%v outerAO=%v",
			hasRootSway, hasTipSway, hasLowFlutter, hasHighFlutter, hasDarkCoreAO, hasBrightOuterAO)
	}
	if len(phases) < 8 {
		t.Fatalf("expected varied per-cluster phases in B channel, got %d distinct values", len(phases))
	}
}

func TestBushGenDeterminismAndValidation(t *testing.T) {
	specA := BushSpec{Type: BushTypeDesertCactus, Width: 1.4, Height: 2.4, Density: 1.2, Season: BushSeasonAutumn, Seed: 77}
	sc1, st1, err := BuildBush(specA)
	if err != nil {
		t.Fatalf("BuildBush 1: %v", err)
	}
	sc2, st2, err := BuildBush(specA)
	if err != nil {
		t.Fatalf("BuildBush 2: %v", err)
	}
	for i, part := range sc1.Built.Drawables[0].Parts {
		if st1.HasWindColors || len(part.VertexColors) != 0 || len(part.Mesh.LinearColors) != 0 {
			t.Errorf("part %d has wind colors by default", i)
		}
	}
	if st1.Vertices != st2.Vertices || st1.Triangles != st2.Triangles || st1.Bounds != st2.Bounds {
		t.Fatalf("non-deterministic stats: %+v vs %+v", st1, st2)
	}
	glb1, _, err := sceneexportglb.ExportGLB(sc1.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(sc2.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("expected byte-identical GLB for identical seed")
	}

	specB := specA
	specB.Seed = 88
	scB, _, err := BuildBush(specB)
	if err != nil {
		t.Fatalf("BuildBush B: %v", err)
	}
	glbB, _, err := sceneexportglb.ExportGLB(scB.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB B: %v", err)
	}
	if bytes.Equal(glb1, glbB) {
		t.Fatalf("expected different seeds to produce distinct GLB output")
	}

	badCases := []BushSpec{
		{Type: "palm"},
		{Type: BushTypeShrub, Season: "monsoon"},
		{Type: BushTypeShrub, Width: -1},
		{Type: BushTypeShrub, Height: -0.5},
		{Type: BushTypeShrub, Density: 0.01},
		{Type: BushTypeShrub, Density: 10.0},
	}
	for i, bad := range badCases {
		if _, _, err := BuildBush(bad); err == nil {
			t.Errorf("bad case %d (%+v): expected error, got nil", i, bad)
		}
	}
}
