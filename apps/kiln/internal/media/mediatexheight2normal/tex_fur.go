package mediatexheight2normal

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexFurMode names a procedural animal fur or wool synthesis mode.
type TexFurMode string

const (
	TexFurPelt    TexFurMode = "pelt"
	TexFurTiger   TexFurMode = "tiger"
	TexFurLeopard TexFurMode = "leopard"
	TexFurWool    TexFurMode = "wool"
)

// TexFurPreset names a coat or fleece color palette preset for procedural fur synthesis.
type TexFurPreset string

const (
	TexFurTimberWolf   TexFurPreset = "timber-wolf"
	TexFurGrizzlyBrown TexFurPreset = "grizzly-brown"
	TexFurArcticWhite  TexFurPreset = "arctic-white"
	TexFurBengalOrange TexFurPreset = "bengal-orange"
	TexFurSavannaGold  TexFurPreset = "savanna-gold"
	TexFurCreamWool    TexFurPreset = "cream-wool"
)

const (
	DefaultTexFurMode    = TexFurPelt
	DefaultTexFurPreset  = TexFurTimberWolf
	DefaultTexFurWidth   = 512
	DefaultTexFurHeight  = 512
	MinTexFurDim         = 32
	MaxTexFurDim         = 4096
	DefaultTexFurScale   = 8
	MinTexFurScale       = 2
	MaxTexFurScale       = 32
	DefaultTexFurDensity = 0.75
	MinTexFurDensity     = 0.1
	MaxTexFurDensity     = 1.0
	DefaultTexFurWave    = 0.35
	MinTexFurWave        = 0.0
	MaxTexFurWave        = 1.0
	DefaultTexFurSeed    = int64(1)
)

const tfurTwoPi = 2.0 * math.Pi

// ListTexFurModes returns all supported texfur mode names in canonical order.
func ListTexFurModes() []string {
	return []string{
		string(TexFurPelt),
		string(TexFurTiger),
		string(TexFurLeopard),
		string(TexFurWool),
	}
}

// ParseTexFurMode validates and normalizes a texfur mode name.
func ParseTexFurMode(raw string) (TexFurMode, error) {
	m := TexFurMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexFurPelt, TexFurTiger, TexFurLeopard, TexFurWool:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex fur mode %q (want %s)", raw, strings.Join(ListTexFurModes(), ", "))
	}
}

// ListTexFurPresets returns all supported texfur preset names in canonical order.
func ListTexFurPresets() []string {
	return []string{
		string(TexFurTimberWolf),
		string(TexFurGrizzlyBrown),
		string(TexFurArcticWhite),
		string(TexFurBengalOrange),
		string(TexFurSavannaGold),
		string(TexFurCreamWool),
	}
}

// ParseTexFurPreset validates and normalizes a texfur preset name.
func ParseTexFurPreset(raw string) (TexFurPreset, error) {
	p := TexFurPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexFurTimberWolf, TexFurGrizzlyBrown, TexFurArcticWhite, TexFurBengalOrange, TexFurSavannaGold, TexFurCreamWool:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex fur preset %q (want %s)", raw, strings.Join(ListTexFurPresets(), ", "))
	}
}

// TexFurOptions configures GenerateTexFur and GenerateTexFurFile.
// Zero-value fields use defaults (except Wave, where 0.0 is a valid straight-strand setting).
type TexFurOptions struct {
	Width     int
	Height    int
	Mode      TexFurMode
	Preset    TexFurPreset
	Scale     int
	Density   float64
	Wave      float64
	HeightMap bool
	Seed      int64
}

// DefaultTexFurOptions returns TexFurOptions populated with defaults.
func DefaultTexFurOptions() TexFurOptions {
	return TexFurOptions{
		Width:     DefaultTexFurWidth,
		Height:    DefaultTexFurHeight,
		Mode:      DefaultTexFurMode,
		Preset:    DefaultTexFurPreset,
		Scale:     DefaultTexFurScale,
		Density:   DefaultTexFurDensity,
		Wave:      DefaultTexFurWave,
		HeightMap: false,
		Seed:      DefaultTexFurSeed,
	}
}

