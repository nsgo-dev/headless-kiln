package scene

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// ProcTexPreset identifies a built-in deterministic procedural PBR surface preset.
type ProcTexPreset string

const (
	PresetBrushedMetal ProcTexPreset = "brushed-metal"
	PresetPaintedMetal ProcTexPreset = "painted-metal"
	PresetLeather      ProcTexPreset = "leather"
	PresetWood         ProcTexPreset = "wood"
	PresetFabric       ProcTexPreset = "fabric"
	PresetStone        ProcTexPreset = "stone"
)

// ProcTexPresets returns the canonical ordered list of built-in procedural PBR preset names.
func ProcTexPresets() []string {
	return []string{
		string(PresetBrushedMetal),
		string(PresetPaintedMetal),
		string(PresetLeather),
		string(PresetWood),
		string(PresetFabric),
		string(PresetStone),
	}
}

// ParseProcTexPreset validates and normalizes a procedural PBR preset name.
func ParseProcTexPreset(name string) (ProcTexPreset, error) {
	switch ProcTexPreset(strings.ToLower(strings.TrimSpace(name))) {
	case PresetBrushedMetal:
		return PresetBrushedMetal, nil
	case PresetPaintedMetal:
		return PresetPaintedMetal, nil
	case PresetLeather:
		return PresetLeather, nil
	case PresetWood:
		return PresetWood, nil
	case PresetFabric:
		return PresetFabric, nil
	case PresetStone:
		return PresetStone, nil
	default:
		return "", fmt.Errorf("unknown procedural material preset %q (valid: %s)", name, strings.Join(ProcTexPresets(), ", "))
	}
}

// ParseHexColorRGB parses a CSS hex color (#rgb or #rrggbb) into sRGB components in [0, 1].
func ParseHexColorRGB(s string) ([3]float64, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	switch len(raw) {
	case 3:
		r, err1 := strconv.ParseUint(raw[0:1]+raw[0:1], 16, 8)
		g, err2 := strconv.ParseUint(raw[1:2]+raw[1:2], 16, 8)
		b, err3 := strconv.ParseUint(raw[2:3]+raw[2:3], 16, 8)
		if err1 != nil || err2 != nil || err3 != nil {
			return [3]float64{}, fmt.Errorf("invalid hex color %q", s)
		}
		return [3]float64{float64(r) / 255.0, float64(g) / 255.0, float64(b) / 255.0}, nil
	case 6:
		r, err1 := strconv.ParseUint(raw[0:2], 16, 8)
		g, err2 := strconv.ParseUint(raw[2:4], 16, 8)
		b, err3 := strconv.ParseUint(raw[4:6], 16, 8)
		if err1 != nil || err2 != nil || err3 != nil {
			return [3]float64{}, fmt.Errorf("invalid hex color %q", s)
		}
		return [3]float64{float64(r) / 255.0, float64(g) / 255.0, float64(b) / 255.0}, nil
	default:
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #rrggbb or #rgb)", s)
	}
}

// ProcTexOptions configures deterministic procedural PBR texture synthesis.
type ProcTexOptions struct {
	// Preset selects one of the built-in procedural PBR surface definitions.
	Preset ProcTexPreset
	// Size is the output width and height in texels (power of two in 64..2048; default 512, or input mask size if 0).
	Size int
	// Seed offsets all deterministic procedural hashes.
	Seed int64
	// Scale multiplies the tiling frequency of the procedural pattern (> 0, default 1.0).
	Scale float64
	// BaseColor optionally overrides the preset's primary sRGB color ([0, 1]).
	BaseColor *[3]float64
	// SecondaryColor optionally overrides the preset's secondary / wear substrate sRGB color ([0, 1]).
	SecondaryColor *[3]float64
	// GrimeColor optionally overrides the preset's crevice dirt/grime sRGB color ([0, 1]).
	GrimeColor *[3]float64
	// Roughness optionally overrides the preset's [min, max] roughness range in [0, 1].
	Roughness *[2]float64
	// Metallic optionally overrides the preset's base metallic factor in [0, 1].
	Metallic *float64
	// BumpStrength optionally overrides the preset's micro-normal bump strength (>= 0).
	BumpStrength *float64
	// EdgeWear optionally overrides curvature-driven edge wear intensity in [0, 1].
	EdgeWear *float64
	// CreviceGrime optionally overrides AO/cavity-driven crevice grime intensity in [0, 1].
	CreviceGrime *float64
	// WearRoughness optionally overrides the exposed wear substrate roughness in [0, 1].
	WearRoughness *float64
	// WearMetallic optionally overrides the exposed wear substrate metallic in [0, 1].
	WearMetallic *float64

	// Optional baked input masks (sampled per texel; bilinearly resampled if dimensions differ).
	AOMap         image.Image
	CurvatureMap  image.Image
	BaseNormalMap image.Image
	BaseColorMap  image.Image
}

