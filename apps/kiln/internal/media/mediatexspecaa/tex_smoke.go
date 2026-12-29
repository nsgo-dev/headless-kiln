package mediatexspecaa

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexSmokeMode names a procedural volumetric smoke VFX sprite preset.
type TexSmokeMode string

const (
	TexSmokeModePuff      TexSmokeMode = "puff"
	TexSmokeModePlume     TexSmokeMode = "plume"
	TexSmokeModeDust      TexSmokeMode = "dust"
	TexSmokeModeExplosion TexSmokeMode = "explosion"
)

const (
	DefaultTexSmokeMode        = TexSmokeModePuff
	DefaultTexSmokeWidth       = 256
	DefaultTexSmokeHeight      = 256
	MinTexSmokeDim             = 32
	MaxTexSmokeDim             = 4096
	DefaultTexSmokeDensity     = 0.75
	MinTexSmokeDensity         = 0.1
	MaxTexSmokeDensity         = 1.0
	DefaultTexSmokeTurbulence  = 0.6
	MinTexSmokeTurbulence      = 0.0
	MaxTexSmokeTurbulence      = 2.0
	DefaultTexSmokeSoftness    = 0.4
	MinTexSmokeSoftness        = 0.05
	MaxTexSmokeSoftness        = 1.0
	DefaultTexSmokePhase       = 0.0
	DefaultTexSmokeLightColor  = "#E2E8F0"
	DefaultTexSmokeShadowColor = "#334155"
	DefaultTexSmokeSeed        = int64(1)
)

const (
	tsmkLightDirX  = -0.7071067811865475
	tsmkLightDirY  = -0.7071067811865475
	tsmkTimePeriod = 4
)

// ListTexSmokeModes returns all supported volumetric smoke sprite modes in canonical order.
func ListTexSmokeModes() []string {
	return []string{
		string(TexSmokeModePuff),
		string(TexSmokeModePlume),
		string(TexSmokeModeDust),
		string(TexSmokeModeExplosion),
	}
}

// ParseTexSmokeMode validates and normalizes a volumetric smoke sprite mode name.
func ParseTexSmokeMode(raw string) (TexSmokeMode, error) {
	m := TexSmokeMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexSmokeModePuff,
		TexSmokeModePlume,
		TexSmokeModeDust,
		TexSmokeModeExplosion:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex smoke mode %q (want %s)", raw, strings.Join(ListTexSmokeModes(), ", "))
	}
}

// TexSmokeOptions configures GenerateTexSmoke and GenerateTexSmokeFile.
type TexSmokeOptions struct {
	Width       int
	Height      int
	Mode        TexSmokeMode
	Density     float64
	Turbulence  float64
	Softness    float64
	Phase       float64
	LightColor  string
	ShadowColor string
	Seed        int64
}

// DefaultTexSmokeOptions returns TexSmokeOptions populated with defaults.
func DefaultTexSmokeOptions() TexSmokeOptions {
	return TexSmokeOptions{
		Width:       DefaultTexSmokeWidth,
		Height:      DefaultTexSmokeHeight,
		Mode:        DefaultTexSmokeMode,
		Density:     DefaultTexSmokeDensity,
		Turbulence:  DefaultTexSmokeTurbulence,
		Softness:    DefaultTexSmokeSoftness,
		Phase:       DefaultTexSmokePhase,
		LightColor:  DefaultTexSmokeLightColor,
		ShadowColor: DefaultTexSmokeShadowColor,
		Seed:        DefaultTexSmokeSeed,
	}
}

