package mediatexpixelscale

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

// Supported parquet layout patterns for GenerateTexParquet and GenerateTexParquetFile.
const (
	TexParquetPatternVersailles  = "versailles"
	TexParquetPatternHerringbone = "herringbone"
	TexParquetPatternBasketweave = "basketweave"
	TexParquetPatternChevron     = "chevron"
	TexParquetPatternStar        = "star"
)

// Supported output channel modes for GenerateTexParquet and GenerateTexParquetFile.
const (
	TexParquetModeAlbedo    = "albedo"
	TexParquetModeHeight    = "height"
	TexParquetModeRoughness = "roughness"
	TexParquetModeMask      = "mask"
)

// Parameter bounds and defaults for GenerateTexParquet and GenerateTexParquetFile.
const (
	DefaultTexParquetWidth    = 512
	DefaultTexParquetHeight   = 512
	MinTexParquetDim          = 16
	MaxTexParquetDim          = 4096
	DefaultTexParquetPattern  = TexParquetPatternVersailles
	DefaultTexParquetMode     = TexParquetModeAlbedo
	DefaultTexParquetScale    = 4
	MinTexParquetScale        = 1
	MaxTexParquetScale        = 32
	DefaultTexParquetGap      = 0.015
	MinTexParquetGap          = 0.005
	MaxTexParquetGap          = 0.08
	DefaultTexParquetGloss    = 0.65
	MinTexParquetGloss        = 0.0
	MaxTexParquetGloss        = 1.0
	DefaultTexParquetColor1   = "#B8844E"
	DefaultTexParquetColor2   = "#6E4427"
	DefaultTexParquetGapColor = "#24160D"
	DefaultTexParquetSeed     = int64(1)
)

// TexParquetOptions configures procedural seamless hardwood parquet PBR texture synthesis.
type TexParquetOptions struct {
	Width        int
	Height       int
	Pattern      string
	Mode         string
	Scale        int
	Gap          float64
	Gloss        float64
	Color1       string
	Color2       string
	GapColor     string
	Seed         int64
	OutHeight    string
	OutRoughness string
	OutMask      string
}

// DefaultTexParquetOptions returns TexParquetOptions populated with defaults
// (512x512 Versailles albedo parquet with warm oak and dark walnut contrast).
func DefaultTexParquetOptions() TexParquetOptions {
	return TexParquetOptions{
		Width:    DefaultTexParquetWidth,
		Height:   DefaultTexParquetHeight,
		Pattern:  DefaultTexParquetPattern,
		Mode:     DefaultTexParquetMode,
		Scale:    DefaultTexParquetScale,
		Gap:      DefaultTexParquetGap,
		Gloss:    DefaultTexParquetGloss,
		Color1:   DefaultTexParquetColor1,
		Color2:   DefaultTexParquetColor2,
		GapColor: DefaultTexParquetGapColor,
		Seed:     DefaultTexParquetSeed,
	}
}

// TexParquetMaps holds all four PBR maps synthesized in a single pass.
type TexParquetMaps struct {
	Albedo    *image.NRGBA
	Height    *image.NRGBA
	Roughness *image.NRGBA
	Mask      *image.NRGBA
}

// TexParquetReport summarizes a synthesized hardwood parquet texture or PBR map set.
type TexParquetReport struct {
	Output        string  `json:"output,omitempty"`
	HeightOutput  string  `json:"heightOutput,omitempty"`
	RoughOutput   string  `json:"roughnessOutput,omitempty"`
	MaskOutput    string  `json:"maskOutput,omitempty"`
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	Pattern       string  `json:"pattern"`
	Mode          string  `json:"mode"`
	Scale         int     `json:"scale"`
	Gap           float64 `json:"gap"`
	Gloss         float64 `json:"gloss"`
	Color1        string  `json:"color1"`
	Color2        string  `json:"color2"`
	GapColor      string  `json:"gapColor"`
	Seed          int64   `json:"seed"`
	MeanLuminance float64 `json:"meanLuminance"`
	MeanRoughness float64 `json:"meanRoughness"`
	SeamCoverage  float64 `json:"seamCoverage"`
}

// ListTexParquetPatterns returns all supported parquet patterns in canonical order.
func ListTexParquetPatterns() []string {
	return []string{
		TexParquetPatternVersailles,
		TexParquetPatternHerringbone,
		TexParquetPatternBasketweave,
		TexParquetPatternChevron,
		TexParquetPatternStar,
	}
}

// ParseTexParquetPattern validates and normalizes a parquet pattern name.
func ParseTexParquetPattern(raw string) (string, error) {
	p := strings.ToLower(strings.TrimSpace(raw))
	if p == "" {
		return DefaultTexParquetPattern, nil
	}
	switch p {
	case TexParquetPatternVersailles,
		TexParquetPatternHerringbone,
		TexParquetPatternBasketweave,
		TexParquetPatternChevron,
		TexParquetPatternStar:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex parquet pattern %q (want %s)", raw, strings.Join(ListTexParquetPatterns(), ", "))
	}
}

// ListTexParquetModes returns all supported parquet output modes in canonical order.
func ListTexParquetModes() []string {
	return []string{
		TexParquetModeAlbedo,
		TexParquetModeHeight,
		TexParquetModeRoughness,
		TexParquetModeMask,
	}
}

