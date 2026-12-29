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

// TexRoofingStyle names a procedural seamless roofing material geometry style.
type TexRoofingStyle string

const (
	TexRoofingTerracotta TexRoofingStyle = "terracotta"
	TexRoofingSlate      TexRoofingStyle = "slate"
	TexRoofingScallop    TexRoofingStyle = "scallop"
	TexRoofingShake      TexRoofingStyle = "shake"
	TexRoofingThatch     TexRoofingStyle = "thatch"
)

// TexRoofingMode names the primary output channel for texroofing.
type TexRoofingMode string

const (
	TexRoofingAlbedo    TexRoofingMode = "albedo"
	TexRoofingHeight    TexRoofingMode = "height"
	TexRoofingRoughness TexRoofingMode = "roughness"
	TexRoofingMask      TexRoofingMode = "mask"
)

const (
	DefaultTexRoofingWidth     = 512
	DefaultTexRoofingHeight    = 512
	MinTexRoofingDim           = 1
	MaxTexRoofingDim           = 4096
	DefaultTexRoofingStyle     = TexRoofingTerracotta
	DefaultTexRoofingMode      = TexRoofingAlbedo
	DefaultTexRoofingRows      = 8
	MinTexRoofingRows          = 1
	MaxTexRoofingRows          = 64
	DefaultTexRoofingCols      = 8
	MinTexRoofingCols          = 1
	MaxTexRoofingCols          = 64
	DefaultTexRoofingMoss      = 0.1
	MinTexRoofingMoss          = 0.0
	MaxTexRoofingMoss          = 1.0
	DefaultTexRoofingWear      = 0.2
	MinTexRoofingWear          = 0.0
	MaxTexRoofingWear          = 1.0
	DefaultTexRoofingMossColor = "#4A6132"
	DefaultTexRoofingSeed      = int64(1)
)

// ListTexRoofingStyles returns all supported roofing styles in canonical order.
func ListTexRoofingStyles() []string {
	return []string{
		string(TexRoofingTerracotta),
		string(TexRoofingSlate),
		string(TexRoofingScallop),
		string(TexRoofingShake),
		string(TexRoofingThatch),
	}
}

// ParseTexRoofingStyle validates and normalizes a roofing style name.
func ParseTexRoofingStyle(raw string) (TexRoofingStyle, error) {
	s := TexRoofingStyle(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case TexRoofingTerracotta, TexRoofingSlate, TexRoofingScallop, TexRoofingShake, TexRoofingThatch:
		return s, nil
	default:
		return "", fmt.Errorf("unknown gen tex roofing style %q (want %s)", raw, strings.Join(ListTexRoofingStyles(), ", "))
	}
}

// ListTexRoofingModes returns all supported output modes in canonical order.
func ListTexRoofingModes() []string {
	return []string{
		string(TexRoofingAlbedo),
		string(TexRoofingHeight),
		string(TexRoofingRoughness),
		string(TexRoofingMask),
	}
}

// ParseTexRoofingMode validates and normalizes an output channel mode name.
func ParseTexRoofingMode(raw string) (TexRoofingMode, error) {
	m := TexRoofingMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexRoofingAlbedo, TexRoofingHeight, TexRoofingRoughness, TexRoofingMask:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex roofing mode %q (want %s)", raw, strings.Join(ListTexRoofingModes(), ", "))
	}
}

// TexRoofingOptions configures GenerateTexRoofing and GenerateTexRoofingFiles.
type TexRoofingOptions struct {
	Width     int
	Height    int
	Style     TexRoofingStyle
	Mode      TexRoofingMode
	Rows      int
	Cols      int
	Moss      float64
	Wear      float64
	Color1    string
	Color2    string
	MossColor string
	Seed      int64
}

// DefaultTexRoofingOptions returns TexRoofingOptions populated with defaults.
func DefaultTexRoofingOptions() TexRoofingOptions {
	return TexRoofingOptions{
		Width:     DefaultTexRoofingWidth,
		Height:    DefaultTexRoofingHeight,
		Style:     DefaultTexRoofingStyle,
		Mode:      DefaultTexRoofingMode,
		Rows:      DefaultTexRoofingRows,
		Cols:      DefaultTexRoofingCols,
		Moss:      DefaultTexRoofingMoss,
		Wear:      DefaultTexRoofingWear,
		MossColor: DefaultTexRoofingMossColor,
		Seed:      DefaultTexRoofingSeed,
	}
}

// TexRoofingOutputs specifies PNG output file paths for GenerateTexRoofingFiles.
type TexRoofingOutputs struct {
	Primary   string
	Height    string
	Roughness string
	Mask      string
}

// TexRoofingMapSet holds the synthesized PBR texture set in memory.
type TexRoofingMapSet struct {
	Primary   *image.NRGBA
	Albedo    *image.NRGBA
	Height    *image.NRGBA
	Roughness *image.NRGBA
	Mask      *image.NRGBA
}

