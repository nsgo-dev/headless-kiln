package mediatexnormal2height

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

// TexNeonMode names a procedural neon tube signboard or hologram pattern mode.
type TexNeonMode string

const (
	TexNeonModeFrame     TexNeonMode = "frame"
	TexNeonModeArrow     TexNeonMode = "arrow"
	TexNeonModeSynthwave TexNeonMode = "synthwave"
	TexNeonModeBars      TexNeonMode = "bars"
	TexNeonModeEmblem    TexNeonMode = "emblem"
)

// TexNeonPalette names a dual-color neon emission palette.
type TexNeonPalette string

const (
	TexNeonPaletteCyberPink TexNeonPalette = "cyber-pink"
	TexNeonPaletteOutrun    TexNeonPalette = "outrun"
	TexNeonPaletteToxicLime TexNeonPalette = "toxic-lime"
	TexNeonPaletteAmberNoir TexNeonPalette = "amber-noir"
	TexNeonPaletteIceBlue   TexNeonPalette = "ice-blue"
)

const (
	DefaultTexNeonMode      = TexNeonModeFrame
	DefaultTexNeonPalette   = TexNeonPaletteCyberPink
	DefaultTexNeonWidth     = 512
	DefaultTexNeonHeight    = 512
	MinTexNeonDim           = 64
	MaxTexNeonDim           = 4096
	DefaultTexNeonTubeWidth = 4.0
	MinTexNeonTubeWidth     = 1.0
	MaxTexNeonTubeWidth     = 24.0
	DefaultTexNeonGlow      = 18.0
	MinTexNeonGlow          = 2.0
	MaxTexNeonGlow          = 64.0
	DefaultTexNeonScanlines = 0.0
	MinTexNeonScanlines     = 0.0
	MaxTexNeonScanlines     = 1.0
	DefaultTexNeonSeed      = int64(1)
)

const (
	tnonInf   = 1e18
	tnonSqrt3 = 1.732050807568877293527446341505872367
)

// ListTexNeonModes returns all supported texneon modes in canonical order.
func ListTexNeonModes() []string {
	return []string{
		string(TexNeonModeFrame),
		string(TexNeonModeArrow),
		string(TexNeonModeSynthwave),
		string(TexNeonModeBars),
		string(TexNeonModeEmblem),
	}
}

// ParseTexNeonMode validates and normalizes a texneon mode name.
func ParseTexNeonMode(raw string) (TexNeonMode, error) {
	m := TexNeonMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexNeonModeFrame,
		TexNeonModeArrow,
		TexNeonModeSynthwave,
		TexNeonModeBars,
		TexNeonModeEmblem:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex neon mode %q (want %s)", raw, strings.Join(ListTexNeonModes(), ", "))
	}
}

// ListTexNeonPalettes returns all supported texneon palettes in canonical order.
func ListTexNeonPalettes() []string {
	return []string{
		string(TexNeonPaletteCyberPink),
		string(TexNeonPaletteOutrun),
		string(TexNeonPaletteToxicLime),
		string(TexNeonPaletteAmberNoir),
		string(TexNeonPaletteIceBlue),
	}
}

// ParseTexNeonPalette validates and normalizes a texneon palette name.
func ParseTexNeonPalette(raw string) (TexNeonPalette, error) {
	p := TexNeonPalette(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexNeonPaletteCyberPink,
		TexNeonPaletteOutrun,
		TexNeonPaletteToxicLime,
		TexNeonPaletteAmberNoir,
		TexNeonPaletteIceBlue:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex neon palette %q (want %s)", raw, strings.Join(ListTexNeonPalettes(), ", "))
	}
}

// TexNeonOptions configures GenerateTexNeon and GenerateTexNeonFile.
// Zero-value numeric and string fields use defaults.
type TexNeonOptions struct {
	Width          int
	Height         int
	Mode           TexNeonMode
	Palette        TexNeonPalette
	TubeWidth      float64
	Glow           float64
	PrimaryColor   string
	SecondaryColor string
	Transparent    bool
	Scanlines      float64
	Seed           int64
}

