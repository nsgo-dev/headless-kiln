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

// TexSparkShape names a procedural game VFX sprite shape.
type TexSparkShape string

const (
	TexSparkFlare     TexSparkShape = "flare"
	TexSparkStar      TexSparkShape = "star"
	TexSparkRing      TexSparkShape = "ring"
	TexSparkShockwave TexSparkShape = "shockwave"
	TexSparkPuff      TexSparkShape = "puff"
	TexSparkSlash     TexSparkShape = "slash"
	TexSparkRuneRing  TexSparkShape = "rune-ring"
	TexSparkSpark     TexSparkShape = "spark"
)

const (
	DefaultTexSparkShape     = TexSparkFlare
	DefaultTexSparkSize      = 256
	DefaultTexSparkWidth     = 256
	DefaultTexSparkHeight    = 256
	MinTexSparkDim           = 16
	MaxTexSparkDim           = 2048
	DefaultTexSparkColor     = "#ff8822"
	DefaultTexSparkCoreColor = "#ffffff"
	DefaultTexSparkSoftness  = 0.35
	MaxTexSparkSoftness      = 10.0
	DefaultTexSparkThickness = 0.15
	MaxTexSparkThickness     = 1.0
	DefaultTexSparkArms      = 6
	MinTexSparkArms          = 3
	MaxTexSparkArms          = 16
	DefaultTexSparkAngle     = 0.0
	DefaultTexSparkNoise     = 0.25
	MinTexSparkNoise         = 0.0
	MaxTexSparkNoise         = 1.0
	DefaultTexSparkSeed      = int64(1)
)

// ListTexSparkShapes returns all supported VFX sprite shape names in canonical order.
func ListTexSparkShapes() []string {
	return []string{
		string(TexSparkFlare),
		string(TexSparkStar),
		string(TexSparkRing),
		string(TexSparkShockwave),
		string(TexSparkPuff),
		string(TexSparkSlash),
		string(TexSparkRuneRing),
		string(TexSparkSpark),
	}
}

// ParseTexSparkShape validates and normalizes a VFX sprite shape name.
func ParseTexSparkShape(raw string) (TexSparkShape, error) {
	s := TexSparkShape(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case TexSparkFlare,
		TexSparkStar,
		TexSparkRing,
		TexSparkShockwave,
		TexSparkPuff,
		TexSparkSlash,
		TexSparkRuneRing,
		TexSparkSpark:
		return s, nil
	default:
		return "", fmt.Errorf("unknown gen tex spark shape %q (want %s)", raw, strings.Join(ListTexSparkShapes(), ", "))
	}
}

// TexSparkOptions configures GenerateTexSpark and GenerateTexSparkFile.
type TexSparkOptions struct {
	Shape       TexSparkShape
	Width       int
	Height      int
	Color       string
	CoreColor   string
	Softness    float64
	Thickness   float64
	Arms        int
	Angle       float64
	Noise       float64
	Premultiply bool
	OpaqueBg    bool
	Seed        int64
}

// DefaultTexSparkOptions returns TexSparkOptions populated with defaults.
func DefaultTexSparkOptions() TexSparkOptions {
	return TexSparkOptions{
		Shape:       DefaultTexSparkShape,
		Width:       DefaultTexSparkWidth,
		Height:      DefaultTexSparkHeight,
		Color:       DefaultTexSparkColor,
		CoreColor:   DefaultTexSparkCoreColor,
		Softness:    DefaultTexSparkSoftness,
		Thickness:   DefaultTexSparkThickness,
		Arms:        DefaultTexSparkArms,
		Angle:       DefaultTexSparkAngle,
		Noise:       DefaultTexSparkNoise,
		Premultiply: false,
		OpaqueBg:    false,
		Seed:        DefaultTexSparkSeed,
	}
}

