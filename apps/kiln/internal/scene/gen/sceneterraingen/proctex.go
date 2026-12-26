package sceneterraingen

import (
	"context"
	"fmt"
	"image"
	"math"
	"runtime"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// SynthesizeProcTex generates deterministic, seamlessly tileable procedural PBR maps
// (BaseColor sRGB PNG, glTF +Y tangent-space Normal PNG, and packed linear ORM PNG)
// optionally modulated by baked AO, Curvature, Normal, and BaseColor input maps.
func SynthesizeProcTex(opts sceneassembly.ProcTexOptions) (*sceneproctex.ProcTexResult, error) {
	return SynthesizeProcTexCtx(context.Background(), opts)
}

// SynthesizeProcTexCtx is SynthesizeProcTex that stops promptly when ctx is cancelled.
func SynthesizeProcTexCtx(ctx context.Context, opts sceneassembly.ProcTexOptions) (*sceneproctex.ProcTexResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if opts.Stack != nil && opts.Stack.IsTrimSheet() {
		return synthesizeTrimSheet(ctx, opts)
	}
	if opts.Stack != nil && opts.Stack.Spatial {
		return nil, fmt.Errorf("proctex: texture graph %q samples position or normal, which a flat tile has not; bake it onto a model with kiln texture -bake-3d, or export it with -mtlx", opts.Stack.Name)
	}
	if opts.OwnRelief && opts.AOMap == nil && opts.CurvatureMap == nil {
		opts.OwnRelief = false
		plain, err := SynthesizeProcTexCtx(ctx, opts)
		if err != nil {
			return nil, err
		}
		opts.CurvatureMap = reliefCurvature(plain.HeightMap)
		zero := 0.0
		if opts.EdgeWear == nil {
			opts.EdgeWear = &zero
		}
		if opts.CreviceGrime == nil {
			opts.CreviceGrime = &zero
		}
	}
	var preset sceneproctex.ProcTexPreset
	var spec sceneproctex.PresetSpec
	if opts.Stack != nil {
		spec = opts.Stack.Spec
	} else {
		var err error
		if preset, err = sceneproctex.ParseProcTexPreset(string(opts.Preset)); err != nil {
			return nil, err
		}
		if spec, err = sceneproctex.DefaultPresetSpec(preset); err != nil {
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
				if scenecore5.IsValidTextureSize(b.Dx()) && scenecore5.IsValidTextureSize(b.Dy()) {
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
	if !scenecore5.IsValidTextureSize(w) || !scenecore5.IsValidTextureSize(h) {
		return nil, fmt.Errorf("proctex: size must be powers of two in 64..%d, got %dx%d", scenecore3.MaxTextureSize, w, h)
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
		spec.BaseColor = sceneproctex.ClampRGB(*opts.BaseColor)
	}
	if opts.SecondaryColor != nil {
		spec.SecondaryColor = sceneproctex.ClampRGB(*opts.SecondaryColor)
	}
	if opts.GrimeColor != nil {
		spec.GrimeColor = sceneproctex.ClampRGB(*opts.GrimeColor)
	}
	if opts.Roughness != nil {
		r0 := scenesculpt.ClampF64(opts.Roughness[0], 0, 1)
		r1 := scenesculpt.ClampF64(opts.Roughness[1], 0, 1)
		if r0 > r1 {
			r0, r1 = r1, r0
		}
		spec.RoughMin, spec.RoughMax = r0, r1
	}
	if opts.Metallic != nil {
		spec.Metallic = scenesculpt.ClampF64(*opts.Metallic, 0, 1)
	}
	if opts.BumpStrength != nil {
		if math.IsNaN(*opts.BumpStrength) || math.IsInf(*opts.BumpStrength, 0) || *opts.BumpStrength < 0 {
			return nil, fmt.Errorf("proctex: bump strength must be non-negative, got %v", *opts.BumpStrength)
		}
		spec.BumpStrength = *opts.BumpStrength
	}
	if opts.EdgeWear != nil {
		spec.EdgeWear = scenesculpt.ClampF64(*opts.EdgeWear, 0, 1)
	}
	if opts.CreviceGrime != nil {
		spec.CreviceGrime = scenesculpt.ClampF64(*opts.CreviceGrime, 0, 1)
	}
	if opts.WearRoughness != nil {
		spec.WearRoughness = scenesculpt.ClampF64(*opts.WearRoughness, 0, 1)
	}
	if opts.WearMetallic != nil {
		spec.WearMetallic = scenesculpt.ClampF64(*opts.WearMetallic, 0, 1)
	}
	stack := opts.Stack
	if stack == nil {
		var err error
		if stack, err = sceneassembly.PresetStack(preset, spec); err != nil {
			return nil, err
		}
	}
	ev := newTexEval(stack, w, h, scaleFactor, opts.Seed)

	secLin := sceneproctex.SrgbVecToLinear(spec.SecondaryColor)
	grimeLin := sceneproctex.SrgbVecToLinear(spec.GrimeColor)

	seed := uint64(opts.Seed+stack.Seed) ^ 0x9e3779b97f4a7c15
	total := w * h

	heights := make([]float64, total)
	var aoVals []float64
	if stack.Occlusion > 0 {
		aoVals = make([]float64, total)
	}
	var emisImg *image.NRGBA
	if stack.Emissive {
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
	wearP, grimeP := sceneproctex.MaxInt(1, int(math.Round(8*scaleFactor))), sceneproctex.MaxInt(1, int(math.Round(10*scaleFactor)))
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
			var surf sceneproctex.TexelSurface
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
						ao = sceneproctex.SampleGray(opts.AOMap, x, y, w, h)
					}
					curv := 0.5
					if opts.CurvatureMap != nil {
						curv = sceneproctex.SampleGray(opts.CurvatureMap, x, y, w, h)
					}

					// Evaluate the layer stack in periodic UV space.
					ev.texel(&ev.full, sc, x, y, u, v, &surf)

					// If a baked BaseColorMap is provided, modulate it by the procedural variation ratio
					// around the preset base color so baked surface colors are preserved with procedural detail.
					colLin := surf.ColorLin
					if opts.BaseColorMap != nil {
						bakedLin := sceneproctex.SampleSRGBLinear(opts.BaseColorMap, x, y, w, h)
						// Mix baked color with procedural tonal detail (value variation around neutral).
						detailShift := surf.DetailTone // in [-1, 1]
						factor := scenesculpt.ClampF64(1.0+detailShift*0.22, 0.5, 1.5)
						colLin = [3]float64{
							scenesculpt.ClampF64(bakedLin[0]*factor, 0, 1),
							scenesculpt.ClampF64(bakedLin[1]*factor, 0, 1),
							scenesculpt.ClampF64(bakedLin[2]*factor, 0, 1),
						}
					}

					rough := surf.Roughness
					metal := surf.Metallic
					height := surf.Height

					// Curvature-driven edge wear (convex edges: curv > 0.5).
					wearMask := 0.0
					if spec.EdgeWear > 0 && opts.CurvatureMap != nil {
						convex := scenesculpt.ClampF64((curv-0.5)*2.0, 0, 1)
						if convex > 0.01 {
							wearNoise := sceneproctex.PeriodicFBMAniso(u, v, wearP*ev.ax, wearP*ev.ay, 4, seed^0x51a7b3c9)
							if spec.Chip {
								// Sharp paint-chipping threshold on convex edges.
								chipSignal := convex*(0.55+0.90*wearNoise) - 0.30
								wearMask = sceneproctex.Smoothstep(0.0, 0.22, chipSignal) * spec.EdgeWear
							} else {
								wearMask = sceneproctex.Smoothstep(0.08, 0.78, convex*(0.65+0.60*wearNoise)) * spec.EdgeWear
							}
						}
					}

					if wearMask > 0 {
						colLin = sceneproctex.LerpRGB(colLin, secLin, wearMask)
						rough = sceneproctex.LerpF64(rough, spec.WearRoughness, wearMask)
						metal = sceneproctex.LerpF64(metal, spec.WearMetallic, wearMask)
						if spec.Chip {
							// Chipped paint exposes slightly recessed bare metal substrate.
							height -= wearMask * 0.22
						} else {
							height += wearMask * 0.04
						}
					}

					// AO + concave-curvature crevice grime (low AO or curv < 0.5).
					grimeMask := 0.0
					if spec.CreviceGrime > 0 && (opts.AOMap != nil || opts.CurvatureMap != nil) {
						occl := scenesculpt.ClampF64(1.0-ao, 0, 1)
						concave := scenesculpt.ClampF64((0.5-curv)*2.0, 0, 1)
						cavity := max(occl, concave*0.85)
						if cavity > 0.01 {
							grimeNoise := sceneproctex.PeriodicFBMAniso(u, v, grimeP*ev.ax, grimeP*ev.ay, 3, seed^0x77c1d4e2)
							grimeMask = scenesculpt.ClampF64(sceneproctex.Smoothstep(0.06, 0.72, cavity*(0.60+0.65*grimeNoise))*spec.CreviceGrime, 0, 1)
						}
					}

					if grimeMask > 0 {
						colLin = sceneproctex.LerpRGB(colLin, grimeLin, grimeMask)
						rough = sceneproctex.LerpF64(rough, 0.93, grimeMask)
						metal = sceneproctex.LerpF64(metal, 0.0, grimeMask*0.85)
					}

					rough = scenesculpt.ClampF64(rough, 0.04, 1.0)
					metal = scenesculpt.ClampF64(metal, 0.0, 1.0)
					aoClamped := scenesculpt.ClampF64(ao, 0.0, 1.0)

					idx := y*w + x
					heights[idx] = height
					if aoVals != nil {
						aoVals[idx] = aoClamped
					}
					if emisImg != nil {
						emisImg.Pix[4*idx+0] = sceneproctex.LinearFloatToSRGBByte(surf.EmissiveLin[0])
						emisImg.Pix[4*idx+1] = sceneproctex.LinearFloatToSRGBByte(surf.EmissiveLin[1])
						emisImg.Pix[4*idx+2] = sceneproctex.LinearFloatToSRGBByte(surf.EmissiveLin[2])
						emisImg.Pix[4*idx+3] = 255
					}

					// Encode BaseColor (sRGB).
					off := 4 * idx
					baseImg.Pix[off+0] = sceneproctex.LinearFloatToSRGBByte(colLin[0])
					baseImg.Pix[off+1] = sceneproctex.LinearFloatToSRGBByte(colLin[1])
					baseImg.Pix[off+2] = sceneproctex.LinearFloatToSRGBByte(colLin[2])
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
	gradScale := spec.BumpStrength * (float64(min(w, h)) / 256.0) * 1.6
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
					detailN := scenesculpt.Unit3([3]float64{
						-dhdu * gradScale,
						dhdv * gradScale,
						1.0,
					})

					finalN := detailN
					if opts.BaseNormalMap != nil {
						baseN := sceneproctex.SampleNormal(opts.BaseNormalMap, x, y, w, h)
						finalN = sceneproctex.BlendNormalsRNM(baseN, detailN)
					}

					off := 4 * (rowC + x)
					normImg.Pix[off+0] = uint8(math.Round(scenesculpt.ClampF64(finalN[0]*0.5+0.5, 0, 1) * 255.0))
					normImg.Pix[off+1] = uint8(math.Round(scenesculpt.ClampF64(finalN[1]*0.5+0.5, 0, 1) * 255.0))
					normImg.Pix[off+2] = uint8(math.Round(scenesculpt.ClampF64(finalN[2]*0.5+0.5, 0, 1) * 255.0))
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
			ao *= 1 - stack.Occlusion*cavity[i]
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
	return &sceneproctex.ProcTexResult{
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

// reliefCurvature is the curvature map of a tiling height map, mid-grey on flat ground.
func reliefCurvature(height *image.Gray16) *image.Gray16 {
	b := height.Bounds()
	h := make([]float64, b.Dx()*b.Dy())
	for i := range h {
		h[i] = float64(uint16(height.Pix[2*i])<<8|uint16(height.Pix[2*i+1])) / 65535
	}
	curv, _ := (&texEval{w: b.Dx(), h: b.Dy()}).curvatureMaps(h)
	out := image.NewGray16(b)
	for i, c := range curv {
		v := uint16(math.Round(c * 65535))
		out.Pix[2*i], out.Pix[2*i+1] = uint8(v>>8), uint8(v)
	}
	return out
}