// ParseTexParquetMode validates and normalizes a parquet output mode name.
func ParseTexParquetMode(raw string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(raw))
	if m == "" {
		return DefaultTexParquetMode, nil
	}
	switch m {
	case TexParquetModeAlbedo,
		TexParquetModeHeight,
		TexParquetModeRoughness,
		TexParquetModeMask:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex parquet mode %q (want %s)", raw, strings.Join(ListTexParquetModes(), ", "))
	}
}

type tpqtRGB struct {
	r, g, b float64
}

type tpqtParams struct {
	width       int
	height      int
	pattern     string
	mode        string
	scale       int
	gap         float64
	gloss       float64
	color1Hex   string
	color2Hex   string
	gapColorHex string
	color1      tpqtRGB
	color2      tpqtRGB
	gapColor    tpqtRGB
	seed        int64
}

// tpqtCell describes the parquet wood piece at a given UV point.
// edgeDist is the Euclidean distance to the nearest joint centerline in tile units.
// grainU runs along the piece's true local length axis; grainV runs across its width.
type tpqtCell struct {
	pieceID  uint64
	grainU   float64
	grainV   float64
	edgeDist float64
	accent   float64
	elevBias float64
}

func tpqtNormalizeOptions(opts TexParquetOptions) (tpqtParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexParquetWidth
	}
	if w < MinTexParquetDim || w > MaxTexParquetDim {
		return tpqtParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexParquetDim, MaxTexParquetDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexParquetHeight
	}
	if h < MinTexParquetDim || h > MaxTexParquetDim {
		return tpqtParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexParquetDim, MaxTexParquetDim, h)
	}

	pattern, err := ParseTexParquetPattern(opts.Pattern)
	if err != nil {
		return tpqtParams{}, fmt.Errorf("media: %w", err)
	}

	mode, err := ParseTexParquetMode(opts.Mode)
	if err != nil {
		return tpqtParams{}, fmt.Errorf("media: %w", err)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexParquetScale
	}
	if scale < MinTexParquetScale || scale > MaxTexParquetScale {
		return tpqtParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexParquetScale, MaxTexParquetScale, scale)
	}

	gap := opts.Gap
	if gap == 0 {
		gap = DefaultTexParquetGap
	}
	if math.IsNaN(gap) || math.IsInf(gap, 0) || gap < MinTexParquetGap || gap > MaxTexParquetGap {
		return tpqtParams{}, fmt.Errorf("media: gap must be between %g and %g, got %v", MinTexParquetGap, MaxTexParquetGap, gap)
	}

	if math.IsNaN(opts.Gloss) || math.IsInf(opts.Gloss, 0) || opts.Gloss < MinTexParquetGloss || opts.Gloss > MaxTexParquetGloss {
		return tpqtParams{}, fmt.Errorf("media: gloss must be between %g and %g, got %v", MinTexParquetGloss, MaxTexParquetGloss, opts.Gloss)
	}

	c1Hex := strings.TrimSpace(opts.Color1)
	if c1Hex == "" {
		c1Hex = DefaultTexParquetColor1
	}
	c1, c1Norm, err := tpqtParseHexRGB(c1Hex)
	if err != nil {
		return tpqtParams{}, diag.Usagef("-color1: %v", err)
	}

	c2Hex := strings.TrimSpace(opts.Color2)
	if c2Hex == "" {
		c2Hex = DefaultTexParquetColor2
	}
	c2, c2Norm, err := tpqtParseHexRGB(c2Hex)
	if err != nil {
		return tpqtParams{}, diag.Usagef("-color2: %v", err)
	}

	gapHex := strings.TrimSpace(opts.GapColor)
	if gapHex == "" {
		gapHex = DefaultTexParquetGapColor
	}
	gc, gapNorm, err := tpqtParseHexRGB(gapHex)
	if err != nil {
		return tpqtParams{}, diag.Usagef("-gap-color: %v", err)
	}

	return tpqtParams{
		width:       w,
		height:      h,
		pattern:     pattern,
		mode:        mode,
		scale:       scale,
		gap:         gap,
		gloss:       opts.Gloss,
		color1Hex:   c1Norm,
		color2Hex:   c2Norm,
		gapColorHex: gapNorm,
		color1:      c1,
		color2:      c2,
		gapColor:    gc,
		seed:        opts.Seed,
	}, nil
}

// GenerateTexParquet synthesizes a seamless procedural hardwood parquet texture
// for the requested primary mode (albedo, height, roughness, or mask).
func GenerateTexParquet(opts TexParquetOptions) (*image.NRGBA, TexParquetReport, error) {
	p, err := tpqtNormalizeOptions(opts)
	if err != nil {
		return nil, TexParquetReport{}, err
	}
	needAlbedo := p.mode == TexParquetModeAlbedo
	needHeight := p.mode == TexParquetModeHeight
	needRough := p.mode == TexParquetModeRoughness
	needMask := p.mode == TexParquetModeMask

	maps, report := tpqtSynthesize(p, needAlbedo, needHeight, needRough, needMask)
	switch p.mode {
	case TexParquetModeHeight:
		return maps.Height, report, nil
	case TexParquetModeRoughness:
		return maps.Roughness, report, nil
	case TexParquetModeMask:
		return maps.Mask, report, nil
	default:
		return maps.Albedo, report, nil
	}
}

