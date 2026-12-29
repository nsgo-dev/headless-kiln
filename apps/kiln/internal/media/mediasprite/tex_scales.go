package mediasprite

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

// TexScalesPattern names a procedural overlapping scale or shingle layout pattern.
type TexScalesPattern string

const (
	TexScalesDragon   TexScalesPattern = "dragon"
	TexScalesFish     TexScalesPattern = "fish"
	TexScalesShingles TexScalesPattern = "shingles"
	TexScalesArmor    TexScalesPattern = "armor"
)

// TexScalesPreset names a built-in color palette for procedural scales and shingles.
type TexScalesPreset string

const (
	TexScalesEmeraldDragon TexScalesPreset = "emerald-dragon"
	TexScalesCrimsonWyrm   TexScalesPreset = "crimson-wyrm"
	TexScalesKoiGold       TexScalesPreset = "koi-gold"
	TexScalesSlateRoof     TexScalesPreset = "slate-roof"
	TexScalesCedarShingle  TexScalesPreset = "cedar-shingle"
	TexScalesSteelLamellar TexScalesPreset = "steel-lamellar"
)

const (
	DefaultTexScalesWidth     = 512
	DefaultTexScalesHeight    = 512
	MinTexScalesDim           = 16
	MaxTexScalesDim           = 4096
	DefaultTexScalesPattern   = TexScalesDragon
	DefaultTexScalesPreset    = TexScalesEmeraldDragon
	DefaultTexScalesCols      = 8
	MinTexScalesCols          = 2
	MaxTexScalesCols          = 64
	DefaultTexScalesRows      = 10
	MinTexScalesRows          = 2
	MaxTexScalesRows          = 64
	DefaultTexScalesVariation = 0.2
	MinTexScalesVariation     = 0.0
	MaxTexScalesVariation     = 1.0
	DefaultTexScalesSeed      = int64(1)
)

// ListTexScalesPatterns returns all supported scale patterns in canonical order.
func ListTexScalesPatterns() []string {
	return []string{
		string(TexScalesDragon),
		string(TexScalesFish),
		string(TexScalesShingles),
		string(TexScalesArmor),
	}
}

// ParseTexScalesPattern validates and normalizes a scale pattern name.
func ParseTexScalesPattern(raw string) (TexScalesPattern, error) {
	p := TexScalesPattern(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexScalesDragon, TexScalesFish, TexScalesShingles, TexScalesArmor:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex scales pattern %q (want %s)", raw, strings.Join(ListTexScalesPatterns(), ", "))
	}
}

// ListTexScalesPresets returns all supported scale color presets in canonical order.
func ListTexScalesPresets() []string {
	return []string{
		string(TexScalesEmeraldDragon),
		string(TexScalesCrimsonWyrm),
		string(TexScalesKoiGold),
		string(TexScalesSlateRoof),
		string(TexScalesCedarShingle),
		string(TexScalesSteelLamellar),
	}
}

// ParseTexScalesPreset validates and normalizes a scale preset name.
func ParseTexScalesPreset(raw string) (TexScalesPreset, error) {
	p := TexScalesPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexScalesEmeraldDragon, TexScalesCrimsonWyrm, TexScalesKoiGold,
		TexScalesSlateRoof, TexScalesCedarShingle, TexScalesSteelLamellar:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex scales preset %q (want %s)", raw, strings.Join(ListTexScalesPresets(), ", "))
	}
}

// TexScalesOptions configures GenerateTexScales and GenerateTexScalesFile.
type TexScalesOptions struct {
	Width     int
	Height    int
	Pattern   TexScalesPattern
	Preset    TexScalesPreset
	Cols      int
	Rows      int
	Variation float64
	ColorA    string
	ColorB    string
	HeightMap bool
	Seed      int64
}

// DefaultTexScalesOptions returns TexScalesOptions populated with defaults.
func DefaultTexScalesOptions() TexScalesOptions {
	return TexScalesOptions{
		Width:     DefaultTexScalesWidth,
		Height:    DefaultTexScalesHeight,
		Pattern:   DefaultTexScalesPattern,
		Preset:    DefaultTexScalesPreset,
		Cols:      DefaultTexScalesCols,
		Rows:      DefaultTexScalesRows,
		Variation: DefaultTexScalesVariation,
		HeightMap: false,
		Seed:      DefaultTexScalesSeed,
	}
}

