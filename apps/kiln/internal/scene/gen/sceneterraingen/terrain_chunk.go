package sceneterraingen

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// The chunk presets are self-contained landforms that fill their square whatever its proportions. They keep the height each point is generated with instead of stretching the terrain to the full height, and a mesh of one keeps the face-weighted normals and the quad diagonal of the terrain chunk command that kiln terrain replaced.
const (
	TerrainPresetRollingHills   TerrainPreset = "rolling-hills"
	TerrainPresetRidges         TerrainPreset = "ridges"
	TerrainPresetTerracedValley TerrainPreset = "terraced-valley"
	TerrainPresetRoundIsland    TerrainPreset = "round-island"
	TerrainPresetLongDunes      TerrainPreset = "long-dunes"
	TerrainPresetCrater         TerrainPreset = "crater"
)

var terrainChunkPresets = []TerrainPreset{
	TerrainPresetRollingHills,
	TerrainPresetRidges,
	TerrainPresetTerracedValley,
	TerrainPresetRoundIsland,
	TerrainPresetLongDunes,
	TerrainPresetCrater,
}

func isTerrainChunkPreset(p TerrainPreset) bool {
	return slices.Contains(terrainChunkPresets, p)
}

// terrainChunkFrequency is the noise cells a chunk preset spans per axis at scale 1.
const terrainChunkFrequency = 2.0

// TerrainVertexColors names what a terrain mesh carries in COLOR_0.
type TerrainVertexColors string

const (
	TerrainVertexColorsSplat TerrainVertexColors = "splat" // preview colours of the splat layers
	TerrainVertexColorsBiome TerrainVertexColors = "biome" // bands of sand, grass, meadow, rock and snow over the terrain's own relief, with bare rock on slopes
	TerrainVertexColorsNone  TerrainVertexColors = "none"  // no COLOR_0
)

var terrainVertexColors = []TerrainVertexColors{TerrainVertexColorsSplat, TerrainVertexColorsBiome, TerrainVertexColorsNone}

// TerrainVertexColorModes returns the ordered list of vertex colour modes.
func TerrainVertexColorModes() []string {
	out := make([]string, len(terrainVertexColors))
	for i, m := range terrainVertexColors {
		out[i] = string(m)
	}
	return out
}

func parseTerrainVertexColors(name string) (TerrainVertexColors, error) {
	m := TerrainVertexColors(strings.ToLower(strings.TrimSpace(name)))
	if m == "" {
		return TerrainVertexColorsSplat, nil
	}
	if !slices.Contains(terrainVertexColors, m) {
		return "", fmt.Errorf("unknown vertex colors %q (valid: %s)", name, strings.Join(TerrainVertexColorModes(), ", "))
	}
	return m, nil
}

// terrainChunkField samples a chunk preset.
type terrainChunkField struct {
	preset  TerrainPreset
	freq    float64
	octaves int
	seed    int64
	gain    float64 // octave gain replacing each preset's own (0 keeps it)
	noise   TerrainNoiseControls
}

// fill writes the field's heights in [0, 1] into hf, row by row.
func (f terrainChunkField) fill(resX, resZ int, hf []float64) {
	du := 1 / float64(resX-1)
	dv := 1 / float64(resZ-1)
	for iz := range resZ {
		v := float64(iz) * dv
		for ix := range resX {
			u := float64(ix) * du
			nx, nz := u*f.freq, v*f.freq
			su, sv := u, v
			if wx, wz := f.noise.extraWarp(f.preset, nx, nz, uint64(f.seed)); wx != nx || wz != nz {
				nx, nz = wx, wz
				su, sv = nx/f.freq, nz/f.freq
			}
			h := f.noise.postShape(f.preset, f.height(su, sv, nx, nz), u*2-1, v*2-1)
			hf[iz*resX+ix] = scenesculpt.ClampF64(h, 0, 1)
		}
	}
}

func (f terrainChunkField) gainOr(def float64) float64 {
	if f.gain > 0 {
		return f.gain
	}
	return def
}