// GenerateTexParquetSet synthesizes all four PBR maps (albedo, height, roughness, mask)
// in a single deterministic pass.
func GenerateTexParquetSet(opts TexParquetOptions) (TexParquetMaps, TexParquetReport, error) {
	p, err := tpqtNormalizeOptions(opts)
	if err != nil {
		return TexParquetMaps{}, TexParquetReport{}, err
	}
	maps, report := tpqtSynthesize(p, true, true, true, true)
	return maps, report, nil
}

// GenerateTexParquetFile synthesizes a procedural parquet texture and writes the primary
// mode PNG to outPath, plus any optional height, roughness, or mask PNGs configured in opts.
func GenerateTexParquetFile(outPath string, opts TexParquetOptions) (TexParquetReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexParquetReport{}, fmt.Errorf("media: output path is required")
	}
	p, err := tpqtNormalizeOptions(opts)
	if err != nil {
		return TexParquetReport{}, err
	}

	outH := strings.TrimSpace(opts.OutHeight)
	outR := strings.TrimSpace(opts.OutRoughness)
	outM := strings.TrimSpace(opts.OutMask)

	needAlbedo := p.mode == TexParquetModeAlbedo
	needHeight := p.mode == TexParquetModeHeight || outH != ""
	needRough := p.mode == TexParquetModeRoughness || outR != ""
	needMask := p.mode == TexParquetModeMask || outM != ""

	maps, report := tpqtSynthesize(p, needAlbedo, needHeight, needRough, needMask)

	var primary *image.NRGBA
	switch p.mode {
	case TexParquetModeHeight:
		primary = maps.Height
	case TexParquetModeRoughness:
		primary = maps.Roughness
	case TexParquetModeMask:
		primary = maps.Mask
	default:
		primary = maps.Albedo
	}

	if err := tpqtWritePNGFile(outPath, primary); err != nil {
		return TexParquetReport{}, err
	}
	report.Output = outPath

	if outH != "" {
		if err := tpqtWritePNGFile(outH, maps.Height); err != nil {
			return TexParquetReport{}, err
		}
		report.HeightOutput = outH
	}
	if outR != "" {
		if err := tpqtWritePNGFile(outR, maps.Roughness); err != nil {
			return TexParquetReport{}, err
		}
		report.RoughOutput = outR
	}
	if outM != "" {
		if err := tpqtWritePNGFile(outM, maps.Mask); err != nil {
			return TexParquetReport{}, err
		}
		report.MaskOutput = outM
	}

	return report, nil
}

func tpqtWritePNGFile(path string, img *image.NRGBA) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(path, img)
}

