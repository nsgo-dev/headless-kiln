package scene

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
)

func TestTerrainGenPresetsAndMesh(t *testing.T) {
	hashes := make(map[string]float64, len(terrainPresets))
	for _, preset := range terrainPresets {
		res, err := BuildTerrain(TerrainOptions{
			Preset: preset,
			ResX:   32,
			ResZ:   32,
			SizeX:  64,
			SizeZ:  64,
			Height: 16,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("preset %q: BuildTerrain failed: %v", preset, err)
		}
		if res.Scene == nil || res.Scene.Built == nil {
			t.Fatalf("preset %q: nil built scene", preset)
		}
		if res.Stats.Vertices != 32*32 {
			t.Fatalf("preset %q: got %d verts, want %d", preset, res.Stats.Vertices, 32*32)
		}
		if res.Stats.Triangles != 31*31*2 {
			t.Fatalf("preset %q: got %d tris, want %d", preset, res.Stats.Triangles, 31*31*2)
		}
		if !res.Stats.HasTangents || !res.Stats.HasVertexColors {
			t.Fatalf("preset %q: expected tangents and vertex colors", preset)
		}
		if res.Stats.MaxElevation <= res.Stats.MinElevation+1.0 {
			t.Fatalf("preset %q: flat elevation range [%.3f, %.3f]", preset, res.Stats.MinElevation, res.Stats.MaxElevation)
		}

		part := res.Scene.Built.Drawables[0].Parts[0]
		if len(part.Mesh.Normals) != len(part.Mesh.Positions) {
			t.Fatalf("preset %q: normal count mismatch", preset)
		}
		if len(part.Mesh.UVs) != len(part.Mesh.Positions) {
			t.Fatalf("preset %q: uv count mismatch", preset)
		}
		if len(part.VertexColors) != len(part.Mesh.Positions) {
			t.Fatalf("preset %q: vertex color count mismatch", preset)
		}
		splat := part.Mesh.Custom[TerrainSplatAttribute]
		if splat.Components != 4 || len(splat.Data) != 4*len(part.Mesh.Positions) {
			t.Fatalf("preset %q: %s has %d components and %d values, want 4 per vertex", preset, TerrainSplatAttribute, splat.Components, len(splat.Data))
		}
		for i, n := range part.Mesh.Normals {
			if n.Y <= 0 {
				t.Fatalf("preset %q: vertex %d normal not upward: %v", preset, i, n)
			}
			w := math3d.Vec4{X: splat.Data[4*i], Y: splat.Data[4*i+1], Z: splat.Data[4*i+2], W: splat.Data[4*i+3]}
			sum := w.X + w.Y + w.Z + w.W
			if math.Abs(float64(sum)-1.0) > 1e-4 {
				t.Fatalf("preset %q: vertex %d splat weight sum = %f, want 1.0", preset, i, sum)
			}
			if c := part.VertexColors[i]; c != terrainPreviewColor(w) {
				t.Fatalf("preset %q: vertex %d color = %v, want the preview of weights %v", preset, i, c, w)
			}
		}

		// Ensure island perimeter is near sea level.
		if preset == TerrainPresetIsland {
			if res.Heightfield[0] > 0.05 {
				t.Fatalf("island corner height = %.4f, want near 0", res.Heightfield[0])
			}
		}

		// Record a simple signature to verify presets differ.
		sig := 0.0
		for i, h := range res.Heightfield {
			sig += h * float64((i%17)+1)
		}
		hashes[string(preset)] = sig
	}

	// Verify all presets produce distinct heightfields.
	for i := 0; i < len(terrainPresets); i++ {
		for j := i + 1; j < len(terrainPresets); j++ {
			a, b := string(terrainPresets[i]), string(terrainPresets[j])
			if math.Abs(hashes[a]-hashes[b]) < 1e-3 {
				t.Errorf("presets %q and %q produced nearly identical signatures (%.6f vs %.6f)", a, b, hashes[a], hashes[b])
			}
		}
	}
}

func TestTerrainGenDeterminismAndErosion(t *testing.T) {
	baseOpts := TerrainOptions{
		Preset:        TerrainPresetMountains,
		ResX:          48,
		ResZ:          48,
		SizeX:         64,
		SizeZ:         64,
		Height:        18,
		Seed:          1337,
		ErodeDroplets: 0,
	}
	uneroded, err := BuildTerrain(baseOpts)
	if err != nil {
		t.Fatalf("uneroded BuildTerrain: %v", err)
	}

	erodeOpts := baseOpts
	erodeOpts.ErodeDroplets = 3000
	erodedA, err := BuildTerrain(erodeOpts)
	if err != nil {
		t.Fatalf("erodedA BuildTerrain: %v", err)
	}
	erodedB, err := BuildTerrain(erodeOpts)
	if err != nil {
		t.Fatalf("erodedB BuildTerrain: %v", err)
	}

	// Bit-exact determinism across runs.
	for i := range erodedA.Heightfield {
		if erodedA.Heightfield[i] != erodedB.Heightfield[i] {
			t.Fatalf("non-deterministic heightfield at %d: %v != %v", i, erodedA.Heightfield[i], erodedB.Heightfield[i])
		}
	}
	if !bytes.Equal(erodedA.Splatmap.Pix, erodedB.Splatmap.Pix) {
		t.Fatalf("non-deterministic splatmap pixels")
	}
	if !bytes.Equal(erodedA.HeightImage.Pix, erodedB.HeightImage.Pix) {
		t.Fatalf("non-deterministic heightmap pixels")
	}

	glbA, _, err := ExportGLB(erodedA.Scene.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB A: %v", err)
	}
	glbB, _, err := ExportGLB(erodedB.Scene.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB B: %v", err)
	}
	if !bytes.Equal(glbA, glbB) {
		t.Fatalf("non-deterministic GLB output (%d vs %d bytes)", len(glbA), len(glbB))
	}

	// Erosion must measurably alter the terrain while keeping heights in [0, 1].
	diffSum := 0.0
	for i, h := range erodedA.Heightfield {
		if h < 0 || h > 1 {
			t.Fatalf("eroded height out of [0,1] at %d: %v", i, h)
		}
		diffSum += math.Abs(h - uneroded.Heightfield[i])
	}
	if diffSum < 0.5 {
		t.Fatalf("hydraulic erosion had negligible effect (total |dh| = %.6f)", diffSum)
	}
}

func TestTerrainGenSplatmapAndHeightmapRoundTrip(t *testing.T) {
	res, err := BuildTerrain(TerrainOptions{
		Preset:        TerrainPresetMountains,
		ResX:          64,
		ResZ:          64,
		SizeX:         64,
		SizeZ:         64,
		Height:        24,
		Seed:          7,
		ErodeDroplets: 1000,
	})
	if err != nil {
		t.Fatalf("BuildTerrain: %v", err)
	}

	// Every splatmap pixel must sum to exactly 255, and mountains should hit all 4 biomes.
	b := res.Splatmap.Bounds()
	var sumR, sumG, sumB, sumA int
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := res.Splatmap.NRGBAAt(x, y)
			tot := int(c.R) + int(c.G) + int(c.B) + int(c.A)
			if tot != 255 {
				t.Fatalf("splatmap (%d,%d) sum = %d, want 255 (%+v)", x, y, tot, c)
			}
			sumR += int(c.R)
			sumG += int(c.G)
			sumB += int(c.B)
			sumA += int(c.A)
		}
	}
	if sumR == 0 || sumG == 0 || sumB == 0 || sumA == 0 {
		t.Fatalf("expected all 4 splat channels present on mountains: R=%d G=%d B=%d A=%d", sumR, sumG, sumB, sumA)
	}

	// Round-trip the 16-bit heightmap image back into BuildTerrain.
	roundTrip, err := BuildTerrain(TerrainOptions{
		Heightmap: res.HeightImage,
		ResX:      64,
		ResZ:      64,
		SizeX:     64,
		SizeZ:     64,
		Height:    24,
	})
	if err != nil {
		t.Fatalf("heightmap round-trip BuildTerrain: %v", err)
	}
	if roundTrip.Stats.Preset != "heightmap" {
		t.Fatalf("got preset %q, want heightmap", roundTrip.Stats.Preset)
	}
	maxErr := 0.0
	for i := range res.Heightfield {
		d := math.Abs(res.Heightfield[i] - roundTrip.Heightfield[i])
		if d > maxErr {
			maxErr = d
		}
	}
	if maxErr > 1e-4 {
		t.Fatalf("16-bit heightmap round-trip max error = %.6f, want <= 1e-4", maxErr)
	}

	// Verify 8-bit grayscale heightmap input also works cleanly.
	gray8 := image.NewGray(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			gray8.SetGray(x, y, color.Gray{Y: uint8((x + y) * 8)})
		}
	}
	res8, err := BuildTerrain(TerrainOptions{
		Heightmap: gray8,
		ResX:      16,
		ResZ:      16,
		Height:    10,
	})
	if err != nil {
		t.Fatalf("8-bit heightmap BuildTerrain: %v", err)
	}
	if res8.Heightfield[0] != 0 || res8.Heightfield[len(res8.Heightfield)-1] < 0.9 {
		t.Fatalf("unexpected 8-bit heightmap ramp endpoints: first=%.4f last=%.4f",
			res8.Heightfield[0], res8.Heightfield[len(res8.Heightfield)-1])
	}
}

