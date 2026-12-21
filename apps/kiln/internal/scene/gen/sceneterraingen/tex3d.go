package sceneterraingen

import (
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevetclinic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// SmartMaterialPreset identifies a built-in 3D object-space smart material preset.
type SmartMaterialPreset string

const (
	SmartMatWornMetal  SmartMaterialPreset = "worn-metal"
	SmartMatMossyStone SmartMaterialPreset = "mossy-stone"
	SmartMatSnowyRock  SmartMaterialPreset = "snowy-rock"
	SmartMatMuddyProp  SmartMaterialPreset = "muddy-prop"
)

var smartMaterialPresets = []SmartMaterialPreset{
	SmartMatWornMetal,
	SmartMatMossyStone,
	SmartMatSnowyRock,
	SmartMatMuddyProp,
}

// SmartMaterialPresets returns the canonical ordered list of built-in smart material preset names.
func SmartMaterialPresets() []string {
	out := make([]string, len(smartMaterialPresets))
	for i, p := range smartMaterialPresets {
		out[i] = string(p)
	}
	return out
}

// ParseSmartMaterialPreset validates and normalizes a smart material preset name.
func ParseSmartMaterialPreset(name string) (SmartMaterialPreset, error) {
	p := SmartMaterialPreset(strings.ToLower(strings.TrimSpace(name)))
	if slices.Contains(smartMaterialPresets, p) {
		return p, nil
	}
	return "", fmt.Errorf("unknown smart material preset %q (valid: %s)", name, strings.Join(SmartMaterialPresets(), ", "))
}

// Bake3DOptions configures seamless 3D object-space UV-atlas baking.
type Bake3DOptions struct {
	// Size is the square atlas resolution in texels (power of two in 64..MaxTextureSize; default 1024).
	Size int
	// Margin is the UV island dilation radius in texels (0..64; default 4 unless MarginSet is true).
	Margin    int
	MarginSet bool
	// Seed offsets all deterministic 3D procedural hashes.
	Seed int64
	// Scale multiplies procedural 3D pattern frequency (> 0, default 1.0).
	Scale float64
	// TileSize is the object-space repeat size in metres for triplanar TextureStack/Preset baking (> 0, default 1.0).
	TileSize float64
	// SmartMaterial selects a built-in 3D smart material preset. Mutually exclusive with Stack.
	SmartMaterial SmartMaterialPreset
	// Stack is an optional *.texture.yaml layer stack baked via seamless triplanar projection.
	Stack *sceneassembly.TextureStack
	// Preset is an optional 2D procedural preset baked via seamless triplanar projection when neither SmartMaterial nor Stack is set.
	Preset sceneproctex.ProcTexPreset
	// AOSamples is the vertex AO hemisphere ray count for smart materials (default 24).
	AOSamples int
}

// Bake3DResult holds the baked 3D object-space PBR atlas maps and coverage statistics.
type Bake3DResult struct {
	*sceneproctex.ProcTexResult
	SmartMaterial SmartMaterialPreset
	UVCoverage    float64
	Covered       int
	Margin        int
}

// --- Deterministic 3D Procedural Fields ---

var perlin3Grads = [12][3]float64{
	{1, 1, 0}, {-1, 1, 0}, {1, -1, 0}, {-1, -1, 0},
	{1, 0, 1}, {-1, 0, 1}, {1, 0, -1}, {-1, 0, -1},
	{0, 1, 1}, {0, -1, 1}, {0, 1, -1}, {0, -1, -1},
}

func hash3DU64(ix, iy, iz int, seed uint64) uint64 {
	return scenesculpt.Splitmix64(
		uint64(int64(ix))*0x9e3779b185ebca87 ^
			uint64(int64(iy))*0xc2b2ae3d27d4eb4f ^
			uint64(int64(iz))*0x165667b19e3779f9 ^
			seed,
	)
}

func hash3D(ix, iy, iz int, seed uint64) float64 {
	h := hash3DU64(ix, iy, iz, seed)
	return float64(h>>11) * (1.0 / (1 << 53))
}

func perlin3GradDot(ix, iy, iz int, dx, dy, dz float64, seed uint64) float64 {
	g := perlin3Grads[hash3DU64(ix, iy, iz, seed)%12]
	return g[0]*dx + g[1]*dy + g[2]*dz
}

func perlin3Signed(x, y, z float64, seed uint64) float64 {
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	z0 := int(math.Floor(z))
	dx := x - float64(x0)
	dy := y - float64(y0)
	dz := z - float64(z0)
	tx := sceneproctex.Fade5(dx)
	ty := sceneproctex.Fade5(dy)
	tz := sceneproctex.Fade5(dz)

	n000 := perlin3GradDot(x0, y0, z0, dx, dy, dz, seed)
	n100 := perlin3GradDot(x0+1, y0, z0, dx-1, dy, dz, seed)
	n010 := perlin3GradDot(x0, y0+1, z0, dx, dy-1, dz, seed)
	n110 := perlin3GradDot(x0+1, y0+1, z0, dx-1, dy-1, dz, seed)
	n001 := perlin3GradDot(x0, y0, z0+1, dx, dy, dz-1, seed)
	n101 := perlin3GradDot(x0+1, y0, z0+1, dx-1, dy, dz-1, seed)
	n011 := perlin3GradDot(x0, y0+1, z0+1, dx, dy-1, dz-1, seed)
	n111 := perlin3GradDot(x0+1, y0+1, z0+1, dx-1, dy-1, dz-1, seed)

	nx00 := sceneproctex.LerpF64(n000, n100, tx)
	nx10 := sceneproctex.LerpF64(n010, n110, tx)
	nx01 := sceneproctex.LerpF64(n001, n101, tx)
	nx11 := sceneproctex.LerpF64(n011, n111, tx)
	nxy0 := sceneproctex.LerpF64(nx00, nx10, ty)
	nxy1 := sceneproctex.LerpF64(nx01, nx11, ty)
	return scenesculpt.ClampF64(sceneproctex.LerpF64(nxy0, nxy1, tz), -1, 1)
}

// Perlin3 evaluates deterministic 3D gradient Perlin noise in [0, 1].
func Perlin3(x, y, z float64, seed uint64) float64 {
	return 0.5 + 0.5*perlin3Signed(x, y, z, seed)
}

// FBM3 evaluates deterministic 3D fractional Brownian motion over Perlin3 in [0, 1].
func FBM3(x, y, z float64, octaves int, lacunarity, gain float64, seed uint64) float64 {
	if octaves <= 0 {
		octaves = 4
	}
	if lacunarity <= 0 {
		lacunarity = 2.0
	}
	if gain <= 0 {
		gain = 0.5
	}
	var sum, norm float64
	freq := 1.0
	amp := 1.0
	for i := range octaves {
		n := Perlin3(x*freq, y*freq, z*freq, seed+uint64(i)*0x100000001b3)
		sum += amp * n
		norm += amp
		freq *= lacunarity
		amp *= gain
	}
	if norm == 0 {
		return 0.5
	}
	return scenesculpt.ClampF64(sum/norm, 0, 1)
}

// Voronoi3 evaluates deterministic 3D cellular Voronoi noise, returning
// (f1, edge = f2 - f1, cellHash), all in [0, 1].
func Voronoi3(x, y, z float64, seed uint64) (f1, edge, cellHash float64) {
	cx := int(math.Floor(x))
	cy := int(math.Floor(y))
	cz := int(math.Floor(z))
	d1 := 1e9
	d2 := 1e9
	bestHash := 0.5
	for dz := -1; dz <= 1; dz++ {
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				nx, ny, nz := cx+dx, cy+dy, cz+dz
				jx := hash3D(nx, ny, nz, seed^0x13579bdf)
				jy := hash3D(nx, ny, nz, seed^0x2468ace1)
				jz := hash3D(nx, ny, nz, seed^0x3579bdf2)
				px := float64(nx) + 0.15 + 0.70*jx
				py := float64(ny) + 0.15 + 0.70*jy
				pz := float64(nz) + 0.15 + 0.70*jz
				ddx, ddy, ddz := px-x, py-y, pz-z
				dist := math.Sqrt(ddx*ddx + ddy*ddy + ddz*ddz)
				if dist < d1 {
					d2 = d1
					d1 = dist
					bestHash = hash3D(nx, ny, nz, seed^0xfeedface)
				} else if dist < d2 {
					d2 = dist
				}
			}
		}
	}
	return scenesculpt.ClampF64(d1, 0, 1), scenesculpt.ClampF64(d2-d1, 0, 1), bestHash
}