func tpqtSynthesize(p tpqtParams, needAlbedo, needHeight, needRough, needMask bool) (TexParquetMaps, TexParquetReport) {
	rect := image.Rect(0, 0, p.width, p.height)
	var maps TexParquetMaps
	if needAlbedo {
		maps.Albedo = image.NewNRGBA(rect)
	}
	if needHeight {
		maps.Height = image.NewNRGBA(rect)
	}
	if needRough {
		maps.Roughness = image.NewNRGBA(rect)
	}
	if needMask {
		maps.Mask = image.NewNRGBA(rect)
	}

	halfGap := p.gap * 0.5
	bevelW := math.Max(halfGap*1.8, 0.012)
	woodBaseRough := tpqtLerp(0.72, 0.14, p.gloss)
	seedMix := uint64(p.seed)*0x9e3779b97f4a7c15 ^ 0x517cc1b727220a95

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)
	scaleF := float64(p.scale)

	var sumLuma, sumRough, sumSeam float64

	for y := 0; y < p.height; y++ {
		v := (float64(y) + 0.5) * invH
		sv := v * scaleF
		for x := 0; x < p.width; x++ {
			u := (float64(x) + 0.5) * invW
			su := u * scaleF

			cell := tpqtSamplePattern(p.pattern, su, sv, p.scale)

			// Deterministic per-piece variation.
			h0 := tpqtHashU64(cell.pieceID ^ seedMix)
			h1 := tpqtHashU64(h0 ^ 0xd6e8feb86659fd93)
			h2 := tpqtHashU64(h1 ^ 0xa0761d6478bd642f)
			stainShift := tpqtHashFloat(h0)
			hueMix := tpqtHashFloat(h0 >> 16)
			grainOffU := tpqtHashFloat(h1)
			grainOffV := tpqtHashFloat(h1 >> 16)
			ringFreq := 0.85 + 0.30*tpqtHashFloat(h2)
			roughJitter := tpqtHashFloat(h2 >> 16)

			// Directional hardwood grain aligned along each piece's true local length axis (grainU).
			gu := cell.grainU*2.4 + grainOffU*17.3
			gv := cell.grainV*14.5*ringFreq + grainOffV*13.7

			warp := tpqtFBM2(gu*0.45, gv*0.25, p.seed)
			ringPhase := gv + warp*2.8 + 0.35*math.Sin(gu*1.7+warp)
			ringWave := 0.5 + 0.5*math.Sin(ringPhase*math.Pi)
			ring := math.Pow(ringWave, 1.6)

			fiber := tpqtFBM2(gu*1.8, gv*5.5, p.seed+101)
			pores := tpqtSmoothstep(0.62, 0.92, tpqtValueNoise2(gu*6.0, gv*18.0, p.seed+211))
			medullary := tpqtSmoothstep(0.75, 0.95, tpqtValueNoise2(gu*12.0, gv*1.8, p.seed+307))

			// Joint seam mask and chamfered bevel profile.
			seamMask := tpqtSmoothstep(halfGap*0.75, halfGap*1.25, cell.edgeDist)
			bevel := tpqtSmoothstep(halfGap, halfGap+bevelW, cell.edgeDist)
			bevelAO := 0.72 + 0.28*bevel

			// Albedo color.
			mixT := tpqtClamp01(cell.accent + (hueMix-0.5)*0.22)
			baseCol := tpqtLerpRGB(p.color1, p.color2, mixT)
			grainMul := (0.80 + 0.24*(1.0-ring) + 0.10*(fiber-0.5) - 0.12*pores + 0.05*medullary) *
				(1.0 + (stainShift-0.5)*0.20)
			woodCol := tpqtRGB{
				r: tpqtClamp01(baseCol.r * grainMul * bevelAO),
				g: tpqtClamp01(baseCol.g * grainMul * bevelAO),
				b: tpqtClamp01(baseCol.b * grainMul * bevelAO),
			}
			albedo := tpqtLerpRGB(p.gapColor, woodCol, seamMask)

			// Heightmap (beveled wood blocks, recessed fine joints, subtle grain micro-relief).
			woodH := 0.62 + 0.24*bevel + cell.elevBias + 0.04*(1.0-ring) + 0.025*(fiber-0.5) - 0.045*pores
			seamH := 0.12 + 0.04*fiber
			heightVal := tpqtClamp01(tpqtLerp(seamH, woodH, seamMask))

			// Roughness map (varnished satin-gloss wood faces vs duller joints and grain pores).
			woodR := woodBaseRough + 0.12*pores + 0.04*(1.0-ring) + 0.04*(1.0-bevel) + (roughJitter-0.5)*0.05
			seamR := 0.88 + 0.06*(fiber-0.5)
			roughVal := tpqtClamp01(tpqtLerp(seamR, tpqtClamp(woodR, 0.06, 0.95), seamMask))

			// Mask (clean wood-piece vs joint-seam).
			maskVal := tpqtClamp01(seamMask)

			luma := 0.2126*albedo.r + 0.7152*albedo.g + 0.0722*albedo.b
			sumLuma += luma
			sumRough += roughVal
			sumSeam += 1.0 - maskVal

			off := y*p.width*4 + x*4
			if needAlbedo {
				pix := maps.Albedo.Pix
				pix[off] = tpqtFloatToU8(albedo.r)
				pix[off+1] = tpqtFloatToU8(albedo.g)
				pix[off+2] = tpqtFloatToU8(albedo.b)
				pix[off+3] = 255
			}
			if needHeight {
				v8 := tpqtFloatToU8(heightVal)
				pix := maps.Height.Pix
				pix[off] = v8
				pix[off+1] = v8
				pix[off+2] = v8
				pix[off+3] = 255
			}
			if needRough {
				v8 := tpqtFloatToU8(roughVal)
				pix := maps.Roughness.Pix
				pix[off] = v8
				pix[off+1] = v8
				pix[off+2] = v8
				pix[off+3] = 255
			}
			if needMask {
				v8 := tpqtFloatToU8(maskVal)
				pix := maps.Mask.Pix
				pix[off] = v8
				pix[off+1] = v8
				pix[off+2] = v8
				pix[off+3] = 255
			}
		}
	}

	nPix := float64(p.width * p.height)
	report := TexParquetReport{
		Width:         p.width,
		Height:        p.height,
		Pattern:       p.pattern,
		Mode:          p.mode,
		Scale:         p.scale,
		Gap:           p.gap,
		Gloss:         p.gloss,
		Color1:        p.color1Hex,
		Color2:        p.color2Hex,
		GapColor:      p.gapColorHex,
		Seed:          p.seed,
		MeanLuminance: tpqtRound6(sumLuma / nPix),
		MeanRoughness: tpqtRound6(sumRough / nPix),
		SeamCoverage:  tpqtRound6(sumSeam / nPix),
	}
	return maps, report
}

func tpqtSamplePattern(pattern string, su, sv float64, scale int) tpqtCell {
	switch pattern {
	case TexParquetPatternHerringbone:
		return tpqtPatternHerringbone(su, sv, scale)
	case TexParquetPatternBasketweave:
		return tpqtPatternBasketweave(su, sv, scale)
	case TexParquetPatternChevron:
		return tpqtPatternChevron(su, sv, scale)
	case TexParquetPatternStar:
		return tpqtPatternStar(su, sv, scale)
	default:
		return tpqtPatternVersailles(su, sv, scale)
	}
}

