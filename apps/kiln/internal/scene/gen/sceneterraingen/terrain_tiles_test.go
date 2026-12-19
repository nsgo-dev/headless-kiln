package sceneterraingen

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestTerrainTilesBoundaryContinuity(t *testing.T) {
	res, err := BuildTerrainTiles(TerrainTileOptions{
		Preset:       TerrainPresetMountains,
		TilesX:       3,
		TilesZ:       2,
		TileRes:      16,
		LODs:         3,
		SizeX:        96,
		SizeZ:        64,
		Height:       18,
		Seed:         42,
		Roughness:    0.6,
		RoughnessSet: true,
		SkirtDepth:   1.5,
	})
	if err != nil {
		t.Fatalf("BuildTerrainTiles: %v", err)
	}
	if len(res.Tiles) != 6 {
		t.Fatalf("got %d tiles, want 6", len(res.Tiles))
	}

	tileAt := func(tx, tz int) TerrainTile {
		return res.Tiles[tz*3+tx]
	}

	for level := range 3 {
		for tz := range 2 {
			for tx := range 3 {
				tile := tileAt(tx, tz)
				mesh := tile.LODs[level].Scene.Built.Drawables[0].Parts[0].Mesh
				sideVerts := tile.LODs[level].Info.Resolution + 1

				if len(mesh.UVs) != len(mesh.Positions) || len(mesh.UV2s) != len(mesh.Positions) {
					t.Fatalf("tile (%d,%d) LOD%d missing UVs/UV2s", tx, tz, level)
				}
				if len(mesh.Tangents) != len(mesh.Positions) {
					t.Fatalf("tile (%d,%d) LOD%d missing tangents", tx, tz, level)
				}

				// Check East-West shared edge with tile (tx+1, tz).
				if tx+1 < 3 {
					eastTile := tileAt(tx+1, tz)
					eastMesh := eastTile.LODs[level].Scene.Built.Drawables[0].Parts[0].Mesh
					for iz := range sideVerts {
						idxA := iz*sideVerts + (sideVerts - 1)
						idxB := iz * sideVerts
						if mesh.Positions[idxA] != eastMesh.Positions[idxB] {
							t.Fatalf("LOD%d E-W pos mismatch (%d,%d)->(%d,%d) row %d: %v vs %v",
								level, tx, tz, tx+1, tz, iz, mesh.Positions[idxA], eastMesh.Positions[idxB])
						}
						if mesh.Normals[idxA] != eastMesh.Normals[idxB] {
							t.Fatalf("LOD%d E-W normal mismatch (%d,%d)->(%d,%d) row %d: %v vs %v",
								level, tx, tz, tx+1, tz, iz, mesh.Normals[idxA], eastMesh.Normals[idxB])
						}
						if mesh.UV2s[idxA] != eastMesh.UV2s[idxB] {
							t.Fatalf("LOD%d E-W world UV mismatch (%d,%d)->(%d,%d) row %d: %v vs %v",
								level, tx, tz, tx+1, tz, iz, mesh.UV2s[idxA], eastMesh.UV2s[idxB])
						}
						if mesh.LinearColors[idxA] != eastMesh.LinearColors[idxB] {
							t.Fatalf("LOD%d E-W vertex color mismatch (%d,%d)->(%d,%d) row %d",
								level, tx, tz, tx+1, tz, iz)
						}
						if math.Abs(float64(mesh.UVs[idxA].X-1.0)) > 1e-6 || math.Abs(float64(eastMesh.UVs[idxB].X)) > 1e-6 {
							t.Fatalf("LOD%d E-W local U mismatch: %v vs %v", level, mesh.UVs[idxA], eastMesh.UVs[idxB])
						}
					}
				}

				// Check North-South shared edge with tile (tx, tz+1).
				if tz+1 < 2 {
					southTile := tileAt(tx, tz+1)
					southMesh := southTile.LODs[level].Scene.Built.Drawables[0].Parts[0].Mesh
					for ix := range sideVerts {
						idxA := (sideVerts-1)*sideVerts + ix
						idxB := ix
						if mesh.Positions[idxA] != southMesh.Positions[idxB] {
							t.Fatalf("LOD%d N-S pos mismatch (%d,%d)->(%d,%d) col %d: %v vs %v",
								level, tx, tz, tx, tz+1, ix, mesh.Positions[idxA], southMesh.Positions[idxB])
						}
						if mesh.Normals[idxA] != southMesh.Normals[idxB] {
							t.Fatalf("LOD%d N-S normal mismatch (%d,%d)->(%d,%d) col %d: %v vs %v",
								level, tx, tz, tx, tz+1, ix, mesh.Normals[idxA], southMesh.Normals[idxB])
						}
						if mesh.UV2s[idxA] != southMesh.UV2s[idxB] {
							t.Fatalf("LOD%d N-S world UV mismatch (%d,%d)->(%d,%d) col %d: %v vs %v",
								level, tx, tz, tx, tz+1, ix, mesh.UV2s[idxA], southMesh.UV2s[idxB])
						}
						if math.Abs(float64(mesh.UVs[idxA].Y-1.0)) > 1e-6 || math.Abs(float64(southMesh.UVs[idxB].Y)) > 1e-6 {
							t.Fatalf("LOD%d N-S local V mismatch: %v vs %v", level, mesh.UVs[idxA], southMesh.UVs[idxB])
						}
					}
				}
			}
		}
	}
}