// TexSmokeReport summarizes a generated volumetric smoke VFX sprite texture.
type TexSmokeReport struct {
	Output         string  `json:"output,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Mode           string  `json:"mode"`
	Density        float64 `json:"density"`
	Phase          float64 `json:"phase"`
	MeanAlpha      float64 `json:"meanAlpha"`
	PeakAlpha      float64 `json:"peakAlpha"`
	BorderMaxAlpha float64 `json:"borderMaxAlpha"`
}

type tsmkLobe struct {
	x float64
	y float64
	r float64
	w float64
}

type tsmkField struct {
	opts      TexSmokeOptions
	phaseNorm float64
	bxMax     float64
	byMax     float64
	rMax      float64
	lobes     []tsmkLobe
	swayAmp   float64
	swayPhase float64
}

// GenerateTexSmoke synthesizes a deterministic, zero-border-clipping volumetric smoke VFX sprite.
func GenerateTexSmoke(opts TexSmokeOptions) (*image.NRGBA, TexSmokeReport, error) {
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexSmokeMode
	}
	mode, err := ParseTexSmokeMode(string(mode))
	if err != nil {
		return nil, TexSmokeReport{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexSmokeWidth
	}
	if w < MinTexSmokeDim || w > MaxTexSmokeDim {
		return nil, TexSmokeReport{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexSmokeDim, MaxTexSmokeDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexSmokeHeight
	}
	if h < MinTexSmokeDim || h > MaxTexSmokeDim {
		return nil, TexSmokeReport{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexSmokeDim, MaxTexSmokeDim, h)
	}

	density := opts.Density
	if density == 0 {
		density = DefaultTexSmokeDensity
	}
	if math.IsNaN(density) || math.IsInf(density, 0) || density < MinTexSmokeDensity || density > MaxTexSmokeDensity {
		return nil, TexSmokeReport{}, fmt.Errorf("media: density must be between %g and %g, got %v", MinTexSmokeDensity, MaxTexSmokeDensity, density)
	}

	turbulence := opts.Turbulence
	if math.IsNaN(turbulence) || math.IsInf(turbulence, 0) || turbulence < MinTexSmokeTurbulence || turbulence > MaxTexSmokeTurbulence {
		return nil, TexSmokeReport{}, fmt.Errorf("media: turbulence must be between %g and %g, got %v", MinTexSmokeTurbulence, MaxTexSmokeTurbulence, turbulence)
	}

	softness := opts.Softness
	if softness == 0 {
		softness = DefaultTexSmokeSoftness
	}
	if math.IsNaN(softness) || math.IsInf(softness, 0) || softness < MinTexSmokeSoftness || softness > MaxTexSmokeSoftness {
		return nil, TexSmokeReport{}, fmt.Errorf("media: softness must be between %g and %g, got %v", MinTexSmokeSoftness, MaxTexSmokeSoftness, softness)
	}

	phase := opts.Phase
	if math.IsNaN(phase) || math.IsInf(phase, 0) {
		return nil, TexSmokeReport{}, fmt.Errorf("media: phase must be finite, got %v", phase)
	}
	phaseNorm := tsmkNormalizePhase(phase)

	lightStr := strings.TrimSpace(opts.LightColor)
	if lightStr == "" {
		lightStr = DefaultTexSmokeLightColor
	}
	lightRGB, err := tsmkParseHexRGB(lightStr)
	if err != nil {
		return nil, TexSmokeReport{}, diag.Usagef("-light: %v", err)
	}

	shadowStr := strings.TrimSpace(opts.ShadowColor)
	if shadowStr == "" {
		shadowStr = DefaultTexSmokeShadowColor
	}
	shadowRGB, err := tsmkParseHexRGB(shadowStr)
	if err != nil {
		return nil, TexSmokeReport{}, diag.Usagef("-shadow: %v", err)
	}

	resolved := TexSmokeOptions{
		Width:       w,
		Height:      h,
		Mode:        mode,
		Density:     density,
		Turbulence:  turbulence,
		Softness:    softness,
		Phase:       phaseNorm,
		LightColor:  lightStr,
		ShadowColor: shadowStr,
		Seed:        opts.Seed,
	}

	lightLin := [3]float64{
		tsmkSRGBToLinear(lightRGB[0]),
		tsmkSRGBToLinear(lightRGB[1]),
		tsmkSRGBToLinear(lightRGB[2]),
	}
	shadowLin := [3]float64{
		tsmkSRGBToLinear(shadowRGB[0]),
		tsmkSRGBToLinear(shadowRGB[1]),
		tsmkSRGBToLinear(shadowRGB[2]),
	}

	// Strictly inside the 1-pixel outer border on both axes so BorderMaxAlpha is always 0.
	bxMax := 1.0 - 1.0/float64(w) - 1e-6
	byMax := 1.0 - 1.0/float64(h) - 1e-6
	rMax := bxMax
	if byMax < rMax {
		rMax = byMax
	}

	field := tsmkNewField(resolved, phaseNorm, bxMax, byMax, rMax)

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	sumAlpha := 0.0
	peakAlpha := 0.0
	borderMaxAlpha := 0.0

	// Ember palette in linear RGB for explosion mode internal glow.
	emberDeep := [3]float64{tsmkSRGBToLinear(0.75), tsmkSRGBToLinear(0.10), tsmkSRGBToLinear(0.02)}
	emberMid := [3]float64{tsmkSRGBToLinear(1.00), tsmkSRGBToLinear(0.36), tsmkSRGBToLinear(0.06)}
	emberHot := [3]float64{tsmkSRGBToLinear(1.00), tsmkSRGBToLinear(0.86), tsmkSRGBToLinear(0.45)}

	for y := range h {
		py := 2.0*((float64(y)+0.5)*invH) - 1.0
		rowOff := y * img.Stride
		isYBorder := y == 0 || y == h-1
		for x := range w {
			px := 2.0*((float64(x)+0.5)*invW) - 1.0

			rawDens, heat := field.eval(px, py)
			alpha := tsmkClamp01(rawDens * resolved.Density)
			a8 := tsmkQuantizeU8(alpha)

			var r8, g8, b8 uint8
			if a8 > 0 {
				// 2.5D directional volumetric self-shadowing from top-left to bottom-right.
				dNear, _ := field.eval(px+tsmkLightDirX*0.07, py+tsmkLightDirY*0.07)
				dFar, _ := field.eval(px+tsmkLightDirX*0.18, py+tsmkLightDirY*0.18)

				occlusion := (0.58*dNear + 0.42*dFar) * (0.65 + 0.55*resolved.Density)
				trans := math.Exp(-occlusion * 1.65)
				slope := (rawDens - dNear) * 2.1
				dirGrad := px*tsmkLightDirX + py*tsmkLightDirY

				// Subtle sunlit rim where density rises facing the top-left key light.
				rim := tsmkClamp01(rawDens-dNear) * (1.0 - 0.55*rawDens) * 1.1

				lit := tsmkClamp01(0.44 + 0.42*slope + 0.36*(trans-0.45) + 0.14*dirGrad + 0.28*rim)
				if mode == TexSmokeModeDust {
					// Airy dust scatters more ambient light through thin wisps.
					lit = tsmkClamp01(lit*0.85 + 0.16)
				}

				linR := shadowLin[0] + (lightLin[0]-shadowLin[0])*lit
				linG := shadowLin[1] + (lightLin[1]-shadowLin[1])*lit
				linB := shadowLin[2] + (lightLin[2]-shadowLin[2])*lit

				if mode == TexSmokeModeExplosion {
					// Darken soot body and inject glowing internal orange-red embers.
					sootScale := 0.26 + 0.34*lit
					linR *= sootScale
					linG *= sootScale
					linB *= sootScale

					if heat > 0 {
						var er, eg, eb float64
						if heat < 0.55 {
							t := heat / 0.55
							er = emberDeep[0] + (emberMid[0]-emberDeep[0])*t
							eg = emberDeep[1] + (emberMid[1]-emberDeep[1])*t
							eb = emberDeep[2] + (emberMid[2]-emberDeep[2])*t
						} else {
							t := (heat - 0.55) / 0.45
							er = emberMid[0] + (emberHot[0]-emberMid[0])*t
							eg = emberMid[1] + (emberHot[1]-emberMid[1])*t
							eb = emberMid[2] + (emberHot[2]-emberMid[2])*t
						}
						glow := math.Pow(heat, 0.85) * 1.35
						linR = tsmkClamp01(linR*(1.0-0.75*heat) + er*glow)
						linG = tsmkClamp01(linG*(1.0-0.75*heat) + eg*glow)
						linB = tsmkClamp01(linB*(1.0-0.75*heat) + eb*glow)
					}
				}

				r8 = tsmkQuantizeU8(tsmkLinearToSRGB(linR))
				g8 = tsmkQuantizeU8(tsmkLinearToSRGB(linG))
				b8 = tsmkQuantizeU8(tsmkLinearToSRGB(linB))
			}

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = a8

			af := float64(a8) / 255.0
			sumAlpha += af
			if af > peakAlpha {
				peakAlpha = af
			}
			if isYBorder || x == 0 || x == w-1 {
				if af > borderMaxAlpha {
					borderMaxAlpha = af
				}
			}
		}
	}

	report := TexSmokeReport{
		Width:          w,
		Height:         h,
		Mode:           string(mode),
		Density:        density,
		Phase:          phaseNorm,
		MeanAlpha:      sumAlpha / float64(w*h),
		PeakAlpha:      peakAlpha,
		BorderMaxAlpha: borderMaxAlpha,
	}
	return img, report, nil
}

// GenerateTexSmokeFile generates a procedural volumetric smoke VFX sprite and writes it atomically as PNG.
func GenerateTexSmokeFile(outPath string, opts TexSmokeOptions) (TexSmokeReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexSmokeReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexSmoke(opts)
	if err != nil {
		return TexSmokeReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexSmokeReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexSmokeReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tsmkNewField(opts TexSmokeOptions, phaseNorm, bxMax, byMax, rMax float64) tsmkField {
	f := tsmkField{
		opts:      opts,
		phaseNorm: phaseNorm,
		bxMax:     bxMax,
		byMax:     byMax,
		rMax:      rMax,
	}
	seed := opts.Seed

	switch opts.Mode {
	case TexSmokeModePlume:
		f.swayAmp = 0.05 + 0.07*tsmkHash1F(11, seed)
		f.swayPhase = 2.0 * math.Pi * tsmkHash1F(17, seed)
		// Rising vertical stack of billow puffs tapering toward top and bottom.
		const count = 7
		f.lobes = make([]tsmkLobe, 0, count)
		for i := range count {
			t := float64(i) / float64(count-1) // 0 at bottom, 1 at top
			ly := 0.62 - t*1.24 + (tsmkHash1F(100+i*3, seed)-0.5)*0.08
			lx := f.swayAmp*math.Sin(t*math.Pi*2.0+f.swayPhase) + (tsmkHash1F(101+i*3, seed)-0.5)*0.12
			taper := math.Sin(math.Pi * (0.14 + 0.72*t))
			lr := (0.20 + 0.22*taper) * (0.88 + 0.24*tsmkHash1F(102+i*3, seed))
			lw := 0.78 + 0.22*taper
			f.lobes = append(f.lobes, tsmkLobe{x: lx, y: ly, r: lr, w: lw})
		}

	case TexSmokeModeDust:
		// Dispersed, slightly wide cloud burst with irregular peripheral wisps.
		f.lobes = make([]tsmkLobe, 0, 8)
		f.lobes = append(f.lobes, tsmkLobe{
			x: (tsmkHash1F(1, seed) - 0.5) * 0.08,
			y: (tsmkHash1F(2, seed) - 0.5) * 0.06,
			r: 0.44,
			w: 0.92,
		})
		for i := range 7 {
			ang := float64(i)*(2.0*math.Pi/7.0) + (tsmkHash1F(20+i*4, seed)-0.5)*0.55
			dist := 0.20 + 0.20*tsmkHash1F(21+i*4, seed)
			lx := math.Cos(ang) * dist * 1.12
			ly := math.Sin(ang) * dist * 0.88
			lr := 0.22 + 0.16*tsmkHash1F(22+i*4, seed)
			lw := 0.58 + 0.30*tsmkHash1F(23+i*4, seed)
			f.lobes = append(f.lobes, tsmkLobe{x: lx, y: ly, r: lr, w: lw})
		}

	case TexSmokeModeExplosion:
		// Dense central core ringed by bold cauliflower smoke lobes.
		f.lobes = make([]tsmkLobe, 0, 8)
		f.lobes = append(f.lobes, tsmkLobe{
			x: (tsmkHash1F(3, seed) - 0.5) * 0.06,
			y: (tsmkHash1F(4, seed) - 0.5) * 0.06,
			r: 0.46,
			w: 1.0,
		})
		for i := range 7 {
			ang := float64(i)*(2.0*math.Pi/7.0) + (tsmkHash1F(40+i*4, seed)-0.5)*0.40
			dist := 0.22 + 0.16*tsmkHash1F(41+i*4, seed)
			lx := math.Cos(ang) * dist
			ly := math.Sin(ang) * dist
			lr := 0.26 + 0.14*tsmkHash1F(42+i*4, seed)
			lw := 0.82 + 0.18*tsmkHash1F(43+i*4, seed)
			f.lobes = append(f.lobes, tsmkLobe{x: lx, y: ly, r: lr, w: lw})
		}

	default: // TexSmokeModePuff
		// Classic billowy volumetric smoke puff: central body + 6 surrounding lobes.
		f.lobes = make([]tsmkLobe, 0, 7)
		f.lobes = append(f.lobes, tsmkLobe{
			x: (tsmkHash1F(5, seed) - 0.5) * 0.06,
			y: (tsmkHash1F(6, seed) - 0.5) * 0.06,
			r: 0.45,
			w: 1.0,
		})
		for i := range 6 {
			ang := float64(i)*(2.0*math.Pi/6.0) + (tsmkHash1F(60+i*4, seed)-0.5)*0.45
			dist := 0.20 + 0.16*tsmkHash1F(61+i*4, seed)
			lx := math.Cos(ang) * dist
			ly := math.Sin(ang) * dist
			lr := 0.25 + 0.15*tsmkHash1F(62+i*4, seed)
			lw := 0.78 + 0.22*tsmkHash1F(63+i*4, seed)
			f.lobes = append(f.lobes, tsmkLobe{x: lx, y: ly, r: lr, w: lw})
		}
	}

	return f
}

// eval returns structural volumetric density and internal ember heat in [0, 1].
func (f *tsmkField) eval(px, py float64) (density, heat float64) {
	// Axis-aligned border mask guarantees 0 alpha on the 1px outer border.
	boxMask := tsmkSmoothstep(f.bxMax, f.bxMax*0.86, math.Abs(px)) *
		tsmkSmoothstep(f.byMax, f.byMax*0.86, math.Abs(py))
	if boxMask <= 0 {
		return 0, 0
	}

	turb := f.opts.Turbulence
	soft := f.opts.Softness
	seed := f.opts.Seed
	phase := f.phaseNorm

	// Periodic domain warp for organic swirling billows.
	qx, qy := px, py
	if turb > 0 {
		warpFreq := 2.2
		if f.opts.Mode == TexSmokeModeDust {
			warpFreq = 2.8
		}
		wx := tsmkPeriodicFBM(px*warpFreq, py*warpFreq, phase, 3, tsmkTimePeriod, seed+101)
		wy := tsmkPeriodicFBM(px*warpFreq+3.7, py*warpFreq-2.3, phase, 3, tsmkTimePeriod, seed+211)
		warpAmp := 0.18 * turb
		qx = px + (wx-0.5)*warpAmp
		qy = py + (wy-0.5)*warpAmp
	}

	// Evaluate soft multi-lobe union envelope.
	lobeField := 0.0
	for _, lb := range f.lobes {
		dx := qx - lb.x
		dy := qy - lb.y
		d := math.Hypot(dx, dy) / lb.r
		if d < 1.35 {
			u := tsmkClamp01(1.0 - d/1.35)
			v := lb.w * u * u * (3.0 - 2.0*u)
			// Smooth union (probabilistic OR) preserves billowy overlaps without harsh ridges.
			lobeField = lobeField + v - lobeField*v*0.72
		}
	}
	lobeField = tsmkClamp01(lobeField)

	switch f.opts.Mode {
	case TexSmokeModePlume:
		// Taper column vertically and softly constrain horizontal spread.
		vEnv := tsmkSmoothstep(0.96, 0.45, math.Abs(py))
		columnW := 0.52 + 0.16*tsmkSmoothstep(0.7, -0.5, py)
		hEnv := tsmkSmoothstep(columnW+0.26, columnW*0.45, math.Abs(px))
		env := tsmkClamp01((0.68*lobeField + 0.32*vEnv*hEnv) * vEnv)

		billow := tsmkBillowFBM(qx*3.0, qy*2.6, phase, 4, tsmkTimePeriod, seed+307)
		detail := tsmkPeriodicFBM(qx*6.2, qy*5.4, phase, 3, tsmkTimePeriod, seed+409)
		noiseMod := 0.55 + (0.34*billow+0.18*detail-0.24)*tsmkClamp01(0.35+0.65*turb)

		combined := env * noiseMod
		lo := 0.16 - 0.08*soft
		hi := lo + 0.22 + 0.46*soft
		density = tsmkSmoothstep(lo, hi, combined) * boxMask
		return tsmkClamp01(density), 0

	case TexSmokeModeDust:
		r := math.Hypot(px*0.92, py*1.08)
		rMask := tsmkSmoothstep(f.rMax, f.rMax*0.76, r)

		billow := tsmkBillowFBM(qx*3.6, qy*3.6, phase, 4, tsmkTimePeriod, seed+503)
		wisp := tsmkPeriodicFBM(qx*7.5, qy*7.5, phase, 3, tsmkTimePeriod, seed+607)
		// Carve delicate wispy curls along the cloud perimeter.
		erode := (1.0 - wisp) * (0.20 + 0.18*tsmkClamp01(turb))
		combined := lobeField*(0.62+0.44*billow) - erode*(1.0-0.45*lobeField)

		lo := 0.18 - 0.06*soft
		hi := lo + 0.30 + 0.52*soft
		// Lower intrinsic density so dust reads airy and wispy.
		density = tsmkSmoothstep(lo, hi, combined) * 0.78 * rMask * boxMask
		return tsmkClamp01(density), 0

	case TexSmokeModeExplosion:
		r := math.Hypot(px, py)
		rMask := tsmkSmoothstep(f.rMax, f.rMax*0.78, r)

		billow := tsmkBillowFBM(qx*3.4, qy*3.4, phase, 4, tsmkTimePeriod, seed+701)
		detail := tsmkPeriodicFBM(qx*7.0, qy*7.0, phase, 3, tsmkTimePeriod, seed+809)
		combined := lobeField * (0.64 + 0.38*billow + 0.14*(detail-0.5)*tsmkClamp01(turb))

		lo := 0.14 - 0.07*soft
		hi := lo + 0.16 + 0.38*soft
		density = tsmkSmoothstep(lo, hi, combined) * rMask * boxMask

		// Glowing internal embers peek through crevices near the core.
		coreFalloff := math.Exp(-(r * r) / 0.17)
		crevice := tsmkSmoothstep(0.66, 0.22, billow)
		spark := tsmkSmoothstep(0.54, 0.86, detail)
		heat = tsmkClamp01(coreFalloff*(0.42+0.88*crevice+0.25*spark)) * tsmkSmoothstep(0.08, 0.35, density)
		return tsmkClamp01(density), heat

	default: // TexSmokeModePuff
		r := math.Hypot(px, py)
		rMask := tsmkSmoothstep(f.rMax, f.rMax*0.78, r)

		billow := tsmkBillowFBM(qx*2.8, qy*2.8, phase, 4, tsmkTimePeriod, seed+907)
		detail := tsmkPeriodicFBM(qx*6.0, qy*6.0, phase, 3, tsmkTimePeriod, seed+1009)
		noiseWeight := 0.35 + 0.45*tsmkClamp01(turb*0.75)
		combined := lobeField * (1.0 - noiseWeight + noiseWeight*(0.72*billow+0.28*detail)*1.38)

		lo := 0.15 - 0.07*soft
		hi := lo + 0.20 + 0.48*soft
		density = tsmkSmoothstep(lo, hi, combined) * rMask * boxMask
		return tsmkClamp01(density), 0
	}
}

// tsmkNormalizePhase wraps phase into [0, 1) so 0.0 and 1.0 map to the exact same value 0.0.
func tsmkNormalizePhase(p float64) float64 {
	n := p - math.Floor(p)
	if n <= 0 || n >= 1.0 {
		return 0
	}
	return n
}

// tsmkBillowFBM evaluates periodic 3D billow noise (rounded cloud puffs) in [0, 1].
func tsmkBillowFBM(x, y, phaseNorm float64, octaves, period int, seed int64) float64 {
	sum := 0.0
	amp := 1.0
	norm := 0.0
	freq := 1.0
	for o := range octaves {
		p := period
		if o > 0 {
			p = period * 2
		}
		v := tsmkPeriodicValueNoise3D(x*freq, y*freq, phaseNorm*float64(p), p, seed+int64(o)*1013)
		// Rounded billow profile: soft domed puffs instead of sharp ridges.
		b := 1.0 - math.Abs(2.0*v-1.0)
		b = b * b * (3.0 - 2.0*b)
		sum += amp * b
		norm += amp
		amp *= 0.5
		freq *= 2.0
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

// tsmkPeriodicFBM evaluates periodic 3D fBm value noise in [0, 1].
func tsmkPeriodicFBM(x, y, phaseNorm float64, octaves, period int, seed int64) float64 {
	sum := 0.0
	amp := 1.0
	norm := 0.0
	freq := 1.0
	for o := range octaves {
		p := period
		if o > 0 {
			p = period * 2
		}
		sum += amp * tsmkPeriodicValueNoise3D(x*freq, y*freq, phaseNorm*float64(p), p, seed+int64(o)*1013)
		norm += amp
		amp *= 0.5
		freq *= 2.0
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

// tsmkPeriodicValueNoise3D evaluates C2-continuous quintic-interpolated 3D value noise periodic in z with period p.
func tsmkPeriodicValueNoise3D(x, y, z float64, p int, seed int64) float64 {
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	iz := int(math.Floor(z))
	fx := x - float64(ix)
	fy := y - float64(iy)
	fz := z - float64(iz)

	sx := fx * fx * fx * (fx*(fx*6.0-15.0) + 10.0)
	sy := fy * fy * fy * (fy*(fy*6.0-15.0) + 10.0)
	sz := fz * fz * fz * (fz*(fz*6.0-15.0) + 10.0)

	z0 := tsmkWrapInt(iz, p)
	z1 := tsmkWrapInt(iz+1, p)

	c000 := tsmkHash3F(ix, iy, z0, seed)
	c100 := tsmkHash3F(ix+1, iy, z0, seed)
	c010 := tsmkHash3F(ix, iy+1, z0, seed)
	c110 := tsmkHash3F(ix+1, iy+1, z0, seed)

	c001 := tsmkHash3F(ix, iy, z1, seed)
	c101 := tsmkHash3F(ix+1, iy, z1, seed)
	c011 := tsmkHash3F(ix, iy+1, z1, seed)
	c111 := tsmkHash3F(ix+1, iy+1, z1, seed)

	x00 := c000 + (c100-c000)*sx
	x10 := c010 + (c110-c010)*sx
	x01 := c001 + (c101-c001)*sx
	x11 := c011 + (c111-c011)*sx

	y0 := x00 + (x10-x00)*sy
	y1 := x01 + (x11-x01)*sy
	return y0 + (y1-y0)*sz
}

func tsmkWrapInt(v, period int) int {
	if period <= 0 {
		return v
	}
	m := v % period
	if m < 0 {
		m += period
	}
	return m
}

func tsmkHash1F(i int, seed int64) float64 {
	return tsmkHash3F(i, 0, 0, seed)
}

func tsmkHash3F(x, y, z int, seed int64) float64 {
	h := uint64(0x517cc1b727220a95) ^
		uint64(seed)*0x9e3779b97f4a7c15 ^
		uint64(int64(x))*0xbf58476d1ce4e5b9 ^
		uint64(int64(y))*0x94d049bb133111eb ^
		uint64(int64(z))*0xd6e8feb86659fd93
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tsmkParseHexRGB(s string) ([3]float64, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	switch len(raw) {
	case 3:
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	case 6:
		// already RRGGBB
	case 8:
		raw = raw[:6]
	default:
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return [3]float64{
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}, nil
}

func tsmkSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tsmkClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tsmkSRGBToLinear(c float64) float64 {
	c = tsmkClamp01(c)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func tsmkLinearToSRGB(c float64) float64 {
	c = tsmkClamp01(c)
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

func tsmkClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tsmkQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tsmkClamp01(v) * 255.0))
}