// tpqtPatternVersailles evaluates the classic French palace Versailles square panel:
// a 4-rail mitered square border frame enclosing a 3x3 diagonal woven lattice with diamond inlays.
func tpqtPatternVersailles(su, sv float64, scale int) tpqtCell {
	tx := tpqtMod(int(math.Floor(su)), scale)
	ty := tpqtMod(int(math.Floor(sv)), scale)
	lx := su - math.Floor(su)
	ly := sv - math.Floor(sv)

	const frameW = 0.12
	const invSqrt2 = 0.7071067811865475

	dLeft := lx
	dRight := 1.0 - lx
	dBottom := ly
	dTop := 1.0 - ly
	dOuter := math.Min(math.Min(dLeft, dRight), math.Min(dBottom, dTop))

	if dOuter < frameW {
		// Outer mitered border rail (4 distinct rails meeting at 45-degree corner miters).
		dInner := frameW - dOuter
		dMiter1 := math.Abs(lx-ly) * invSqrt2
		dMiter2 := math.Abs(lx+ly-1.0) * invSqrt2
		edgeDist := math.Min(math.Min(dOuter, dInner), math.Min(dMiter1, dMiter2))

		var railID int
		var grainU, grainV float64
		switch {
		case dBottom <= dLeft && dBottom <= dRight && dBottom <= dTop:
			railID = 0
			grainU, grainV = lx, ly
		case dTop <= dLeft && dTop <= dRight:
			railID = 1
			grainU, grainV = lx, 1.0-ly
		case dLeft <= dRight:
			railID = 2
			grainU, grainV = ly, lx
		default:
			railID = 3
			grainU, grainV = ly, 1.0-lx
		}

		return tpqtCell{
			pieceID:  tpqtPackID(1, tx, ty, railID, 0),
			grainU:   grainU,
			grainV:   grainV,
			edgeDist: edgeDist,
			accent:   0.18,
			elevBias: 0.025,
		}
	}

	// Inner field [frameW, 1-frameW]^2 mapped to [-1, 1]^2, then rotated 45 deg into a 3x3 diagonal lattice.
	innerSpan := 1.0 - 2.0*frameW
	ix := (lx-frameW)/innerSpan*2.0 - 1.0
	iy := (ly-frameW)/innerSpan*2.0 - 1.0
	dFrameInner := dOuter - frameW

	// Diagonal lattice coordinates d1, d2 in [-1, 1].
	// Converting from diagonal cell units to tile units: 1 cell unit = innerSpan / (3 * sqrt(2)).
	const latticeN = 3.0
	cellToTile := innerSpan / (latticeN * math.Sqrt2)

	d1 := (ix + iy) * 0.5
	d2 := (ix - iy) * 0.5
	s1 := (d1 + 1.0) * 0.5 * latticeN
	s2 := (d2 + 1.0) * 0.5 * latticeN

	c1 := int(math.Floor(s1))
	c2 := int(math.Floor(s2))
	f1 := s1 - math.Floor(s1)
	f2 := s2 - math.Floor(s2)

	const railHalf = 0.24
	off1 := math.Abs(f1 - 0.5)
	off2 := math.Abs(f2 - 0.5)
	inRail1 := off1 < railHalf // strip running along s2 axis
	inRail2 := off2 < railHalf // strip running along s1 axis

	// Rail 1 runs along s2; rail 2 runs along s1. At crossings, parity decides over/under.
	over1 := ((c1 + c2) & 1) == 0

	if inRail1 && (!inRail2 || over1) {
		// Strip running along s2 axis (true length along s2).
		dSide := (railHalf - off1) * cellToTile
		// When not at an over-crossing, check distance to adjacent under-crossing boundary if needed.
		edgeDist := math.Min(dFrameInner, dSide)
		if !inRail2 {
			// Also check if the neighboring crossing along s2 goes OVER this rail.
			var nextC2 int
			var dCross float64
			if f2 < 0.5 {
				nextC2 = c2
				dCross = (0.5 - railHalf - f2) * cellToTile
				if dCross < 0 {
					dCross = 0
				}
			} else {
				nextC2 = c2
				dCross = (f2 - (0.5 + railHalf)) * cellToTile
				if dCross < 0 {
					dCross = 0
				}
			}
			// Distance to the edge of the perpendicular rail inside the same cell (c1, nextC2)
			// only forms a joint if the perpendicular rail passes OVER this one.
			if ((c1 + nextC2) & 1) != 0 {
				edgeDist = math.Min(edgeDist, dCross)
			}
		}
		return tpqtCell{
			pieceID:  tpqtPackID(2, tx, ty, c1+8, 1),
			grainU:   s2 * cellToTile,
			grainV:   (f1 - 0.5) * cellToTile,
			edgeDist: edgeDist,
			accent:   0.32,
			elevBias: 0.015,
		}
	}

	if inRail2 {
		// Strip running along s1 axis (true length along s1).
		dSide := (railHalf - off2) * cellToTile
		edgeDist := math.Min(dFrameInner, dSide)
		if !inRail1 {
			var dCross float64
			if f1 < 0.5 {
				dCross = (0.5 - railHalf - f1) * cellToTile
			} else {
				dCross = (f1 - (0.5 + railHalf)) * cellToTile
			}
			if dCross < 0 {
				dCross = 0
			}
			// If perpendicular rail1 passes over at (c1, c2), this strip terminates at its edge.
			if ((c1 + c2) & 1) == 0 {
				edgeDist = math.Min(edgeDist, dCross)
			}
		}
		return tpqtCell{
			pieceID:  tpqtPackID(3, tx, ty, c2+8, 2),
			grainU:   s1 * cellToTile,
			grainV:   (f2 - 0.5) * cellToTile,
			edgeDist: edgeDist,
			accent:   0.38,
			elevBias: 0.005,
		}
	}

	// Recessed diagonal diamond infill block between the woven lattice rails.
	dToRail1 := (off1 - railHalf) * cellToTile
	dToRail2 := (off2 - railHalf) * cellToTile
	edgeDist := math.Min(dFrameInner, math.Min(dToRail1, dToRail2))

	// Shift cell index so each diamond infill spanning an integer lattice boundary gets one unified ID.
	b1 := int(math.Floor(s1 + 0.5))
	b2 := int(math.Floor(s2 + 0.5))
	g1 := s1 * cellToTile
	g2 := s2 * cellToTile
	if ((b1 + b2) & 1) == 0 {
		return tpqtCell{
			pieceID:  tpqtPackID(4, tx, ty, b1+8, b2+8),
			grainU:   g1,
			grainV:   g2,
			edgeDist: edgeDist,
			accent:   0.78,
			elevBias: -0.025,
		}
	}
	return tpqtCell{
		pieceID:  tpqtPackID(4, tx, ty, b1+8, b2+8),
		grainU:   g2,
		grainV:   g1,
		edgeDist: edgeDist,
		accent:   0.68,
		elevBias: -0.025,
	}
}

