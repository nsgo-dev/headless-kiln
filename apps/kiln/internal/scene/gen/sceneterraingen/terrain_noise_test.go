package sceneterraingen

import (
	"math"
	"slices"
	"strings"
	"testing"
)

// Values recorded before the noise controls existed; 1e-9 holds them across GOARCH while catching any change to the defaults.
var terrainPresetGoldens = []struct {
	preset       TerrainPreset
	terrain, til [4]float64 // sum of squared heights, then three samples
}{
	{"mountains", [4]float64{298.976021639628, 0.679861689154, 1.000000000000, 0.362462632700}, [4]float64{232.308427824168, 0.421841285096, 1.000000000000, 0.345130321918}},
	{"hills", [4]float64{224.302424544582, 0.328918240879, 0.494830583497, 0.377699610205}, [4]float64{160.423235928832, 0.512483612408, 0.505297458611, 0.207223184836}},
	{"canyon", [4]float64{588.028769841598, 0.968302393016, 0.007166908550, 0.975132368447}, [4]float64{450.536086302578, 0.971784168580, 0.006003822640, 0.991171602137}},
	{"island", [4]float64{125.486262299590, 0.176815767712, 1.000000000000, 0.000000000000}, [4]float64{70.617300518260, 0.213632819111, 1.000000000000, 0.000000000000}},
	{"dunes", [4]float64{152.773466390817, 0.041520427010, 0.101470752979, 0.119945658376}, [4]float64{116.967093723645, 0.343525841328, 0.100170144598, 0.190694229104}},
	{"plateau", [4]float64{561.481900691448, 0.978172954291, 0.873302667998, 0.273793017624}, [4]float64{421.434841012372, 0.175434403436, 0.864615315269, 0.837394761943}},
}

func sumSquares(hf []float64) float64 {
	var s float64
	for _, v := range hf {
		s += v * v
	}
	return s
}

func noiseTerrain(t *testing.T, p TerrainPreset, seed int64, c TerrainNoiseControls) []float64 {
	t.Helper()
	r, err := BuildTerrain(TerrainOptions{Preset: p, ResX: 65, ResZ: 65, Seed: seed, Noise: c})
	if err != nil {
		t.Fatal(err)
	}
	return r.Heightfield
}

func TestTerrainNoisePresetsUnchangedByDefault(t *testing.T) {
	for _, g := range terrainPresetGoldens {
		r, err := BuildTerrain(TerrainOptions{Preset: g.preset, ResX: 33, ResZ: 25, SizeX: 64, SizeZ: 48, Seed: 7})
		if err != nil {
			t.Fatal(err)
		}
		if r.Stats.Noise != nil {
			t.Fatalf("%s: stats.noise = %+v without noise controls", g.preset, r.Stats.Noise)
		}
		hf := r.Heightfield
		got := [4]float64{sumSquares(hf), hf[5*33+7], hf[12*33+16], hf[20*33+29]}
		n, err := normalizeTerrainTileOptions(TerrainTileOptions{Preset: g.preset, TilesX: 2, TilesZ: 2, TileRes: 12, Seed: 7})
		if err != nil {
			t.Fatal(err)
		}
		th := make([]float64, 25*25)
		generateTiledProceduralHeightfield(n, 25, 25, th)
		gotTile := [4]float64{sumSquares(th), th[5*25+7], th[12*25+12], th[20*25+21]}
		for i := range 4 {
			if math.Abs(got[i]-g.terrain[i]) > 1e-9 || math.Abs(gotTile[i]-g.til[i]) > 1e-9 {
				t.Fatalf("%s changed: terrain %v want %v, tiles %v want %v", g.preset, got, g.terrain, gotTile, g.til)
			}
		}
	}

	// Restating a preset's own choice reproduces it.
	same := func(p TerrainPreset, c TerrainNoiseControls) {
		a, b := noiseTerrain(t, p, 5, TerrainNoiseControls{}), noiseTerrain(t, p, 5, c)
		for i := range a {
			if math.Abs(a[i]-b[i]) > 1e-12 {
				t.Fatalf("%s with %+v differs at %d: %v vs %v", p, c, i, a[i], b[i])
			}
		}
	}
	same(TerrainPresetMountains, TerrainNoiseControls{Warp: 0.32, WarpSet: true})
	same(TerrainPresetHills, TerrainNoiseControls{Basis: TerrainNoiseFBM, Warp: 0.2, WarpSet: true})
	same(TerrainPresetCanyon, TerrainNoiseControls{Terraces: 6, TerracesSet: true, Warp: 0, WarpSet: true})
}

