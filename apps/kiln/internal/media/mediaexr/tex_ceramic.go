package mediaexr

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// TexCeramicStyle names a seamless procedural glazed ceramic tile pattern.
type TexCeramicStyle string

const (
	TexCeramicSubway  TexCeramicStyle = "subway"
	TexCeramicMosaic  TexCeramicStyle = "mosaic"
	TexCeramicZellige TexCeramicStyle = "zellige"
	TexCeramicScallop TexCeramicStyle = "scallop"
	TexCeramicAzulejo TexCeramicStyle = "azulejo"
)

// TexCeramicMode names a primary PBR output channel mode.
type TexCeramicMode string

const (
	TexCeramicAlbedo    TexCeramicMode = "albedo"
	TexCeramicHeight    TexCeramicMode = "height"
	TexCeramicRoughness TexCeramicMode = "roughness"
	TexCeramicMask      TexCeramicMode = "mask"
)

const (
	DefaultTexCeramicWidth      = 512
	DefaultTexCeramicHeight     = 512
	MinTexCeramicDim            = 1
	MaxTexCeramicDim            = 4096
	DefaultTexCeramicStyle      = TexCeramicSubway
	DefaultTexCeramicMode       = TexCeramicAlbedo
	DefaultTexCeramicRows       = 8
	MinTexCeramicRows           = 1
	MaxTexCeramicRows           = 128
	DefaultTexCeramicCols       = 4
	MinTexCeramicCols           = 1
	MaxTexCeramicCols           = 128
	DefaultTexCeramicGrout      = 0.035
	MinTexCeramicGrout          = 0.01
	MaxTexCeramicGrout          = 0.15
	DefaultTexCeramicWear       = 0.1
	MinTexCeramicWear           = 0.0
	MaxTexCeramicWear           = 1.0
	DefaultTexCeramicColor1     = "#edf2f4"
	DefaultTexCeramicColor2     = "#2e6f8e"
	DefaultTexCeramicGroutColor = "#c8c4bc"
	DefaultTexCeramicSeed       = int64(1)
)

// ListTexCeramicStyles returns all supported ceramic tile styles in canonical order.
func ListTexCeramicStyles() []string {
	return []string{
		string(TexCeramicSubway),
		string(TexCeramicMosaic),
		string(TexCeramicZellige),
		string(TexCeramicScallop),
		string(TexCeramicAzulejo),
	}
}

// ParseTexCeramicStyle validates and normalizes a ceramic tile style name.
func ParseTexCeramicStyle(raw string) (TexCeramicStyle, error) {
	s := TexCeramicStyle(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case TexCeramicSubway, TexCeramicMosaic, TexCeramicZellige, TexCeramicScallop, TexCeramicAzulejo:
		return s, nil
	default:
		return "", fmt.Errorf("unknown gen tex ceramic style %q (want %s)", raw, strings.Join(ListTexCeramicStyles(), ", "))
	}
}

// ListTexCeramicModes returns all supported PBR output modes in canonical order.
func ListTexCeramicModes() []string {
	return []string{
		string(TexCeramicAlbedo),
		string(TexCeramicHeight),
		string(TexCeramicRoughness),
		string(TexCeramicMask),
	}
}

// ParseTexCeramicMode validates and normalizes a PBR output mode name.
func ParseTexCeramicMode(raw string) (TexCeramicMode, error) {
	m := TexCeramicMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexCeramicAlbedo, TexCeramicHeight, TexCeramicRoughness, TexCeramicMask:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex ceramic mode %q (want %s)", raw, strings.Join(ListTexCeramicModes(), ", "))
	}
}

// TexCeramicOptions configures GenerateTexCeramic, GenerateTexCeramicSet, and GenerateTexCeramicFiles.
type TexCeramicOptions struct {
	Width        int
	Height       int
	Style        TexCeramicStyle
	Mode         TexCeramicMode
	Rows         int
	Cols         int
	Grout        float64
	Wear         float64
	Color1       string
	Color2       string
	GroutColor   string
	Seed         int64
	OutHeight    string
	OutRoughness string
	OutMask      string
}

// DefaultTexCeramicOptions returns TexCeramicOptions populated with defaults.
func DefaultTexCeramicOptions() TexCeramicOptions {
	return TexCeramicOptions{
		Width:      DefaultTexCeramicWidth,
		Height:     DefaultTexCeramicHeight,
		Style:      DefaultTexCeramicStyle,
		Mode:       DefaultTexCeramicMode,
		Rows:       DefaultTexCeramicRows,
		Cols:       DefaultTexCeramicCols,
		Grout:      DefaultTexCeramicGrout,
		Wear:       DefaultTexCeramicWear,
		Color1:     DefaultTexCeramicColor1,
		Color2:     DefaultTexCeramicColor2,
		GroutColor: DefaultTexCeramicGroutColor,
		Seed:       DefaultTexCeramicSeed,
	}
}

// TexCeramicMaps holds the synthesized PBR map images for a ceramic tile texture.
type TexCeramicMaps struct {
	Primary   *image.NRGBA
	Albedo    *image.NRGBA
	Height    *image.NRGBA
	Roughness *image.NRGBA
	Mask      *image.NRGBA
}