// Ridged3 evaluates deterministic 3D ridged multifractal noise in [0, 1].
func Ridged3(x, y, z float64, octaves int, lacunarity, gain float64, seed uint64) float64 {
	if octaves <= 0 {
		octaves = 4
	}
	if lacunarity <= 0 {
		lacunarity = 2.0
	}
	if gain <= 0 {
		gain = 0.5
	}
	var sum, norm float64
	freq := 1.0
	amp := 1.0
	weight := 1.0
	for i := range octaves {
		n := perlin3Signed(x*freq, y*freq, z*freq, seed+uint64(i)*0x100000001b3)
		sig := 1.0 - math.Abs(n)
		sig *= sig
		sig *= weight
		weight = scenesculpt.ClampF64(sig*2.0, 0, 1)
		sum += sig * amp
		norm += amp
		freq *= lacunarity
		amp *= gain
	}
	if norm == 0 {
		return 0
	}
	return scenesculpt.ClampF64(sum/norm, 0, 1)
}

// Stripes3 evaluates deterministic 3D domain-warped stripes in [0, 1].
func Stripes3(x, y, z float64, freq, warp float64, seed uint64) float64 {
	if freq <= 0 {
		freq = 4.0
	}
	w := 0.0
	if warp != 0 {
		w = warp * (FBM3(x*freq*0.45, y*freq*0.45, z*freq*0.45, 3, 2.0, 0.5, seed^0x51a7f3) - 0.5)
	}
	p := (x+0.35*y+0.15*z)*freq + w
	return 0.5 + 0.5*math.Sin(p*2.0*math.Pi)
}

// Wave3 evaluates a deterministic Blender-style 3D wave texture (bands or concentric rings) in [0, 1].
func Wave3(x, y, z float64, freq, distortion float64, rings bool, seed uint64) float64 {
	if freq <= 0 {
		freq = 4.0
	}
	dist := 0.0
	if distortion != 0 {
		dist = distortion * (FBM3(x*freq*0.5, y*freq*0.5, z*freq*0.5, 3, 2.0, 0.5, seed^0x3a5c7e91) - 0.5)
	}
	var p float64
	if rings {
		p = math.Sqrt(x*x+y*y+z*z)*freq + dist
	} else {
		p = (x+y+z)*freq + dist
	}
	return 0.5 + 0.5*math.Sin(p*2.0*math.Pi)
}

// --- Smart Material Surface Evaluation ---

type smartSurfaceSample struct {
	colorLin  [3]float64
	roughness float64
	metallic  float64
	ao        float64
	height    float64
}

func evalSmartMaterial(preset SmartMaterialPreset, p [3]float64, h, slope, curv, meshAO float64, seed uint64) smartSurfaceSample {
	switch preset {
	case SmartMatWornMetal:
		return evalSmartWornMetal(p, h, slope, curv, meshAO, seed)
	case SmartMatMossyStone:
		return evalSmartMossyStone(p, h, slope, curv, meshAO, seed)
	case SmartMatSnowyRock:
		return evalSmartSnowyRock(p, h, slope, curv, meshAO, seed)
	case SmartMatMuddyProp:
		return evalSmartMuddyProp(p, h, slope, curv, meshAO, seed)
	default:
		return evalSmartWornMetal(p, h, slope, curv, meshAO, seed)
	}
}

func invSmoothstep(lo, hi, x float64) float64 {
	return 1.0 - sceneproctex.Smoothstep(lo, hi, x)
}