// ProcTexResult holds the synthesized deterministic PBR maps and summary statistics.
type ProcTexResult struct {
	Preset        ProcTexPreset
	Size          int
	Seed          int64
	BaseColor     *image.NRGBA // sRGB albedo
	Normal        *image.NRGBA // glTF +Y tangent-space normal map (RNM-blended with BaseNormalMap if provided)
	ORM           *image.NRGBA // Linear packed R=AO, G=Roughness, B=Metallic
	MeanRoughness float64
	MeanMetallic  float64
	MeanAO        float64
	MeanWear      float64
	MeanGrime     float64
}

type presetSpec struct {
	baseColor      [3]float64 // sRGB [0,1]
	secondaryColor [3]float64 // sRGB [0,1] (bare metal for painted-metal, grain/highlight for others)
	grimeColor     [3]float64 // sRGB [0,1]
	roughMin       float64
	roughMax       float64
	metallic       float64
	wearRoughness  float64
	wearMetallic   float64
	bumpStrength   float64
	edgeWear       float64
	creviceGrime   float64
}

func defaultPresetSpec(p ProcTexPreset) (presetSpec, error) {
	switch p {
	case PresetBrushedMetal:
		return presetSpec{
			baseColor:      [3]float64{0.72, 0.75, 0.78},
			secondaryColor: [3]float64{0.88, 0.90, 0.93},
			grimeColor:     [3]float64{0.18, 0.19, 0.21},
			roughMin:       0.20,
			roughMax:       0.40,
			metallic:       0.94,
			wearRoughness:  0.14,
			wearMetallic:   0.98,
			bumpStrength:   0.35,
			edgeWear:       0.35,
			creviceGrime:   0.30,
		}, nil
	case PresetPaintedMetal:
		return presetSpec{
			baseColor:      [3]float64{0.23, 0.36, 0.48},
			secondaryColor: [3]float64{0.74, 0.77, 0.80},
			grimeColor:     [3]float64{0.15, 0.13, 0.11},
			roughMin:       0.32,
			roughMax:       0.48,
			metallic:       0.05,
			wearRoughness:  0.22,
			wearMetallic:   0.92,
			bumpStrength:   0.45,
			edgeWear:       0.75,
			creviceGrime:   0.50,
		}, nil
	case PresetLeather:
		return presetSpec{
			baseColor:      [3]float64{0.42, 0.27, 0.16},
			secondaryColor: [3]float64{0.58, 0.40, 0.25},
			grimeColor:     [3]float64{0.14, 0.09, 0.06},
			roughMin:       0.45,
			roughMax:       0.74,
			metallic:       0.0,
			wearRoughness:  0.34,
			wearMetallic:   0.0,
			bumpStrength:   0.85,
			edgeWear:       0.40,
			creviceGrime:   0.35,
		}, nil
	case PresetWood:
		return presetSpec{
			baseColor:      [3]float64{0.52, 0.35, 0.21},
			secondaryColor: [3]float64{0.28, 0.17, 0.09},
			grimeColor:     [3]float64{0.15, 0.11, 0.07},
			roughMin:       0.42,
			roughMax:       0.76,
			metallic:       0.0,
			wearRoughness:  0.36,
			wearMetallic:   0.0,
			bumpStrength:   0.55,
			edgeWear:       0.30,
			creviceGrime:   0.35,
		}, nil
	case PresetFabric:
		return presetSpec{
			baseColor:      [3]float64{0.30, 0.36, 0.44},
			secondaryColor: [3]float64{0.44, 0.50, 0.58},
			grimeColor:     [3]float64{0.14, 0.16, 0.19},
			roughMin:       0.78,
			roughMax:       0.96,
			metallic:       0.0,
			wearRoughness:  0.88,
			wearMetallic:   0.0,
			bumpStrength:   0.75,
			edgeWear:       0.20,
			creviceGrime:   0.30,
		}, nil
	case PresetStone:
		return presetSpec{
			baseColor:      [3]float64{0.51, 0.50, 0.47},
			secondaryColor: [3]float64{0.68, 0.66, 0.62},
			grimeColor:     [3]float64{0.21, 0.21, 0.17},
			roughMin:       0.72,
			roughMax:       0.95,
			metallic:       0.0,
			wearRoughness:  0.65,
			wearMetallic:   0.0,
			bumpStrength:   1.0,
			edgeWear:       0.35,
			creviceGrime:   0.50,
		}, nil
	default:
		return presetSpec{}, fmt.Errorf("unknown procedural material preset %q", p)
	}
}

// BlendNormalsRNM combines a base tangent-space normal with a detail tangent-space normal
// using Reoriented Normal Mapping (RNM, Barré-Brisebois & Hill). Both inputs and output
// are unit vectors in glTF tangent space (+Z pointing outward from the surface).
func BlendNormalsRNM(base, detail [3]float64) [3]float64 {
	b := unit3(base)
	d := unit3(detail)
	t := [3]float64{b[0], b[1], b[2] + 1.0}
	u := [3]float64{-d[0], -d[1], d[2]}
	if t[2] <= 1e-6 {
		return d
	}
	k := (t[0]*u[0] + t[1]*u[1] + t[2]*u[2]) / t[2]
	r := [3]float64{
		t[0]*k - u[0],
		t[1]*k - u[1],
		t[2]*k - u[2],
	}
	return unit3(r)
}