// TexCeramicReport summarizes a generated procedural ceramic tile texture.
type TexCeramicReport struct {
	Output        string  `json:"output,omitempty"`
	OutHeight     string  `json:"outHeight,omitempty"`
	OutRoughness  string  `json:"outRoughness,omitempty"`
	OutMask       string  `json:"outMask,omitempty"`
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	Style         string  `json:"style"`
	Mode          string  `json:"mode"`
	Rows          int     `json:"rows"`
	Cols          int     `json:"cols"`
	Grout         float64 `json:"grout"`
	Wear          float64 `json:"wear"`
	Seed          int64   `json:"seed"`
	GroutFraction float64 `json:"groutFraction"`
	MeanLuma      float64 `json:"meanLuma"`
	HorizSeamMAE  float64 `json:"horizSeamMAE"`
	VertSeamMAE   float64 `json:"vertSeamMAE"`
	SeamMAE       float64 `json:"seamMAE"`
}

type tcrmParams struct {
	width      int
	height     int
	style      TexCeramicStyle
	mode       TexCeramicMode
	rows       int
	cols       int
	grout      float64
	wear       float64
	color1     [3]float64
	color2     [3]float64
	groutColor [3]float64
	seed       int64
}

type tcrmCell struct {
	idA        int
	idB        int
	localU     float64 // [0, 1) within tile
	localV     float64 // [0, 1) within tile
	edgeDist   float64 // distance inside tile from nearest grout seam
	groutHalf  float64 // half-width of grout seam in edgeDist units
	crown      float64 // [0, 1] smooth domed crown height profile
	bevelPool  float64 // [0, 1] glaze pooling accent near bevel/edges
	motifPaint float64 // [0, 1] decorative painted glaze mask (used by azulejo/scallop)
}

type tcrmSample struct {
	albedo    [3]float64
	height    float64
	roughness float64
	mask      float64
}

// GenerateTexCeramic synthesizes a strictly 2D-periodic procedural glazed ceramic tile texture
// for the configured style and primary mode.
func GenerateTexCeramic(opts TexCeramicOptions) (*image.NRGBA, TexCeramicReport, error) {
	maps, report, err := tcrmGenerateMaps(opts, false, false, false)
	if err != nil {
		return nil, TexCeramicReport{}, err
	}
	return maps.Primary, report, nil
}

// GenerateTexCeramicSet synthesizes all four PBR channels (albedo, height, roughness, mask)
// in a single deterministic pass.
func GenerateTexCeramicSet(opts TexCeramicOptions) (TexCeramicMaps, TexCeramicReport, error) {
	return tcrmGenerateMaps(opts, true, true, true)
}

// GenerateTexCeramicFiles synthesizes the primary mode texture to outPath and optionally
// writes companion height, roughness, and mask PNGs when configured in opts.
func GenerateTexCeramicFiles(outPath string, opts TexCeramicOptions) (TexCeramicReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexCeramicReport{}, fmt.Errorf("media: output path is required")
	}
	wantHeight := strings.TrimSpace(opts.OutHeight) != ""
	wantRough := strings.TrimSpace(opts.OutRoughness) != ""
	wantMask := strings.TrimSpace(opts.OutMask) != ""

	maps, report, err := tcrmGenerateMaps(opts, wantHeight, wantRough, wantMask)
	if err != nil {
		return TexCeramicReport{}, err
	}

	if err := tcrmWriteFile(outPath, maps.Primary); err != nil {
		return TexCeramicReport{}, err
	}
	report.Output = outPath

	if wantHeight {
		if err := tcrmWriteFile(opts.OutHeight, maps.Height); err != nil {
			return TexCeramicReport{}, err
		}
		report.OutHeight = opts.OutHeight
	}
	if wantRough {
		if err := tcrmWriteFile(opts.OutRoughness, maps.Roughness); err != nil {
			return TexCeramicReport{}, err
		}
		report.OutRoughness = opts.OutRoughness
	}
	if wantMask {
		if err := tcrmWriteFile(opts.OutMask, maps.Mask); err != nil {
			return TexCeramicReport{}, err
		}
		report.OutMask = opts.OutMask
	}
	return report, nil
}

func tcrmWriteFile(outPath string, img *image.NRGBA) error {
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return WritePNG(outPath, img)
}

func tcrmValidateParams(opts TexCeramicOptions) (tcrmParams, error) {
	style := opts.Style
	if strings.TrimSpace(string(style)) == "" {
		style = DefaultTexCeramicStyle
	}
	style, err := ParseTexCeramicStyle(string(style))
	if err != nil {
		return tcrmParams{}, fmt.Errorf("media: %w", err)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexCeramicMode
	}
	mode, err = ParseTexCeramicMode(string(mode))
	if err != nil {
		return tcrmParams{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w < MinTexCeramicDim || w > MaxTexCeramicDim {
		return tcrmParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexCeramicDim, MaxTexCeramicDim, w)
	}
	h := opts.Height
	if h < MinTexCeramicDim || h > MaxTexCeramicDim {
		return tcrmParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexCeramicDim, MaxTexCeramicDim, h)
	}

	rows := opts.Rows
	if rows == 0 {
		rows = DefaultTexCeramicRows
	}
	if rows < MinTexCeramicRows || rows > MaxTexCeramicRows {
		return tcrmParams{}, fmt.Errorf("media: rows must be between %d and %d, got %d", MinTexCeramicRows, MaxTexCeramicRows, rows)
	}

	cols := opts.Cols
	if cols == 0 {
		cols = DefaultTexCeramicCols
	}
	if cols < MinTexCeramicCols || cols > MaxTexCeramicCols {
		return tcrmParams{}, fmt.Errorf("media: cols must be between %d and %d, got %d", MinTexCeramicCols, MaxTexCeramicCols, cols)
	}

	grout := opts.Grout
	if math.IsNaN(grout) || math.IsInf(grout, 0) || grout < MinTexCeramicGrout || grout > MaxTexCeramicGrout {
		return tcrmParams{}, fmt.Errorf("media: grout must be between %g and %g, got %v", MinTexCeramicGrout, MaxTexCeramicGrout, grout)
	}

	wear := opts.Wear
	if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < MinTexCeramicWear || wear > MaxTexCeramicWear {
		return tcrmParams{}, fmt.Errorf("media: wear must be between %g and %g, got %v", MinTexCeramicWear, MaxTexCeramicWear, wear)
	}

	col1Str := strings.TrimSpace(opts.Color1)
	if col1Str == "" {
		col1Str = DefaultTexCeramicColor1
	}
	col1, err := tcrmParseHexRGB(col1Str)
	if err != nil {
		return tcrmParams{}, diag.Usagef("-color1: %v", err)
	}

	col2Str := strings.TrimSpace(opts.Color2)
	if col2Str == "" {
		col2Str = DefaultTexCeramicColor2
	}
	col2, err := tcrmParseHexRGB(col2Str)
	if err != nil {
		return tcrmParams{}, diag.Usagef("-color2: %v", err)
	}

	groutStr := strings.TrimSpace(opts.GroutColor)
	if groutStr == "" {
		groutStr = DefaultTexCeramicGroutColor
	}
	groutCol, err := tcrmParseHexRGB(groutStr)
	if err != nil {
		return tcrmParams{}, diag.Usagef("-grout-color: %v", err)
	}

	return tcrmParams{
		width:      w,
		height:     h,
		style:      style,
		mode:       mode,
		rows:       rows,
		cols:       cols,
		grout:      grout,
		wear:       wear,
		color1:     col1,
		color2:     col2,
		groutColor: groutCol,
		seed:       opts.Seed,
	}, nil
}