func evalSmartWornMetal(p [3]float64, _, _, curv, meshAO float64, seed uint64) smartSurfaceSample {
	// Brushed metal base: anisotropic fine streaks + subtle mottling.
	brush := Stripes3(p[0]*1.2, p[1]*6.5, p[2]*1.2, 3.5, 0.45, seed^0x1111)
	grain := FBM3(p[0]*3.0, p[1]*3.0, p[2]*3.0, 4, 2.0, 0.5, seed^0x2222)
	micro := Perlin3(p[0]*10.0, p[1]*10.0, p[2]*10.0, seed^0x3333)

	baseLo := sceneproctex.SrgbVecToLinear([3]float64{0.34, 0.37, 0.41})
	baseHi := sceneproctex.SrgbVecToLinear([3]float64{0.52, 0.55, 0.59})
	col := sceneproctex.LerpRGB(baseLo, baseHi, scenesculpt.ClampF64(0.55*brush+0.45*grain, 0, 1))
	rough := sceneproctex.LerpF64(0.28, 0.44, 0.6*grain+0.4*micro)
	metal := 0.90
	ao := meshAO
	height := 0.5 + 0.08*(brush-0.5) + 0.05*(micro-0.5)

	// Bright metallic edge wear on high-curvature convex ridges (curv > 0.5).
	wearNoise := FBM3(p[0]*4.5, p[1]*4.5, p[2]*4.5, 3, 2.0, 0.5, seed^0x4444)
	wearMask := sceneproctex.Smoothstep(0.515, 0.70, curv+(wearNoise-0.5)*0.16)
	if wearMask > 0 {
		wearCol := sceneproctex.SrgbVecToLinear([3]float64{0.84, 0.87, 0.90})
		col = sceneproctex.LerpRGB(col, wearCol, wearMask)
		rough = sceneproctex.LerpF64(rough, 0.16, wearMask)
		metal = sceneproctex.LerpF64(metal, 0.98, wearMask)
		height += 0.06 * wearMask
	}

	// Dark rust and grime settled in concave crevices (curv < 0.5) and occluded pockets.
	rustDetail := Ridged3(p[0]*3.8, p[1]*3.8, p[2]*3.8, 3, 2.1, 0.5, seed^0x5555)
	crevice := max(invSmoothstep(0.28, 0.49, curv), invSmoothstep(0.35, 0.84, meshAO))
	rustMask := scenesculpt.ClampF64(crevice*(0.55+0.45*rustDetail), 0, 1)
	if rustMask > 0 {
		rustDark := sceneproctex.SrgbVecToLinear([3]float64{0.20, 0.11, 0.07})
		rustOrange := sceneproctex.SrgbVecToLinear([3]float64{0.39, 0.19, 0.10})
		rustCol := sceneproctex.LerpRGB(rustDark, rustOrange, rustDetail)
		col = sceneproctex.LerpRGB(col, rustCol, rustMask)
		rough = sceneproctex.LerpF64(rough, 0.86, rustMask)
		metal = sceneproctex.LerpF64(metal, 0.12, rustMask)
		ao *= sceneproctex.LerpF64(1.0, 0.72, rustMask)
		height -= 0.10 * rustMask
	}

	return smartSurfaceSample{
		colorLin:  sceneproctex.ClampRGB(col),
		roughness: scenesculpt.ClampF64(rough, 0.04, 1),
		metallic:  scenesculpt.ClampF64(metal, 0, 1),
		ao:        scenesculpt.ClampF64(ao, 0, 1),
		height:    height,
	}
}

func evalSmartMossyStone(p [3]float64, h, slope, curv, meshAO float64, seed uint64) smartSurfaceSample {
	// 3D Voronoi + ridged rock substrate.
	f1, edge, cell := Voronoi3(p[0]*2.6, p[1]*2.6, p[2]*2.6, seed^0x1010)
	ridge := Ridged3(p[0]*3.2, p[1]*3.2, p[2]*3.2, 4, 2.0, 0.5, seed^0x2020)
	fbm := FBM3(p[0]*5.0, p[1]*5.0, p[2]*5.0, 4, 2.0, 0.5, seed^0x3030)

	rockDark := sceneproctex.SrgbVecToLinear([3]float64{0.28, 0.27, 0.25})
	rockLight := sceneproctex.SrgbVecToLinear([3]float64{0.48, 0.46, 0.43})
	rockTone := scenesculpt.ClampF64(0.40*cell+0.35*fbm+0.25*ridge, 0, 1)
	col := sceneproctex.LerpRGB(rockDark, rockLight, rockTone)
	// Subtle dark mineral cracks along Voronoi cell edges.
	crack := 1.0 - sceneproctex.Smoothstep(0.02, 0.14, edge)
	col = sceneproctex.LerpRGB(col, sceneproctex.ScaleRGB(rockDark, 0.55), crack*0.65)
	rough := sceneproctex.LerpF64(0.76, 0.94, fbm)
	ao := meshAO * sceneproctex.LerpF64(1.0, 0.78, crack)
	height := 0.5 + 0.18*(ridge-0.5) + 0.12*(1.0-f1) - 0.16*crack

	// Dark damp dirt rising from base (height < 0.25) and pooling in crevices.
	dirtNoise := FBM3(p[0]*3.5, p[1]*3.5, p[2]*3.5, 3, 2.0, 0.5, seed^0x4040)
	dirtMask := invSmoothstep(0.05, 0.28, h+(dirtNoise-0.5)*0.12)
	creviceDirt := invSmoothstep(0.26, 0.46, curv) * 0.45
	dirtMask = scenesculpt.ClampF64(max(dirtMask, creviceDirt), 0, 1)
	if dirtMask > 0 {
		dirtCol := sceneproctex.SrgbVecToLinear([3]float64{0.16, 0.13, 0.09})
		col = sceneproctex.LerpRGB(col, dirtCol, dirtMask)
		rough = sceneproctex.LerpF64(rough, 0.78, dirtMask)
		ao *= sceneproctex.LerpF64(1.0, 0.75, dirtMask)
		height -= 0.06 * dirtMask
	}

	// Lush green moss on upward-facing surfaces (slope > 0.65) with organic 3D noise breakup.
	mossNoise := FBM3(p[0]*4.2, p[1]*4.2, p[2]*4.2, 4, 2.0, 0.5, seed^0x5050)
	mossMask := sceneproctex.Smoothstep(0.60, 0.76, slope+(mossNoise-0.5)*0.20)
	if mossMask > 0 {
		mossDeep := sceneproctex.SrgbVecToLinear([3]float64{0.14, 0.28, 0.09})
		mossBright := sceneproctex.SrgbVecToLinear([3]float64{0.31, 0.47, 0.16})
		mossCol := sceneproctex.LerpRGB(mossDeep, mossBright, mossNoise)
		col = sceneproctex.LerpRGB(col, mossCol, mossMask)
		rough = sceneproctex.LerpF64(rough, 0.90, mossMask)
		height += 0.09 * mossMask * (0.5 + 0.5*mossNoise)
	}

	return smartSurfaceSample{
		colorLin:  sceneproctex.ClampRGB(col),
		roughness: scenesculpt.ClampF64(rough, 0.04, 1),
		metallic:  0.0,
		ao:        scenesculpt.ClampF64(ao, 0, 1),
		height:    height,
	}
}