// DefaultTexNeonOptions returns TexNeonOptions populated with defaults.
func DefaultTexNeonOptions() TexNeonOptions {
	return TexNeonOptions{
		Width:       DefaultTexNeonWidth,
		Height:      DefaultTexNeonHeight,
		Mode:        DefaultTexNeonMode,
		Palette:     DefaultTexNeonPalette,
		TubeWidth:   DefaultTexNeonTubeWidth,
		Glow:        DefaultTexNeonGlow,
		Transparent: false,
		Scanlines:   DefaultTexNeonScanlines,
		Seed:        DefaultTexNeonSeed,
	}
}

// TexNeonReport summarizes a generated procedural neon emissive texture.
type TexNeonReport struct {
	Output        string  `json:"output,omitempty"`
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	Mode          string  `json:"mode"`
	Palette       string  `json:"palette"`
	TubeWidth     float64 `json:"tubeWidth"`
	Glow          float64 `json:"glow"`
	Transparent   bool    `json:"transparent"`
	Scanlines     float64 `json:"scanlines"`
	Seed          int64   `json:"seed"`
	TubeCoverage  float64 `json:"tubeCoverage"`
	MeanLuminance float64 `json:"meanLuminance"`
	PeakLuminance float64 `json:"peakLuminance"`
}

type tnonRGB struct {
	r, g, b float64
}

type tnonSample struct {
	d1, d2 float64
	w1, w2 float64
}

type tnonParams struct {
	width       int
	height      int
	mode        TexNeonMode
	palette     TexNeonPalette
	tubeWidth   float64
	glow        float64
	primary     tnonRGB
	secondary   tnonRGB
	bg          tnonRGB
	transparent bool
	scanlines   float64
	seed        int64
	segWeights  [16]float64
	barLevels   [12]float64
}