func tcrmGenerateMaps(opts TexCeramicOptions, needHeight, needRough, needMask bool) (TexCeramicMaps, TexCeramicReport, error) {
	p, err := tcrmValidateParams(opts)
	if err != nil {
		return TexCeramicMaps{}, TexCeramicReport{}, err
	}

	wantAlbedo := p.mode == TexCeramicAlbedo
	wantHeight := needHeight || p.mode == TexCeramicHeight
	wantRough := needRough || p.mode == TexCeramicRoughness
	wantMask := needMask || p.mode == TexCeramicMask

	rect := image.Rect(0, 0, p.width, p.height)
	var maps TexCeramicMaps
	if wantAlbedo {
		maps.Albedo = image.NewNRGBA(rect)
	}
	if wantHeight {
		maps.Height = image.NewNRGBA(rect)
	}
	if wantRough {
		maps.Roughness = image.NewNRGBA(rect)
	}
	if wantMask {
		maps.Mask = image.NewNRGBA(rect)
	}

	var groutAccum float64
	var lumaAccum float64
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	for y := 0; y < p.height; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < p.width; x++ {
			u := (float64(x) + 0.5) * invW
			s := tcrmEvalSample(p, u, v)

			groutAccum += 1.0 - s.mask
			off := y*p.width*4 + x*4

			if maps.Albedo != nil {
				r := tcrmQuantizeU8(s.albedo[0])
				g := tcrmQuantizeU8(s.albedo[1])
				b := tcrmQuantizeU8(s.albedo[2])
				maps.Albedo.Pix[off+0] = r
				maps.Albedo.Pix[off+1] = g
				maps.Albedo.Pix[off+2] = b
				maps.Albedo.Pix[off+3] = 255
			}
			if maps.Height != nil {
				hv := tcrmQuantizeU8(s.height)
				maps.Height.Pix[off+0] = hv
				maps.Height.Pix[off+1] = hv
				maps.Height.Pix[off+2] = hv
				maps.Height.Pix[off+3] = 255
			}
			if maps.Roughness != nil {
				rv := tcrmQuantizeU8(s.roughness)
				maps.Roughness.Pix[off+0] = rv
				maps.Roughness.Pix[off+1] = rv
				maps.Roughness.Pix[off+2] = rv
				maps.Roughness.Pix[off+3] = 255
			}
			if maps.Mask != nil {
				mv := tcrmQuantizeU8(s.mask)
				maps.Mask.Pix[off+0] = mv
				maps.Mask.Pix[off+1] = mv
				maps.Mask.Pix[off+2] = mv
				maps.Mask.Pix[off+3] = 255
			}

			switch p.mode {
			case TexCeramicAlbedo:
				lumaAccum += 0.2126*s.albedo[0] + 0.7152*s.albedo[1] + 0.0722*s.albedo[2]
			case TexCeramicHeight:
				lumaAccum += s.height
			case TexCeramicRoughness:
				lumaAccum += s.roughness
			case TexCeramicMask:
				lumaAccum += s.mask
			}
		}
	}

	switch p.mode {
	case TexCeramicAlbedo:
		maps.Primary = maps.Albedo
	case TexCeramicHeight:
		maps.Primary = maps.Height
	case TexCeramicRoughness:
		maps.Primary = maps.Roughness
	case TexCeramicMask:
		maps.Primary = maps.Mask
	}

	totalPx := float64(p.width * p.height)
	horizMAE, vertMAE := tcrmSeamMAE(maps.Primary)
	report := TexCeramicReport{
		Width:         p.width,
		Height:        p.height,
		Style:         string(p.style),
		Mode:          string(p.mode),
		Rows:          p.rows,
		Cols:          p.cols,
		Grout:         p.grout,
		Wear:          p.wear,
		Seed:          p.seed,
		GroutFraction: groutAccum / totalPx,
		MeanLuma:      lumaAccum / totalPx,
		HorizSeamMAE:  horizMAE,
		VertSeamMAE:   vertMAE,
		SeamMAE:       0.5 * (horizMAE + vertMAE),
	}
	return maps, report, nil
}