// tpqtPatternHerringbone evaluates a strictly periodic 90-degree interlocking herringbone layout
// with plank aspect ratio L:1 (L=3) and per-plank directional wood grain.
func tpqtPatternHerringbone(su, sv float64, scale int) tpqtCell {
	const plankLen = 3
	const cellsPerTile = 2 * plankLen // 6 cells per tile => strictly periodic
	period := cellsPerTile * scale
	cellToTile := 1.0 / float64(cellsPerTile)

	gx := su * float64(cellsPerTile)
	gy := sv * float64(cellsPerTile)
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	s := tpqtMod(ix+iy, cellsPerTile)
	if s < plankLen {
		// Horizontal plank running along +X for plankLen cells.
		along := float64(s) + fx
		across := fy
		dAlong := math.Min(along, float64(plankLen)-along)
		dAcross := math.Min(across, 1.0-across)
		startX := tpqtMod(ix-s, period)
		startY := tpqtMod(iy, period)
		accent := 0.22
		if ((startX + startY) & 1) == 1 {
			accent = 0.52
		}
		return tpqtCell{
			pieceID:  tpqtPackID(10, startX, startY, 0, 0),
			grainU:   along * cellToTile,
			grainV:   across * cellToTile,
			edgeDist: math.Min(dAlong, dAcross) * cellToTile,
			accent:   accent,
			elevBias: 0.0,
		}
	}

	// Vertical plank running along +Y for plankLen cells.
	t := s - plankLen
	along := float64(t) + fy
	across := fx
	dAlong := math.Min(along, float64(plankLen)-along)
	dAcross := math.Min(across, 1.0-across)
	startX := tpqtMod(ix, period)
	startY := tpqtMod(iy-t, period)
	accent := 0.36
	if ((startX + startY) & 1) == 1 {
		accent = 0.72
	}
	return tpqtCell{
		pieceID:  tpqtPackID(11, startX, startY, 1, 0),
		grainU:   along * cellToTile,
		grainV:   across * cellToTile,
		edgeDist: math.Min(dAlong, dAcross) * cellToTile,
		accent:   accent,
		elevBias: 0.008,
	}
}

// tpqtPatternBasketweave evaluates paired contrasting horizontal/vertical timber strips
// woven around contrasting square inlay accent blocks at tile corners and centers.
func tpqtPatternBasketweave(su, sv float64, scale int) tpqtCell {
	tx := tpqtMod(int(math.Floor(su)), scale)
	ty := tpqtMod(int(math.Floor(sv)), scale)
	lx := su - math.Floor(su)
	ly := sv - math.Floor(sv)

	const inlayHalf = 0.085

	// Check center square inlay at (0.5, 0.5).
	cx := lx - 0.5
	cy := ly - 0.5
	axC, ayC := math.Abs(cx), math.Abs(cy)
	if axC < inlayHalf && ayC < inlayHalf {
		edgeDist := inlayHalf - math.Max(axC, ayC)
		return tpqtCell{
			pieceID:  tpqtPackID(20, tx, ty, 0, 0),
			grainU:   cx + inlayHalf,
			grainV:   cy + inlayHalf,
			edgeDist: edgeDist,
			accent:   0.92,
			elevBias: 0.02,
		}
	}

	// Check corner square inlay centered at integer tile vertices (0, 0) wrapping seamlessly.
	wx := lx
	ixWrap := tx
	if lx >= 0.5 {
		wx = lx - 1.0
		ixWrap = tpqtMod(tx+1, scale)
	}
	wy := ly
	iyWrap := ty
	if ly >= 0.5 {
		wy = ly - 1.0
		iyWrap = tpqtMod(ty+1, scale)
	}
	axW, ayW := math.Abs(wx), math.Abs(wy)
	if axW < inlayHalf && ayW < inlayHalf {
		edgeDist := inlayHalf - math.Max(axW, ayW)
		return tpqtCell{
			pieceID:  tpqtPackID(21, ixWrap, iyWrap, 1, 0),
			grainU:   wx + inlayHalf,
			grainV:   wy + inlayHalf,
			edgeDist: edgeDist,
			accent:   0.92,
			elevBias: 0.02,
		}
	}

	// Distance to the nearest square inlay boundary (used to form crisp joints around inlays).
	dInlayCenter := math.Max(axC-inlayHalf, ayC-inlayHalf)
	dInlayCorner := math.Max(axW-inlayHalf, ayW-inlayHalf)
	dInlay := math.Min(dInlayCenter, dInlayCorner)

	// 2x2 basketweave quadrants in [0, 1) x [0, 1): each quadrant holds a pair of parallel strips.
	qx := 0
	if lx >= 0.5 {
		qx = 1
	}
	qy := 0
	if ly >= 0.5 {
		qy = 1
	}
	qlx := lx - 0.5*float64(qx) // [0, 0.5)
	qly := ly - 0.5*float64(qy) // [0, 0.5)

	if ((qx + qy) & 1) == 0 {
		// Horizontal pair of strips (each 0.5 x 0.25).
		strip := 0
		sy := qly
		if qly >= 0.25 {
			strip = 1
			sy = qly - 0.25
		}
		dBox := math.Min(math.Min(qlx, 0.5-qlx), math.Min(sy, 0.25-sy))
		accent := 0.16
		if strip == 1 {
			accent = 0.42
		}
		return tpqtCell{
			pieceID:  tpqtPackID(22, tx, ty, qx*2+qy, strip),
			grainU:   qlx,
			grainV:   sy,
			edgeDist: math.Min(dBox, dInlay),
			accent:   accent,
			elevBias: 0.0,
		}
	}

	// Vertical pair of strips (each 0.25 x 0.5).
	strip := 0
	sx := qlx
	if qlx >= 0.25 {
		strip = 1
		sx = qlx - 0.25
	}
	dBox := math.Min(math.Min(sx, 0.25-sx), math.Min(qly, 0.5-qly))
	accent := 0.28
	if strip == 1 {
		accent = 0.58
	}
	return tpqtCell{
		pieceID:  tpqtPackID(23, tx, ty, qx*2+qy, strip),
		grainU:   qly,
		grainV:   sx,
		edgeDist: math.Min(dBox, dInlay),
		accent:   accent,
		elevBias: 0.006,
	}
}

