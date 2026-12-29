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

// TexSlateStyle names a procedural seamless dark rock and slate geological style.
type TexSlateStyle string

const (
	TexSlateCleaved  TexSlateStyle = "cleaved"
	TexSlateBasalt   TexSlateStyle = "basalt"
	TexSlateShale    TexSlateStyle = "shale"
	TexSlateObsidian TexSlateStyle = "obsidian"
	TexSlateTiles    TexSlateStyle = "tiles"
)

// TexSlateMode names the primary output channel for texslate.
type TexSlateMode string

const (
	TexSlateAlbedo    TexSlateMode = "albedo"
	TexSlateHeight    TexSlateMode = "height"
	TexSlateRoughness TexSlateMode = "roughness"
	TexSlateMask      TexSlateMode = "mask"
)

const (
	DefaultTexSlateWidth     = 512
	DefaultTexSlateHeight    = 512
	MinTexSlateDim           = 1
	MaxTexSlateDim           = 4096
	DefaultTexSlateStyle     = TexSlateCleaved
	DefaultTexSlateMode      = TexSlateAlbedo
	DefaultTexSlateScale     = 8
	MinTexSlateScale         = 1
	MaxTexSlateScale         = 64
	DefaultTexSlateSharpness = 0.7
	MinTexSlateSharpness     = 0.0
	MaxTexSlateSharpness     = 1.0
	DefaultTexSlateSeed      = int64(1)
)

// ListTexSlateStyles returns all supported dark rock and slate styles in canonical order.
func ListTexSlateStyles() []string {
	return []string{
		string(TexSlateCleaved),
		string(TexSlateBasalt),
		string(TexSlateShale),
		string(TexSlateObsidian),
		string(TexSlateTiles),
	}
}

// ParseTexSlateStyle validates and normalizes a slate rock style name.
func ParseTexSlateStyle(raw string) (TexSlateStyle, error) {
	s := TexSlateStyle(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case TexSlateCleaved, TexSlateBasalt, TexSlateShale, TexSlateObsidian, TexSlateTiles:
		return s, nil
	default:
		return "", fmt.Errorf("unknown gen tex slate style %q (want %s)", raw, strings.Join(ListTexSlateStyles(), ", "))
	}
}

// ListTexSlateModes returns all supported output modes in canonical order.
func ListTexSlateModes() []string {
	return []string{
		string(TexSlateAlbedo),
		string(TexSlateHeight),
		string(TexSlateRoughness),
		string(TexSlateMask),
	}
}

// ParseTexSlateMode validates and normalizes an output channel mode name.
func ParseTexSlateMode(raw string) (TexSlateMode, error) {
	m := TexSlateMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexSlateAlbedo, TexSlateHeight, TexSlateRoughness, TexSlateMask:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex slate mode %q (want %s)", raw, strings.Join(ListTexSlateModes(), ", "))
	}
}

// TexSlateOptions configures GenerateTexSlate, GenerateTexSlateSet, and GenerateTexSlateFiles.
// Zero-value fields use defaults; set SharpnessSet to explicitly pass 0.
type TexSlateOptions struct {
	Width        int
	Height       int
	Style        TexSlateStyle
	Mode         TexSlateMode
	Scale        int
	Sharpness    float64
	SharpnessSet bool
	Color1       string
	Color2       string
	Seed         int64
}

// DefaultTexSlateOptions returns TexSlateOptions populated with defaults.
func DefaultTexSlateOptions() TexSlateOptions {
	return TexSlateOptions{
		Width:        DefaultTexSlateWidth,
		Height:       DefaultTexSlateHeight,
		Style:        DefaultTexSlateStyle,
		Mode:         DefaultTexSlateMode,
		Scale:        DefaultTexSlateScale,
		Sharpness:    DefaultTexSlateSharpness,
		SharpnessSet: true,
		Seed:         DefaultTexSlateSeed,
	}
}

// TexSlateOutputs specifies PNG output file paths for GenerateTexSlateFiles.
type TexSlateOutputs struct {
	Primary   string
	Height    string
	Roughness string
	Mask      string
}

// TexSlateMapSet holds the synthesized PBR texture set in memory.
type TexSlateMapSet struct {
	Primary   *image.NRGBA
	Albedo    *image.NRGBA
	Height    *image.NRGBA
	Roughness *image.NRGBA
	Mask      *image.NRGBA
}