func evalSmartSnowyRock(p [3]float64, h, slope, _, meshAO float64, seed uint64) smartSurfaceSample {
	// Dark 3D slate rock using ridged multifractal + strata waves + Voronoi.
	ridge := Ridged3(p[0]*2.8, p[1]*2.8, p[2]*2.8, 4, 2.0, 0.5, seed^0x6060)
	strata := Wave3(p[0]*0.3, p[1]*2.2, p[2]*0.3, 2.2, 1.4, false, seed^0x7070)
	_, edge, _ := Voronoi3(p[0]*3.0, p[1]*3.0, p[2]*3.0, seed^0x8080)

	slateDark := sceneproctex.SrgbVecToLinear([3]float64{0.14, 0.16, 0.19})
	slateLight := sceneproctex.SrgbVecToLinear([3]float64{0.28, 0.30, 0.34})
	col := sceneproctex.LerpRGB(slateDark, slateLight, scenesculpt.ClampF64(0.6*ridge+0.4*strata, 0, 1))
	crack := 1.0 - sceneproctex.Smoothstep(0.02, 0.12, edge)
	col = sceneproctex.LerpRGB(col, sceneproctex.ScaleRGB(slateDark, 0.5), crack*0.6)
	rough := sceneproctex.LerpF64(0.70, 0.90, 0.5*ridge+0.5*strata)
	ao := meshAO * sceneproctex.LerpF64(1.0, 0.80, crack)
	height := 0.5 + 0.22*(ridge-0.5) + 0.08*(strata-0.5) - 0.15*crack

	// Bright snow accumulation on upward-facing slopes with soft 3D noise transition.
	snowNoise := FBM3(p[0]*3.6, p[1]*3.6, p[2]*3.6, 4, 2.0, 0.5, seed^0x9090)
	snowSparkle := Perlin3(p[0]*14.0, p[1]*14.0, p[2]*14.0, seed^0xa0a0)
	snowMask := sceneproctex.Smoothstep(0.56, 0.78, slope+0.10*h+(snowNoise-0.5)*0.24)
	if snowMask > 0 {
		snowShadow := sceneproctex.SrgbVecToLinear([3]float64{0.82, 0.87, 0.93})
		snowBright := sceneproctex.SrgbVecToLinear([3]float64{0.95, 0.97, 0.99})
		snowCol := sceneproctex.LerpRGB(snowShadow, snowBright, 0.5+0.5*snowNoise)
		col = sceneproctex.LerpRGB(col, snowCol, snowMask)
		rough = sceneproctex.LerpF64(rough, sceneproctex.LerpF64(0.56, 0.74, snowSparkle), snowMask)
		ao = sceneproctex.LerpF64(ao, sceneproctex.LerpF64(0.85, 1.0, meshAO), snowMask)
		height = sceneproctex.LerpF64(height, 0.62+0.06*(snowNoise-0.5), snowMask)
	}

	return smartSurfaceSample{
		colorLin:  sceneproctex.ClampRGB(col),
		roughness: scenesculpt.ClampF64(rough, 0.04, 1),
		metallic:  0.0,
		ao:        scenesculpt.ClampF64(ao, 0, 1),
		height:    height,
	}
}

func evalSmartMuddyProp(p [3]float64, h, _, curv, meshAO float64, seed uint64) smartSurfaceSample {
	// Warm painted/wood prop base using 3D wave rings + fine FBM grain.
	grain := Wave3(p[0]*1.8, p[1]*0.4, p[2]*1.8, 3.0, 1.8, true, seed^0xb0b0)
	varNoise := FBM3(p[0]*4.0, p[1]*4.0, p[2]*4.0, 3, 2.0, 0.5, seed^0xc0c0)

	woodDark := sceneproctex.SrgbVecToLinear([3]float64{0.34, 0.22, 0.13})
	woodLight := sceneproctex.SrgbVecToLinear([3]float64{0.56, 0.39, 0.24})
	col := sceneproctex.LerpRGB(woodDark, woodLight, scenesculpt.ClampF64(0.65*grain+0.35*varNoise, 0, 1))
	rough := sceneproctex.LerpF64(0.44, 0.64, varNoise)
	ao := meshAO
	height := 0.5 + 0.08*(grain-0.5) + 0.04*(varNoise-0.5)

	// Mud splatter rising from the bottom (height < 0.35) with rough matte finish.
	mudFBM := FBM3(p[0]*4.5, p[1]*4.5, p[2]*4.5, 4, 2.0, 0.5, seed^0xd0d0)
	f1, _, _ := Voronoi3(p[0]*5.5, p[1]*5.5, p[2]*5.5, seed^0xe0e0)
	splatter := 0.55*mudFBM + 0.45*(1.0-f1)
	mudMask := invSmoothstep(0.10, 0.38, h-(splatter-0.5)*0.22)
	// Add a touch of mud in lower crevices too.
	mudMask = scenesculpt.ClampF64(max(mudMask, invSmoothstep(0.25, 0.45, curv)*invSmoothstep(0.20, 0.55, h)*0.55), 0, 1)
	if mudMask > 0 {
		mudDark := sceneproctex.SrgbVecToLinear([3]float64{0.19, 0.13, 0.08})
		mudMid := sceneproctex.SrgbVecToLinear([3]float64{0.30, 0.21, 0.13})
		mudCol := sceneproctex.LerpRGB(mudDark, mudMid, mudFBM)
		col = sceneproctex.LerpRGB(col, mudCol, mudMask)
		rough = sceneproctex.LerpF64(rough, sceneproctex.LerpF64(0.88, 0.96, mudFBM), mudMask)
		ao *= sceneproctex.LerpF64(1.0, 0.78, mudMask)
		height += 0.11 * mudMask * (0.4 + 0.6*splatter)
	}

	return smartSurfaceSample{
		colorLin:  sceneproctex.ClampRGB(col),
		roughness: scenesculpt.ClampF64(rough, 0.04, 1),
		metallic:  0.0,
		ao:        scenesculpt.ClampF64(ao, 0, 1),
		height:    height,
	}
}

