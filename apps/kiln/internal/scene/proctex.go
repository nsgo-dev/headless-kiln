package scene

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"runtime"
	"slices"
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
	PresetBrick        ProcTexPreset = "brick"
	PresetTiles        ProcTexPreset = "tiles"
	PresetPlanks       ProcTexPreset = "planks"
	PresetCobblestone  ProcTexPreset = "cobblestone"
	PresetMetalPlate   ProcTexPreset = "metal-plate"
	PresetStylizedFlat ProcTexPreset = "stylized-flat"
	PresetStylizedToon ProcTexPreset = "stylized-toon"
)

var procTexPresets = []ProcTexPreset{
	PresetBrushedMetal, PresetPaintedMetal, PresetLeather, PresetWood, PresetFabric, PresetStone,
	PresetBrick, PresetTiles, PresetPlanks, PresetCobblestone, PresetMetalPlate, PresetStylizedFlat, PresetStylizedToon,
}

// ProcTexPresets returns the canonical ordered list of built-in procedural PBR preset names.
func ProcTexPresets() []string {
	out := make([]string, len(procTexPresets))
	for i, p := range procTexPresets {
		out[i] = string(p)
	}
	return out
}

// ParseProcTexPreset validates and normalizes a procedural PBR preset name.
func ParseProcTexPreset(name string) (ProcTexPreset, error) {
	p := ProcTexPreset(strings.ToLower(strings.TrimSpace(name)))
	if slices.Contains(procTexPresets, p) {
		return p, nil
	}
	return "", fmt.Errorf("unknown procedural material preset %q (valid: %s)", name, strings.Join(ProcTexPresets(), ", "))
}

// MaxTextureSize is the largest side of a synthesized texture: 4096, the 2D texture size every WebGL 2 and OpenGL ES 3.0 device NSGo Game targets supports in practice.
const MaxTextureSize = 4096

// IsValidTextureSize reports whether n is a power of two from 64 to MaxTextureSize, one side of a synthesized texture.
func IsValidTextureSize(n int) bool {
	return n >= 64 && n <= MaxTextureSize && n&(n-1) == 0
}

