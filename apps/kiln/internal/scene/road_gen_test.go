package scene

import (
	"math"
	"testing"
)

func TestRoadParsePointsFlag(t *testing.T) {
	pts2D, err := ParseRoadPointsFlag("-10,-5; 0,2.5; 10,8")
	if err != nil {
		t.Fatalf("ParseRoadPointsFlag 2D: %v", err)
	}
	if len(pts2D) != 3 {
		t.Fatalf("got %d points, want 3", len(pts2D))
	}
	if pts2D[0] != [3]float64{-10, 0, -5} || pts2D[1] != [3]float64{0, 0, 2.5} || pts2D[2] != [3]float64{10, 0, 8} {
		t.Fatalf("unexpected 2D points: %v", pts2D)
	}

	pts3D, err := ParseRoadPointsFlag("0,1,0; 5,2.5,5; 10,1.5,12")
	if err != nil {
		t.Fatalf("ParseRoadPointsFlag 3D: %v", err)
	}
	if len(pts3D) != 3 || pts3D[1] != [3]float64{5, 2.5, 5} {
		t.Fatalf("unexpected 3D points: %v", pts3D)
	}

	for _, bad := range []string{"", "1,2", "1,2,3,4;5,6,7", "a,b;1,2"} {
		if _, err := ParseRoadPointsFlag(bad); err == nil {
			t.Errorf("ParseRoadPointsFlag(%q): expected error", bad)
		}
	}
}

func TestRoadModesAndAttributes(t *testing.T) {
	pts := [][3]float64{
		{0, 0, 0},
		{0, 0, 10},
		{5, 0, 20},
	}

	for _, mode := range []RoadMode{RoadModeRoad, RoadModePath, RoadModeRiver} {
		t.Run(string(mode), func(t *testing.T) {
			res, err := BuildTerrainRoad(RoadOptions{
				Name:     "test_" + string(mode),
				Mode:     mode,
				Points:   pts,
				Width:    4.0,
				Segments: 20,
			})
			if err != nil {
				t.Fatalf("BuildTerrainRoad(%s): %v", mode, err)
			}
			if res.Stats.SamplePoints != 21 {
				t.Fatalf("SamplePoints = %d, want 21", res.Stats.SamplePoints)
			}
			if !res.Stats.HasTangents || !res.Stats.HasVertexColors {
				t.Fatalf("expected tangents and vertex colors, got tangents=%v vcolors=%v", res.Stats.HasTangents, res.Stats.HasVertexColors)
			}
			if res.Stats.Vertices == 0 || res.Stats.Triangles == 0 {
				t.Fatalf("empty mesh: %+v", res.Stats)
			}

			part := res.Scene.Built.Drawables[0].Parts[0]
			m := part.Mesh
			nCols := len(m.Positions) / res.Stats.SamplePoints
			if nCols < 3 {
				t.Fatalf("expected >= 3 cross-section columns, got %d", nCols)
			}

			// Verify UV0: U spans [0, 1] across cross-section, V matches arcLength / width.
			if math.Abs(float64(m.UVs[0].X)) > 1e-5 || math.Abs(float64(m.UVs[nCols-1].X)-1.0) > 1e-5 {
				t.Errorf("U endpoints = (%v, %v), want (0, 1)", m.UVs[0].X, m.UVs[nCols-1].X)
			}
			lastRingStart := (res.Stats.SamplePoints - 1) * nCols
			wantV := res.Stats.ArcLength / 4.0
			gotV := float64(m.UVs[lastRingStart].Y)
			if math.Abs(gotV-wantV) > 1e-3 {
				t.Errorf("end V = %.5f, want %.5f (arcLen=%.5f / width=4.0)", gotV, wantV, res.Stats.ArcLength)
			}

			// Verify COLOR_0: center R=1, A=1; outer edges R=0, A=0, G=1.
			centerIdx := nCols / 2
			cCenter := part.VertexColors[centerIdx]
			if cCenter.X < 0.99 || cCenter.W < 0.99 {
				t.Errorf("center COLOR_0 = %+v, want R~1, A~1", cCenter)
			}
			cLeft := part.VertexColors[0]
			cRight := part.VertexColors[nCols-1]
			if cLeft.X > 0.01 || cLeft.W > 0.01 || cLeft.Y < 0.99 {
				t.Errorf("left edge COLOR_0 = %+v, want R~0, G~1, A~0", cLeft)
			}
			if cRight.X > 0.01 || cRight.W > 0.01 || cRight.Y < 0.99 {
				t.Errorf("right edge COLOR_0 = %+v, want R~0, G~1, A~0", cRight)
			}

			// Verify center vertices have upward-facing normals (+Y).
			for i := range res.Stats.SamplePoints {
				nrm := m.Normals[i*nCols+centerIdx]
				if nrm.Y <= 0.5 {
					t.Fatalf("sample %d center normal Y = %v, want > 0.5", i, nrm.Y)
				}
			}

			// Determinism check: identical inputs produce bit-exact positions and UVs.
			res2, err := BuildTerrainRoad(RoadOptions{
				Name:     "test_" + string(mode),
				Mode:     mode,
				Points:   pts,
				Width:    4.0,
				Segments: 20,
			})
			if err != nil {
				t.Fatalf("second BuildTerrainRoad(%s): %v", mode, err)
			}
			m2 := res2.Scene.Built.Drawables[0].Parts[0].Mesh
			for i := range m.Positions {
				if m.Positions[i] != m2.Positions[i] || m.UVs[i] != m2.UVs[i] {
					t.Fatalf("non-deterministic vertex %d", i)
				}
			}
		})
	}
}