// --- Triplanar Sampling Helpers ---

func sampleWrappedBilinearRGBA(img *image.NRGBA, u, v float64) [4]float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return [4]float64{1, 1, 1, 1}
	}
	uf := (u - math.Floor(u)) * float64(w)
	vf := (v - math.Floor(v)) * float64(h)
	x0 := sceneproctex.ModInt(int(math.Floor(uf-0.5)), w)
	y0 := sceneproctex.ModInt(int(math.Floor(vf-0.5)), h)
	x1 := (x0 + 1) % w
	y1 := (y0 + 1) % h
	tx := (uf - 0.5) - math.Floor(uf-0.5)
	ty := (vf - 0.5) - math.Floor(vf-0.5)

	at := func(x, y int) [4]float64 {
		off := (y*img.Stride + x*4)
		return [4]float64{
			float64(img.Pix[off]) / 255.0,
			float64(img.Pix[off+1]) / 255.0,
			float64(img.Pix[off+2]) / 255.0,
			float64(img.Pix[off+3]) / 255.0,
		}
	}
	c00 := at(x0, y0)
	c10 := at(x1, y0)
	c01 := at(x0, y1)
	c11 := at(x1, y1)
	var out [4]float64
	for k := range 4 {
		out[k] = sceneproctex.LerpF64(sceneproctex.LerpF64(c00[k], c10[k], tx), sceneproctex.LerpF64(c01[k], c11[k], tx), ty)
	}
	return out
}

func triplanarWeights(n [3]float64) (wx, wy, wz float64) {
	ax := math.Abs(n[0])
	ay := math.Abs(n[1])
	az := math.Abs(n[2])
	wx = ax * ax * ax * ax
	wy = ay * ay * ay * ay
	wz = az * az * az * az
	sum := wx + wy + wz
	if sum < 1e-12 {
		return 0, 1, 0
	}
	inv := 1.0 / sum
	return wx * inv, wy * inv, wz * inv
}

func sampleTriplanarSurface(src *sceneproctex.ProcTexResult, p, n, tAxis, bAxis [3]float64, freq float64) (colLin, tsNorm, orm, emisLin [3]float64) {
	wx, wy, wz := triplanarWeights(n)

	// Orthogonal UV coordinates on YZ (X-facing), XZ (Y-facing), XY (Z-facing) planes.
	ux, vx := p[2]*freq, p[1]*freq
	uy, vy := p[0]*freq, p[2]*freq
	uz, vz := p[0]*freq, p[1]*freq

	// BaseColor (convert sRGB -> linear before blending).
	bx := sampleWrappedBilinearRGBA(src.BaseColor, ux, vx)
	by := sampleWrappedBilinearRGBA(src.BaseColor, uy, vy)
	bz := sampleWrappedBilinearRGBA(src.BaseColor, uz, vz)
	lx := sceneproctex.SrgbVecToLinear([3]float64{bx[0], bx[1], bx[2]})
	ly := sceneproctex.SrgbVecToLinear([3]float64{by[0], by[1], by[2]})
	lz := sceneproctex.SrgbVecToLinear([3]float64{bz[0], bz[1], bz[2]})
	for k := range 3 {
		colLin[k] = scenesculpt.ClampF64(wx*lx[k]+wy*ly[k]+wz*lz[k], 0, 1)
	}

	// ORM (already linear).
	ox := sampleWrappedBilinearRGBA(src.ORM, ux, vx)
	oy := sampleWrappedBilinearRGBA(src.ORM, uy, vy)
	oz := sampleWrappedBilinearRGBA(src.ORM, uz, vz)
	for k := range 3 {
		orm[k] = scenesculpt.ClampF64(wx*ox[k]+wy*oy[k]+wz*oz[k], 0, 1)
	}

	// Emissive (optional).
	if src.Emissive != nil {
		ex := sampleWrappedBilinearRGBA(src.Emissive, ux, vx)
		ey := sampleWrappedBilinearRGBA(src.Emissive, uy, vy)
		ez := sampleWrappedBilinearRGBA(src.Emissive, uz, vz)
		elx := sceneproctex.SrgbVecToLinear([3]float64{ex[0], ex[1], ex[2]})
		ely := sceneproctex.SrgbVecToLinear([3]float64{ey[0], ey[1], ey[2]})
		elz := sceneproctex.SrgbVecToLinear([3]float64{ez[0], ez[1], ez[2]})
		for k := range 3 {
			emisLin[k] = scenesculpt.ClampF64(wx*elx[k]+wy*ely[k]+wz*elz[k], 0, 1)
		}
	}

	// Triplanar world-space normal blend projected into the mesh's tangent frame (T, B, N).
	decodeN := func(c [4]float64) [3]float64 {
		return scenesculpt.Unit3([3]float64{c[0]*2 - 1, c[1]*2 - 1, c[2]*2 - 1})
	}
	nx := decodeN(sampleWrappedBilinearRGBA(src.Normal, ux, vx))
	ny := decodeN(sampleWrappedBilinearRGBA(src.Normal, uy, vy))
	nz := decodeN(sampleWrappedBilinearRGBA(src.Normal, uz, vz))

	sx, sy, sz := 1.0, 1.0, 1.0
	if n[0] < 0 {
		sx = -1.0
	}
	if n[1] < 0 {
		sy = -1.0
	}
	if n[2] < 0 {
		sz = -1.0
	}
	// Map each projection's tangent-space normal into 3D object space.
	worldNX := [3]float64{nx[2] * sx, nx[1], nx[0]}
	worldNY := [3]float64{ny[0], ny[2] * sy, ny[1]}
	worldNZ := [3]float64{nz[0], nz[1], nz[2] * sz}
	worldN := scenesculpt.Unit3([3]float64{
		wx*worldNX[0] + wy*worldNY[0] + wz*worldNZ[0],
		wx*worldNX[1] + wy*worldNY[1] + wz*worldNZ[1],
		wx*worldNX[2] + wy*worldNY[2] + wz*worldNZ[2],
	})
	if scenecore3.Dot3(worldN, n) < 0 {
		worldN = n
	}
	tsNorm = scenesculpt.Unit3([3]float64{
		scenecore3.Dot3(worldN, tAxis),
		scenecore3.Dot3(worldN, bAxis),
		scenecore3.Dot3(worldN, n),
	})
	if scenecore3.Dot3(tsNorm, tsNorm) < 1e-12 {
		tsNorm = [3]float64{0, 0, 1}
	}
	return colLin, tsNorm, orm, emisLin
}