// SynthesizeProcTex generates deterministic, seamlessly tileable procedural PBR maps
// (BaseColor sRGB PNG, glTF +Y tangent-space Normal PNG, and packed linear ORM PNG)
// optionally modulated by baked AO, Curvature, Normal, and BaseColor input maps.
func SynthesizeProcTex(opts ProcTexOptions) (*ProcTexResult, error) {
	preset, err := ParseProcTexPreset(string(opts.Preset))
	if err != nil {
		return nil, err
	}
	spec, err := defaultPresetSpec(preset)
	if err != nil {
		return nil, err
	}

	size := opts.Size
	if size == 0 {
		for _, img := range []image.Image{opts.AOMap, opts.CurvatureMap, opts.BaseNormalMap, opts.BaseColorMap} {
			if img != nil {
				b := img.Bounds()
				if IsValidBakeSize(b.Dx()) && b.Dx() == b.Dy() {
					size = b.Dx()
					break
				}
			}
		}
		if size == 0 {
			size = 512
		}
	}
	if !IsValidBakeSize(size) {
		return nil, fmt.Errorf("proctex: size must be a power of two in 64..2048, got %d", size)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = 1.0
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		return nil, fmt.Errorf("proctex: scale must be positive, got %v", scale)
	}
	// Quantize frequency multiplier to integer >= 1 for periodic noise calls where needed,
	// while keeping smooth scaling via period scaling.
	scaleFactor := max(scale, 0.125)

	if opts.BaseColor != nil {
		spec.baseColor = clampRGB(*opts.BaseColor)
	}
	if opts.SecondaryColor != nil {
		spec.secondaryColor = clampRGB(*opts.SecondaryColor)
	}
	if opts.GrimeColor != nil {
		spec.grimeColor = clampRGB(*opts.GrimeColor)
	}
	if opts.Roughness != nil {
		r0 := clampF64(opts.Roughness[0], 0, 1)
		r1 := clampF64(opts.Roughness[1], 0, 1)
		if r0 > r1 {
			r0, r1 = r1, r0
		}
		spec.roughMin, spec.roughMax = r0, r1
	}
	if opts.Metallic != nil {
		spec.metallic = clampF64(*opts.Metallic, 0, 1)
	}
	if opts.BumpStrength != nil {
		if math.IsNaN(*opts.BumpStrength) || math.IsInf(*opts.BumpStrength, 0) || *opts.BumpStrength < 0 {
			return nil, fmt.Errorf("proctex: bump strength must be non-negative, got %v", *opts.BumpStrength)
		}
		spec.bumpStrength = *opts.BumpStrength
	}
	if opts.EdgeWear != nil {
		spec.edgeWear = clampF64(*opts.EdgeWear, 0, 1)
	}
	if opts.CreviceGrime != nil {
		spec.creviceGrime = clampF64(*opts.CreviceGrime, 0, 1)
	}
	if opts.WearRoughness != nil {
		spec.wearRoughness = clampF64(*opts.WearRoughness, 0, 1)
	}
	if opts.WearMetallic != nil {
		spec.wearMetallic = clampF64(*opts.WearMetallic, 0, 1)
	}

	baseLin := srgbVecToLinear(spec.baseColor)
	secLin := srgbVecToLinear(spec.secondaryColor)
	grimeLin := srgbVecToLinear(spec.grimeColor)

	seed := uint64(opts.Seed) ^ 0x9e3779b97f4a7c15
	total := size * size

	heights := make([]float64, total)
	baseImg := image.NewNRGBA(image.Rect(0, 0, size, size))
	ormImg := image.NewNRGBA(image.Rect(0, 0, size, size))
	normImg := image.NewNRGBA(image.Rect(0, 0, size, size))

	workers := min(runtime.GOMAXPROCS(0), size)
	if workers < 1 {
		workers = 1
	}

	type rowStats struct {
		rough, metal, ao, wear, grime float64
	}
	stats := make([]rowStats, workers)

	// Pass 1: Evaluate procedural surface, height field, BaseColor, and ORM per texel.
	var wg sync.WaitGroup
	rowsPerWorker := (size + workers - 1) / workers
	for w := 0; w < workers; w++ {
		y0 := w * rowsPerWorker
		y1 := min(y0+rowsPerWorker, size)
		if y0 >= y1 {
			continue
		}
		wg.Add(1)
		go func(wid, startY, endY int) {
			defer wg.Done()
			var st rowStats
			invSize := 1.0 / float64(size)
			for y := startY; y < endY; y++ {
				v := (float64(y) + 0.5) * invSize
				for x := 0; x < size; x++ {
					u := (float64(x) + 0.5) * invSize

					// Sample optional baked masks.
					ao := 1.0
					if opts.AOMap != nil {
						ao = sampleGray(opts.AOMap, x, y, size)
					}
					curv := 0.5
					if opts.CurvatureMap != nil {
						curv = sampleGray(opts.CurvatureMap, x, y, size)
					}

					// Evaluate preset pattern in periodic UV space.
					surf := evalPresetTexel(preset, u, v, scaleFactor, seed, baseLin, secLin, spec)

					// If a baked BaseColorMap is provided, modulate it by the procedural variation ratio
					// around the preset base color so baked surface colors are preserved with procedural detail.
					colLin := surf.colorLin
					if opts.BaseColorMap != nil {
						bakedLin := sampleSRGBLinear(opts.BaseColorMap, x, y, size)
						// Mix baked color with procedural tonal detail (value variation around neutral).
						detailShift := surf.detailTone // in [-1, 1]
						factor := clampF64(1.0+detailShift*0.22, 0.5, 1.5)
						colLin = [3]float64{
							clampF64(bakedLin[0]*factor, 0, 1),
							clampF64(bakedLin[1]*factor, 0, 1),
							clampF64(bakedLin[2]*factor, 0, 1),
						}
					}

					rough := surf.roughness
					metal := surf.metallic
					height := surf.height

					// Curvature-driven edge wear (convex edges: curv > 0.5).
					wearMask := 0.0
					if spec.edgeWear > 0 && opts.CurvatureMap != nil {
						convex := clampF64((curv-0.5)*2.0, 0, 1)
						if convex > 0.01 {
							wearNoise := periodicFBM(u, v, maxInt(1, int(math.Round(8*scaleFactor))), 4, seed^0x51a7b3c9)
							if preset == PresetPaintedMetal {
								// Sharp paint-chipping threshold on convex edges.
								chipSignal := convex*(0.55+0.90*wearNoise) - 0.30
								wearMask = smoothstep(0.0, 0.22, chipSignal) * spec.edgeWear
							} else {
								wearMask = smoothstep(0.08, 0.78, convex*(0.65+0.60*wearNoise)) * spec.edgeWear
							}
						}
					}

					if wearMask > 0 {
						colLin = lerpRGB(colLin, secLin, wearMask)
						rough = lerpF64(rough, spec.wearRoughness, wearMask)
						metal = lerpF64(metal, spec.wearMetallic, wearMask)
						if preset == PresetPaintedMetal {
							// Chipped paint exposes slightly recessed bare metal substrate.
							height -= wearMask * 0.22
						} else {
							height += wearMask * 0.04
						}
					}

					// AO + concave-curvature crevice grime (low AO or curv < 0.5).
					grimeMask := 0.0
					if spec.creviceGrime > 0 && (opts.AOMap != nil || opts.CurvatureMap != nil) {
						occl := clampF64(1.0-ao, 0, 1)
						concave := clampF64((0.5-curv)*2.0, 0, 1)
						cavity := max(occl, concave*0.85)
						if cavity > 0.01 {
							grimeNoise := periodicFBM(u, v, maxInt(1, int(math.Round(10*scaleFactor))), 3, seed^0x77c1d4e2)
							grimeMask = clampF64(smoothstep(0.06, 0.72, cavity*(0.60+0.65*grimeNoise))*spec.creviceGrime, 0, 1)
						}
					}

					if grimeMask > 0 {
						colLin = lerpRGB(colLin, grimeLin, grimeMask)
						rough = lerpF64(rough, 0.93, grimeMask)
						metal = lerpF64(metal, 0.0, grimeMask*0.85)
					}

					rough = clampF64(rough, 0.04, 1.0)
					metal = clampF64(metal, 0.0, 1.0)
					aoClamped := clampF64(ao, 0.0, 1.0)

					idx := y*size + x
					heights[idx] = height

					// Encode BaseColor (sRGB).
					off := 4 * idx
					baseImg.Pix[off+0] = linearFloatToSRGBByte(colLin[0])
					baseImg.Pix[off+1] = linearFloatToSRGBByte(colLin[1])
					baseImg.Pix[off+2] = linearFloatToSRGBByte(colLin[2])
					baseImg.Pix[off+3] = 255

					// Encode ORM (linear: R=AO, G=Roughness, B=Metallic).
					ormImg.Pix[off+0] = uint8(math.Round(aoClamped * 255.0))
					ormImg.Pix[off+1] = uint8(math.Round(rough * 255.0))
					ormImg.Pix[off+2] = uint8(math.Round(metal * 255.0))
					ormImg.Pix[off+3] = 255

					st.rough += rough
					st.metal += metal
					st.ao += aoClamped
					st.wear += wearMask
					st.grime += grimeMask
				}
			}
			stats[wid] = st
		}(w, y0, y1)
	}
	wg.Wait()

	// Pass 2: Compute tangent-space micro-normal from periodic height derivatives,
	// optionally blended onto BaseNormalMap via Reoriented Normal Mapping (RNM).
	// Scale bump derivative relative to resolution so visual relief stays consistent across sizes.
	gradScale := spec.bumpStrength * (float64(size) / 256.0) * 1.6
	for w := 0; w < workers; w++ {
		y0 := w * rowsPerWorker
		y1 := min(y0+rowsPerWorker, size)
		if y0 >= y1 {
			continue
		}
		wg.Add(1)
		go func(startY, endY int) {
			defer wg.Done()
			mask := size - 1 // size is guaranteed power of two
			for y := startY; y < endY; y++ {
				ym := (y - 1) & mask
				yp := (y + 1) & mask
				rowM := ym * size
				rowC := y * size
				rowP := yp * size
				for x := 0; x < size; x++ {
					xm := (x - 1) & mask
					xp := (x + 1) & mask

					// Central differences in periodic texture space.
					// In glTF tangent space (+X right along +U, +Y up along -V, +Z out):
					dhdu := (heights[rowC+xp] - heights[rowC+xm]) * 0.5
					dhdv := (heights[rowP+x] - heights[rowM+x]) * 0.5

					// Normal = normalize(-dh/du * s, +dh/dv * s, 1) since V increases downward in image rows.
					detailN := unit3([3]float64{
						-dhdu * gradScale,
						dhdv * gradScale,
						1.0,
					})

					finalN := detailN
					if opts.BaseNormalMap != nil {
						baseN := sampleNormal(opts.BaseNormalMap, x, y, size)
						finalN = BlendNormalsRNM(baseN, detailN)
					}

					off := 4 * (rowC + x)
					normImg.Pix[off+0] = uint8(math.Round(clampF64(finalN[0]*0.5+0.5, 0, 1) * 255.0))
					normImg.Pix[off+1] = uint8(math.Round(clampF64(finalN[1]*0.5+0.5, 0, 1) * 255.0))
					normImg.Pix[off+2] = uint8(math.Round(clampF64(finalN[2]*0.5+0.5, 0, 1) * 255.0))
					normImg.Pix[off+3] = 255
				}
			}
		}(y0, y1)
	}
	wg.Wait()

	var sumRough, sumMetal, sumAO, sumWear, sumGrime float64
	for _, st := range stats {
		sumRough += st.rough
		sumMetal += st.metal
		sumAO += st.ao
		sumWear += st.wear
		sumGrime += st.grime
	}
	invTotal := 1.0 / float64(total)
	return &ProcTexResult{
		Preset:        preset,
		Size:          size,
		Seed:          opts.Seed,
		BaseColor:     baseImg,
		Normal:        normImg,
		ORM:           ormImg,
		MeanRoughness: math.Round(sumRough*invTotal*1e4) / 1e4,
		MeanMetallic:  math.Round(sumMetal*invTotal*1e4) / 1e4,
		MeanAO:        math.Round(sumAO*invTotal*1e4) / 1e4,
		MeanWear:      math.Round(sumWear*invTotal*1e4) / 1e4,
		MeanGrime:     math.Round(sumGrime*invTotal*1e4) / 1e4,
	}, nil
}