func TestTerrainNoiseBasesDeterministicAndDistinct(t *testing.T) {
	fields := map[TerrainNoiseBasis][]float64{}
	for _, b := range terrainNoiseBases {
		c := TerrainNoiseControls{Basis: b}
		a := noiseTerrain(t, TerrainPresetHills, 11, c)
		again := noiseTerrain(t, TerrainPresetHills, 11, c)
		other := noiseTerrain(t, TerrainPresetHills, 12, c)
		var reseeded float64
		for i := range a {
			if a[i] != again[i] {
				t.Fatalf("%s: same seed differs at %d", b, i)
			}
			reseeded += math.Abs(a[i] - other[i])
		}
		if reseeded/float64(len(a)) < 0.05 {
			t.Fatalf("%s: -seed barely changes the terrain (mean diff %.4f)", b, reseeded/float64(len(a)))
		}
		fields[b] = a
	}
	sig := map[TerrainNoiseBasis]terrainSignature{}
	for b, hf := range fields {
		sig[b] = signatureOf(hf, 65)
	}
	for i, bi := range terrainNoiseBases {
		for _, bj := range terrainNoiseBases[i+1:] {
			if !sig[bi].distinct(sig[bj]) {
				t.Fatalf("%s %+v and %s %+v are not statistically distinct", bi, sig[bi], bj, sig[bj])
			}
		}
	}
}

// terrainSignature summarizes a heightfield's distribution and its roughness below and above the mean.
type terrainSignature struct {
	std, skew, roughLow, roughHigh float64
}

func signatureOf(hf []float64, res int) terrainSignature {
	n := float64(len(hf))
	var m, v, sk float64
	for _, h := range hf {
		m += h
	}
	m /= n
	for _, h := range hf {
		d := h - m
		v += d * d
		sk += d * d * d
	}
	v /= n
	var lo, hi, nlo, nhi float64
	for z := 1; z < res-1; z++ {
		for x := 1; x < res-1; x++ {
			i := z*res + x
			l := math.Abs(4*hf[i] - hf[i-1] - hf[i+1] - hf[i-res] - hf[i+res])
			if hf[i] < m {
				lo, nlo = lo+l, nlo+1
			} else {
				hi, nhi = hi+l, nhi+1
			}
		}
	}
	return terrainSignature{std: math.Sqrt(v), skew: sk / n / math.Pow(v, 1.5), roughLow: lo / nlo, roughHigh: hi / nhi}
}

func (a terrainSignature) distinct(b terrainSignature) bool {
	ratio := func(x, y float64) float64 { return math.Max(x, y) / math.Min(x, y) }
	return ratio(a.std, b.std) > 1.25 || math.Abs(a.skew-b.skew) > 0.5 || ratio(a.roughLow, b.roughLow) > 1.5 || ratio(a.roughHigh, b.roughHigh) > 1.5
}

// plateauShare is the fraction of samples that sit on a height shared by at least 1% of the field.
func plateauShare(hf []float64) float64 {
	counts := map[float64]int{}
	for _, h := range hf {
		counts[math.Round(h*1e9)]++
	}
	var flat int
	for _, n := range counts {
		if n*100 >= len(hf) {
			flat += n
		}
	}
	return float64(flat) / float64(len(hf))
}

func TestTerrainNoiseTerracesStepHistogram(t *testing.T) {
	plain := noiseTerrain(t, TerrainPresetHills, 3, TerrainNoiseControls{})
	stepped := noiseTerrain(t, TerrainPresetHills, 3, TerrainNoiseControls{Terraces: 5, TerracesSet: true})
	if s := plateauShare(plain); s > 0.05 {
		t.Fatalf("untouched hills already stepped: %.3f", s)
	}
	if s := plateauShare(stepped); s < 0.25 {
		t.Fatalf("-terraces 5 left only %.3f of samples on plateaus", s)
	}
	// Plateaus are evenly spaced strata.
	var flats []float64
	counts := map[float64]int{}
	for _, h := range stepped {
		counts[math.Round(h*1e9)/1e9]++
	}
	for v, n := range counts {
		if n*100 >= len(stepped) {
			flats = append(flats, v)
		}
	}
	slices.Sort(flats)
	if len(flats) < 2 {
		t.Fatalf("want at least 2 strata, got %v", flats)
	}
	for i := 2; i < len(flats); i++ {
		if math.Abs((flats[i]-flats[i-1])-(flats[1]-flats[0])) > 1e-6 {
			t.Fatalf("strata are not evenly spaced: %v", flats)
		}
	}

	canyon := noiseTerrain(t, TerrainPresetCanyon, 3, TerrainNoiseControls{})
	smooth := noiseTerrain(t, TerrainPresetCanyon, 3, TerrainNoiseControls{Terraces: 0, TerracesSet: true})
	if a, b := histogramPeak(smooth), histogramPeak(canyon); a >= b {
		t.Fatalf("-terraces 0 should remove the canyon strata: histogram peak %.2f vs %.2f", a, b)
	}
}

// histogramPeak is the fullest of 32 height bins relative to the mean bin; strata raise it.
func histogramPeak(hf []float64) float64 {
	var bins [32]int
	for _, h := range hf {
		bins[min(int(h*32), 31)]++
	}
	return float64(slices.Max(bins[:])) * 32 / float64(len(hf))
}