// --- 3D Object-Space Atlas Baking ---

type bake3DPart struct {
	part   *scenemodel.Part
	mesh   render3d.Mesh
	world  math3d.Mat4
	nMat   [9]float64
	hasNM  bool
	detNeg bool
	wPos   [][3]float64
	wNorm  [][3]float64
	// oPos and oNorm are the vertices' object-space positions and normals, which a spatial texture graph samples.
	oPos, oNorm [][3]float64
	curv        []float64
	ao          []float64
}

// Bake3DAtlas rasterizes built's UV0 triangles onto a square atlas and evaluates either a
// built-in 3D smart material (combining 3D procedural fields with slope, height, curvature and AO)
// or a triplanar-blended TextureStack / ProcTexPreset directly in 3D object space with zero UV seams.
func Bake3DAtlas(built *scenemodel.Built, opts Bake3DOptions) (*Bake3DResult, error) {
	if built == nil {
		return nil, errors.New("bake3d: nil built scene")
	}
	size := opts.Size
	if size == 0 {
		size = 1024
	}
	if !scenecore5.IsValidTextureSize(size) {
		return nil, fmt.Errorf("bake3d: size %d must be a power of two in 64..%d", size, scenecore3.MaxTextureSize)
	}
	margin := opts.Margin
	if margin == 0 && !opts.MarginSet {
		margin = scenesculpt.ColorTextureDilation
	}
	if margin < 0 || margin > 64 {
		return nil, fmt.Errorf("bake3d: margin must be in 0..64, got %d", margin)
	}
	scale := opts.Scale
	if scale == 0 {
		scale = 1.0
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		return nil, fmt.Errorf("bake3d: scale must be positive, got %v", scale)
	}
	tileSize := opts.TileSize
	if tileSize <= 0 {
		tileSize = scenelod.DefaultTileSize
	}

	isSmart := opts.SmartMaterial != ""
	if isSmart {
		if _, err := ParseSmartMaterialPreset(string(opts.SmartMaterial)); err != nil {
			return nil, fmt.Errorf("bake3d: %w", err)
		}
		if opts.Stack != nil {
			return nil, errors.New("bake3d: cannot combine SmartMaterial with Stack")
		}
	}

	// If triplanar mode (TextureStack or ProcTexPreset), synthesize the tileable 2D PBR maps once; a spatial graph instead evaluates at every texel's surface point.
	var triplanarSrc *sceneproctex.ProcTexResult
	var graph *graphBake
	var label string
	switch {
	case isSmart:
		label = string(opts.SmartMaterial)
	case opts.Stack != nil && opts.Stack.Spatial:
		graph = newGraphBake(opts.Stack, size, scale, opts.Seed, tileSize)
		label = opts.Stack.Name
	default:
		pOpts := sceneassembly.ProcTexOptions{
			Preset: opts.Preset,
			Stack:  opts.Stack,
			Size:   min(size, 1024),
			Seed:   opts.Seed,
			Scale:  1.0,
		}
		if pOpts.Stack == nil && pOpts.Preset == "" {
			pOpts.Preset = sceneproctex.PresetBrushedMetal
		}
		var err error
		triplanarSrc, err = SynthesizeProcTex(pOpts)
		if err != nil {
			return nil, fmt.Errorf("bake3d: synthesize triplanar source: %w", err)
		}
		label = triplanarSrc.Name
	}

	// Collect all visible parts, verify UVs, prepare normals/tangents and world-space positions.
	var parts []bake3DPart
	var meshes []render3d.Mesh
	var allTris [][3][3]float64
	globalMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	globalMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}

	for _, d := range built.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 {
				continue
			}
			if len(p.Mesh.UVs) != n {
				return nil, fmt.Errorf("bake3d: %s part %d has no UVs (%d UVs for %d vertices); UV0 coordinates are required for 3D atlas baking", d.Object, pi, len(p.Mesh.UVs), n)
			}
			if len(p.Mesh.Normals) != n {
				sceneassembly.EnsureFlatNormals(&p.Mesh)
			}
			if err := scenemesh.GltfTangents(&p.Mesh); err != nil {
				return nil, fmt.Errorf("bake3d: %s part %d tangents: %w", d.Object, pi, err)
			}

			pl := sceneassembly.NewBakePlacement(d, p, jms)
			mesh := p.Mesh
			world := pl.World
			if pl.PerVtx != nil {
				mesh = sceneassembly.RestPoseMesh(p.Mesh, pl.PerVtx)
				world = math3d.Mat4Identity()
			}
			nMat, hasNM := scenecore1.WorldNormalMatrix(world)
			detNeg := sceneassembly.Mat4LinearDet(world) < 0

			wPos := make([][3]float64, n)
			wNorm := make([][3]float64, n)
			var oPos, oNorm [][3]float64
			if graph != nil {
				oPos, oNorm = make([][3]float64, n), make([][3]float64, n)
				for i := range n {
					p, nl := mesh.Positions[i], mesh.Normals[i]
					oPos[i] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
					oNorm[i] = [3]float64{float64(nl.X), float64(nl.Y), float64(nl.Z)}
				}
			}
			for i := range n {
				wpV := world.TransformPoint(mesh.Positions[i])
				wp := [3]float64{float64(wpV.X), float64(wpV.Y), float64(wpV.Z)}
				wPos[i] = wp
				for a := range 3 {
					globalMin[a] = min(globalMin[a], wp[a])
					globalMax[a] = max(globalMax[a], wp[a])
				}
				nl := [3]float64{float64(mesh.Normals[i].X), float64(mesh.Normals[i].Y), float64(mesh.Normals[i].Z)}
				if hasNM {
					nl = scenecore1.MulMat3Vec(nMat, nl)
				}
				nl = scenesculpt.Unit3(nl)
				if scenecore3.Dot3(nl, nl) < 1e-12 {
					nl = [3]float64{0, 1, 0}
				}
				wNorm[i] = nl
			}

			if isSmart {
				scenecore2.ForEachTriangle(mesh, func(i0, i1, i2 int) {
					if detNeg {
						i1, i2 = i2, i1
					}
					allTris = append(allTris, [3][3]float64{wPos[i0], wPos[i1], wPos[i2]})
				})
			}

			parts = append(parts, bake3DPart{
				part:   p,
				mesh:   mesh,
				world:  world,
				nMat:   nMat,
				hasNM:  hasNM,
				detNeg: detNeg,
				wPos:   wPos,
				wNorm:  wNorm,
				oPos:   oPos,
				oNorm:  oNorm,
			})
			meshes = append(meshes, mesh)
		}
	}
	if len(parts) == 0 {
		return nil, errors.New("bake3d: model has no visible parts")
	}

	ext := scenecore3.Sub3(globalMax, globalMin)
	diagLen := max(math.Sqrt(scenecore3.Dot3(ext, ext)), 1e-4)
	center := [3]float64{
		0.5 * (globalMin[0] + globalMax[0]),
		0.5 * (globalMin[1] + globalMax[1]),
		0.5 * (globalMin[2] + globalMax[2]),
	}
	spanY := globalMax[1] - globalMin[1]

	// Precompute seamless welded vertex curvature and vertex AO for smart materials.
	if isSmart {
		aoSamples := opts.AOSamples
		if aoSamples <= 0 {
			aoSamples = 24
		}
		var bvh *scenecore7.SurfaceBVH
		if len(allTris) > 0 {
			bvh = scenecore8.NewSurfaceBVH(allTris)
		}
		aoEps := max(1e-4, diagLen*1e-4)
		aoDist := 0.25 * diagLen
		for i := range parts {
			pd := &parts[i]
			topo := scenevetclinic.BuildWeldedTopology(pd.wPos, pd.mesh, pd.detNeg)
			pd.curv = scenevetclinic.ComputeVertexCurvature(topo, len(pd.wPos))
			if bvh != nil {
				pd.ao = scenevetclinic.ComputeVertexAO(bvh, pd.wPos, pd.wNorm, topo, aoSamples, aoEps, aoDist, i)
			} else {
				pd.ao = make([]float64, len(pd.wPos))
				for vi := range pd.ao {
					pd.ao[vi] = 1.0
				}
			}
		}
	}

	owner, tris := scenesculpt.RasterizeAtlas(size, meshes)

	baseBuf := make([]float32, size*size*3)
	normBuf := make([]float32, size*size*3)
	ormBuf := make([]float32, size*size*3)
	var emisBuf []float32
	hasEmissive := !isSmart && (triplanarSrc != nil && triplanarSrc.Emissive != nil || graph != nil && opts.Stack.Emissive)
	if hasEmissive {
		emisBuf = make([]float32, size*size*3)
	}

	seedU64 := uint64(opts.Seed) ^ 0x9e3779b97f4a7c15
	// Smart material object-space normalization: 4 procedural units across the model's diagonal at scale=1.
	smartCoordScale := (4.0 * scale) / diagLen
	bumpEps := 0.004 * (4.0 * scale)
	bumpStrength := 0.35
	triFreq := scale / tileSize

	scenesculpt.Parallel(size, func(y int) {
		fs := float64(size)
		var sc *texScratch
		if graph != nil {
			sc = graph.ev.scratch()
		}
		for x := range size {
			o := y*size + x
			own := owner[o]
			if own == scenesculpt.AtlasUncovered {
				continue
			}
			var t scenesculpt.AtlasTri
			centroidOnly := false
			if own < 0 {
				t = tris[-own-2]
				centroidOnly = true
			} else {
				t = tris[own]
			}
			pd := &parts[t.Mesh]
			m := &pd.mesh

			var bw [3]float64
			if centroidOnly {
				bw = [3]float64{1.0 / 3.0, 1.0 / 3.0, 1.0 / 3.0}
			} else {
				px, py, area := scenesculpt.AtlasTriUV(fs, m, t)
				bw = sceneassembly.AtlasBaryClamped(px, py, area, float64(x)+0.5, float64(y)+0.5)
			}

			var posW, nrmW, tanL [3]float64
			var tw, curvVal, aoVal float64
			for k := range 3 {
				vi := t.Idx[k]
				w := bw[k]
				wp := pd.wPos[vi]
				wn := pd.wNorm[vi]
				posW[0] += w * wp[0]
				posW[1] += w * wp[1]
				posW[2] += w * wp[2]
				nrmW[0] += w * wn[0]
				nrmW[1] += w * wn[1]
				nrmW[2] += w * wn[2]
				if vi < len(m.Tangents) {
					tg := m.Tangents[vi]
					tanL[0] += w * float64(tg.X)
					tanL[1] += w * float64(tg.Y)
					tanL[2] += w * float64(tg.Z)
					tw += w * float64(tg.W)
				}
				if isSmart {
					curvVal += w * pd.curv[vi]
					aoVal += w * pd.ao[vi]
				}
			}
			nrmW = scenesculpt.Unit3(nrmW)
			if scenecore3.Dot3(nrmW, nrmW) < 1e-12 {
				nrmW = [3]float64{0, 1, 0}
			}

			// Reconstruct orthonormal world-space tangent frame (T, B, N).
			tanW := sceneassembly.MulLinearMat4Vec(pd.world, tanL)
			tt := scenecore3.Sub3(tanW, scenesculpt.Scale3(nrmW, scenecore3.Dot3(nrmW, tanW)))
			if scenecore3.Dot3(tt, tt) > 1e-12 {
				tt = scenesculpt.Unit3(tt)
			} else {
				tt, _ = scenesculpt.OrthoBasis(nrmW)
			}
			bt := scenecore3.Cross3(nrmW, tt)
			signW := tw
			if pd.detNeg {
				signW = -signW
			}
			if signW < 0 {
				bt = scenesculpt.Scale3(bt, -1)
			}

			if isSmart {
				// Normalized height H in [0, 1] and upward slope S = clamp(N.Y, 0, 1).
				hNorm := 0.5
				if spanY > 1e-12 {
					hNorm = scenesculpt.ClampF64((posW[1]-globalMin[1])/spanY, 0, 1)
				}
				slope := scenesculpt.ClampF64(nrmW[1], 0, 1)

				p3 := [3]float64{
					(posW[0] - center[0]) * smartCoordScale,
					(posW[1] - center[1]) * smartCoordScale,
					(posW[2] - center[2]) * smartCoordScale,
				}
				s0 := evalSmartMaterial(opts.SmartMaterial, p3, hNorm, slope, curvVal, aoVal, seedU64)

				// Seamless 3D micro-bump normal via finite differences along tangent T and bitangent B.
				pT := [3]float64{p3[0] + bumpEps*tt[0], p3[1] + bumpEps*tt[1], p3[2] + bumpEps*tt[2]}
				pB := [3]float64{p3[0] + bumpEps*bt[0], p3[1] + bumpEps*bt[1], p3[2] + bumpEps*bt[2]}
				sT := evalSmartMaterial(opts.SmartMaterial, pT, hNorm, slope, curvVal, aoVal, seedU64)
				sB := evalSmartMaterial(opts.SmartMaterial, pB, hNorm, slope, curvVal, aoVal, seedU64)
				dHdT := (sT.height - s0.height) / bumpEps * bumpStrength
				dHdB := (sB.height - s0.height) / bumpEps * bumpStrength
				tn := scenesculpt.Unit3([3]float64{-dHdT, -dHdB, 1.0})

				baseBuf[3*o] = float32(s0.colorLin[0])
				baseBuf[3*o+1] = float32(s0.colorLin[1])
				baseBuf[3*o+2] = float32(s0.colorLin[2])
				normBuf[3*o] = float32(tn[0])
				normBuf[3*o+1] = float32(tn[1])
				normBuf[3*o+2] = float32(tn[2])
				ormBuf[3*o] = float32(s0.ao)
				ormBuf[3*o+1] = float32(s0.roughness)
				ormBuf[3*o+2] = float32(s0.metallic)
			} else if graph != nil {
				sp := pd.point(t.Idx, bw, nrmW)
				surf, tn := graph.texel(sc, &sp, tt, bt)
				for k := range 3 {
					baseBuf[3*o+k] = float32(surf.ColorLin[k])
					normBuf[3*o+k] = float32(tn[k])
				}
				ormBuf[3*o] = 1
				ormBuf[3*o+1] = float32(scenesculpt.ClampF64(surf.Roughness, 0.04, 1))
				ormBuf[3*o+2] = float32(scenesculpt.ClampF64(surf.Metallic, 0, 1))
				if hasEmissive {
					for k := range 3 {
						emisBuf[3*o+k] = float32(surf.EmissiveLin[k])
					}
				}
			} else {
				colLin, tn, orm, emisLin := sampleTriplanarSurface(triplanarSrc, posW, nrmW, tt, bt, triFreq)
				baseBuf[3*o] = float32(colLin[0])
				baseBuf[3*o+1] = float32(colLin[1])
				baseBuf[3*o+2] = float32(colLin[2])
				normBuf[3*o] = float32(tn[0])
				normBuf[3*o+1] = float32(tn[1])
				normBuf[3*o+2] = float32(tn[2])
				ormBuf[3*o] = float32(orm[0])
				ormBuf[3*o+1] = float32(orm[1])
				ormBuf[3*o+2] = float32(orm[2])
				if hasEmissive {
					emisBuf[3*o] = float32(emisLin[0])
					emisBuf[3*o+1] = float32(emisLin[1])
					emisBuf[3*o+2] = float32(emisLin[2])
				}
			}
		}
	})

	// Compute deterministic coverage and mean PBR stats before dilation.
	covered := 0
	var sumAO, sumRough, sumMetal float64
	for o, own := range owner {
		if own == scenesculpt.AtlasUncovered {
			continue
		}
		covered++
		sumAO += float64(ormBuf[3*o])
		sumRough += float64(ormBuf[3*o+1])
		sumMetal += float64(ormBuf[3*o+2])
	}
	meanAO, meanRough, meanMetal := 1.0, 0.5, 0.0
	if covered > 0 {
		inv := 1.0 / float64(covered)
		meanAO = math.Round(sumAO*inv*1e4) / 1e4
		meanRough = math.Round(sumRough*inv*1e4) / 1e4
		meanMetal = math.Round(sumMetal*inv*1e4) / 1e4
	}

	baseImg, _ := sceneassembly.FinishSRGBAtlasPair(size, baseBuf, owner, margin, false)
	normImg, _ := sceneassembly.FinishNormalAtlasPair(size, normBuf, owner, margin, false)
	ormImg, _ := sceneassembly.FinishLinearAtlasPair(size, ormBuf, owner, [3]float64{1, 0.5, 0}, margin, false)
	var emisImg *image.NRGBA
	if hasEmissive {
		emisImg, _, _ = sceneassembly.FinishEmissiveAtlasPair(size, emisBuf, owner, margin, false)
	}

	return &Bake3DResult{
		ProcTexResult: &sceneproctex.ProcTexResult{
			Preset:        opts.Preset,
			Name:          label,
			Width:         size,
			Height:        size,
			Seed:          opts.Seed,
			BaseColor:     baseImg,
			Normal:        normImg,
			ORM:           ormImg,
			Emissive:      emisImg,
			MeanRoughness: meanRough,
			MeanMetallic:  meanMetal,
			MeanAO:        meanAO,
		},
		SmartMaterial: opts.SmartMaterial,
		UVCoverage:    math.Round(float64(covered)/float64(size*size)*1e4) / 1e4,
		Covered:       covered,
		Margin:        margin,
	}, nil
}
