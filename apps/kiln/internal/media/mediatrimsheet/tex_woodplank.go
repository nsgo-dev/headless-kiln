package mediatrimsheet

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

// TexWoodPlankPattern names a seamless wood plank layout pattern.
type TexWoodPlankPattern string

const (
	TexWoodPlankStaggered TexWoodPlankPattern = "staggered"
	TexWoodPlankDecking   TexWoodPlankPattern = "decking"
	TexWoodPlankParquet   TexWoodPlankPattern = "parquet"
	TexWoodPlankChevron   TexWoodPlankPattern = "chevron"
	TexWoodPlankShipdeck  TexWoodPlankPattern = "shipdeck"
)

// TexWoodPlankMode names the primary output channel produced by texwoodplank.
type TexWoodPlankMode string

const (
	TexWoodPlankModeAlbedo    TexWoodPlankMode = "albedo"
	TexWoodPlankModeHeight    TexWoodPlankMode = "height"
	TexWoodPlankModeRoughness TexWoodPlankMode = "roughness"
	TexWoodPlankModeMask      TexWoodPlankMode = "mask"
)

const (
	DefaultTexWoodPlankWidth    = 512
	DefaultTexWoodPlankHeight   = 512
	MinTexWoodPlankDim          = 1
	MaxTexWoodPlankDim          = 4096
	DefaultTexWoodPlankPattern  = TexWoodPlankStaggered
	DefaultTexWoodPlankMode     = TexWoodPlankModeAlbedo
	DefaultTexWoodPlankRows     = 8
	MinTexWoodPlankRows         = 1
	MaxTexWoodPlankRows         = 64
	DefaultTexWoodPlankCols     = 2
	MinTexWoodPlankCols         = 1
	MaxTexWoodPlankCols         = 32
	DefaultTexWoodPlankGap      = 0.025
	MinTexWoodPlankGap          = 0.0
	MaxTexWoodPlankGap          = 0.15
	DefaultTexWoodPlankBevel    = 0.02
	MinTexWoodPlankBevel        = 0.0
	MaxTexWoodPlankBevel        = 0.15
	DefaultTexWoodPlankGrain    = 1.0
	MinTexWoodPlankGrain        = 0.0
	MaxTexWoodPlankGrain        = 2.0
	DefaultTexWoodPlankKnots    = 0.3
	MinTexWoodPlankKnots        = 0.0
	MaxTexWoodPlankKnots        = 1.0
	DefaultTexWoodPlankColor1   = "#c69258"
	DefaultTexWoodPlankColor2   = "#7b4b24"
	DefaultTexWoodPlankGapColor = "#24160c"
	DefaultTexWoodPlankSeed     = int64(1)
)

// ListTexWoodPlankPatterns returns all supported wood plank layout patterns in canonical order.
func ListTexWoodPlankPatterns() []string {
	return []string{
		string(TexWoodPlankStaggered),
		string(TexWoodPlankDecking),
		string(TexWoodPlankParquet),
		string(TexWoodPlankChevron),
		string(TexWoodPlankShipdeck),
	}
}

// ParseTexWoodPlankPattern validates and normalizes a wood plank pattern name.
func ParseTexWoodPlankPattern(raw string) (TexWoodPlankPattern, error) {
	p := TexWoodPlankPattern(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexWoodPlankStaggered, TexWoodPlankDecking, TexWoodPlankParquet, TexWoodPlankChevron, TexWoodPlankShipdeck:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex woodplank pattern %q (want %s)", raw, strings.Join(ListTexWoodPlankPatterns(), ", "))
	}
}

// ListTexWoodPlankModes returns all supported output modes in canonical order.
func ListTexWoodPlankModes() []string {
	return []string{
		string(TexWoodPlankModeAlbedo),
		string(TexWoodPlankModeHeight),
		string(TexWoodPlankModeRoughness),
		string(TexWoodPlankModeMask),
	}
}

// ParseTexWoodPlankMode validates and normalizes a wood plank output mode name.
func ParseTexWoodPlankMode(raw string) (TexWoodPlankMode, error) {
	m := TexWoodPlankMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexWoodPlankModeAlbedo, TexWoodPlankModeHeight, TexWoodPlankModeRoughness, TexWoodPlankModeMask:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex woodplank mode %q (want %s)", raw, strings.Join(ListTexWoodPlankModes(), ", "))
	}
}

// TexWoodPlankOptions configures GenerateTexWoodPlank, GenerateTexWoodPlankMaps,
// and GenerateTexWoodPlankFile.
type TexWoodPlankOptions struct {
	Width        int
	Height       int
	Pattern      TexWoodPlankPattern
	Mode         TexWoodPlankMode
	Rows         int
	Cols         int
	Gap          float64
	Bevel        float64
	Grain        float64
	Knots        float64
	Nails        bool
	Color1       string
	Color2       string
	GapColor     string
	Seed         int64
	OutHeight    string
	OutRoughness string
	OutMask      string
}