// tcrmEvalSample evaluates all four PBR channels at strictly 2D-periodic coordinates (u, v).
func tcrmEvalSample(p tcrmParams, u, v float64) tcrmSample {
	u = u - math.Floor(u)
	v = v - math.Floor(v)

	var cell tcrmCell
	switch p.style {
	case TexCeramicSubway:
		cell = tcrmEvalSubway(p, u, v)
	case TexCeramicMosaic:
		cell = tcrmEvalMosaic(p, u, v)
	case TexCeramicZellige:
		cell = tcrmEvalZellige(p, u, v)
	case TexCeramicScallop:
		cell = tcrmEvalScallop(p, u, v)
	case TexCeramicAzulejo:
		cell = tcrmEvalAzulejo(p, u, v)
	default:
		cell = tcrmEvalSubway(p, u, v)
	}

	// Deterministic per-tile hashes.
	tileRandA := tcrmHash2F(cell.idA, cell.idB, p.seed+101)
	tileRandB := tcrmHash2F(cell.idA, cell.idB, p.seed+211)
	tileRandC := tcrmHash2F(cell.idA, cell.idB, p.seed+307)

	// Anti-aliased tile-vs-grout mask.
	aa := 0.007
	if p.style == TexCeramicZellige {
		aa = 0.009
	}
	mask := tcrmSmoothstep(cell.groutHalf-aa, cell.groutHalf+aa, cell.edgeDist)

	// Strictly 2D-periodic surface micro-fields.
	freqX := tcrmMaxInt(4, p.cols*2)
	freqY := tcrmMaxInt(4, p.rows*2)
	kilnWave := tcrmPeriodicFBM(u, v, freqX, freqY, 3, p.seed+409)
	fineGrain := tcrmPeriodicFBM(u, v, freqX*4, freqY*4, 3, p.seed+521)
	grimeNoise := tcrmPeriodicFBM(u, v, freqX*2, freqY*2, 4, p.seed+631)

	// Subtle glaze crazing crackle network driven by -wear.
	craze := 0.0
	if p.wear > 0 {
		cFreqX := tcrmMaxInt(6, p.cols*3)
		cFreqY := tcrmMaxInt(6, p.rows*3)
		craze = tcrmPeriodicCrazing(u, v, cFreqX, cFreqY, p.seed+743) * p.wear
	}

	// Compute glazed tile albedo, height, and roughness per style.
	var tileCol [3]float64
	var tileHeight float64
	var tileRough float64

	switch p.style {
	case TexCeramicSubway:
		// Classic glossy ceramic: mostly color1 with subtle per-tile tint toward color2 and bevel pooling.
		tint := tileRandA*0.18 + cell.bevelPool*0.24
		tileCol = tcrmLerpRGB(p.color1, p.color2, tcrmClamp01(tint))
		// Subtle kiln sheen variation across the face.
		lumaShift := (tileRandB-0.5)*0.05 + (kilnWave-0.5)*0.035 - cell.bevelPool*0.04
		tileCol = tcrmShiftRGB(tileCol, lumaShift)
		tileHeight = 0.72 + 0.18*cell.crown + (tileRandC-0.5)*0.035 + (kilnWave-0.5)*0.03
		tileRough = 0.11 + (kilnWave-0.5)*0.03 + cell.bevelPool*0.03

	case TexCeramicMosaic:
		// Glass-ceramic pool mosaic: rich per-tile blend between color1 and color2 + vitreous center glow.
		mixT := tcrmSmoothstep(0.12, 0.88, tileRandA)
		tileCol = tcrmLerpRGB(p.color1, p.color2, mixT)
		// Subtle glass hue/value shimmer and deeper vitreous rim.
		shimmer := (tileRandB - 0.5) * 0.10
		rimDark := cell.bevelPool * 0.12
		centerGlow := cell.crown * 0.06
		tileCol[0] = tcrmClamp01(tileCol[0] + shimmer*0.7 + centerGlow - rimDark)
		tileCol[1] = tcrmClamp01(tileCol[1] + shimmer*0.9 + centerGlow - rimDark*0.8)
		tileCol[2] = tcrmClamp01(tileCol[2] + shimmer*1.1 + centerGlow - rimDark*0.6)
		tileHeight = 0.70 + 0.22*cell.crown + (tileRandC-0.5)*0.04 + (kilnWave-0.5)*0.02
		tileRough = 0.09 + (kilnWave-0.5)*0.025 + cell.bevelPool*0.025

	case TexCeramicZellige:
		// Hand-crafted Moroccan glazed clay: strong tonal variation, kiln pooling, slight hand-laid tilt.
		mixT := tcrmClamp01(0.22 + 0.52*tileRandA + (kilnWave-0.5)*0.20 + cell.bevelPool*0.18)
		tileCol = tcrmLerpRGB(p.color1, p.color2, mixT)
		poolShade := (kilnWave-0.5)*0.10 - cell.bevelPool*0.10 + (tileRandB-0.5)*0.08
		tileCol = tcrmShiftRGB(tileCol, poolShade)
		tilt := (tileRandB-0.5)*0.09*(cell.localU-0.5) + (tileRandC-0.5)*0.09*(cell.localV-0.5)
		tileHeight = 0.66 + 0.18*cell.crown + tilt + (kilnWave-0.5)*0.08 + (tileRandA-0.5)*0.07
		tileRough = 0.13 + (kilnWave-0.5)*0.06 + cell.bevelPool*0.05 + math.Abs(tileRandB-0.5)*0.04

	case TexCeramicScallop:
		// Mermaid fish-scale fan: glossy curved crown with iridescent fan gradient toward color2.
		gradT := tcrmClamp01(0.20 + 0.55*(1.0-cell.crown) + (tileRandA-0.5)*0.30 + cell.motifPaint*0.15)
		tileCol = tcrmLerpRGB(p.color1, p.color2, gradT)
		lumaShift := (tileRandB-0.5)*0.07 + cell.crown*0.06 - cell.bevelPool*0.08 + (kilnWave-0.5)*0.03
		tileCol = tcrmShiftRGB(tileCol, lumaShift)
		tileHeight = 0.68 + 0.24*cell.crown + cell.motifPaint*0.03 + (tileRandC-0.5)*0.03 + (kilnWave-0.5)*0.025
		tileRough = 0.11 + (kilnWave-0.5)*0.03 + cell.bevelPool*0.035

	case TexCeramicAzulejo:
		// Portuguese painted blue-and-white ceramic: tin-glazed color1 base + hand-painted color2 motif.
		brushWash := 0.84 + 0.28*kilnWave + (tileRandA-0.5)*0.10
		paintAmt := tcrmClamp01(cell.motifPaint * brushWash)
		baseCol := tcrmShiftRGB(p.color1, (tileRandB-0.5)*0.035+(kilnWave-0.5)*0.025-cell.bevelPool*0.04)
		pigmentCol := tcrmShiftRGB(p.color2, (kilnWave-0.5)*0.06+(tileRandC-0.5)*0.04)
		tileCol = tcrmLerpRGB(baseCol, pigmentCol, paintAmt)
		tileHeight = 0.72 + 0.17*cell.crown + paintAmt*0.035 + (tileRandC-0.5)*0.025 + (kilnWave-0.5)*0.025
		tileRough = 0.12 + paintAmt*0.025 + (kilnWave-0.5)*0.025 + cell.bevelPool*0.03
	}

	// Apply subtle glaze crazing wear to tile face.
	if craze > 0 {
		crazeDark := craze * 0.26
		tileCol[0] = tcrmClamp01(tileCol[0] * (1.0 - crazeDark))
		tileCol[1] = tcrmClamp01(tileCol[1] * (1.0 - crazeDark*0.95))
		tileCol[2] = tcrmClamp01(tileCol[2] * (1.0 - crazeDark*0.90))
		tileHeight = tcrmClamp01(tileHeight - craze*0.08)
		tileRough = tcrmClamp01(tileRough + craze*0.24)
	}

	// Recessed matte cement grout with sand grain and wear-driven grime.
	groutGrain := (fineGrain - 0.5) * 0.08
	groutGrime := p.wear * (0.20 + 0.35*grimeNoise)
	groutCol := [3]float64{
		tcrmClamp01((p.groutColor[0] + groutGrain) * (1.0 - groutGrime*0.65)),
		tcrmClamp01((p.groutColor[1] + groutGrain) * (1.0 - groutGrime*0.68)),
		tcrmClamp01((p.groutColor[2] + groutGrain) * (1.0 - groutGrime*0.72)),
	}
	groutHeight := tcrmClamp01(0.14 + (fineGrain-0.5)*0.06 - groutGrime*0.03)
	groutRough := tcrmClamp01(0.85 + (fineGrain-0.5)*0.06 + groutGrime*0.05)

	// Blend tile and grout channels using the anti-aliased mask.
	albedo := tcrmLerpRGB(groutCol, tileCol, mask)
	height := tcrmClamp01(tcrmLerp(groutHeight, tcrmClamp01(tileHeight), mask))
	roughness := tcrmClamp01(tcrmLerp(groutRough, tcrmClamp01(tileRough), mask))

	return tcrmSample{
		albedo:    albedo,
		height:    height,
		roughness: roughness,
		mask:      mask,
	}
}