func TestRoadConformsToTerrainAndSmoothsGrade(t *testing.T) {
	terr, err := BuildTerrain(TerrainOptions{
		Preset: TerrainPresetHills,
		ResX:   48,
		ResZ:   48,
		SizeX:  40,
		SizeZ:  40,
		Height: 8,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("BuildTerrain: %v", err)
	}

	pts := [][3]float64{
		{-15, 0, -12},
		{-4, 0, -2},
		{6, 0, 5},
		{15, 0, 13},
	}

	rawSmooth := 0
	rawRes, err := BuildTerrainRoad(RoadOptions{
		Mode:        RoadModeRoad,
		Points:      pts,
		Terrain:     terr.Scene,
		Width:       3.5,
		SmoothGrade: &rawSmooth,
	})
	if err != nil {
		t.Fatalf("BuildTerrainRoad(smooth=0): %v", err)
	}
	if !rawRes.Stats.ConformedToTerrain {
		t.Fatalf("expected ConformedToTerrain=true")
	}
	if rawRes.Stats.TerrainHits != rawRes.Stats.SamplePoints {
		t.Fatalf("TerrainHits = %d, want all %d samples to hit terrain", rawRes.Stats.TerrainHits, rawRes.Stats.SamplePoints)
	}

	hiSmooth := 12
	smoothRes, err := BuildTerrainRoad(RoadOptions{
		Mode:        RoadModeRoad,
		Points:      pts,
		Terrain:     terr.Scene,
		Width:       3.5,
		SmoothGrade: &hiSmooth,
	})
	if err != nil {
		t.Fatalf("BuildTerrainRoad(smooth=12): %v", err)
	}
	if smoothRes.Stats.MaxGradePct >= rawRes.Stats.MaxGradePct {
		t.Errorf("expected smoothing to reduce max grade: smooth=%.3f%% vs raw=%.3f%%",
			smoothRes.Stats.MaxGradePct, rawRes.Stats.MaxGradePct)
	}
}

func TestRoadCarveTerrainCorridorAndIncludeTerrain(t *testing.T) {
	terr, err := BuildTerrain(TerrainOptions{
		Preset: TerrainPresetHills,
		ResX:   64,
		ResZ:   64,
		SizeX:  40,
		SizeZ:  40,
		Height: 8,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("BuildTerrain: %v", err)
	}

	pts := [][3]float64{
		{-14, 0, 0},
		{0, 0, 0},
		{14, 0, 0},
	}
	blend := 3.0
	res, err := BuildTerrainRoad(RoadOptions{
		Name:           "highway",
		Mode:           RoadModeRoad,
		Points:         pts,
		Terrain:        terr.Scene,
		Width:          4.0,
		BlendWidth:     &blend,
		CarveTerrain:   true,
		IncludeTerrain: true,
	})
	if err != nil {
		t.Fatalf("BuildTerrainRoad carve: %v", err)
	}
	if !res.Stats.CarvedTerrain || res.Stats.CarvedVertices == 0 {
		t.Fatalf("expected carved terrain vertices > 0, got %+v", res.Stats)
	}
	if !res.Stats.IncludedTerrainInScene || len(res.Scene.Built.Drawables) != 2 {
		t.Fatalf("expected 2 drawables (terrain + road) in combined scene, got %d", len(res.Scene.Built.Drawables))
	}

	origMesh := terr.Scene.Built.Drawables[0].Parts[0].Mesh
	carvedMesh := res.CarvedTerrain.Built.Drawables[0].Parts[0].Mesh

	// Verify vertices well outside corridor (|z| > width/2 + blendWidth + 1 = 6m) are completely unchanged.
	farChecked := 0
	for i, op := range origMesh.Positions {
		cp := carvedMesh.Positions[i]
		if math.Abs(float64(op.Z)) > 6.5 {
			farChecked++
			if math.Abs(float64(cp.Y-op.Y)) > 1e-6 {
				t.Fatalf("far vertex %d at z=%.2f changed Y from %.4f to %.4f", i, op.Z, op.Y, cp.Y)
			}
		}
		// All carved terrain normals must be valid unit vectors.
		n := carvedMesh.Normals[i]
		nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
		if math.Abs(nLen-1.0) > 1e-3 {
			t.Fatalf("carved terrain normal %d not unit length: %.5f", i, nLen)
		}
	}
	if farChecked == 0 {
		t.Fatalf("expected far vertices to be checked")
	}

	// Verify GLB export succeeds for both combined scene and standalone carved terrain.
	if glb, _, err := ExportGLB(res.Scene.Built, nil); err != nil || len(glb) == 0 {
		t.Fatalf("ExportGLB combined: err=%v len=%d", err, len(glb))
	}
	if glb, _, err := ExportGLB(res.CarvedTerrain.Built, nil); err != nil || len(glb) == 0 {
		t.Fatalf("ExportGLB carved terrain: err=%v len=%d", err, len(glb))
	}
}

func TestRoadRiverCarveDepth(t *testing.T) {
	terr, err := BuildTerrain(TerrainOptions{
		Preset: TerrainPresetHills,
		ResX:   48,
		ResZ:   48,
		SizeX:  32,
		SizeZ:  32,
		Height: 4,
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("BuildTerrain: %v", err)
	}

	depth := 1.2
	lift := 0.03
	res, err := BuildTerrainRoad(RoadOptions{
		Mode:         RoadModeRiver,
		Points:       [][3]float64{{-10, 0, 0}, {0, 0, 0}, {10, 0, 0}},
		Terrain:      terr.Scene,
		Width:        3.0,
		Lift:         &lift,
		CarveTerrain: true,
		CarveDepth:   &depth,
	})
	if err != nil {
		t.Fatalf("BuildTerrainRoad river: %v", err)
	}
	if res.Stats.CarveDepth != 1.2 {
		t.Fatalf("CarveDepth = %v, want 1.2", res.Stats.CarveDepth)
	}

	// Check a carved terrain vertex near the center (0, 0) is lower than the river surface by ~depth + lift.
	carvedMesh := res.CarvedTerrain.Built.Drawables[0].Parts[0].Mesh
	roadMesh := res.Scene.Built.Drawables[0].Parts[0].Mesh

	bestVertY := 0.0
	bestD := math.Inf(1)
	for _, p := range carvedMesh.Positions {
		d := math.Hypot(float64(p.X), float64(p.Z))
		if d < bestD {
			bestD = d
			bestVertY = float64(p.Y)
		}
	}
	bestWaterY := 0.0
	bestWD := math.Inf(1)
	for _, p := range roadMesh.Positions {
		d := math.Hypot(float64(p.X), float64(p.Z))
		if d < bestWD {
			bestWD = d
			bestWaterY = float64(p.Y)
		}
	}
	diff := bestWaterY - bestVertY
	if diff < 0.9 || diff > 1.5 {
		t.Errorf("river water-to-bed depth at center = %.3f m (water=%.3f, bed=%.3f), want ~%.2f m",
			diff, bestWaterY, bestVertY, depth+lift)
	}
}

func TestRoadClosedLoop(t *testing.T) {
	pts := [][3]float64{
		{-8, 0, -8},
		{8, 0, -8},
		{8, 0, 8},
		{-8, 0, 8},
	}
	res, err := BuildTerrainRoad(RoadOptions{
		Mode:     RoadModeRoad,
		Points:   pts,
		Closed:   true,
		Segments: 40,
		Width:    3.0,
	})
	if err != nil {
		t.Fatalf("BuildTerrainRoad closed: %v", err)
	}
	m := res.Scene.Built.Drawables[0].Parts[0].Mesh
	nCols := len(m.Positions) / res.Stats.SamplePoints
	lastRing := (res.Stats.SamplePoints - 1) * nCols
	for j := range nCols {
		p0 := m.Positions[j]
		p1 := m.Positions[lastRing+j]
		d := p1.Sub(p0).Len()
		if d > 1e-4 {
			t.Errorf("closed seam col %d gap = %v", j, d)
		}
	}
}