// TexRoofingReport summarizes a generated seamless procedural roofing texture set.
type TexRoofingReport struct {
	Output           string  `json:"output,omitempty"`
	HeightOutput     string  `json:"heightOutput,omitempty"`
	RoughnessOutput  string  `json:"roughnessOutput,omitempty"`
	MaskOutput       string  `json:"maskOutput,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Style            string  `json:"style"`
	Mode             string  `json:"mode"`
	Rows             int     `json:"rows"`
	Cols             int     `json:"cols"`
	Moss             float64 `json:"moss"`
	Wear             float64 `json:"wear"`
	Color1           string  `json:"color1"`
	Color2           string  `json:"color2"`
	MossColor        string  `json:"mossColor"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanHeight       float64 `json:"meanHeight"`
	MeanRoughness    float64 `json:"meanRoughness"`
	TileCoverage     float64 `json:"tileCoverage"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type trfgParams struct {
	width     int
	height    int
	style     TexRoofingStyle
	mode      TexRoofingMode
	rows      int
	cols      int
	moss      float64
	wear      float64
	color1    [3]float64
	color2    [3]float64
	mossColor [3]float64
	color1Hex string
	color2Hex string
	mossHex   string
	seed      uint64
	rawSeed   int64
}

type trfgSample struct {
	height    float64
	mask      float64
	ao        float64
	colorMix  float64
	grain     float64
	baseRough float64
	mossBias  float64
}

// GenerateTexRoofing synthesizes the primary roofing texture selected by opts.Mode.
func GenerateTexRoofing(opts TexRoofingOptions) (*image.NRGBA, TexRoofingReport, error) {
	set, report, err := GenerateTexRoofingSet(opts)
	if err != nil {
		return nil, TexRoofingReport{}, err
	}
	return set.Primary, report, nil
}

// GenerateTexRoofingSet synthesizes all four strictly 2D-periodic roofing PBR maps
// (albedo, height, roughness, mask) in a single deterministic pass.
func GenerateTexRoofingSet(opts TexRoofingOptions) (TexRoofingMapSet, TexRoofingReport, error) {
	p, err := trfgResolveParams(opts)
	if err != nil {
		return TexRoofingMapSet{}, TexRoofingReport{}, err
	}

	rect := image.Rect(0, 0, p.width, p.height)
	albedoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	maskImg := image.NewNRGBA(rect)

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	var lumaSum, heightSum, roughSum, maskSum float64

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * albedoImg.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := trfgEvalStyle(p, u, v)

			// Apply moss/lichen weathering along overlaps and recessed crevices.
			mossFactor := 0.0
			if p.moss > 0 {
				mNoise := trfgPeriodicFBM(u, v, max(4, p.cols*2), max(4, p.rows*2), 3, p.seed^0x51A7BEEF)
				fineNoise := trfgPeriodicValueNoise(u, v, max(8, p.cols*6), max(8, p.rows*6), p.seed^0x7711CC33)
				mossField := 0.65*mNoise + 0.35*fineNoise
				// Concentrate moss in overlaps/crevices while allowing creep at higher moss values.
				threshold := 1.0 - p.moss*(0.45+0.85*s.mossBias)
				mossFactor = trfgSmoothstep(threshold-0.14, threshold+0.14, mossField)
				mossFactor *= trfgClamp01(0.25 + 0.95*s.mossBias)
			}

			// Height with subtle moss bump and wear micro-chipping.
			hVal := trfgClamp01(s.height + mossFactor*0.045)

			// Roughness: tile face vs recessed seam/crevice, wear, and matte moss.
			crevice := 1.0 - s.mask
			rVal := s.baseRough + 0.28*crevice + 0.16*p.wear*math.Abs(s.grain)
			rVal = trfgLerp(rVal, 0.93, mossFactor)
			rVal = trfgClamp01(rVal)

			// Albedo: blend between color1 and color2, modulate by grain, wear, AO, and moss.
			baseR := trfgLerp(p.color1[0], p.color2[0], s.colorMix)
			baseG := trfgLerp(p.color1[1], p.color2[1], s.colorMix)
			baseB := trfgLerp(p.color1[2], p.color2[2], s.colorMix)

			grainAmp := 0.06 + 0.12*p.wear
			grainScale := 1.0 + s.grain*grainAmp
			// Darken seams and overlap shadows via AO.
			shade := trfgClamp01(0.24+0.76*s.ao) * trfgClamp01(0.45+0.55*s.mask)
			ar := baseR * grainScale * shade
			ag := baseG * grainScale * shade
			ab := baseB * grainScale * shade

			if mossFactor > 0 {
				mossVar := 0.85 + 0.30*trfgPeriodicValueNoise(u, v, max(6, p.cols*4), max(6, p.rows*4), p.seed^0x22446688)
				mr := p.mossColor[0] * mossVar * (0.55 + 0.45*s.ao)
				mg := p.mossColor[1] * mossVar * (0.55 + 0.45*s.ao)
				mb := p.mossColor[2] * mossVar * (0.55 + 0.45*s.ao)
				ar = trfgLerp(ar, mr, mossFactor)
				ag = trfgLerp(ag, mg, mossFactor)
				ab = trfgLerp(ab, mb, mossFactor)
			}

			ar8 := trfgQuantizeU8(ar)
			ag8 := trfgQuantizeU8(ag)
			ab8 := trfgQuantizeU8(ab)
			h8 := trfgQuantizeU8(hVal)
			r8 := trfgQuantizeU8(rVal)
			m8 := trfgQuantizeU8(s.mask)

			o := rowOff + x*4
			albedoImg.Pix[o+0] = ar8
			albedoImg.Pix[o+1] = ag8
			albedoImg.Pix[o+2] = ab8
			albedoImg.Pix[o+3] = 255

			heightImg.Pix[o+0] = h8
			heightImg.Pix[o+1] = h8
			heightImg.Pix[o+2] = h8
			heightImg.Pix[o+3] = 255

			roughImg.Pix[o+0] = r8
			roughImg.Pix[o+1] = r8
			roughImg.Pix[o+2] = r8
			roughImg.Pix[o+3] = 255

			maskImg.Pix[o+0] = m8
			maskImg.Pix[o+1] = m8
			maskImg.Pix[o+2] = m8
			maskImg.Pix[o+3] = 255

			heightSum += float64(h8) / 255.0
			roughSum += float64(r8) / 255.0
			maskSum += float64(m8) / 255.0
		}
	}

	var primary *image.NRGBA
	switch p.mode {
	case TexRoofingHeight:
		primary = heightImg
	case TexRoofingRoughness:
		primary = roughImg
	case TexRoofingMask:
		primary = maskImg
	default:
		primary = albedoImg
	}

	totalPx := float64(p.width * p.height)
	for i := 0; i < len(primary.Pix); i += 4 {
		lumaSum += (0.2126*float64(primary.Pix[i]) + 0.7152*float64(primary.Pix[i+1]) + 0.0722*float64(primary.Pix[i+2])) / 255.0
	}

	hDiff, vDiff := trfgSeamMAE(primary)

	set := TexRoofingMapSet{
		Primary:   primary,
		Albedo:    albedoImg,
		Height:    heightImg,
		Roughness: roughImg,
		Mask:      maskImg,
	}
	report := TexRoofingReport{
		Width:            p.width,
		Height:           p.height,
		Style:            string(p.style),
		Mode:             string(p.mode),
		Rows:             p.rows,
		Cols:             p.cols,
		Moss:             trfgRound6(p.moss),
		Wear:             trfgRound6(p.wear),
		Color1:           p.color1Hex,
		Color2:           p.color2Hex,
		MossColor:        p.mossHex,
		Seed:             p.rawSeed,
		MeanLuminance:    trfgRound6(lumaSum / totalPx),
		MeanHeight:       trfgRound6(heightSum / totalPx),
		MeanRoughness:    trfgRound6(roughSum / totalPx),
		TileCoverage:     trfgRound6(maskSum / totalPx),
		SeamlessEdgeDiff: trfgRound6(0.5 * (hDiff + vDiff)),
	}
	return set, report, nil
}

// GenerateTexRoofingFile synthesizes a roofing texture and writes it atomically as PNG.
func GenerateTexRoofingFile(outPath string, opts TexRoofingOptions) (TexRoofingReport, error) {
	return GenerateTexRoofingFiles(TexRoofingOutputs{Primary: outPath}, opts)
}

// GenerateTexRoofingFiles synthesizes a roofing PBR texture set and writes the primary
// PNG plus any requested auxiliary height/roughness/mask PNGs.
func GenerateTexRoofingFiles(outputs TexRoofingOutputs, opts TexRoofingOptions) (TexRoofingReport, error) {
	if strings.TrimSpace(outputs.Primary) == "" {
		return TexRoofingReport{}, fmt.Errorf("media: output path is required")
	}
	set, report, err := GenerateTexRoofingSet(opts)
	if err != nil {
		return TexRoofingReport{}, err
	}

	if err := trfgWritePNGFile(outputs.Primary, set.Primary); err != nil {
		return TexRoofingReport{}, err
	}
	report.Output = outputs.Primary

	if strings.TrimSpace(outputs.Height) != "" {
		if err := trfgWritePNGFile(outputs.Height, set.Height); err != nil {
			return TexRoofingReport{}, err
		}
		report.HeightOutput = outputs.Height
	}
	if strings.TrimSpace(outputs.Roughness) != "" {
		if err := trfgWritePNGFile(outputs.Roughness, set.Roughness); err != nil {
			return TexRoofingReport{}, err
		}
		report.RoughnessOutput = outputs.Roughness
	}
	if strings.TrimSpace(outputs.Mask) != "" {
		if err := trfgWritePNGFile(outputs.Mask, set.Mask); err != nil {
			return TexRoofingReport{}, err
		}
		report.MaskOutput = outputs.Mask
	}

	return report, nil
}

func trfgWritePNGFile(path string, img *image.NRGBA) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(path, img)
}

func trfgDefaultStyleColors(style TexRoofingStyle) (string, string) {
	switch style {
	case TexRoofingSlate:
		return "#505A66", "#353C45"
	case TexRoofingScallop:
		return "#944E3D", "#663428"
	case TexRoofingShake:
		return "#845839", "#593A24"
	case TexRoofingThatch:
		return "#B8985B", "#806636"
	default:
		return "#BC5535", "#8B3922"
	}
}

func trfgResolveParams(opts TexRoofingOptions) (trfgParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexRoofingWidth
	}
	if w < MinTexRoofingDim || w > MaxTexRoofingDim {
		return trfgParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexRoofingDim, MaxTexRoofingDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexRoofingHeight
	}
	if h < MinTexRoofingDim || h > MaxTexRoofingDim {
		return trfgParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexRoofingDim, MaxTexRoofingDim, h)
	}

	style := opts.Style
	if strings.TrimSpace(string(style)) == "" {
		style = DefaultTexRoofingStyle
	} else {
		var err error
		style, err = ParseTexRoofingStyle(string(style))
		if err != nil {
			return trfgParams{}, fmt.Errorf("media: %w", err)
		}
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexRoofingMode
	} else {
		var err error
		mode, err = ParseTexRoofingMode(string(mode))
		if err != nil {
			return trfgParams{}, fmt.Errorf("media: %w", err)
		}
	}

	rows := opts.Rows
	if rows == 0 {
		rows = DefaultTexRoofingRows
	}
	if rows < MinTexRoofingRows || rows > MaxTexRoofingRows {
		return trfgParams{}, fmt.Errorf("media: rows must be between %d and %d, got %d", MinTexRoofingRows, MaxTexRoofingRows, rows)
	}

	cols := opts.Cols
	if cols == 0 {
		cols = DefaultTexRoofingCols
	}
	if cols < MinTexRoofingCols || cols > MaxTexRoofingCols {
		return trfgParams{}, fmt.Errorf("media: cols must be between %d and %d, got %d", MinTexRoofingCols, MaxTexRoofingCols, cols)
	}

	if math.IsNaN(opts.Moss) || math.IsInf(opts.Moss, 0) || opts.Moss < MinTexRoofingMoss || opts.Moss > MaxTexRoofingMoss {
		return trfgParams{}, fmt.Errorf("media: moss must be between %g and %g, got %v", MinTexRoofingMoss, MaxTexRoofingMoss, opts.Moss)
	}
	if math.IsNaN(opts.Wear) || math.IsInf(opts.Wear, 0) || opts.Wear < MinTexRoofingWear || opts.Wear > MaxTexRoofingWear {
		return trfgParams{}, fmt.Errorf("media: wear must be between %g and %g, got %v", MinTexRoofingWear, MaxTexRoofingWear, opts.Wear)
	}

	defC1, defC2 := trfgDefaultStyleColors(style)
	c1Raw := strings.TrimSpace(opts.Color1)
	if c1Raw == "" {
		c1Raw = defC1
	}
	c1, c1Hex, err := trfgParseHexColor(c1Raw)
	if err != nil {
		return trfgParams{}, diag.Usagef("-color1: %v", err)
	}

	c2Raw := strings.TrimSpace(opts.Color2)
	if c2Raw == "" {
		c2Raw = defC2
	}
	c2, c2Hex, err := trfgParseHexColor(c2Raw)
	if err != nil {
		return trfgParams{}, diag.Usagef("-color2: %v", err)
	}

	mossRaw := strings.TrimSpace(opts.MossColor)
	if mossRaw == "" {
		mossRaw = DefaultTexRoofingMossColor
	}
	mc, mcHex, err := trfgParseHexColor(mossRaw)
	if err != nil {
		return trfgParams{}, diag.Usagef("-moss-color: %v", err)
	}

	return trfgParams{
		width:     w,
		height:    h,
		style:     style,
		mode:      mode,
		rows:      rows,
		cols:      cols,
		moss:      opts.Moss,
		wear:      opts.Wear,
		color1:    c1,
		color2:    c2,
		mossColor: mc,
		color1Hex: c1Hex,
		color2Hex: c2Hex,
		mossHex:   mcHex,
		seed:      trfgSplitMix64(uint64(opts.Seed) ^ 0x9E3779B97F4A7C15),
		rawSeed:   opts.Seed,
	}, nil
}

func trfgEvalStyle(p trfgParams, u, v float64) trfgSample {
	switch p.style {
	case TexRoofingSlate:
		return trfgEvalSlate(p, u, v)
	case TexRoofingScallop:
		return trfgEvalScallop(p, u, v)
	case TexRoofingShake:
		return trfgEvalShake(p, u, v)
	case TexRoofingThatch:
		return trfgEvalThatch(p, u, v)
	default:
		return trfgEvalTerracotta(p, u, v)
	}
}

// trfgEvalTerracotta models curved Mediterranean/RPG barrel clay tiles with
// sinusoidal arched ridges and overlapping horizontal step-down laps.
func trfgEvalTerracotta(p trfgParams, u, v float64) trfgSample {
	gx := u * float64(p.cols)
	gy := v * float64(p.rows)

	col := trfgModInt(int(math.Floor(gx)), p.cols)
	row := trfgModInt(int(math.Floor(gy)), p.rows)
	lx := gx - math.Floor(gx)
	ly := gy - math.Floor(gy)

	tileRand := trfgTileHash(col, row, 1, p.seed)
	tileTilt := (trfgTileHash(col, row, 2, p.seed) - 0.5) * 0.08 * (0.4 + p.wear)
	tileLipJitter := (trfgTileHash(col, row, 3, p.seed) - 0.5) * 0.03 * p.wear

	// Subtle horizontal lip edge chip/undulation along bottom overlap.
	lipNoise := (trfgPeriodicValueNoise(u, v, p.cols*6, p.rows*2, p.seed^0x1357) - 0.5) * 0.035 * p.wear
	lyEff := trfgClamp01(ly + tileLipJitter + lipNoise)

	// Sinusoidal barrel arch across X, peaking at center lx=0.5, dipping into troughs at lx=0,1.
	arch := 0.5 + 0.5*math.Cos(2.0*math.Pi*(lx-0.5))
	archShaped := math.Pow(trfgClamp01(arch), 0.72)

	// Overlapping step-down slope along Y: lower at top tuck (ly=0), raised at bottom lip (ly=1).
	lapSlope := 0.35 + 0.65*lyEff
	// Small rounded lip thickness near ly=1.
	lipRound := trfgSmoothstep(1.0, 0.92, ly)

	// Seam troughs between barrels and sharp overlap crease at ly near 0.
	sideTrough := trfgSmoothstep(0.03, 0.13, lx) * trfgSmoothstep(0.03, 0.13, 1.0-lx)
	topOverlap := trfgSmoothstep(0.02, 0.10, ly)
	mask := trfgClamp01(sideTrough * topOverlap)

	// AO shadow under the overhanging tile lip above (ly near 0) and in barrel valleys.
	underLipAO := trfgSmoothstep(0.0, 0.24, ly)
	valleyAO := 0.55 + 0.45*archShaped
	ao := trfgClamp01((0.30 + 0.70*underLipAO) * valleyAO)

	// Clay surface micro-grain.
	clayFBM := trfgPeriodicFBM(u, v, max(4, p.cols*3), max(4, p.rows*3), 3, p.seed^0xA1B2C3)
	grain := (clayFBM - 0.5) * 2.0

	// Height combines barrel arch, overlapping lap slope, and lip bevel.
	height := (0.18+0.50*archShaped+0.24*lapSlope)*(0.85+0.15*lipRound) + tileTilt + grain*0.025*p.wear
	height = trfgClamp01(height)

	// Moss collects in barrel troughs and right under horizontal overlap lips.
	mossBias := trfgClamp01(0.65*(1.0-archShaped) + 0.75*(1.0-underLipAO))

	// Per-tile terracotta kiln variation.
	colorMix := trfgClamp01(tileRand*0.75 + clayFBM*0.25)

	return trfgSample{
		height:    height,
		mask:      mask,
		ao:        ao,
		colorMix:  colorMix,
		grain:     grain,
		baseRough: 0.46 + 0.10*(1.0-tileRand),
		mossBias:  mossBias,
	}
}

// trfgEvalSlate models staggered rectangular chiseled stone slate shingles
// with diagonal cleavage grain and shadow underlaps.
func trfgEvalSlate(p trfgParams, u, v float64) trfgSample {
	gy := v * float64(p.rows)
	row := trfgModInt(int(math.Floor(gy)), p.rows)
	ly := gy - math.Floor(gy)

	// Stagger alternate rows by half a shingle width.
	stagger := 0.0
	if row%2 == 1 {
		stagger = 0.5
	}
	gx := u*float64(p.cols) + stagger
	col := trfgModInt(int(math.Floor(gx)), p.cols)
	lx := gx - math.Floor(gx)

	tileRand := trfgTileHash(col, row, 11, p.seed)
	tileHeightOff := (trfgTileHash(col, row, 12, p.seed) - 0.5) * 0.12
	chiselSeed := trfgTileHash(col, row, 13, p.seed)

	// Chiseled edge perturbation along vertical joints and bottom edge.
	edgeNoise := (trfgPeriodicValueNoise(u, v, max(4, p.cols*5), max(4, p.rows*5), p.seed^0x4488) - 0.5) * 0.05 * (0.3 + p.wear)
	jointW := 0.028 + 0.014*p.wear
	sideDist := math.Min(lx, 1.0-lx) + edgeNoise
	sideMask := trfgSmoothstep(jointW*0.5, jointW*1.6, sideDist)

	// Bottom edge bevel and top overlap shadow.
	lipW := 0.04 + 0.015*p.wear
	topMask := trfgSmoothstep(lipW*0.4, lipW*1.8, ly+edgeNoise*0.5)
	bottomBevel := trfgSmoothstep(0.0, 0.06, 1.0-ly+edgeNoise*0.5)
	mask := trfgClamp01(sideMask * topMask)

	// Diagonal stone cleavage striations (periodic in UV space using integer frequency).
	diagU := u*float64(p.cols*2) + v*float64(p.rows)
	cleave := trfgPeriodicFBM(diagU-math.Floor(diagU), v, max(4, p.cols*2), max(4, p.rows*4), 3, p.seed^0x55AA11)
	fineGrain := trfgPeriodicValueNoise(u, v, max(8, p.cols*8), max(8, p.rows*8), p.seed^0x993377)
	grain := ((0.65*cleave + 0.35*fineGrain) - 0.5) * 2.0

	// Overlapping ramped height + stepped cleavage planes.
	cleaveStep := math.Floor(cleave*4.0) / 4.0
	height := (0.25 + 0.52*ly + 0.09*cleaveStep + tileHeightOff) * (0.82 + 0.18*bottomBevel)
	height = trfgLerp(0.08, height, mask) + grain*0.03*p.wear
	height = trfgClamp01(height)

	// Crisp underlap shadow below the row above and slight darkening in side gaps.
	underLapAO := trfgSmoothstep(0.0, 0.18, ly)
	sideAO := trfgSmoothstep(0.0, 0.08, math.Min(lx, 1.0-lx))
	ao := trfgClamp01((0.28 + 0.72*underLapAO) * (0.60 + 0.40*sideAO))

	mossBias := trfgClamp01(0.85*(1.0-underLapAO) + 0.60*(1.0-sideMask))
	colorMix := trfgClamp01(tileRand*0.70 + chiselSeed*0.15 + cleave*0.15)

	return trfgSample{
		height:    height,
		mask:      mask,
		ao:        ao,
		colorMix:  colorMix,
		grain:     grain,
		baseRough: 0.40 + 0.14*(1.0-cleave),
		mossBias:  mossBias,
	}
}

// trfgEvalScallop models medieval fish-scale / beaver-tail rounded scalloped shingles
// by evaluating overlapping rounded-arch tails from both the current and upper rows.
func trfgEvalScallop(p trfgParams, u, v float64) trfgSample {
	gy := v * float64(p.rows)
	baseRow := int(math.Floor(gy))
	baseLy := gy - math.Floor(gy)

	// Evaluate the overlapping row above (row-1, whose rounded tail extends down by tailDrop)
	// and the current row (row). The upper row sits on top where its rounded tip covers (u,v).
	const tailDrop = 0.48

	evalShingle := func(r int, lyLocal float64) (covered bool, edgeDist float64, col int, lx float64) {
		rowWrapped := trfgModInt(r, p.rows)
		stagger := 0.0
		if rowWrapped%2 == 1 {
			stagger = 0.5
		}
		gx := u*float64(p.cols) + stagger
		c := trfgModInt(int(math.Floor(gx)), p.cols)
		xLocal := gx - math.Floor(gx)

		// Beaver-tail rounded bottom profile: straight sides for lyLocal <= 0.55,
		// semicircular arch of radius 0.5 centered at (0.5, 0.55).
		dx := xLocal - 0.5
		archY := 0.55 + math.Sqrt(math.Max(0.0, 0.25-dx*dx))*0.92
		dist := archY - lyLocal
		return dist >= 0, dist, c, xLocal
	}

	// Check upper row first (it overlaps on top of the current row).
	upperCov, upperDist, upperCol, upperLx := evalShingle(baseRow-1, baseLy+1.0)
	// Also compute current row shingle.
	_, curDist, curCol, curLx := evalShingle(baseRow, baseLy)

	var col, row int
	var lx, ly, edgeDist, castShadow float64

	if upperCov && baseLy < tailDrop {
		row = trfgModInt(baseRow-1, p.rows)
		col = upperCol
		lx = upperLx
		ly = trfgClamp01((baseLy + 1.0) / (1.0 + tailDrop))
		edgeDist = upperDist
		castShadow = 1.0
	} else {
		row = trfgModInt(baseRow, p.rows)
		col = curCol
		lx = curLx
		ly = trfgClamp01(baseLy / (1.0 + tailDrop))
		edgeDist = curDist
		// Shadow cast onto the lower shingle immediately below the upper shingle's rounded lip.
		// upperDist is negative here; -upperDist is the vertical distance below the upper lip.
		castShadow = trfgSmoothstep(0.0, 0.16, -upperDist)
	}

	tileRand := trfgTileHash(col, row, 21, p.seed)
	tileHeightOff := (trfgTileHash(col, row, 22, p.seed) - 0.5) * 0.10

	// Subtle side seam and rounded tip lip mask.
	sideDist := math.Min(lx, 1.0-lx)
	sideMask := trfgSmoothstep(0.015, 0.06, sideDist)
	tipMask := trfgSmoothstep(0.0, 0.055, edgeDist)
	mask := trfgClamp01(sideMask * tipMask * (0.25 + 0.75*castShadow))

	// Concentric contour curvature + overlapping slope.
	radial := math.Hypot(lx-0.5, math.Max(0.0, ly-0.45))
	dome := trfgClamp01(1.0 - radial*0.45)

	grainFBM := trfgPeriodicFBM(u, v, max(4, p.cols*3), max(4, p.rows*3), 3, p.seed^0x77CC55)
	grain := (grainFBM - 0.5) * 2.0

	height := (0.22 + 0.48*ly + 0.18*dome + tileHeightOff) * (0.80 + 0.20*tipMask)
	height = trfgLerp(0.10, height, sideMask) + grain*0.025*p.wear
	height = trfgClamp01(height)

	ao := trfgClamp01((0.25 + 0.75*castShadow) * (0.65 + 0.35*sideMask))
	mossBias := trfgClamp01(0.85*(1.0-castShadow) + 0.45*(1.0-sideMask))
	colorMix := trfgClamp01(tileRand*0.72 + grainFBM*0.28)

	return trfgSample{
		height:    height,
		mask:      mask,
		ao:        ao,
		colorMix:  colorMix,
		grain:     grain,
		baseRough: 0.52 + 0.10*(1.0-tileRand),
		mossBias:  mossBias,
	}
}

// trfgEvalShake models rustic split cedar wood shakes with irregular widths,
// stepped bottom edges, and strong vertical wood grain fibers.
func trfgEvalShake(p trfgParams, u, v float64) trfgSample {
	gy := v * float64(p.rows)
	row := trfgModInt(int(math.Floor(gy)), p.rows)
	ly := gy - math.Floor(gy)

	// Per-row stagger plus periodic smooth X warp to produce irregular shake widths.
	stagger := trfgTileHash(0, row, 31, p.seed) * 0.7
	warp := math.Sin(2.0*math.Pi*u*float64(max(1, p.cols/2))+trfgTileHash(1, row, 32, p.seed)*6.2831853) * 0.22
	gx := u*float64(p.cols) + stagger + warp
	col := trfgModInt(int(math.Floor(gx)), p.cols)
	lx := gx - math.Floor(gx)

	tileRand := trfgTileHash(col, row, 33, p.seed)
	tileStep := (trfgTileHash(col, row, 34, p.seed) - 0.5) * 0.14
	tileTilt := (trfgTileHash(col, row, 35, p.seed) - 0.5) * 0.10

	// Vertical wood grain fibers (high X frequency, low Y frequency).
	fiberBroad := trfgPeriodicFBM(u, v, max(6, p.cols*5), max(2, p.rows), 3, p.seed^0x336699)
	fiberFine := trfgPeriodicValueNoise(u, v, max(12, p.cols*14), max(2, p.rows*2), p.seed^0x996633)
	woodGrain := 0.6*fiberBroad + 0.4*fiberFine
	grain := (woodGrain - 0.5) * 2.0

	// Split crack grooves along the grain when wear is present.
	crack := trfgSmoothstep(0.18, 0.04, math.Abs(fiberFine-0.5)*2.0) * p.wear * 0.35

	// Side joints and stepped horizontal overlap.
	sideDist := math.Min(lx, 1.0-lx)
	sideMask := trfgSmoothstep(0.018, 0.065, sideDist)
	lyStepped := trfgClamp01(ly + tileStep*0.35)
	topMask := trfgSmoothstep(0.02, 0.09, ly)
	mask := trfgClamp01(sideMask * topMask * (1.0 - crack))

	height := 0.22 + 0.50*lyStepped + 0.12*woodGrain + tileTilt - 0.14*crack
	height = trfgLerp(0.08, height, sideMask*topMask)
	height = trfgClamp01(height)

	underLapAO := trfgSmoothstep(0.0, 0.22, ly)
	sideAO := trfgSmoothstep(0.0, 0.09, sideDist)
	ao := trfgClamp01((0.26 + 0.74*underLapAO) * (0.55 + 0.45*sideAO) * (1.0 - 0.4*crack))

	mossBias := trfgClamp01(0.80*(1.0-underLapAO) + 0.55*(1.0-sideMask) + 0.35*crack)
	colorMix := trfgClamp01(tileRand*0.60 + woodGrain*0.40)

	return trfgSample{
		height:    height,
		mask:      mask,
		ao:        ao,
		colorMix:  colorMix,
		grain:     grain,
		baseRough: 0.68 + 0.14*(1.0-woodGrain),
		mossBias:  mossBias,
	}
}

// trfgEvalThatch models layered bundled straw/reed cottage thatch with
// directional fibrous strands and horizontal tier overlaps.
func trfgEvalThatch(p trfgParams, u, v float64) trfgSample {
	// Organic wavy tier overlap line across X.
	tierWave := (trfgPeriodicFBM(u, v, max(2, p.cols), max(2, p.rows), 2, p.seed^0xCAFE01) - 0.5) * 0.28
	gy := v*float64(p.rows) + tierWave
	row := trfgModInt(int(math.Floor(gy)), p.rows)
	ly := gy - math.Floor(gy)

	gx := u * float64(p.cols)
	col := trfgModInt(int(math.Floor(gx)), p.cols)
	lx := gx - math.Floor(gx)

	bundleRand := trfgTileHash(col, row, 41, p.seed)

	// Dense directional straw/reed strands running down the roof slope.
	strandSplay := (trfgPeriodicValueNoise(u, v, max(4, p.cols*2), max(2, p.rows*2), p.seed^0xBEEF02) - 0.5) * 0.03
	uStraw := u + strandSplay
	uStraw -= math.Floor(uStraw)

	strawCoarse := trfgPeriodicFBM(uStraw, v, max(16, p.cols*10), max(2, p.rows*2), 3, p.seed^0x123456)
	strawFine := trfgPeriodicValueNoise(uStraw, v, max(32, p.cols*24), max(4, p.rows*3), p.seed^0x654321)
	straw := 0.55*strawCoarse + 0.45*strawFine

	// Subtle bundle arch across each column and pronounced step-down per reed tier.
	bundleArch := 0.5 + 0.5*math.Cos(2.0*math.Pi*(lx-0.5))
	tierRamp := 0.25 + 0.75*ly

	// Irregular fringed eaves shadow right below each tier overlap.
	fringeJitter := (strawFine - 0.5) * 0.12
	tierShadow := trfgSmoothstep(0.0, 0.26, ly+fringeJitter)
	tierMask := trfgSmoothstep(0.02, 0.14, ly+fringeJitter)

	// Individual reed ridges modulate mask & height.
	reedMask := trfgClamp01(tierMask * (0.55 + 0.45*straw))
	height := trfgClamp01(0.12 + 0.42*tierRamp + 0.14*bundleArch + 0.28*straw)

	ao := trfgClamp01((0.22 + 0.78*tierShadow) * (0.65 + 0.35*straw))
	mossBias := trfgClamp01(0.85*(1.0-tierShadow) + 0.30*(1.0-straw))
	colorMix := trfgClamp01(bundleRand*0.35 + straw*0.65)
	grain := (straw - 0.5) * 2.0

	return trfgSample{
		height:    height,
		mask:      reedMask,
		ao:        ao,
		colorMix:  colorMix,
		grain:     grain,
		baseRough: 0.80 + 0.12*(1.0-straw),
		mossBias:  mossBias,
	}
}

// --- Periodic math, noise, color, and metric helpers (all prefixed trfg) ---

func trfgPeriodicFBM(u, v float64, periodX, periodY, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	px := max(1, periodX)
	py := max(1, periodY)
	for o := range octaves {
		n := trfgPeriodicValueNoise(u, v, px, py, seed^uint64(o+1)*0x9E3779B97F4A7C15)
		sum += n * amp
		norm += amp
		amp *= 0.5
		px *= 2
		py *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func trfgPeriodicValueNoise(u, v float64, periodX, periodY int, seed uint64) float64 {
	px := max(1, periodX)
	py := max(1, periodY)
	fx := u * float64(px)
	fy := v * float64(py)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	// Quintic fade curve for C2 continuity across lattice boundaries.
	sx := tx * tx * tx * (tx*(tx*6.0-15.0) + 10.0)
	sy := ty * ty * ty * (ty*(ty*6.0-15.0) + 10.0)

	ix0 := trfgModInt(x0, px)
	ix1 := trfgModInt(x0+1, px)
	iy0 := trfgModInt(y0, py)
	iy1 := trfgModInt(y0+1, py)

	v00 := trfgLatticeHash(ix0, iy0, seed)
	v10 := trfgLatticeHash(ix1, iy0, seed)
	v01 := trfgLatticeHash(ix0, iy1, seed)
	v11 := trfgLatticeHash(ix1, iy1, seed)

	a := trfgLerp(v00, v10, sx)
	b := trfgLerp(v01, v11, sx)
	return trfgLerp(a, b, sy)
}

func trfgLatticeHash(ix, iy int, seed uint64) float64 {
	h := uint64(uint32(ix))*0x9E3779B185EBCA87 ^ uint64(uint32(iy))*0xC2B2AE3D27D4EB4F ^ seed
	h = trfgSplitMix64(h)
	return float64(h>>11) * (1.0 / (1 << 53))
}

func trfgTileHash(col, row, salt int, seed uint64) float64 {
	h := uint64(uint32(col))*0x9E3779B185EBCA87 ^
		uint64(uint32(row))*0xC2B2AE3D27D4EB4F ^
		uint64(uint32(salt))*0x165667B19E3779F9 ^
		seed
	h = trfgSplitMix64(h)
	return float64(h>>11) * (1.0 / (1 << 53))
}

func trfgSplitMix64(x uint64) uint64 {
	x += 0x9E3779B97F4A7C15
	x = (x ^ (x >> 30)) * 0xBF58476D1CE4E5B9
	x = (x ^ (x >> 27)) * 0x94D049BB133111EB
	return x ^ (x >> 31)
}

func trfgParseHexColor(raw string) ([3]float64, string, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return [3]float64{}, "", fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	val, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float64{}, "", fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	r := float64((val>>16)&0xFF) / 255.0
	g := float64((val>>8)&0xFF) / 255.0
	b := float64(val&0xFF) / 255.0
	return [3]float64{r, g, b}, "#" + strings.ToUpper(s), nil
}

func trfgSeamMAE(img *image.NRGBA) (float64, float64) {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	if w <= 1 || h <= 1 {
		return 0, 0
	}
	hSum := 0.0
	for y := range h {
		oL := y * img.Stride
		oR := y*img.Stride + (w-1)*4
		for c := range 3 {
			hSum += math.Abs(float64(img.Pix[oL+c]) - float64(img.Pix[oR+c]))
		}
	}
	vSum := 0.0
	lastRow := (h - 1) * img.Stride
	for x := range w {
		oT := x * 4
		oB := lastRow + x*4
		for c := range 3 {
			vSum += math.Abs(float64(img.Pix[oT+c]) - float64(img.Pix[oB+c]))
		}
	}
	return hSum / float64(h*3*255), vSum / float64(w*3*255)
}

func trfgModInt(a, m int) int {
	if m <= 0 {
		return 0
	}
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func trfgClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func trfgLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func trfgSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := trfgClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func trfgQuantizeU8(x float64) uint8 {
	v := math.Round(trfgClamp01(x) * 255.0)
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

func trfgRound6(x float64) float64 {
	return math.Round(x*1e6) / 1e6
}