// tcrmEvalSubway evaluates classic beveled running-bond rectangular subway tiles.
func tcrmEvalSubway(p tcrmParams, u, v float64) tcrmCell {
	rowF := v * float64(p.rows)
	rowIdx := tcrmMod(int(math.Floor(rowF)), p.rows)
	ly := rowF - math.Floor(rowF)

	colF := u * float64(p.cols)
	if rowIdx%2 != 0 {
		colF += 0.5
	}
	colIdx := tcrmMod(int(math.Floor(colF)), p.cols)
	lx := colF - math.Floor(colF)

	aspect := float64(p.rows) / float64(p.cols)
	groutHalf := p.grout * 1.25
	edgeDist := tcrmRoundedRectEdgeDist(lx, ly, aspect, p.grout*1.1)

	// Pillow-beveled profile rising smoothly from grout edge to a slightly domed face.
	bevelW := 0.14
	inTile := math.Max(0, edgeDist-groutHalf)
	bevelT := tcrmSmoothstep(0, bevelW, inTile)
	// Subtle pillow dome across the center of the tile.
	dx := (lx - 0.5) * 2.0
	dy := (ly - 0.5) * 2.0
	dome := 1.0 - 0.14*(dx*dx+dy*dy)
	crown := tcrmClamp01(bevelT * (0.85 + 0.15*dome))
	bevelPool := tcrmSmoothstep(0, bevelW*0.65, inTile) * (1.0 - tcrmSmoothstep(bevelW*0.55, bevelW*1.6, inTile))

	return tcrmCell{
		idA:       colIdx,
		idB:       rowIdx,
		localU:    lx,
		localV:    ly,
		edgeDist:  edgeDist,
		groutHalf: groutHalf,
		crown:     crown,
		bevelPool: bevelPool,
	}
}