// tpqtPatternChevron evaluates mirrored 45-degree French chevron (Point de Hongrie)
// parquet columns with exact miter joints and 45-degree directional grain.
func tpqtPatternChevron(su, sv float64, scale int) tpqtCell {
	tx := tpqtMod(int(math.Floor(su)), scale)
	lx := su - math.Floor(su)
	ly := sv - math.Floor(sv)
	ty := tpqtMod(int(math.Floor(sv)), scale)

	const planksPerTileY = 4
	const invSqrt2 = 0.7071067811865475

	col := 0
	var slant, dCol, grainU float64
	if lx < 0.5 {
		col = 0
		slant = sv + lx
		dCol = math.Min(lx, 0.5-lx)
		grainU = lx * math.Sqrt2
	} else {
		col = 1
		slant = sv + (1.0 - lx)
		dCol = math.Min(lx-0.5, 1.0-lx)
		grainU = (1.0 - lx) * math.Sqrt2
	}

	sy := slant * float64(planksPerTileY)
	row := tpqtMod(int(math.Floor(sy)), planksPerTileY*scale)
	fracY := sy - math.Floor(sy)

	dPlank := math.Min(fracY, 1.0-fracY) * invSqrt2 / float64(planksPerTileY)
	edgeDist := math.Min(dCol, dPlank)

	// Alternate subtle contrast across columns and rows for realistic chevron plank variation.
	accent := 0.20 + 0.18*float64(col)
	if (row & 1) == 1 {
		accent += 0.28
	}
	_ = ly
	_ = ty

	return tpqtCell{
		pieceID:  tpqtPackID(30, tx, col, row, 0),
		grainU:   grainU,
		grainV:   fracY * invSqrt2 / float64(planksPerTileY),
		edgeDist: edgeDist,
		accent:   tpqtClamp01(accent),
		elevBias: 0.005 * float64(col),
	}
}

