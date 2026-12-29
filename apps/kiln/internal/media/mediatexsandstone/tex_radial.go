package mediatexsandstone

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

// TexRadialShape names a procedural radial VFX sprite shape.
type TexRadialShape string

const (
	TexRadialShapeGlow      TexRadialShape = "glow"
	TexRadialShapeRing      TexRadialShape = "ring"
	TexRadialShapeStarburst TexRadialShape = "starburst"
	TexRadialShapeVortex    TexRadialShape = "vortex"
	TexRadialShapeHalo      TexRadialShape = "halo"
)

const (
	DefaultTexRadialShape      = TexRadialShapeGlow
	DefaultTexRadialWidth      = 256
	DefaultTexRadialHeight     = 256
	MinTexRadialDim            = 16
	MaxTexRadialDim            = 4096
	DefaultTexRadialFalloff    = 2.2
	MinTexRadialFalloff        = 0.2
	MaxTexRadialFalloff        = 16.0
	DefaultTexRadialRadius     = 0.65
	MinTexRadialRadius         = 0.05
	MaxTexRadialRadius         = 0.95
	DefaultTexRadialThickness  = 0.12
	MinTexRadialThickness      = 0.01
	MaxTexRadialThickness      = 0.5
	DefaultTexRadialRays       = 6
	MinTexRadialRays           = 1
	MaxTexRadialRays           = 32
	DefaultTexRadialTwist      = 3.0
	MinTexRadialTwist          = -20.0
	MaxTexRadialTwist          = 20.0
	DefaultTexRadialNoise      = 0.0
	MinTexRadialNoise          = 0.0
	MaxTexRadialNoise          = 1.0
	DefaultTexRadialInnerColor = "#FFFFFF"
	DefaultTexRadialOuterColor = "#38BDF8"
	DefaultTexRadialAlpha      = true
	DefaultTexRadialSeed       = int64(1)
)

// ListTexRadialShapes returns all supported radial VFX sprite shape names in canonical order.
func ListTexRadialShapes() []string {
	return []string{
		string(TexRadialShapeGlow),
		string(TexRadialShapeRing),
		string(TexRadialShapeStarburst),
		string(TexRadialShapeVortex),
		string(TexRadialShapeHalo),
	}
}

// ParseTexRadialShape validates and normalizes a radial VFX sprite shape name.
func ParseTexRadialShape(raw string) (TexRadialShape, error) {
	s := TexRadialShape(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case TexRadialShapeGlow,
		TexRadialShapeRing,
		TexRadialShapeStarburst,
		TexRadialShapeVortex,
		TexRadialShapeHalo:
		return s, nil
	default:
		return "", fmt.Errorf("unknown radial shape %q (want %s)", raw, strings.Join(ListTexRadialShapes(), ", "))
	}
}

// TexRadialOptions configures GenerateTexRadial and GenerateTexRadialFile.
type TexRadialOptions struct {
	Width      int
	Height     int
	Shape      TexRadialShape
	Falloff    float64
	Radius     float64
	Thickness  float64
	Rays       int
	Twist      float64
	Noise      float64
	InnerColor string
	OuterColor string
	Alpha      bool
	Seed       int64
}

// DefaultTexRadialOptions returns TexRadialOptions populated with defaults.
func DefaultTexRadialOptions() TexRadialOptions {
	return TexRadialOptions{
		Width:      DefaultTexRadialWidth,
		Height:     DefaultTexRadialHeight,
		Shape:      DefaultTexRadialShape,
		Falloff:    DefaultTexRadialFalloff,
		Radius:     DefaultTexRadialRadius,
		Thickness:  DefaultTexRadialThickness,
		Rays:       DefaultTexRadialRays,
		Twist:      DefaultTexRadialTwist,
		Noise:      DefaultTexRadialNoise,
		InnerColor: DefaultTexRadialInnerColor,
		OuterColor: DefaultTexRadialOuterColor,
		Alpha:      DefaultTexRadialAlpha,
		Seed:       DefaultTexRadialSeed,
	}
}

