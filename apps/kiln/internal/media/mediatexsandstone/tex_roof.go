package mediatexsandstone

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexRoofMode names the procedural roofing geometry synthesized by GenerateTexRoof.
type TexRoofMode string

const (
	TexRoofModeTerracotta   TexRoofMode = "terracotta"
	TexRoofModeSlate        TexRoofMode = "slate"
	TexRoofModeThatch       TexRoofMode = "thatch"
	TexRoofModeStandingSeam TexRoofMode = "standing-seam"
)

// TexRoofPreset names a curated roofing material color palette.
type TexRoofPreset string

const (
	TexRoofPresetTuscanClay     TexRoofPreset = "tuscan-clay"
	TexRoofPresetEnglishSlate   TexRoofPreset = "english-slate"
	TexRoofPresetCottageThatch  TexRoofPreset = "cottage-thatch"
	TexRoofPresetCopperPatina   TexRoofPreset = "copper-patina"
	TexRoofPresetCharcoalZinc   TexRoofPreset = "charcoal-zinc"
	TexRoofPresetJapaneseKawara TexRoofPreset = "japanese-kawara"
)

const (
	DefaultTexRoofWidth  = 512
	DefaultTexRoofHeight = 512
	MinTexRoofDim        = 16
	MaxTexRoofDim        = 4096
	DefaultTexRoofMode   = TexRoofModeTerracotta
	DefaultTexRoofPreset = TexRoofPresetTuscanClay
	DefaultTexRoofCols   = 8
	MinTexRoofCols       = 2
	MaxTexRoofCols       = 64
	DefaultTexRoofRows   = 8
	MinTexRoofRows       = 2
	MaxTexRoofRows       = 64
	DefaultTexRoofMoss   = 0.0
	MinTexRoofMoss       = 0.0
	MaxTexRoofMoss       = 1.0
	DefaultTexRoofWear   = 0.2
	MinTexRoofWear       = 0.0
	MaxTexRoofWear       = 1.0
	DefaultTexRoofSeed   = int64(1)
)

// ListTexRoofModes returns all supported roofing modes in canonical order.
func ListTexRoofModes() []string {
	return []string{
		string(TexRoofModeTerracotta),
		string(TexRoofModeSlate),
		string(TexRoofModeThatch),
		string(TexRoofModeStandingSeam),
	}
}

// ParseTexRoofMode validates and normalizes a roofing mode name.
func ParseTexRoofMode(raw string) (TexRoofMode, error) {
	m := TexRoofMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexRoofModeTerracotta, TexRoofModeSlate, TexRoofModeThatch, TexRoofModeStandingSeam:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex roof mode %q (want %s)", raw, strings.Join(ListTexRoofModes(), ", "))
	}
}

// ListTexRoofPresets returns all supported roofing color presets in canonical order.
func ListTexRoofPresets() []string {
	return []string{
		string(TexRoofPresetTuscanClay),
		string(TexRoofPresetEnglishSlate),
		string(TexRoofPresetCottageThatch),
		string(TexRoofPresetCopperPatina),
		string(TexRoofPresetCharcoalZinc),
		string(TexRoofPresetJapaneseKawara),
	}
}

// ParseTexRoofPreset validates and normalizes a roofing preset name.
func ParseTexRoofPreset(raw string) (TexRoofPreset, error) {
	p := TexRoofPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexRoofPresetTuscanClay,
		TexRoofPresetEnglishSlate,
		TexRoofPresetCottageThatch,
		TexRoofPresetCopperPatina,
		TexRoofPresetCharcoalZinc,
		TexRoofPresetJapaneseKawara:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex roof preset %q (want %s)", raw, strings.Join(ListTexRoofPresets(), ", "))
	}
}

// TexRoofOptions configures GenerateTexRoof and GenerateTexRoofFile.
type TexRoofOptions struct {
	Width     int
	Height    int
	Mode      TexRoofMode
	Preset    TexRoofPreset
	Cols      int
	Rows      int
	Moss      float64
	Wear      float64
	HeightMap bool
	Seed      int64
}

// DefaultTexRoofOptions returns TexRoofOptions populated with defaults.
func DefaultTexRoofOptions() TexRoofOptions {
	return TexRoofOptions{
		Width:     DefaultTexRoofWidth,
		Height:    DefaultTexRoofHeight,
		Mode:      DefaultTexRoofMode,
		Preset:    DefaultTexRoofPreset,
		Cols:      DefaultTexRoofCols,
		Rows:      DefaultTexRoofRows,
		Moss:      DefaultTexRoofMoss,
		Wear:      DefaultTexRoofWear,
		HeightMap: false,
		Seed:      DefaultTexRoofSeed,
	}
}