// fbm is signed fractal noise in about [-1, 1].
func (f terrainChunkField) fbm(x, z float64, octaves int, lacunarity, gain float64, seedOffset int64) float64 {
	return terrainChunkFBM(x, z, octaves, lacunarity, f.gainOr(gain), f.seed+seedOffset)
}

// primary is the preset's main noise term in [0, 1], which a chosen noise basis replaces.
func (f terrainChunkField) primary(x, z, lacunarity, gain float64) float64 {
	if f.noise.Basis != "" {
		return terrainBasis2(f.noise.Basis, x, z, f.octaves, lacunarity, f.gainOr(gain), uint64(f.seed))
	}
	return 0.5 + 0.5*f.fbm(x, z, f.octaves, lacunarity, gain, 0)
}

// height samples the preset at u and v in [0, 1] across the chunk, whose noise coordinates are nx and nz.
func (f terrainChunkField) height(u, v, nx, nz float64) float64 {
	clamp01 := func(x float64) float64 { return scenesculpt.ClampF64(x, 0, 1) }
	fewer := func(n int) int { return max(1, f.octaves-n) }
	dx := (u - 0.5) * 2
	dz := (v - 0.5) * 2
	switch f.preset {
	case TerrainPresetRollingHills:
		return clamp01(f.primary(nx, nz, 2.0, 0.5))

	case TerrainPresetRidges:
		var ridge float64
		if f.noise.Basis != "" {
			ridge = f.primary(nx, nz, 2.1, 0.52)
		} else {
			ridge = terrainChunkRidged(nx, nz, f.octaves, 2.1, f.gainOr(0.52), f.seed)
		}
		base := 0.5 + 0.5*f.fbm(nx*0.6, nz*0.6, fewer(1), 2.0, 0.5, 101)
		return clamp01(math.Pow(clamp01(0.85*ridge+0.15*base), 1.35))

	case TerrainPresetTerracedValley:
		warpX := f.fbm(nx*0.7, nz*0.7, fewer(2), 2.0, 0.5, 211) * 0.35
		warpZ := f.fbm(nx*0.7+7.3, nz*0.7-4.1, fewer(2), 2.0, 0.5, 223) * 0.35
		raw := f.primary(nx+warpX, nz+warpZ, 2.0, 0.5)
		// Carve a meandering central valley before terracing.
		center := 0.5 + 0.2*f.fbm(nz*0.5, 1.7, 2, 2.0, 0.5, 239)
		carve := terrainChunkStep(0.06, 0.34, math.Abs(u-center))
		h := clamp01(raw*0.65 + carve*0.35)
		steps := float64(f.noise.terracesOr(terrainPresetTerraces(f.preset)))
		if steps <= 0 {
			return h
		}
		floor := math.Floor(h * steps)
		return clamp01((floor + terrainChunkStep(0.14, 0.86, h*steps-floor)) / steps)

	case TerrainPresetRoundIsland:
		dist := math.Sqrt(dx*dx + dz*dz)
		mask := terrainChunkStep(0.98, 0.12, dist)
		if f.noise.Falloff != "" {
			mask = 1 // the falloff mask replaces the coastline
		}
		peak := math.Pow(clamp01(1-dist), 1.6)
		return clamp01((0.28 + 0.48*f.primary(nx, nz, 2.0, 0.5) + 0.42*peak) * mask)

	case TerrainPresetCrater:
		const rim = 0.52
		r := math.Max(0, math.Sqrt(dx*dx+dz*dz)+f.fbm(nx*0.8, nz*0.8, fewer(1), 2.0, 0.5, 307)*0.08)
		var profile float64
		if r < rim {
			// The bowl steepens towards the rim.
			profile = 0.08 + 0.77*math.Pow(r/rim, 2.4)
		} else {
			// The ejecta falls off to the surrounding plain.
			t := (r - rim) / (1 - rim)
			profile = 0.34 + 0.51*math.Exp(-t*t*3.8)
		}
		return clamp01(profile + (2*f.primary(nx*1.3, nz*1.3, 2.05, 0.48)-1)*0.14)

	case TerrainPresetLongDunes:
		const windCos, windSin = 0.906307787, 0.422618262 // 25 degrees
		warp := f.fbm(nx*0.55, nz*0.55, fewer(2), 2.0, 0.5, 409)
		phase := (nx*windCos+nz*windSin)*2*math.Pi + warp*2.4
		// The inner sine leans each dune over its lee side.
		primary := 0.5 + 0.5*math.Sin(phase-0.48*math.Sin(phase))
		secondary := 0.5 + 0.5*math.Sin(phase*2.3+1.1-0.3*math.Sin(phase*2.3+1.1))
		mod := f.primary(nx*0.4, nz*0.4, 2.0, 0.5)
		return clamp01((0.72*primary + 0.16*secondary) * (0.65 + 0.35*mod))
	}
	return 0
}

