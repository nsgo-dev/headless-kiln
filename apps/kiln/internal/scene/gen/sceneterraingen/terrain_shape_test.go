package sceneterraingen

import (
	"math"
	"slices"
	"testing"
)

// maxTerrainSlopeDeg returns the steepest 8-neighbour slope of the heightfield in degrees.
func maxTerrainSlopeDeg(hf []float64, resX, resZ int, sizeX, sizeZ, height float64) float64 {
	stepX := sizeX / float64(resX-1)
	stepZ := sizeZ / float64(resZ-1)
	best := 0.0
	for iz := range resZ {
		for ix := range resX {
			for dz := -1; dz <= 1; dz++ {
				for dx := -1; dx <= 1; dx++ {
					jx, jz := ix+dx, iz+dz
					if (dx == 0 && dz == 0) || jx < 0 || jz < 0 || jx >= resX || jz >= resZ {
						continue
					}
					rise := math.Abs(hf[iz*resX+ix]-hf[jz*resX+jx]) * height
					run := math.Hypot(float64(dx)*stepX, float64(dz)*stepZ)
					best = max(best, math.Atan2(rise, run)*180/math.Pi)
				}
			}
		}
	}
	return best
}

func TestTerrainThermalErosionRelaxesSlopesTowardTalus(t *testing.T) {
	base := TerrainOptions{Preset: TerrainPresetMountains, ResX: 48, ResZ: 48, SizeX: 48, SizeZ: 48, Height: 30, Seed: 7}
	plain, err := BuildTerrain(base)
	if err != nil {
		t.Fatal(err)
	}
	opts := base
	opts.ThermalIterations = 200
	opts.TalusAngle = 30
	eroded, err := BuildTerrain(opts)
	if err != nil {
		t.Fatal(err)
	}

	before := maxTerrainSlopeDeg(plain.Heightfield, 48, 48, 48, 48, 30)
	after := maxTerrainSlopeDeg(eroded.Heightfield, 48, 48, 48, 48, 30)
	if before <= 40 {
		t.Fatalf("fixture too gentle: max slope %.1f°", before)
	}
	if after >= before || after > 33 {
		t.Fatalf("thermal erosion did not relax slopes toward 30°: before %.1f°, after %.1f°", before, after)
	}
	if eroded.Stats.ThermalIterations != 200 || eroded.Stats.TalusAngle != 30 {
		t.Fatalf("stats not recorded: %+v", eroded.Stats)
	}

	// Mass is conserved: material only moves between cells.
	sum := func(hf []float64) float64 {
		s := 0.0
		for _, h := range hf {
			s += h
		}
		return s
	}
	if d := math.Abs(sum(plain.Heightfield) - sum(eroded.Heightfield)); d > 1e-6*float64(len(plain.Heightfield)) {
		t.Fatalf("thermal erosion changed total volume by %g", d)
	}

	again, err := BuildTerrain(opts)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(again.Heightfield, eroded.Heightfield) {
		t.Fatal("thermal erosion is not deterministic for the same seed")
	}
}

func TestTerrainFlattenPadsLevelDiscs(t *testing.T) {
	pads, err := ParseTerrainFlattenPads("-10,-8,5; 12,10,4,6")
	if err != nil {
		t.Fatal(err)
	}
	opts := TerrainOptions{Preset: TerrainPresetHills, ResX: 65, ResZ: 65, SizeX: 64, SizeZ: 64, Height: 16, Seed: 3, FlattenPads: pads, FlattenBlend: 4}
	res, err := BuildTerrain(opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Stats.FlattenPads) != 2 || res.Stats.FlattenPads[1].Height != 6 {
		t.Fatalf("unexpected pad stats: %+v", res.Stats.FlattenPads)
	}
	for _, pad := range res.Stats.FlattenPads {
		inside := 0
		for iz := range 65 {
			for ix := range 65 {
				x := (float64(ix)/64 - 0.5) * 64
				z := (float64(iz)/64 - 0.5) * 64
				if math.Hypot(x-pad.X, z-pad.Z) > pad.Radius {
					continue
				}
				inside++
				if got := res.Heightfield[iz*65+ix] * 16; math.Abs(got-pad.Height) > 1e-5 {
					t.Fatalf("pad at (%g,%g): vertex (%g,%g) at %.4f m, want %.4f m", pad.X, pad.Z, x, z, got, pad.Height)
				}
			}
		}
		if inside == 0 {
			t.Fatalf("pad at (%g,%g) covered no vertices", pad.X, pad.Z)
		}
	}
	// The blend ring leaves terrain beyond radius+blend untouched.
	plainOpts := opts
	plainOpts.FlattenPads = nil
	plain, err := BuildTerrain(plainOpts)
	if err != nil {
		t.Fatal(err)
	}
	far := 0*65 + 64 // corner (32, -32) is far from both pads
	if plain.Heightfield[far] != res.Heightfield[far] {
		t.Fatal("flatten changed terrain outside its blend ring")
	}

	if _, err := BuildTerrain(TerrainOptions{FlattenPads: []TerrainFlattenPad{{X: 500, Z: 0, Radius: 2}}}); err == nil {
		t.Fatal("expected an error for a pad outside the terrain")
	}
	if _, err := BuildTerrain(TerrainOptions{FlattenPads: []TerrainFlattenPad{{Radius: 2, Height: 99, HasHeight: true}}}); err == nil {
		t.Fatal("expected an error for a pad above -height")
	}
	if _, err := ParseTerrainFlattenPads("1,2"); err == nil {
		t.Fatal("expected a parse error for a pad without radius")
	}
}