// TexRoofReport summarizes a generated procedural roofing texture.
type TexRoofReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Mode             string  `json:"mode"`
	Preset           string  `json:"preset"`
	Cols             int     `json:"cols"`
	Rows             int     `json:"rows"`
	HeightMap        bool    `json:"heightMap"`
	MeanLuminance    float64 `json:"meanLuminance"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type trofRGB [3]float64

type trofPalette struct {
	base       trofRGB
	light      trofRGB
	dark       trofRGB
	accent     trofRGB
	seamDark   trofRGB
	patinaTint trofRGB
	mossBase   trofRGB
	mossBright trofRGB
	gloss      float64
}

type trofParams struct {
	width     int
	height    int
	mode      TexRoofMode
	preset    TexRoofPreset
	cols      int
	rows      int
	moss      float64
	wear      float64
	heightMap bool
	seed      int64
	aaWidth   float64
	palette   trofPalette
}

type trofSample struct {
	rgb        trofRGB
	height     float64
	coverage   float64
	shadowMask float64
	seamMask   float64
}

// GenerateTexRoof synthesizes a seamless tileable roofing PBR texture
// (terracotta barrel tiles, medieval slate shingles, thatched straw, or standing-seam metal)
// as RGB albedo or grayscale height/bump map.
func GenerateTexRoof(opts TexRoofOptions) (*image.NRGBA, TexRoofReport, error) {
	p, err := trofResolveParams(opts)
	if err != nil {
		return nil, TexRoofReport{}, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	lumaSum := 0.0
	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			rgb, h := trofEval(p, u, v)

			var r8, g8, b8 uint8
			if p.heightMap {
				gray := trofQuantizeU8(h)
				r8, g8, b8 = gray, gray, gray
			} else {
				r8 = trofQuantizeU8(rgb[0])
				g8 = trofQuantizeU8(rgb[1])
				b8 = trofQuantizeU8(rgb[2])
			}

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = 255

			lumaSum += (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
		}
	}

	hDiff, vDiff := trofSeamMAE(img)
	report := TexRoofReport{
		Width:            p.width,
		Height:           p.height,
		Mode:             string(p.mode),
		Preset:           string(p.preset),
		Cols:             p.cols,
		Rows:             p.rows,
		HeightMap:        p.heightMap,
		MeanLuminance:    trofRound6(lumaSum / float64(p.width*p.height)),
		SeamlessEdgeDiff: trofRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexRoofFile generates a procedural roofing texture and writes it atomically as PNG.
func GenerateTexRoofFile(outPath string, opts TexRoofOptions) (TexRoofReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexRoofReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexRoof(opts)
	if err != nil {
		return TexRoofReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexRoofReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexRoofReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func trofResolveParams(opts TexRoofOptions) (trofParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexRoofWidth
	}
	if w < MinTexRoofDim || w > MaxTexRoofDim {
		return trofParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexRoofDim, MaxTexRoofDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexRoofHeight
	}
	if h < MinTexRoofDim || h > MaxTexRoofDim {
		return trofParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexRoofDim, MaxTexRoofDim, h)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexRoofMode
	}
	mode, err := ParseTexRoofMode(string(mode))
	if err != nil {
		return trofParams{}, fmt.Errorf("media: %w", err)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexRoofPreset
	}
	preset, err = ParseTexRoofPreset(string(preset))
	if err != nil {
		return trofParams{}, fmt.Errorf("media: %w", err)
	}

	cols := opts.Cols
	if cols == 0 {
		cols = DefaultTexRoofCols
	}
	if cols < MinTexRoofCols || cols > MaxTexRoofCols {
		return trofParams{}, fmt.Errorf("media: cols must be between %d and %d, got %d", MinTexRoofCols, MaxTexRoofCols, cols)
	}

	rows := opts.Rows
	if rows == 0 {
		rows = DefaultTexRoofRows
	}
	if rows < MinTexRoofRows || rows > MaxTexRoofRows {
		return trofParams{}, fmt.Errorf("media: rows must be between %d and %d, got %d", MinTexRoofRows, MaxTexRoofRows, rows)
	}

	moss := opts.Moss
	if math.IsNaN(moss) || math.IsInf(moss, 0) || moss < MinTexRoofMoss || moss > MaxTexRoofMoss {
		return trofParams{}, fmt.Errorf("media: moss must be between %g and %g, got %v", MinTexRoofMoss, MaxTexRoofMoss, moss)
	}

	wear := opts.Wear
	if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < MinTexRoofWear || wear > MaxTexRoofWear {
		return trofParams{}, fmt.Errorf("media: wear must be between %g and %g, got %v", MinTexRoofWear, MaxTexRoofWear, wear)
	}

	pxPerCell := math.Min(float64(w)/float64(cols), float64(h)/float64(rows))
	aaWidth := 1.25 / math.Max(pxPerCell, 2.0)
	if aaWidth > 0.12 {
		aaWidth = 0.12
	}

	return trofParams{
		width:     w,
		height:    h,
		mode:      mode,
		preset:    preset,
		cols:      cols,
		rows:      rows,
		moss:      moss,
		wear:      wear,
		heightMap: opts.HeightMap,
		seed:      opts.Seed,
		aaWidth:   aaWidth,
		palette:   trofBuildPalette(preset),
	}, nil
}

func trofBuildPalette(preset TexRoofPreset) trofPalette {
	switch preset {
	case TexRoofPresetEnglishSlate:
		return trofPalette{
			base:       trofRGB{0.34, 0.39, 0.45},
			light:      trofRGB{0.52, 0.58, 0.64},
			dark:       trofRGB{0.17, 0.20, 0.24},
			accent:     trofRGB{0.39, 0.37, 0.44},
			seamDark:   trofRGB{0.09, 0.11, 0.14},
			patinaTint: trofRGB{0.44, 0.48, 0.46},
			mossBase:   trofRGB{0.18, 0.34, 0.14},
			mossBright: trofRGB{0.34, 0.54, 0.20},
			gloss:      0.14,
		}
	case TexRoofPresetCottageThatch:
		return trofPalette{
			base:       trofRGB{0.71, 0.56, 0.31},
			light:      trofRGB{0.86, 0.74, 0.47},
			dark:       trofRGB{0.35, 0.26, 0.13},
			accent:     trofRGB{0.59, 0.48, 0.28},
			seamDark:   trofRGB{0.17, 0.12, 0.06},
			patinaTint: trofRGB{0.46, 0.43, 0.35},
			mossBase:   trofRGB{0.20, 0.38, 0.14},
			mossBright: trofRGB{0.38, 0.58, 0.20},
			gloss:      0.06,
		}
	case TexRoofPresetCopperPatina:
		return trofPalette{
			base:       trofRGB{0.29, 0.57, 0.49},
			light:      trofRGB{0.47, 0.74, 0.65},
			dark:       trofRGB{0.13, 0.29, 0.26},
			accent:     trofRGB{0.55, 0.39, 0.26},
			seamDark:   trofRGB{0.07, 0.16, 0.14},
			patinaTint: trofRGB{0.38, 0.68, 0.58},
			mossBase:   trofRGB{0.16, 0.38, 0.15},
			mossBright: trofRGB{0.32, 0.58, 0.22},
			gloss:      0.24,
		}
	case TexRoofPresetCharcoalZinc:
		return trofPalette{
			base:       trofRGB{0.26, 0.28, 0.31},
			light:      trofRGB{0.43, 0.46, 0.50},
			dark:       trofRGB{0.12, 0.13, 0.15},
			accent:     trofRGB{0.33, 0.37, 0.41},
			seamDark:   trofRGB{0.06, 0.07, 0.08},
			patinaTint: trofRGB{0.36, 0.39, 0.40},
			mossBase:   trofRGB{0.17, 0.35, 0.14},
			mossBright: trofRGB{0.33, 0.55, 0.20},
			gloss:      0.28,
		}
	case TexRoofPresetJapaneseKawara:
		return trofPalette{
			base:       trofRGB{0.21, 0.23, 0.26},
			light:      trofRGB{0.41, 0.45, 0.51},
			dark:       trofRGB{0.08, 0.09, 0.11},
			accent:     trofRGB{0.29, 0.33, 0.38},
			seamDark:   trofRGB{0.04, 0.05, 0.06},
			patinaTint: trofRGB{0.34, 0.38, 0.42},
			mossBase:   trofRGB{0.17, 0.36, 0.15},
			mossBright: trofRGB{0.34, 0.56, 0.21},
			gloss:      0.42,
		}
	default: // TexRoofPresetTuscanClay
		return trofPalette{
			base:       trofRGB{0.77, 0.37, 0.22},
			light:      trofRGB{0.89, 0.53, 0.33},
			dark:       trofRGB{0.44, 0.18, 0.11},
			accent:     trofRGB{0.82, 0.54, 0.28},
			seamDark:   trofRGB{0.20, 0.08, 0.05},
			patinaTint: trofRGB{0.45, 0.34, 0.27},
			mossBase:   trofRGB{0.20, 0.37, 0.14},
			mossBright: trofRGB{0.38, 0.57, 0.20},
			gloss:      0.10,
		}
	}
}

// trofRowShift returns a strictly Y-periodic horizontal stagger in [0, 1) for row rMod.
// Even row counts use an exact half-row (0.5) stagger; odd row counts use a uniform
// rational step (rows/2)/rows so adjacent courses stagger consistently across the v=0/1 wrap.
func trofRowShift(rMod, rows int) float64 {
	if rows%2 == 0 {
		if rMod%2 != 0 {
			return 0.5
		}
		return 0.0
	}
	step := float64(rows/2) / float64(rows)
	v := float64(rMod) * step
	return v - math.Floor(v)
}

func trofEval(p trofParams, u, v float64) (trofRGB, float64) {
	u = u - math.Floor(u)
	v = v - math.Floor(v)

	var col trofRGB
	var h, seamMask float64

	switch p.mode {
	case TexRoofModeSlate:
		col, h, seamMask = trofEvalSlate(p, u, v)
	case TexRoofModeThatch:
		col, h, seamMask = trofEvalThatch(p, u, v)
	case TexRoofModeStandingSeam:
		col, h, seamMask = trofEvalStandingSeam(p, u, v)
	default: // TexRoofModeTerracotta
		col, h, seamMask = trofEvalTerracotta(p, u, v)
	}

	// Global periodic weathering soot/patina modulation.
	if p.wear > 0 {
		macroWear := trofPeriodicFBM(u, v, 4, 4, 3, p.seed+701)
		streakWear := trofPeriodicFBM(u, v, 12, 4, 3, p.seed+733)
		soot := trofSmoothstep(0.45, 0.85, macroWear*0.65+streakWear*0.35) * p.wear
		col = trofMixRGB(col, p.palette.patinaTint, soot*0.24)
		// Subtle darkening in crevices from accumulated dirt and soot.
		creviceDirt := seamMask * p.wear * (0.20 + 0.25*streakWear)
		col = trofScaleRGB(col, 1.0-creviceDirt*0.42)
	}

	// Mossy lichen weathering creeping along tile overlap seams and recessed valleys.
	if p.moss > 0 {
		mossMacro := trofPeriodicFBM(u, v, 6, 6, 4, p.seed+809)
		mossFine := trofPeriodicFBM(u, v, 24, 24, 3, p.seed+853)
		// Moss strongly favors overlap crevices and valleys, spilling onto tile faces at higher moss.
		creviceBias := 0.22 + 0.78*trofClamp01(seamMask)
		density := (0.62*mossMacro + 0.38*mossFine) * (0.45 + 0.55*creviceBias)
		threshold := 0.78 - 0.62*p.moss
		mossMask := trofSmoothstep(threshold, threshold+0.26, density) * trofSmoothstep(0.0, 0.18, p.moss)
		if mossMask > 0 {
			mossCol := trofMixRGB(p.palette.mossBase, p.palette.mossBright, trofClamp01(0.25+0.75*mossFine))
			col = trofMixRGB(col, mossCol, mossMask*0.88)
			// Clumpy micro-relief where moss builds up in crevices.
			h = trofClamp01(h + mossMask*(0.06+0.07*mossFine))
		}
	}

	return trofClampRGB(col), trofClamp01(h)
}

// trofEvalTerracotta synthesizes overlapping Mediterranean clay barrel tiles
// (imbrex crowns & tegula valleys) with warm firing variation and shadowed overlap lips.
func trofEvalTerracotta(p trofParams, u, v float64) (trofRGB, float64, float64) {
	fy := v * float64(p.rows)
	baseRow := int(math.Floor(fy))
	fx := u * float64(p.cols)
	baseCol := int(math.Floor(fx))

	col := p.palette.seamDark
	height := 0.08
	seamMask := 1.0

	// Composite back-to-front: lower course (dr=0) lies beneath upper course (dr=-1).
	for dr := 0; dr >= -1; dr-- {
		r := baseRow + dr
		rMod := trofMod(r, p.rows)
		ly := fy - float64(r)

		for dc := -1; dc <= 1; dc++ {
			c := baseCol + dc
			cMod := trofMod(c, p.cols)
			lx := (fx - float64(c)) - 0.5

			s := trofEvalTerracottaTile(p, lx, ly, cMod, rMod)
			if s.shadowMask > 0 {
				sh := 1.0 - 0.56*s.shadowMask
				col = trofScaleRGB(col, sh)
				height *= 1.0 - 0.38*s.shadowMask
				seamMask = math.Max(seamMask, s.shadowMask*0.95)
			}
			if s.coverage > 0 {
				col = trofMixRGB(col, s.rgb, s.coverage)
				height = trofLerp(height, s.height, s.coverage)
				seamMask = trofLerp(seamMask, s.seamMask, s.coverage)
			}
		}
	}

	return col, height, trofClamp01(seamMask)
}

func trofEvalTerracottaTile(p trofParams, lx, ly float64, cMod, rMod int) trofSample {
	// Barrel tiles span the full column width (-0.5..0.5) and overlap downward over the next course.
	// Slight per-tile length jitter keeps the overlap line organic.
	lenJitter := (trofHash2F(cMod, rMod, p.seed+101) - 0.5) * 0.045 * (0.4 + p.wear)
	// Arched barrel lip curves slightly further down at the crown center (lx=0).
	barrelArch := 0.065 * math.Cos(trofClamp01(math.Abs(lx)*2.0)*math.Pi*0.5)
	botY := 1.08 + lenJitter + barrelArch

	if ly < -0.10 || ly > botY+0.25 || math.Abs(lx) > 0.62 {
		return trofSample{}
	}

	halfW := 0.502
	dx := math.Abs(lx) - halfW
	dyTop := -ly
	dyBot := ly - botY
	sdf := math.Max(dx, math.Max(dyTop, dyBot))
	cov := 1.0 - trofSmoothstep(-p.aaWidth, p.aaWidth, sdf)

	// Cast shadow crescent below the curved barrel lip onto the course underneath.
	sly := ly - 0.085
	sBotY := 1.08 + lenJitter + barrelArch
	sSDF := math.Max(math.Abs(lx)-(halfW+0.01), math.Max(-sly, sly-sBotY))
	shadowMask := (1.0 - trofSmoothstep(-0.015, 0.11, sSDF)) * (1.0 - cov)
	if ly < 0.72 {
		shadowMask *= trofSmoothstep(0.42, 0.78, ly)
	}

	if cov <= 1e-6 {
		return trofSample{shadowMask: shadowMask}
	}

	ax := trofClamp01(math.Abs(lx) / 0.5) // 0 at barrel crown, 1 at valley center
	ny := trofClamp01(ly / botY)

	// Imbrex (curved barrel ridge) occupies |lx| <= 0.34, smoothly transitioning into
	// a concave tegula trough near |lx| = 0.5.
	crownT := trofClamp01(ax / 0.68)
	crownArch := math.Sqrt(math.Max(0.0, 1.0-crownT*crownT*0.92))
	valleyMask := trofSmoothstep(0.58, 0.96, ax)
	valleyConcave := 0.18 + 0.14*(1.0-math.Sin(trofClamp01((ax-0.58)/0.42)*math.Pi))

	// Barrel tapers slightly narrower/higher from tucked top toward exposed bottom lip.
	courseSlope := 0.72 + 0.28*trofSmoothstep(0.0, 0.92, ny)
	// Crisp thickness bevel right at the bottom overlap lip.
	lipRim := 1.0 - 0.22*trofSmoothstep(0.92, 1.0, ny)

	// Kiln-fired clay micro-grain and subtle longitudinal extrusion striations.
	clayGrain := trofLocalNoise(lx*18.0+float64(cMod)*7.1, ly*10.0+float64(rMod)*5.3, p.seed+131) - 0.5
	ribs := 0.5 + 0.5*math.Sin((ax*10.0+clayGrain*0.8)*math.Pi)

	// Per-tile firing variation (warm/cool clay shifts and tonal aging).
	toneJitter := (trofHash2F(cMod, rMod, p.seed+157) - 0.5) * 2.0 * (0.28 + 0.72*p.wear)
	accentMix := trofHash2F(cMod, rMod, p.seed+179) * (0.22 + 0.55*p.wear)
	sootSpot := trofLocalNoise(lx*5.0+float64(cMod)*3.3, ly*4.0+float64(rMod)*6.1, p.seed+193)

	baseProfile := trofLerp(0.32+0.58*crownArch, valleyConcave, valleyMask)
	h := (baseProfile*courseSlope + 0.03*clayGrain + 0.015*(ribs-0.5)) * lipRim
	h = trofClamp01(h + 0.03*toneJitter)

	// Directional lighting across the curved barrel cylinder: bright upper-left crown, shaded right flank.
	cylNormalX := math.Sin(trofClamp01(lx/0.36) * math.Pi * 0.5)
	if math.Abs(lx) > 0.36 {
		cylNormalX = math.Copysign(0.65*(1.0-trofClamp01((math.Abs(lx)-0.36)/0.14)), lx)
	}
	cylNormalZ := math.Sqrt(math.Max(0.05, 1.0-cylNormalX*cylNormalX*0.75))
	// Light from upper-left (-0.42, -0.35, 0.84).
	ndotl := trofClamp01(-0.42*cylNormalX + 0.84*cylNormalZ)
	valleyAO := 1.0 - 0.44*valleyMask
	topAO := 0.68 + 0.32*trofSmoothstep(0.0, 0.35, ny)

	tileBase := trofMixRGB(p.palette.base, p.palette.accent, accentMix)
	shadeMix := trofClamp01(0.18 + 0.76*ndotl*valleyAO*topAO + 0.08*clayGrain)
	col := trofMixRGB(p.palette.dark, tileBase, trofClamp01(shadeMix*1.18))
	col = trofMixRGB(col, p.palette.light, trofSmoothstep(0.62, 0.96, shadeMix)*0.48)

	// Specular ceramic glaze highlight along the barrel crown (especially prominent on japanese-kawara).
	crownSpec := math.Pow(trofClamp01(ndotl), 7.0) * (1.0 - valleyMask) * p.palette.gloss
	col[0] += crownSpec * 0.88
	col[1] += crownSpec * 0.90
	col[2] += crownSpec * 0.96

	// Subtle lip edge catch-light right above the overlap drop.
	lipHighlight := trofSmoothstep(0.87, 0.94, ny) * (1.0 - trofSmoothstep(0.95, 1.0, ny)) * (0.06 + 0.10*p.palette.gloss)
	col[0] += lipHighlight
	col[1] += lipHighlight
	col[2] += lipHighlight

	// Per-tile tonal variation and soot aging.
	toneScale := 1.0 + 0.24*toneJitter - 0.18*p.wear*trofSmoothstep(0.55, 0.92, sootSpot)
	col = trofScaleRGB(col, toneScale)

	// Seam/crevice mask is high in the valleys and tucked upper overlap zone for moss & dirt.
	seam := math.Max(valleyMask*0.92, (1.0-trofSmoothstep(0.0, 0.28, ny))*0.85)
	seam = math.Max(seam, trofSmoothstep(0.88, 1.0, ny)*0.55)

	return trofSample{
		rgb:        trofClampRGB(col),
		height:     h,
		coverage:   cov,
		shadowMask: shadowMask,
		seamMask:   trofClamp01(seam),
	}
}

// trofEvalSlate synthesizes staggered medieval slate roof shingles with subtle random
// edge chipping, tilted shading, metamorphic cleavage strata, and weathered blue-gray patina.
func trofEvalSlate(p trofParams, u, v float64) (trofRGB, float64, float64) {
	fy := v * float64(p.rows)
	baseRow := int(math.Floor(fy))

	col := p.palette.seamDark
	height := 0.06
	seamMask := 1.0

	for dr := 0; dr >= -1; dr-- {
		r := baseRow + dr
		rMod := trofMod(r, p.rows)
		ly := fy - float64(r)

		shift := trofRowShift(rMod, p.rows)
		fx := u*float64(p.cols) + shift
		baseCol := int(math.Floor(fx))

		for dc := -1; dc <= 1; dc++ {
			c := baseCol + dc
			cMod := trofMod(c, p.cols)
			lx := (fx - float64(c)) - 0.5

			s := trofEvalSlateTile(p, lx, ly, cMod, rMod)
			if s.shadowMask > 0 {
				sh := 1.0 - 0.58*s.shadowMask
				col = trofScaleRGB(col, sh)
				height *= 1.0 - 0.40*s.shadowMask
				seamMask = math.Max(seamMask, s.shadowMask*0.95)
			}
			if s.coverage > 0 {
				col = trofMixRGB(col, s.rgb, s.coverage)
				height = trofLerp(height, s.height, s.coverage)
				seamMask = trofLerp(seamMask, s.seamMask, s.coverage)
			}
		}
	}

	return col, height, trofClamp01(seamMask)
}

func trofEvalSlateTile(p trofParams, lx, ly float64, cMod, rMod int) trofSample {
	lenJitter := (trofHash2F(cMod, rMod, p.seed+211) - 0.5) * 0.08 * (0.45 + p.wear)
	botY := 1.09 + lenJitter
	halfW := 0.478 - 0.012*trofHash2F(cMod, rMod, p.seed+223)

	if ly < -0.10 || ly > botY+0.25 || math.Abs(lx) > 0.68 {
		return trofSample{}
	}

	// Slight per-shingle hand-split angle and chipped butt/side edges.
	chipAmp := 0.014 + 0.045*p.wear
	botChip := (trofLocalNoise(lx*9.5+float64(cMod)*7.3, float64(rMod)*11.1, p.seed+239) - 0.5) * chipAmp
	// Occasional deeper corner chip on worn slates.
	cornerChip := 0.0
	if math.Abs(lx) > halfW*0.62 && ly > botY*0.76 {
		ch := trofHash2F(cMod*3+int(math.Copysign(1, lx)), rMod, p.seed+251)
		if ch > 0.62-0.25*p.wear {
			cornerChip = (ch - (0.62 - 0.25*p.wear)) * 0.14 * (0.35 + p.wear)
		}
	}
	sideChip := (trofLocalNoise(float64(cMod)*5.7, ly*8.0+float64(rMod)*9.3, p.seed+263) - 0.5) * chipAmp * 0.65

	effBotY := botY + botChip - cornerChip
	effHalfW := halfW + sideChip

	const cornerR = 0.022
	qx := math.Abs(lx) - (effHalfW - cornerR)
	cy := effBotY * 0.5
	qy := math.Abs(ly-cy) - (cy - cornerR)
	sdf := math.Hypot(math.Max(qx, 0.0), math.Max(qy, 0.0)) + math.Min(math.Max(qx, qy), 0.0) - cornerR
	cov := 1.0 - trofSmoothstep(-p.aaWidth, p.aaWidth, sdf)

	// Crisp dark overhang shadow beneath the slate's thick split butt edge.
	sly := ly - 0.072
	sqy := math.Abs(sly-cy) - (cy - cornerR)
	shadowSDF := math.Hypot(math.Max(qx, 0.0), math.Max(sqy, 0.0)) + math.Min(math.Max(qx, sqy), 0.0) - cornerR
	shadowMask := (1.0 - trofSmoothstep(-0.012, 0.085, shadowSDF)) * (1.0 - cov)
	if ly < 0.70 {
		shadowMask *= trofSmoothstep(0.38, 0.75, ly)
	}

	if cov <= 1e-6 {
		return trofSample{shadowMask: shadowMask}
	}

	nx := trofClamp01(math.Abs(lx) / math.Max(effHalfW, 0.1))
	ny := trofClamp01(ly / math.Max(effBotY, 0.1))

	// Metamorphic slate cleavage strata (subtle layered planes and mineral grain).
	strataA := trofLocalNoise(lx*5.5+float64(cMod)*11.3, ly*14.0+float64(rMod)*5.7, p.seed+277) - 0.5
	strataB := trofLocalNoise(lx*22.0+float64(cMod)*17.1, ly*28.0+float64(rMod)*13.1, p.seed+293) - 0.5
	cleavage := 0.68*strataA + 0.32*strataB

	// Per-shingle tilted shading and mineral hue variation.
	tiltX := (trofHash2F(cMod, rMod, p.seed+307) - 0.5) * 0.24 * (0.4 + p.wear)
	tiltY := (trofHash2F(cMod, rMod, p.seed+317) - 0.5) * 0.16 * (0.4 + p.wear)
	toneJitter := (trofHash2F(cMod, rMod, p.seed+331) - 0.5) * 2.0 * (0.24 + 0.66*p.wear)
	accentMix := trofHash2F(cMod, rMod, p.seed+347) * (0.28 + 0.45*p.wear)

	// Height rises from tucked top to exposed thick split butt edge, with bevelled sides.
	edgeBevel := 1.0 - 0.26*trofSmoothstep(0.84, 1.0, nx)
	buttStep := 1.0 - 0.18*trofSmoothstep(0.93, 1.0, ny)
	h := (0.30 + 0.52*ny + tiltX*lx + tiltY*(ny-0.5) + 0.08*cleavage) * edgeBevel * buttStep
	h = trofClamp01(h)

	// Weathered patina shifts: slightly darker tucked top, paler sun-bleached lower face.
	tileBase := trofMixRGB(p.palette.base, p.palette.accent, accentMix)
	faceGrad := trofClamp01(0.28 + 0.56*ny + 0.22*tiltX*lx + 0.20*cleavage)
	col := trofMixRGB(p.palette.dark, tileBase, trofClamp01(faceGrad*1.25))
	col = trofMixRGB(col, p.palette.light, trofSmoothstep(0.65, 0.96, faceGrad)*0.42)

	// Crisp knapped edge highlight along the lower butt rim.
	buttHighlight := trofSmoothstep(0.89, 0.95, ny) * (1.0 - trofSmoothstep(0.96, 1.0, ny)) * (0.09 + 0.08*p.palette.gloss)
	col = trofScaleRGB(col, (1.0+0.28*toneJitter)*edgeBevel)
	col[0] += buttHighlight
	col[1] += buttHighlight
	col[2] += buttHighlight * 1.04

	// Seam mask strong along vertical joints and tucked upper edge where moss thrives.
	seam := math.Max(trofSmoothstep(0.80, 1.0, nx)*0.90, (1.0-trofSmoothstep(0.0, 0.28, ny))*0.92)
	seam = math.Max(seam, trofSmoothstep(0.90, 1.0, ny)*0.55)

	return trofSample{
		rgb:        trofClampRGB(col),
		height:     h,
		coverage:   cov,
		shadowMask: shadowMask,
		seamMask:   trofClamp01(seam),
	}
}

// trofEvalThatch synthesizes dense layered golden-brown cottage straw reeds combed
// downward with tufted horizontal eaves tiers.
func trofEvalThatch(p trofParams, u, v float64) (trofRGB, float64, float64) {
	fy := v * float64(p.rows)
	baseRow := int(math.Floor(fy))

	// Global periodic vertical straw reed fields (multi-scale combed fibers).
	// Slight horizontal comb wave keeps reeds natural while preserving exact periodicity.
	combWave := (trofPeriodicNoise(u, v, p.cols*2, p.rows*2, p.seed+401) - 0.5) * 0.025
	uComb := u + combWave
	uComb = uComb - math.Floor(uComb)

	reedCoarse := trofPeriodicNoise(uComb, v, p.cols*10, p.rows*2, p.seed+419)
	reedMid := trofPeriodicNoise(uComb, v, p.cols*22, p.rows*3, p.seed+433)
	reedFine := trofPeriodicNoise(uComb, v, p.cols*44, p.rows*5, p.seed+449)
	reedStalk := 0.35*reedCoarse + 0.40*reedMid + 0.25*reedFine

	col := p.palette.seamDark
	height := 0.12
	seamMask := 0.85

	// Composite overlapping horizontal eaves tiers back-to-front.
	for dr := 0; dr >= -1; dr-- {
		r := baseRow + dr
		rMod := trofMod(r, p.rows)
		ly := fy - float64(r)

		shift := trofRowShift(rMod, p.rows)
		fx := u*float64(p.cols) + shift
		baseCol := int(math.Floor(fx))

		for dc := -1; dc <= 1; dc++ {
			c := baseCol + dc
			cMod := trofMod(c, p.cols)
			lx := (fx - float64(c)) - 0.5

			s := trofEvalThatchTuft(p, lx, ly, cMod, rMod, reedStalk, reedFine)
			if s.shadowMask > 0 {
				sh := 1.0 - 0.54*s.shadowMask
				col = trofScaleRGB(col, sh)
				height *= 1.0 - 0.36*s.shadowMask
				seamMask = math.Max(seamMask, s.shadowMask*0.92)
			}
			if s.coverage > 0 {
				col = trofMixRGB(col, s.rgb, s.coverage)
				height = trofLerp(height, s.height, s.coverage)
				seamMask = trofLerp(seamMask, s.seamMask, s.coverage)
			}
		}
	}

	return col, height, trofClamp01(seamMask)
}

func trofEvalThatchTuft(p trofParams, lx, ly float64, cMod, rMod int, reedStalk, reedFine float64) trofSample {
	// Overlapping combed reed bundles with feathered, uneven eave tips.
	bundleLen := 1.12 + (trofHash2F(cMod, rMod, p.seed+461)-0.5)*0.10
	// High-frequency reed-tip feathering along the bottom eave edge.
	tipFeather := (trofLocalNoise(lx*28.0+float64(cMod)*13.7, float64(rMod)*7.1, p.seed+479) - 0.5) * 0.16
	tipArch := 0.05 * math.Cos(trofClamp01(math.Abs(lx)*2.0)*math.Pi*0.5)
	effBotY := bundleLen + tipFeather + tipArch

	halfW := 0.56
	if ly < -0.10 || ly > effBotY+0.28 || math.Abs(lx) > halfW+0.12 {
		return trofSample{}
	}

	// Feathered side blending so adjacent reed bundles weave together seamlessly.
	sideDist := math.Abs(lx) - 0.44
	sideCov := 1.0 - trofSmoothstep(0.0, 0.14, sideDist)
	topCov := trofSmoothstep(-p.aaWidth, p.aaWidth, ly)
	botCov := 1.0 - trofSmoothstep(-p.aaWidth*1.4, p.aaWidth*1.4, ly-effBotY)
	cov := sideCov * topCov * botCov

	// Soft feathered overhang shadow below each tufted eave tier.
	sBot := ly - effBotY
	shadowMask := (1.0 - trofSmoothstep(0.0, 0.18, sBot)) * trofSmoothstep(-0.02, 0.06, sBot) * sideCov * (1.0 - cov)

	if cov <= 1e-6 {
		return trofSample{shadowMask: shadowMask}
	}

	ny := trofClamp01(ly / math.Max(effBotY, 0.1))
	nx := trofClamp01(math.Abs(lx) / 0.5)

	// Per-bundle and local straw reed streaks.
	localReed := trofLocalNoise(lx*36.0+float64(cMod)*19.3, ly*3.5+float64(rMod)*5.1, p.seed+499)
	stalk := 0.55*reedStalk + 0.45*localReed

	// Bundle fullness dome across width + vertical ramp toward thick combed eave lip.
	bundleDome := 0.78 + 0.22*(1.0-nx*nx)
	tierRamp := 0.30 + 0.46*trofSmoothstep(0.0, 0.90, ny)
	h := tierRamp*bundleDome + 0.24*(stalk-0.35) + 0.08*(reedFine-0.5)
	h = trofClamp01(h)

	// Golden straw variation: darker weathered roots under upper tier, sun-bleached tips.
	bundleJitter := (trofHash2F(cMod, rMod, p.seed+521) - 0.5) * 2.0 * (0.22 + 0.58*p.wear)
	strawTone := trofClamp01(0.18 + 0.56*stalk + 0.26*ny + 0.14*(reedFine-0.5))
	col := trofMixRGB(p.palette.dark, p.palette.base, trofClamp01(strawTone*1.25))
	col = trofMixRGB(col, p.palette.light, trofSmoothstep(0.58, 0.95, strawTone)*0.62)
	col = trofMixRGB(col, p.palette.accent, trofHash2F(cMod, rMod, p.seed+541)*0.25)

	// Weathered gray-brown aging on older thatch controlled by wear.
	if p.wear > 0 {
		col = trofMixRGB(col, p.palette.patinaTint, p.wear*0.26*(0.5+0.5*(1.0-ny)))
	}
	col = trofScaleRGB(col, 1.0+0.20*bundleJitter)

	// Moss gathers along the damp horizontal eave shadow lines.
	seam := math.Max((1.0-trofSmoothstep(0.0, 0.32, ny))*0.95, trofSmoothstep(0.84, 1.0, ny)*0.60)

	return trofSample{
		rgb:        trofClampRGB(col),
		height:     h,
		coverage:   cov,
		shadowMask: shadowMask,
		seamMask:   trofClamp01(seam),
	}
}

// trofEvalStandingSeam synthesizes sleek architectural metal roof panels with crisp
// vertical raised lock-seams, subtle oil-canning waves, horizontal lap joints, and brushed sheen.
func trofEvalStandingSeam(p trofParams, u, v float64) (trofRGB, float64, float64) {
	fx := u * float64(p.cols)
	colIdx := int(math.Floor(fx))
	lx := (fx - float64(colIdx)) - 0.5 // -0.5..0.5; raised standing seam centered at lx = 0

	// Panel index wraps cleanly across the pan center (u=0/1) so adjacent border pixels
	// belong to the same sheet with zero discontinuity.
	panMod := trofMod(int(math.Floor(fx+0.5)), p.cols)

	fy := v * float64(p.rows)
	rowIdx := int(math.Floor(fy))
	ly := fy - float64(rowIdx) // 0..1; horizontal lap joint at ly = 0.5
	sheetMod := trofMod(int(math.Floor(fy+0.5)), p.rows)

	// Distance to nearest vertical standing seam at lx = 0.
	distToSeam := math.Abs(lx) // 0 at seam crest center, 0.5 at pan center
	// Smooth signed flank normal: -1 on left flank (facing upper-left light), +1 on right flank.
	flankSign := trofSmoothstep(-0.018, 0.018, lx)*2.0 - 1.0

	// Standing-seam rib geometry: crisp raised folded lock-seam profile.
	const ribHalfW = 0.068
	const grooveW = 0.032

	ribBody := 1.0 - trofSmoothstep(ribHalfW-p.aaWidth, ribHalfW+p.aaWidth, distToSeam)
	// Crisp folded crimp crease right down the center of the lock-seam.
	crimpLine := 1.0 - trofSmoothstep(0.008, 0.022, distToSeam)
	// Tight recessed bend groove immediately flanking the standing seam base.
	grooveMask := trofSmoothstep(ribHalfW-0.006, ribHalfW+0.008, distToSeam) *
		(1.0 - trofSmoothstep(ribHalfW+0.010, ribHalfW+grooveW+0.014, distToSeam))
	// Soft directional cast shadow to the right of each raised vertical seam (lx > ribHalfW).
	castShadow := 0.0
	if lx > 0 {
		castShadow = trofSmoothstep(ribHalfW, ribHalfW+0.015, distToSeam) *
			(1.0 - trofSmoothstep(ribHalfW+0.015, ribHalfW+0.11, distToSeam))
	}

	// Subtle horizontal panel end-lap joint at ly = 0.5.
	lapDelta := ly - 0.5
	lapDist := math.Abs(lapDelta)
	lapGroove := (1.0 - trofSmoothstep(0.006, 0.024, lapDist)) * (1.0 - ribBody*0.75)
	lapShadow := trofSmoothstep(0.0, 0.012, lapDelta) * (1.0 - trofSmoothstep(0.012, 0.065, lapDelta)) * (1.0 - ribBody*0.80)

	// Strictly periodic fine vertical brushed-metal micro-grain and gentle oil-canning wave.
	brushFine := trofPeriodicNoise(u, v, p.cols*36, p.rows*4, p.seed+601) - 0.5
	brushCoarse := trofPeriodicNoise(u, v, p.cols*12, p.rows*2, p.seed+617) - 0.5
	oilCan := math.Sin(u*float64(p.cols)*2.0*math.Pi) * math.Sin(v*float64(p.rows)*2.0*math.Pi) * 0.032

	// Per-panel subtle metallic tint & oxidation variance (shared along each vertical sheet).
	panelJitter := (trofHash2F(panMod, 0, p.seed+647) - 0.5) * 2.0 * (0.14 + 0.42*p.wear)
	sheetJitter := (trofHash2F(panMod, sheetMod, p.seed+661) - 0.5) * 0.14 * (0.30 + p.wear)
	patinaNoise := trofPeriodicFBM(u, v, p.cols*2, p.rows*2, 3, p.seed+677)

	// Height profile: flat metal pan (~0.36), base bend groove (~0.18), tall crisp lock-seam (~0.95).
	panH := 0.36 + oilCan + 0.022*brushCoarse + 0.012*brushFine - 0.14*grooveMask - 0.09*lapGroove
	ribTop := 0.94 - 0.10*crimpLine - 0.04*(distToSeam/ribHalfW)
	h := trofLerp(panH, ribTop, ribBody)
	h = trofClamp01(h)

	// Anisotropic metallic shading across the panel pan (strictly periodic across u=0/1).
	aniso := 0.5 + 0.5*math.Cos(u*float64(p.cols)*2.0*math.Pi+oilCan*6.0)
	baseTone := trofMixRGB(p.palette.base, p.palette.accent, trofClamp01(0.18+0.45*patinaNoise*p.wear))
	panMix := trofClamp01(0.38 + 0.32*aniso + 0.12*brushCoarse + 0.08*brushFine)
	col := trofMixRGB(p.palette.dark, baseTone, trofClamp01(panMix*1.25))
	col = trofMixRGB(col, p.palette.light, trofSmoothstep(0.62, 0.95, panMix)*0.40)

	// Directional sheen on the raised lock-seam flanks: bright left catch-light, shaded right face.
	if ribBody > 0 {
		leftLight := -flankSign // +1 on left flank (lx < 0), -1 on right flank (lx > 0)
		ribLight := 0.55 + 0.38*leftLight
		ribCol := trofMixRGB(p.palette.dark, p.palette.light, trofClamp01(ribLight))
		ribSpec := math.Max(0.0, leftLight) * (0.16 + 0.32*p.palette.gloss) * (1.0 - crimpLine*0.7)
		ribCol[0] += ribSpec
		ribCol[1] += ribSpec
		ribCol[2] += ribSpec * 1.04
		ribCol = trofScaleRGB(ribCol, 1.0-0.36*crimpLine)
		col = trofMixRGB(col, ribCol, ribBody)
	}

	// Apply seam base groove AO, cast shadow, and horizontal lap shadow.
	shadowFactor := 1.0 - 0.34*grooveMask - 0.38*castShadow - 0.28*lapGroove - 0.22*lapShadow
	col = trofScaleRGB(col, shadowFactor*(1.0+panelJitter+sheetJitter))

	// Subtle horizontal lap catch-light just above the lap drop (ly approaching 0.5 from above).
	lapHighlight := trofSmoothstep(0.45, 0.492, ly) * (1.0 - trofSmoothstep(0.495, 0.505, ly)) * (1.0 - ribBody) * (0.08 + 0.12*p.palette.gloss)
	col[0] += lapHighlight
	col[1] += lapHighlight
	col[2] += lapHighlight

	// Moss creeps along the standing seam base grooves and horizontal lap crevices.
	seam := math.Max(math.Max(grooveMask*0.95, castShadow*0.70), math.Max(lapGroove*0.90, lapShadow*0.65))

	return trofClampRGB(col), h, trofClamp01(seam)
}

// trofPeriodicFBM evaluates strictly periodic 2D fractional Brownian motion on [0, 1)^2.
func trofPeriodicFBM(u, v float64, periodX, periodY, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	px := periodX
	py := periodY
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	for i := range octaves {
		sum += amp * trofPeriodicNoise(u, v, px, py, seed+int64(i)*131)
		norm += amp
		amp *= 0.5
		px *= 2
		py *= 2
	}
	if norm <= 0 {
		return 0.5
	}
	return sum / norm
}

// trofPeriodicNoise evaluates strictly periodic smooth 2D value noise in [0, 1]
// with integer lattice periods periodX and periodY over [0, 1)^2.
func trofPeriodicNoise(u, v float64, periodX, periodY int, seed int64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	x := (u - math.Floor(u)) * float64(periodX)
	y := (v - math.Floor(v)) * float64(periodY)

	ix0 := int(math.Floor(x))
	iy0 := int(math.Floor(y))
	tx := x - float64(ix0)
	ty := y - float64(iy0)

	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	x0 := trofMod(ix0, periodX)
	x1 := trofMod(ix0+1, periodX)
	y0 := trofMod(iy0, periodY)
	y1 := trofMod(iy0+1, periodY)

	v00 := trofHash2F(x0, y0, seed)
	v10 := trofHash2F(x1, y0, seed)
	v01 := trofHash2F(x0, y1, seed)
	v11 := trofHash2F(x1, y1, seed)

	nx0 := trofLerp(v00, v10, sx)
	nx1 := trofLerp(v01, v11, sx)
	return trofLerp(nx0, nx1, sy)
}

// trofLocalNoise evaluates smooth 2D value noise in [0, 1] in cell-local coordinates.
func trofLocalNoise(x, y float64, seed int64) float64 {
	ix0 := int(math.Floor(x))
	iy0 := int(math.Floor(y))
	tx := x - float64(ix0)
	ty := y - float64(iy0)

	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	v00 := trofHash2F(ix0, iy0, seed)
	v10 := trofHash2F(ix0+1, iy0, seed)
	v01 := trofHash2F(ix0, iy0+1, seed)
	v11 := trofHash2F(ix0+1, iy0+1, seed)

	nx0 := trofLerp(v00, v10, sx)
	nx1 := trofLerp(v01, v11, sx)
	return trofLerp(nx0, nx1, sy)
}

func trofHash2F(x, y int, seed int64) float64 {
	h := uint64(0x6a09e667f3bcc909) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func trofSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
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

func trofMixRGB(a, b trofRGB, t float64) trofRGB {
	return trofRGB{
		trofLerp(a[0], b[0], t),
		trofLerp(a[1], b[1], t),
		trofLerp(a[2], b[2], t),
	}
}

func trofScaleRGB(c trofRGB, s float64) trofRGB {
	return trofRGB{c[0] * s, c[1] * s, c[2] * s}
}

func trofClampRGB(c trofRGB) trofRGB {
	return trofRGB{trofClamp01(c[0]), trofClamp01(c[1]), trofClamp01(c[2])}
}

func trofSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := trofClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func trofMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func trofClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func trofLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func trofQuantizeU8(v float64) uint8 {
	c := trofClamp01(v)
	return uint8(math.Round(c * 255.0))
}

func trofRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