// DefaultTexWoodPlankOptions returns TexWoodPlankOptions populated with defaults.
func DefaultTexWoodPlankOptions() TexWoodPlankOptions {
	return TexWoodPlankOptions{
		Width:    DefaultTexWoodPlankWidth,
		Height:   DefaultTexWoodPlankHeight,
		Pattern:  DefaultTexWoodPlankPattern,
		Mode:     DefaultTexWoodPlankMode,
		Rows:     DefaultTexWoodPlankRows,
		Cols:     DefaultTexWoodPlankCols,
		Gap:      DefaultTexWoodPlankGap,
		Bevel:    DefaultTexWoodPlankBevel,
		Grain:    DefaultTexWoodPlankGrain,
		Knots:    DefaultTexWoodPlankKnots,
		Nails:    false,
		Color1:   DefaultTexWoodPlankColor1,
		Color2:   DefaultTexWoodPlankColor2,
		GapColor: DefaultTexWoodPlankGapColor,
		Seed:     DefaultTexWoodPlankSeed,
	}
}

// TexWoodPlankMaps holds the primary mode image plus any requested auxiliary PBR maps.
type TexWoodPlankMaps struct {
	Primary   *image.NRGBA
	Height    *image.NRGBA
	Roughness *image.NRGBA
	Mask      *image.NRGBA
}