func TestTerrainTilesSkirtDepth(t *testing.T) {
	const skirtDepth = 2.25
	withSkirt, err := BuildTerrainTiles(TerrainTileOptions{
		TilesX:     2,
		TilesZ:     2,
		TileRes:    8,
		LODs:       2,
		SizeX:      64,
		Height:     12,
		Seed:       7,
		SkirtDepth: skirtDepth,
	})
	if err != nil {
		t.Fatalf("BuildTerrainTiles with skirt: %v", err)
	}
	noSkirt, err := BuildTerrainTiles(TerrainTileOptions{
		TilesX:     2,
		TilesZ:     2,
		TileRes:    8,
		LODs:       2,
		SizeX:      64,
		Height:     12,
		Seed:       7,
		SkirtDepth: 0,
	})
	if err != nil {
		t.Fatalf("BuildTerrainTiles without skirt: %v", err)
	}

	for ti := range withSkirt.Tiles {
		for li := range withSkirt.Tiles[ti].LODs {
			lodCells := withSkirt.Tiles[ti].LODs[li].Info.Resolution
			sideVerts := lodCells + 1
			mSkirt := withSkirt.Tiles[ti].LODs[li].Scene.Built.Drawables[0].Parts[0].Mesh
			mFlat := noSkirt.Tiles[ti].LODs[li].Scene.Built.Drawables[0].Parts[0].Mesh

			wantVerts := len(mFlat.Positions) + 8*sideVerts
			if len(mSkirt.Positions) != wantVerts {
				t.Fatalf("tile %d LOD%d verts = %d, want %d", ti, li, len(mSkirt.Positions), wantVerts)
			}
			wantTris := len(mFlat.Indices)/3 + 8*lodCells
			if len(mSkirt.Indices)/3 != wantTris {
				t.Fatalf("tile %d LOD%d tris = %d, want %d", ti, li, len(mSkirt.Indices)/3, wantTris)
			}

			// Verify every skirt bottom vertex is exactly skirtDepth below its paired top vertex.
			topCount := sideVerts * sideVerts
			for v := topCount; v < len(mSkirt.Positions); v += 2 {
				pTop := mSkirt.Positions[v]
				pBot := mSkirt.Positions[v+1]
				if pTop.X != pBot.X || pTop.Z != pBot.Z {
					t.Fatalf("skirt vertex pair %d XZ mismatch: %v vs %v", v, pTop, pBot)
				}
				drop := float64(pTop.Y - pBot.Y)
				if math.Abs(drop-skirtDepth) > 1e-4 {
					t.Fatalf("skirt vertex pair %d drop = %f, want %f", v, drop, skirtDepth)
				}
			}
		}

		// Tile world AABB min Y must equal the minimum of the surface and skirt bottom vertices.
		info := withSkirt.Tiles[ti].Info
		m0 := withSkirt.Tiles[ti].LODs[0].Scene.Built.Drawables[0].Parts[0].Mesh
		wantMinY := math.Inf(1)
		for _, p := range m0.Positions {
			if float64(p.Y) < wantMinY {
				wantMinY = float64(p.Y)
			}
		}
		if math.Abs(info.Bounds.Min[1]-wantMinY) > 1e-4 {
			t.Fatalf("tile %s bounds.Min.Y = %f, want %f", info.ID, info.Bounds.Min[1], wantMinY)
		}
		if info.Bounds.Min[1] > info.MinElevation+1e-4 {
			t.Fatalf("tile %s bounds.Min.Y (%f) > MinElevation (%f)", info.ID, info.Bounds.Min[1], info.MinElevation)
		}
	}
}

