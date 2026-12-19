package sceneterraingen

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"testing"
)

// valleyHeightmap returns a res x res V valley running along z down the middle column: a flat floor, walls that steepen toward the ridges, and a tilt so water drains toward z = res-1.
func valleyHeightmap(resX, resZ int) *image.Gray16 {
	img := image.NewGray16(image.Rect(0, 0, resX, resZ))
	for iz := range resZ {
		v := float64(iz) / float64(resZ-1)
		for ix := range resX {
			d := math.Abs(float64(ix)/float64(resX-1) - 0.5)
			wall := 0.0
			if d > 0.08 {
				wall = 0.8 * math.Pow((d-0.08)/0.42, 1.6)
			}
			h := 0.05 + wall + 0.12*(1-v)
			img.SetGray16(ix, iz, color.Gray16{Y: uint16(math.Round(min(h, 1) * 65535))})
		}
	}
	return img
}

func valleyTerrainOptions(resX, resZ int) TerrainOptions {
	return TerrainOptions{
		Heightmap: valleyHeightmap(resX, resZ), ResX: resX, ResZ: resZ, SizeX: 64, SizeZ: 64, Height: 24, Seed: 3,
		ErodeDroplets: 30000, ThermalIterations: 30, TalusAngle: 30, ErosionMaps: true,
	}
}

// columnMean averages a map over the columns that keep returns true for.
func columnMean(img *image.Gray16, keep func(ix int) bool) float64 {
	b := img.Bounds()
	sum, n := 0.0, 0
	for iz := range b.Dy() {
		for ix := range b.Dx() {
			if keep(ix) {
				sum += float64(img.Gray16At(ix, iz).Y) / 65535
				n++
			}
		}
	}
	return sum / float64(n)
}

func TestTerrainErosionMapsFollowTheValley(t *testing.T) {
	const resX, resZ = 64, 48 // not square, so a transposed map would not line up
	opts := valleyTerrainOptions(resX, resZ)
	res, err := BuildTerrain(opts)
	if err != nil {
		t.Fatal(err)
	}
	m := res.ErosionMaps
	if m == nil {
		t.Fatal("ErosionMaps not set")
	}
	for _, name := range terrainErosionMaps {
		mi := m.Map(name)
		if mi.Image.Bounds() != res.HeightImage.Bounds() {
			t.Fatalf("%s bounds %v, heightmap %v", name, mi.Image.Bounds(), res.HeightImage.Bounds())
		}
		if mi.Stats.Name != string(name) || mi.Stats.Max <= 0 || mi.Stats.Mean <= 0 || mi.Stats.Coverage <= 0 {
			t.Fatalf("%s stats %+v", name, mi.Stats)
		}
	}
	if m.Flow.Stats.Normalization != "log" || m.Wear.Stats.Normalization != "linear" {
		t.Fatalf("normalization flow=%q wear=%q", m.Flow.Stats.Normalization, m.Wear.Stats.Normalization)
	}

	dist := func(ix int) float64 { return math.Abs(float64(ix)/float64(resX-1) - 0.5) }
	thalweg := func(ix int) bool { return dist(ix) < 0.04 }
	ridge := func(ix int) bool { return dist(ix) > 0.44 }
	upperSlope := func(ix int) bool { return dist(ix) > 0.3 && dist(ix) < 0.46 }
	floor := func(ix int) bool { return dist(ix) < 0.14 }

	t.Logf("flow thalweg %.4f ridge %.4f; wear upper %.4f; deposition floor %.4f ridge %.4f",
		columnMean(m.Flow.Image, thalweg), columnMean(m.Flow.Image, ridge), columnMean(m.Wear.Image, upperSlope),
		columnMean(m.Deposition.Image, floor), columnMean(m.Deposition.Image, ridge))
	if fv, fr := columnMean(m.Flow.Image, thalweg), columnMean(m.Flow.Image, ridge); fv <= 1.5*fr {
		t.Fatalf("flow along the thalweg %.4f is not well above the ridges %.4f", fv, fr)
	}
	if w := columnMean(m.Wear.Image, upperSlope); w <= 0 {
		t.Fatalf("no wear on the steep upper slopes")
	}
	if d, dr := columnMean(m.Deposition.Image, floor), columnMean(m.Deposition.Image, ridge); d <= 0 || d <= dr {
		t.Fatalf("deposition on the floor %.4f, on the ridges %.4f", d, dr)
	}

	// Talus marks the cells whose slope exceeded the talus angle before thermal erosion, not the gentle floor.
	pre := opts
	pre.ThermalIterations = 0
	beforeThermal, err := BuildTerrain(pre)
	if err != nil {
		t.Fatal(err)
	}
	steep, gentle := terrainSlopeMasks(beforeThermal.Heightfield, resX, resZ, opts.SizeX, opts.SizeZ, opts.Height, opts.TalusAngle)
	t.Logf("talus steep %.5f gentle %.5f", maskMean(m.Talus.Image, steep), maskMean(m.Talus.Image, gentle))
	if s, g := maskMean(m.Talus.Image, steep), maskMean(m.Talus.Image, gentle); s <= 0 || s <= 4*g {
		t.Fatalf("talus on slopes over %g° %.5f, on cells under half of it %.5f", opts.TalusAngle, s, g)
	}
}