// tpqtPatternStar evaluates an ornate geometric mansion 8-pointed compass star-burst
// and corner diamond marquetry wood inlay pattern.
func tpqtPatternStar(su, sv float64, scale int) tpqtCell {
	tx := tpqtMod(int(math.Floor(su)), scale)
	ty := tpqtMod(int(math.Floor(sv)), scale)
	lx := su - math.Floor(su)
	ly := sv - math.Floor(sv)

	dx := lx - 0.5
	dy := ly - 0.5

	// 8-pointed compass star centered at (0.5, 0.5), split into 16 contrasting light/dark half-ray facets.
	const starR = 0.455
	const innerR = 0.175
	sinPi8 := math.Sin(math.Pi / 8.0)
	cosPi8 := math.Cos(math.Pi / 8.0)
	tanAlpha := (innerR * sinPi8) / (starR - innerR*cosPi8)
	invHypAlpha := 1.0 / math.Hypot(1.0, tanAlpha)

	theta := math.Atan2(dy, dx)
	if theta < 0 {
		theta += 2.0 * math.Pi
	}
	rayIdx := int(math.Floor((theta+math.Pi/8.0)/(math.Pi/4.0))) & 7
	rayAngle := float64(rayIdx) * (math.Pi / 4.0)
	cosA := math.Cos(rayAngle)
	sinA := math.Sin(rayAngle)

	// Local ray coordinates: px along ray spine toward tip, py perpendicular to spine.
	px := dx*cosA + dy*sinA
	py := -dx*sinA + dy*cosA
	absPy := math.Abs(py)

	// Signed distance inside the star ray outer boundary.
	dStarOuter := ((starR-px)*tanAlpha - absPy) * invHypAlpha
	if px >= 0 && dStarOuter >= 0 {
		// Inside one of the 8 compass star rays.
		side := 0
		if py < 0 {
			side = 1
		}
		dSpine := absPy
		dValley := px*sinPi8 - absPy*cosPi8
		edgeDist := math.Min(dStarOuter, math.Min(dSpine, dValley))

		// Iconic 3D-illusion light/dark contrast across each ray's center spine.
		accent := 0.10
		if side == 1 {
			accent = 0.88
		}
		return tpqtCell{
			pieceID:  tpqtPackID(40, tx, ty, rayIdx, side),
			grainU:   px,
			grainV:   py,
			edgeDist: edgeDist,
			accent:   accent,
			elevBias: 0.02,
		}
	}

	// Distance outside the 8-pointed star (exact distance to the nearest star ray outer edge).
	dFromStar := -dStarOuter

	// Corner diamond marquetry inlay centered at tile vertices (0, 0), wrapping seamlessly.
	const diamondR = 0.23
	const invSqrt2 = 0.7071067811865475

	wx := lx
	ixWrap := tx
	if lx >= 0.5 {
		wx = lx - 1.0
		ixWrap = tpqtMod(tx+1, scale)
	}
	wy := ly
	iyWrap := ty
	if ly >= 0.5 {
		wy = ly - 1.0
		iyWrap = tpqtMod(ty+1, scale)
	}
	l1 := math.Abs(wx) + math.Abs(wy)
	if l1 < diamondR {
		dDiam := (diamondR - l1) * invSqrt2
		return tpqtCell{
			pieceID:  tpqtPackID(41, ixWrap, iyWrap, 0, 0),
			grainU:   (wx + wy) * invSqrt2,
			grainV:   (wx - wy) * invSqrt2,
			edgeDist: dDiam,
			accent:   0.82,
			elevBias: 0.015,
		}
	}

	// Surrounding 4 cardinal field panels framed by tile borders, diagonals, star, and corner diamonds.
	dFromDiamond := (l1 - diamondR) * invSqrt2
	dTileBorder := math.Min(math.Min(lx, 1.0-lx), math.Min(ly, 1.0-ly))
	dDiag := math.Abs(math.Abs(dx)-math.Abs(dy)) * invSqrt2
	edgeDist := math.Min(math.Min(dFromStar, dFromDiamond), math.Min(dTileBorder, dDiag))

	var quad int
	var grainU, grainV float64
	if math.Abs(dy) >= math.Abs(dx) {
		if dy >= 0 {
			quad = 0
		} else {
			quad = 1
		}
		grainU, grainV = lx, ly
	} else {
		if dx >= 0 {
			quad = 2
		} else {
			quad = 3
		}
		grainU, grainV = ly, lx
	}

	return tpqtCell{
		pieceID:  tpqtPackID(42, tx, ty, quad, 0),
		grainU:   grainU,
		grainV:   grainV,
		edgeDist: edgeDist,
		accent:   0.46,
		elevBias: -0.015,
	}
}

func tpqtPackID(tag, a, b, c, d int) uint64 {
	h := uint64(tag) * 0x9e3779b97f4a7c15
	h = tpqtHashU64(h ^ uint64(a+1024)*0xbf58476d1ce4e5b9)
	h = tpqtHashU64(h ^ uint64(b+2048)*0x94d049bb133111eb)
	h = tpqtHashU64(h ^ uint64(c+4096)*0x2545f4914f6cdd1d)
	h = tpqtHashU64(h ^ uint64(d+8192)*0x517cc1b727220a95)
	return h
}

func tpqtHashU64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func tpqtHashFloat(h uint64) float64 {
	return float64(h&0xffff) / 65536.0
}

func tpqtValueNoise2(x, y float64, seed int64) float64 {
	ix := int64(math.Floor(x))
	iy := int64(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)
	ux := fx * fx * (3.0 - 2.0*fx)
	uy := fy * fy * (3.0 - 2.0*fy)

	s := uint64(seed) * 0x9e3779b97f4a7c15
	n00 := tpqtLatticeVal(ix, iy, s)
	n10 := tpqtLatticeVal(ix+1, iy, s)
	n01 := tpqtLatticeVal(ix, iy+1, s)
	n11 := tpqtLatticeVal(ix+1, iy+1, s)

	nx0 := tpqtLerp(n00, n10, ux)
	nx1 := tpqtLerp(n01, n11, ux)
	return tpqtLerp(nx0, nx1, uy)
}

func tpqtLatticeVal(ix, iy int64, seed uint64) float64 {
	h := tpqtHashU64(uint64(ix)*0xbf58476d1ce4e5b9 ^ uint64(iy)*0x94d049bb133111eb ^ seed)
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tpqtFBM2(x, y float64, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	freq := 1.0
	norm := 0.0
	for i := 0; i < 4; i++ {
		sum += amp * tpqtValueNoise2(x*freq, y*freq, seed+int64(i)*31)
		norm += amp
		amp *= 0.5
		freq *= 2.03
	}
	return sum / norm
}

func tpqtParseHexRGB(s string) (tpqtRGB, string, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return tpqtRGB{}, "", fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tpqtRGB{}, "", fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	rgb := tpqtRGB{
		r: float64((v>>16)&0xff) / 255.0,
		g: float64((v>>8)&0xff) / 255.0,
		b: float64(v&0xff) / 255.0,
	}
	return rgb, "#" + strings.ToUpper(raw), nil
}

func tpqtLerpRGB(a, b tpqtRGB, t float64) tpqtRGB {
	return tpqtRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tpqtLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tpqtSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tpqtClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tpqtClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tpqtClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tpqtFloatToU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(math.Round(v * 255.0))
}

func tpqtMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tpqtRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