type texelSurface struct {
	colorLin   [3]float64
	roughness  float64
	metallic   float64
	height     float64
	detailTone float64 // [-1, 1] relative luminance shift for modulating baked BaseColorMap
}

func evalPresetTexel(preset ProcTexPreset, u, v, scale float64, seed uint64, baseLin, secLin [3]float64, spec presetSpec) texelSurface {
	switch preset {
	case PresetBrushedMetal:
		px := maxInt(2, int(math.Round(6*scale)))
		py := maxInt(16, int(math.Round(96*scale)))
		streaks := periodicFBMAniso(u, v, px, py, 3, seed^0x1111)
		fine := periodicValueNoiseAniso(u, v, maxInt(4, int(math.Round(12*scale))), maxInt(32, int(math.Round(192*scale))), seed^0x2222)
		anodize := periodicFBM(u, v, maxInt(2, int(math.Round(4*scale))), 2, seed^0x3333)
		pat := 0.58*streaks + 0.27*fine + 0.15*anodize
		col := lerpRGB(scaleRGB(baseLin, 0.88), scaleRGB(baseLin, 1.12), pat)
		rough := lerpF64(spec.roughMin, spec.roughMax, 1.0-0.65*streaks-0.35*fine)
		return texelSurface{
			colorLin:   clampRGB(col),
			roughness:  rough,
			metallic:   spec.metallic,
			height:     0.65*streaks + 0.35*fine,
			detailTone: (pat - 0.5) * 2.0,
		}

	case PresetPaintedMetal:
		peel := periodicFBM(u, v, maxInt(8, int(math.Round(24*scale))), 3, seed^0x4444)
		macro := periodicFBM(u, v, maxInt(2, int(math.Round(4*scale))), 2, seed^0x5555)
		col := lerpRGB(scaleRGB(baseLin, 0.93), scaleRGB(baseLin, 1.07), macro)
		rough := lerpF64(spec.roughMin, spec.roughMax, 0.6*peel+0.4*macro)
		return texelSurface{
			colorLin:   clampRGB(col),
			roughness:  rough,
			metallic:   spec.metallic,
			height:     0.55*peel + 0.15*macro,
			detailTone: (macro - 0.5) * 1.4,
		}

	case PresetLeather:
		cellP := maxInt(6, int(math.Round(18*scale)))
		f1, edge, cellH := periodicVoronoi(u, v, cellP, seed^0x6666)
		// Rounded pebble dome: high in cell interior, sharp crease along Voronoi edges.
		pebble := smoothstep(0.0, 0.22, edge) * (1.0 - 0.35*f1)
		micro := periodicFBM(u, v, maxInt(12, int(math.Round(36*scale))), 3, seed^0x7777)
		macro := periodicFBM(u, v, maxInt(2, int(math.Round(4*scale))), 2, seed^0x8888)
		tone := clampF64(0.55*pebble+0.25*cellH+0.20*macro, 0, 1)
		col := lerpRGB(scaleRGB(baseLin, 0.72), lerpRGB(baseLin, secLin, 0.55), tone)
		rough := lerpF64(spec.roughMin, spec.roughMax, 1.0-0.6*pebble+0.25*(micro-0.5))
		return texelSurface{
			colorLin:   clampRGB(col),
			roughness:  rough,
			metallic:   spec.metallic,
			height:     0.72*pebble + 0.18*micro + 0.10*macro,
			detailTone: (tone - 0.5) * 2.0,
		}

	case PresetWood:
		// Warped periodic wood rings + fine longitudinal grain fibers.
		warp := periodicFBM(u, v, maxInt(2, int(math.Round(4*scale))), 3, seed^0x9999)
		ringFreq := float64(maxInt(4, int(math.Round(10*scale))))
		// Periodic along both U and V: rings run along V with organic U-warping.
		phase := (u*ringFreq + (warp-0.5)*2.2) * 2.0 * math.Pi
		ring := 0.5 + 0.5*math.Sin(phase)
		ring = math.Pow(ring, 1.6) // sharper dark latewood bands
		fibers := periodicFBMAniso(u, v, maxInt(16, int(math.Round(64*scale))), maxInt(2, int(math.Round(6*scale))), 3, seed^0xaaaa)
		mixVal := clampF64(0.72*ring+0.28*fibers, 0, 1)
		col := lerpRGB(secLin, baseLin, mixVal)
		rough := lerpF64(spec.roughMin, spec.roughMax, 0.65*(1.0-ring)+0.35*fibers)
		return texelSurface{
			colorLin:   clampRGB(col),
			roughness:  rough,
			metallic:   spec.metallic,
			height:     0.55*ring + 0.45*fibers,
			detailTone: (mixVal - 0.5) * 2.0,
		}

	case PresetFabric:
		// Plain basket/twill weave: warp along U, weft along V.
		threads := float64(maxInt(8, int(math.Round(32*scale))))
		gu := u * threads
		gv := v * threads
		iu := int(math.Floor(gu))
		iv := int(math.Floor(gv))
		fu := gu - float64(iu)
		fv := gv - float64(iv)

		warpOver := ((iu + iv) & 1) == 0
		var threadH, threadMix float64
		if warpOver {
			// Warp thread passes over: arched across fu, gentle dip across fv.
			arch := math.Sin(fu * math.Pi)
			cross := 0.35 + 0.65*math.Sin(fv*math.Pi)
			threadH = arch * cross
			threadMix = 0.0
		} else {
			// Weft thread passes over.
			arch := math.Sin(fv * math.Pi)
			cross := 0.35 + 0.65*math.Sin(fu*math.Pi)
			threadH = arch * cross
			threadMix = 1.0
		}
		fuzz := periodicFBM(u, v, maxInt(16, int(math.Round(48*scale))), 3, seed^0xbbbb)
		col := lerpRGB(baseLin, secLin, 0.35*threadMix+0.45*threadH+0.20*fuzz)
		rough := lerpF64(spec.roughMin, spec.roughMax, 0.55*(1.0-threadH)+0.45*fuzz)
		return texelSurface{
			colorLin:   clampRGB(col),
			roughness:  rough,
			metallic:   spec.metallic,
			height:     0.80*threadH + 0.20*fuzz,
			detailTone: (threadH - 0.5) * 1.6,
		}

	default: // PresetStone
		fbm := periodicFBM(u, v, maxInt(4, int(math.Round(8*scale))), 5, seed^0xcccc)
		_, crackEdge, cellH := periodicVoronoi(u, v, maxInt(4, int(math.Round(10*scale))), seed^0xdddd)
		pits := periodicFBM(u, v, maxInt(16, int(math.Round(32*scale))), 3, seed^0xeeee)
		crack := 1.0 - smoothstep(0.0, 0.08, crackEdge)
		fleck := smoothstep(0.62, 0.85, cellH*0.5+pits*0.5)
		col := lerpRGB(scaleRGB(baseLin, 0.78), scaleRGB(baseLin, 1.15), fbm)
		col = lerpRGB(col, secLin, fleck*0.45)
		col = scaleRGB(col, 1.0-0.38*crack)
		height := 0.55*fbm + 0.30*pits - 0.35*crack
		rough := lerpF64(spec.roughMin, spec.roughMax, 0.50*(1.0-fbm)+0.30*pits+0.20*crack)
		return texelSurface{
			colorLin:   clampRGB(col),
			roughness:  rough,
			metallic:   spec.metallic,
			height:     height,
			detailTone: (fbm - 0.5) * 2.0,
		}
	}
}