// ParseTextureSize parses a texture size written N (square) or WxH, each side a power of two from 64 to MaxTextureSize.
func ParseTextureSize(s string) (w, h int, err error) {
	ws, hs, wide := strings.Cut(strings.ToLower(strings.TrimSpace(s)), "x")
	w, err1 := strconv.Atoi(ws)
	h, err2 := w, error(nil)
	if wide {
		h, err2 = strconv.Atoi(hs)
	}
	if err1 != nil || err2 != nil || !IsValidTextureSize(w) || !IsValidTextureSize(h) {
		return 0, 0, fmt.Errorf("size must be N or WxH with powers of two from 64 to %d, got %q", MaxTextureSize, s)
	}
	return w, h, nil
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
	// Stack, when set, is synthesized instead of Preset; BaseColor, Roughness and Metallic apply to presets only.
	Stack *TextureStack
	// Size is the output width in texels, and its height unless Height is set (a power of two in 64..4096; default the stack's size, else the input mask size, else 512).
	Size int
	// Height, when set, is the output height in texels (a power of two in 64..4096), for a non-square texture.
	Height int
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
	Preset ProcTexPreset
	// Name is the preset's name or the stack's.
	Name string
	// Width and Height are the maps' size in texels.
	Width, Height int
	Seed          int64
	BaseColor     *image.NRGBA // sRGB albedo
	Normal        *image.NRGBA // glTF +Y tangent-space normal map (RNM-blended with BaseNormalMap if provided)
	ORM           *image.NRGBA // Linear packed R=AO, G=Roughness, B=Metallic
	// HeightMap is the stack's height field, normalized to its full 16-bit range.
	HeightMap *image.Gray16
	// Emissive is the sRGB emission map, nil when the stack gives off no light.
	Emissive      *image.NRGBA
	MeanRoughness float64
	MeanMetallic  float64
	MeanAO        float64
	MeanWear      float64
	MeanGrime     float64
	// Strips are a trim sheet's bands, top first.
	Strips []TrimStrip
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
	chip           bool // edge wear chips through to a recessed substrate instead of polishing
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
			chip:           true,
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
	case PresetBrick:
		return presetSpec{
			baseColor:      [3]float64{0.55, 0.24, 0.16},
			secondaryColor: [3]float64{0.72, 0.69, 0.63},
			grimeColor:     [3]float64{0.16, 0.13, 0.11},
			roughMin:       0.72,
			roughMax:       0.95,
			wearRoughness:  0.80,
			bumpStrength:   1.0,
			edgeWear:       0.30,
			creviceGrime:   0.50,
		}, nil
	case PresetTiles:
		return presetSpec{
			baseColor:      [3]float64{0.86, 0.85, 0.82},
			secondaryColor: [3]float64{0.42, 0.41, 0.39},
			grimeColor:     [3]float64{0.18, 0.17, 0.16},
			roughMin:       0.12,
			roughMax:       0.90,
			wearRoughness:  0.30,
			bumpStrength:   0.8,
			edgeWear:       0.20,
			creviceGrime:   0.45,
		}, nil
	case PresetPlanks:
		return presetSpec{
			baseColor:      [3]float64{0.60, 0.42, 0.26},
			secondaryColor: [3]float64{0.36, 0.23, 0.13},
			grimeColor:     [3]float64{0.12, 0.09, 0.06},
			roughMin:       0.45,
			roughMax:       0.75,
			wearRoughness:  0.38,
			bumpStrength:   0.8,
			edgeWear:       0.30,
			creviceGrime:   0.40,
		}, nil
	case PresetCobblestone:
		return presetSpec{
			baseColor:      [3]float64{0.50, 0.49, 0.46},
			secondaryColor: [3]float64{0.30, 0.26, 0.21},
			grimeColor:     [3]float64{0.14, 0.12, 0.10},
			roughMin:       0.70,
			roughMax:       0.95,
			wearRoughness:  0.60,
			bumpStrength:   1.2,
			edgeWear:       0.30,
			creviceGrime:   0.55,
		}, nil
	case PresetMetalPlate:
		return presetSpec{
			baseColor:      [3]float64{0.55, 0.57, 0.60},
			secondaryColor: [3]float64{0.82, 0.84, 0.86},
			grimeColor:     [3]float64{0.14, 0.14, 0.15},
			roughMin:       0.30,
			roughMax:       0.55,
			metallic:       0.90,
			wearRoughness:  0.20,
			wearMetallic:   0.95,
			bumpStrength:   0.7,
			edgeWear:       0.40,
			creviceGrime:   0.45,
		}, nil
	case PresetStylizedFlat:
		return presetSpec{
			baseColor:      [3]float64{0.36, 0.55, 0.42},
			secondaryColor: [3]float64{0.62, 0.80, 0.60},
			grimeColor:     [3]float64{0.16, 0.25, 0.20},
			roughMin:       0.90,
			roughMax:       0.90,
			wearRoughness:  0.90,
			bumpStrength:   0.5,
		}, nil
	case PresetStylizedToon:
		return presetSpec{
			baseColor:      [3]float64{0.85, 0.45, 0.30},
			secondaryColor: [3]float64{0.98, 0.80, 0.55},
			grimeColor:     [3]float64{0.35, 0.12, 0.10},
			roughMin:       0.85,
			roughMax:       0.85,
			wearRoughness:  0.85,
			bumpStrength:   0.3,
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
	return SynthesizeProcTexCtx(context.Background(), opts)
}

// SynthesizeProcTexCtx is SynthesizeProcTex that stops promptly when ctx is cancelled.
func SynthesizeProcTexCtx(ctx context.Context, opts ProcTexOptions) (*ProcTexResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if opts.Stack != nil && opts.Stack.IsTrimSheet() {
		return synthesizeTrimSheet(ctx, opts)
	}
	var preset ProcTexPreset
	var spec presetSpec
	if opts.Stack != nil {
		spec = opts.Stack.spec
	} else {
		var err error
		if preset, err = ParseProcTexPreset(string(opts.Preset)); err != nil {
			return nil, err
		}
		if spec, err = defaultPresetSpec(preset); err != nil {
			return nil, err
		}
	}

	w, h := opts.Size, opts.Height
	if w == 0 && opts.Stack != nil {
		w, h = opts.Stack.Size[0], opts.Stack.Size[1]
	}
	if w == 0 {
		for _, img := range []image.Image{opts.AOMap, opts.CurvatureMap, opts.BaseNormalMap, opts.BaseColorMap} {
			if img != nil {
				b := img.Bounds()
				if IsValidTextureSize(b.Dx()) && IsValidTextureSize(b.Dy()) {
					w, h = b.Dx(), b.Dy()
					break
				}
			}
		}
		if w == 0 {
			w = 512
		}
	}
	if h == 0 {
		h = w
	}
	if !IsValidTextureSize(w) || !IsValidTextureSize(h) {
		return nil, fmt.Errorf("proctex: size must be powers of two in 64..%d, got %dx%d", MaxTextureSize, w, h)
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
	stack := opts.Stack
	if stack == nil {
		var err error
		if stack, err = presetStack(preset, spec); err != nil {
			return nil, err
		}
	}
	ev := newTexEval(stack, w, h, scaleFactor, opts.Seed)

	secLin := srgbVecToLinear(spec.secondaryColor)
	grimeLin := srgbVecToLinear(spec.grimeColor)

	seed := uint64(opts.Seed+stack.Seed) ^ 0x9e3779b97f4a7c15
	total := w * h

	heights := make([]float64, total)
	var aoVals []float64
	if stack.occlusion > 0 {
		aoVals = make([]float64, total)
	}
	var emisImg *image.NRGBA
	if stack.emissive {
		emisImg = image.NewNRGBA(image.Rect(0, 0, w, h))
	}
	baseImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	ormImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	workers := min(runtime.GOMAXPROCS(0), h)
	if workers < 1 {
		workers = 1
	}

	type rowStats struct {
		rough, metal, ao, wear, grime float64
	}
	stats := make([]rowStats, workers)

	// Pass 1: Evaluate procedural surface, height field, BaseColor, and ORM per texel.
	var wg sync.WaitGroup
	rowsPerWorker := (h + workers - 1) / workers
	// Wear and grime noise keep round blobs on a non-square texture, as the stack's cells do.
	wearP, grimeP := maxInt(1, int(math.Round(8*scaleFactor))), maxInt(1, int(math.Round(10*scaleFactor)))
	for wi := 0; wi < workers; wi++ {
		y0 := wi * rowsPerWorker
		y1 := min(y0+rowsPerWorker, h)
		if y0 >= y1 {
			continue
		}
		wg.Add(1)
		go func(wid, startY, endY int) {
			defer wg.Done()
			var st rowStats
			sc := ev.scratch()
			var surf texelSurface
			invW, invH := 1.0/float64(w), 1.0/float64(h)
			for y := startY; y < endY; y++ {
				if ctx.Err() != nil {
					return
				}
				v := (float64(y) + 0.5) * invH
				for x := 0; x < w; x++ {
					u := (float64(x) + 0.5) * invW

					// Sample optional baked masks.
					ao := 1.0
					if opts.AOMap != nil {
						ao = sampleGray(opts.AOMap, x, y, w, h)
					}
					curv := 0.5
					if opts.CurvatureMap != nil {
						curv = sampleGray(opts.CurvatureMap, x, y, w, h)
					}

					// Evaluate the layer stack in periodic UV space.
					ev.texel(&ev.full, sc, x, y, u, v, &surf)

					// If a baked BaseColorMap is provided, modulate it by the procedural variation ratio
					// around the preset base color so baked surface colors are preserved with procedural detail.
					colLin := surf.colorLin
					if opts.BaseColorMap != nil {
						bakedLin := sampleSRGBLinear(opts.BaseColorMap, x, y, w, h)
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
							wearNoise := periodicFBMAniso(u, v, wearP*ev.ax, wearP*ev.ay, 4, seed^0x51a7b3c9)
							if spec.chip {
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
						if spec.chip {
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
							grimeNoise := periodicFBMAniso(u, v, grimeP*ev.ax, grimeP*ev.ay, 3, seed^0x77c1d4e2)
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

					idx := y*w + x
					heights[idx] = height
					if aoVals != nil {
						aoVals[idx] = aoClamped
					}
					if emisImg != nil {
						emisImg.Pix[4*idx+0] = linearFloatToSRGBByte(surf.emissiveLin[0])
						emisImg.Pix[4*idx+1] = linearFloatToSRGBByte(surf.emissiveLin[1])
						emisImg.Pix[4*idx+2] = linearFloatToSRGBByte(surf.emissiveLin[2])
						emisImg.Pix[4*idx+3] = 255
					}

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
		}(wi, y0, y1)
	}
	wg.Wait()

	// Pass 2: Compute tangent-space micro-normal from periodic height derivatives,
	// optionally blended onto BaseNormalMap via Reoriented Normal Mapping (RNM).
	// Scale bump derivative relative to resolution so visual relief stays consistent across sizes.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	gradScale := spec.bumpStrength * (float64(min(w, h)) / 256.0) * 1.6
	for wi := 0; wi < workers; wi++ {
		y0 := wi * rowsPerWorker
		y1 := min(y0+rowsPerWorker, h)
		if y0 >= y1 {
			continue
		}
		wg.Add(1)
		go func(startY, endY int) {
			defer wg.Done()
			mx, my := w-1, h-1 // both are powers of two
			for y := startY; y < endY; y++ {
				if ctx.Err() != nil {
					return
				}
				ym := (y - 1) & my
				yp := (y + 1) & my
				rowM := ym * w
				rowC := y * w
				rowP := yp * w
				for x := 0; x < w; x++ {
					xm := (x - 1) & mx
					xp := (x + 1) & mx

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
						baseN := sampleNormal(opts.BaseNormalMap, x, y, w, h)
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
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var sumRough, sumMetal, sumAO, sumWear, sumGrime float64
	for _, st := range stats {
		sumRough += st.rough
		sumMetal += st.metal
		sumAO += st.ao
		sumWear += st.wear
		sumGrime += st.grime
	}

	// The stack's own occlusion darkens hollows of its height field on top of any baked AO.
	if aoVals != nil {
		_, cavity := ev.curvatureMaps(heights)
		sumAO = 0
		for i, ao := range aoVals {
			ao *= 1 - stack.occlusion*cavity[i]
			ormImg.Pix[4*i] = uint8(math.Round(ao * 255.0))
			sumAO += ao
		}
	}

	heightImg := image.NewGray16(image.Rect(0, 0, w, h))
	for i, h := range normalizedHeight(heights) {
		v := uint16(math.Round(h * 65535))
		heightImg.Pix[2*i] = uint8(v >> 8)
		heightImg.Pix[2*i+1] = uint8(v)
	}

	invTotal := 1.0 / float64(total)
	name := string(preset)
	if opts.Stack != nil {
		name = opts.Stack.Name
	}
	return &ProcTexResult{
		Preset:        preset,
		Name:          name,
		Width:         w,
		Height:        h,
		Seed:          opts.Seed,
		BaseColor:     baseImg,
		Normal:        normImg,
		ORM:           ormImg,
		HeightMap:     heightImg,
		Emissive:      emisImg,
		MeanRoughness: math.Round(sumRough*invTotal*1e4) / 1e4,
		MeanMetallic:  math.Round(sumMetal*invTotal*1e4) / 1e4,
		MeanAO:        math.Round(sumAO*invTotal*1e4) / 1e4,
		MeanWear:      math.Round(sumWear*invTotal*1e4) / 1e4,
		MeanGrime:     math.Round(sumGrime*invTotal*1e4) / 1e4,
	}, nil
}

type texelSurface struct {
	colorLin    [3]float64
	emissiveLin [3]float64
	roughness   float64
	metallic    float64
	height      float64
	detailTone  float64 // [-1, 1] relative luminance shift for modulating baked BaseColorMap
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
		name = res.Name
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
	var emisTex *scenemodel.Texture
	if res.Emissive != nil {
		emisTex = &scenemodel.Texture{
			Name:    name + "_emissive",
			Image:   res.Emissive,
			Sampler: sampler,
			Mipmaps: true,
		}
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if emisTex != nil {
				p.Material.EmissiveTexture = emisTex
				p.Material.Emissive = math3d.Vec3{X: 1, Y: 1, Z: 1}
			}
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

// FormatProcTexMaterialYAML returns a standard NSGo Game *.material.yaml referencing the synthesized PBR maps; emissiveRel is "" for a material that gives off no light. NSGo Game materials take no height map, so the height map is not referenced. A non-nil triplanar is the repeats per object-space metre along U and V of an object-space triplanar projection (uv.triplanar), which reads no mesh UVs.
func FormatProcTexMaterialYAML(name, baseColorRel, normalRel, ormRel, emissiveRel string, repeat bool, triplanar *[2]float64) string {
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
	if emissiveRel != "" {
		// A strength makes NSGo Game emit the map at full white; without one the map is multiplied by no emission.
		fmt.Fprintf(&b, "emissiveMap:\n")
		fmt.Fprintf(&b, "  texture: %q\n", emissiveRel)
		fmt.Fprintf(&b, "  strength: 1\n")
	}
	if repeat {
		fmt.Fprintf(&b, "repeat: true\n")
	}
	if triplanar != nil {
		fmt.Fprintf(&b, "uv:\n")
		fmt.Fprintf(&b, "  triplanar: true\n")
		fmt.Fprintf(&b, "  scale: [%s, %s]\n", strconv.FormatFloat(triplanar[0], 'g', 6, 64), strconv.FormatFloat(triplanar[1], 'g', 6, 64))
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
	return periodicVoronoiAniso(u, v, period, period, seed)
}

// periodicVoronoiAniso is periodicVoronoi with px cells across U and py down V.
func periodicVoronoiAniso(u, v float64, px, py int, seed uint64) (f1, edgeDist, cellHash float64) {
	px, py = max(px, 1), max(py, 1)
	fx := u * float64(px)
	fy := v * float64(py)
	cx := int(math.Floor(fx))
	cy := int(math.Floor(fy))

	d1 := 1e9
	d2 := 1e9
	bestHash := 0.5
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			nx := cx + dx
			ny := cy + dy
			wx := modInt(nx, px)
			wy := modInt(ny, py)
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

func samplePixelRGBA(img image.Image, x, y, tw, th int) [4]float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return [4]float64{1, 1, 1, 1}
	}
	if w == tw && h == th {
		return colorToNormRGBA(img.At(b.Min.X+x, b.Min.Y+y))
	}
	// Bilinear sampling when mask resolution differs from the target's.
	fx := (float64(x)+0.5)*float64(w)/float64(tw) - 0.5
	fy := (float64(y)+0.5)*float64(h)/float64(th) - 0.5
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

func sampleGray(img image.Image, x, y, tw, th int) float64 {
	rgba := samplePixelRGBA(img, x, y, tw, th)
	return rgba[0]
}

func sampleNormal(img image.Image, x, y, tw, th int) [3]float64 {
	rgba := samplePixelRGBA(img, x, y, tw, th)
	return unit3([3]float64{
		rgba[0]*2.0 - 1.0,
		rgba[1]*2.0 - 1.0,
		rgba[2]*2.0 - 1.0,
	})
}

func sampleSRGBLinear(img image.Image, x, y, tw, th int) [3]float64 {
	rgba := samplePixelRGBA(img, x, y, tw, th)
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
