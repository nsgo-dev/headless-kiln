package mediatexmagic

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexHologramStyle names a procedural sci-fi hologram texture style.
type TexHologramStyle string

const (
	TexHologramScanline TexHologramStyle = "scanline"
	TexHologramShield   TexHologramStyle = "shield"
	TexHologramHUD      TexHologramStyle = "hud"
	TexHologramMatrix   TexHologramStyle = "matrix"
	TexHologramWiregrid TexHologramStyle = "wiregrid"
)

// TexHologramMode names an output channel mode for hologram synthesis.
type TexHologramMode string

const (
	TexHologramRGBA     TexHologramMode = "rgba"
	TexHologramEmissive TexHologramMode = "emissive"
	TexHologramAlpha    TexHologramMode = "alpha"
)

const (
	DefaultTexHologramWidth       = 512
	DefaultTexHologramHeight      = 512
	MinTexHologramDim             = 16
	MaxTexHologramDim             = 4096
	DefaultTexHologramStyle       = TexHologramScanline
	DefaultTexHologramMode        = TexHologramRGBA
	DefaultTexHologramDensity     = 1.0
	MinTexHologramDensity         = 0.2
	MaxTexHologramDensity         = 2.5
	DefaultTexHologramGlitch      = 0.2
	MinTexHologramGlitch          = 0.0
	MaxTexHologramGlitch          = 1.0
	DefaultTexHologramPhase       = 0.0
	MinTexHologramPhase           = 0.0
	MaxTexHologramPhase           = 1.0
	DefaultTexHologramColor       = "#00E5FF"
	DefaultTexHologramAccentColor = "#FF3DF0"
	DefaultTexHologramSeed        = int64(1)
)

// ListTexHologramStyles returns all supported hologram styles in canonical order.
func ListTexHologramStyles() []string {
	return []string{
		string(TexHologramScanline),
		string(TexHologramShield),
		string(TexHologramHUD),
		string(TexHologramMatrix),
		string(TexHologramWiregrid),
	}
}

// ParseTexHologramStyle validates and normalizes a hologram style name.
func ParseTexHologramStyle(raw string) (TexHologramStyle, error) {
	s := TexHologramStyle(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case TexHologramScanline, TexHologramShield, TexHologramHUD, TexHologramMatrix, TexHologramWiregrid:
		return s, nil
	default:
		return "", fmt.Errorf("unknown gen tex hologram style %q (want %s)", raw, strings.Join(ListTexHologramStyles(), ", "))
	}
}

// ListTexHologramModes returns all supported hologram output modes in canonical order.
func ListTexHologramModes() []string {
	return []string{
		string(TexHologramRGBA),
		string(TexHologramEmissive),
		string(TexHologramAlpha),
	}
}

// ParseTexHologramMode validates and normalizes a hologram output mode name.
func ParseTexHologramMode(raw string) (TexHologramMode, error) {
	m := TexHologramMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexHologramRGBA, TexHologramEmissive, TexHologramAlpha:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex hologram mode %q (want %s)", raw, strings.Join(ListTexHologramModes(), ", "))
	}
}

// TexHologramOptions configures procedural sci-fi hologram texture synthesis.
type TexHologramOptions struct {
	Width       int
	Height      int
	Style       TexHologramStyle
	Mode        TexHologramMode
	Density     float64
	Glitch      float64
	Phase       float64
	Color       string
	AccentColor string
	Seed        int64
}

// TexHologramOutputPaths specifies the primary PNG path and optional auxiliary channel paths.
type TexHologramOutputPaths struct {
	Primary  string
	Emissive string
	Alpha    string
}

// TexHologramMaps holds all synthesized hologram output maps.
type TexHologramMaps struct {
	RGBA     *image.NRGBA
	Emissive *image.NRGBA
	Alpha    *image.NRGBA
}

// MapForMode returns the synthesized image corresponding to mode.
func (m TexHologramMaps) MapForMode(mode TexHologramMode) *image.NRGBA {
	switch mode {
	case TexHologramEmissive:
		return m.Emissive
	case TexHologramAlpha:
		return m.Alpha
	default:
		return m.RGBA
	}
}