// tcrmEvalMosaic evaluates a fine square glass-ceramic pool/bathroom mosaic grid.
func tcrmEvalMosaic(p tcrmParams, u, v float64) tcrmCell {
	mRows := p.rows * 2
	subX := tcrmMaxInt(1, int(math.Round(float64(mRows)/float64(p.cols))))
	mCols := p.cols * subX

	rowF := v * float64(mRows)
	rowIdx := tcrmMod(int(math.Floor(rowF)), mRows)
	ly := rowF - math.Floor(rowF)

	colF := u * float64(mCols)
	colIdx := tcrmMod(int(math.Floor(colF)), mCols)
	lx := colF - math.Floor(colF)

	aspect := float64(mRows) / float64(mCols)
	groutHalf := p.grout * 2.0
	edgeDist := tcrmRoundedRectEdgeDist(lx, ly, aspect, p.grout*2.2)

	inTile := math.Max(0, edgeDist-groutHalf)
	bevelW := 0.16
	bevelT := tcrmSmoothstep(0, bevelW, inTile)
	dx := (lx - 0.5) * 2.0
	dy := (ly - 0.5) * 2.0
	dome := tcrmClamp01(1.0 - 0.25*(dx*dx+dy*dy))
	crown := tcrmClamp01(bevelT * (0.72 + 0.28*dome))
	bevelPool := 1.0 - tcrmSmoothstep(0, bevelW*1.4, inTile)

	return tcrmCell{
		idA:       colIdx,
		idB:       rowIdx,
		localU:    lx,
		localV:    ly,
		edgeDist:  edgeDist,
		groutHalf: groutHalf,
		crown:     crown,
		bevelPool: bevelPool,
	}
}

// tcrmEvalZellige evaluates hand-crafted Moroccan glazed clay tiles with organic periodic edge wobble.
func tcrmEvalZellige(p tcrmParams, u, v float64) tcrmCell {
	zRows := p.rows
	subX := tcrmMaxInt(1, int(math.Round(float64(zRows)/float64(p.cols))))
	zCols := p.cols * subX

	// Strictly 2D-periodic domain warp for organic hand-cut uneven tile edges.
	wFreqX := tcrmMaxInt(4, zCols*2)
	wFreqY := tcrmMaxInt(4, zRows*2)
	warpU := (tcrmPeriodicFBM(u, v, wFreqX, wFreqY, 3, p.seed+911) - 0.5) * (0.095 / float64(zCols))
	warpV := (tcrmPeriodicFBM(u, v, wFreqX, wFreqY, 3, p.seed+977) - 0.5) * (0.095 / float64(zRows))
	wu := u + warpU
	wu = wu - math.Floor(wu)
	wv := v + warpV
	wv = wv - math.Floor(wv)

	rowF := wv * float64(zRows)
	rowIdx := tcrmMod(int(math.Floor(rowF)), zRows)
	ly := rowF - math.Floor(rowF)

	colF := wu * float64(zCols)
	colIdx := tcrmMod(int(math.Floor(colF)), zCols)
	lx := colF - math.Floor(colF)

	aspect := float64(zRows) / float64(zCols)
	// Narrow irregular grout typical of hand-set zellige.
	groutHalf := p.grout * 1.25
	edgeDist := tcrmRoundedRectEdgeDist(lx, ly, aspect, p.grout*1.2)

	inTile := math.Max(0, edgeDist-groutHalf)
	bevelW := 0.12
	bevelT := tcrmSmoothstep(0, bevelW, inTile)
	dx := (lx - 0.5) * 2.0
	dy := (ly - 0.5) * 2.0
	dome := tcrmClamp01(1.0 - 0.18*(dx*dx+dy*dy))
	crown := tcrmClamp01(bevelT * (0.80 + 0.20*dome))
	bevelPool := 1.0 - tcrmSmoothstep(0, bevelW*1.8, inTile)

	return tcrmCell{
		idA:       colIdx,
		idB:       rowIdx,
		localU:    lx,
		localV:    ly,
		edgeDist:  edgeDist,
		groutHalf: groutHalf,
		crown:     crown,
		bevelPool: bevelPool,
	}
}