// TexWoodPlankReport summarizes a generated procedural wood plank texture set.
type TexWoodPlankReport struct {
	Output         string  `json:"output,omitempty"`
	OutHeight      string  `json:"outHeight,omitempty"`
	OutRoughness   string  `json:"outRoughness,omitempty"`
	OutMask        string  `json:"outMask,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Pattern        string  `json:"pattern"`
	Mode           string  `json:"mode"`
	Rows           int     `json:"rows"`
	Cols           int     `json:"cols"`
	Seed           int64   `json:"seed"`
	SeamFraction   float64 `json:"seamFraction"`
	MeanLuminance  float64 `json:"meanLuminance"`
	ContrastStdDev float64 `json:"contrastStdDev"`
	HorizSeamMAE   float64 `json:"horizSeamMAE"`
	VertSeamMAE    float64 `json:"vertSeamMAE"`
}

type twdpParams struct {
	width         int
	height        int
	pattern       TexWoodPlankPattern
	mode          TexWoodPlankMode
	rows          int
	cols          int
	gap           float64
	bevel         float64
	grain         float64
	knots         float64
	nails         bool
	color1        [3]float64
	color2        [3]float64
	gapColor      [3]float64
	seed          int64
	wantHeight    bool
	wantRoughness bool
	wantMask      bool
}

type twdpCell struct {
	idX        int
	idY        int
	idGroup    int
	along      float64 // [0, 1) along wood grain
	across     float64 // [0, 1) across wood grain
	distAlong  float64 // normalized distance to end-butt seam
	distAcross float64 // normalized distance to longitudinal seam
	nailFac    float64 // [0, 1] nail / wood-plug recess mask
	isShipdeck bool
}

type twdpSample struct {
	albedo    [3]float64
	height    float64
	roughness float64
	mask      float64
}

// GenerateTexWoodPlank synthesizes a single primary wood plank texture matching opts.Mode.
func GenerateTexWoodPlank(opts TexWoodPlankOptions) (*image.NRGBA, TexWoodPlankReport, error) {
	maps, report, err := GenerateTexWoodPlankMaps(opts)
	if err != nil {
		return nil, TexWoodPlankReport{}, err
	}
	return maps.Primary, report, nil
}

// GenerateTexWoodPlankMaps synthesizes the primary mode image and any auxiliary maps
// requested via OutHeight, OutRoughness, or OutMask in a single deterministic pass.
func GenerateTexWoodPlankMaps(opts TexWoodPlankOptions) (TexWoodPlankMaps, TexWoodPlankReport, error) {
	p, err := twdpResolveParams(opts)
	if err != nil {
		return TexWoodPlankMaps{}, TexWoodPlankReport{}, err
	}

	primary := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	var heightImg, roughImg, maskImg *image.NRGBA
	if p.wantHeight {
		heightImg = image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	}
	if p.wantRoughness {
		roughImg = image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	}
	if p.wantMask {
		maskImg = image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	}

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	lumaSum := 0.0
	lumaSqSum := 0.0
	seamCount := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * primary.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := twdpEval(p, u, v)

			if s.mask < 0.5 {
				seamCount += 1.0
			}

			var r8, g8, b8 uint8
			switch p.mode {
			case TexWoodPlankModeHeight:
				q := twdpQuantizeU8(s.height)
				r8, g8, b8 = q, q, q
			case TexWoodPlankModeRoughness:
				q := twdpQuantizeU8(s.roughness)
				r8, g8, b8 = q, q, q
			case TexWoodPlankModeMask:
				q := twdpQuantizeU8(s.mask)
				r8, g8, b8 = q, q, q
			default: // TexWoodPlankModeAlbedo
				r8 = twdpQuantizeU8(s.albedo[0])
				g8 = twdpQuantizeU8(s.albedo[1])
				b8 = twdpQuantizeU8(s.albedo[2])
			}

			o := rowOff + x*4
			primary.Pix[o+0] = r8
			primary.Pix[o+1] = g8
			primary.Pix[o+2] = b8
			primary.Pix[o+3] = 255

			if heightImg != nil {
				q := twdpQuantizeU8(s.height)
				heightImg.Pix[o+0] = q
				heightImg.Pix[o+1] = q
				heightImg.Pix[o+2] = q
				heightImg.Pix[o+3] = 255
			}
			if roughImg != nil {
				q := twdpQuantizeU8(s.roughness)
				roughImg.Pix[o+0] = q
				roughImg.Pix[o+1] = q
				roughImg.Pix[o+2] = q
				roughImg.Pix[o+3] = 255
			}
			if maskImg != nil {
				q := twdpQuantizeU8(s.mask)
				maskImg.Pix[o+0] = q
				maskImg.Pix[o+1] = q
				maskImg.Pix[o+2] = q
				maskImg.Pix[o+3] = 255
			}

			luma := (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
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

	hSeam, vSeam := twdpSeamMAE(primary)

	report := TexWoodPlankReport{
		Width:          p.width,
		Height:         p.height,
		Pattern:        string(p.pattern),
		Mode:           string(p.mode),
		Rows:           p.rows,
		Cols:           p.cols,
		Seed:           p.seed,
		SeamFraction:   twdpRound6(seamCount / totalPx),
		MeanLuminance:  twdpRound6(meanLuma),
		ContrastStdDev: twdpRound6(math.Sqrt(variance)),
		HorizSeamMAE:   twdpRound6(hSeam),
		VertSeamMAE:    twdpRound6(vSeam),
	}
	return TexWoodPlankMaps{
		Primary:   primary,
		Height:    heightImg,
		Roughness: roughImg,
		Mask:      maskImg,
	}, report, nil
}

// GenerateTexWoodPlankFile synthesizes wood plank texture(s) and writes PNG output(s).
func GenerateTexWoodPlankFile(outPath string, opts TexWoodPlankOptions) (TexWoodPlankReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexWoodPlankReport{}, fmt.Errorf("media: output path is required")
	}
	maps, report, err := GenerateTexWoodPlankMaps(opts)
	if err != nil {
		return TexWoodPlankReport{}, err
	}
	if err := twdpWritePNGFile(outPath, maps.Primary); err != nil {
		return TexWoodPlankReport{}, err
	}
	report.Output = outPath

	if p := strings.TrimSpace(opts.OutHeight); p != "" && maps.Height != nil {
		if err := twdpWritePNGFile(p, maps.Height); err != nil {
			return TexWoodPlankReport{}, err
		}
		report.OutHeight = p
	}
	if p := strings.TrimSpace(opts.OutRoughness); p != "" && maps.Roughness != nil {
		if err := twdpWritePNGFile(p, maps.Roughness); err != nil {
			return TexWoodPlankReport{}, err
		}
		report.OutRoughness = p
	}
	if p := strings.TrimSpace(opts.OutMask); p != "" && maps.Mask != nil {
		if err := twdpWritePNGFile(p, maps.Mask); err != nil {
			return TexWoodPlankReport{}, err
		}
		report.OutMask = p
	}

	return report, nil
}

func twdpWritePNGFile(outPath string, img *image.NRGBA) error {
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(outPath, img)
}

func twdpResolveParams(opts TexWoodPlankOptions) (twdpParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexWoodPlankWidth
	}
	if w < MinTexWoodPlankDim || w > MaxTexWoodPlankDim {
		return twdpParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexWoodPlankDim, MaxTexWoodPlankDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexWoodPlankHeight
	}
	if h < MinTexWoodPlankDim || h > MaxTexWoodPlankDim {
		return twdpParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexWoodPlankDim, MaxTexWoodPlankDim, h)
	}

	pattern := opts.Pattern
	if strings.TrimSpace(string(pattern)) == "" {
		pattern = DefaultTexWoodPlankPattern
	}
	pattern, err := ParseTexWoodPlankPattern(string(pattern))
	if err != nil {
		return twdpParams{}, fmt.Errorf("media: %w", err)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexWoodPlankMode
	}
	mode, err = ParseTexWoodPlankMode(string(mode))
	if err != nil {
		return twdpParams{}, fmt.Errorf("media: %w", err)
	}

	rows := opts.Rows
	if rows == 0 {
		rows = DefaultTexWoodPlankRows
	}
	if rows < MinTexWoodPlankRows || rows > MaxTexWoodPlankRows {
		return twdpParams{}, fmt.Errorf("media: rows must be between %d and %d, got %d", MinTexWoodPlankRows, MaxTexWoodPlankRows, rows)
	}

	cols := opts.Cols
	if cols == 0 {
		cols = DefaultTexWoodPlankCols
	}
	if cols < MinTexWoodPlankCols || cols > MaxTexWoodPlankCols {
		return twdpParams{}, fmt.Errorf("media: cols must be between %d and %d, got %d", MinTexWoodPlankCols, MaxTexWoodPlankCols, cols)
	}

	if math.IsNaN(opts.Gap) || math.IsInf(opts.Gap, 0) || opts.Gap < MinTexWoodPlankGap || opts.Gap > MaxTexWoodPlankGap {
		return twdpParams{}, fmt.Errorf("media: gap must be between %g and %g, got %v", MinTexWoodPlankGap, MaxTexWoodPlankGap, opts.Gap)
	}
	if math.IsNaN(opts.Bevel) || math.IsInf(opts.Bevel, 0) || opts.Bevel < MinTexWoodPlankBevel || opts.Bevel > MaxTexWoodPlankBevel {
		return twdpParams{}, fmt.Errorf("media: bevel must be between %g and %g, got %v", MinTexWoodPlankBevel, MaxTexWoodPlankBevel, opts.Bevel)
	}
	if math.IsNaN(opts.Grain) || math.IsInf(opts.Grain, 0) || opts.Grain < MinTexWoodPlankGrain || opts.Grain > MaxTexWoodPlankGrain {
		return twdpParams{}, fmt.Errorf("media: grain must be between %g and %g, got %v", MinTexWoodPlankGrain, MaxTexWoodPlankGrain, opts.Grain)
	}
	if math.IsNaN(opts.Knots) || math.IsInf(opts.Knots, 0) || opts.Knots < MinTexWoodPlankKnots || opts.Knots > MaxTexWoodPlankKnots {
		return twdpParams{}, fmt.Errorf("media: knots must be between %g and %g, got %v", MinTexWoodPlankKnots, MaxTexWoodPlankKnots, opts.Knots)
	}

	c1Hex := strings.TrimSpace(opts.Color1)
	if c1Hex == "" {
		c1Hex = DefaultTexWoodPlankColor1
	}
	c1, err := twdpParseHexRGB(c1Hex)
	if err != nil {
		return twdpParams{}, diag.Usagef("-color1: %v", err)
	}

	c2Hex := strings.TrimSpace(opts.Color2)
	if c2Hex == "" {
		c2Hex = DefaultTexWoodPlankColor2
	}
	c2, err := twdpParseHexRGB(c2Hex)
	if err != nil {
		return twdpParams{}, diag.Usagef("-color2: %v", err)
	}

	gapHex := strings.TrimSpace(opts.GapColor)
	if gapHex == "" {
		gapHex = DefaultTexWoodPlankGapColor
	}
	gapC, err := twdpParseHexRGB(gapHex)
	if err != nil {
		return twdpParams{}, diag.Usagef("-gap-color: %v", err)
	}

	return twdpParams{
		width:         w,
		height:        h,
		pattern:       pattern,
		mode:          mode,
		rows:          rows,
		cols:          cols,
		gap:           opts.Gap,
		bevel:         opts.Bevel,
		grain:         opts.Grain,
		knots:         opts.Knots,
		nails:         opts.Nails,
		color1:        c1,
		color2:        c2,
		gapColor:      gapC,
		seed:          opts.Seed,
		wantHeight:    strings.TrimSpace(opts.OutHeight) != "",
		wantRoughness: strings.TrimSpace(opts.OutRoughness) != "",
		wantMask:      strings.TrimSpace(opts.OutMask) != "",
	}, nil
}

// twdpEval evaluates albedo, height, roughness, and plank mask at periodic UV (u, v) in [0, 1)^2.
func twdpEval(p twdpParams, u, v float64) twdpSample {
	u = u - math.Floor(u)
	v = v - math.Floor(v)

	var cell twdpCell
	switch p.pattern {
	case TexWoodPlankDecking:
		cell = twdpLayoutDecking(p, u, v)
	case TexWoodPlankParquet:
		cell = twdpLayoutParquet(p, u, v)
	case TexWoodPlankChevron:
		cell = twdpLayoutChevron(p, u, v)
	case TexWoodPlankShipdeck:
		cell = twdpLayoutShipdeck(p, u, v)
	default: // TexWoodPlankStaggered
		cell = twdpLayoutStaggered(p, u, v)
	}

	// Per-plank deterministic traits derived strictly from periodic plank IDs.
	plankSeed := p.seed + int64(cell.idX*7919+cell.idY*104729+cell.idGroup*31337)
	phaseU := twdpHash3F(cell.idX, cell.idY, cell.idGroup, p.seed+101)
	phaseV := twdpHash3F(cell.idX, cell.idY, cell.idGroup, p.seed+211)
	toneShift := (twdpHash3F(cell.idX, cell.idY, cell.idGroup, p.seed+307) - 0.5) * 0.24
	warmShift := (twdpHash3F(cell.idX, cell.idY, cell.idGroup, p.seed+401) - 0.5) * 0.08
	ringMult := 0.8 + 0.45*twdpHash3F(cell.idX, cell.idY, cell.idGroup, p.seed+509)
	heightBias := (twdpHash3F(cell.idX, cell.idY, cell.idGroup, p.seed+613) - 0.5) * 0.06
	roughBias := (twdpHash3F(cell.idX, cell.idY, cell.idGroup, p.seed+719) - 0.5) * 0.14

	// Evaluate anisotropic wood grain and optional knot eddies.
	ringFac, fiber, knotDark, knotRough := twdpEvalWoodGrain(
		cell.along, cell.across, phaseU, phaseV, ringMult, p.grain, p.knots, plankSeed,
	)

	// Compute seam groove and edge bevel profiles.
	var grooveFac, bevelFac float64
	if cell.isShipdeck {
		// Shipdeck has wider dark caulked longitudinal seams and tighter recessed end-butt joints.
		longGap := p.gap * 1.35
		buttGap := p.gap * 0.72
		gLong, bLong := twdpSeamBevelProfile(cell.distAcross, longGap, p.bevel*0.85)
		gButt, bButt := twdpSeamBevelProfile(cell.distAlong, buttGap, p.bevel*0.65)
		grooveFac = math.Max(gLong, gButt)
		bevelFac = math.Max(bLong, bButt)
	} else {
		minDist := math.Min(cell.distAlong, cell.distAcross)
		grooveFac, bevelFac = twdpSeamBevelProfile(minDist, p.gap, p.bevel)
	}

	mask := twdpClamp01(1.0 - grooveFac)

	// Albedo synthesis.
	grainWeight := twdpClamp01(p.grain * 0.5)
	ringBlend := twdpLerp(0.5, ringFac, twdpClamp01(p.grain))
	r := twdpLerp(p.color1[0], p.color2[0], ringBlend)
	g := twdpLerp(p.color1[1], p.color2[1], ringBlend)
	b := twdpLerp(p.color1[2], p.color2[2], ringBlend)

	fiberMod := fiber * 0.065 * grainWeight
	scale := 1.0 + toneShift
	albedo := [3]float64{
		twdpClamp01(r*scale + fiberMod + warmShift*0.5),
		twdpClamp01(g*scale + fiberMod*0.9),
		twdpClamp01(b*scale + fiberMod*0.75 - warmShift*0.4),
	}

	// Darken knot core toward latewood / dark heartwood.
	if knotDark > 0 {
		knotCol := [3]float64{
			p.color2[0] * 0.42,
			p.color2[1] * 0.36,
			p.color2[2] * 0.32,
		}
		albedo[0] = twdpLerp(albedo[0], knotCol[0], knotDark)
		albedo[1] = twdpLerp(albedo[1], knotCol[1], knotDark)
		albedo[2] = twdpLerp(albedo[2], knotCol[2], knotDark)
	}

	// Subtle edge darkening along the plank bevel.
	bevelDark := 1.0 - 0.20*bevelFac
	albedo[0] *= bevelDark
	albedo[1] *= bevelDark
	albedo[2] *= bevelDark

	// Optional recessed nail-head / wood-plug shading.
	nailFac := cell.nailFac * mask
	if nailFac > 0 {
		var nailCol [3]float64
		if cell.isShipdeck {
			// Teak/mahogany bung plug slightly darker than board.
			nailCol = [3]float64{
				p.color2[0] * 0.52,
				p.color2[1] * 0.48,
				p.color2[2] * 0.44,
			}
		} else {
			// Darkened iron nail head.
			nailCol = [3]float64{
				p.gapColor[0] * 0.78,
				p.gapColor[1] * 0.78,
				p.gapColor[2] * 0.82,
			}
		}
		albedo[0] = twdpLerp(albedo[0], nailCol[0], nailFac*0.75)
		albedo[1] = twdpLerp(albedo[1], nailCol[1], nailFac*0.75)
		albedo[2] = twdpLerp(albedo[2], nailCol[2], nailFac*0.75)
	}

	// Blend dark seam / caulking color in grooves.
	albedo[0] = twdpClamp01(twdpLerp(albedo[0], p.gapColor[0], grooveFac))
	albedo[1] = twdpClamp01(twdpLerp(albedo[1], p.gapColor[1], grooveFac))
	albedo[2] = twdpClamp01(twdpLerp(albedo[2], p.gapColor[2], grooveFac))

	// Height synthesis.
	faceH := 0.78 + heightBias + 0.08*grainWeight*(ringFac-0.5) + 0.03*grainWeight*fiber - 0.08*knotDark
	bevelH := faceH * (1.0 - 0.26*bevelFac)
	seamH := 0.08
	if cell.isShipdeck {
		seamH = 0.05
	}
	heightVal := twdpLerp(bevelH, seamH, grooveFac)
	if nailFac > 0 {
		heightVal = twdpLerp(heightVal, 0.34, nailFac*0.75)
	}
	heightVal = twdpClamp01(heightVal)

	// Roughness synthesis (satin plank faces, rougher knots/bevels/nails/seams).
	faceRough := 0.38 + roughBias - 0.06*grainWeight*ringFac + 0.04*grainWeight*math.Abs(fiber)
	faceRough = twdpLerp(faceRough, 0.78, knotRough)
	faceRough = twdpLerp(faceRough, 0.68, bevelFac*0.65)
	if nailFac > 0 {
		faceRough = twdpLerp(faceRough, 0.72, nailFac*0.7)
	}
	seamRough := 0.90
	if cell.isShipdeck {
		seamRough = 0.86
	}
	roughVal := twdpClamp01(twdpLerp(faceRough, seamRough, grooveFac))

	return twdpSample{
		albedo:    albedo,
		height:    heightVal,
		roughness: roughVal,
		mask:      mask,
	}
}

// twdpLayoutStaggered evaluates classic staggered horizontal floorboards.
func twdpLayoutStaggered(p twdpParams, u, v float64) twdpCell {
	fy := v * float64(p.rows)
	rowRaw := int(math.Floor(fy))
	row := twdpMod(rowRaw, p.rows)
	ly := fy - float64(rowRaw)

	rowShift := 0.5*float64(row%2) + 0.34*(twdpHash1F(row, p.seed+31)-0.5)
	fx := u*float64(p.cols) + rowShift
	colRaw := int(math.Floor(fx))
	col := twdpMod(colRaw, p.cols)
	lx := fx - float64(colRaw)

	pw := 1.0 / float64(p.cols)
	ph := 1.0 / float64(p.rows)
	unit := math.Min(pw, ph)
	distAlong := math.Min(lx, 1.0-lx) * (pw / unit)
	distAcross := math.Min(ly, 1.0-ly) * (ph / unit)

	var nailFac float64
	if p.nails {
		nailFac = twdpEndNailFactor(lx, ly, pw, ph, 0.045)
	}

	return twdpCell{
		idX:        col,
		idY:        row,
		idGroup:    0,
		along:      lx,
		across:     ly,
		distAlong:  distAlong,
		distAcross: distAcross,
		nailFac:    nailFac,
	}
}

// twdpLayoutDecking evaluates continuous full-width outdoor deck boards with uniform longitudinal seams.
func twdpLayoutDecking(p twdpParams, u, v float64) twdpCell {
	fy := v * float64(p.rows)
	rowRaw := int(math.Floor(fy))
	row := twdpMod(rowRaw, p.rows)
	ly := fy - float64(rowRaw)

	ph := 1.0 / float64(p.rows)
	distAcross := math.Min(ly, 1.0-ly)

	var nailFac float64
	if p.nails {
		// Periodic joist nails along u spaced by cols.
		ju := u * float64(p.cols)
		jlx := ju - math.Floor(ju)
		pw := 1.0 / float64(p.cols)
		dx := math.Abs(jlx-0.5) * pw
		dy := math.Min(math.Abs(ly-0.22), math.Abs(ly-0.78)) * ph
		nailFac = twdpDotFactor(dx, dy, math.Min(pw, ph)*0.055)
	}

	return twdpCell{
		idX:        0,
		idY:        row,
		idGroup:    1,
		along:      u,
		across:     ly,
		distAlong:  1.0, // No transverse end seams on continuous deck boards.
		distAcross: distAcross,
		nailFac:    nailFac,
	}
}

// twdpLayoutParquet evaluates strictly tileable alternating horizontal/vertical square parquet blocks.
func twdpLayoutParquet(p twdpParams, u, v float64) twdpCell {
	// Even macro-block counts guarantee alternating orientation tiles cleanly at u=0/1 and v=0/1.
	blocks := p.cols
	if blocks < 2 {
		blocks = 2
	}
	if blocks%2 != 0 {
		blocks++
	}
	slats := p.rows / blocks
	if slats < 2 {
		slats = 2
	}

	fu := u * float64(blocks)
	fv := v * float64(blocks)
	bxRaw := int(math.Floor(fu))
	byRaw := int(math.Floor(fv))
	bx := twdpMod(bxRaw, blocks)
	by := twdpMod(byRaw, blocks)
	blX := fu - float64(bxRaw)
	blY := fv - float64(byRaw)

	orient := (bx + by) % 2
	var slatIdx int
	var along, across float64
	if orient == 0 {
		// Horizontal slats inside block.
		sy := blY * float64(slats)
		sRaw := int(math.Floor(sy))
		slatIdx = twdpMod(sRaw, slats)
		along = blX
		across = sy - float64(sRaw)
	} else {
		// Vertical slats inside block.
		sx := blX * float64(slats)
		sRaw := int(math.Floor(sx))
		slatIdx = twdpMod(sRaw, slats)
		along = blY
		across = sx - float64(sRaw)
	}

	// Express both distances in slat-width units for uniform seam thickness.
	distAlong := math.Min(along, 1.0-along) * float64(slats)
	distAcross := math.Min(across, 1.0-across)

	var nailFac float64
	if p.nails {
		blockUV := 1.0 / float64(blocks)
		slatW := blockUV / float64(slats)
		nailFac = twdpEndNailFactor(along, across, blockUV, slatW, 0.08)
	}

	return twdpCell{
		idX:        bx*slats + slatIdx,
		idY:        by,
		idGroup:    orient + 2,
		along:      along,
		across:     across,
		distAlong:  distAlong,
		distAcross: distAcross,
		nailFac:    nailFac,
	}
}

// twdpLayoutChevron evaluates strictly tileable 45-degree mirrored chevron herringbone flooring.
func twdpLayoutChevron(p twdpParams, u, v float64) twdpCell {
	pairs := p.cols
	if pairs < 1 {
		pairs = 1
	}
	numCols := 2 * pairs
	cu := u * float64(numCols)
	colRaw := int(math.Floor(cu))
	colIdx := twdpMod(colRaw, numCols)
	lu := cu - float64(colRaw)

	side := colIdx % 2
	mx := lu
	if side == 1 {
		mx = 1.0 - lu
	}

	// Exact 45-degree shear: vertical shift across one half-column equals half-column width.
	shear := float64(p.rows) / float64(numCols)
	sv := v*float64(p.rows) + shear*mx
	rowRaw := int(math.Floor(sv))
	rowIdx := twdpMod(rowRaw, p.rows)
	lv := sv - float64(rowRaw)

	// Normalize both seam distances to perpendicular plank-width units.
	distAcross := math.Min(lv, 1.0-lv)
	distAlong := math.Min(lu, 1.0-lu) * (float64(p.rows) * math.Sqrt2) / float64(numCols)

	var nailFac float64
	if p.nails {
		pw := 1.0 / float64(numCols)
		ph := 1.0 / (float64(p.rows) * math.Sqrt2)
		nailFac = twdpEndNailFactor(mx, lv, pw, ph, 0.09)
	}

	return twdpCell{
		idX:        colIdx,
		idY:        rowIdx,
		idGroup:    side + 4,
		along:      mx,
		across:     lv,
		distAlong:  distAlong,
		distAcross: distAcross,
		nailFac:    nailFac,
	}
}

// twdpLayoutShipdeck evaluates long narrow marine planks with caulked seams and butt joints.
func twdpLayoutShipdeck(p twdpParams, u, v float64) twdpCell {
	fy := v * float64(p.rows)
	rowRaw := int(math.Floor(fy))
	row := twdpMod(rowRaw, p.rows)
	ly := fy - float64(rowRaw)

	// Classic 1/3 marine deck butt-joint shift with subtle deterministic jitter.
	rowShift := float64(row%3)/3.0 + 0.14*(twdpHash1F(row, p.seed+43)-0.5)
	fx := u*float64(p.cols) + rowShift
	colRaw := int(math.Floor(fx))
	col := twdpMod(colRaw, p.cols)
	lx := fx - float64(colRaw)

	pw := 1.0 / float64(p.cols)
	ph := 1.0 / float64(p.rows)
	unit := math.Min(pw, ph)
	distAlong := math.Min(lx, 1.0-lx) * (pw / unit)
	distAcross := math.Min(ly, 1.0-ly) * (ph / unit)

	var nailFac float64
	if p.nails {
		// Dual circular wood bungs/plugs near each butt joint.
		nailFac = twdpEndNailFactor(lx, ly, pw, ph, 0.035)
	}

	return twdpCell{
		idX:        col,
		idY:        row,
		idGroup:    6,
		along:      lx,
		across:     ly,
		distAlong:  distAlong,
		distAcross: distAcross,
		nailFac:    nailFac,
		isShipdeck: true,
	}
}

// twdpEvalWoodGrain evaluates strictly periodic anisotropic wood rings, fine longitudinal
// fibers, and optional knot eddies for a plank.
func twdpEvalWoodGrain(along, across, phaseU, phaseV, ringMult, grainStrength, knotStrength float64, seed int64) (ringFac, fiber, knotDark, knotRough float64) {
	gu := along + phaseU
	gu -= math.Floor(gu)
	gv := across + phaseV
	gv -= math.Floor(gv)

	// Optional knot eddy deflection and darkened core.
	knotDeflect := 0.0
	if knotStrength > 1e-6 {
		// Deterministic knot placement per plank; presence probability scales with knotStrength.
		if twdpHash1F(11, seed+13) < 0.30+0.65*knotStrength {
			ku := 0.15 + 0.70*twdpHash1F(17, seed+29)
			kv := 0.22 + 0.56*twdpHash1F(23, seed+47)
			// Periodic shortest delta along U so decking knots wrap cleanly.
			du := along - ku
			du -= math.Round(du)
			dv := across - kv
			// Elliptical knot stretched slightly along the grain.
			rx := 0.065 + 0.045*knotStrength
			ry := 0.16 + 0.10*knotStrength
			nd := math.Hypot(du/rx, dv/ry)
			if nd < 2.6 {
				// Push surrounding wood rings around the knot eddy.
				falloff := math.Exp(-nd * nd * 0.65)
				sign := 1.0
				if dv < 0 {
					sign = -1.0
				}
				knotDeflect = sign * falloff * (0.45 + 0.55*knotStrength)
				// Dark knot core and slightly rough ring collar.
				core := 1.0 - twdpSmoothstep(0.28, 0.92, nd)
				knotDark = core * (0.55 + 0.40*knotStrength)
				knotRough = (1.0 - twdpSmoothstep(0.35, 1.25, nd)) * (0.45 + 0.45*knotStrength)
			}
		}
	}

	// Anisotropic periodic fBm turbulence stretched along the plank length.
	turb := twdpPeriodicFBM(gu, gv, 2, 6, 4, seed+17)
	fineTurb := twdpPeriodicFBM(gu, gv, 6, 18, 2, seed+59)
	wave := 0.14 * math.Sin(2.0*math.Pi*gu+twdpHash1F(7, seed+83)*2.0*math.Pi)

	ringCount := math.Max(2.0, math.Round(5.0*ringMult))
	phase := (gv*ringCount + 0.85*turb + 0.16*fineTurb + wave + knotDeflect) * 2.0 * math.Pi
	base := 0.5 + 0.5*math.Sin(phase+0.24*math.Sin(2.0*phase))
	ringFac = math.Pow(base, 2.0)

	// Fine high-frequency longitudinal wood fibers / vessel streaks.
	fiber = twdpPeriodicFBM(gu, gv, 4, 48, 2, seed+293)
	if grainStrength <= 1e-6 {
		return 0.5, 0.0, knotDark, knotRough
	}
	return ringFac, fiber, knotDark, knotRough
}

// twdpSeamBevelProfile computes (grooveFac, bevelFac) in [0, 1] from normalized edge distance.
func twdpSeamBevelProfile(dist, gap, bevel float64) (grooveFac, bevelFac float64) {
	if gap > 1e-9 {
		// Soft anti-aliased edge at the seam wall.
		aa := math.Max(gap*0.18, 0.002)
		grooveFac = 1.0 - twdpSmoothstep(gap-aa, gap+aa, dist)
	}
	if bevel > 1e-9 {
		start := gap
		end := start + bevel
		bevelFac = 1.0 - twdpSmoothstep(start, end, dist)
	}
	return grooveFac, bevelFac
}

// twdpEndNailFactor returns a [0, 1] mask for two recessed nail/plug dots near each end of a plank.
func twdpEndNailFactor(along, across, pw, ph, endOffset float64) float64 {
	dxL := math.Abs(along-endOffset) * pw
	dxR := math.Abs(along-(1.0-endOffset)) * pw
	dx := math.Min(dxL, dxR)

	dy1 := math.Abs(across-0.24) * ph
	dy2 := math.Abs(across-0.76) * ph
	dy := math.Min(dy1, dy2)

	radius := math.Min(pw, ph) * 0.055
	return twdpDotFactor(dx, dy, radius)
}

func twdpDotFactor(dx, dy, radius float64) float64 {
	if radius <= 1e-6 {
		return 0
	}
	dist := math.Hypot(dx, dy)
	if dist >= radius*1.5 {
		return 0
	}
	return 1.0 - twdpSmoothstep(radius*0.55, radius*1.35, dist)
}

// twdpPeriodicFBM evaluates multi-octave strictly 2D-periodic value noise in [-1, 1].
func twdpPeriodicFBM(u, v float64, baseFreqX, baseFreqY, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	fx := baseFreqX
	fy := baseFreqY
	for i := range octaves {
		n := twdpPeriodicNoise(u, v, fx, fy, seed+int64(i)*997)
		sum += (n*2.0 - 1.0) * amp
		norm += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

// twdpPeriodicNoise evaluates smooth 2D value noise strictly periodic on [0, 1)^2.
func twdpPeriodicNoise(u, v float64, freqX, freqY int, seed int64) float64 {
	x := u * float64(freqX)
	y := v * float64(freqY)
	ix0 := int(math.Floor(x))
	iy0 := int(math.Floor(y))
	tx := x - float64(ix0)
	ty := y - float64(iy0)

	sx := tx * tx * tx * (tx*(tx*6.0-15.0) + 10.0)
	sy := ty * ty * ty * (ty*(ty*6.0-15.0) + 10.0)

	x0 := twdpMod(ix0, freqX)
	x1 := twdpMod(ix0+1, freqX)
	y0 := twdpMod(iy0, freqY)
	y1 := twdpMod(iy0+1, freqY)

	v00 := twdpHash2F(x0, y0, seed)
	v10 := twdpHash2F(x1, y0, seed)
	v01 := twdpHash2F(x0, y1, seed)
	v11 := twdpHash2F(x1, y1, seed)

	nx0 := twdpLerp(v00, v10, sx)
	nx1 := twdpLerp(v01, v11, sx)
	return twdpLerp(nx0, nx1, sy)
}

func twdpSeamMAE(img *image.NRGBA) (horiz, vert float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 1 || h <= 1 {
		return 0, 0
	}
	hSum := 0.0
	for y := range h {
		oL := y * img.Stride
		oR := y*img.Stride + (w-1)*4
		hSum += math.Abs(float64(img.Pix[oL+0])-float64(img.Pix[oR+0])) +
			math.Abs(float64(img.Pix[oL+1])-float64(img.Pix[oR+1])) +
			math.Abs(float64(img.Pix[oL+2])-float64(img.Pix[oR+2]))
	}
	vSum := 0.0
	for x := range w {
		oT := x * 4
		oB := (h-1)*img.Stride + x*4
		vSum += math.Abs(float64(img.Pix[oT+0])-float64(img.Pix[oB+0])) +
			math.Abs(float64(img.Pix[oT+1])-float64(img.Pix[oB+1])) +
			math.Abs(float64(img.Pix[oT+2])-float64(img.Pix[oB+2]))
	}
	horiz = hSum / (float64(h) * 3.0 * 255.0)
	vert = vSum / (float64(w) * 3.0 * 255.0)
	return horiz, vert
}

func twdpHash1F(x int, seed int64) float64 {
	return twdpHash3F(x, 0, 0, seed)
}

func twdpHash2F(x, y int, seed int64) float64 {
	return twdpHash3F(x, y, 0, seed)
}

func twdpHash3F(x, y, z int, seed int64) float64 {
	h := uint64(0x6a09e667f3bcc909) ^
		uint64(seed)*0x9e3779b97f4a7c15 ^
		uint64(int64(x))*0xbf58476d1ce4e5b9 ^
		uint64(int64(y))*0x94d049bb133111eb ^
		uint64(int64(z))*0xd6e8feb86659fd93
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func twdpParseHexRGB(s string) ([3]float64, error) {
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

func twdpSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := twdpClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func twdpMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func twdpClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func twdpLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func twdpQuantizeU8(v float64) uint8 {
	v = twdpClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func twdpRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