// TexFurReport summarizes a generated seamless tileable animal fur or wool texture.
type TexFurReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Mode             string  `json:"mode"`
	Preset           string  `json:"preset"`
	Scale            int     `json:"scale"`
	HeightMap        bool    `json:"heightMap"`
	MeanLuminance    float64 `json:"meanLuminance"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tfurPalette struct {
	undercoat   [3]float64
	root        [3]float64
	mid         [3]float64
	tip         [3]float64
	guardDark   [3]float64
	guardLight  [3]float64
	stripeDark  [3]float64
	rosetteCore [3]float64
}

type tfurParams struct {
	width     int
	height    int
	mode      TexFurMode
	preset    TexFurPreset
	scale     int
	density   float64
	wave      float64
	heightMap bool
	seed      int64
	pal       tfurPalette
}

type tfurStrand struct {
	active    bool
	ox        float64
	oy        float64
	rootU     float64
	rootV     float64
	cosA      float64
	sinA      float64
	length    float64
	width     float64
	curve     float64
	waveAmp   float64
	waveFreq  float64
	wavePhase float64
	tint      float64
	guardMix  float64
	tipMix    float64
}

type tfurStrandLayer struct {
	nx       int
	ny       int
	perCell  int
	baseH    float64
	spanH    float64
	shadeMul float64
	strands  []tfurStrand
}

type tfurVoronoiSample struct {
	f1     float64
	f2     float64
	edge   float64
	rx     float64
	ry     float64
	cellID float64
	cellX  int
	cellY  int
}

// GenerateTexFur synthesizes a strictly 2D-periodic seamless tileable animal fur, striped pelt, leopard rosette, or sheep wool texture.
func GenerateTexFur(opts TexFurOptions) (*image.NRGBA, TexFurReport, error) {
	p, err := tfurResolve(opts)
	if err != nil {
		return nil, TexFurReport{}, err
	}

	var layers []tfurStrandLayer
	if p.mode != TexFurWool {
		layers = tfurBuildStrandLayers(p)
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)
	pxScale := 1.0 / float64(min(p.width, p.height))

	lumSum := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW

			var rgb [3]float64
			var hVal float64

			switch p.mode {
			case TexFurWool:
				rgb, hVal = tfurEvalWool(u, v, p)
			default:
				rgb, hVal = tfurEvalStrandedFur(u, v, p, layers, pxScale)
			}

			hVal = tfurClamp01(hVal)
			o := rowOff + x*4
			if p.heightMap {
				g := tfurQuantizeU8(hVal)
				img.Pix[o+0] = g
				img.Pix[o+1] = g
				img.Pix[o+2] = g
				img.Pix[o+3] = 255
				lumSum += float64(g) / 255.0
			} else {
				r := tfurQuantizeU8(rgb[0])
				g := tfurQuantizeU8(rgb[1])
				b := tfurQuantizeU8(rgb[2])
				img.Pix[o+0] = r
				img.Pix[o+1] = g
				img.Pix[o+2] = b
				img.Pix[o+3] = 255
				lumSum += (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255.0
			}
		}
	}

	hDiff, vDiff := tfurSeamMAE(img)
	report := TexFurReport{
		Width:            p.width,
		Height:           p.height,
		Mode:             string(p.mode),
		Preset:           string(p.preset),
		Scale:            p.scale,
		HeightMap:        p.heightMap,
		MeanLuminance:    tfurRound6(lumSum / float64(p.width*p.height)),
		SeamlessEdgeDiff: tfurRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexFurFile generates a seamless animal fur or wool texture and writes it atomically as PNG.
func GenerateTexFurFile(outPath string, opts TexFurOptions) (TexFurReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexFurReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexFur(opts)
	if err != nil {
		return TexFurReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexFurReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexFurReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tfurResolve(opts TexFurOptions) (tfurParams, error) {
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexFurMode
	}
	mode, err := ParseTexFurMode(string(mode))
	if err != nil {
		return tfurParams{}, fmt.Errorf("media: %w", err)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexFurPreset
	}
	preset, err = ParseTexFurPreset(string(preset))
	if err != nil {
		return tfurParams{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexFurWidth
	}
	if w < MinTexFurDim || w > MaxTexFurDim {
		return tfurParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexFurDim, MaxTexFurDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexFurHeight
	}
	if h < MinTexFurDim || h > MaxTexFurDim {
		return tfurParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexFurDim, MaxTexFurDim, h)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexFurScale
	}
	if scale < MinTexFurScale || scale > MaxTexFurScale {
		return tfurParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexFurScale, MaxTexFurScale, scale)
	}

	density := opts.Density
	if density == 0 {
		density = DefaultTexFurDensity
	}
	if math.IsNaN(density) || math.IsInf(density, 0) || density < MinTexFurDensity || density > MaxTexFurDensity {
		return tfurParams{}, fmt.Errorf("media: density must be between %g and %g, got %v", MinTexFurDensity, MaxTexFurDensity, density)
	}

	wave := opts.Wave
	if math.IsNaN(wave) || math.IsInf(wave, 0) || wave < MinTexFurWave || wave > MaxTexFurWave {
		return tfurParams{}, fmt.Errorf("media: wave must be between %g and %g, got %v", MinTexFurWave, MaxTexFurWave, wave)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexFurSeed
	}

	return tfurParams{
		width:     w,
		height:    h,
		mode:      mode,
		preset:    preset,
		scale:     scale,
		density:   density,
		wave:      wave,
		heightMap: opts.HeightMap,
		seed:      seed,
		pal:       tfurPresetPalette(preset),
	}, nil
}

func tfurPresetPalette(preset TexFurPreset) tfurPalette {
	switch preset {
	case TexFurGrizzlyBrown:
		return tfurPalette{
			undercoat:   [3]float64{0.12, 0.08, 0.05},
			root:        [3]float64{0.21, 0.14, 0.09},
			mid:         [3]float64{0.42, 0.28, 0.17},
			tip:         [3]float64{0.68, 0.52, 0.34},
			guardDark:   [3]float64{0.16, 0.10, 0.06},
			guardLight:  [3]float64{0.76, 0.62, 0.44},
			stripeDark:  [3]float64{0.08, 0.05, 0.03},
			rosetteCore: [3]float64{0.34, 0.21, 0.12},
		}
	case TexFurArcticWhite:
		return tfurPalette{
			undercoat:   [3]float64{0.50, 0.54, 0.59},
			root:        [3]float64{0.66, 0.70, 0.74},
			mid:         [3]float64{0.84, 0.86, 0.88},
			tip:         [3]float64{0.96, 0.97, 0.98},
			guardDark:   [3]float64{0.62, 0.66, 0.71},
			guardLight:  [3]float64{0.98, 0.99, 1.00},
			stripeDark:  [3]float64{0.34, 0.38, 0.44},
			rosetteCore: [3]float64{0.74, 0.77, 0.81},
		}
	case TexFurBengalOrange:
		return tfurPalette{
			undercoat:   [3]float64{0.26, 0.12, 0.04},
			root:        [3]float64{0.52, 0.24, 0.07},
			mid:         [3]float64{0.84, 0.44, 0.13},
			tip:         [3]float64{0.96, 0.70, 0.34},
			guardDark:   [3]float64{0.32, 0.14, 0.05},
			guardLight:  [3]float64{0.95, 0.86, 0.72},
			stripeDark:  [3]float64{0.07, 0.06, 0.05},
			rosetteCore: [3]float64{0.64, 0.30, 0.09},
		}
	case TexFurSavannaGold:
		return tfurPalette{
			undercoat:   [3]float64{0.28, 0.19, 0.09},
			root:        [3]float64{0.50, 0.36, 0.17},
			mid:         [3]float64{0.78, 0.59, 0.30},
			tip:         [3]float64{0.93, 0.80, 0.52},
			guardDark:   [3]float64{0.38, 0.26, 0.12},
			guardLight:  [3]float64{0.95, 0.88, 0.70},
			stripeDark:  [3]float64{0.10, 0.07, 0.05},
			rosetteCore: [3]float64{0.58, 0.38, 0.16},
		}
	case TexFurCreamWool:
		return tfurPalette{
			undercoat:   [3]float64{0.40, 0.36, 0.30},
			root:        [3]float64{0.62, 0.57, 0.49},
			mid:         [3]float64{0.85, 0.81, 0.73},
			tip:         [3]float64{0.96, 0.94, 0.89},
			guardDark:   [3]float64{0.58, 0.52, 0.44},
			guardLight:  [3]float64{0.98, 0.97, 0.93},
			stripeDark:  [3]float64{0.28, 0.24, 0.19},
			rosetteCore: [3]float64{0.72, 0.66, 0.56},
		}
	default: // TexFurTimberWolf
		return tfurPalette{
			undercoat:   [3]float64{0.16, 0.16, 0.17},
			root:        [3]float64{0.27, 0.27, 0.28},
			mid:         [3]float64{0.48, 0.47, 0.45},
			tip:         [3]float64{0.77, 0.76, 0.73},
			guardDark:   [3]float64{0.14, 0.14, 0.15},
			guardLight:  [3]float64{0.86, 0.86, 0.84},
			stripeDark:  [3]float64{0.10, 0.10, 0.11},
			rosetteCore: [3]float64{0.36, 0.35, 0.33},
		}
	}
}

// tfurBuildStrandLayers precomputes 3 strictly 2D-periodic downward-combed hair layers (underfur, mid-coat, guard hairs).
func tfurBuildStrandLayers(p tfurParams) []tfurStrandLayer {
	type layerSpec struct {
		multX    int
		multY    int
		perCell  int
		baseH    float64
		spanH    float64
		shadeMul float64
		lenMin   float64
		lenMax   float64
		wMin     float64
		wMax     float64
		seedOff  int64
	}
	specs := []layerSpec{
		{multX: 3, multY: 2, perCell: 2, baseH: 0.20, spanH: 0.26, shadeMul: 0.72, lenMin: 1.05, lenMax: 1.55, wMin: 0.20, wMax: 0.30, seedOff: 101},
		{multX: 3, multY: 2, perCell: 2, baseH: 0.42, spanH: 0.30, shadeMul: 0.92, lenMin: 1.15, lenMax: 1.72, wMin: 0.16, wMax: 0.25, seedOff: 409},
		{multX: 3, multY: 2, perCell: 2, baseH: 0.66, spanH: 0.32, shadeMul: 1.08, lenMin: 1.25, lenMax: 1.85, wMin: 0.12, wMax: 0.20, seedOff: 823},
	}

	layers := make([]tfurStrandLayer, len(specs))
	for li, sp := range specs {
		nx := p.scale * sp.multX
		ny := p.scale * sp.multY
		strands := make([]tfurStrand, nx*ny*sp.perCell)
		lSeed := p.seed + sp.seedOff

		for cy := range ny {
			cv := (float64(cy) + 0.5) / float64(ny)
			for cx := range nx {
				cu := (float64(cx) + 0.5) / float64(nx)
				// Smooth periodic clumping flow field so adjacent strands comb together into natural tufts.
				clumpAngle := (tfurFBM(cu, cv, p.scale, p.scale, 2, p.seed+37) - 0.5) * (0.38 + 0.45*p.wave)
				for k := range sp.perCell {
					s := lSeed + int64(k)*7919
					prob := tfurHash2F(cx, cy, s+11)
					spawnChance := tfurClamp01(0.22 + 0.86*p.density)
					idx := (cy*nx+cx)*sp.perCell + k
					if prob > spawnChance {
						continue
					}
					ox := tfurHash2F(cx, cy, s+23)
					oy := tfurHash2F(cx, cy, s+41)
					rootU := tfurFrac((float64(cx) + ox) / float64(nx))
					rootV := tfurFrac((float64(cy) + oy) / float64(ny))

					jitter := (tfurHash2F(cx, cy, s+59) - 0.5) * (0.20 + 0.22*p.wave)
					angle := clumpAngle + jitter
					sizeMul := 0.84 + 0.26*p.density
					length := tfurLerp(sp.lenMin, sp.lenMax, tfurHash2F(cx, cy, s+73)) * sizeMul
					if length > 1.92 {
						length = 1.92
					}
					width := tfurLerp(sp.wMin, sp.wMax, tfurHash2F(cx, cy, s+97)) * (0.80 + 0.30*p.density)
					curve := (tfurHash2F(cx, cy, s+113) - 0.5) * (0.18 + 0.42*p.wave)
					waveAmp := tfurLerp(0.14, 0.36, tfurHash2F(cx, cy, s+131)) * p.wave
					waveFreq := tfurLerp(4.5, 8.5, tfurHash2F(cx, cy, s+149))
					wavePhase := tfurHash2F(cx, cy, s+167) * tfurTwoPi
					tint := tfurHash2F(cx, cy, s+191)
					guardMix := tfurHash2F(cx, cy, s+211)
					tipMix := tfurHash2F(cx, cy, s+233)

					strands[idx] = tfurStrand{
						active:    true,
						ox:        ox,
						oy:        oy,
						rootU:     rootU,
						rootV:     rootV,
						cosA:      math.Cos(angle),
						sinA:      math.Sin(angle),
						length:    length,
						width:     width,
						curve:     curve,
						waveAmp:   waveAmp,
						waveFreq:  waveFreq,
						wavePhase: wavePhase,
						tint:      tint,
						guardMix:  guardMix,
						tipMix:    tipMix,
					}
				}
			}
		}

		layers[li] = tfurStrandLayer{
			nx:       nx,
			ny:       ny,
			perCell:  sp.perCell,
			baseH:    sp.baseH,
			spanH:    sp.spanH,
			shadeMul: sp.shadeMul,
			strands:  strands,
		}
	}
	return layers
}

func tfurEvalStrandedFur(u, v float64, p tfurParams, layers []tfurStrandLayer, pxScale float64) ([3]float64, float64) {
	// Anisotropic fine undercoat bed combed vertically with subtle waviness.
	wu, wv := tfurDomainWarp(u, v, p.scale, p.scale, 0.10+0.24*p.wave, p.seed+19)
	underFiber := tfurFBM(wu, wv, p.scale*6, p.scale*2, 3, p.seed+29)
	macroCoat := tfurFBM(u+0.17, v+0.31, p.scale, p.scale, 3, p.seed+53)

	rgb := tfurLerpRGB(p.pal.undercoat, p.pal.root, tfurSmoothstep(0.18, 0.85, 0.65*underFiber+0.35*macroCoat))
	hVal := 0.05 + 0.14*underFiber

	// Apply macro coat pattern tint to the undercoat as well.
	rgb = tfurApplyPattern(rgb, u, v, 0.35, p)

	for li := range layers {
		layer := &layers[li]
		fx := u * float64(layer.nx)
		fy := v * float64(layer.ny)
		ix := int(math.Floor(fx))
		iy := int(math.Floor(fy))
		lx := fx - float64(ix)
		ly := fy - float64(iy)
		aa := max(0.03, pxScale*float64(layer.nx)*0.85)

		for dy := -2; dy <= 1; dy++ {
			cy := tfurMod(iy+dy, layer.ny)
			for dx := -1; dx <= 1; dx++ {
				cx := tfurMod(ix+dx, layer.nx)
				baseIdx := (cy*layer.nx + cx) * layer.perCell
				for k := range layer.perCell {
					st := &layer.strands[baseIdx+k]
					if !st.active {
						continue
					}
					rx := lx - (float64(dx) + st.ox)
					ry := ly - (float64(dy) + st.oy)

					// Local strand frame: along downward hair = sy, across hair = sx.
					sx := rx*st.cosA + ry*st.sinA
					sy := -rx*st.sinA + ry*st.cosA
					if sy < -aa || sy > st.length+aa {
						continue
					}

					t := tfurClamp01(sy / st.length)
					centerX := st.curve*t*t*st.length + st.waveAmp*math.Sin(t*st.waveFreq+st.wavePhase)*t
					// Tapered hair profile: full near root/mid, pointed at tip.
					taper := (1.0 - t*t) * (0.42 + 0.58*(1.0-t))
					halfW := st.width * taper
					distX := math.Abs(sx - centerX)
					if distX > halfW+aa {
						continue
					}

					covX := 1.0 - tfurSmoothstep(halfW-aa, halfW+aa, distX)
					covY := tfurSmoothstep(-aa, aa, sy) * (1.0 - tfurSmoothstep(st.length-aa, st.length+aa, sy))
					cov := covX * covY
					if cov <= 0.001 {
						continue
					}

					// Natural root-to-tip shading with grizzled guard-hair variation.
					midCol := tfurLerpRGB(p.pal.mid, p.pal.guardDark, 0.38*st.guardMix*(1.0-t*0.5))
					if st.tint > 0.65 {
						midCol = tfurLerpRGB(midCol, p.pal.guardLight, (st.tint-0.65)*1.1)
					}
					sCol := tfurLerpRGB(p.pal.root, midCol, tfurSmoothstep(0.0, 0.50, t))
					tipCol := tfurLerpRGB(p.pal.tip, p.pal.guardLight, st.tipMix*0.45)
					sCol = tfurLerpRGB(sCol, tipCol, tfurSmoothstep(0.52, 0.98, t)*(0.52+0.48*st.tipMix))

					// Sample tiger stripes or leopard rosettes biased toward the strand root using shortest toroidal delta.
					du := st.rootU - u
					if du > 0.5 {
						du -= 1.0
					} else if du < -0.5 {
						du += 1.0
					}
					dv := st.rootV - v
					if dv > 0.5 {
						dv -= 1.0
					} else if dv < -0.5 {
						dv += 1.0
					}
					patU := tfurFrac(u + du*0.55)
					patV := tfurFrac(v + dv*0.55)
					sCol = tfurApplyPattern(sCol, patU, patV, t, p)

					// Cylindrical sheen ridge along strand spine.
					ridge := 1.0 - tfurClamp01(distX/max(halfW, 1e-4))
					sCol = tfurScaleRGB(sCol, layer.shadeMul*(0.84+0.24*ridge)*(0.90+0.18*macroCoat))

					sHeight := layer.baseH + t*layer.spanH*(0.78+0.22*ridge)
					rgb = tfurLerpRGB(rgb, sCol, cov)
					if sHeight > hVal {
						hVal = tfurLerp(hVal, sHeight, cov)
					}
				}
			}
		}
	}

	return rgb, hVal
}

// tfurApplyPattern overlays mode-specific coat markings (tiger stripes or leopard rosettes).
func tfurApplyPattern(base [3]float64, u, v, strandT float64, p tfurParams) [3]float64 {
	switch p.mode {
	case TexFurTiger:
		stripe, pale := tfurTigerPattern(u, v, p)
		c := tfurLerpRGB(base, p.pal.guardLight, pale*0.32*(0.5+0.5*strandT))
		// Dark stripes stay slightly softer at tips for realistic fur sheen.
		stripeCol := tfurLerpRGB(p.pal.stripeDark, p.pal.root, 0.18*strandT)
		return tfurLerpRGB(c, stripeCol, stripe)
	case TexFurLeopard:
		rim, core := tfurLeopardPattern(u, v, p)
		c := tfurLerpRGB(base, p.pal.rosetteCore, core*0.72)
		rimCol := tfurLerpRGB(p.pal.stripeDark, p.pal.root, 0.14*strandT)
		return tfurLerpRGB(c, rimCol, rim)
	default:
		return base
	}
}

// tfurTigerPattern evaluates strictly periodic organic domain-warped tiger stripes.
func tfurTigerPattern(u, v float64, p tfurParams) (stripe, pale float64) {
	warpStr := 0.30 + 0.35*p.wave
	wu, wv := tfurDomainWarp(u, v, p.scale, p.scale, warpStr, p.seed+2003)

	// Horizontal-ish undulating bands with secondary frequency harmonic for organic stripe forking.
	freqY := float64(p.scale)
	phase := wv*freqY*tfurTwoPi + (tfurFBM(wu, wv, p.scale, p.scale, 3, p.seed+2111)-0.5)*3.4
	waveA := math.Sin(phase)
	waveB := math.Sin(phase*2.0 + tfurFBM(wu+0.23, wv+0.41, p.scale*2, p.scale, 2, p.seed+2207)*2.2)

	// Modulate stripe thickness along U so stripes taper and break naturally.
	breakMask := tfurFBM(wu+0.41, wv+0.13, p.scale, p.scale*2, 3, p.seed+2309)
	band := 0.76*waveA + 0.24*waveB
	thresh := tfurLerp(0.38, 0.08, tfurSmoothstep(0.22, 0.78, breakMask))
	stripe = tfurSmoothstep(thresh, thresh+0.26, band)

	// Subtle pale cream flank/belly highlight between dark bands.
	pale = tfurSmoothstep(0.35, 0.85, -waveA) * tfurSmoothstep(0.42, 0.80, 1.0-breakMask)
	return stripe, pale
}

// tfurLeopardPattern evaluates strictly periodic broken Voronoi leopard rosettes and secondary solid spots.
func tfurLeopardPattern(u, v float64, p tfurParams) (rim, core float64) {
	warpStr := 0.16 + 0.22*p.wave
	wu, wv := tfurDomainWarp(u, v, p.scale, p.scale, warpStr, p.seed+3001)

	vor := tfurVoronoi(wu, wv, p.scale, p.scale, p.seed+3109)

	// Per-cell rosette radius and shape eccentricity.
	rScale := tfurLerp(0.22, 0.34, tfurHash2F(vor.cellX, vor.cellY, p.seed+3203))
	// Slight organic radius wobble around the rosette perimeter.
	ang := math.Atan2(vor.ry, vor.rx)
	cellPhase := tfurHash2F(vor.cellX, vor.cellY, p.seed+3307) * tfurTwoPi
	lobes := 2.0 + math.Floor(tfurHash2F(vor.cellX, vor.cellY, p.seed+3407)*3.0) // 2..4 broken crescent segments
	wobble := 1.0 + 0.14*math.Sin(ang*3.0+cellPhase)
	r := vor.f1 / wobble

	// Inner tawny rosette core.
	coreR := rScale * 0.62
	core = 1.0 - tfurSmoothstep(coreR*0.65, coreR*1.12, r)

	// Broken dark outer rosette ring (C-shaped crescents).
	ringInner := tfurSmoothstep(coreR*0.78, coreR*1.08, r)
	ringOuter := 1.0 - tfurSmoothstep(rScale*0.88, rScale*1.18, r)
	ring := ringInner * ringOuter
	gapWave := 0.5 + 0.5*math.Sin(ang*lobes+cellPhase*1.7)
	crescent := tfurSmoothstep(0.22, 0.56, gapWave)
	rim = ring * crescent

	// Secondary small solid dark filler spots on a finer periodic grid.
	vorSmall := tfurVoronoi(wu+0.31, wv+0.19, p.scale*2, p.scale*2, p.seed+3511)
	if tfurHash2F(vorSmall.cellX, vorSmall.cellY, p.seed+3607) > 0.68 && vor.f1 > rScale*1.15 {
		spotR := tfurLerp(0.11, 0.19, vorSmall.cellID)
		spot := 1.0 - tfurSmoothstep(spotR*0.65, spotR*1.15, vorSmall.f1)
		if spot > rim {
			rim = spot
		}
	}

	return tfurClamp01(rim), tfurClamp01(core * (1.0 - rim*0.75))
}

// tfurEvalWool synthesizes curly interlocking sheep/sherpa fleece tufts with soft cloud-like curled clusters.
func tfurEvalWool(u, v float64, p tfurParams) ([3]float64, float64) {
	warpStr := 0.18 + 0.34*p.wave
	wu, wv := tfurDomainWarp(u, v, p.scale, p.scale, warpStr, p.seed+4001)

	// Primary pillowy fleece clusters and secondary interlocking sub-curls.
	vorBig := tfurVoronoi(wu, wv, p.scale, p.scale, p.seed+4111)
	vorSub := tfurVoronoi(wu+0.23, wv+0.37, p.scale*2, p.scale*2, p.seed+4217)

	// Density controls puff fullness vs shadowed fleece crevices.
	creviceW := tfurLerp(0.32, 0.10, p.density)
	tuftMask := tfurSmoothstep(0.01, creviceW, vorBig.edge)
	domeBig := math.Pow(tfurClamp01(1.0-vorBig.f1*1.08), 0.68)
	domeSub := math.Pow(tfurClamp01(1.0-vorSub.f1*1.12), 0.72)

	// Swirling spiral fleece curl ridges inside each tuft.
	angBig := math.Atan2(vorBig.ry, vorBig.rx)
	phaseBig := vorBig.cellID * tfurTwoPi
	curlDir := 1.0
	if vorBig.cellID > 0.5 {
		curlDir = -1.0
	}
	curlFreq := tfurLerp(10.0, 22.0, p.wave)
	curlTwist := curlDir * tfurLerp(1.0, 3.0, p.wave)
	spiralBig := 0.5 + 0.5*math.Sin(vorBig.f1*curlFreq+angBig*curlTwist+phaseBig)

	angSub := math.Atan2(vorSub.ry, vorSub.rx)
	spiralSub := 0.5 + 0.5*math.Sin(vorSub.f1*(curlFreq*0.85)-angSub*curlTwist+vorSub.cellID*tfurTwoPi)

	// Fine fuzzy sherpa fiber micro-texture.
	fuzz := tfurRidgedFBM(u+0.11, v+0.29, p.scale*4, p.scale*4, 3, p.seed+4327)
	macroTone := tfurFBM(u+0.07, v+0.43, p.scale, p.scale, 3, p.seed+4421)

	curlRelief := 0.58*spiralBig + 0.42*spiralSub
	tuftH := tuftMask * (0.48*domeBig + 0.24*domeSub + 0.18*curlRelief + 0.10*fuzz)
	hVal := tfurClamp01(0.06 + 0.88*tuftH + 0.06*fuzz*tuftMask)

	// Soft shadowed fleece crevices.
	creviceCol := tfurLerpRGB(p.pal.undercoat, p.pal.root, 0.45*fuzz)

	// Plush wool tufts with warm per-cluster variation and bright curled crowns.
	clusterMid := tfurLerpRGB(p.pal.mid, p.pal.guardDark, 0.24*vorBig.cellID)
	clusterMid = tfurLerpRGB(clusterMid, p.pal.guardLight, 0.22*macroTone)
	woolCol := tfurLerpRGB(p.pal.root, clusterMid, tfurSmoothstep(0.10, 0.58, tuftH))

	crown := tfurSmoothstep(0.42, 0.90, tuftH) * (0.45 + 0.55*curlRelief)
	crownCol := tfurLerpRGB(p.pal.tip, p.pal.guardLight, 0.50*vorSub.cellID)
	woolCol = tfurLerpRGB(woolCol, crownCol, crown*0.85)
	woolCol = tfurScaleRGB(woolCol, 0.90+0.16*fuzz)

	cover := tfurSmoothstep(0.05, 0.28, tuftH+(p.density-0.5)*0.16)
	rgb := tfurLerpRGB(creviceCol, woolCol, cover)
	return rgb, hVal
}

// tfurDomainWarp shifts (u, v) by a strictly periodic fBm displacement vector.
func tfurDomainWarp(u, v float64, px, py int, strength float64, seed int64) (float64, float64) {
	if strength == 0 {
		return u, v
	}
	ampX := strength / float64(px)
	ampY := strength / float64(py)
	wx := (tfurFBM(u, v, px, py, 3, seed+31) - 0.5) * 2.0 * ampX
	wy := (tfurFBM(u+0.37, v+0.19, px, py, 3, seed+97) - 0.5) * 2.0 * ampY
	return u + wx, v + wy
}

// tfurFBM evaluates multi-octave strictly periodic 2D gradient noise normalized to [0, 1].
func tfurFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	ampSum := 0.0
	fx := px
	fy := py
	for i := range octaves {
		n := tfurPerlin(u, v, fx, fy, seed+int64(i)*104729)
		sum += n * amp
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return tfurClamp01(sum / ampSum)
}

// tfurRidgedFBM evaluates multi-octave periodic ridged noise (1 - |2n - 1|)^2 normalized to [0, 1].
func tfurRidgedFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	ampSum := 0.0
	fx := px
	fy := py
	for i := range octaves {
		n := tfurPerlin(u, v, fx, fy, seed+int64(i)*1299709)
		r := 1.0 - math.Abs(2.0*n-1.0)
		r = r * r
		sum += r * amp
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return tfurClamp01(sum / ampSum)
}

// tfurPerlin evaluates strictly periodic 2D gradient noise with integer periods (px, py), mapped to [0, 1].
func tfurPerlin(u, v float64, px, py int, seed int64) float64 {
	fx := u * float64(px)
	fy := v * float64(py)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := tfurMod(x0, px)
	iy0 := tfurMod(y0, py)
	ix1 := tfurMod(x0+1, px)
	iy1 := tfurMod(y0+1, py)

	n00 := tfurGradDot(ix0, iy0, tx, ty, seed)
	n10 := tfurGradDot(ix1, iy0, tx-1.0, ty, seed)
	n01 := tfurGradDot(ix0, iy1, tx, ty-1.0, seed)
	n11 := tfurGradDot(ix1, iy1, tx-1.0, ty-1.0, seed)

	sx := tfurFade(tx)
	sy := tfurFade(ty)

	nx0 := tfurLerp(n00, n10, sx)
	nx1 := tfurLerp(n01, n11, sx)
	n := tfurLerp(nx0, nx1, sy)

	return tfurClamp01(0.5 + 0.5*n*1.35)
}

func tfurGradDot(ix, iy int, dx, dy float64, seed int64) float64 {
	angle := tfurHash2F(ix, iy, seed) * tfurTwoPi
	return math.Cos(angle)*dx + math.Sin(angle)*dy
}

// tfurVoronoi evaluates strictly periodic 2D Voronoi F1, F2, edge distance (F2-F1), offset vector, and winning cell ID.
func tfurVoronoi(u, v float64, px, py int, seed int64) tfurVoronoiSample {
	fx := u * float64(px)
	fy := v * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	lx := fx - float64(ix)
	ly := fy - float64(iy)

	d1 := math.Inf(1)
	d2 := math.Inf(1)
	bestRX := 0.0
	bestRY := 0.0
	cellID := 0.0
	winX := 0
	winY := 0

	for dy := -1; dy <= 1; dy++ {
		cy := tfurMod(iy+dy, py)
		for dx := -1; dx <= 1; dx++ {
			cx := tfurMod(ix+dx, px)
			ox := 0.14 + 0.72*tfurHash2F(cx, cy, seed+13)
			oy := 0.14 + 0.72*tfurHash2F(cx, cy, seed+41)
			rx := lx - (float64(dx) + ox)
			ry := ly - (float64(dy) + oy)
			dist := math.Hypot(rx, ry)
			if dist < d1 {
				d2 = d1
				d1 = dist
				bestRX = rx
				bestRY = ry
				cellID = tfurHash2F(cx, cy, seed+89)
				winX = cx
				winY = cy
			} else if dist < d2 {
				d2 = dist
			}
		}
	}
	return tfurVoronoiSample{
		f1:     d1,
		f2:     d2,
		edge:   d2 - d1,
		rx:     bestRX,
		ry:     bestRY,
		cellID: cellID,
		cellX:  winX,
		cellY:  winY,
	}
}

// tfurSeamMAE measures normalized RGB channel mean absolute error across horizontal (x=0 vs x=W-1)
// and vertical (y=0 vs y=H-1) tile wrap borders.
func tfurSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}

	hSum := 0.0
	for y := range h {
		oL := y * img.Stride
		oR := y*img.Stride + (w-1)*4
		hSum += math.Abs(float64(img.Pix[oL+0]) - float64(img.Pix[oR+0]))
		hSum += math.Abs(float64(img.Pix[oL+1]) - float64(img.Pix[oR+1]))
		hSum += math.Abs(float64(img.Pix[oL+2]) - float64(img.Pix[oR+2]))
	}
	horizMAE = hSum / (3.0 * 255.0 * float64(h))

	vSum := 0.0
	botRow := (h - 1) * img.Stride
	for x := range w {
		oT := x * 4
		oB := botRow + x*4
		vSum += math.Abs(float64(img.Pix[oT+0]) - float64(img.Pix[oB+0]))
		vSum += math.Abs(float64(img.Pix[oT+1]) - float64(img.Pix[oB+1]))
		vSum += math.Abs(float64(img.Pix[oT+2]) - float64(img.Pix[oB+2]))
	}
	vertMAE = vSum / (3.0 * 255.0 * float64(w))
	return horizMAE, vertMAE
}

// tfurHash2F returns a deterministic pseudo-random float64 in [0, 1) from (x, y, seed).
func tfurHash2F(x, y int, seed int64) float64 {
	h := uint64(0x6a09e667f3bcc908) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tfurFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tfurSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tfurClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tfurMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tfurFrac(x float64) float64 {
	return x - math.Floor(x)
}

func tfurClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tfurLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tfurLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tfurScaleRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{
		tfurClamp01(c[0] * s),
		tfurClamp01(c[1] * s),
		tfurClamp01(c[2] * s),
	}
}

func tfurQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tfurClamp01(v) * 255.0))
}

func tfurRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