func TestTerrainGenSkirtAndNonSquare(t *testing.T) {
	resX, resZ := 24, 16
	skirtDepth := 2.5
	res, err := BuildTerrain(TerrainOptions{
		Preset:     TerrainPresetCanyon,
		ResX:       resX,
		ResZ:       resZ,
		SizeX:      48,
		SizeZ:      32,
		Height:     12,
		SkirtDepth: skirtDepth,
		Seed:       99,
	})
	if err != nil {
		t.Fatalf("BuildTerrain with skirt: %v", err)
	}
	wantVerts := resX*resZ + 4*(resX+resZ)
	wantTris := (resX-1)*(resZ-1)*2 + 4*((resX-1)+(resZ-1))
	if res.Stats.Vertices != wantVerts {
		t.Fatalf("got %d verts, want %d", res.Stats.Vertices, wantVerts)
	}
	if res.Stats.Triangles != wantTris {
		t.Fatalf("got %d tris, want %d", res.Stats.Triangles, wantTris)
	}
	if !res.Stats.HasSkirt {
		t.Fatalf("expected HasSkirt=true")
	}

	// Check first skirt strip vertex drop equals skirtDepth.
	part := res.Scene.Built.Drawables[0].Parts[0]
	topCount := resX * resZ
	pTop := part.Mesh.Positions[topCount]
	pBot := part.Mesh.Positions[topCount+1]
	if math.Abs(float64(pTop.Y-pBot.Y)-skirtDepth) > 1e-4 {
		t.Fatalf("skirt drop = %.4f, want %.4f", pTop.Y-pBot.Y, skirtDepth)
	}
	if part.Mesh.Normals[topCount].Z != -1 {
		t.Fatalf("north skirt normal = %v, want (0,0,-1)", part.Mesh.Normals[topCount])
	}
}