// TexSlateReport summarizes a generated seamless procedural slate/basalt/obsidian PBR texture set.
type TexSlateReport struct {
	Output           string  `json:"output,omitempty"`
	HeightOutput     string  `json:"heightOutput,omitempty"`
	RoughnessOutput  string  `json:"roughnessOutput,omitempty"`
	MaskOutput       string  `json:"maskOutput,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Style            string  `json:"style"`
	Mode             string  `json:"mode"`
	Scale            int     `json:"scale"`
	Sharpness        float64 `json:"sharpness"`
	Color1           string  `json:"color1"`
	Color2           string  `json:"color2"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanHeight       float64 `json:"meanHeight"`
	MeanRoughness    float64 `json:"meanRoughness"`
	ShelfCoverage    float64 `json:"shelfCoverage"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tsltRGB [3]float64

type tsltParams struct {
	width     int
	height    int
	style     TexSlateStyle
	mode      TexSlateMode
	scale     int
	sharpness float64
	color1    tsltRGB
	color2    tsltRGB
	color1Hex string
	color2Hex string
	seed      int64
}

type tsltSample struct {
	albedo    tsltRGB
	height    float64
	roughness float64
	mask      float64
}

// GenerateTexSlate synthesizes the primary dark rock/slate texture selected by opts.Mode.
func GenerateTexSlate(opts TexSlateOptions) (*image.NRGBA, TexSlateReport, error) {
	set, report, err := GenerateTexSlateSet(opts)
	if err != nil {
		return nil, TexSlateReport{}, err
	}
	return set.Primary, report, nil
}

// GenerateTexSlateSet synthesizes all four strictly 2D-periodic dark rock/slate PBR maps
// (albedo, height, roughness, mask) in a single deterministic pass.
func GenerateTexSlateSet(opts TexSlateOptions) (TexSlateMapSet, TexSlateReport, error) {
	p, err := tsltResolveParams(opts)
	if err != nil {
		return TexSlateMapSet{}, TexSlateReport{}, err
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
			s := tsltEvalStyle(p, u, v)

			ar8 := tsltQuantizeU8(s.albedo[0])
			ag8 := tsltQuantizeU8(s.albedo[1])
			ab8 := tsltQuantizeU8(s.albedo[2])
			h8 := tsltQuantizeU8(s.height)
			r8 := tsltQuantizeU8(s.roughness)
			m8 := tsltQuantizeU8(s.mask)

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
	case TexSlateHeight:
		primary = heightImg
	case TexSlateRoughness:
		primary = roughImg
	case TexSlateMask:
		primary = maskImg
	default:
		primary = albedoImg
	}

	totalPx := float64(p.width * p.height)
	for i := 0; i < len(primary.Pix); i += 4 {
		lumaSum += (0.2126*float64(primary.Pix[i]) + 0.7152*float64(primary.Pix[i+1]) + 0.0722*float64(primary.Pix[i+2])) / 255.0
	}

	hDiff, vDiff := tsltSeamMAE(primary)

	set := TexSlateMapSet{
		Primary:   primary,
		Albedo:    albedoImg,
		Height:    heightImg,
		Roughness: roughImg,
		Mask:      maskImg,
	}
	report := TexSlateReport{
		Width:            p.width,
		Height:           p.height,
		Style:            string(p.style),
		Mode:             string(p.mode),
		Scale:            p.scale,
		Sharpness:        tsltRound6(p.sharpness),
		Color1:           p.color1Hex,
		Color2:           p.color2Hex,
		Seed:             p.seed,
		MeanLuminance:    tsltRound6(lumaSum / totalPx),
		MeanHeight:       tsltRound6(heightSum / totalPx),
		MeanRoughness:    tsltRound6(roughSum / totalPx),
		ShelfCoverage:    tsltRound6(maskSum / totalPx),
		SeamlessEdgeDiff: tsltRound6(0.5 * (hDiff + vDiff)),
	}
	return set, report, nil
}

// GenerateTexSlateFile synthesizes a slate texture and writes it atomically as PNG.
func GenerateTexSlateFile(outPath string, opts TexSlateOptions) (TexSlateReport, error) {
	return GenerateTexSlateFiles(TexSlateOutputs{Primary: outPath}, opts)
}

// GenerateTexSlateFiles synthesizes a dark rock/slate PBR texture set and writes the primary
// PNG plus any requested auxiliary height/roughness/mask PNGs.
func GenerateTexSlateFiles(outputs TexSlateOutputs, opts TexSlateOptions) (TexSlateReport, error) {
	if strings.TrimSpace(outputs.Primary) == "" {
		return TexSlateReport{}, fmt.Errorf("media: output path is required")
	}
	set, report, err := GenerateTexSlateSet(opts)
	if err != nil {
		return TexSlateReport{}, err
	}

	if err := tsltWritePNGFile(outputs.Primary, set.Primary); err != nil {
		return TexSlateReport{}, err
	}
	report.Output = outputs.Primary

	if strings.TrimSpace(outputs.Height) != "" {
		if err := tsltWritePNGFile(outputs.Height, set.Height); err != nil {
			return TexSlateReport{}, err
		}
		report.HeightOutput = outputs.Height
	}
	if strings.TrimSpace(outputs.Roughness) != "" {
		if err := tsltWritePNGFile(outputs.Roughness, set.Roughness); err != nil {
			return TexSlateReport{}, err
		}
		report.RoughnessOutput = outputs.Roughness
	}
	if strings.TrimSpace(outputs.Mask) != "" {
		if err := tsltWritePNGFile(outputs.Mask, set.Mask); err != nil {
			return TexSlateReport{}, err
		}
		report.MaskOutput = outputs.Mask
	}

	return report, nil
}

func tsltWritePNGFile(path string, img *image.NRGBA) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(path, img)
}

func tsltDefaultStyleColors(style TexSlateStyle) (string, string) {
	switch style {
	case TexSlateBasalt:
		return "#3B4048", "#22262C"
	case TexSlateShale:
		return "#4A4F56", "#292D33"
	case TexSlateObsidian:
		return "#21232B", "#0C0D12"
	case TexSlateTiles:
		return "#464F5B", "#2D343E"
	default: // TexSlateCleaved
		return "#485360", "#2A323C"
	}
}

func tsltResolveParams(opts TexSlateOptions) (tsltParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexSlateWidth
	}
	if w < MinTexSlateDim || w > MaxTexSlateDim {
		return tsltParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexSlateDim, MaxTexSlateDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexSlateHeight
	}
	if h < MinTexSlateDim || h > MaxTexSlateDim {
		return tsltParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexSlateDim, MaxTexSlateDim, h)
	}

	style := opts.Style
	if strings.TrimSpace(string(style)) == "" {
		style = DefaultTexSlateStyle
	}
	style, err := ParseTexSlateStyle(string(style))
	if err != nil {
		return tsltParams{}, fmt.Errorf("media: %w", err)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexSlateMode
	}
	mode, err = ParseTexSlateMode(string(mode))
	if err != nil {
		return tsltParams{}, fmt.Errorf("media: %w", err)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexSlateScale
	}
	if scale < MinTexSlateScale || scale > MaxTexSlateScale {
		return tsltParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexSlateScale, MaxTexSlateScale, scale)
	}

	sharpness := opts.Sharpness
	if !opts.SharpnessSet && sharpness == 0 {
		sharpness = DefaultTexSlateSharpness
	}
	if math.IsNaN(sharpness) || math.IsInf(sharpness, 0) || sharpness < MinTexSlateSharpness || sharpness > MaxTexSlateSharpness {
		return tsltParams{}, fmt.Errorf("media: sharpness must be between %g and %g, got %v", MinTexSlateSharpness, MaxTexSlateSharpness, sharpness)
	}

	defC1, defC2 := tsltDefaultStyleColors(style)
	c1Raw := strings.TrimSpace(opts.Color1)
	if c1Raw == "" {
		c1Raw = defC1
	}
	c2Raw := strings.TrimSpace(opts.Color2)
	if c2Raw == "" {
		c2Raw = defC2
	}

	c1, c1Hex, err := tsltParseHexColor(c1Raw)
	if err != nil {
		return tsltParams{}, diag.Usagef("-color1: %v", err)
	}
	c2, c2Hex, err := tsltParseHexColor(c2Raw)
	if err != nil {
		return tsltParams{}, diag.Usagef("-color2: %v", err)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexSlateSeed
	}

	return tsltParams{
		width:     w,
		height:    h,
		style:     style,
		mode:      mode,
		scale:     scale,
		sharpness: sharpness,
		color1:    c1,
		color2:    c2,
		color1Hex: c1Hex,
		color2Hex: c2Hex,
		seed:      seed,
	}, nil
}

func tsltEvalStyle(p tsltParams, u, v float64) tsltSample {
	switch p.style {
	case TexSlateBasalt:
		return tsltEvalBasalt(p, u, v)
	case TexSlateShale:
		return tsltEvalShale(p, u, v)
	case TexSlateObsidian:
		return tsltEvalObsidian(p, u, v)
	case TexSlateTiles:
		return tsltEvalTiles(p, u, v)
	default:
		return tsltEvalCleaved(p, u, v)
	}
}

// tsltEvalCleaved synthesizes dark metamorphic cleaved slate rock with stepped flat
// fracture shelves, crisp flaky cleavage edges, mica flecks, and pale quartz veins.
func tsltEvalCleaved(p tsltParams, u, v float64) tsltSample {
	warpX := tsltFBM2D(u, v, p.scale, 3, 0.52, p.seed+101)
	warpY := tsltFBM2D(u, v, p.scale, 3, 0.52, p.seed+211)
	warpAmt := 0.042 * (1.1 - 0.35*p.sharpness)
	wu := tsltWrap01(u + (warpX*2.0-1.0)*warpAmt)
	wv := tsltWrap01(v + (warpY*2.0-1.0)*warpAmt)

	// Horizontally elongated Voronoi fracture plates for metamorphic foliation.
	nx := max(2, p.scale)
	ny := max(2, p.scale+p.scale/2)
	d1, d2, cellID := tsltAnisoVoronoi2D(wu, wv, nx, ny, p.seed+307)
	edgeDist := d2 - d1
	crackW := tsltLerp(0.13, 0.045, p.sharpness)
	bevelW := tsltLerp(0.28, 0.11, p.sharpness)
	crackMask := 1.0 - tsltSmoothstep(0.0, crackW, edgeDist)
	bevel := tsltSmoothstep(crackW, bevelW, edgeDist)

	// Secondary flaky sub-cleavage ledges.
	d1S, d2S, cellIDS := tsltAnisoVoronoi2D(wu, wv, nx*2, ny*2, p.seed+419)
	subCrack := 1.0 - tsltSmoothstep(0.0, crackW*0.8, d2S-d1S)

	// Stepped flat fracture shelves via smooth terrace quantization.
	macroField := tsltAnisoFBM2D(wu, wv, p.scale, p.scale*2, 4, 0.52, p.seed+523)
	stepped := tsltTerrace(0.55*cellID+0.45*macroField, 5.0, p.sharpness)
	fineFlake := tsltAnisoFBM2D(u, v, p.scale*3, p.scale*6, 3, 0.55, p.seed+617)
	micaFleck := tsltAnisoNoise2D(u, v, p.scale*8, p.scale*8, p.seed+709)

	// Pale quartz mineral veins following warped ridged fractures.
	veinWarp := tsltFBM2D(u, v, max(2, p.scale/2), 3, 0.55, p.seed+811)
	vu := tsltWrap01(u + (veinWarp-0.5)*0.12)
	vv := tsltWrap01(v + (warpX-0.5)*0.09)
	veinField := tsltAnisoNoise2D(vu, vv, max(2, p.scale), max(2, p.scale), p.seed+919)
	veinRidge := 1.0 - math.Abs(2.0*veinField-1.0)
	veinMask := math.Pow(tsltClamp01(veinRidge), tsltLerp(18.0, 34.0, p.sharpness))
	veinGate := tsltSmoothstep(0.42, 0.72, tsltFBM2D(u, v, max(2, p.scale/2), 2, 0.5, p.seed+1021))
	veinMask *= veinGate

	// Heightmap: flat stepped shelves with crisp flaky drop-offs and recessed crevices.
	height := 0.24 + 0.62*stepped + 0.08*(cellIDS-0.5) + 0.06*(fineFlake-0.5)
	height = height*(0.30+0.70*bevel) - 0.36*crackMask - 0.14*subCrack + 0.03*veinMask
	height = tsltClamp01(height)

	// Shelf vs crevice mask.
	mask := tsltClamp01((1.0 - crackMask*0.92 - subCrack*0.42) * (0.35 + 0.65*bevel))

	// Albedo: deep blue-gray slate tones, crisp flaky rim highlight, quartz veins, crevice AO.
	creviceCol := tsltScaleRGB(p.color2, 0.32)
	quartzCol := tsltMixRGB(p.color1, tsltRGB{0.82, 0.85, 0.89}, 0.78)
	rimCol := tsltMixRGB(p.color1, tsltRGB{0.72, 0.78, 0.84}, 0.26)

	col := tsltMixRGB(p.color2, p.color1, tsltSmoothstep(0.15, 0.85, 0.65*stepped+0.35*cellID))
	col = tsltMixRGB(col, rimCol, (1.0-bevel)*0.34*(1.0-crackMask))
	col = tsltMixRGB(col, tsltScaleRGB(col, 1.18), tsltSmoothstep(0.76, 0.96, micaFleck)*0.35)
	col = tsltMixRGB(col, quartzCol, tsltClamp01(veinMask*0.85))
	col = tsltMixRGB(col, creviceCol, tsltClamp01(crackMask*0.90+subCrack*0.40))

	// Roughness: satin cleaved slate (~0.55), smoother quartz veins (~0.36), rough crevices (~0.90).
	rough := 0.55 + (fineFlake-0.5)*0.09 - (stepped-0.5)*0.06
	rough = tsltLerp(rough, 0.36, tsltClamp01(veinMask*0.85))
	rough = tsltLerp(rough, 0.90, tsltClamp01(1.0-mask))
	rough = tsltClamp01(rough)

	return tsltSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		mask:      mask,
	}
}

// tsltEvalBasalt synthesizes Giant's-Causeway hexagonal volcanic basalt columns packed
// seamlessly with varied column heights, crisp faceted bevel tops, and dark joints.
func tsltEvalBasalt(p tsltParams, u, v float64) tsltSample {
	// Subtle volcanic warp that shrinks as sharpness rises so hexagons stay crisp.
	warpX := tsltFBM2D(u, v, p.scale, 2, 0.5, p.seed+2111)
	warpY := tsltFBM2D(u, v, p.scale, 2, 0.5, p.seed+2207)
	warpAmt := 0.014 * (1.15 - 0.65*p.sharpness)
	wu := tsltWrap01(u + (warpX*2.0-1.0)*warpAmt)
	wv := tsltWrap01(v + (warpY*2.0-1.0)*warpAmt)

	nx := p.scale
	ny := p.scale
	if ny%2 != 0 {
		ny++
	}
	jitter := tsltLerp(0.20, 0.07, p.sharpness)
	d1, d2, cellID, relX, relY := tsltHexVoronoi2D(wu, wv, nx, ny, jitter, p.seed+2309)

	edgeDist := d2 - d1
	jointW := tsltLerp(0.11, 0.04, p.sharpness)
	bevelW := tsltLerp(0.26, 0.11, p.sharpness)
	jointMask := 1.0 - tsltSmoothstep(0.0, jointW, edgeDist)
	bevel := tsltSmoothstep(jointW, bevelW, edgeDist)

	// Varied stepped column heights with subtle per-column facet tilt and volcanic micro-pitting.
	colStep := 0.32 + 0.58*cellID
	tiltX := (tsltHash1F(int(cellID*9973), p.seed+2411)*2.0 - 1.0) * 0.09
	tiltY := (tsltHash1F(int(cellID*7919), p.seed+2503)*2.0 - 1.0) * 0.09
	microPit := tsltFBM2D(u, v, p.scale*4, 3, 0.55, p.seed+2609)

	topHeight := tsltClamp01(colStep + relX*tiltX + relY*tiltY + (microPit-0.5)*0.07)
	height := tsltClamp01(topHeight * (0.18 + 0.82*bevel) * (1.0 - 0.90*jointMask))
	mask := tsltClamp01((1.0 - jointMask) * (0.30 + 0.70*bevel))

	// Albedo: dark volcanic basalt columns with faceted rim highlight and deep inter-column AO.
	creviceCol := tsltScaleRGB(p.color2, 0.25)
	rimCol := tsltMixRGB(p.color1, tsltRGB{0.68, 0.72, 0.78}, 0.30)
	rimLight := tsltClamp01(0.5 - relY*0.85 - relX*0.35)

	col := tsltMixRGB(p.color2, p.color1, 0.20+0.80*cellID)
	col = tsltMixRGB(col, rimCol, (1.0-bevel)*0.50*rimLight+tsltSmoothstep(0.68, 0.94, topHeight)*0.22)
	col = tsltMixRGB(col, tsltScaleRGB(col, 0.85), tsltSmoothstep(0.68, 0.95, 1.0-microPit)*0.28)
	col = tsltMixRGB(col, creviceCol, tsltClamp01(jointMask*0.94+(1.0-bevel)*0.24))

	// Roughness: matte volcanic basalt tops (~0.62), rough pitted joints (~0.92).
	rough := 0.62 + (0.5-microPit)*0.12 + (1.0-cellID)*0.06
	rough = tsltLerp(rough, 0.92, tsltClamp01(jointMask+(1.0-bevel)*0.35))
	rough = tsltClamp01(rough)

	return tsltSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		mask:      mask,
	}
}

// tsltEvalShale synthesizes finely laminated horizontal brittle dark shale cliff strata
// with sharp shadow ledges and sparse vertical cross-fractures.
func tsltEvalShale(p tsltParams, u, v float64) tsltSample {
	// Gentle horizontal bedding undulations.
	foldCoarse := tsltAnisoNoise2D(u, v, max(2, p.scale), max(2, p.scale/2), p.seed+3109)
	foldFine := tsltFBM2D(u, v, p.scale, 3, 0.50, p.seed+3203)
	foldAmp := 0.040 * (1.15 - 0.45*p.sharpness)
	wv := tsltWrap01(v + ((foldCoarse*0.65+foldFine*0.35)*2.0-1.0)*foldAmp)

	// Fine laminated horizontal shale beds.
	bandCount := max(4, p.scale*4)
	bandPos := wv * float64(bandCount)
	bIdx := int(math.Floor(bandPos))
	bFrac := bandPos - float64(bIdx)
	b0 := tsltHash1F(tsltMod(bIdx, bandCount), p.seed+3307)
	b1 := tsltHash1F(tsltMod(bIdx+1, bandCount), p.seed+3307)

	// Sharp shadow ledges at the top/bottom edges of each thin shale lamina.
	edgeWidth := tsltLerp(0.18, 0.04, p.sharpness)
	bedBlend := tsltSmoothstep(0.0, edgeWidth, bFrac)
	bedHeight := tsltLerp(b0, b1, 1.0-bedBlend)

	// Under-ledge shadow crease right beneath each overhanging lamina.
	seamMask := 1.0 - tsltSmoothstep(0.0, tsltLerp(0.20, 0.06, p.sharpness), bFrac)
	seamMask *= 0.50 + 0.50*tsltHash1F(tsltMod(bIdx, bandCount), p.seed+3413)
	ledgeShadow := (1.0 - tsltSmoothstep(0.0, tsltLerp(0.35, 0.14, p.sharpness), bFrac)) * tsltClamp01(0.35+0.65*(b0-b1+0.5))

	// Brittle horizontal micro-striations and sparse vertical cross-fractures.
	laminaGrain := tsltAnisoNoise2D(u, wv, p.scale*2, bandCount*2, p.seed+3511)
	vertCrackRaw := tsltRidgedAnisoFBM2D(u, v, p.scale*2, max(2, p.scale/2), 3, 0.52, p.seed+3607)
	vertCrack := math.Pow(tsltClamp01(vertCrackRaw), tsltLerp(5.5, 3.0, p.sharpness))

	stratum := tsltClamp01(0.55*bedHeight + 0.30*laminaGrain + 0.15*foldFine)
	height := tsltClamp01(0.26 + 0.62*stratum - 0.36*seamMask - 0.28*vertCrack)
	mask := tsltClamp01(1.0 - tsltClamp01(seamMask*0.92+vertCrack*0.85))

	// Albedo: dark charcoal/slate laminated bands with crisp bright upper lip and dark shadow ledges.
	creviceCol := tsltScaleRGB(p.color2, 0.24)
	lipCol := tsltMixRGB(p.color1, tsltRGB{0.70, 0.73, 0.76}, 0.28)
	upperLip := tsltSmoothstep(0.75, 0.96, bFrac) * (1.0 - vertCrack)

	col := tsltMixRGB(p.color2, p.color1, tsltSmoothstep(0.18, 0.84, stratum))
	col = tsltMixRGB(col, lipCol, upperLip*0.32)
	col = tsltScaleRGB(col, 1.0-0.42*ledgeShadow)
	col = tsltMixRGB(col, creviceCol, tsltClamp01(seamMask*0.86+vertCrack*0.82))

	// Roughness: brittle laminated shale (~0.64), dusty bedding crevices (~0.92).
	rough := 0.64 + (0.5-laminaGrain)*0.10
	rough = tsltLerp(rough, 0.92, tsltClamp01(1.0-mask))
	rough = tsltClamp01(rough)

	return tsltSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		mask:      mask,
	}
}

// tsltEvalObsidian synthesizes glossy volcanic black obsidian glass-rock with
// conchoidal curved ripple fracture bands and razor-sharp specular sheen.
func tsltEvalObsidian(p tsltParams, u, v float64) tsltSample {
	// Smooth glassy flow warp.
	warpX := tsltFBM2D(u, v, max(2, p.scale), 3, 0.48, p.seed+4111)
	warpY := tsltFBM2D(u, v, max(2, p.scale), 3, 0.48, p.seed+4201)
	warpAmt := 0.032 * (1.15 - 0.40*p.sharpness)
	wu := tsltWrap01(u + (warpX*2.0-1.0)*warpAmt)
	wv := tsltWrap01(v + (warpY*2.0-1.0)*warpAmt)

	// Conchoidal fracture lobes via periodic Voronoi cells.
	d1, d2, cellID := tsltAnisoVoronoi2D(wu, wv, p.scale, p.scale, p.seed+4327)
	edgeDist := d2 - d1
	crackW := tsltLerp(0.09, 0.032, p.sharpness)
	crackMask := 1.0 - tsltSmoothstep(0.0, crackW, edgeDist)
	edgeRim := tsltSmoothstep(crackW*0.5, crackW*2.8, edgeDist)

	// Curved conchoidal ripple bands radiating across each fracture shell.
	rippleFreq := tsltLerp(10.0, 22.0, p.sharpness)
	ripplePhase := d1*rippleFreq + cellID*6.2831853 + (warpX-0.5)*1.4
	rippleSin := 0.5 + 0.5*math.Sin(ripplePhase)
	// Sharpen conchoidal wave crests for glassy scalloped fracture steps.
	rippleCrest := math.Pow(rippleSin, tsltLerp(1.2, 2.8, p.sharpness))

	// Subtle volcanic flow banding inside the glass.
	flowBand := tsltAnisoFBM2D(wu, wv, p.scale, p.scale*2, 3, 0.45, p.seed+4421)

	// Concave/convex shell elevation with conchoidal ripples and razor-sharp fracture ridges.
	shellBowl := tsltClamp01(0.32 + 0.44*cellID + 0.24*(1.0-tsltClamp01(d1*1.15)))
	height := tsltClamp01(shellBowl*0.78 + rippleCrest*0.18 + (1.0-edgeRim)*0.08 - crackMask*0.42)
	mask := tsltClamp01(1.0 - crackMask*0.95)

	// Albedo: deep volcanic obsidian black with subtle violet/slate flow sheen and razor-sharp highlights.
	creviceCol := tsltScaleRGB(p.color2, 0.20)
	sheenCol := tsltMixRGB(p.color1, tsltRGB{0.58, 0.62, 0.72}, 0.42)

	col := tsltMixRGB(p.color2, p.color1, tsltClamp01(0.25+0.55*flowBand+0.20*cellID))
	// Razor-sharp specular highlight glint on conchoidal ripple crests and fracture rims.
	glint := math.Pow(rippleCrest, 3.0)*0.45 + (1.0-edgeRim)*(1.0-crackMask)*0.35
	col = tsltMixRGB(col, sheenCol, tsltClamp01(glint))
	col = tsltMixRGB(col, creviceCol, tsltClamp01(crackMask*0.92))

	// Roughness: glossy conchoidal obsidian (~0.18), rough fractured micro-chipped crevices (~0.84).
	rough := 0.18 + (1.0-rippleCrest)*0.04 + (0.5-flowBand)*0.03
	rough = tsltLerp(rough, 0.84, tsltClamp01(crackMask*0.95+(1.0-edgeRim)*0.22))
	rough = tsltClamp01(rough)

	return tsltSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		mask:      mask,
	}
}

// tsltEvalTiles synthesizes architectural dark-slate split-face patio/hearth tiles
// with subtle cleaved height relief and thin recessed mortar joints.
func tsltEvalTiles(p tsltParams, u, v float64) tsltSample {
	cols := p.scale
	rows := p.scale
	if rows%2 != 0 {
		rows++
	}

	// Subtle hand-split wobble along tile edges (reduced at high sharpness).
	wobbleU := (tsltFBM2D(u, v, cols*2, 2, 0.5, p.seed+5101) - 0.5) * 0.012 * (1.2 - 0.5*p.sharpness)
	wobbleV := (tsltFBM2D(u, v, rows*2, 2, 0.5, p.seed+5209) - 0.5) * 0.012 * (1.2 - 0.5*p.sharpness)
	wu := tsltWrap01(u + wobbleU)
	wv := tsltWrap01(v + wobbleV)

	// Staggered running-bond tile coordinates.
	ty := wv * float64(rows)
	rowIdx := int(math.Floor(ty))
	fy := ty - float64(rowIdx)
	rowWrap := tsltMod(rowIdx, rows)

	rowShift := 0.0
	if rowWrap%2 == 1 {
		rowShift = 0.5
	}
	tx := wu*float64(cols) + rowShift
	colIdx := int(math.Floor(tx))
	fx := tx - float64(colIdx)
	colWrap := tsltMod(colIdx, cols)

	// Per-tile deterministic ID and tone variation.
	tileID := tsltHash2F(colWrap, rowWrap, p.seed+5309)
	tileTone := tsltHash2F(colWrap, rowWrap, p.seed+5413)

	// Distance to nearest mortar joint in tile-local space [0, 0.5].
	dx := math.Min(fx, 1.0-fx)
	dy := math.Min(fy, 1.0-fy)
	edgeDist := math.Min(dx, dy)

	jointHalf := tsltLerp(0.055, 0.022, p.sharpness)
	bevelW := jointHalf + tsltLerp(0.08, 0.032, p.sharpness)
	mortarMask := 1.0 - tsltSmoothstep(jointHalf*0.65, jointHalf*1.25, edgeDist)
	bevel := tsltSmoothstep(jointHalf, bevelW, edgeDist)

	// Subtle split-face cleaved terrace relief across each slate tile.
	cleaveRaw := tsltAnisoFBM2D(u, v, cols*2, rows*3, 3, 0.52, p.seed+5519)
	cleaveStep := tsltTerrace(cleaveRaw, 4.0, p.sharpness*0.75)
	fineGrain := tsltFBM2D(u, v, cols*4, 3, 0.55, p.seed+5623)

	tileElev := 0.54 + 0.18*tileID + 0.22*(cleaveStep-0.5) + 0.06*(fineGrain-0.5)
	height := tsltClamp01(tileElev*(0.30+0.70*bevel)*(1.0-0.82*mortarMask) + 0.08*mortarMask*fineGrain)
	mask := tsltClamp01((1.0 - mortarMask) * (0.35 + 0.65*bevel))

	// Albedo: architectural split-face dark slate tiles with thin dark mortar joints.
	mortarCol := tsltScaleRGB(p.color2, 0.42)
	rimCol := tsltMixRGB(p.color1, tsltRGB{0.72, 0.76, 0.82}, 0.24)

	col := tsltMixRGB(p.color2, p.color1, 0.18+0.82*tileTone)
	col = tsltScaleRGB(col, 0.90+0.20*cleaveStep+0.06*(fineGrain-0.5))
	col = tsltMixRGB(col, rimCol, (1.0-bevel)*(1.0-mortarMask)*0.28)
	col = tsltMixRGB(col, mortarCol, tsltClamp01(mortarMask*0.92))

	// Roughness: satin split-face slate (~0.52), rough recessed mortar (~0.90).
	rough := 0.52 + (0.5-cleaveStep)*0.08 + (fineGrain-0.5)*0.06
	rough = tsltLerp(rough, 0.90, tsltClamp01(mortarMask*0.95+(1.0-bevel)*0.18))
	rough = tsltClamp01(rough)

	return tsltSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		mask:      mask,
	}
}

// tsltTerrace quantizes x in [0, 1] into smooth stepped cleavage terraces controlled by sharpness.
func tsltTerrace(x, steps, sharpness float64) float64 {
	x = tsltClamp01(x)
	scaled := x * steps
	idx := math.Floor(scaled)
	frac := scaled - idx
	halfW := tsltLerp(0.45, 0.08, sharpness)
	t := tsltSmoothstep(0.5-halfW, 0.5+halfW, frac)
	return tsltClamp01((idx + t) / steps)
}

// tsltFBM2D evaluates strictly 2D-periodic fractional Brownian motion in [0, 1].
func tsltFBM2D(u, v float64, basePeriod, octaves int, persistence float64, seed int64) float64 {
	return tsltAnisoFBM2D(u, v, basePeriod, basePeriod, octaves, persistence, seed)
}

// tsltAnisoFBM2D evaluates strictly 2D-periodic anisotropic fBm in [0, 1].
func tsltAnisoFBM2D(u, v float64, periodX, periodY, octaves int, persistence float64, seed int64) float64 {
	sum := 0.0
	amp := 1.0
	norm := 0.0
	px := max(1, periodX)
	py := max(1, periodY)
	for oct := range octaves {
		n := tsltAnisoNoise2D(u, v, px, py, seed+int64(oct)*7919)
		sum += amp * n
		norm += amp
		amp *= persistence
		px *= 2
		py *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

// tsltRidgedAnisoFBM2D evaluates strictly 2D-periodic anisotropic ridged multifractal noise in [0, 1].
func tsltRidgedAnisoFBM2D(u, v float64, periodX, periodY, octaves int, persistence float64, seed int64) float64 {
	sum := 0.0
	amp := 1.0
	norm := 0.0
	px := max(1, periodX)
	py := max(1, periodY)
	for oct := range octaves {
		n := tsltAnisoNoise2D(u, v, px, py, seed+int64(oct)*6271)
		r := 1.0 - math.Abs(2.0*n-1.0)
		sum += amp * r * r
		norm += amp
		amp *= persistence
		px *= 2
		py *= 2
	}
	if norm == 0 {
		return 0.0
	}
	return sum / norm
}

// tsltAnisoNoise2D evaluates strictly 2D-periodic quintic-interpolated value noise in [0, 1].
func tsltAnisoNoise2D(u, v float64, periodX, periodY int, seed int64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	x := u * float64(periodX)
	y := v * float64(periodY)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	sx := tsltFade(fx)
	sy := tsltFade(fy)

	x0 := tsltMod(ix, periodX)
	x1 := tsltMod(ix+1, periodX)
	y0 := tsltMod(iy, periodY)
	y1 := tsltMod(iy+1, periodY)

	n00 := tsltHash2F(x0, y0, seed)
	n10 := tsltHash2F(x1, y0, seed)
	n01 := tsltHash2F(x0, y1, seed)
	n11 := tsltHash2F(x1, y1, seed)

	nx0 := tsltLerp(n00, n10, sx)
	nx1 := tsltLerp(n01, n11, sx)
	return tsltLerp(nx0, nx1, sy)
}

// tsltAnisoVoronoi2D evaluates strictly 2D-periodic anisotropic Voronoi F1, F2 distances and nearest cell hash.
func tsltAnisoVoronoi2D(u, v float64, periodX, periodY int, seed int64) (d1, d2, cellID float64) {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	x := u * float64(periodX)
	y := v * float64(periodY)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	d1 = 1e9
	d2 = 1e9
	for dy := -1; dy <= 1; dy++ {
		cy := tsltMod(iy+dy, periodY)
		for dx := -1; dx <= 1; dx++ {
			cx := tsltMod(ix+dx, periodX)
			ox := tsltHash2F(cx, cy, seed+17)
			oy := tsltHash2F(cx, cy, seed+53)
			px := float64(dx) + ox - fx
			py := float64(dy) + oy - fy
			dist := math.Hypot(px, py)
			if dist < d1 {
				d2 = d1
				d1 = dist
				cellID = tsltHash2F(cx, cy, seed+97)
			} else if dist < d2 {
				d2 = dist
			}
		}
	}
	return d1, d2, cellID
}

// tsltHexVoronoi2D evaluates a strictly 2D-periodic staggered hexagonal Voronoi lattice.
// ny must be even so the half-cell row stagger wraps seamlessly across v=0 and v=1.
func tsltHexVoronoi2D(u, v float64, nx, ny int, jitter float64, seed int64) (d1, d2, cellID, relX, relY float64) {
	if nx < 1 {
		nx = 1
	}
	if ny < 2 {
		ny = 2
	}
	if ny%2 != 0 {
		ny++
	}
	x := u*float64(nx) + 0.5
	y := v*float64(ny) + 0.5
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	d1 = 1e9
	d2 = 1e9
	for dy := -1; dy <= 1; dy++ {
		row := iy + dy
		cy := tsltMod(row, ny)
		rowShift := 0.0
		if cy%2 == 1 {
			rowShift = 0.5
		}
		for dx := -2; dx <= 2; dx++ {
			cx := tsltMod(ix+dx, nx)
			ox := 0.5 + (tsltHash2F(cx, cy, seed+29)*2.0-1.0)*jitter
			oy := 0.5 + (tsltHash2F(cx, cy, seed+67)*2.0-1.0)*jitter
			px := float64(dx) + rowShift + ox - fx
			py := float64(dy) + oy - fy
			dist := math.Hypot(px, py)
			if dist < d1 {
				d2 = d1
				d1 = dist
				cellID = tsltHash2F(cx, cy, seed+113)
				relX = -px
				relY = -py
			} else if dist < d2 {
				d2 = dist
			}
		}
	}
	return d1, d2, cellID, relX, relY
}

func tsltSeamMAE(img *image.NRGBA) (horiz, vert float64) {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}

	hSum := 0.0
	for y := range h {
		oL := y * img.Stride
		oR := oL + (w-1)*4
		hSum += math.Abs(float64(img.Pix[oL+0])-float64(img.Pix[oR+0])) / 255.0
		hSum += math.Abs(float64(img.Pix[oL+1])-float64(img.Pix[oR+1])) / 255.0
		hSum += math.Abs(float64(img.Pix[oL+2])-float64(img.Pix[oR+2])) / 255.0
	}
	horiz = hSum / float64(h*3)

	vSum := 0.0
	topRow := 0
	botRow := (h - 1) * img.Stride
	for x := range w {
		oT := topRow + x*4
		oB := botRow + x*4
		vSum += math.Abs(float64(img.Pix[oT+0])-float64(img.Pix[oB+0])) / 255.0
		vSum += math.Abs(float64(img.Pix[oT+1])-float64(img.Pix[oB+1])) / 255.0
		vSum += math.Abs(float64(img.Pix[oT+2])-float64(img.Pix[oB+2])) / 255.0
	}
	vert = vSum / float64(w*3)
	return horiz, vert
}

func tsltParseHexColor(raw string) (tsltRGB, string, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return tsltRGB{}, "", fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tsltRGB{}, "", fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r := float64((v>>16)&0xFF) / 255.0
	g := float64((v>>8)&0xFF) / 255.0
	b := float64(v&0xFF) / 255.0
	return tsltRGB{r, g, b}, "#" + strings.ToUpper(s), nil
}

func tsltHash1F(x int, seed int64) float64 {
	return tsltHash2F(x, 0, seed)
}

func tsltHash2F(x, y int, seed int64) float64 {
	h := uint64(x)*0x9E3779B185EBCA87 ^ uint64(y)*0xC2B2AE3D27D4EB4F ^ uint64(seed)*0x165667B19E3779F9
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return float64(h>>11) / float64(uint64(1)<<53)
}

func tsltFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tsltSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tsltClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tsltLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tsltMixRGB(a, b tsltRGB, t float64) tsltRGB {
	t = tsltClamp01(t)
	return tsltRGB{
		tsltLerp(a[0], b[0], t),
		tsltLerp(a[1], b[1], t),
		tsltLerp(a[2], b[2], t),
	}
}

func tsltScaleRGB(a tsltRGB, s float64) tsltRGB {
	return tsltRGB{
		tsltClamp01(a[0] * s),
		tsltClamp01(a[1] * s),
		tsltClamp01(a[2] * s),
	}
}

func tsltClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tsltWrap01(v float64) float64 {
	v -= math.Floor(v)
	if v >= 1.0 {
		return 0.0
	}
	return v
}

func tsltMod(a, m int) int {
	if m <= 0 {
		return 0
	}
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tsltQuantizeU8(v float64) uint8 {
	v = tsltClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tsltRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