// tcrmEvalScallop evaluates strictly 2D-periodic overlapping fish-scale / mermaid fan tiles.
func tcrmEvalScallop(p tcrmParams, u, v float64) tcrmCell {
	sCols := p.cols * 2
	sRows := p.rows * 2 // always even so alternating half-column stagger wraps seamlessly

	cx := u * float64(sCols)
	cy := v*float64(sRows) + 0.5

	baseR := int(math.Floor(cy))
	baseC := int(math.Floor(cx))

	const rx = 0.55
	const ry = 1.10

	type cand struct {
		r, c   int
		dx, dy float64
		dist   float64
	}

	var cands [24]cand
	nCand := 0
	winIdx := -1

	// Inspect local neighborhood of overlapping fan centers.
	for dr := -1; dr <= 2; dr++ {
		r := baseR + dr
		stagger := 0.0
		if tcrmMod(r, 2) != 0 {
			stagger = 0.5
		}
		for dc := -1; dc <= 1; dc++ {
			c := baseC + dc
			centerX := float64(c) + stagger
			centerY := float64(r)
			ndx := (cx - centerX) / rx
			ndy := (cy - centerY) / ry
			dist := math.Hypot(ndx, ndy)
			idx := nCand
			cands[idx] = cand{r: r, c: c, dx: ndx, dy: ndy, dist: dist}
			nCand++

			if dist <= 1.0 {
				if winIdx < 0 {
					winIdx = idx
				} else {
					w := cands[winIdx]
					// Lower rows (larger r) overlap upper rows; within the same row, closer center wins.
					if r > w.r || (r == w.r && dist < w.dist) {
						winIdx = idx
					}
				}
			}
		}
	}

	// Fallback to nearest center (never triggered with rx=0.55, ry=1.10, kept for safety).
	if winIdx < 0 {
		bestD := 1e9
		for i := 0; i < nCand; i++ {
			if cands[i].dist < bestD {
				bestD = cands[i].dist
				winIdx = i
			}
		}
	}

	win := cands[winIdx]
	edgeDist := 1.0 - win.dist

	// Bound the winning fan by overlapping neighbors in front (r > win.r) and same-row neighbors.
	for i := 0; i < nCand; i++ {
		if i == winIdx {
			continue
		}
		o := cands[i]
		if o.r > win.r {
			dOverlap := o.dist - 1.0
			if dOverlap < edgeDist {
				edgeDist = dOverlap
			}
		} else if o.r == win.r {
			dSide := 0.5 * (o.dist - win.dist)
			if dSide < edgeDist {
				edgeDist = dSide
			}
		}
	}

	groutHalf := p.grout * 1.6
	inTile := math.Max(0, edgeDist-groutHalf)
	bevelW := 0.16
	bevelT := tcrmSmoothstep(0, bevelW, inTile)

	// Curved glossy crown domed toward the fan center + subtle radial fan flutes.
	radialDome := tcrmClamp01(1.0 - 0.55*win.dist*win.dist)
	angle := math.Atan2(win.dy, win.dx)
	flute := 0.5 + 0.5*math.Cos(angle*10.0)
	crown := tcrmClamp01(bevelT * (0.65 + 0.35*radialDome))
	bevelPool := 1.0 - tcrmSmoothstep(0, bevelW*1.3, inTile)

	return tcrmCell{
		idA:        tcrmMod(win.c, sCols),
		idB:        tcrmMod(win.r, sRows),
		localU:     tcrmClamp01(0.5 + 0.5*win.dx),
		localV:     tcrmClamp01(0.5 + 0.5*win.dy),
		edgeDist:   edgeDist,
		groutHalf:  groutHalf,
		crown:      crown,
		bevelPool:  bevelPool,
		motifPaint: flute * 0.35 * radialDome,
	}
}

// tcrmEvalAzulejo evaluates Portuguese/Mediterranean painted blue-and-white geometric star/floral tiles.
func tcrmEvalAzulejo(p tcrmParams, u, v float64) tcrmCell {
	aRows := p.rows
	subX := tcrmMaxInt(1, int(math.Round(float64(aRows)/float64(p.cols))))
	aCols := p.cols * subX

	rowF := v * float64(aRows)
	rowIdx := tcrmMod(int(math.Floor(rowF)), aRows)
	ly := rowF - math.Floor(rowF)

	colF := u * float64(aCols)
	colIdx := tcrmMod(int(math.Floor(colF)), aCols)
	lx := colF - math.Floor(colF)

	aspect := float64(aRows) / float64(aCols)
	groutHalf := p.grout * 1.25
	edgeDist := tcrmRoundedRectEdgeDist(lx, ly, aspect, p.grout*1.0)

	inTile := math.Max(0, edgeDist-groutHalf)
	bevelW := 0.11
	bevelT := tcrmSmoothstep(0, bevelW, inTile)

	px := lx - 0.5
	py := ly - 0.5
	ax := math.Abs(px)
	ay := math.Abs(py)
	r := math.Hypot(px, py)
	theta := math.Atan2(py, px)

	// 1. Central 8-pointed Portuguese star / floral medallion.
	starOuter := 0.25 + 0.085*math.Cos(8.0*theta)
	starFill := 1.0 - tcrmSmoothstep(starOuter-0.018, starOuter+0.018, r)
	// Inner white petal cutout ring inside the star.
	innerCut := tcrmSmoothstep(0.085, 0.115, r) * (1.0 - tcrmSmoothstep(0.155, 0.185, r))
	centerDot := 1.0 - tcrmSmoothstep(0.048, 0.068, r)
	starMotif := tcrmClamp01(math.Max(starFill*(1.0-0.85*innerCut), centerDot))

	// 2. Corner quarter-rosettes that join seamlessly into full rosettes across 4-tile corners.
	cdx := 0.5 - ax
	cdy := 0.5 - ay
	cr := math.Hypot(cdx, cdy)
	ctheta := math.Atan2(cdy, cdx)
	cornerOuter := 0.165 + 0.042*math.Cos(8.0*ctheta)
	cornerPetal := 1.0 - tcrmSmoothstep(cornerOuter-0.016, cornerOuter+0.016, cr)
	cornerEye := 1.0 - tcrmSmoothstep(0.042, 0.062, cr)
	cornerMotif := tcrmClamp01(cornerPetal * (1.0 - 0.7*cornerEye))

	// 3. Delicate geometric frame line and edge midpoint diamond accents.
	maxA := math.Max(ax, ay)
	frameBand := tcrmSmoothstep(0.395, 0.412, maxA) * (1.0 - tcrmSmoothstep(0.425, 0.442, maxA))
	// Edge midpoint floral diamonds at (±0.5, 0) and (0, ±0.5).
	md1 := math.Hypot(0.5-ax, ay)
	md2 := math.Hypot(ax, 0.5-ay)
	midDot := 1.0 - tcrmSmoothstep(0.045, 0.068, math.Min(md1, md2))

	motifPaint := tcrmClamp01(math.Max(math.Max(starMotif, cornerMotif), math.Max(frameBand*0.85, midDot)))

	dome := tcrmClamp01(1.0 - 0.14*(4.0*px*px+4.0*py*py))
	crown := tcrmClamp01(bevelT * (0.86 + 0.14*dome))
	bevelPool := 1.0 - tcrmSmoothstep(0, bevelW*1.3, inTile)

	return tcrmCell{
		idA:        colIdx,
		idB:        rowIdx,
		localU:     lx,
		localV:     ly,
		edgeDist:   edgeDist,
		groutHalf:  groutHalf,
		crown:      crown,
		bevelPool:  bevelPool,
		motifPaint: motifPaint,
	}
}