// TexScalesReport summarizes a generated procedural scale/shingle texture.
type TexScalesReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Pattern          string  `json:"pattern"`
	Preset           string  `json:"preset"`
	Cols             int     `json:"cols"`
	Rows             int     `json:"rows"`
	HeightMap        bool    `json:"heightMap"`
	MeanLuminance    float64 `json:"meanLuminance"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tsclParams struct {
	width     int
	height    int
	pattern   TexScalesPattern
	preset    TexScalesPreset
	cols      int
	rows      int
	variation float64
	colorA    [3]float64
	colorB    [3]float64
	heightMap bool
	seed      int64
	aaWidth   float64
}

type tsclSample struct {
	rgb        [3]float64
	height     float64
	coverage   float64
	shadowMask float64
}

// GenerateTexScales synthesizes a seamless tileable overlapping dragon/fish scale,
// roof shingle, or scale-mail armor PBR texture (albedo or grayscale height/bump map).
func GenerateTexScales(opts TexScalesOptions) (*image.NRGBA, TexScalesReport, error) {
	p, err := tsclResolveParams(opts)
	if err != nil {
		return nil, TexScalesReport{}, err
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
			rgb, h := tsclEval(p, u, v)

			var r8, g8, b8 uint8
			if p.heightMap {
				gray := tsclQuantizeU8(h)
				r8, g8, b8 = gray, gray, gray
			} else {
				r8 = tsclQuantizeU8(rgb[0])
				g8 = tsclQuantizeU8(rgb[1])
				b8 = tsclQuantizeU8(rgb[2])
			}

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = 255

			lumaSum += (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
		}
	}

	hDiff, vDiff := tsclSeamMAE(img)
	report := TexScalesReport{
		Width:            p.width,
		Height:           p.height,
		Pattern:          string(p.pattern),
		Preset:           string(p.preset),
		Cols:             p.cols,
		Rows:             p.rows,
		HeightMap:        p.heightMap,
		MeanLuminance:    tsclRound6(lumaSum / float64(p.width*p.height)),
		SeamlessEdgeDiff: tsclRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexScalesFile generates a procedural scale/shingle texture and writes it atomically as PNG.
func GenerateTexScalesFile(outPath string, opts TexScalesOptions) (TexScalesReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexScalesReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexScales(opts)
	if err != nil {
		return TexScalesReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexScalesReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexScalesReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tsclResolveParams(opts TexScalesOptions) (tsclParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexScalesWidth
	}
	if w < MinTexScalesDim || w > MaxTexScalesDim {
		return tsclParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexScalesDim, MaxTexScalesDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexScalesHeight
	}
	if h < MinTexScalesDim || h > MaxTexScalesDim {
		return tsclParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexScalesDim, MaxTexScalesDim, h)
	}

	pattern := opts.Pattern
	if strings.TrimSpace(string(pattern)) == "" {
		pattern = DefaultTexScalesPattern
	}
	pattern, err := ParseTexScalesPattern(string(pattern))
	if err != nil {
		return tsclParams{}, fmt.Errorf("media: %w", err)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexScalesPreset
	}
	preset, err = ParseTexScalesPreset(string(preset))
	if err != nil {
		return tsclParams{}, fmt.Errorf("media: %w", err)
	}

	cols := opts.Cols
	if cols == 0 {
		cols = DefaultTexScalesCols
	}
	if cols < MinTexScalesCols || cols > MaxTexScalesCols {
		return tsclParams{}, fmt.Errorf("media: cols must be between %d and %d, got %d", MinTexScalesCols, MaxTexScalesCols, cols)
	}

	rows := opts.Rows
	if rows == 0 {
		rows = DefaultTexScalesRows
	}
	if rows < MinTexScalesRows || rows > MaxTexScalesRows {
		return tsclParams{}, fmt.Errorf("media: rows must be between %d and %d, got %d", MinTexScalesRows, MaxTexScalesRows, rows)
	}

	variation := opts.Variation
	if math.IsNaN(variation) || math.IsInf(variation, 0) || variation < MinTexScalesVariation || variation > MaxTexScalesVariation {
		return tsclParams{}, fmt.Errorf("media: variation must be between %g and %g, got %v", MinTexScalesVariation, MaxTexScalesVariation, variation)
	}

	defA, defB := tsclPresetHex(preset)
	hexA := strings.TrimSpace(opts.ColorA)
	if hexA == "" {
		hexA = defA
	}
	colorA, err := tsclParseHexRGB(hexA)
	if err != nil {
		return tsclParams{}, diag.Usagef("-color1: %v", err)
	}

	hexB := strings.TrimSpace(opts.ColorB)
	if hexB == "" {
		hexB = defB
	}
	colorB, err := tsclParseHexRGB(hexB)
	if err != nil {
		return tsclParams{}, diag.Usagef("-color2: %v", err)
	}

	// Anti-aliasing width in cell units, clamped for stability across resolutions.
	pxPerCell := math.Min(float64(w)/float64(cols), float64(h)/float64(rows))
	aaWidth := 1.25 / math.Max(pxPerCell, 2.0)
	if aaWidth > 0.12 {
		aaWidth = 0.12
	}

	return tsclParams{
		width:     w,
		height:    h,
		pattern:   pattern,
		preset:    preset,
		cols:      cols,
		rows:      rows,
		variation: variation,
		colorA:    colorA,
		colorB:    colorB,
		heightMap: opts.HeightMap,
		seed:      opts.Seed,
		aaWidth:   aaWidth,
	}, nil
}

func tsclPresetHex(preset TexScalesPreset) (colorA, colorB string) {
	switch preset {
	case TexScalesCrimsonWyrm:
		return "#b82924", "#2c0b0c"
	case TexScalesKoiGold:
		return "#e8a832", "#5c2c0c"
	case TexScalesSlateRoof:
		return "#6b7685", "#242a33"
	case TexScalesCedarShingle:
		return "#9c6644", "#3a2315"
	case TexScalesSteelLamellar:
		return "#a6b2bd", "#2c343d"
	default: // TexScalesEmeraldDragon
		return "#2e8b57", "#0b281c"
	}
}

// tsclRowShift returns a strictly Y-periodic horizontal stagger in [0, 1) for row rMod.
// Even row counts use an exact half-row (0.5) stagger; odd row counts use a uniform
// rational step (rows/2)/rows so every adjacent pair of rows (including across v=0/1)
// shifts by the same offset while preserving exact periodicity.
func tsclRowShift(rMod, rows int) float64 {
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

func tsclEval(p tsclParams, u, v float64) ([3]float64, float64) {
	u = u - math.Floor(u)
	v = v - math.Floor(v)

	fy := v * float64(p.rows)
	baseRow := int(math.Floor(fy))

	// Deep recessed crevice backing behind all overlapping scale layers.
	col := [3]float64{
		p.colorB[0] * 0.42,
		p.colorB[1] * 0.42,
		p.colorB[2] * 0.44,
	}
	height := 0.06

	// Composite back-to-front: lower rows (dr=0) lie underneath upper rows (dr=-1),
	// so upper scales overlap downward over lower scales with contact underlap shadows.
	for dr := 0; dr >= -1; dr-- {
		r := baseRow + dr
		rMod := tsclMod(r, p.rows)
		ly := fy - float64(r)

		shift := tsclRowShift(rMod, p.rows)
		fx := u*float64(p.cols) + shift
		baseCol := int(math.Floor(fx))

		for dc := -1; dc <= 1; dc++ {
			c := baseCol + dc
			cMod := tsclMod(c, p.cols)
			lx := (fx - float64(c)) - 0.5

			var s tsclSample
			switch p.pattern {
			case TexScalesFish:
				s = tsclEvalFish(p, lx, ly, cMod, rMod)
			case TexScalesShingles:
				s = tsclEvalShingles(p, lx, ly, cMod, rMod)
			case TexScalesArmor:
				s = tsclEvalArmor(p, lx, ly, cMod, rMod)
			default: // TexScalesDragon
				s = tsclEvalDragon(p, lx, ly, cMod, rMod)
			}

			// Apply cast underlap shadow onto whatever lies behind this scale.
			if s.shadowMask > 0 {
				sh := 1.0 - 0.52*s.shadowMask
				col[0] *= sh
				col[1] *= sh
				col[2] *= sh
				height *= 1.0 - 0.35*s.shadowMask
			}

			if s.coverage > 0 {
				col[0] = tsclLerp(col[0], s.rgb[0], s.coverage)
				col[1] = tsclLerp(col[1], s.rgb[1], s.coverage)
				col[2] = tsclLerp(col[2], s.rgb[2], s.coverage)
				height = tsclLerp(height, s.height, s.coverage)
			}
		}
	}

	col[0] = tsclClamp01(col[0])
	col[1] = tsclClamp01(col[1])
	col[2] = tsclClamp01(col[2])
	return col, tsclClamp01(height)
}

// tsclEvalDragon evaluates a pointed diamond/teardrop reptile/dragon scale
// with a prominent central ridge keel and recessed shadow underlap.
func tsclEvalDragon(p tsclParams, lx, ly float64, cMod, rMod int) tsclSample {
	const tipLen = 1.84
	if ly < -0.15 || ly > tipLen+0.25 || math.Abs(lx) > 0.72 {
		return tsclSample{}
	}

	// Half-width profile: widens softly across upper body then tapers to a dragon-scale point.
	halfW := tsclDragonHalfWidth(ly, tipLen)
	dx := math.Abs(lx) - halfW
	dyTop := -ly
	dyBot := ly - tipLen

	// Approximate signed distance (negative inside scale).
	sdf := math.Max(dx, math.Max(dyTop, dyBot))
	if dx > 0 && dyBot > 0 {
		sdf = math.Hypot(dx, dyBot)
	}

	cov := 1.0 - tsclSmoothstep(-p.aaWidth, p.aaWidth, sdf)

	// Cast shadow slightly below the lower pointed edges onto the underlying scale.
	shadowHalfW := tsclDragonHalfWidth(ly-0.08, tipLen) + 0.03
	shadowSDF := math.Max(math.Abs(lx)-shadowHalfW, math.Max(-(ly-0.06), (ly-0.09)-tipLen))
	shadowMask := (1.0 - tsclSmoothstep(-0.02, 0.14, shadowSDF)) * (1.0 - cov)
	if ly < 0.80 {
		shadowMask *= tsclSmoothstep(0.45, 0.85, ly)
	}

	if cov <= 1e-6 {
		return tsclSample{shadowMask: shadowMask}
	}

	// Normalized interior coordinates.
	nx := 0.0
	if halfW > 1e-5 {
		nx = tsclClamp01(math.Abs(lx) / halfW)
	}
	ny := tsclClamp01(ly / tipLen)

	// Central ridge keel running down lx = 0, strongest across the exposed lower half.
	keelProfile := math.Exp(-math.Pow(nx/0.22, 2.0))
	keelMask := tsclSmoothstep(0.15, 0.55, ny) * (1.0 - tsclSmoothstep(0.86, 1.0, ny))
	keel := keelProfile * keelMask

	// Convex dome across width and gentle rise from tucked root toward the exposed body.
	dome := math.Sqrt(math.Max(0.0, 1.0-nx*nx*0.92))
	rootTuck := tsclSmoothstep(0.0, 0.42, ny)
	tipSlope := 1.0 - 0.30*tsclSmoothstep(0.74, 1.0, ny)

	// Fine keratin ridges radiating subtly from the keel.
	grain := tsclLocalNoise(lx*8.0+float64(cMod)*3.7, ly*5.0+float64(rMod)*5.3, p.seed+101) - 0.5
	microLines := 0.5 + 0.5*math.Sin((nx*14.0+ny*9.0+grain*1.8)*math.Pi)

	scaleJitter := (tsclHash2F(cMod, rMod, p.seed+17) - 0.5) * 2.0 * p.variation
	hueJitter := (tsclHash2F(cMod, rMod, p.seed+53) - 0.5) * 0.45 * p.variation

	h := 0.24 + 0.46*dome*rootTuck*tipSlope + 0.24*keel + 0.04*grain + 0.025*(microLines-0.5)
	h = tsclClamp01(h + 0.06*scaleJitter)

	// Blend from dark edge/root shadow (colorB) toward vibrant center/keel (colorA).
	centerMix := tsclClamp01(0.18 + 0.62*dome*rootTuck + 0.28*keel - 0.22*nx*nx)
	rgb := tsclMixColor(p.colorB, p.colorA, centerMix)

	// Bright specular highlight along the central keel ridge.
	keelSpec := keel * 0.20
	rgb[0] = tsclClamp01(rgb[0]*(1.0+0.32*scaleJitter+hueJitter) + keelSpec + grain*0.04)
	rgb[1] = tsclClamp01(rgb[1]*(1.0+0.30*scaleJitter) + keelSpec*0.95 + grain*0.04)
	rgb[2] = tsclClamp01(rgb[2]*(1.0+0.32*scaleJitter-hueJitter) + keelSpec*0.85 + grain*0.04)

	// Subtle dark rim around the scale margin for crisp separation.
	rimDark := 1.0 - 0.28*tsclSmoothstep(0.76, 1.0, nx)
	rgb[0] *= rimDark
	rgb[1] *= rimDark
	rgb[2] *= rimDark

	return tsclSample{
		rgb:        rgb,
		height:     h,
		coverage:   cov,
		shadowMask: shadowMask,
	}
}

func tsclDragonHalfWidth(ly, tipLen float64) float64 {
	if ly <= 0 {
		return 0.46
	}
	if ly < 0.78 {
		t := ly / 0.78
		return 0.46 + 0.038*math.Sin(t*math.Pi*0.5)
	}
	if ly >= tipLen {
		return 0.0
	}
	t := (ly - 0.78) / (tipLen - 0.78)
	return 0.498 * math.Pow(1.0-t, 0.84)
}

// tsclEvalFish evaluates a smooth rounded semicircular fish/mermaid scale
// with concentric growth rings and iridescent edge sheen.
func tsclEvalFish(p tsclParams, lx, ly float64, cMod, rMod int) tsclSample {
	const arcCenterY = 0.92
	const rx = 0.498
	const ry = 0.80
	if ly < -0.15 || ly > arcCenterY+ry+0.25 || math.Abs(lx) > 0.72 {
		return tsclSample{}
	}

	var sdf float64
	if ly <= arcCenterY {
		sdf = math.Max(math.Abs(lx)-rx, -ly)
	} else {
		ex := lx / rx
		ey := (ly - arcCenterY) / ry
		er := math.Hypot(ex, ey)
		sdf = (er - 1.0) * math.Min(rx, ry)
	}

	cov := 1.0 - tsclSmoothstep(-p.aaWidth, p.aaWidth, sdf)

	// Soft underlap shadow beneath the semicircular lobe.
	var shadowSDF float64
	sly := ly - 0.08
	if sly <= arcCenterY {
		shadowSDF = math.Max(math.Abs(lx)-(rx+0.02), -sly)
	} else {
		ex := lx / (rx + 0.025)
		ey := (sly - arcCenterY) / (ry + 0.03)
		shadowSDF = (math.Hypot(ex, ey) - 1.0) * math.Min(rx, ry)
	}
	shadowMask := (1.0 - tsclSmoothstep(-0.02, 0.13, shadowSDF)) * (1.0 - cov)
	if ly < 0.75 {
		shadowMask *= tsclSmoothstep(0.4, 0.8, ly)
	}

	if cov <= 1e-6 {
		return tsclSample{shadowMask: shadowMask}
	}

	// Radial distance inside the semicircular lobe for smooth doming and iridescence.
	ex := lx / rx
	ey := math.Max(0.0, (ly-arcCenterY)/ry)
	radial := tsclClamp01(math.Hypot(ex, ey))
	ny := tsclClamp01(ly / (arcCenterY + ry))

	dome := math.Sqrt(math.Max(0.0, 1.0-radial*radial*0.88))
	rootTuck := tsclSmoothstep(0.0, 0.46, ny)

	// Subtle concentric growth rings (circuli) and radial striae.
	circuli := 0.5 + 0.5*math.Sin(radial*22.0*math.Pi)
	angle := math.Atan2(ly-arcCenterY, lx)
	striae := 0.5 + 0.5*math.Sin(angle*12.0)

	scaleJitter := (tsclHash2F(cMod, rMod, p.seed+211) - 0.5) * 2.0 * p.variation
	iridPhase := tsclHash2F(cMod, rMod, p.seed+257) * 2.0 * math.Pi

	h := 0.20 + 0.68*dome*rootTuck + 0.025*(circuli-0.5) + 0.015*(striae-0.5)
	h = tsclClamp01(h + 0.05*scaleJitter)

	// Base scale color gradient from tucked root/rim to smooth glossy center.
	bodyMix := tsclClamp01(0.22 + 0.66*dome*rootTuck + 0.06*(circuli-0.5))
	rgb := tsclMixColor(p.colorB, p.colorA, bodyMix)

	// Iridescent edge sheen band near the rounded rim (radial in 0.66..0.96).
	sheenBand := tsclSmoothstep(0.60, 0.84, radial) * (1.0 - tsclSmoothstep(0.92, 1.0, radial)) * tsclSmoothstep(0.35, 0.72, ny)
	iridR := 0.5 + 0.5*math.Sin(iridPhase+radial*5.0)
	iridG := 0.5 + 0.5*math.Sin(iridPhase+radial*5.0+2.094)
	iridB := 0.5 + 0.5*math.Sin(iridPhase+radial*5.0+4.189)
	sheen := sheenBand * 0.30

	// Glossy specular highlight near upper-center of exposed crescent.
	specDist := math.Hypot(lx*1.4, (ly-1.16)*1.6)
	spec := math.Exp(-specDist*specDist*7.5) * 0.22

	rgb[0] = tsclClamp01(rgb[0]*(1.0+0.28*scaleJitter) + sheen*(0.45+0.55*iridR) + spec)
	rgb[1] = tsclClamp01(rgb[1]*(1.0+0.28*scaleJitter) + sheen*(0.45+0.55*iridG) + spec)
	rgb[2] = tsclClamp01(rgb[2]*(1.0+0.28*scaleJitter) + sheen*(0.45+0.55*iridB) + spec)

	return tsclSample{
		rgb:        rgb,
		height:     h,
		coverage:   cov,
		shadowMask: shadowMask,
	}
}

// tsclEvalShingles evaluates staggered weathered wooden/slate architectural roof shingles
// with per-shingle height & hue jitter, lap slope, and weathered grain streaks.
func tsclEvalShingles(p tsclParams, lx, ly float64, cMod, rMod int) tsclSample {
	lenJitter := (tsclHash2F(cMod, rMod, p.seed+307) - 0.5) * 0.07
	botY := 1.08 + lenJitter
	halfW := 0.482

	if ly < -0.15 || ly > botY+0.25 || math.Abs(lx) > 0.72 {
		return tsclSample{}
	}

	// Slight organic edge wobble along the weathered bottom butt edge.
	edgeWobble := (tsclLocalNoise(lx*6.0+float64(cMod)*4.1, float64(rMod)*7.3, p.seed+331) - 0.5) * 0.022
	effBotY := botY + edgeWobble

	// Rounded-rectangle SDF for crisp shingle corners.
	const cornerR = 0.032
	qx := math.Abs(lx) - (halfW - cornerR)
	cy := effBotY * 0.5
	qy := math.Abs(ly-cy) - (cy - cornerR)
	sdf := math.Hypot(math.Max(qx, 0.0), math.Max(qy, 0.0)) + math.Min(math.Max(qx, qy), 0.0) - cornerR

	cov := 1.0 - tsclSmoothstep(-p.aaWidth, p.aaWidth, sdf)

	// Crisp dark overhang shadow below the shingle's butt edge onto the course beneath.
	sly := ly - 0.075
	sqy := math.Abs(sly-cy) - (cy - cornerR)
	shadowSDF := math.Hypot(math.Max(qx, 0.0), math.Max(sqy, 0.0)) + math.Min(math.Max(qx, sqy), 0.0) - cornerR
	shadowMask := (1.0 - tsclSmoothstep(-0.015, 0.09, shadowSDF)) * (1.0 - cov)
	if ly < 0.70 {
		shadowMask *= tsclSmoothstep(0.35, 0.75, ly)
	}

	if cov <= 1e-6 {
		return tsclSample{shadowMask: shadowMask}
	}

	ny := tsclClamp01(ly / effBotY)
	nx := tsclClamp01(math.Abs(lx) / halfW)

	// Vertical wood/slate grain streaks unique to each shingle.
	grainCoarse := tsclLocalNoise(lx*16.0+float64(cMod)*11.3, ly*2.2+float64(rMod)*5.7, p.seed+353) - 0.5
	grainFine := tsclLocalNoise(lx*38.0+float64(cMod)*17.1, ly*4.5+float64(rMod)*9.1, p.seed+389) - 0.5
	grain := 0.65*grainCoarse + 0.35*grainFine

	// Per-shingle deterministic height, value, and hue jitter.
	valJitter := (tsclHash2F(cMod, rMod, p.seed+401) - 0.5) * 2.0 * p.variation
	hueJitter := (tsclHash2F(cMod, rMod, p.seed+419) - 0.5) * 0.45 * p.variation
	tiltJitter := (tsclHash2F(cMod, rMod, p.seed+433) - 0.5) * 0.14 * (0.35 + p.variation)

	// Roof shingle lap profile: rises linearly from tucked top to thick exposed butt edge.
	edgeBevel := 1.0 - 0.22*tsclSmoothstep(0.84, 1.0, nx)
	buttLip := 1.0 - 0.16*tsclSmoothstep(0.92, 1.0, ny)
	h := (0.32 + 0.48*ny + tiltJitter + 0.07*grain) * edgeBevel * buttLip
	h = tsclClamp01(h)

	// Weathering darkens the tucked top and slightly brightens the sun-bleached lower face.
	faceMix := tsclClamp01(0.28 + 0.58*ny + 0.22*grain)
	rgb := tsclMixColor(p.colorB, p.colorA, faceMix)

	// Subtle darkened vertical edges and crisp bottom lip highlight.
	buttHighlight := tsclSmoothstep(0.88, 0.96, ny) * (1.0 - tsclSmoothstep(0.96, 1.0, ny)) * 0.10
	rgb[0] = tsclClamp01(rgb[0]*(1.0+0.36*valJitter+hueJitter)*edgeBevel + buttHighlight)
	rgb[1] = tsclClamp01(rgb[1]*(1.0+0.34*valJitter)*edgeBevel + buttHighlight)
	rgb[2] = tsclClamp01(rgb[2]*(1.0+0.36*valJitter-hueJitter)*edgeBevel + buttHighlight)

	return tsclSample{
		rgb:        rgb,
		height:     h,
		coverage:   cov,
		shadowMask: shadowMask,
	}
}

// tsclEvalArmor evaluates metallic lamellar / scale-mail armor plates
// with beveled edges, brushed steel sheen, and center rivet dots.
func tsclEvalArmor(p tsclParams, lx, ly float64, cMod, rMod int) tsclSample {
	const straightY = 0.92
	const tipY = 1.54
	const halfW = 0.485
	if ly < -0.15 || ly > tipY+0.25 || math.Abs(lx) > 0.72 {
		return tsclSample{}
	}

	curHalfW := tsclArmorHalfWidth(ly, straightY, tipY, halfW)
	dx := math.Abs(lx) - curHalfW
	dyTop := -ly
	dyBot := ly - tipY
	sdf := math.Max(dx, math.Max(dyTop, dyBot))
	if dx > 0 && dyBot > 0 {
		sdf = math.Hypot(dx, dyBot)
	}

	cov := 1.0 - tsclSmoothstep(-p.aaWidth, p.aaWidth, sdf)

	// Cast shadow below the overlapping forged armor plate.
	sly := ly - 0.075
	sHalfW := tsclArmorHalfWidth(sly, straightY, tipY, halfW) + 0.025
	shadowSDF := math.Max(math.Abs(lx)-sHalfW, math.Max(-sly, sly-tipY))
	shadowMask := (1.0 - tsclSmoothstep(-0.015, 0.11, shadowSDF)) * (1.0 - cov)
	if ly < 0.75 {
		shadowMask *= tsclSmoothstep(0.40, 0.80, ly)
	}

	if cov <= 1e-6 {
		return tsclSample{shadowMask: shadowMask}
	}

	// Distance inward from plate border for crisp forged bevel.
	edgeDist := math.Max(0.0, -sdf)
	const bevelW = 0.085
	bevelSlope := tsclSmoothstep(0.0, bevelW, edgeDist)
	bevelRim := tsclSmoothstep(0.0, bevelW*0.55, edgeDist) * (1.0 - tsclSmoothstep(bevelW*0.55, bevelW*1.15, edgeDist))

	// Raised domed rivet centered on the upper exposed face of the lamellar plate.
	const rivetX = 0.0
	const rivetY = 1.02
	const rivetR = 0.078
	rDist := math.Hypot(lx-rivetX, ly-rivetY)
	rivetMask := 1.0 - tsclSmoothstep(rivetR*0.78, rivetR*1.08, rDist)
	rivetDome := 0.0
	if rDist < rivetR {
		t := rDist / rivetR
		rivetDome = math.Sqrt(math.Max(0.0, 1.0-t*t))
	}
	rivetGroove := tsclSmoothstep(rivetR*0.85, rivetR*1.15, rDist) * (1.0 - tsclSmoothstep(rivetR*1.15, rivetR*1.55, rDist))

	// Subtle horizontal brushed-metal micro-scratches.
	brush := tsclLocalNoise(lx*6.0+float64(cMod)*7.3, ly*32.0+float64(rMod)*13.7, p.seed+503) - 0.5
	patina := (tsclHash2F(cMod, rMod, p.seed+521) - 0.5) * 2.0 * p.variation

	ny := tsclClamp01(ly / tipY)
	plateCrown := 0.58 + 0.14*(1.0-math.Min(1.0, (lx/halfW)*(lx/halfW))) + 0.08*ny
	h := (0.22 + (plateCrown-0.22)*bevelSlope) - 0.09*rivetGroove + 0.025*brush
	h = tsclLerp(h, 0.96*rivetDome+0.04, rivetMask)
	h = tsclClamp01(h + 0.04*patina)

	// Metallic anisotropic shading across the plate face + bright bevel catch-light.
	aniso := 0.5 + 0.5*math.Sin((lx*2.4+ny*1.2)*math.Pi)
	baseMix := tsclClamp01(0.32 + 0.42*bevelSlope + 0.16*aniso + 0.10*brush)
	rgb := tsclMixColor(p.colorB, p.colorA, baseMix)

	// Bevel highlight and slight directional top-left metallic sheen.
	bevelSpec := bevelRim * 0.28
	rivetGrooveDark := 1.0 - 0.40*rivetGroove
	rgb[0] = tsclClamp01(rgb[0]*(1.0+0.26*patina)*rivetGrooveDark + bevelSpec)
	rgb[1] = tsclClamp01(rgb[1]*(1.0+0.26*patina)*rivetGrooveDark + bevelSpec)
	rgb[2] = tsclClamp01(rgb[2]*(1.0+0.26*patina)*rivetGrooveDark + bevelSpec*1.04)

	// Composite metallic rivet dome with crisp specular glint.
	if rivetMask > 0 {
		rivetSpec := math.Pow(rivetDome, 3.0) * 0.35
		rCol := [3]float64{
			tsclClamp01(tsclLerp(p.colorB[0], p.colorA[0], 0.35+0.65*rivetDome) + rivetSpec),
			tsclClamp01(tsclLerp(p.colorB[1], p.colorA[1], 0.35+0.65*rivetDome) + rivetSpec),
			tsclClamp01(tsclLerp(p.colorB[2], p.colorA[2], 0.35+0.65*rivetDome) + rivetSpec),
		}
		rgb[0] = tsclLerp(rgb[0], rCol[0], rivetMask)
		rgb[1] = tsclLerp(rgb[1], rCol[1], rivetMask)
		rgb[2] = tsclLerp(rgb[2], rCol[2], rivetMask)
	}

	return tsclSample{
		rgb:        rgb,
		height:     h,
		coverage:   cov,
		shadowMask: shadowMask,
	}
}

func tsclArmorHalfWidth(ly, straightY, tipY, halfW float64) float64 {
	if ly <= straightY {
		return halfW
	}
	if ly >= tipY {
		return 0.0
	}
	t := (ly - straightY) / (tipY - straightY)
	// Shield-shaped curved bevel taper to a forged rounded point.
	return halfW * math.Sqrt(math.Max(0.0, 1.0-t*t))
}

// tsclLocalNoise evaluates smooth 2D value noise in [0, 1] for scale-local surface detail.
func tsclLocalNoise(x, y float64, seed int64) float64 {
	ix0 := int(math.Floor(x))
	iy0 := int(math.Floor(y))
	tx := x - float64(ix0)
	ty := y - float64(iy0)

	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	v00 := tsclHash2F(ix0, iy0, seed)
	v10 := tsclHash2F(ix0+1, iy0, seed)
	v01 := tsclHash2F(ix0, iy0+1, seed)
	v11 := tsclHash2F(ix0+1, iy0+1, seed)

	nx0 := tsclLerp(v00, v10, sx)
	nx1 := tsclLerp(v01, v11, sx)
	return tsclLerp(nx0, nx1, sy)
}

func tsclHash2F(x, y int, seed int64) float64 {
	h := uint64(0x6a09e667f3bcc909) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tsclSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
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

func tsclParseHexRGB(s string) ([3]float64, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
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

func tsclMixColor(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		tsclLerp(a[0], b[0], t),
		tsclLerp(a[1], b[1], t),
		tsclLerp(a[2], b[2], t),
	}
}

func tsclSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tsclClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tsclMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tsclClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tsclLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tsclQuantizeU8(v float64) uint8 {
	c := tsclClamp01(v)
	return uint8(math.Round(c * 255.0))
}

func tsclRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