func TestTerrainTilesMultiLODReduction(t *testing.T) {
	res, err := BuildTerrainTiles(TerrainTileOptions{
		TilesX:     2,
		TilesZ:     2,
		TileRes:    32,
		LODs:       4,
		SizeX:      128,
		Height:     24,
		Seed:       99,
		SkirtDepth: 1.5,
	})
	if err != nil {
		t.Fatalf("BuildTerrainTiles: %v", err)
	}
	if res.Manifest.LODCount != 4 {
		t.Fatalf("LODCount = %d, want 4", res.Manifest.LODCount)
	}
	wantRes := []int{32, 16, 8, 4}
	for _, tile := range res.Manifest.Tiles {
		if len(tile.LODs) != 4 {
			t.Fatalf("tile %s has %d LODs, want 4", tile.ID, len(tile.LODs))
		}
		if tile.LODs[0].ScreenSize != 1.0 || tile.LODs[0].MaxError != 0 {
			t.Fatalf("tile %s LOD0 screenSize=%v maxError=%v, want 1.0 and 0",
				tile.ID, tile.LODs[0].ScreenSize, tile.LODs[0].MaxError)
		}
		for i, lod := range tile.LODs {
			if lod.Resolution != wantRes[i] {
				t.Fatalf("tile %s LOD%d res = %d, want %d", tile.ID, i, lod.Resolution, wantRes[i])
			}
			if i > 0 {
				prev := tile.LODs[i-1]
				if lod.Triangles >= prev.Triangles {
					t.Fatalf("tile %s LOD%d tris (%d) not < LOD%d (%d)", tile.ID, i, lod.Triangles, i-1, prev.Triangles)
				}
				if lod.ScreenSize <= 0 || lod.ScreenSize >= prev.ScreenSize {
					t.Fatalf("tile %s LOD%d screenSize (%g) not strictly in (0, %g)", tile.ID, i, lod.ScreenSize, prev.ScreenSize)
				}
			}
		}
	}
}

func TestTerrainTilesHeightmapAndManifest(t *testing.T) {
	// Create a smooth nonlinear 16-bit heightmap so cross-tile normals are non-trivial.
	const w, h = 65, 65
	hm := image.NewGray16(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			u := float64(x) / float64(w-1)
			v := float64(y) / float64(h-1)
			val := 0.5 + 0.35*math.Sin(u*math.Pi*2.0)*math.Cos(v*math.Pi*1.5) + 0.15*u
			hm.SetGray16(x, y, color.Gray16{Y: uint16(scenesculpt.ClampF64(val, 0, 1) * 65535.0)})
		}
	}

	res, err := BuildTerrainTiles(TerrainTileOptions{
		Heightmap:     hm,
		HeightmapPath: "synthetic.png",
		TilesX:        2,
		TilesZ:        2,
		TileRes:       16,
		LODs:          2,
		SizeX:         100,
		SizeZ:         80,
		Height:        20,
		SkirtDepth:    1.5,
	})
	if err != nil {
		t.Fatalf("BuildTerrainTiles heightmap: %v", err)
	}

	m := res.Manifest
	if m.Source != "heightmap" || m.Heightmap != "synthetic.png" {
		t.Fatalf("unexpected source=%q heightmap=%q", m.Source, m.Heightmap)
	}
	if m.NX != 2 || m.NZ != 2 || m.TileCount != 4 {
		t.Fatalf("unexpected grid %dx%d count=%d", m.NX, m.NZ, m.TileCount)
	}
	if m.TileSize != [2]float64{50, 40} {
		t.Fatalf("TileSize = %v, want [50 40]", m.TileSize)
	}

	// Verify cardinal neighbors for all 4 tiles.
	byID := map[string]TerrainTileInfo{}
	for _, ti := range m.Tiles {
		byID[ti.ID] = ti
		if ti.BoundingSphere.Radius <= 0 {
			t.Fatalf("tile %s bounding sphere radius = %v, want > 0", ti.ID, ti.BoundingSphere.Radius)
		}
		if ti.Bounds == nil {
			t.Fatalf("tile %s bounds is nil", ti.ID)
		}
	}
	if nb := byID["tile_0_0"].Neighbors; nb.North != "" || nb.West != "" || nb.East != "tile_1_0" || nb.South != "tile_0_1" {
		t.Fatalf("tile_0_0 neighbors = %+v", nb)
	}
	if nb := byID["tile_1_1"].Neighbors; nb.North != "tile_1_0" || nb.West != "tile_0_1" || nb.East != "" || nb.South != "" {
		t.Fatalf("tile_1_1 neighbors = %+v", nb)
	}

	// Verify cross-tile normal equality on heightmap-driven tiles at LOD0.
	m00 := res.Tiles[0].LODs[0].Scene.Built.Drawables[0].Parts[0].Mesh
	m10 := res.Tiles[1].LODs[0].Scene.Built.Drawables[0].Parts[0].Mesh
	const side = 17
	for iz := range side {
		pA, pB := m00.Positions[iz*side+side-1], m10.Positions[iz*side]
		nA, nB := m00.Normals[iz*side+side-1], m10.Normals[iz*side]
		if pA != pB || nA != nB {
			t.Fatalf("heightmap seam mismatch row %d: pos %v vs %v, norm %v vs %v", iz, pA, pB, nA, nB)
		}
		// Ensure normal is unit-length.
		if math.Abs(float64(nA.Len()-1)) > 1e-4 {
			t.Fatalf("non-unit normal %v", nA)
		}
	}
}