// tcrmRoundedRectEdgeDist computes isotropic distance inside a [0,1]x[0,1] cell (scaled by aspect
// along X so units match Y) from its rounded-rectangle boundary.
func tcrmRoundedRectEdgeDist(lx, ly, aspect, cornerR float64) float64 {
	dx := math.Min(lx, 1.0-lx) * aspect
	dy := math.Min(ly, 1.0-ly)
	if cornerR <= 0 {
		return math.Min(dx, dy)
	}
	r := math.Min(cornerR, math.Min(0.45*aspect, 0.45))
	if dx < r && dy < r {
		return r - math.Hypot(r-dx, r-dy)
	}
	return math.Min(dx, dy)
}

// tcrmPeriodicCrazing evaluates a strictly 2D-periodic Worley F2-F1 crackle network on [0, 1)^2.
func tcrmPeriodicCrazing(u, v float64, freqX, freqY int, seed int64) float64 {
	px := u * float64(freqX)
	py := v * float64(freqY)
	cx := int(math.Floor(px))
	cy := int(math.Floor(py))

	f1 := 1e9
	f2 := 1e9
	for dy := -1; dy <= 1; dy++ {
		ny := cy + dy
		wy := tcrmMod(ny, freqY)
		for dx := -1; dx <= 1; dx++ {
			nx := cx + dx
			wx := tcrmMod(nx, freqX)
			jx := tcrmHash2F(wx, wy, seed+17)
			jy := tcrmHash2F(wx, wy, seed+53)
			ddx := (float64(nx) + jx) - px
			ddy := (float64(ny) + jy) - py
			d := math.Hypot(ddx, ddy)
			if d < f1 {
				f2 = f1
				f1 = d
			} else if d < f2 {
				f2 = d
			}
		}
	}
	edge := f2 - f1
	return 1.0 - tcrmSmoothstep(0.012, 0.055, edge)
}

// tcrmPeriodicFBM evaluates strictly 2D-periodic value fBm on [0, 1) x [0, 1).
func tcrmPeriodicFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	fx := freqX
	fy := freqY
	for o := 0; o < octaves; o++ {
		sum += amp * tcrmPeriodicValueNoise(u, v, fx, fy, seed+int64(o)*131)
		norm += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tcrmPeriodicValueNoise(u, v float64, freqX, freqY int, seed int64) float64 {
	px := u * float64(freqX)
	py := v * float64(freqY)
	x0 := int(math.Floor(px))
	y0 := int(math.Floor(py))
	tx := px - float64(x0)
	ty := py - float64(y0)
	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	ix0 := tcrmMod(x0, freqX)
	ix1 := tcrmMod(x0+1, freqX)
	iy0 := tcrmMod(y0, freqY)
	iy1 := tcrmMod(y0+1, freqY)

	v00 := tcrmHash2F(ix0, iy0, seed)
	v10 := tcrmHash2F(ix1, iy0, seed)
	v01 := tcrmHash2F(ix0, iy1, seed)
	v11 := tcrmHash2F(ix1, iy1, seed)

	a := tcrmLerp(v00, v10, sx)
	b := tcrmLerp(v01, v11, sx)
	return tcrmLerp(a, b, sy)
}

func tcrmSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}
	var hSum float64
	for y := 0; y < h; y++ {
		oL := img.PixOffset(0, y)
		oR := img.PixOffset(w-1, y)
		hSum += math.Abs(float64(img.Pix[oL+0]) - float64(img.Pix[oR+0]))
		hSum += math.Abs(float64(img.Pix[oL+1]) - float64(img.Pix[oR+1]))
		hSum += math.Abs(float64(img.Pix[oL+2]) - float64(img.Pix[oR+2]))
	}
	horizMAE = hSum / (3.0 * 255.0 * float64(h))

	var vSum float64
	for x := 0; x < w; x++ {
		oT := img.PixOffset(x, 0)
		oB := img.PixOffset(x, h-1)
		vSum += math.Abs(float64(img.Pix[oT+0]) - float64(img.Pix[oB+0]))
		vSum += math.Abs(float64(img.Pix[oT+1]) - float64(img.Pix[oB+1]))
		vSum += math.Abs(float64(img.Pix[oT+2]) - float64(img.Pix[oB+2]))
	}
	vertMAE = vSum / (3.0 * 255.0 * float64(w))
	return horizMAE, vertMAE
}

func tcrmParseHexRGB(s string) ([3]float64, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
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

func tcrmHash2F(x, y int, seed int64) float64 {
	h := uint64(0x243f6a8885a308d3) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tcrmSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tcrmClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tcrmLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		tcrmClamp01(tcrmLerp(a[0], b[0], t)),
		tcrmClamp01(tcrmLerp(a[1], b[1], t)),
		tcrmClamp01(tcrmLerp(a[2], b[2], t)),
	}
}

func tcrmShiftRGB(c [3]float64, delta float64) [3]float64 {
	return [3]float64{
		tcrmClamp01(c[0] + delta),
		tcrmClamp01(c[1] + delta),
		tcrmClamp01(c[2] + delta),
	}
}

func tcrmMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tcrmMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tcrmClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tcrmLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcrmQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tcrmClamp01(v) * 255.0))
}