// GenerateTexNeon synthesizes a procedural cyberpunk neon tube signboard,
// synthwave sunset/grid, glowing arrow sign, equalizer bar strip, or geometric emblem.
func GenerateTexNeon(opts TexNeonOptions) (*image.NRGBA, TexNeonReport, error) {
	p, err := tnonResolve(opts)
	if err != nil {
		return nil, TexNeonReport{}, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	rHalf := p.tubeWidth * 0.5
	coreRadius := math.Max(0.35, rHalf*0.58)
	haloInnerScale := p.glow * 0.28
	haloOuterScale := p.glow * 1.15
	haloCutoff := p.glow * 5.5

	tubeCount := 0
	sumLuma := 0.0
	peakLuma := 0.0

	for y := range p.height {
		py := float64(y) + 0.5
		rowOff := y * img.Stride

		scanFactor := 1.0
		if p.scanlines > 0 {
			wave := 0.5 + 0.5*math.Sin(py*math.Pi*0.5)
			scanFactor = 1.0 - p.scanlines*0.42*wave
		}

		for x := range p.width {
			px := float64(x) + 0.5
			s := tnonEvalScene(&p, px, py)

			core1, jacket1, halo1, alpha1 := tnonTubeResponse(s.d1, s.w1, rHalf, coreRadius, haloInnerScale, haloOuterScale, haloCutoff)
			core2, jacket2, halo2, alpha2 := tnonTubeResponse(s.d2, s.w2, rHalf, coreRadius, haloInnerScale, haloOuterScale, haloCutoff)

			if jacket1 > 0.25 || jacket2 > 0.25 {
				tubeCount++
			}

			lightR := p.primary.r*(halo1+0.92*jacket1) + 1.25*core1 +
				p.secondary.r*(halo2+0.92*jacket2) + 1.25*core2
			lightG := p.primary.g*(halo1+0.92*jacket1) + 1.25*core1 +
				p.secondary.g*(halo2+0.92*jacket2) + 1.25*core2
			lightB := p.primary.b*(halo1+0.92*jacket1) + 1.25*core1 +
				p.secondary.b*(halo2+0.92*jacket2) + 1.25*core2

			var outR, outG, outB, outA float64
			if p.transparent {
				outA = tnonClamp01(1.0 - (1.0-alpha1)*(1.0-alpha2))
				if outA < 1e-4 {
					outA = 0
				} else {
					norm := math.Max(outA, 0.35)
					outR = tnonShoulder(lightR/norm) * scanFactor
					outG = tnonShoulder(lightG/norm) * scanFactor
					outB = tnonShoulder(lightB/norm) * scanFactor
					outA = tnonClamp01(outA * (1.0 - p.scanlines*0.18*(1.0-scanFactor)))
				}
			} else {
				bgMod := tnonBackingMod(px, py, p.seed)
				outR = tnonShoulder(p.bg.r*bgMod+lightR) * scanFactor
				outG = tnonShoulder(p.bg.g*bgMod+lightG) * scanFactor
				outB = tnonShoulder(p.bg.b*bgMod+lightB) * scanFactor
				outA = 1.0
			}

			r8 := tnonQuantizeU8(outR)
			g8 := tnonQuantizeU8(outG)
			b8 := tnonQuantizeU8(outB)
			a8 := tnonQuantizeU8(outA)

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = a8

			luma := (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0 * (float64(a8) / 255.0)
			sumLuma += luma
			if luma > peakLuma {
				peakLuma = luma
			}
		}
	}

	totalPx := float64(p.width * p.height)
	report := TexNeonReport{
		Width:         p.width,
		Height:        p.height,
		Mode:          string(p.mode),
		Palette:       string(p.palette),
		TubeWidth:     p.tubeWidth,
		Glow:          p.glow,
		Transparent:   p.transparent,
		Scanlines:     p.scanlines,
		Seed:          p.seed,
		TubeCoverage:  tnonRound6(float64(tubeCount) / totalPx),
		MeanLuminance: tnonRound6(sumLuma / totalPx),
		PeakLuminance: tnonRound6(peakLuma),
	}
	return img, report, nil
}

// GenerateTexNeonFile generates a procedural neon emissive texture and writes it atomically as PNG.
func GenerateTexNeonFile(outPath string, opts TexNeonOptions) (TexNeonReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexNeonReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexNeon(opts)
	if err != nil {
		return TexNeonReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexNeonReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexNeonReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tnonResolve(opts TexNeonOptions) (tnonParams, error) {
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexNeonMode
	}
	mode, err := ParseTexNeonMode(string(mode))
	if err != nil {
		return tnonParams{}, fmt.Errorf("media: %w", err)
	}

	palette := opts.Palette
	if strings.TrimSpace(string(palette)) == "" {
		palette = DefaultTexNeonPalette
	}
	palette, err = ParseTexNeonPalette(string(palette))
	if err != nil {
		return tnonParams{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexNeonWidth
	}
	if w < MinTexNeonDim || w > MaxTexNeonDim {
		return tnonParams{}, fmt.Errorf("media: gen tex neon width must be between %d and %d, got %d", MinTexNeonDim, MaxTexNeonDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexNeonHeight
	}
	if h < MinTexNeonDim || h > MaxTexNeonDim {
		return tnonParams{}, fmt.Errorf("media: gen tex neon height must be between %d and %d, got %d", MinTexNeonDim, MaxTexNeonDim, h)
	}

	tw := opts.TubeWidth
	if tw == 0 {
		tw = DefaultTexNeonTubeWidth
	}
	if math.IsNaN(tw) || math.IsInf(tw, 0) || tw < MinTexNeonTubeWidth || tw > MaxTexNeonTubeWidth {
		return tnonParams{}, fmt.Errorf("media: gen tex neon tube-width must be between %g and %g, got %v", MinTexNeonTubeWidth, MaxTexNeonTubeWidth, tw)
	}

	glow := opts.Glow
	if glow == 0 {
		glow = DefaultTexNeonGlow
	}
	if math.IsNaN(glow) || math.IsInf(glow, 0) || glow < MinTexNeonGlow || glow > MaxTexNeonGlow {
		return tnonParams{}, fmt.Errorf("media: gen tex neon glow must be between %g and %g, got %v", MinTexNeonGlow, MaxTexNeonGlow, glow)
	}

	scanlines := opts.Scanlines
	if math.IsNaN(scanlines) || math.IsInf(scanlines, 0) || scanlines < MinTexNeonScanlines || scanlines > MaxTexNeonScanlines {
		return tnonParams{}, fmt.Errorf("media: gen tex neon scanlines must be between %g and %g, got %v", MinTexNeonScanlines, MaxTexNeonScanlines, scanlines)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexNeonSeed
	}

	primary, secondary := tnonPaletteColors(palette)
	if strings.TrimSpace(opts.PrimaryColor) != "" {
		c, err := tnonParseHexRGB(opts.PrimaryColor)
		if err != nil {
			return tnonParams{}, diag.Usagef("-primary: %v", err)
		}
		primary = c
	}
	if strings.TrimSpace(opts.SecondaryColor) != "" {
		c, err := tnonParseHexRGB(opts.SecondaryColor)
		if err != nil {
			return tnonParams{}, diag.Usagef("-secondary: %v", err)
		}
		secondary = c
	}

	p := tnonParams{
		width:       w,
		height:      h,
		mode:        mode,
		palette:     palette,
		tubeWidth:   tw,
		glow:        glow,
		primary:     primary,
		secondary:   secondary,
		bg:          tnonRGB{r: 8.0 / 255.0, g: 9.0 / 255.0, b: 15.0 / 255.0}, // #08090F
		transparent: opts.Transparent,
		scanlines:   scanlines,
		seed:        seed,
	}

	for i := range p.segWeights {
		u := tnonHashFloat(seed, uint64(i)+1)
		p.segWeights[i] = 0.78 + 0.22*u
	}
	for i := range p.barLevels {
		u := tnonHashFloat(seed, uint64(i)+101)
		p.barLevels[i] = 0.25 + 0.70*u
	}
	return p, nil
}

func tnonPaletteColors(palette TexNeonPalette) (tnonRGB, tnonRGB) {
	switch palette {
	case TexNeonPaletteOutrun:
		return tnonHexLiteral(0xFF, 0x6B, 0x00), tnonHexLiteral(0xB0, 0x26, 0xFF)
	case TexNeonPaletteToxicLime:
		return tnonHexLiteral(0x39, 0xFF, 0x14), tnonHexLiteral(0x00, 0xF5, 0xD4)
	case TexNeonPaletteAmberNoir:
		return tnonHexLiteral(0xFF, 0xB7, 0x03), tnonHexLiteral(0xFB, 0x56, 0x07)
	case TexNeonPaletteIceBlue:
		return tnonHexLiteral(0x38, 0xBD, 0xF8), tnonHexLiteral(0x81, 0x8C, 0xF8)
	default: // cyber-pink
		return tnonHexLiteral(0xFF, 0x2A, 0x85), tnonHexLiteral(0x00, 0xF0, 0xFF)
	}
}

func tnonHexLiteral(r, g, b uint8) tnonRGB {
	return tnonRGB{
		r: float64(r) / 255.0,
		g: float64(g) / 255.0,
		b: float64(b) / 255.0,
	}
}

func tnonParseHexRGB(raw string) (tnonRGB, error) {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "#") {
		return tnonRGB{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	hex := s[1:]
	if len(hex) != 6 {
		return tnonRGB{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return tnonRGB{}, fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	return tnonRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tnonTubeResponse(d, weight, rHalf, coreRadius, haloInnerScale, haloOuterScale, haloCutoff float64) (core, jacket, halo, alpha float64) {
	if d > haloCutoff+rHalf {
		return 0, 0, 0, 0
	}
	core = weight * tnonSmoothstep(coreRadius+0.8, math.Max(0, coreRadius-0.6), d)
	jacket = weight * tnonSmoothstep(rHalf+0.85, math.Max(0, rHalf-0.6), d)

	outDist := math.Max(0.0, d-rHalf*0.5)
	if outDist < haloCutoff {
		fade := tnonSmoothstep(haloCutoff, haloCutoff*0.72, outDist)
		inner := 0.82 * math.Exp(-outDist/haloInnerScale)
		outer := 0.40 * math.Exp(-outDist/haloOuterScale)
		halo = weight * fade * (inner + outer)
		alpha = tnonClamp01(jacket + core + weight*fade*(0.78*inner+0.55*outer))
	} else {
		alpha = tnonClamp01(jacket + core)
	}
	return core, jacket, halo, alpha
}

func tnonEvalScene(p *tnonParams, px, py float64) tnonSample {
	switch p.mode {
	case TexNeonModeArrow:
		return tnonEvalArrow(p, px, py)
	case TexNeonModeSynthwave:
		return tnonEvalSynthwave(p, px, py)
	case TexNeonModeBars:
		return tnonEvalBars(p, px, py)
	case TexNeonModeEmblem:
		return tnonEvalEmblem(p, px, py)
	default:
		return tnonEvalFrame(p, px, py)
	}
}

func tnonEvalFrame(p *tnonParams, px, py float64) tnonSample {
	w := float64(p.width)
	h := float64(p.height)
	s := math.Min(w, h)
	dx := px - w*0.5
	dy := py - h*0.5

	// Outer double-tube marquee frame.
	outerBox := math.Abs(tnonSdRoundBox(dx, dy, w*0.42, h*0.42, s*0.085))
	innerBox := math.Abs(tnonSdRoundBox(dx, dy, w*0.36, h*0.36, s*0.06))

	// Corner L-brackets mirrored into all 4 quadrants.
	ax := math.Abs(dx)
	ay := math.Abs(dy)
	bx := w * 0.455
	by := h * 0.455
	arm := s * 0.085
	bracket := math.Min(
		tnonSdSegment(ax, ay, bx, by, bx-arm, by),
		tnonSdSegment(ax, ay, bx, by, bx, by-arm),
	)

	// Central geometric diamond emblem + flanking neon accent bars.
	diamond := math.Abs(tnonSdDiamond(dx, dy, s*0.16, s*0.16))
	centerRing := math.Abs(math.Hypot(dx, dy) - s*0.085)
	flankBar := tnonSdSegment(ax, ay, s*0.21, 0, math.Min(w*0.30, s*0.30), 0)

	d1 := math.Min(outerBox, diamond)
	d2 := math.Min(innerBox, math.Min(bracket, math.Min(centerRing, flankBar)))

	w1 := 1.0
	if diamond < outerBox {
		w1 = p.segWeights[0]
	}
	w2 := 1.0
	if bracket < innerBox {
		w2 = p.segWeights[1]
	} else if flankBar < innerBox {
		w2 = p.segWeights[2]
	}
	return tnonSample{d1: d1, d2: d2, w1: w1, w2: w2}
}

func tnonEvalArrow(p *tnonParams, px, py float64) tnonSample {
	w := float64(p.width)
	h := float64(p.height)
	s := math.Min(w, h)
	dx := px - w*0.5
	dy := py - h*0.5

	// Stadium marquee border (secondary).
	border := math.Abs(tnonSdRoundBox(dx, dy, w*0.44, h*0.37, s*0.17))

	// Bold directional right-pointing arrow silhouette (primary).
	ay := math.Abs(dy)
	tailX := -w * 0.30
	neckX := w * 0.04
	tipX := w * 0.33
	shaftY := h * 0.105
	headY := h * 0.255

	dArrow := tnonInf
	dArrow = math.Min(dArrow, tnonSdSegment(dx, ay, tailX, 0, tailX, shaftY))
	dArrow = math.Min(dArrow, tnonSdSegment(dx, ay, tailX, shaftY, neckX, shaftY))
	dArrow = math.Min(dArrow, tnonSdSegment(dx, ay, neckX, shaftY, neckX, headY))
	dArrow = math.Min(dArrow, tnonSdSegment(dx, ay, neckX, headY, tipX, 0))

	// Nested chevron chase tubes inside and trailing the arrow (secondary).
	dChev := tnonInf
	wChev := 1.0
	offsets := [3]float64{-w * 0.20, -w * 0.08, w * 0.08}
	chevSpan := s * 0.11
	for i, ox := range offsets {
		c := tnonSdSegment(dx, ay, ox-chevSpan*0.65, chevSpan*0.65, ox+chevSpan*0.35, 0)
		if c < dChev {
			dChev = c
			wChev = p.segWeights[3+i]
		}
	}

	d2 := math.Min(border, dChev)
	w2 := 1.0
	if dChev < border {
		w2 = wChev
	}
	return tnonSample{d1: dArrow, d2: d2, w1: 1.0, w2: w2}
}

func tnonEvalSynthwave(p *tnonParams, px, py float64) tnonSample {
	w := float64(p.width)
	h := float64(p.height)
	s := math.Min(w, h)
	cx := w * 0.5
	horizonY := h * 0.57

	// Sliced retro 80s sunset disc above the horizon (primary).
	sunCy := h * 0.36
	sunR := s * 0.245
	sdSun := math.Hypot(px-cx, py-sunCy) - sunR
	dSunRim := math.Abs(sdSun)

	// Horizontal cutout stripes across the lower half of the sun.
	dSun := dSunRim
	if py > horizonY {
		dSun = math.Max(dSun, py-horizonY)
	} else if sdSun <= 0 {
		relY := (py - (sunCy - sunR)) / (2.0 * sunR) // 0 at top, 1 at bottom
		if relY > 0.46 {
			// 5 crisp retro horizontal slice lines inside the sun disc.
			sliceY := [5]float64{0.53, 0.63, 0.73, 0.83, 0.92}
			dSlice := tnonInf
			for _, sy := range sliceY {
				lineY := (sunCy - sunR) + sy*2.0*sunR
				dSlice = math.Min(dSlice, math.Abs(py-lineY))
			}
			dSun = math.Min(dSun, dSlice)
		}
	}

	// Bright neon horizon line (primary + secondary).
	dHorizon := math.Abs(py - horizonY)
	d1 := math.Min(dSun, dHorizon)

	// Perspective ground grid below the horizon (secondary).
	dGrid := dHorizon
	if py >= horizonY {
		t := (py - horizonY) / math.Max(1.0, h-horizonY) // 0 at horizon, 1 at bottom
		// Perspective horizontal lines crowding toward the horizon.
		for i := 1; i <= 7; i++ {
			fi := float64(i) / 7.0
			gy := horizonY + (h-horizonY)*(fi*fi)
			dGrid = math.Min(dGrid, math.Abs(py-gy))
		}
		// Perspective rays radiating from vanishing point above horizon.
		vpY := horizonY - h*0.04
		for i := -6; i <= 6; i++ {
			bx := cx + float64(i)*w*0.18
			dRay := tnonSdSegment(px, py, cx, vpY, bx, h*1.05)
			dGrid = math.Min(dGrid, dRay)
		}
		_ = t
	}

	// Subtle seeded accent stars above the horizon (secondary).
	if py < horizonY-s*0.04 {
		for i := 0; i < 6; i++ {
			sx := (0.08 + 0.84*tnonHashFloat(p.seed, uint64(i)+200)) * w
			sy := (0.06 + 0.42*tnonHashFloat(p.seed, uint64(i)+300)) * h
			if math.Hypot(sx-cx, sy-sunCy) > sunR*1.25 {
				dStar := math.Hypot(px-sx, py-sy)
				dGrid = math.Min(dGrid, dStar)
			}
		}
	}

	return tnonSample{d1: d1, d2: dGrid, w1: 1.0, w2: p.segWeights[6]}
}

func tnonEvalBars(p *tnonParams, px, py float64) tnonSample {
	w := float64(p.width)
	h := float64(p.height)
	s := math.Min(w, h)

	// Top and bottom continuous neon trim rails (secondary).
	railTop := math.Abs(py - h*0.10)
	railBot := math.Abs(py - h*0.90)
	d2 := math.Min(railTop, railBot)
	w2 := 1.0

	// Center horizontal divider rail with diagonal hazard notches (secondary).
	midY := h * 0.50
	dMid := math.Abs(py - midY)
	d2 = math.Min(d2, dMid)

	// Segmented equalizer light-bar cells in upper and lower bands (primary & secondary).
	const cols = 8
	marginX := w * 0.08
	spanX := w - 2.0*marginX
	cellW := spanX / float64(cols)
	padX := cellW * 0.18

	d1 := tnonInf
	w1 := 1.0

	// Upper band: vertical equalizer bars driven by seeded levels.
	upperBot := h * 0.43
	upperMaxH := h * 0.26
	for i := range cols {
		x0 := marginX + float64(i)*cellW + padX
		x1 := marginX + float64(i+1)*cellW - padX
		barH := upperMaxH * p.barLevels[i]
		barCx := 0.5 * (x0 + x1)
		barCy := upperBot - barH*0.5
		dCell := math.Abs(tnonSdRoundBox(px-barCx, py-barCy, 0.5*(x1-x0), barH*0.5, s*0.012))
		if dCell < d1 {
			d1 = dCell
			w1 = p.segWeights[i%len(p.segWeights)]
		}
	}

	// Lower band: diagonal sci-fi pulse chevrons and horizontal progress bars.
	lowerTop := h * 0.57
	lowerBot := h * 0.82
	lowerMid := 0.5 * (lowerTop + lowerBot)
	for i := range cols {
		x0 := marginX + float64(i)*cellW + padX
		x1 := marginX + float64(i+1)*cellW - padX
		if i%2 == 0 {
			// Diagonal light-bar slash (primary).
			dSlash := tnonSdSegment(px, py, x0, lowerBot, x1, lowerTop)
			if dSlash < d1 {
				d1 = dSlash
				w1 = p.segWeights[(i+4)%len(p.segWeights)]
			}
		} else {
			// Horizontal segmented pulse bar (secondary).
			dPulse := tnonSdSegment(px, py, x0, lowerMid, x1, lowerMid)
			if dPulse < d2 {
				d2 = dPulse
				w2 = p.segWeights[(i+7)%len(p.segWeights)]
			}
		}
	}

	return tnonSample{d1: d1, d2: d2, w1: w1, w2: w2}
}

func tnonEvalEmblem(p *tnonParams, px, py float64) tnonSample {
	w := float64(p.width)
	h := float64(p.height)
	s := math.Min(w, h)
	dx := px - w*0.5
	dy := py - h*0.5
	ax := math.Abs(dx)
	ay := math.Abs(dy)

	// Outer regular hexagon (primary) + inner concentric ring (secondary).
	outerHex := math.Abs(tnonSdHexagon(dx, dy, s*0.38))
	innerRing := math.Abs(math.Hypot(dx, dy) - s*0.295)

	// Inner neon diamond (primary) + core hexagon (secondary).
	innerDiamond := math.Abs(tnonSdDiamond(dx, dy, s*0.22, s*0.22))
	coreHex := math.Abs(tnonSdHexagon(dx, dy, s*0.115))

	// Cardinal radial neon accent ticks (secondary).
	tickH := tnonSdSegment(ax, ay, s*0.32, 0, s*0.44, 0)
	tickV := tnonSdSegment(ax, ay, 0, s*0.32, 0, s*0.44)
	ticks := math.Min(tickH, tickV)

	d1 := math.Min(outerHex, innerDiamond)
	d2 := math.Min(innerRing, math.Min(coreHex, ticks))

	w1 := 1.0
	if innerDiamond < outerHex {
		w1 = p.segWeights[8]
	}
	w2 := 1.0
	if ticks < innerRing {
		w2 = p.segWeights[9]
	} else if coreHex < innerRing {
		w2 = p.segWeights[10]
	}
	return tnonSample{d1: d1, d2: d2, w1: w1, w2: w2}
}

// tnonBackingMod adds subtle dark brick/panel micro-variation to the #08090F wall backing.
func tnonBackingMod(px, py float64, seed int64) float64 {
	row := int(math.Floor(py / 24.0))
	offset := 0.0
	if row%2 != 0 {
		offset = 24.0
	}
	bx := math.Mod(px+offset, 48.0)
	by := math.Mod(py, 24.0)
	if bx < 0 {
		bx += 48.0
	}
	if by < 0 {
		by += 24.0
	}
	// Subtle mortar groove darkening.
	if bx < 2.0 || by < 2.0 {
		return 0.72
	}
	col := int(math.Floor((px + offset) / 48.0))
	h := tnonHashFloat(seed, uint64(row*1315423911^col*2654435761))
	return 0.90 + 0.25*h
}

func tnonSdRoundBox(px, py, bx, by, r float64) float64 {
	qx := math.Abs(px) - bx + r
	qy := math.Abs(py) - by + r
	return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - r
}

func tnonSdSegment(px, py, ax, ay, bx, by float64) float64 {
	pax := px - ax
	pay := py - ay
	bax := bx - ax
	bay := by - ay
	denom := bax*bax + bay*bay
	if denom <= 1e-12 {
		return math.Hypot(pax, pay)
	}
	h := tnonClamp01((pax*bax + pay*bay) / denom)
	return math.Hypot(pax-bax*h, pay-bay*h)
}

func tnonSdDiamond(px, py, rx, ry float64) float64 {
	ax := math.Abs(px)
	ay := math.Abs(py)
	// Exact Euclidean distance to a diamond boundary via segment distance in the first quadrant.
	dEdge := tnonSdSegment(ax, ay, rx, 0, 0, ry)
	if ax/rx+ay/ry < 1.0 {
		return -dEdge
	}
	return dEdge
}

func tnonSdHexagon(px, py, r float64) float64 {
	// Inigo Quilez exact regular hexagon SDF (flat-topped).
	const kx = -0.8660254037844386
	const ky = 0.5
	const kz = 0.5773502691896257
	ax := math.Abs(px)
	ay := math.Abs(py)
	dot := 2.0 * math.Min(kx*ax+ky*ay, 0.0)
	ax -= dot * kx
	ay -= dot * ky
	ax -= math.Max(-kz*r, math.Min(kz*r, ax))
	ay -= r
	d := math.Hypot(ax, ay)
	if ay < 0 {
		return -d
	}
	return d
}

func tnonSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tnonClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tnonShoulder(x float64) float64 {
	if x <= 0 {
		return 0
	}
	if x <= 0.72 {
		return x
	}
	return 0.72 + 0.28*math.Tanh((x-0.72)/0.34)
}

func tnonClamp01(x float64) float64 {
	if x <= 0 {
		return 0
	}
	if x >= 1 {
		return 1
	}
	return x
}

func tnonQuantizeU8(x float64) uint8 {
	c := tnonClamp01(x)
	return uint8(math.Round(c * 255.0))
}

func tnonRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

func tnonHashFloat(seed int64, idx uint64) float64 {
	z := uint64(seed)*0x9e3779b97f4a7c15 ^ (idx * 0xbf58476d1ce4e5b9)
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	z = z ^ (z >> 31)
	return float64(z>>11) / float64(uint64(1)<<53)
}