// TexHologramReport summarizes a generated hologram texture or shader map set.
type TexHologramReport struct {
	Output         string  `json:"output,omitempty"`
	OutEmissive    string  `json:"out_emissive,omitempty"`
	OutAlpha       string  `json:"out_alpha,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Style          string  `json:"style"`
	Mode           string  `json:"mode"`
	Density        float64 `json:"density"`
	Glitch         float64 `json:"glitch"`
	Phase          float64 `json:"phase"`
	Color          string  `json:"color"`
	AccentColor    string  `json:"accent_color"`
	Seed           int64   `json:"seed"`
	Coverage       float64 `json:"coverage"`
	MeanLuminance  float64 `json:"mean_luminance"`
	ContrastStdDev float64 `json:"contrast_stddev"`
}

type thlgParams struct {
	width      int
	height     int
	style      TexHologramStyle
	mode       TexHologramMode
	density    float64
	glitch     float64
	phase      float64
	colorHex   string
	accentHex  string
	colorRGB   [3]float64
	accentRGB  [3]float64
	seed       int64
	ripples    [3]thlgRipple
	matrixCols int
	matrixRows int
	wireMajorX int
	wireMajorY int
	shieldCols int
	shieldRows int
	scanLines  float64
}

type thlgRipple struct {
	u      float64
	v      float64
	offset float64
}

type thlgSample struct {
	core   float64 // 0..1 crisp hot inner line/feature intensity
	glow   float64 // 0..1 soft luminous halo and fill
	accent float64 // 0..1 blend toward accent color
	alpha  float64 // 0..1 opacity / energy mask
}

// GenerateTexHologram synthesizes a single procedural hologram texture for opts.Mode.
func GenerateTexHologram(opts TexHologramOptions) (*image.NRGBA, TexHologramReport, error) {
	maps, report, err := GenerateTexHologramSet(opts)
	if err != nil {
		return nil, TexHologramReport{}, err
	}
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexHologramMode
	}
	return maps.MapForMode(mode), report, nil
}

// GenerateTexHologramSet synthesizes RGBA, emissive, and alpha hologram maps in one deterministic pass.
func GenerateTexHologramSet(opts TexHologramOptions) (TexHologramMaps, TexHologramReport, error) {
	p, err := thlgResolveParams(opts)
	if err != nil {
		return TexHologramMaps{}, TexHologramReport{}, err
	}

	rect := image.Rect(0, 0, p.width, p.height)
	maps := TexHologramMaps{
		RGBA:     image.NewNRGBA(rect),
		Emissive: image.NewNRGBA(rect),
		Alpha:    image.NewNRGBA(rect),
	}

	pxSize := 1.0 / float64(thlgMinInt(p.width, p.height))
	chromaShift := p.glitch * 0.011

	var (
		lumaSum     float64
		lumaSqSum   float64
		coverageSum float64
	)

	for y := 0; y < p.height; y++ {
		v := (float64(y) + 0.5) / float64(p.height)
		rowShift, rowStatic, rowTear := thlgGlitchRow(v, p)

		for x := 0; x < p.width; x++ {
			u := (float64(x) + 0.5) / float64(p.width)
			ug := thlgWrap01(u + rowShift)

			base := thlgEvalStyle(ug, v, pxSize, p)

			var rLin, gLin, bLin, alphaVal float64
			if chromaShift > 1e-6 {
				sR := thlgEvalStyle(thlgWrap01(ug-chromaShift), v, pxSize, p)
				sB := thlgEvalStyle(thlgWrap01(ug+chromaShift), v, pxSize, p)

				cR := thlgSampleColor(sR, p)
				cG := thlgSampleColor(base, p)
				cB := thlgSampleColor(sB, p)

				// Blend shifted R/B channels with center sample for chromatic aberration fringe.
				fringeMix := thlgClamp01(0.45 + 0.55*p.glitch)
				rLin = thlgLerp(cG[0], cR[0], fringeMix)
				gLin = cG[1]
				bLin = thlgLerp(cG[2], cB[2], fringeMix)

				alphaVal = math.Max(base.alpha, 0.55*math.Max(sR.alpha, sB.alpha))
			} else {
				c := thlgSampleColor(base, p)
				rLin, gLin, bLin = c[0], c[1], c[2]
				alphaVal = base.alpha
			}

			// Optional horizontal glitch tear static and accent flash.
			if rowTear > 0 {
				grain := thlgHash2(x, y, p.seed+991+int64(math.Floor(p.phase*64.0)))
				if grain > 0.65 {
					spark := (grain - 0.65) / 0.35 * rowTear
					rLin = thlgClamp01(rLin + p.accentRGB[0]*spark*0.75)
					gLin = thlgClamp01(gLin + p.accentRGB[1]*spark*0.75)
					bLin = thlgClamp01(bLin + p.accentRGB[2]*spark*0.75)
					alphaVal = thlgClamp01(alphaVal + spark*0.55)
				}
			}
			if rowStatic > 0 {
				n := thlgHash2(x/2, y, p.seed+431+int64(math.Floor(p.phase*32.0)))
				mod := 1.0 - rowStatic*(0.35-0.35*n)
				rLin *= mod
				gLin *= mod
				bLin *= mod
				alphaVal *= mod
			}

			alphaVal = thlgClamp01(alphaVal)
			if alphaVal < 0.008 {
				alphaVal = 0
				rLin, gLin, bLin = 0, 0, 0
			}

			// Straight RGBA output: bright luminous color with alpha controlling halo/transparency.
			rgbaR := thlgToByte(rLin)
			rgbaG := thlgToByte(gLin)
			rgbaB := thlgToByte(bLin)
			rgbaA := thlgToByte(alphaVal)

			// Emissive output: bloom-ready RGB premultiplied against pure black background.
			emBoost := 1.0 + 0.25*base.core
			emR := thlgToByte(thlgClamp01(rLin * alphaVal * emBoost))
			emG := thlgToByte(thlgClamp01(gLin * alphaVal * emBoost))
			emB := thlgToByte(thlgClamp01(bLin * alphaVal * emBoost))

			off := y*maps.RGBA.Stride + x*4
			maps.RGBA.Pix[off+0] = rgbaR
			maps.RGBA.Pix[off+1] = rgbaG
			maps.RGBA.Pix[off+2] = rgbaB
			maps.RGBA.Pix[off+3] = rgbaA

			maps.Emissive.Pix[off+0] = emR
			maps.Emissive.Pix[off+1] = emG
			maps.Emissive.Pix[off+2] = emB
			maps.Emissive.Pix[off+3] = 255

			maps.Alpha.Pix[off+0] = rgbaA
			maps.Alpha.Pix[off+1] = rgbaA
			maps.Alpha.Pix[off+2] = rgbaA
			maps.Alpha.Pix[off+3] = 255

			coverageSum += alphaVal

			var luma float64
			switch p.mode {
			case TexHologramAlpha:
				luma = float64(rgbaA) / 255.0
			case TexHologramEmissive:
				luma = (0.2126*float64(emR) + 0.7152*float64(emG) + 0.0722*float64(emB)) / 255.0
			default:
				luma = ((0.2126*float64(rgbaR) + 0.7152*float64(rgbaG) + 0.0722*float64(rgbaB)) / 255.0) * (float64(rgbaA) / 255.0)
			}
			lumaSum += luma
			lumaSqSum += luma * luma
		}
	}

	totalPx := float64(p.width * p.height)
	meanLuma := lumaSum / totalPx
	variance := lumaSqSum/totalPx - meanLuma*meanLuma
	if variance < 0 {
		variance = 0
	}

	report := TexHologramReport{
		Width:          p.width,
		Height:         p.height,
		Style:          string(p.style),
		Mode:           string(p.mode),
		Density:        thlgRound6(p.density),
		Glitch:         thlgRound6(p.glitch),
		Phase:          thlgRound6(p.phase),
		Color:          p.colorHex,
		AccentColor:    p.accentHex,
		Seed:           p.seed,
		Coverage:       thlgRound6(coverageSum / totalPx),
		MeanLuminance:  thlgRound6(meanLuma),
		ContrastStdDev: thlgRound6(math.Sqrt(variance)),
	}
	return maps, report, nil
}

// GenerateTexHologramFile generates a procedural hologram texture and writes it atomically as PNG.
func GenerateTexHologramFile(outPath string, opts TexHologramOptions) (TexHologramReport, error) {
	return GenerateTexHologramFiles(TexHologramOutputPaths{Primary: outPath}, opts)
}

// GenerateTexHologramFiles generates a hologram shader texture set and writes the primary PNG plus optional emissive/alpha PNGs.
func GenerateTexHologramFiles(paths TexHologramOutputPaths, opts TexHologramOptions) (TexHologramReport, error) {
	if strings.TrimSpace(paths.Primary) == "" {
		return TexHologramReport{}, fmt.Errorf("media: output path is required")
	}
	maps, report, err := GenerateTexHologramSet(opts)
	if err != nil {
		return TexHologramReport{}, err
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexHologramMode
	}

	if err := thlgWritePNG(paths.Primary, maps.MapForMode(mode)); err != nil {
		return TexHologramReport{}, err
	}
	report.Output = paths.Primary

	if ep := strings.TrimSpace(paths.Emissive); ep != "" {
		if err := thlgWritePNG(ep, maps.Emissive); err != nil {
			return TexHologramReport{}, err
		}
		report.OutEmissive = ep
	}
	if ap := strings.TrimSpace(paths.Alpha); ap != "" {
		if err := thlgWritePNG(ap, maps.Alpha); err != nil {
			return TexHologramReport{}, err
		}
		report.OutAlpha = ap
	}

	return report, nil
}

func thlgWritePNG(outPath string, img image.Image) error {
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(outPath, img)
}

func thlgResolveParams(opts TexHologramOptions) (thlgParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexHologramWidth
	}
	if w < MinTexHologramDim || w > MaxTexHologramDim {
		return thlgParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexHologramDim, MaxTexHologramDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexHologramHeight
	}
	if h < MinTexHologramDim || h > MaxTexHologramDim {
		return thlgParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexHologramDim, MaxTexHologramDim, h)
	}

	style := opts.Style
	if strings.TrimSpace(string(style)) == "" {
		style = DefaultTexHologramStyle
	}
	style, err := ParseTexHologramStyle(string(style))
	if err != nil {
		return thlgParams{}, fmt.Errorf("media: %w", err)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexHologramMode
	}
	mode, err = ParseTexHologramMode(string(mode))
	if err != nil {
		return thlgParams{}, fmt.Errorf("media: %w", err)
	}

	density := opts.Density
	if density == 0 {
		density = DefaultTexHologramDensity
	}
	if math.IsNaN(density) || math.IsInf(density, 0) || density < MinTexHologramDensity || density > MaxTexHologramDensity {
		return thlgParams{}, fmt.Errorf("media: density must be between %g and %g, got %v", MinTexHologramDensity, MaxTexHologramDensity, density)
	}

	glitch := opts.Glitch
	if math.IsNaN(glitch) || math.IsInf(glitch, 0) || glitch < MinTexHologramGlitch || glitch > MaxTexHologramGlitch {
		return thlgParams{}, fmt.Errorf("media: glitch must be between %g and %g, got %v", MinTexHologramGlitch, MaxTexHologramGlitch, glitch)
	}

	phase := opts.Phase
	if math.IsNaN(phase) || math.IsInf(phase, 0) || phase < MinTexHologramPhase || phase > MaxTexHologramPhase {
		return thlgParams{}, fmt.Errorf("media: phase must be between %g and %g, got %v", MinTexHologramPhase, MaxTexHologramPhase, phase)
	}

	colorHex := strings.TrimSpace(opts.Color)
	if colorHex == "" {
		colorHex = DefaultTexHologramColor
	}
	colorRGB, colorNorm, err := thlgParseHexRGB(colorHex)
	if err != nil {
		return thlgParams{}, fmt.Errorf("media: invalid color %q: %w", opts.Color, err)
	}

	accentHex := strings.TrimSpace(opts.AccentColor)
	if accentHex == "" {
		accentHex = DefaultTexHologramAccentColor
	}
	accentRGB, accentNorm, err := thlgParseHexRGB(accentHex)
	if err != nil {
		return thlgParams{}, fmt.Errorf("media: invalid accent-color %q: %w", opts.AccentColor, err)
	}

	// Precompute deterministic impact ripple centers for shield style.
	var ripples [3]thlgRipple
	for i := 0; i < 3; i++ {
		ripples[i] = thlgRipple{
			u:      0.15 + 0.70*thlgHash1(int64(i)*13+1, opts.Seed+503),
			v:      0.15 + 0.70*thlgHash1(int64(i)*13+7, opts.Seed+509),
			offset: thlgHash1(int64(i)*13+11, opts.Seed+521),
		}
	}

	matrixCols := int(math.Round(24.0 * density))
	if matrixCols < 8 {
		matrixCols = 8
	}
	matrixRows := int(math.Round(32.0 * density))
	if matrixRows < 10 {
		matrixRows = 10
	}

	wireMajorX := int(math.Round(4.0 * density))
	if wireMajorX < 2 {
		wireMajorX = 2
	}
	wireMajorY := int(math.Round(4.0 * density))
	if wireMajorY < 2 {
		wireMajorY = 2
	}

	// Keep shield hex grid counts even for seamless wrap-around.
	shieldCols := int(math.Round(8.0 * density))
	if shieldCols < 4 {
		shieldCols = 4
	}
	if shieldCols%2 != 0 {
		shieldCols++
	}
	shieldRows := int(math.Round(6.0 * density))
	if shieldRows < 4 {
		shieldRows = 4
	}
	if shieldRows%2 != 0 {
		shieldRows++
	}

	scanLines := math.Max(12.0, math.Round(48.0*density))

	return thlgParams{
		width:      w,
		height:     h,
		style:      style,
		mode:       mode,
		density:    density,
		glitch:     glitch,
		phase:      phase,
		colorHex:   colorNorm,
		accentHex:  accentNorm,
		colorRGB:   colorRGB,
		accentRGB:  accentRGB,
		seed:       opts.Seed,
		ripples:    ripples,
		matrixCols: matrixCols,
		matrixRows: matrixRows,
		wireMajorX: wireMajorX,
		wireMajorY: wireMajorY,
		shieldCols: shieldCols,
		shieldRows: shieldRows,
		scanLines:  scanLines,
	}, nil
}

func thlgSampleColor(s thlgSample, p thlgParams) [3]float64 {
	// Blend base hologram tint with accent tint, then lift bright cores toward hot white.
	a := thlgClamp01(s.accent)
	r := thlgLerp(p.colorRGB[0], p.accentRGB[0], a)
	g := thlgLerp(p.colorRGB[1], p.accentRGB[1], a)
	b := thlgLerp(p.colorRGB[2], p.accentRGB[2], a)

	hot := thlgClamp01(s.core * 0.72)
	r = thlgLerp(r, 1.0, hot)
	g = thlgLerp(g, 1.0, hot)
	b = thlgLerp(b, 1.0, hot)

	// Boost vibrancy slightly on glow edges while keeping values in 0..1.
	gain := 0.85 + 0.30*thlgClamp01(s.core+0.5*s.glow)
	return [3]float64{
		thlgClamp01(r * gain),
		thlgClamp01(g * gain),
		thlgClamp01(b * gain),
	}
}

func thlgGlitchRow(v float64, p thlgParams) (shift, staticAmt, tearAmt float64) {
	if p.glitch <= 0 {
		return 0, 0, 0
	}
	phaseSlot := int64(math.Floor(p.phase * 16.0))
	// Coarse tear bands
	bandCount := 24.0
	bandIdx := int64(math.Floor(v * bandCount))
	h := thlgHash1(bandIdx*31+phaseSlot*7, p.seed+701)
	thresh := 1.0 - p.glitch*0.32
	if h > thresh {
		strength := (h - thresh) / math.Max(1e-6, 1.0-thresh)
		dir := 1.0
		if thlgHash1(bandIdx*17+phaseSlot*13, p.seed+709) < 0.5 {
			dir = -1.0
		}
		shift = dir * (0.015 + 0.065*p.glitch) * strength
		tearAmt = strength * p.glitch
	}

	// Fine scanline jitter bands
	fineIdx := int64(math.Floor(v * 96.0))
	hf := thlgHash1(fineIdx*19+phaseSlot*11, p.seed+733)
	if hf > 1.0-p.glitch*0.18 {
		shift += (hf - 0.5) * 0.025 * p.glitch
		staticAmt = p.glitch * 0.55
	}
	return shift, staticAmt, tearAmt
}

func thlgEvalStyle(u, v, px float64, p thlgParams) thlgSample {
	switch p.style {
	case TexHologramShield:
		return thlgSampleShield(u, v, px, p)
	case TexHologramHUD:
		return thlgSampleHUD(u, v, px, p)
	case TexHologramMatrix:
		return thlgSampleMatrix(u, v, px, p)
	case TexHologramWiregrid:
		return thlgSampleWiregrid(u, v, px, p)
	default:
		return thlgSampleScanline(u, v, px, p)
	}
}

// 1. Scanline: classic horizontal glowing hologram scanlines with rolling wave-band and subtle data ticks.
func thlgSampleScanline(u, v, px float64, p thlgParams) thlgSample {
	// Horizontal scanlines scrolling smoothly with phase.
	yCoord := v*p.scanLines - p.phase*4.0
	lineIdx := int64(math.Floor(yCoord))
	fy := yCoord - math.Floor(yCoord)
	distLine := math.Abs(fy - 0.5)

	// Crisp core line + soft glow halo + transparent gap between lines.
	core := 1.0 - thlgSmoothstep(0.06, 0.16, distLine)
	glow := 1.0 - thlgSmoothstep(0.10, 0.44, distLine)

	// Rolling projection wave band sweeping vertically with phase.
	wave1 := 0.5 + 0.5*math.Sin(2.0*math.Pi*(v*1.0-p.phase))
	waveBand := math.Pow(wave1, 3.0)
	wave2 := 0.5 + 0.5*math.Sin(2.0*math.Pi*(v*3.0+p.phase*2.0))

	// Subtle per-line intensity variation and horizontal telemetry dashes on accent rows.
	lineHash := thlgHash1(lineIdx, p.seed+103)
	rowGain := 0.60 + 0.40*lineHash
	accent := 0.0
	if lineHash > 0.84 {
		segFreq := math.Max(6.0, math.Round(14.0*p.density))
		seg := math.Floor(u*segFreq + p.phase*segFreq*0.5)
		segHash := thlgHash1(int64(seg)*29+lineIdx*7, p.seed+137)
		if segHash > 0.55 {
			accent = 0.85 * (0.4 + 0.6*waveBand)
			core = math.Max(core, (1.0-thlgSmoothstep(0.08, 0.24, distLine))*0.9)
		}
	}

	// Edge vignette on horizontal telemetry fade? Keep seamless tileable horizontally & vertically!
	bandBoost := 0.55 + 0.45*waveBand + 0.12*wave2
	finalCore := thlgClamp01(core * bandBoost * rowGain)
	finalGlow := thlgClamp01(glow * (0.35 + 0.55*waveBand) * rowGain)
	alpha := thlgClamp01(finalCore*0.95 + finalGlow*0.55)

	// Keep transparent troughs clean.
	if distLine > 0.43 && waveBand < 0.5 {
		alpha *= 0.25
	}
	_ = px
	return thlgSample{
		core:   finalCore,
		glow:   finalGlow,
		accent: thlgClamp01(accent + waveBand*0.18),
		alpha:  alpha,
	}
}

// 2. Shield: seamless sci-fi hexagonal force-field with glowing hex borders, pulsing radial impact ripples, and translucent cell interiors.
func thlgSampleShield(u, v, px float64, p thlgParams) thlgSample {
	// Tileable hex lattice in UV space using two staggered rectangular grids.
	cols := float64(p.shieldCols)
	rows := float64(p.shieldRows)
	sx := u * cols
	sy := v * rows

	// Evaluate nearest hex center among staggered sub-lattices A (integer) and B (+0.5, +0.5).
	ax := math.Round(sx)
	ay := math.Round(sy)
	adx := sx - ax
	ady := sy - ay
	adist := thlgHexDist(adx, ady)

	bx := math.Floor(sx) + 0.5
	by := math.Floor(sy) + 0.5
	bdx := sx - bx
	bdy := sy - by
	bdist := thlgHexDist(bdx, bdy)

	var dHex float64
	var cellID int64
	if adist < bdist {
		dHex = adist
		cx := thlgModInt(int(ax), p.shieldCols)
		cy := thlgModInt(int(ay), p.shieldRows)
		cellID = int64(cy*p.shieldCols + cx)
	} else {
		dHex = bdist
		cx := thlgModInt(int(math.Floor(sx)), p.shieldCols)
		cy := thlgModInt(int(math.Floor(sy)), p.shieldRows)
		cellID = int64((cy+p.shieldRows)*p.shieldCols + cx + 10000)
	}

	// Distance from hex border (border lies at dHex == 0.5).
	edgeDist := math.Abs(0.5 - dHex)
	aa := math.Max(0.012, px*math.Max(cols, rows)*0.9)

	borderCore := 1.0 - thlgSmoothstep(0.025, 0.055+aa, edgeDist)
	borderGlow := 1.0 - thlgSmoothstep(0.04, 0.20+aa, edgeDist)

	// Subtle translucent hex cell interior shimmer.
	cellHash := thlgHash1(cellID, p.seed+211)
	cellPulse := 0.5 + 0.5*math.Sin(2.0*math.Pi*(p.phase+cellHash))
	interior := (1.0 - thlgSmoothstep(0.0, 0.45, dHex)) * (0.06 + 0.14*cellPulse)

	// Radial impact ripples wrapping seamlessly across the torus [0,1)^2.
	rippleEnergy := 0.0
	rippleAccent := 0.0
	for _, rp := range p.ripples {
		du := u - rp.u
		if du > 0.5 {
			du -= 1.0
		} else if du < -0.5 {
			du += 1.0
		}
		dv := v - rp.v
		if dv > 0.5 {
			dv -= 1.0
		} else if dv < -0.5 {
			dv += 1.0
		}
		dist := math.Hypot(du, dv)
		radius := thlgWrap01(p.phase+rp.offset) * 0.65
		ringDist := math.Abs(dist - radius)
		fade := 1.0 - thlgSmoothstep(0.35, 0.65, radius)
		ring := (1.0 - thlgSmoothstep(0.015, 0.095, ringDist)) * fade
		if ring > rippleEnergy {
			rippleEnergy = ring
		}
		rippleAccent = math.Max(rippleAccent, ring*(1.0-thlgSmoothstep(0.0, 0.05, ringDist)))
	}

	core := thlgClamp01(borderCore*(0.75+0.45*rippleEnergy) + rippleAccent*0.55)
	glow := thlgClamp01(borderGlow*(0.55+0.45*rippleEnergy) + interior + rippleEnergy*0.30)
	alpha := thlgClamp01(core*0.95 + borderGlow*0.48 + interior + rippleEnergy*0.35)

	return thlgSample{
		core:   core,
		glow:   glow,
		accent: thlgClamp01(rippleAccent*0.9 + cellPulse*0.12),
		alpha:  alpha,
	}
}

func thlgHexDist(dx, dy float64) float64 {
	ax := math.Abs(dx)
	ay := math.Abs(dy)
	// Pointy/flat hex metric scaled so unit Voronoi boundary is at 0.5.
	return math.Max(ax, 0.5*ax+ay*0.8660254037844386)
}

// 3. HUD: futuristic tactical holographic display with concentric radar reticles, tick marks, waveform bars, corner brackets, and telemetry grid.
func thlgSampleHUD(u, v, px float64, p thlgParams) thlgSample {
	// Aspect-corrected centered coordinates for crisp circles.
	aspect := float64(p.width) / float64(p.height)
	cx := (u - 0.5) * aspect
	cy := v - 0.5
	r := math.Hypot(cx, cy)
	ang := math.Atan2(cy, cx) // -pi..pi
	if ang < 0 {
		ang += 2.0 * math.Pi
	}

	aa := math.Max(0.0025, px*1.35)
	core := 0.0
	glow := 0.0
	accent := 0.0

	// Concentric radar reticles (density controls tick count and inner ring count).
	ringRadii := []float64{0.11, 0.23, 0.36}
	if p.density >= 1.35 {
		ringRadii = append(ringRadii, 0.43)
	}
	for i, rr := range ringRadii {
		d := math.Abs(r - rr)
		thick := 0.0032
		if i == 2 {
			thick = 0.0048
		}
		// Make middle ring dashed and rotating with phase.
		dashMask := 1.0
		if i == 1 {
			rotAng := ang - p.phase*2.0*math.Pi
			dashPhase := thlgWrap01(rotAng / (2.0 * math.Pi) * 16.0)
			if dashPhase > 0.62 {
				dashMask = 0.15
			}
		}
		cRing := (1.0 - thlgSmoothstep(thick, thick+aa, d)) * dashMask
		gRing := (1.0 - thlgSmoothstep(thick, thick+0.022, d)) * dashMask * 0.55
		core = math.Max(core, cRing)
		glow = math.Max(glow, gRing)
	}

	// Radial tick marks around outer reticle (r = 0.36).
	tickCount := math.Max(12.0, math.Round(36.0*p.density))
	tickAng := thlgWrap01(ang / (2.0 * math.Pi) * tickCount)
	tickDistAng := math.Abs(tickAng-0.5) * (2.0 * math.Pi * r / tickCount)
	isMajorTick := int(math.Floor(ang/(2.0*math.Pi)*tickCount))%3 == 0
	tickIn := 0.342
	tickOut := 0.378
	if isMajorTick {
		tickIn = 0.330
		tickOut = 0.392
	}
	if r >= tickIn && r <= tickOut {
		tCore := 1.0 - thlgSmoothstep(0.0022, 0.0022+aa, tickDistAng)
		core = math.Max(core, tCore*0.92)
		glow = math.Max(glow, tCore*0.45)
		if isMajorTick && tCore > 0.3 {
			accent = math.Max(accent, 0.65)
		}
	}

	// Center crosshair axes inside outer reticle.
	if r <= 0.36 && r >= 0.04 {
		axisD := math.Min(math.Abs(cx), math.Abs(cy))
		cAxis := 1.0 - thlgSmoothstep(0.0018, 0.0018+aa, axisD)
		core = math.Max(core, cAxis*0.55)
		glow = math.Max(glow, (1.0-thlgSmoothstep(0.002, 0.012, axisD))*0.22)
	}
	// Center bullseye dot.
	dot := 1.0 - thlgSmoothstep(0.008, 0.012+aa, r)
	core = math.Max(core, dot)
	accent = math.Max(accent, dot*0.9)

	// Rotating radar sweep beam (driven by phase).
	if r < 0.36 {
		sweepAng := thlgWrap01(p.phase) * 2.0 * math.Pi
		delta := sweepAng - ang
		for delta < 0 {
			delta += 2.0 * math.Pi
		}
		for delta >= 2.0*math.Pi {
			delta -= 2.0 * math.Pi
		}
		if delta < 0.85 {
			trail := math.Pow(1.0-delta/0.85, 2.4) * (0.25 + 0.75*(r/0.36))
			glow = math.Max(glow, trail*0.55)
			if delta < 0.03 {
				lead := 1.0 - delta/0.03
				core = math.Max(core, lead*0.85)
				accent = math.Max(accent, lead*0.45)
			}
		}
	}

	// Deterministic pulsing target blips inside the radar.
	for i := 0; i < 4; i++ {
		ba := thlgHash1(int64(i)*17+3, p.seed+311) * 2.0 * math.Pi
		br := 0.09 + 0.24*thlgHash1(int64(i)*17+9, p.seed+313)
		bx := math.Cos(ba) * br
		by := math.Sin(ba) * br
		bd := math.Hypot(cx-bx, cy-by)
		pulse := 0.55 + 0.45*math.Sin(2.0*math.Pi*(p.phase+float64(i)*0.25))
		bCore := (1.0 - thlgSmoothstep(0.007, 0.012+aa, bd)) * pulse
		bGlow := (1.0 - thlgSmoothstep(0.010, 0.030, bd)) * pulse * 0.65
		core = math.Max(core, bCore)
		glow = math.Max(glow, bGlow)
		if bCore > 0.1 || bGlow > 0.15 {
			accent = math.Max(accent, 0.92)
		}
	}

	// Four crisp corner L-brackets framing the HUD panel.
	margin := 0.055
	armLen := 0.12
	bThick := 0.0055
	lu := math.Min(u, 1.0-u)
	lv := math.Min(v, 1.0-v)
	inCornerH := lv >= margin && lv <= margin+bThick && lu >= margin && lu <= margin+armLen
	inCornerV := lu >= margin && lu <= margin+bThick && lv >= margin && lv <= margin+armLen
	if inCornerH || inCornerV {
		core = math.Max(core, 0.95)
		glow = math.Max(glow, 0.65)
	} else {
		// Soft outer glow around brackets.
		dH := math.Max(math.Abs(lv-(margin+bThick*0.5))-bThick*0.5, math.Max(margin-lu, lu-(margin+armLen)))
		dV := math.Max(math.Abs(lu-(margin+bThick*0.5))-bThick*0.5, math.Max(margin-lv, lv-(margin+armLen)))
		dB := math.Min(math.Max(0, dH), math.Max(0, dV))
		glow = math.Max(glow, (1.0-thlgSmoothstep(0.0, 0.020, dB))*0.42)
	}

	// Bottom telemetry waveform equalizer bars (v in 0.84..0.93, u in 0.18..0.82).
	if u >= 0.18 && u <= 0.82 && v >= 0.83 && v <= 0.935 {
		numBars := int(math.Max(10, math.Round(24*p.density)))
		barU := (u - 0.18) / (0.82 - 0.18) * float64(numBars)
		barIdx := int(math.Floor(barU))
		bf := barU - float64(barIdx)
		if bf >= 0.18 && bf <= 0.82 {
			bh := 0.22 + 0.72*math.Abs(math.Sin(2.0*math.Pi*(p.phase+float64(barIdx)*0.11)+thlgHash1(int64(barIdx), p.seed+353)*6.28))
			barTop := 0.93 - bh*0.095
			if v >= barTop && v <= 0.93 {
				core = math.Max(core, 0.82)
				glow = math.Max(glow, 0.50)
				if v < barTop+0.015 {
					accent = math.Max(accent, 0.85)
				}
			}
		}
	}

	// Faint background telemetry micro-grid inside panel margins.
	if u > margin+0.02 && u < 1.0-margin-0.02 && v > margin+0.02 && v < 1.0-margin-0.02 {
		gFreq := math.Max(6.0, math.Round(12.0*p.density))
		gx := math.Abs(thlgWrap01(u*gFreq) - 0.5)
		gy := math.Abs(thlgWrap01(v*gFreq) - 0.5)
		gLine := 1.0 - thlgSmoothstep(0.012, 0.035, math.Min(gx, gy))
		glow = math.Max(glow, gLine*0.14)
	}

	alpha := thlgClamp01(core*0.98 + glow*0.60)
	return thlgSample{
		core:   thlgClamp01(core),
		glow:   thlgClamp01(glow),
		accent: thlgClamp01(accent),
		alpha:  alpha,
	}
}

// 4. Matrix: cyberpunk cascading vertical digital glyph/bar data-stream columns with bright leading heads and fading trails.
func thlgSampleMatrix(u, v, px float64, p thlgParams) thlgSample {
	cols := float64(p.matrixCols)
	rows := float64(p.matrixRows)

	colF := u * cols
	colIdx := int(math.Floor(colF)) % p.matrixCols
	cellU := colF - math.Floor(colF)

	rowF := v * rows
	rowIdx := int(math.Floor(rowF)) % p.matrixRows
	cellV := rowF - math.Floor(rowF)

	// Per-column deterministic speed, head offset, and trail length.
	colSeed := int64(colIdx)
	speed := 1.0 + math.Floor(thlgHash1(colSeed*13+1, p.seed+401)*3.0) // integer speed 1..3 for seamless phase loop
	offset := thlgHash1(colSeed*13+5, p.seed+409)
	trailLen := 0.25 + 0.45*thlgHash1(colSeed*13+9, p.seed+419)

	// Head moves downward (increasing v) with phase.
	headV := thlgWrap01(offset + p.phase*speed)
	// Distance behind head along vertical loop (0 at head, increasing upward).
	distBehind := headV - v
	if distBehind < 0 {
		distBehind += 1.0
	}

	if distBehind > trailLen {
		return thlgSample{}
	}

	trail := 1.0 - distBehind/trailLen
	trail = math.Pow(trail, 1.45)

	// Leading head boost.
	headCell := 1.0 / rows
	isHead := distBehind < headCell*1.35

	// Procedural 4x4 bit-glyph mask inside each cell, mutating subtly with phase.
	if cellU < 0.14 || cellU > 0.86 || cellV < 0.12 || cellV > 0.88 {
		// Soft glow halo in cell padding around bright head/trail.
		padGlow := trail * 0.18
		if isHead {
			padGlow = 0.42
		}
		return thlgSample{
			core:   0,
			glow:   padGlow,
			accent: thlgBoolFloat(isHead) * 0.65,
			alpha:  padGlow * 0.75,
		}
	}

	gu := int(math.Floor((cellU - 0.14) / 0.72 * 4.0))
	gv := int(math.Floor((cellV - 0.12) / 0.76 * 4.0))
	if gu > 3 {
		gu = 3
	}
	if gv > 3 {
		gv = 3
	}

	phaseTick := int64(math.Floor(p.phase * 8.0))
	glyphHash := thlgHash1(int64(colIdx*97+rowIdx*17)+phaseTick*3, p.seed+443)
	bitIdx := gv*4 + gu
	// Build a crisp symmetric/cyberpunk glyph bit from cell hash.
	bitHash := thlgHash1(int64(bitIdx)*23+int64(glyphHash*10000), p.seed+457)
	glyphOn := bitHash > 0.40 || (gu == 1 && gv >= 1 && gv <= 2)

	var core, glow, accent float64
	if glyphOn {
		core = trail * 0.92
		glow = trail * 0.65
		if isHead {
			core = 1.0
			glow = 0.90
			accent = 0.80
		}
	} else {
		glow = trail * 0.16
		if isHead {
			glow = 0.38
			accent = 0.50
		}
	}

	_ = px
	alpha := thlgClamp01(core*0.98 + glow*0.52)
	return thlgSample{
		core:   thlgClamp01(core),
		glow:   thlgClamp01(glow),
		accent: thlgClamp01(accent),
		alpha:  alpha,
	}
}

// 5. Wiregrid: retro-futuristic glowing synthwave/cyber-grid with major/minor axes, glowing node intersections, and scanline shimmer.
func thlgSampleWiregrid(u, v, px float64, p thlgParams) thlgSample {
	majX := float64(p.wireMajorX)
	majY := float64(p.wireMajorY)
	minX := majX * 4.0
	minY := majY * 4.0

	// Distance to nearest major grid lines (wrapping seamlessly at 0/1).
	dxMaj := thlgDistToInt(u * majX)
	dyMaj := thlgDistToInt(v * majY)
	dMaj := math.Min(dxMaj, dyMaj)

	// Distance to nearest minor grid lines.
	dxMin := thlgDistToInt(u * minX)
	dyMin := thlgDistToInt(v * minY)
	dMin := math.Min(dxMin, dyMin)

	aaMaj := math.Max(0.008, px*math.Max(majX, majY)*1.2)
	aaMin := math.Max(0.012, px*math.Max(minX, minY)*1.2)

	majCore := 1.0 - thlgSmoothstep(0.016, 0.032+aaMaj, dMaj)
	majGlow := 1.0 - thlgSmoothstep(0.025, 0.14+aaMaj, dMaj)

	minCore := (1.0 - thlgSmoothstep(0.020, 0.045+aaMin, dMin)) * 0.45
	minGlow := (1.0 - thlgSmoothstep(0.030, 0.13+aaMin, dMin)) * 0.25

	// Glowing node flares at major grid intersections.
	nodeDist := math.Hypot(dxMaj, dyMaj)
	nodePulse := 0.72 + 0.28*math.Sin(2.0*math.Pi*(p.phase+u+v))
	nodeCore := (1.0 - thlgSmoothstep(0.045, 0.085+aaMaj, nodeDist)) * nodePulse
	nodeGlow := (1.0 - thlgSmoothstep(0.06, 0.22+aaMaj, nodeDist)) * nodePulse

	// Rolling diagonal energy pulse + horizontal scanline shimmer.
	diagWave := 0.5 + 0.5*math.Sin(2.0*math.Pi*(u+v-p.phase*2.0))
	diagBoost := 0.72 + 0.28*math.Pow(diagWave, 2.0)
	shimmer := 0.86 + 0.14*math.Sin(2.0*math.Pi*(v*p.scanLines*0.5-p.phase*2.0))

	core := thlgClamp01((math.Max(majCore, minCore) + nodeCore*0.85) * diagBoost * shimmer)
	glow := thlgClamp01((math.Max(majGlow*0.75, minGlow) + nodeGlow*0.75) * diagBoost * shimmer)
	accent := thlgClamp01(nodeGlow*0.88 + math.Pow(diagWave, 4.0)*0.30*majGlow)
	alpha := thlgClamp01(core*0.98 + glow*0.62)

	return thlgSample{
		core:   core,
		glow:   glow,
		accent: accent,
		alpha:  alpha,
	}
}

func thlgDistToInt(x float64) float64 {
	f := x - math.Floor(x)
	if f > 0.5 {
		return 1.0 - f
	}
	return f
}

func thlgParseHexRGB(raw string) ([3]float64, string, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return [3]float64{}, "", fmt.Errorf("expected #RRGGBB or #RGB hex color")
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float64{}, "", fmt.Errorf("invalid hex digits: %w", err)
	}
	r := float64((v>>16)&0xFF) / 255.0
	g := float64((v>>8)&0xFF) / 255.0
	b := float64(v&0xFF) / 255.0
	return [3]float64{r, g, b}, "#" + strings.ToUpper(s), nil
}

func thlgHash1(x, seed int64) float64 {
	u := uint64(x)*0x9E3779B97F4A7C15 ^ uint64(seed)*0xBF58476D1CE4E5B9
	u ^= u >> 30
	u *= 0xBF58476D1CE4E5B9
	u ^= u >> 27
	u *= 0x94D049BB133111EB
	u ^= u >> 31
	return float64(u>>11) / float64(uint64(1)<<53)
}

func thlgHash2(x, y int, seed int64) float64 {
	return thlgHash1(int64(x)*73856093^int64(y)*19349663, seed)
}

func thlgWrap01(x float64) float64 {
	r := x - math.Floor(x)
	if r < 0 {
		r += 1.0
	}
	return r
}

func thlgModInt(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func thlgMinInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func thlgClamp01(v float64) float64 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

func thlgLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func thlgSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := thlgClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func thlgBoolFloat(b bool) float64 {
	if b {
		return 1.0
	}
	return 0.0
}

func thlgToByte(v float64) uint8 {
	v = thlgClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func thlgRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