// terrainChunkStep is a smoothstep that also runs downwards, when edge0 is over edge1.
func terrainChunkStep(edge0, edge1, x float64) float64 {
	t := scenesculpt.ClampF64((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3 - 2*t)
}

func terrainChunkFBM(x, z float64, octaves int, lacunarity, gain float64, seed int64) float64 {
	freq, amp := 1.0, 1.0
	var sum, norm float64
	for o := range octaves {
		sum += amp * terrainChunkNoise(x*freq, z*freq, seed+int64(o)*131)
		norm += amp
		amp *= gain
		freq *= lacunarity
	}
	return sum / norm
}

func terrainChunkRidged(x, z float64, octaves int, lacunarity, gain float64, seed int64) float64 {
	freq, amp, weight := 1.0, 1.0, 1.0
	var sum, norm float64
	for o := range octaves {
		signal := 1 - math.Abs(terrainChunkNoise(x*freq, z*freq, seed+int64(o)*197))
		signal *= signal * weight
		weight = scenesculpt.ClampF64(signal*1.8, 0, 1)
		sum += signal * amp
		norm += amp
		amp *= gain
		freq *= lacunarity
	}
	return scenesculpt.ClampF64(sum/norm, 0, 1)
}

// terrainChunkNoise is gradient noise whose lattice and gradients differ from terrainPerlin2Signed, so the chunk presets keep their landscapes for each seed.
func terrainChunkNoise(x, z float64, seed int64) float64 {
	x0 := int64(math.Floor(x))
	z0 := int64(math.Floor(z))
	fx := x - float64(x0)
	fz := z - float64(z0)
	u := sceneproctex.Fade5(fx)
	nx0 := sceneproctex.LerpF64(terrainChunkGrad(x0, z0, seed, fx, fz), terrainChunkGrad(x0+1, z0, seed, fx-1, fz), u)
	nx1 := sceneproctex.LerpF64(terrainChunkGrad(x0, z0+1, seed, fx, fz-1), terrainChunkGrad(x0+1, z0+1, seed, fx-1, fz-1), u)
	return sceneproctex.LerpF64(nx0, nx1, sceneproctex.Fade5(fz))
}

func terrainChunkGrad(ix, iz, seed int64, dx, dz float64) float64 {
	h := uint64(ix)*0x9e3779b97f4a7c15 ^ uint64(iz)*0xbf58476d1ce4e5b9 ^ uint64(seed)*0x94d049bb133111eb
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h ^= h >> 31
	switch h & 7 {
	case 0:
		return dx + dz
	case 1:
		return -dx + dz
	case 2:
		return dx - dz
	case 3:
		return -dx - dz
	case 4:
		return dx * math.Sqrt2
	case 5:
		return -dx * math.Sqrt2
	case 6:
		return dz * math.Sqrt2
	}
	return -dz * math.Sqrt2
}

// terrainVertex is the position of a grid vertex.
func terrainVertex(opts TerrainOptions, hf []float64, ix, iz int) math3d.Vec3 {
	u := float64(ix) / float64(opts.ResX-1)
	v := float64(iz) / float64(opts.ResZ-1)
	return math3d.Vec3{
		X: float32((u - 0.5) * opts.SizeX),
		Y: float32(hf[iz*opts.ResX+ix] * opts.Height),
		Z: float32((v - 0.5) * opts.SizeZ),
	}
}

// computeTerrainFaceNormals averages the normals of the triangles around each vertex, weighted by their area.
func computeTerrainFaceNormals(opts TerrainOptions, hf []float64) [][3]float64 {
	normals := make([][3]float64, len(hf))
	addFace := func(a, b, c [2]int) {
		pa := terrainVertex(opts, hf, a[0], a[1])
		e1 := vec3Diff(terrainVertex(opts, hf, b[0], b[1]), pa)
		e2 := vec3Diff(terrainVertex(opts, hf, c[0], c[1]), pa)
		n := [3]float64{e1[1]*e2[2] - e1[2]*e2[1], e1[2]*e2[0] - e1[0]*e2[2], e1[0]*e2[1] - e1[1]*e2[0]}
		for _, p := range [][2]int{a, b, c} {
			v := &normals[p[1]*opts.ResX+p[0]]
			for i := range v {
				v[i] += n[i]
			}
		}
	}
	for iz := range opts.ResZ - 1 {
		for ix := range opts.ResX - 1 {
			addFace([2]int{ix, iz}, [2]int{ix, iz + 1}, [2]int{ix + 1, iz})
			addFace([2]int{ix + 1, iz}, [2]int{ix, iz + 1}, [2]int{ix + 1, iz + 1})
		}
	}
	for i, n := range normals {
		normals[i] = scenesculpt.Unit3(n)
	}
	return normals
}

func vec3Diff(a, b math3d.Vec3) [3]float64 {
	return [3]float64{float64(a.X - b.X), float64(a.Y - b.Y), float64(a.Z - b.Z)}
}

// terrainBiomeBands are the biome colours from the terrain's lowest point to its highest. Each blends into the next between from and to, fractions of the relief.
var terrainBiomeBands = []struct {
	from, to float64
	color    math3d.Vec3
}{
	{0, 0, linearHex(0xd4be8a)},       // sand
	{0.18, 0.30, linearHex(0x4d7c3f)}, // grass
	{0.30, 0.58, linearHex(0x3f6336)}, // meadow
	{0.58, 0.76, linearHex(0x6d6760)}, // rock
	{0.76, 0.88, linearHex(0xeef2f7)}, // snow
}

var (
	terrainBiomeCliff = linearHex(0x55504b)
	terrainBiomeSkirt = linearHex(0x5c5752)
)

func linearHex(rgb uint32) math3d.Vec3 {
	return render3d.SRGBToLinear(math3d.Vec3{
		X: float32(rgb>>16&0xff) / 255,
		Y: float32(rgb>>8&0xff) / 255,
		Z: float32(rgb&0xff) / 255,
	})
}

func mixVec3(a, b math3d.Vec3, t float64) math3d.Vec3 {
	return a.Add(b.Sub(a).Scale(float32(t)))
}

// terrainBiomeColors colours each vertex by its height within the terrain's relief and by its slope.
func terrainBiomeColors(hf []float64, normals [][3]float64, height float64) []math3d.Vec4 {
	low, high := slices.Min(hf), slices.Max(hf)
	span := high - low
	if span*height < 1e-6 {
		span = 1
	}
	out := make([]math3d.Vec4, len(hf))
	for i, h := range hf {
		elev := (h - low) / span
		c := terrainBiomeBands[0].color
		for _, b := range terrainBiomeBands[1:] {
			c = mixVec3(c, b.color, terrainChunkStep(b.from, b.to, elev))
		}
		c = mixVec3(c, terrainBiomeCliff, terrainChunkStep(0.16, 0.42, 1-normals[i][1]))
		out[i] = math3d.Vec4{X: c.X, Y: c.Y, Z: c.Z, W: 1}
	}
	return out
}