// ApplyProcTexToBuilt assigns res's BaseColor, Normal, and packed ORM textures to every drawable part
// in b (optionally regenerating glTF tangents on parts with UVs). If repeat is true, textures use
// repeating linear samplers; otherwise clamped linear samplers.
func ApplyProcTexToBuilt(b *scenemodel.Built, res *ProcTexResult, name string, repeat bool) error {
	if b == nil {
		return errors.New("proctex: nil built scene")
	}
	if res == nil {
		return errors.New("proctex: nil procedural texture result")
	}
	if name == "" {
		name = string(res.Preset)
	}
	sampler := render3d.SamplerLinearClamp()
	if repeat {
		sampler = render3d.SamplerLinearRepeat()
	}
	baseTex := &scenemodel.Texture{
		Name:    name + "_baseColor",
		Image:   res.BaseColor,
		Sampler: sampler,
		Mipmaps: true,
	}
	normTex := &scenemodel.Texture{
		Name:    name + "_normal",
		Image:   res.Normal,
		Sampler: sampler,
		Mipmaps: true,
	}
	ormTex := &scenemodel.Texture{
		Name:    name + "_orm",
		Image:   res.ORM,
		Sampler: sampler,
		Mipmaps: true,
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			p.Material.BaseColorTexture = baseTex
			p.Material.BaseColor = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
			p.Material.NormalTexture = normTex
			p.Material.NormalScale = 1
			p.Material.MetallicRoughnessTexture = ormTex
			p.Material.RoughnessTexture = nil
			p.Material.Roughness = 1
			p.Material.Metallic = 1
			p.Material.OcclusionTexture = ormTex
			p.Material.OcclusionStrength = 1
			p.VertexColors = nil
			p.Mesh.Colors = nil
			if len(p.Mesh.UVs) == len(p.Mesh.Positions) && len(p.Mesh.Positions) > 0 {
				_ = gltfTangents(&p.Mesh)
			}
		}
	}
	return nil
}