func TestTerrainGenValidation(t *testing.T) {
	cases := []struct {
		name string
		opts TerrainOptions
	}{
		{"bad preset", TerrainOptions{Preset: "volcano"}},
		{"res too small", TerrainOptions{ResX: 1, ResZ: 1}},
		{"res too large", TerrainOptions{ResX: 2048, ResZ: 16}},
		{"negative height", TerrainOptions{Height: -5}},
		{"negative skirt", TerrainOptions{SkirtDepth: -1}},
		{"negative erode", TerrainOptions{ErodeDroplets: -10}},
		{"bad octaves", TerrainOptions{Octaves: 99}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := BuildTerrain(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

// TestTerrainGLBKeepsSplatWeightsOutOfColor0 holds that an exported terrain .glb carries its splat weights in TerrainSplatAttribute and a terrain preview colour in COLOR_0, which glTF viewers and kiln render multiply into the base colour.
func TestTerrainGLBKeepsSplatWeightsOutOfColor0(t *testing.T) {
	res, err := BuildTerrain(TerrainOptions{Preset: TerrainPresetMountains, ResX: 16, ResZ: 16, SizeX: 32, SizeZ: 32, Height: 16, Seed: 3})
	if err != nil {
		t.Fatalf("BuildTerrain: %v", err)
	}
	glb, _, err := ExportGLB(res.Scene.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	splat, comps, err := ReadVertexAttributeGLB(glb, TerrainSplatAttribute)
	if err != nil || len(splat) != 1 || comps != 4 {
		t.Fatalf("%s: %d primitives, %d components, err %v; want 1 primitive of VEC4", TerrainSplatAttribute, len(splat), comps, err)
	}
	colors, colorComps, err := ReadVertexAttributeGLB(glb, "COLOR_0")
	if err != nil || len(colors) != 1 || colorComps != 4 || len(colors[0]) != len(splat[0]) {
		t.Fatalf("COLOR_0: %d primitives, %d components, err %v; want 1 primitive of VEC4 matching %s", len(colors), colorComps, err, TerrainSplatAttribute)
	}
	for i := 0; i < len(splat[0]); i += 4 {
		w := math3d.Vec4{X: splat[0][i], Y: splat[0][i+1], Z: splat[0][i+2], W: splat[0][i+3]}
		if sum := w.X + w.Y + w.Z + w.W; math.Abs(float64(sum)-1) > 1e-4 {
			t.Fatalf("vertex %d splat weights %v sum to %f, want 1", i/4, w, sum)
		}
		want := terrainPreviewColor(w)
		got := colors[0][i : i+4]
		if math.Abs(float64(got[0]-want.X)) > 1e-3 || math.Abs(float64(got[1]-want.Y)) > 1e-3 || math.Abs(float64(got[2]-want.Z)) > 1e-3 || got[3] != 1 {
			t.Fatalf("vertex %d COLOR_0 = %v, want preview %v of weights %v", i/4, got, want, w)
		}
	}
}