// terrainSlopeMasks marks cells with a neighbour slope over talus degrees, and cells whose 5x5 neighbourhood stays under half of it.
func terrainSlopeMasks(hf []float64, resX, resZ int, sizeX, sizeZ, height, talus float64) (steep, gentle []bool) {
	stepX, stepZ := sizeX/float64(resX-1), sizeZ/float64(resZ-1)
	slope := make([]float64, len(hf))
	for iz := range resZ {
		for ix := range resX {
			for dz := -1; dz <= 1; dz++ {
				for dx := -1; dx <= 1; dx++ {
					jx, jz := ix+dx, iz+dz
					if (dx == 0 && dz == 0) || jx < 0 || jz < 0 || jx >= resX || jz >= resZ {
						continue
					}
					rise := (hf[iz*resX+ix] - hf[jz*resX+jx]) * height
					slope[iz*resX+ix] = max(slope[iz*resX+ix], math.Atan2(rise, math.Hypot(float64(dx)*stepX, float64(dz)*stepZ))*180/math.Pi)
				}
			}
		}
	}
	steep, gentle = make([]bool, len(hf)), make([]bool, len(hf))
	for iz := range resZ {
		for ix := range resX {
			i := iz*resX + ix
			steep[i] = slope[i] > talus
			g := true
			for dz := -2; dz <= 2 && g; dz++ {
				for dx := -2; dx <= 2; dx++ {
					jx, jz := ix+dx, iz+dz
					if jx >= 0 && jz >= 0 && jx < resX && jz < resZ && slope[jz*resX+jx] > talus/2 {
						g = false
						break
					}
				}
			}
			gentle[i] = g
		}
	}
	return steep, gentle
}

func maskMean(img *image.Gray16, mask []bool) float64 {
	sum, n := 0.0, 0
	for i, on := range mask {
		if on {
			sum += float64(uint16(img.Pix[2*i])<<8|uint16(img.Pix[2*i+1])) / 65535
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

func TestTerrainErosionMapsAreDeterministicAndLeaveTheTerrainAlone(t *testing.T) {
	opts := valleyTerrainOptions(40, 40)
	a, err := BuildTerrain(opts)
	if err != nil {
		t.Fatal(err)
	}
	b, err := BuildTerrain(opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range terrainErosionMaps {
		if !bytes.Equal(a.ErosionMaps.Map(name).Image.Pix, b.ErosionMaps.Map(name).Image.Pix) {
			t.Fatalf("%s differs between identical builds", name)
		}
	}
	other := opts
	other.Seed = 4
	c, err := BuildTerrain(other)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(a.ErosionMaps.Flow.Image.Pix, c.ErosionMaps.Flow.Image.Pix) {
		t.Fatal("flow ignores the seed")
	}

	plainOpts := opts
	plainOpts.ErosionMaps = false
	plain, err := BuildTerrain(plainOpts)
	if err != nil {
		t.Fatal(err)
	}
	if plain.ErosionMaps != nil {
		t.Fatal("ErosionMaps set without TerrainOptions.ErosionMaps")
	}
	if !bytes.Equal(plain.HeightImage.Pix, a.HeightImage.Pix) || !bytes.Equal(plain.Splatmap.Pix, a.Splatmap.Pix) {
		t.Fatal("recording erosion maps changed the terrain")
	}
}

func TestTerrainErosionMapsWithoutErosionAreEmpty(t *testing.T) {
	res, err := BuildTerrain(TerrainOptions{Preset: TerrainPresetHills, ResX: 16, ErosionMaps: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range terrainErosionMaps {
		mi := res.ErosionMaps.Map(name)
		if mi.Stats.Max != 0 || mi.Stats.Coverage != 0 || !bytes.Equal(mi.Image.Pix, make([]byte, len(mi.Image.Pix))) {
			t.Fatalf("%s not empty without erosion: %+v", name, mi.Stats)
		}
	}
}

func TestParseTerrainErosionMaps(t *testing.T) {
	got, err := ParseTerrainErosionMaps(" Talus,flow ")
	if err != nil || len(got) != 2 || got[0] != TerrainMapTalus || got[1] != TerrainMapFlow {
		t.Fatalf("got %v, %v", got, err)
	}
	if all, err := ParseTerrainErosionMaps("all"); err != nil || len(all) != 4 {
		t.Fatalf("all: %v, %v", all, err)
	}
	for _, bad := range []string{"flow,flow", "sediment", "flow,"} {
		if _, err := ParseTerrainErosionMaps(bad); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
}