func TestTerrainTilesDeterminismAndRoughness(t *testing.T) {
	opts := TerrainTileOptions{
		TilesX:       2,
		TilesZ:       2,
		TileRes:      16,
		LODs:         2,
		SizeX:        64,
		Height:       16,
		Seed:         1234,
		Roughness:    0.5,
		RoughnessSet: true,
		SkirtDepth:   1.5,
	}
	a, err := BuildTerrainTiles(opts)
	if err != nil {
		t.Fatalf("first BuildTerrainTiles: %v", err)
	}
	b, err := BuildTerrainTiles(opts)
	if err != nil {
		t.Fatalf("second BuildTerrainTiles: %v", err)
	}

	glbA, _, err := sceneexportglb.ExportGLB(a.Tiles[0].LODs[0].Scene.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB A: %v", err)
	}
	glbB, _, err := sceneexportglb.ExportGLB(b.Tiles[0].LODs[0].Scene.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB B: %v", err)
	}
	if !bytes.Equal(glbA, glbB) {
		t.Fatalf("non-deterministic GLB output: %d vs %d bytes", len(glbA), len(glbB))
	}

	// Changing roughness must change the generated terrain mesh.
	roughOpts := opts
	roughOpts.Roughness = 0.95
	c, err := BuildTerrainTiles(roughOpts)
	if err != nil {
		t.Fatalf("rough BuildTerrainTiles: %v", err)
	}
	posA := a.Tiles[0].LODs[0].Scene.Built.Drawables[0].Parts[0].Mesh.Positions
	posC := c.Tiles[0].LODs[0].Scene.Built.Drawables[0].Parts[0].Mesh.Positions
	diff := float32(0)
	for i := range posA {
		d := float32(math.Abs(float64(posA[i].Y - posC[i].Y)))
		if d > diff {
			diff = d
		}
	}
	if diff < 1e-3 {
		t.Fatalf("changing roughness had no effect on elevation (max diff = %v)", diff)
	}
	_ = math3d.Vec3{}
}

func TestTerrainTilesValidation(t *testing.T) {
	cases := []struct {
		name string
		opts TerrainTileOptions
	}{
		{"tiles too large", TerrainTileOptions{TilesX: MaxTerrainTileCount + 1}},
		{"tile-res too small", TerrainTileOptions{TileRes: 1}},
		{"lods too large", TerrainTileOptions{LODs: MaxTerrainTileLODs + 1}},
		{"negative size", TerrainTileOptions{SizeX: -10}},
		{"negative height", TerrainTileOptions{Height: -5}},
		{"roughness out of range", TerrainTileOptions{Roughness: 1.5, RoughnessSet: true}},
		{"negative skirt", TerrainTileOptions{SkirtDepth: -1}},
		{"unknown preset", TerrainTileOptions{Preset: "volcano"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := BuildTerrainTiles(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