// TexRadialReport summarizes a generated radial VFX sprite texture.
type TexRadialReport struct {
	Output         string  `json:"output,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Shape          string  `json:"shape"`
	Alpha          bool    `json:"alpha"`
	MeanIntensity  float64 `json:"meanIntensity"`
	PeakIntensity  float64 `json:"peakIntensity"`
	BorderMaxAlpha float64 `json:"borderMaxAlpha"`
}

// GenerateTexRadial synthesizes a deterministic, anti-aliased, zero-edge-clipping radial VFX sprite.
func GenerateTexRadial(opts TexRadialOptions) (*image.NRGBA, TexRadialReport, error) {
	shape := opts.Shape
	if strings.TrimSpace(string(shape)) == "" {
		shape = DefaultTexRadialShape
	}
	shape, err := ParseTexRadialShape(string(shape))
	if err != nil {
		return nil, TexRadialReport{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexRadialWidth
	}
	if w < MinTexRadialDim || w > MaxTexRadialDim {
		return nil, TexRadialReport{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexRadialDim, MaxTexRadialDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexRadialHeight
	}
	if h < MinTexRadialDim || h > MaxTexRadialDim {
		return nil, TexRadialReport{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexRadialDim, MaxTexRadialDim, h)
	}

	falloff := opts.Falloff
	if falloff == 0 {
		falloff = DefaultTexRadialFalloff
	}
	if math.IsNaN(falloff) || math.IsInf(falloff, 0) || falloff < MinTexRadialFalloff || falloff > MaxTexRadialFalloff {
		return nil, TexRadialReport{}, fmt.Errorf("media: falloff must be between %g and %g, got %v", MinTexRadialFalloff, MaxTexRadialFalloff, falloff)
	}

	radius := opts.Radius
	if radius == 0 {
		radius = DefaultTexRadialRadius
	}
	if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < MinTexRadialRadius || radius > MaxTexRadialRadius {
		return nil, TexRadialReport{}, fmt.Errorf("media: radius must be between %g and %g, got %v", MinTexRadialRadius, MaxTexRadialRadius, radius)
	}

	thickness := opts.Thickness
	if thickness == 0 {
		thickness = DefaultTexRadialThickness
	}
	if math.IsNaN(thickness) || math.IsInf(thickness, 0) || thickness < MinTexRadialThickness || thickness > MaxTexRadialThickness {
		return nil, TexRadialReport{}, fmt.Errorf("media: thickness must be between %g and %g, got %v", MinTexRadialThickness, MaxTexRadialThickness, thickness)
	}

	rays := opts.Rays
	if rays == 0 {
		rays = DefaultTexRadialRays
	}
	if rays < MinTexRadialRays || rays > MaxTexRadialRays {
		return nil, TexRadialReport{}, fmt.Errorf("media: rays must be between %d and %d, got %d", MinTexRadialRays, MaxTexRadialRays, rays)
	}

	twist := opts.Twist
	if math.IsNaN(twist) || math.IsInf(twist, 0) || twist < MinTexRadialTwist || twist > MaxTexRadialTwist {
		return nil, TexRadialReport{}, fmt.Errorf("media: twist must be between %g and %g, got %v", MinTexRadialTwist, MaxTexRadialTwist, twist)
	}

	noiseAmt := opts.Noise
	if math.IsNaN(noiseAmt) || math.IsInf(noiseAmt, 0) || noiseAmt < MinTexRadialNoise || noiseAmt > MaxTexRadialNoise {
		return nil, TexRadialReport{}, fmt.Errorf("media: noise must be between %g and %g, got %v", MinTexRadialNoise, MaxTexRadialNoise, noiseAmt)
	}

	innerStr := strings.TrimSpace(opts.InnerColor)
	if innerStr == "" {
		innerStr = DefaultTexRadialInnerColor
	}
	innerRGB, err := tradParseHexRGB(innerStr)
	if err != nil {
		return nil, TexRadialReport{}, diag.Usagef("-core-color: %v", err)
	}

	outerStr := strings.TrimSpace(opts.OuterColor)
	if outerStr == "" {
		outerStr = DefaultTexRadialOuterColor
	}
	outerRGB, err := tradParseHexRGB(outerStr)
	if err != nil {
		return nil, TexRadialReport{}, diag.Usagef("-color: %v", err)
	}

	resolved := TexRadialOptions{
		Width:      w,
		Height:     h,
		Shape:      shape,
		Falloff:    falloff,
		Radius:     radius,
		Thickness:  thickness,
		Rays:       rays,
		Twist:      twist,
		Noise:      noiseAmt,
		InnerColor: innerStr,
		OuterColor: outerStr,
		Alpha:      opts.Alpha,
		Seed:       opts.Seed,
	}

	innerLin := [3]float64{
		tradSRGBToLinear(innerRGB[0]),
		tradSRGBToLinear(innerRGB[1]),
		tradSRGBToLinear(innerRGB[2]),
	}
	outerLin := [3]float64{
		tradSRGBToLinear(outerRGB[0]),
		tradSRGBToLinear(outerRGB[1]),
		tradSRGBToLinear(outerRGB[2]),
	}

	// rMax is strictly smaller than the radial distance of any 1-pixel border sample,
	// guaranteeing zero border clipping on all aspect ratios.
	minDim := w
	if h < minDim {
		minDim = h
	}
	rMax := 1.0 - 1.0/float64(minDim) - 1e-6
	rFadeStart := rMax * 0.82

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	sumIntensity := 0.0
	peakIntensity := 0.0
	borderMaxAlpha := 0.0

	for y := range h {
		py := 2.0*((float64(y)+0.5)*invH) - 1.0
		rowOff := y * img.Stride
		isYBorder := y == 0 || y == h-1
		for x := range w {
			px := 2.0*((float64(x)+0.5)*invW) - 1.0
			r := math.Hypot(px, py)

			intensity, heat := tradEvalShape(resolved, px, py, r, rMax)
			borderMask := tradSmoothstep(rMax, rFadeStart, r)
			intensity = tradClamp01(intensity * borderMask)
			heat = tradClamp01(heat * borderMask)

			sumIntensity += intensity
			if intensity > peakIntensity {
				peakIntensity = intensity
			}

			linR := outerLin[0] + (innerLin[0]-outerLin[0])*heat
			linG := outerLin[1] + (innerLin[1]-outerLin[1])*heat
			linB := outerLin[2] + (innerLin[2]-outerLin[2])*heat

			var r8, g8, b8, a8 uint8
			if resolved.Alpha {
				a8 = tradQuantizeU8(intensity)
				if a8 == 0 {
					r8, g8, b8 = 0, 0, 0
				} else {
					r8 = tradQuantizeU8(tradLinearToSRGB(linR))
					g8 = tradQuantizeU8(tradLinearToSRGB(linG))
					b8 = tradQuantizeU8(tradLinearToSRGB(linB))
				}
			} else {
				// Additive RGB over opaque black in linear space.
				r8 = tradQuantizeU8(tradLinearToSRGB(linR * intensity))
				g8 = tradQuantizeU8(tradLinearToSRGB(linG * intensity))
				b8 = tradQuantizeU8(tradLinearToSRGB(linB * intensity))
				a8 = 255
			}

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = a8

			if isYBorder || x == 0 || x == w-1 {
				ba := float64(a8) / 255.0
				if ba > borderMaxAlpha {
					borderMaxAlpha = ba
				}
			}
		}
	}

	report := TexRadialReport{
		Width:          w,
		Height:         h,
		Shape:          string(shape),
		Alpha:          resolved.Alpha,
		MeanIntensity:  sumIntensity / float64(w*h),
		PeakIntensity:  peakIntensity,
		BorderMaxAlpha: borderMaxAlpha,
	}
	return img, report, nil
}

// GenerateTexRadialFile generates a procedural radial VFX sprite texture and writes it atomically as PNG.
func GenerateTexRadialFile(outPath string, opts TexRadialOptions) (TexRadialReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexRadialReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexRadial(opts)
	if err != nil {
		return TexRadialReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexRadialReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexRadialReport{}, err
	}
	report.Output = outPath
	return report, nil
}

// tradEvalShape evaluates normalized sprite intensity and core-color blend (heat) in [0, 1].
func tradEvalShape(opts TexRadialOptions, px, py, r, rMax float64) (intensity, heat float64) {
	falloff := opts.Falloff
	noiseAmt := opts.Noise

	switch opts.Shape {
	case TexRadialShapeRing:
		rEff := r
		if noiseAmt > 0 {
			n := tradFBM(px*3.5, py*3.5, 3, opts.Seed)
			rEff = r + (n-0.5)*0.14*noiseAmt
		}
		d := math.Abs(rEff - opts.Radius)
		sigma := opts.Thickness * 0.5
		k := 0.45 * falloff
		band := math.Exp(-math.Pow(d/sigma, 2.0) * k)
		softGlow := 0.25 * math.Exp(-d/(sigma*1.8+0.02))
		intensity = tradClamp01(band + softGlow*math.Exp(-d/(sigma*2.2+0.04)))
		heat = tradClamp01(math.Exp(-math.Pow(d/(sigma*0.55), 2.0)))
		return intensity, heat

	case TexRadialShapeStarburst:
		theta := math.Atan2(py, px)
		rayCos := 0.5 + 0.5*math.Cos(float64(opts.Rays)*theta)
		sharp := 1.4 + 1.6*falloff
		rayWave := math.Pow(rayCos, sharp)
		rEff := r
		if noiseAmt > 0 {
			n := tradFBM(px*3.2, py*3.2, 3, opts.Seed)
			rEff = math.Max(0, r+(n-0.5)*0.12*noiseAmt)
		}
		u := tradClamp01(1.0 - r/rMax)
		rayReach := 0.14 + 0.80*rayWave
		rays := math.Pow(tradClamp01(1.0-rEff/(rMax*rayReach)), 1.0+0.35*falloff) * (0.25 + 0.75*rayWave)
		core := math.Exp(-(r * r) / (0.022 + 0.045/math.Max(0.4, falloff)))
		ambient := 0.30 * math.Pow(u, falloff)
		intensity = tradClamp01(core + 0.90*rays + ambient)
		heat = tradClamp01(core*1.15 + 0.55*rays*rays)
		return intensity, heat

	case TexRadialShapeVortex:
		theta := math.Atan2(py, px)
		phase := float64(opts.Rays)*theta + opts.Twist*r*math.Pi
		if noiseAmt > 0 {
			n := tradFBM(px*3.2, py*3.2, 3, opts.Seed)
			phase += (n - 0.5) * 2.4 * noiseAmt
		}
		arm := math.Pow(0.5+0.5*math.Cos(phase), 1.1+0.4*falloff)
		u := tradClamp01(1.0 - r/rMax)
		radialEnv := math.Pow(u, 0.55+0.32*falloff)
		swirl := arm * radialEnv * tradSmoothstep(0.02, 0.20, r)
		core := 0.85 * math.Exp(-(r*r)/0.035)
		aura := 0.22 * math.Pow(u, falloff)
		intensity = tradClamp01(core + 0.95*swirl + aura)
		heat = tradClamp01(core + 0.65*swirl*swirl)
		return intensity, heat

	case TexRadialShapeHalo:
		theta := math.Atan2(py, px)
		rEff := r
		if noiseAmt > 0 {
			n := tradFBM(px*3.6, py*3.6, 3, opts.Seed)
			rEff = r + (n-0.5)*0.10*noiseAmt
		}
		rOuter := opts.Radius
		rInner := opts.Radius * 0.68
		sigmaOuter := opts.Thickness * 0.45
		sigmaInner := opts.Thickness * 0.32
		k := 0.45 * falloff

		harmOuter := 0.76 + 0.18*math.Cos(float64(opts.Rays)*theta) + 0.06*math.Cos(float64(opts.Rays*2)*theta)
		harmInner := 0.82 + 0.18*math.Cos(float64(opts.Rays)*theta+math.Pi/float64(opts.Rays))

		ringOuter := math.Exp(-math.Pow((rEff-rOuter)/sigmaOuter, 2.0)*k) * harmOuter
		ringInner := 0.82 * math.Exp(-math.Pow((rEff-rInner)/sigmaInner, 2.0)*k) * harmInner
		midR := 0.5 * (rOuter + rInner)
		midW := opts.Thickness*1.2 + 0.08
		midAura := 0.24 * math.Exp(-math.Pow((rEff-midR)/midW, 2.0))

		intensity = tradClamp01(math.Max(ringOuter, ringInner) + midAura)
		heat = tradClamp01(math.Max(ringOuter*ringOuter, ringInner*ringInner))
		return intensity, heat

	default: // TexRadialShapeGlow
		rEff := r
		cloud := 1.0
		if noiseAmt > 0 {
			n := tradFBM(px*3.0, py*3.0, 3, opts.Seed)
			rEff = math.Max(0, r+(n-0.5)*0.20*noiseAmt)
			cloud = 1.0 - 0.35*noiseAmt*(1.0-n)
		}
		u := tradClamp01(1.0 - rEff/rMax)
		intensity = tradClamp01(math.Pow(u, falloff) * cloud)
		heat = tradClamp01(math.Pow(u, falloff*1.45))
		return intensity, heat
	}
}

// tradFBM evaluates deterministic 2D fractal Brownian motion value noise in [0, 1].
func tradFBM(x, y float64, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 1.0
	norm := 0.0
	freq := 1.0
	for o := range octaves {
		sum += amp * tradValueNoise2D(x*freq, y*freq, seed+int64(o)*1013)
		norm += amp
		amp *= 0.5
		freq *= 2.0
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

// tradValueNoise2D evaluates C2-continuous quintic-interpolated 2D value noise in [0, 1].
func tradValueNoise2D(x, y float64, seed int64) float64 {
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	sx := fx * fx * fx * (fx*(fx*6.0-15.0) + 10.0)
	sy := fy * fy * fy * (fy*(fy*6.0-15.0) + 10.0)

	v00 := tradHash2F(ix, iy, seed)
	v10 := tradHash2F(ix+1, iy, seed)
	v01 := tradHash2F(ix, iy+1, seed)
	v11 := tradHash2F(ix+1, iy+1, seed)

	top := v00 + (v10-v00)*sx
	bot := v01 + (v11-v01)*sx
	return top + (bot-top)*sy
}

// tradHash2F returns a deterministic pseudo-random float64 in [0, 1) from (x, y, seed).
func tradHash2F(x, y int, seed int64) float64 {
	h := uint64(0x517cc1b727220a95) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

// tradParseHexRGB parses #RGB, #RRGGBB, or #RRGGBBAA into normalized [0, 1] sRGB channels.
func tradParseHexRGB(s string) ([3]float64, error) {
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

func tradSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tradClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tradSRGBToLinear(c float64) float64 {
	c = tradClamp01(c)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func tradLinearToSRGB(c float64) float64 {
	c = tradClamp01(c)
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

func tradClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tradQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tradClamp01(v) * 255.0))
}