func TestTerrainNoiseFalloffReachesBase(t *testing.T) {
	for _, f := range []TerrainFalloff{TerrainFalloffRadial, TerrainFalloffSquare} {
		for _, p := range []TerrainPreset{TerrainPresetMountains, TerrainPresetPlateau, TerrainPresetIsland} {
			r, err := BuildTerrain(TerrainOptions{Preset: p, ResX: 49, ResZ: 33, SizeX: 96, SizeZ: 64, Seed: 4, Noise: TerrainNoiseControls{Falloff: f}})
			if err != nil {
				t.Fatal(err)
			}
			hf := r.Heightfield
			var interior float64
			for iz := range 33 {
				for ix := range 49 {
					h := hf[iz*49+ix]
					if ix == 0 || iz == 0 || ix == 48 || iz == 32 {
						if h != 0 {
							t.Fatalf("%s/%s: edge (%d,%d) = %v, want base 0", p, f, ix, iz, h)
						}
					} else {
						interior = math.Max(interior, h)
					}
				}
			}
			if interior < 0.99 || r.Stats.Noise == nil || r.Stats.Noise.Falloff != string(f) {
				t.Fatalf("%s/%s: interior peak %v, stats %+v", p, f, interior, r.Stats.Noise)
			}
		}
	}
}

func TestTerrainNoiseWarpAndTilesSeams(t *testing.T) {
	plain := noiseTerrain(t, TerrainPresetCanyon, 8, TerrainNoiseControls{})
	warped := noiseTerrain(t, TerrainPresetCanyon, 8, TerrainNoiseControls{Warp: 0.6, WarpSet: true})
	var diff float64
	for i := range plain {
		diff += math.Abs(plain[i] - warped[i])
	}
	if diff/float64(len(plain)) < 0.02 {
		t.Fatalf("-warp 0.6 barely moved the canyon: %.4f", diff/float64(len(plain)))
	}

	res, err := BuildTerrainTiles(TerrainTileOptions{
		Preset: TerrainPresetDunes, TilesX: 3, TilesZ: 2, TileRes: 8, LODs: 2, SizeX: 96, SizeZ: 64, Seed: 3,
		Noise: TerrainNoiseControls{Basis: TerrainNoiseVoronoi, Warp: 0.5, WarpSet: true, Terraces: 4, TerracesSet: true, Falloff: TerrainFalloffRadial},
	})
	if err != nil {
		t.Fatal(err)
	}
	for level := range 2 {
		for tz := range 2 {
			for tx := range 3 {
				lod := res.Tiles[tz*3+tx].LODs[level]
				mesh := lod.Scene.Built.Drawables[0].Parts[0].Mesh
				side := lod.Info.Resolution + 1
				if tx+1 < 3 {
					east := res.Tiles[tz*3+tx+1].LODs[level].Scene.Built.Drawables[0].Parts[0].Mesh
					for iz := range side {
						a, b := iz*side+side-1, iz*side
						if mesh.Positions[a] != east.Positions[b] || mesh.Normals[a] != east.Normals[b] {
							t.Fatalf("LOD%d E-W seam (%d,%d) row %d", level, tx, tz, iz)
						}
					}
				}
				if tz+1 < 2 {
					south := res.Tiles[(tz+1)*3+tx].LODs[level].Scene.Built.Drawables[0].Parts[0].Mesh
					for ix := range side {
						a, b := (side-1)*side+ix, ix
						if mesh.Positions[a] != south.Positions[b] || mesh.Normals[a] != south.Normals[b] {
							t.Fatalf("LOD%d N-S seam (%d,%d) col %d", level, tx, tz, ix)
						}
					}
				}
			}
		}
	}
}

func TestTerrainNoiseValidation(t *testing.T) {
	cases := []struct {
		c    TerrainNoiseControls
		want string
	}{
		{TerrainNoiseControls{Basis: "perlin"}, "noise basis"},
		{TerrainNoiseControls{Warp: -1, WarpSet: true}, "warp"},
		{TerrainNoiseControls{Warp: math.NaN(), WarpSet: true}, "warp"},
		{TerrainNoiseControls{Terraces: 65, TerracesSet: true}, "terraces"},
		{TerrainNoiseControls{Falloff: "hex"}, "falloff"},
		{TerrainNoiseControls{Falloff: TerrainFalloffSquare, FalloffWidth: 1.5}, "falloff width"},
	}
	for _, tc := range cases {
		if _, err := BuildTerrain(TerrainOptions{ResX: 8, Noise: tc.c}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%+v: err %v, want %q", tc.c, err, tc.want)
		}
		if _, err := BuildTerrainTiles(TerrainTileOptions{TileRes: 4, Noise: tc.c}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("tiles %+v: err %v, want %q", tc.c, err, tc.want)
		}
	}
}