// FormatProcTexMaterialYAML returns a standard NSGo Game *.material.yaml referencing the synthesized PBR maps.
func FormatProcTexMaterialYAML(name, baseColorRel, normalRel, ormRel string, repeat bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "type: material\n")
	fmt.Fprintf(&b, "version: 1\n")
	if name != "" {
		fmt.Fprintf(&b, "name: %q\n", name)
	}
	fmt.Fprintf(&b, "baseColor: '#ffffff'\n")
	fmt.Fprintf(&b, "texture: %q\n", baseColorRel)
	fmt.Fprintf(&b, "roughness: 1\n")
	fmt.Fprintf(&b, "metallic: 1\n")
	if normalRel != "" {
		fmt.Fprintf(&b, "normalMap:\n")
		fmt.Fprintf(&b, "  texture: %q\n", normalRel)
		fmt.Fprintf(&b, "  scale: 1\n")
	}
	if ormRel != "" {
		fmt.Fprintf(&b, "ormMap: %q\n", ormRel)
	}
	if repeat {
		fmt.Fprintf(&b, "repeat: true\n")
	}
	return b.String()
}

// --- Deterministic periodic 2D noise and Voronoi primitives ---

func hash2D(ix, iy int, seed uint64) float64 {
	h := splitmix64(uint64(int64(ix))*0x9e3779b185ebca87 ^ uint64(int64(iy))*0xc2b2ae3d27d4eb4f ^ seed)
	return float64(h>>11) * (1.0 / (1 << 53))
}