// TexSparkReport summarizes a generated procedural VFX sprite texture.
type TexSparkReport struct {
	Output         string  `json:"output,omitempty"`
	Shape          string  `json:"shape"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Color          string  `json:"color"`
	CoreColor      string  `json:"coreColor"`
	Softness       float64 `json:"softness"`
	Thickness      float64 `json:"thickness"`
	Arms           int     `json:"arms"`
	Angle          float64 `json:"angle"`
	Noise          float64 `json:"noise"`
	Premultiply    bool    `json:"premultiply"`
	OpaqueBg       bool    `json:"opaqueBg"`
	Seed           int64   `json:"seed"`
	Coverage       float64 `json:"coverage"`
	MaxBorderAlpha float64 `json:"maxBorderAlpha"`
	PeakLuma       float64 `json:"peakLuma"`
}

// GenerateTexSpark synthesizes a deterministic, edge-faded procedural game VFX sprite texture.
func GenerateTexSpark(opts TexSparkOptions) (*image.NRGBA, TexSparkReport, error) {
	shape := opts.Shape
	if strings.TrimSpace(string(shape)) == "" {
		shape = DefaultTexSparkShape
	}
	shape, err := ParseTexSparkShape(string(shape))
	if err != nil {
		return nil, TexSparkReport{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexSparkWidth
	}
	if w < MinTexSparkDim || w > MaxTexSparkDim {
		return nil, TexSparkReport{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexSparkDim, MaxTexSparkDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexSparkHeight
	}
	if h < MinTexSparkDim || h > MaxTexSparkDim {
		return nil, TexSparkReport{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexSparkDim, MaxTexSparkDim, h)
	}

	colorStr := strings.TrimSpace(opts.Color)
	if colorStr == "" {
		colorStr = DefaultTexSparkColor
	}
	outerRGB, err := tspkParseHexRGB(colorStr)
	if err != nil {
		return nil, TexSparkReport{}, diag.Usagef("-color: %v", err)
	}

	coreColorStr := strings.TrimSpace(opts.CoreColor)
	if coreColorStr == "" {
		coreColorStr = DefaultTexSparkCoreColor
	}
	coreRGB, err := tspkParseHexRGB(coreColorStr)
	if err != nil {
		return nil, TexSparkReport{}, diag.Usagef("-core-color: %v", err)
	}

	softness := opts.Softness
	if softness == 0 {
		softness = DefaultTexSparkSoftness
	}
	if math.IsNaN(softness) || math.IsInf(softness, 0) || softness <= 0 || softness > MaxTexSparkSoftness {
		return nil, TexSparkReport{}, fmt.Errorf("media: softness must be > 0 and <= %g, got %v", MaxTexSparkSoftness, softness)
	}

	thickness := opts.Thickness
	if thickness == 0 {
		thickness = DefaultTexSparkThickness
	}
	if math.IsNaN(thickness) || math.IsInf(thickness, 0) || thickness <= 0 || thickness > MaxTexSparkThickness {
		return nil, TexSparkReport{}, fmt.Errorf("media: thickness must be > 0 and <= %g, got %v", MaxTexSparkThickness, thickness)
	}

	arms := opts.Arms
	if arms == 0 {
		arms = DefaultTexSparkArms
	}
	if arms < MinTexSparkArms || arms > MaxTexSparkArms {
		return nil, TexSparkReport{}, fmt.Errorf("media: arms must be between %d and %d, got %d", MinTexSparkArms, MaxTexSparkArms, arms)
	}

	angle := opts.Angle
	if math.IsNaN(angle) || math.IsInf(angle, 0) {
		return nil, TexSparkReport{}, fmt.Errorf("media: angle must be finite, got %v", angle)
	}

	noiseAmt := opts.Noise
	if math.IsNaN(noiseAmt) || math.IsInf(noiseAmt, 0) || noiseAmt < MinTexSparkNoise || noiseAmt > MaxTexSparkNoise {
		return nil, TexSparkReport{}, fmt.Errorf("media: noise must be between %g and %g, got %v", MinTexSparkNoise, MaxTexSparkNoise, noiseAmt)
	}

	resolved := TexSparkOptions{
		Shape:       shape,
		Width:       w,
		Height:      h,
		Color:       colorStr,
		CoreColor:   coreColorStr,
		Softness:    softness,
		Thickness:   thickness,
		Arms:        arms,
		Angle:       angle,
		Noise:       noiseAmt,
		Premultiply: opts.Premultiply,
		OpaqueBg:    opts.OpaqueBg,
		Seed:        opts.Seed,
	}

	outerLin := [3]float64{
		tspkSRGBToLinear(outerRGB[0]),
		tspkSRGBToLinear(outerRGB[1]),
		tspkSRGBToLinear(outerRGB[2]),
	}
	coreLin := [3]float64{
		tspkSRGBToLinear(coreRGB[0]),
		tspkSRGBToLinear(coreRGB[1]),
		tspkSRGBToLinear(coreRGB[2]),
	}

	rad := angle * (math.Pi / 180.0)
	cosA := math.Cos(rad)
	sinA := math.Sin(rad)

	// rMax is strictly <= the distance from center to any 1-pixel border sample,
	// guaranteeing zero border alpha when OpaqueBg is false.
	minDim := w
	if h < minDim {
		minDim = h
	}
	rMax := 1.0 - 1.0/float64(minDim) - 1e-6
	rFadeStart := rMax * 0.78

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	coveredCount := 0
	maxBorderAlpha := 0.0
	peakLuma := 0.0

	for y := range h {
		py := 2.0*((float64(y)+0.5)*invH) - 1.0
		rowOff := y * img.Stride
		isYBorder := y == 0 || y == h-1
		for x := range w {
			px := 2.0*((float64(x)+0.5)*invW) - 1.0
			r := math.Hypot(px, py)

			rx := px*cosA + py*sinA
			ry := -px*sinA + py*cosA

			alpha, heat := tspkEvalShape(resolved, rx, ry, r)
			borderMask := tspkSmoothstep(rMax, rFadeStart, r)
			alpha = tspkClamp01(alpha * borderMask)
			heat = tspkClamp01(heat * borderMask)

			linR := outerLin[0] + (coreLin[0]-outerLin[0])*heat
			linG := outerLin[1] + (coreLin[1]-outerLin[1])*heat
			linB := outerLin[2] + (coreLin[2]-outerLin[2])*heat

			spriteA8 := tspkQuantizeU8(alpha)
			if float64(spriteA8)/255.0 > 0.05 {
				coveredCount++
			}

			var r8, g8, b8, a8 uint8
			if resolved.OpaqueBg {
				// Composite over black in linear space with full opacity for pure additive blending.
				r8 = tspkQuantizeU8(tspkLinearToSRGB(linR * alpha))
				g8 = tspkQuantizeU8(tspkLinearToSRGB(linG * alpha))
				b8 = tspkQuantizeU8(tspkLinearToSRGB(linB * alpha))
				a8 = 255
			} else {
				sr := tspkLinearToSRGB(linR)
				sg := tspkLinearToSRGB(linG)
				sb := tspkLinearToSRGB(linB)
				a8 = spriteA8
				if a8 == 0 {
					r8, g8, b8 = 0, 0, 0
				} else if resolved.Premultiply {
					af := float64(a8) / 255.0
					r8 = min(tspkQuantizeU8(sr*af), a8)
					g8 = min(tspkQuantizeU8(sg*af), a8)
					b8 = min(tspkQuantizeU8(sb*af), a8)
				} else {
					r8 = tspkQuantizeU8(sr)
					g8 = tspkQuantizeU8(sg)
					b8 = tspkQuantizeU8(sb)
				}
			}

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = a8

			if isYBorder || x == 0 || x == w-1 {
				ba := float64(a8) / 255.0
				if ba > maxBorderAlpha {
					maxBorderAlpha = ba
				}
			}

			luma := (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
			if !resolved.OpaqueBg && !resolved.Premultiply {
				luma *= float64(a8) / 255.0
			}
			if luma > peakLuma {
				peakLuma = luma
			}
		}
	}

	report := TexSparkReport{
		Shape:          string(shape),
		Width:          w,
		Height:         h,
		Color:          colorStr,
		CoreColor:      coreColorStr,
		Softness:       softness,
		Thickness:      thickness,
		Arms:           arms,
		Angle:          angle,
		Noise:          noiseAmt,
		Premultiply:    opts.Premultiply,
		OpaqueBg:       opts.OpaqueBg,
		Seed:           opts.Seed,
		Coverage:       float64(coveredCount) / float64(w*h),
		MaxBorderAlpha: maxBorderAlpha,
		PeakLuma:       peakLuma,
	}
	return img, report, nil
}

// GenerateTexSparkFile generates a procedural VFX sprite texture and writes it atomically as PNG.
func GenerateTexSparkFile(outPath string, opts TexSparkOptions) (TexSparkReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexSparkReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexSpark(opts)
	if err != nil {
		return TexSparkReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexSparkReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexSparkReport{}, err
	}
	report.Output = outPath
	return report, nil
}

// tspkEvalShape evaluates the shape's opacity (alpha) and core-color blend (heat) in [0, 1].
func tspkEvalShape(opts TexSparkOptions, rx, ry, r float64) (alpha, heat float64) {
	soft := opts.Softness
	thick := opts.Thickness
	noiseAmt := opts.Noise

	switch opts.Shape {
	case TexSparkStar:
		theta := math.Atan2(ry, rx)
		sharpness := 2.2 + 2.8/(0.25+soft)
		armWave := math.Pow(0.5+0.5*math.Cos(float64(opts.Arms)*theta), sharpness)
		rMod := r
		if noiseAmt > 0 {
			n := tspkFBM(rx*3.0, ry*3.0, 3, opts.Seed)
			rMod = math.Max(0, r+(n-0.5)*0.12*noiseAmt)
		}
		spike := math.Exp(-rMod/(0.07+0.38*armWave*(0.55+0.55*soft))) * (0.25 + 0.75*armWave)
		core := math.Exp(-(r * r) / (0.018 + 0.06*soft*soft))
		glow := 0.35 * math.Exp(-r/(0.16+0.25*soft))
		alpha = tspkClamp01(core + 0.90*spike + glow)
		heat = tspkClamp01(core*1.15 + 0.55*spike*spike)
		return alpha, heat

	case TexSparkRing:
		r0 := 0.56
		hw := 0.5 * thick
		rEff := r
		if noiseAmt > 0 {
			n := tspkFBM(rx*3.5, ry*3.5, 3, opts.Seed)
			rEff = r + (n-0.5)*0.12*noiseAmt
		}
		d := math.Abs(rEff - r0)
		band := tspkSmoothstep(hw+0.02+soft*0.24, hw*0.30, d)
		glow := 0.45 * math.Exp(-d/(0.035+0.16*soft))
		alpha = tspkClamp01(band + glow)
		heat = tspkClamp01(math.Exp(-(d * d) / (0.0008 + 0.40*hw*hw)))
		return alpha, heat

	case TexSparkShockwave:
		rEdge := 0.64
		n1 := tspkFBM(rx*3.5, ry*3.5, 4, opts.Seed)
		rPert := r + (n1-0.5)*0.15*noiseAmt
		var wave float64
		if rPert > rEdge {
			wave = math.Exp(-(rPert - rEdge) / (0.015 + 0.045*soft))
		} else {
			trailW := 0.10 + 0.42*thick + 0.14*soft
			distIn := rEdge - rPert
			inner := math.Exp(-distIn / trailW)
			if noiseAmt > 0 {
				n2 := tspkFBM(rx*5.2, ry*5.2, 4, opts.Seed+131)
				turb := 1.0 - noiseAmt*0.65*(1.0-n2)
				inner *= 0.35 + 0.65*turb
			}
			wave = inner
		}
		crestW := 0.018 + 0.10*thick
		crest := math.Exp(-math.Pow((rPert-rEdge)/crestW, 2.0))
		alpha = tspkClamp01(math.Max(wave, crest))
		heat = tspkClamp01(crest*1.1 + 0.25*alpha*alpha)
		return alpha, heat

	case TexSparkPuff:
		f1 := tspkFBM(rx*2.2, ry*2.2, 4, opts.Seed)
		f2 := tspkFBM(rx*4.4+3.1, ry*4.4-1.7, 3, opts.Seed+257)
		cloud := 0.65*f1 + 0.35*f2
		rEff := r - (cloud-0.5)*0.40*noiseAmt
		env := tspkSmoothstep(0.78+0.10*soft, 0.10, rEff)
		density := env * (1.0 - 0.45*noiseAmt*(1.0-cloud))
		alpha = math.Pow(tspkClamp01(density), 0.72+0.60*soft)
		heat = tspkClamp01(alpha * alpha * (0.45 + 0.55*f1))
		return alpha, heat

	case TexSparkSlash:
		theta := math.Atan2(ry, rx)
		arcSpan := 0.65 * math.Pi
		uAng := math.Abs(theta) / arcSpan
		taper := math.Pow(tspkClamp01(1.0-uAng*uAng), 0.85)
		rCenter := 0.54 - 0.06*(1.0-taper)
		hw := (0.025 + 0.50*thick) * taper
		d := math.Abs(r - rCenter)
		dEff := d
		if noiseAmt > 0 {
			streak := tspkFBM(theta*2.5, r*6.0, 3, opts.Seed)
			dEff = math.Max(0, d+(streak-0.5)*0.05*noiseAmt*taper)
		}
		angMask := tspkSmoothstep(1.02, 0.80, uAng)
		body := tspkSmoothstep(hw+0.018+0.11*soft*taper, hw*0.25, dEff) * angMask
		glow := 0.45 * math.Exp(-d/(0.028+0.09*soft)) * taper
		alpha = tspkClamp01(body + glow)
		heat = tspkClamp01(math.Exp(-(d*d)/(0.0005+0.25*hw*hw+0.0008)) * taper * angMask)
		return alpha, heat

	case TexSparkRuneRing:
		rOuter := 0.70
		rInner := 0.54
		lw := 0.012 + 0.075*thick
		ringOuter := math.Exp(-math.Pow((r-rOuter)/lw, 2.0))
		ringInner := math.Exp(-math.Pow((r-rInner)/(lw*0.85), 2.0))
		ringCore := 0.85 * math.Exp(-math.Pow((r-0.18)/(lw*0.80), 2.0))

		theta := math.Atan2(ry, rx)
		ticks := float64(opts.Arms * 4)
		tickPhase := math.Mod(theta/(2.0*math.Pi)*ticks+ticks, 1.0)
		tickDist := math.Min(tickPhase, 1.0-tickPhase)
		inBand := tspkSmoothstep(rInner-0.01, rInner+0.02, r) * tspkSmoothstep(rOuter+0.01, rOuter-0.02, r)
		tickMask := tspkSmoothstep(0.18, 0.04, tickDist) * inBand

		nSides := float64(opts.Arms)
		sector := 2.0 * math.Pi / nSides
		apothem := rInner * math.Cos(math.Pi/nSides)
		aRel1 := math.Mod(theta+math.Pi+0.5*sector, sector) - 0.5*sector
		dPoly1 := math.Abs(r*math.Cos(aRel1) - apothem)
		polyMask := tspkSmoothstep(rInner+lw*2.5, rInner, r)
		poly1 := math.Exp(-math.Pow(dPoly1/(lw*0.85), 2.0)) * polyMask

		aRel2 := math.Mod(theta+math.Pi, sector) - 0.5*sector
		dPoly2 := math.Abs(r*math.Cos(aRel2) - apothem)
		poly2 := 0.75 * math.Exp(-math.Pow(dPoly2/(lw*0.75), 2.0)) * polyMask

		crisp := math.Max(math.Max(ringOuter, ringInner), math.Max(math.Max(tickMask*0.9, math.Max(poly1, poly2)), ringCore))
		if noiseAmt > 0 {
			shimmer := 0.82 + 0.18*tspkFBM(rx*5.0, ry*5.0, 3, opts.Seed)
			crisp *= 1.0 - noiseAmt*(1.0-shimmer)
		}
		aura := 0.25 * math.Exp(-math.Abs(r-0.62)/(0.055+0.11*soft))
		alpha = tspkClamp01(crisp + aura)
		heat = tspkClamp01(crisp * crisp)
		return alpha, heat

	case TexSparkSpark:
		// Directional ember streak along +rx (rotated by -angle): hot head at rx=+0.28, tapered tail to rx=-0.78.
		t := (0.28 - rx) / 1.06
		headD := math.Hypot((rx-0.28)*2.4, ry*4.0)
		head := math.Exp(-(headD * headD) / (0.10 + 0.32*soft*soft))

		longEnv := tspkSmoothstep(1.0, 0.06, t) * tspkSmoothstep(-0.18, 0.02, t)
		hw0 := 0.035 + 0.26*thick
		localHW := hw0 * (0.12 + 0.88*math.Pow(tspkClamp01(1.0-t), 0.7))
		wobble := 0.0
		if noiseAmt > 0 {
			wobble = (tspkFBM(rx*4.0, ry*4.0, 3, opts.Seed) - 0.5) * 0.08 * noiseAmt * tspkClamp01(t)
		}
		dY := math.Abs(ry - wobble)
		tail := math.Exp(-math.Pow(dY/(localHW+0.015+0.035*soft), 2.0)) * longEnv
		streakGlow := 0.35 * math.Exp(-dY/(localHW*2.2+0.04+0.08*soft)) * longEnv
		alpha = tspkClamp01(math.Max(head, tail) + streakGlow)
		heat = tspkClamp01(head*1.15 + 0.65*tail*tail*tspkClamp01(1.0-0.65*t))
		return alpha, heat

	default: // TexSparkFlare
		core := math.Exp(-(r * r) / (0.012 + 0.048*soft*soft))
		halo := math.Exp(-r / (0.14 + 0.34*soft))
		if noiseAmt > 0 {
			n := tspkFBM(rx*3.2, ry*3.2, 3, opts.Seed)
			halo *= 1.0 - 0.35*noiseAmt*(1.0-n)
		}
		hRay := math.Exp(-math.Abs(ry)/(0.018+0.038*soft)) * math.Exp(-math.Abs(rx)/(0.40+0.24*soft))
		vRay := 0.55 * math.Exp(-math.Abs(rx)/(0.018+0.038*soft)) * math.Exp(-math.Abs(ry)/(0.28+0.18*soft))
		d1 := math.Abs(rx+ry) * 0.7071067811865476
		d2 := math.Abs(rx-ry) * 0.7071067811865476
		diagRay := 0.25 * (math.Exp(-d1/0.025)*math.Exp(-d2/0.24) + math.Exp(-d2/0.025)*math.Exp(-d1/0.24))
		alpha = tspkClamp01(core + 0.65*halo + 0.55*hRay + 0.40*vRay + diagRay)
		heat = tspkClamp01(core*1.15 + 0.35*hRay + 0.20*vRay + 0.15*halo*halo)
		return alpha, heat
	}
}

// tspkFBM evaluates deterministic 2D fractal Brownian motion value noise in [0, 1].
func tspkFBM(x, y float64, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 1.0
	norm := 0.0
	freq := 1.0
	for o := range octaves {
		sum += amp * tspkValueNoise2D(x*freq, y*freq, seed+int64(o)*1013)
		norm += amp
		amp *= 0.5
		freq *= 2.0
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

// tspkValueNoise2D evaluates C2-continuous quintic-interpolated 2D value noise in [0, 1].
func tspkValueNoise2D(x, y float64, seed int64) float64 {
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	sx := fx * fx * fx * (fx*(fx*6.0-15.0) + 10.0)
	sy := fy * fy * fy * (fy*(fy*6.0-15.0) + 10.0)

	v00 := tspkHash2F(ix, iy, seed)
	v10 := tspkHash2F(ix+1, iy, seed)
	v01 := tspkHash2F(ix, iy+1, seed)
	v11 := tspkHash2F(ix+1, iy+1, seed)

	top := v00 + (v10-v00)*sx
	bot := v01 + (v11-v01)*sx
	return top + (bot-top)*sy
}

// tspkHash2F returns a deterministic pseudo-random float64 in [0, 1) from (x, y, seed).
func tspkHash2F(x, y int, seed int64) float64 {
	h := uint64(0x517cc1b727220a95) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

// tspkParseHexRGB parses #RGB, #RRGGBB, or #RRGGBBAA into normalized [0, 1] sRGB channels.
func tspkParseHexRGB(s string) ([3]float64, error) {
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

func tspkSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tspkClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tspkSRGBToLinear(c float64) float64 {
	c = tspkClamp01(c)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func tspkLinearToSRGB(c float64) float64 {
	c = tspkClamp01(c)
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

func tspkClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tspkQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tspkClamp01(v) * 255.0))
}