func modInt(a, n int) int {
	r := a % n
	if r < 0 {
		r += n
	}
	return r
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func fade5(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func smoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := clampF64((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func lerpF64(a, b, t float64) float64 {
	return a + (b-a)*t
}

func periodicValueNoiseAniso(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	fx := u * float64(px)
	fy := v * float64(py)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fade5(fx - float64(x0))
	ty := fade5(fy - float64(y0))

	ix0 := modInt(x0, px)
	ix1 := modInt(x0+1, px)
	iy0 := modInt(y0, py)
	iy1 := modInt(y0+1, py)

	c00 := hash2D(ix0, iy0, seed)
	c10 := hash2D(ix1, iy0, seed)
	c01 := hash2D(ix0, iy1, seed)
	c11 := hash2D(ix1, iy1, seed)

	return lerpF64(lerpF64(c00, c10, tx), lerpF64(c01, c11, tx), ty)
}

func periodicFBMAniso(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 0.5
	for i := 0; i < octaves; i++ {
		sum += amp * periodicValueNoiseAniso(u, v, px<<i, py<<i, seed+uint64(i)*0x100000001b3)
		norm += amp
		amp *= 0.5
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func periodicFBM(u, v float64, period, octaves int, seed uint64) float64 {
	return periodicFBMAniso(u, v, period, period, octaves, seed)
}

// periodicVoronoi evaluates a seamlessly tileable 2D Voronoi field of period cells per UV unit,
// returning (f1, edgeDist = f2 - f1, cellHash).
func periodicVoronoi(u, v float64, period int, seed uint64) (f1, edgeDist, cellHash float64) {
	if period < 1 {
		period = 1
	}
	fx := u * float64(period)
	fy := v * float64(period)
	cx := int(math.Floor(fx))
	cy := int(math.Floor(fy))

	d1 := 1e9
	d2 := 1e9
	bestHash := 0.5
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			nx := cx + dx
			ny := cy + dy
			wx := modInt(nx, period)
			wy := modInt(ny, period)
			jx := hash2D(wx, wy, seed^0x13579bdf)
			jy := hash2D(wx, wy, seed^0x2468ace1)
			px := float64(nx) + 0.15 + 0.70*jx
			py := float64(ny) + 0.15 + 0.70*jy
			ddx := px - fx
			ddy := py - fy
			dist := math.Sqrt(ddx*ddx + ddy*ddy)
			if dist < d1 {
				d2 = d1
				d1 = dist
				bestHash = hash2D(wx, wy, seed^0xfeedface)
			} else if dist < d2 {
				d2 = dist
			}
		}
	}
	return clampF64(d1, 0, 1), clampF64(d2-d1, 0, 1), bestHash
}

// --- Image sampling and color helpers ---

func samplePixelRGBA(img image.Image, x, y, targetSize int) [4]float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return [4]float64{1, 1, 1, 1}
	}
	if w == targetSize && h == targetSize {
		return colorToNormRGBA(img.At(b.Min.X+x, b.Min.Y+y))
	}
	// Bilinear sampling when mask resolution differs from targetSize.
	fx := (float64(x)+0.5)*float64(w)/float64(targetSize) - 0.5
	fy := (float64(y)+0.5)*float64(h)/float64(targetSize) - 0.5
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)
	cx0 := clampInt(x0, 0, w-1)
	cx1 := clampInt(x0+1, 0, w-1)
	cy0 := clampInt(y0, 0, h-1)
	cy1 := clampInt(y0+1, 0, h-1)
	c00 := colorToNormRGBA(img.At(b.Min.X+cx0, b.Min.Y+cy0))
	c10 := colorToNormRGBA(img.At(b.Min.X+cx1, b.Min.Y+cy0))
	c01 := colorToNormRGBA(img.At(b.Min.X+cx0, b.Min.Y+cy1))
	c11 := colorToNormRGBA(img.At(b.Min.X+cx1, b.Min.Y+cy1))
	var out [4]float64
	for i := 0; i < 4; i++ {
		out[i] = lerpF64(lerpF64(c00[i], c10[i], tx), lerpF64(c01[i], c11[i], tx), ty)
	}
	return out
}

func colorToNormRGBA(c color.Color) [4]float64 {
	n := color.NRGBAModel.Convert(c).(color.NRGBA)
	return [4]float64{
		float64(n.R) / 255.0,
		float64(n.G) / 255.0,
		float64(n.B) / 255.0,
		float64(n.A) / 255.0,
	}
}

func sampleGray(img image.Image, x, y, targetSize int) float64 {
	rgba := samplePixelRGBA(img, x, y, targetSize)
	return rgba[0]
}

func sampleNormal(img image.Image, x, y, targetSize int) [3]float64 {
	rgba := samplePixelRGBA(img, x, y, targetSize)
	return unit3([3]float64{
		rgba[0]*2.0 - 1.0,
		rgba[1]*2.0 - 1.0,
		rgba[2]*2.0 - 1.0,
	})
}

func sampleSRGBLinear(img image.Image, x, y, targetSize int) [3]float64 {
	rgba := samplePixelRGBA(img, x, y, targetSize)
	return srgbVecToLinear([3]float64{rgba[0], rgba[1], rgba[2]})
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampRGB(c [3]float64) [3]float64 {
	return [3]float64{clampF64(c[0], 0, 1), clampF64(c[1], 0, 1), clampF64(c[2], 0, 1)}
}

func lerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{lerpF64(a[0], b[0], t), lerpF64(a[1], b[1], t), lerpF64(a[2], b[2], t)}
}

func scaleRGB(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func srgbFloatToLinear(c float64) float64 {
	c = clampF64(c, 0, 1)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func srgbVecToLinear(c [3]float64) [3]float64 {
	return [3]float64{srgbFloatToLinear(c[0]), srgbFloatToLinear(c[1]), srgbFloatToLinear(c[2])}
}

func linearFloatToSRGBByte(c float64) uint8 {
	c = clampF64(c, 0, 1)
	var s float64
	if c <= 0.0031308 {
		s = c * 12.92
	} else {
		s = 1.055*math.Pow(c, 1.0/2.4) - 0.055
	}
	return uint8(math.Round(clampF64(s, 0, 1) * 255.0))
}
