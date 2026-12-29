package mediatexwear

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

// TexWallpaperPattern names a seamless procedural interior wallpaper motif pattern.
type TexWallpaperPattern string

const (
	TexWallpaperDamask   TexWallpaperPattern = "damask"
	TexWallpaperArtDeco  TexWallpaperPattern = "artdeco"
	TexWallpaperStripes  TexWallpaperPattern = "stripes"
	TexWallpaperSeigaiha TexWallpaperPattern = "seigaiha"
	TexWallpaperTrellis  TexWallpaperPattern = "trellis"
)

// TexWallpaperMode names the primary output channel produced by texwallpaper.
type TexWallpaperMode string

const (
	TexWallpaperModeAlbedo    TexWallpaperMode = "albedo"
	TexWallpaperModeHeight    TexWallpaperMode = "height"
	TexWallpaperModeRoughness TexWallpaperMode = "roughness"
	TexWallpaperModeMetallic  TexWallpaperMode = "metallic"
)

const (
	DefaultTexWallpaperWidth        = 512
	DefaultTexWallpaperHeight       = 512
	MinTexWallpaperDim              = 1
	MaxTexWallpaperDim              = 4096
	DefaultTexWallpaperPattern      = TexWallpaperDamask
	DefaultTexWallpaperMode         = TexWallpaperModeAlbedo
	DefaultTexWallpaperScale        = 4
	MinTexWallpaperScale            = 1
	MaxTexWallpaperScale            = 32
	DefaultTexWallpaperAge          = 0.0
	MinTexWallpaperAge              = 0.0
	MaxTexWallpaperAge              = 1.0
	DefaultTexWallpaperBgColor      = "#263c35"
	DefaultTexWallpaperPatternColor = "#c9a45c"
	DefaultTexWallpaperSeed         = int64(1)
)

// ListTexWallpaperPatterns returns all supported wallpaper patterns in canonical order.
func ListTexWallpaperPatterns() []string {
	return []string{
		string(TexWallpaperDamask),
		string(TexWallpaperArtDeco),
		string(TexWallpaperStripes),
		string(TexWallpaperSeigaiha),
		string(TexWallpaperTrellis),
	}
}

// ParseTexWallpaperPattern validates and normalizes a wallpaper pattern name.
func ParseTexWallpaperPattern(raw string) (TexWallpaperPattern, error) {
	p := TexWallpaperPattern(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexWallpaperDamask, TexWallpaperArtDeco, TexWallpaperStripes, TexWallpaperSeigaiha, TexWallpaperTrellis:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex wallpaper pattern %q (want %s)", raw, strings.Join(ListTexWallpaperPatterns(), ", "))
	}
}

// ListTexWallpaperModes returns all supported output modes in canonical order.
func ListTexWallpaperModes() []string {
	return []string{
		string(TexWallpaperModeAlbedo),
		string(TexWallpaperModeHeight),
		string(TexWallpaperModeRoughness),
		string(TexWallpaperModeMetallic),
	}
}

// ParseTexWallpaperMode validates and normalizes a wallpaper output mode name.
func ParseTexWallpaperMode(raw string) (TexWallpaperMode, error) {
	m := TexWallpaperMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexWallpaperModeAlbedo, TexWallpaperModeHeight, TexWallpaperModeRoughness, TexWallpaperModeMetallic:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex wallpaper mode %q (want %s)", raw, strings.Join(ListTexWallpaperModes(), ", "))
	}
}

// TexWallpaperOptions configures GenerateTexWallpaper, GenerateTexWallpaperMaps,
// and GenerateTexWallpaperFile.
type TexWallpaperOptions struct {
	Width        int
	Height       int
	Pattern      TexWallpaperPattern
	Mode         TexWallpaperMode
	Scale        int
	Age          float64
	BgColor      string
	PatternColor string
	Seed         int64
	OutHeight    string
	OutRoughness string
	OutMetallic  string
}

// DefaultTexWallpaperOptions returns TexWallpaperOptions populated with defaults.
func DefaultTexWallpaperOptions() TexWallpaperOptions {
	return TexWallpaperOptions{
		Width:        DefaultTexWallpaperWidth,
		Height:       DefaultTexWallpaperHeight,
		Pattern:      DefaultTexWallpaperPattern,
		Mode:         DefaultTexWallpaperMode,
		Scale:        DefaultTexWallpaperScale,
		Age:          DefaultTexWallpaperAge,
		BgColor:      DefaultTexWallpaperBgColor,
		PatternColor: DefaultTexWallpaperPatternColor,
		Seed:         DefaultTexWallpaperSeed,
	}
}

// TexWallpaperMaps holds the primary mode image plus any requested auxiliary PBR maps.
type TexWallpaperMaps struct {
	Primary   *image.NRGBA
	Height    *image.NRGBA
	Roughness *image.NRGBA
	Metallic  *image.NRGBA
}

// TexWallpaperReport summarizes a generated procedural wallpaper texture set.
type TexWallpaperReport struct {
	Output         string  `json:"output,omitempty"`
	OutHeight      string  `json:"outHeight,omitempty"`
	OutRoughness   string  `json:"outRoughness,omitempty"`
	OutMetallic    string  `json:"outMetallic,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Pattern        string  `json:"pattern"`
	Mode           string  `json:"mode"`
	Scale          int     `json:"scale"`
	Age            float64 `json:"age"`
	Seed           int64   `json:"seed"`
	MotifFraction  float64 `json:"motifFraction"`
	MeanLuminance  float64 `json:"meanLuminance"`
	ContrastStdDev float64 `json:"contrastStdDev"`
	HorizSeamMAE   float64 `json:"horizSeamMAE"`
	VertSeamMAE    float64 `json:"vertSeamMAE"`
}

type twlpParams struct {
	width         int
	height        int
	pattern       TexWallpaperPattern
	mode          TexWallpaperMode
	scale         int
	age           float64
	bgColor       [3]float64
	patternColor  [3]float64
	seed          int64
	wantHeight    bool
	wantRoughness bool
	wantMetallic  bool
}

type twlpMotif struct {
	mask      float64 // [0, 1] motif coverage
	emboss    float64 // [0, 1] raised relief profile
	foil      float64 // [0, 1] metallic foil / satin accent weight
	ribDetail float64 // [-1, 1] fine directional motif engraving
}

type twlpSample struct {
	albedo    [3]float64
	height    float64
	roughness float64
	metallic  float64
	motifMask float64
}

// GenerateTexWallpaper synthesizes a single primary wallpaper texture matching opts.Mode.
func GenerateTexWallpaper(opts TexWallpaperOptions) (*image.NRGBA, TexWallpaperReport, error) {
	maps, report, err := GenerateTexWallpaperMaps(opts)
	if err != nil {
		return nil, TexWallpaperReport{}, err
	}
	return maps.Primary, report, nil
}

// GenerateTexWallpaperMaps synthesizes the primary mode image and any auxiliary maps
// requested via OutHeight, OutRoughness, or OutMetallic in a single deterministic pass.
func GenerateTexWallpaperMaps(opts TexWallpaperOptions) (TexWallpaperMaps, TexWallpaperReport, error) {
	p, err := twlpResolveParams(opts)
	if err != nil {
		return TexWallpaperMaps{}, TexWallpaperReport{}, err
	}

	primary := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	var heightImg, roughImg, metalImg *image.NRGBA
	if p.wantHeight {
		heightImg = image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	}
	if p.wantRoughness {
		roughImg = image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	}
	if p.wantMetallic {
		metalImg = image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	}

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	lumaSum := 0.0
	lumaSqSum := 0.0
	motifCount := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * primary.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := twlpEval(p, u, v)

			if s.motifMask >= 0.5 {
				motifCount += 1.0
			}

			var r8, g8, b8 uint8
			switch p.mode {
			case TexWallpaperModeHeight:
				q := twlpQuantizeU8(s.height)
				r8, g8, b8 = q, q, q
			case TexWallpaperModeRoughness:
				q := twlpQuantizeU8(s.roughness)
				r8, g8, b8 = q, q, q
			case TexWallpaperModeMetallic:
				q := twlpQuantizeU8(s.metallic)
				r8, g8, b8 = q, q, q
			default: // TexWallpaperModeAlbedo
				r8 = twlpQuantizeU8(s.albedo[0])
				g8 = twlpQuantizeU8(s.albedo[1])
				b8 = twlpQuantizeU8(s.albedo[2])
			}

			o := rowOff + x*4
			primary.Pix[o+0] = r8
			primary.Pix[o+1] = g8
			primary.Pix[o+2] = b8
			primary.Pix[o+3] = 255

			if heightImg != nil {
				q := twlpQuantizeU8(s.height)
				heightImg.Pix[o+0] = q
				heightImg.Pix[o+1] = q
				heightImg.Pix[o+2] = q
				heightImg.Pix[o+3] = 255
			}
			if roughImg != nil {
				q := twlpQuantizeU8(s.roughness)
				roughImg.Pix[o+0] = q
				roughImg.Pix[o+1] = q
				roughImg.Pix[o+2] = q
				roughImg.Pix[o+3] = 255
			}
			if metalImg != nil {
				q := twlpQuantizeU8(s.metallic)
				metalImg.Pix[o+0] = q
				metalImg.Pix[o+1] = q
				metalImg.Pix[o+2] = q
				metalImg.Pix[o+3] = 255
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

	hSeam, vSeam := twlpSeamMAE(primary)

	report := TexWallpaperReport{
		Width:          p.width,
		Height:         p.height,
		Pattern:        string(p.pattern),
		Mode:           string(p.mode),
		Scale:          p.scale,
		Age:            twlpRound6(p.age),
		Seed:           p.seed,
		MotifFraction:  twlpRound6(motifCount / totalPx),
		MeanLuminance:  twlpRound6(meanLuma),
		ContrastStdDev: twlpRound6(math.Sqrt(variance)),
		HorizSeamMAE:   twlpRound6(hSeam),
		VertSeamMAE:    twlpRound6(vSeam),
	}
	return TexWallpaperMaps{
		Primary:   primary,
		Height:    heightImg,
		Roughness: roughImg,
		Metallic:  metalImg,
	}, report, nil
}

// GenerateTexWallpaperFile synthesizes wallpaper texture(s) and writes PNG output(s).
func GenerateTexWallpaperFile(outPath string, opts TexWallpaperOptions) (TexWallpaperReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexWallpaperReport{}, fmt.Errorf("media: output path is required")
	}
	maps, report, err := GenerateTexWallpaperMaps(opts)
	if err != nil {
		return TexWallpaperReport{}, err
	}
	if err := twlpWritePNGFile(outPath, maps.Primary); err != nil {
		return TexWallpaperReport{}, err
	}
	report.Output = outPath

	if p := strings.TrimSpace(opts.OutHeight); p != "" && maps.Height != nil {
		if err := twlpWritePNGFile(p, maps.Height); err != nil {
			return TexWallpaperReport{}, err
		}
		report.OutHeight = p
	}
	if p := strings.TrimSpace(opts.OutRoughness); p != "" && maps.Roughness != nil {
		if err := twlpWritePNGFile(p, maps.Roughness); err != nil {
			return TexWallpaperReport{}, err
		}
		report.OutRoughness = p
	}
	if p := strings.TrimSpace(opts.OutMetallic); p != "" && maps.Metallic != nil {
		if err := twlpWritePNGFile(p, maps.Metallic); err != nil {
			return TexWallpaperReport{}, err
		}
		report.OutMetallic = p
	}

	return report, nil
}

func twlpWritePNGFile(outPath string, img *image.NRGBA) error {
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(outPath, img)
}

func twlpResolveParams(opts TexWallpaperOptions) (twlpParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexWallpaperWidth
	}
	if w < MinTexWallpaperDim || w > MaxTexWallpaperDim {
		return twlpParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexWallpaperDim, MaxTexWallpaperDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexWallpaperHeight
	}
	if h < MinTexWallpaperDim || h > MaxTexWallpaperDim {
		return twlpParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexWallpaperDim, MaxTexWallpaperDim, h)
	}

	pattern := opts.Pattern
	if strings.TrimSpace(string(pattern)) == "" {
		pattern = DefaultTexWallpaperPattern
	}
	pattern, err := ParseTexWallpaperPattern(string(pattern))
	if err != nil {
		return twlpParams{}, fmt.Errorf("media: %w", err)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexWallpaperMode
	}
	mode, err = ParseTexWallpaperMode(string(mode))
	if err != nil {
		return twlpParams{}, fmt.Errorf("media: %w", err)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexWallpaperScale
	}
	if scale < MinTexWallpaperScale || scale > MaxTexWallpaperScale {
		return twlpParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexWallpaperScale, MaxTexWallpaperScale, scale)
	}

	age := opts.Age
	if math.IsNaN(age) || math.IsInf(age, 0) || age < MinTexWallpaperAge || age > MaxTexWallpaperAge {
		return twlpParams{}, fmt.Errorf("media: age must be between %g and %g, got %v", MinTexWallpaperAge, MaxTexWallpaperAge, age)
	}

	bgHex := strings.TrimSpace(opts.BgColor)
	if bgHex == "" {
		bgHex = DefaultTexWallpaperBgColor
	}
	bgColor, err := twlpParseHexRGB(bgHex)
	if err != nil {
		return twlpParams{}, diag.Usagef("-bg-color: %v", err)
	}

	patHex := strings.TrimSpace(opts.PatternColor)
	if patHex == "" {
		patHex = DefaultTexWallpaperPatternColor
	}
	patternColor, err := twlpParseHexRGB(patHex)
	if err != nil {
		return twlpParams{}, diag.Usagef("-pattern-color: %v", err)
	}

	return twlpParams{
		width:         w,
		height:        h,
		pattern:       pattern,
		mode:          mode,
		scale:         scale,
		age:           age,
		bgColor:       bgColor,
		patternColor:  patternColor,
		seed:          opts.Seed,
		wantHeight:    strings.TrimSpace(opts.OutHeight) != "",
		wantRoughness: strings.TrimSpace(opts.OutRoughness) != "",
		wantMetallic:  strings.TrimSpace(opts.OutMetallic) != "",
	}, nil
}

func twlpEval(p twlpParams, u, v float64) twlpSample {
	// Wrap UVs strictly onto [0, 1)^2 so every pattern and noise field is mathematically periodic.
	u = twlpWrap01(u)
	v = twlpWrap01(v)

	var motif twlpMotif
	switch p.pattern {
	case TexWallpaperArtDeco:
		motif = twlpEvalArtDeco(u, v, p.scale)
	case TexWallpaperStripes:
		motif = twlpEvalStripes(u, v, p.scale)
	case TexWallpaperSeigaiha:
		motif = twlpEvalSeigaiha(u, v, p.scale)
	case TexWallpaperTrellis:
		motif = twlpEvalTrellis(u, v, p.scale)
	default:
		motif = twlpEvalDamask(u, v, p.scale)
	}

	// Fine linen / laid-paper cross-weave grain (strictly periodic).
	weavePeriod := 32 * p.scale
	if weavePeriod > 192 {
		weavePeriod = 192
	}
	weaveX := math.Sin(2.0 * math.Pi * u * float64(weavePeriod))
	weaveY := math.Sin(2.0 * math.Pi * v * float64(weavePeriod))
	fiberFine := twlpPeriodicFBM(u, v, 16, 16, 3, p.seed+101)
	fiberMicro := twlpPeriodicValueNoise(u, v, 48, 48, p.seed+211)
	paperWeave := 0.45*(weaveX*0.5+0.5) + 0.35*(weaveY*0.5+0.5) + 0.20*fiberMicro
	paperGrain := (fiberFine - 0.5) * 0.08

	// Vertical wallpaper strip seam lines (periodic across strip boundaries).
	strips := p.scale / 2
	if strips < 1 {
		strips = 1
	}
	stripPhase := twlpWrap01(u * float64(strips))
	seamDist := math.Min(stripPhase, 1.0-stripPhase)
	seamGroove := 1.0 - twlpSmoothstep(0.0, 0.012, seamDist)
	// Slight lap highlight right next to the seam.
	seamEdge := twlpSmoothstep(0.008, 0.016, seamDist) * (1.0 - twlpSmoothstep(0.016, 0.032, seamDist))

	// Base albedo before aging: paper field blended with embossed motif.
	paperCol := twlpScaleRGB(p.bgColor, 1.0+paperGrain+(paperWeave-0.5)*0.05)
	motifShade := 0.90 + 0.18*motif.emboss + 0.06*motif.ribDetail
	motifCol := twlpScaleRGB(p.patternColor, motifShade)

	// Subtle emboss drop-edge darkening around raised motif perimeter.
	edgeAO := motif.mask * (1.0 - motif.emboss) * 0.20
	albedo := twlpLerpRGB(paperCol, motifCol, motif.mask)
	albedo = twlpScaleRGB(albedo, 1.0-edgeAO-0.14*seamGroove+0.03*seamEdge)

	// Base height: laid paper substrate + raised embossed motif - strip seam groove.
	baseHeight := 0.42 + (paperWeave-0.5)*0.055 + (fiberFine-0.5)*0.04
	embossHeight := 0.46*motif.emboss + 0.04*motif.mask*motif.ribDetail
	height := baseHeight + embossHeight - 0.14*seamGroove + 0.02*seamEdge

	// Base roughness: matte paper (~0.82) vs satin/metallic embossed ink/foil (~0.35).
	paperRough := 0.82 + (fiberFine-0.5)*0.07 + (paperWeave-0.5)*0.03
	motifRough := 0.35 - 0.06*motif.foil + 0.05*(1.0-motif.emboss)
	roughness := twlpLerp(paperRough, motifRough, motif.mask)
	roughness += 0.08 * seamGroove

	// Base metallic: gold/foil sheen on embossed motif vs non-metallic paper.
	metallic := motif.mask * motif.foil

	// Optional antique / horror-mansion aging (-age 0..1).
	if p.age > 0 {
		age := p.age

		// Broad water-stain / dampness blotches with darker tide-mark rings.
		stainBase := twlpPeriodicFBM(u, v, 3, 3, 4, p.seed+307)
		// Subtle vertical gravity drip streaks in stain field.
		dripNoise := twlpPeriodicFBM(u, v, 8, 2, 3, p.seed+409)
		stainField := 0.72*stainBase + 0.28*dripNoise

		stainMask := twlpSmoothstep(0.68-0.38*age, 0.86-0.25*age, stainField) * age
		// Tide ring concentrates at the border of water stains.
		tideRing := math.Exp(-math.Pow((stainField-(0.72-0.30*age))/0.055, 2.0)) * age * 0.65

		// Mildew / foxing speckles (dark brownish-green spots).
		mildewRaw := twlpPeriodicFBM(u, v, 9, 9, 3, p.seed+521)
		mildewSpeck := twlpPeriodicValueNoise(u, v, 24, 24, p.seed+613)
		mildew := twlpSmoothstep(0.76-0.24*age, 0.90-0.16*age, 0.65*mildewRaw+0.35*mildewSpeck) * age

		// Faded/rubbed motif wear patches.
		wearRaw := twlpPeriodicFBM(u, v, 5, 5, 3, p.seed+733)
		wear := twlpSmoothstep(0.64-0.30*age, 0.84-0.20*age, wearRaw) * age * 0.75

		// Uniform antique yellowing patina.
		yellowCol := [3]float64{0.62, 0.52, 0.34}
		albedo = twlpLerpRGB(albedo, twlpMulRGB(albedo, [3]float64{1.04, 0.95, 0.76}), age*0.55)
		albedo = twlpLerpRGB(albedo, yellowCol, stainMask*0.42)

		// Water-stain tide ring darkening.
		tideCol := [3]float64{0.34, 0.24, 0.14}
		albedo = twlpLerpRGB(albedo, tideCol, tideRing*0.48)

		// Mildew / damp mold blotches.
		mildewCol := [3]float64{0.18, 0.20, 0.13}
		albedo = twlpLerpRGB(albedo, mildewCol, mildew*0.65)

		// Worn / faded motif reveals underlying dulled paper.
		wornPaper := twlpLerpRGB(paperCol, yellowCol, 0.35*age)
		albedo = twlpLerpRGB(albedo, wornPaper, wear*motif.mask*0.65)

		// Aging roughens glossy ink/foil, raises damp buckling slightly, and dulls metallic sheen.
		roughness = twlpLerp(roughness, 0.92, twlpClamp01(0.45*stainMask+0.55*mildew+0.50*wear))
		metallic *= (1.0 - twlpClamp01(0.50*age+0.50*wear+0.40*mildew))
		height += (stainBase - 0.5) * 0.08 * age
		height -= wear * 0.10 * motif.emboss
	}

	return twlpSample{
		albedo: [3]float64{
			twlpClamp01(albedo[0]),
			twlpClamp01(albedo[1]),
			twlpClamp01(albedo[2]),
		},
		height:    twlpClamp01(height),
		roughness: twlpClamp01(roughness),
		metallic:  twlpClamp01(metallic),
		motifMask: twlpClamp01(motif.mask),
	}
}

// twlpEvalDamask evaluates a seamless Victorian symmetrical fleur-de-lis & diamond-ogee brocade motif.
func twlpEvalDamask(u, v float64, scale int) twlpMotif {
	s := float64(scale)
	gx := u * s
	gy := v * s

	// Evaluate on two interlocking half-drop lattices so motifs nestle inside ogee diamonds.
	m1 := twlpDamaskCell(twlpWrap01(gx)-0.5, twlpWrap01(gy)-0.5)
	m2 := twlpDamaskCell(twlpWrap01(gx+0.5)-0.5, twlpWrap01(gy+0.5)-0.5)

	// Combine with smooth priority so interlocking scrolls never clip awkwardly.
	mask := math.Max(m1.mask, m2.mask)
	emboss := math.Max(m1.emboss, m2.emboss)
	rib := m1.ribDetail
	if m2.mask > m1.mask {
		rib = m2.ribDetail
	}

	// Add delicate ogee lattice vine framing connecting the interlocking diamonds.
	fx := twlpWrap01(gx) - 0.5
	fy := twlpWrap01(gy) - 0.5
	ax := math.Abs(fx)
	ay := math.Abs(fy)
	ogeeCurve := 0.25 * (1.0 + math.Cos(2.0*math.Pi*ay))
	distOgee := math.Abs(ax - ogeeCurve)
	vine := 1.0 - twlpSmoothstep(0.012, 0.028, distOgee)
	// Delicate double inner bead along the ogee curve.
	vineInner := 1.0 - twlpSmoothstep(0.008, 0.018, math.Abs(distOgee-0.038))
	vineMask := math.Max(vine, 0.65*vineInner)
	vineEmboss := math.Max(vine*0.75, vineInner*0.50)

	mask = math.Max(mask, vineMask)
	emboss = math.Max(emboss, vineEmboss)

	// Fine woven brocade sheen inside embossed motif.
	foil := 0.58 * (0.65 + 0.35*emboss)
	return twlpMotif{
		mask:      twlpClamp01(mask),
		emboss:    twlpClamp01(emboss),
		foil:      twlpClamp01(foil),
		ribDetail: rib,
	}
}

func twlpDamaskCell(lx, ly float64) twlpMotif {
	// Horizontal bilateral symmetry.
	ax := math.Abs(lx)

	// 1. Central tall fleur-de-lis spear petal (pointed teardrop along center axis).
	spearY := (ly - 0.09) / 0.25
	spearWidth := 0.095 * math.Max(0.0, 1.0-spearY*spearY) * (1.0 - 0.35*twlpClamp01(spearY))
	dSpear := math.Hypot(ax/math.Max(spearWidth, 0.001), spearY) - 1.0
	if spearWidth <= 0.001 {
		dSpear = 1.0
	}
	spear := 1.0 - twlpSmoothstep(-0.18, 0.12, dSpear)

	// 2. Sweeping symmetrical acanthus side petals fanning out and curling back.
	// Parametric distance approximation via rotated, curved arch.
	sideT := twlpClamp01((ly + 0.08) / 0.26)
	sideCenterX := 0.05 + 0.16*math.Sin(sideT*math.Pi*0.88) + 0.03*sideT*sideT
	sideCenterY := -0.07 + 0.24*sideT - 0.05*math.Pow(twlpClamp01((sideT-0.65)/0.35), 2.0)
	sideRad := 0.055 * math.Sin(sideT*math.Pi*0.92+0.12)
	dSide := math.Hypot(ax-sideCenterX, ly-sideCenterY) - sideRad
	side := 1.0 - twlpSmoothstep(-0.015, 0.016, dSide)

	// Outer secondary scroll curling outward from the mid-waist.
	scrollT := twlpClamp01((ax - 0.06) / 0.20)
	scrollY := -0.04 + 0.10*math.Sin(scrollT*math.Pi) - 0.08*scrollT*scrollT
	scrollRad := 0.034 * (1.0 - 0.45*scrollT)
	dScroll := math.Hypot(ax-(0.06+0.20*scrollT), ly-scrollY) - scrollRad
	scroll := 1.0 - twlpSmoothstep(-0.012, 0.014, dScroll)

	// 3. Horizontal Victorian collar / tie band with raised center boss.
	dCollar := math.Max(ax-0.11, math.Abs(ly+0.075)-0.022)
	collar := 1.0 - twlpSmoothstep(-0.008, 0.012, dCollar)
	boss := 1.0 - twlpSmoothstep(0.024, 0.042, math.Hypot(ax, ly+0.075))

	// 4. Lower hanging trefoil finial.
	finY := (-0.18 - ly) / 0.14
	finWidth := 0.075 * math.Max(0.0, 1.0-finY*finY)
	dFin := math.Hypot(ax/math.Max(finWidth, 0.001), finY) - 1.0
	if finWidth <= 0.001 {
		dFin = 1.0
	}
	finial := 1.0 - twlpSmoothstep(-0.18, 0.14, dFin)

	// Lower small flanking curls.
	dLowCurl := math.Hypot(ax-0.095, ly+0.165) - 0.032
	lowCurl := 1.0 - twlpSmoothstep(-0.010, 0.014, dLowCurl)

	mask := math.Max(spear, math.Max(side, math.Max(scroll, math.Max(collar, math.Max(boss, math.Max(finial, lowCurl))))))

	// Sculpted embossed crown profile (stronger height in petal interiors & center boss).
	crown := 0.72*mask + 0.20*boss + 0.12*spear*(1.0-twlpClamp01(ax/0.07))
	emboss := twlpClamp01(crown) * mask

	// Fine directional brocade ribbing inside the fleur-de-lis.
	rib := math.Sin((ax*28.0 + ly*16.0) * 2.0 * math.Pi)

	return twlpMotif{
		mask:      twlpClamp01(mask),
		emboss:    twlpClamp01(emboss),
		ribDetail: rib,
	}
}

// twlpEvalArtDeco evaluates 1920s Great Gatsby overlapping scalloped golden sunburst fan arcs.
func twlpEvalArtDeco(u, v float64, scale int) twlpMotif {
	// Half-drop fan tessellation: horizontal repeat = scale, vertical row repeat = 2*scale.
	// Using row spacing 0.5 in cell space ensures exact periodicity on [0, 1)^2.
	s := float64(scale)
	gx := u * s
	// Shift by a quarter-cell vertically so tile boundaries pass smoothly through fans
	// rather than straddling a hard row-occlusion edge.
	gy := v*s + 0.25

	// Fan radius in cell units (slightly > 0.5 so staggered fans interlock cleanly).
	const fanR = 0.54
	baseRow := int(math.Floor(gy * 2.0))

	// Check staggered rows from front (higher row index) to back (lower row index)
	// so foreground scalloped fans cleanly occlude background fans.
	bestFound := false
	var bestDX, bestDY, bestR float64

	for dr := 1; dr >= -2; dr-- {
		row := baseRow + dr
		xShift := 0.0
		if row&1 != 0 {
			xShift = 0.5
		}
		cy := float64(row) * 0.5
		dy := gy - cy
		if dy < 0 || dy > fanR {
			continue
		}
		col := math.Floor(gx - xShift + 0.5)
		cx := col + xShift
		dx := gx - cx
		r := math.Hypot(dx, dy)
		if r <= fanR {
			bestFound = true
			bestDX = dx
			bestDY = dy
			bestR = r
			break
		}
	}

	if !bestFound {
		return twlpMotif{}
	}

	rn := bestR / fanR // normalized radius in [0, 1]
	// Angle from vertical center axis: 0 at top, +-pi/2 at left/right base.
	ang := math.Atan2(bestDX, math.Max(bestDY, 1e-6))

	// Outer double scalloped gold rim.
	outerRim := 1.0 - twlpSmoothstep(0.014, 0.032, math.Abs(rn-0.955))
	secondRim := 1.0 - twlpSmoothstep(0.010, 0.024, math.Abs(rn-0.865))
	midArc := 1.0 - twlpSmoothstep(0.010, 0.024, math.Abs(rn-0.61))
	innerArc := 1.0 - twlpSmoothstep(0.012, 0.026, math.Abs(rn-0.33))
	hubDot := 1.0 - twlpSmoothstep(0.11, 0.16, rn)

	// Crisp geometric sunburst rays (9 rays across the 180-degree fan).
	const rayCount = 8.0
	rayPhase := math.Abs(twlpWrap01(ang/math.Pi*rayCount+0.5) - 0.5)
	// Convert angular distance to approximate arc-width so rays keep consistent stroke thickness.
	rayArcDist := rayPhase * math.Max(rn, 0.18) * (math.Pi / rayCount)
	rays := (1.0 - twlpSmoothstep(0.011, 0.024, rayArcDist)) * twlpSmoothstep(0.14, 0.22, rn) * (1.0 - twlpSmoothstep(0.92, 0.97, rn))

	// Stepped Art-Deco chevron / ziggurat accent between inner and middle arcs.
	chevronR := 0.47 + 0.05*math.Cos(ang*6.0)
	chevron := (1.0 - twlpSmoothstep(0.010, 0.022, math.Abs(rn-chevronR))) * twlpSmoothstep(0.28, 0.34, rn)

	mask := math.Max(outerRim, math.Max(secondRim, math.Max(midArc, math.Max(innerArc, math.Max(hubDot, math.Max(rays, chevron))))))
	emboss := twlpClamp01(0.75*mask + 0.25*outerRim + 0.15*hubDot)
	// Strong Art-Deco metallic gold foil sheen on the motif lines.
	foil := 0.78 * (0.65 + 0.35*emboss)
	rib := math.Sin(rn * 18.0 * math.Pi)

	return twlpMotif{
		mask:      twlpClamp01(mask),
		emboss:    twlpClamp01(emboss),
		foil:      twlpClamp01(foil),
		ribDetail: rib,
	}
}

// twlpEvalStripes evaluates classic manor/hotel alternating matte & satin vertical
// pinstripe bands with delicate bead/filigree borders.
func twlpEvalStripes(u, v float64, scale int) twlpMotif {
	s := float64(scale)
	fx := twlpWrap01(u * s)
	// Periodic bead/filigree repeat along Y (integer multiple of scale).
	beadRepeat := float64(scale * 8)
	fy := twlpWrap01(v * beadRepeat)

	// Wide satin stripe centered at fx = 0.25 (width 0.34: [0.08, 0.42]).
	distMain := math.Abs(fx - 0.25)
	mainBand := 1.0 - twlpSmoothstep(0.155, 0.175, distMain)

	// Fine vertical satin micro-ribbing inside the wide band.
	satinRib := math.Sin(fx * 24.0 * 2.0 * math.Pi)

	// Flanking crisp pinstripes on either side of the wide satin band.
	pin1 := 1.0 - twlpSmoothstep(0.008, 0.018, math.Abs(fx-0.035))
	pin2 := 1.0 - twlpSmoothstep(0.008, 0.018, math.Abs(fx-0.465))
	// Center thin pinstripe inside the matte field (fx = 0.75).
	centerPin := 1.0 - twlpSmoothstep(0.007, 0.016, math.Abs(fx-0.75))

	// Delicate vertical beaded / diamond filigree along the satin border transitions (fx = 0.062, 0.438).
	beadY := fy - 0.5
	dBeadL := math.Hypot((fx-0.062)*8.0, beadY*2.2)
	dBeadR := math.Hypot((fx-0.438)*8.0, beadY*2.2)
	beadL := 1.0 - twlpSmoothstep(0.16, 0.28, dBeadL)
	beadR := 1.0 - twlpSmoothstep(0.16, 0.28, dBeadR)
	beads := math.Max(beadL, beadR)

	// Secondary subtle diamond pip along the center matte pinstripe.
	dCenterPip := math.Abs(fx-0.75)*10.0 + math.Abs(beadY)*1.8
	centerPip := 1.0 - twlpSmoothstep(0.16, 0.28, dCenterPip)

	motifLines := math.Max(pin1, math.Max(pin2, math.Max(centerPin, math.Max(beads, centerPip))))
	mask := math.Max(mainBand*0.88, motifLines)

	// Emboss: satin band is gently raised, pinstripes and beads stand higher.
	emboss := math.Max(mainBand*0.58, motifLines*0.92)
	// Satin band has subtle sheen; pinstripes and beads carry stronger metallic glint.
	foil := math.Max(mainBand*0.24, motifLines*0.48)

	return twlpMotif{
		mask:      twlpClamp01(mask),
		emboss:    twlpClamp01(emboss),
		foil:      twlpClamp01(foil),
		ribDetail: satinRib * mainBand,
	}
}

// twlpEvalSeigaiha evaluates traditional Japanese overlapping concentric ocean-wave fan scales.
func twlpEvalSeigaiha(u, v float64, scale int) twlpMotif {
	s := float64(scale)
	gx := u * s
	gy := v * s

	// Classic Seigaiha geometry: circles of radius 0.525 spaced by 1.0 in X and 0.5 in Y,
	// staggered by 0.5 in X every half-row. 2*scale rows wrap seamlessly in Y.
	const waveR = 0.525
	baseRow := int(math.Floor(gy * 2.0))

	bestFound := false
	bestR := 0.0

	// Check from lower (frontmost) row to upper (background) row for crisp overlapping wave scales.
	for dr := 2; dr >= -2; dr-- {
		row := baseRow + dr
		xShift := 0.0
		if row&1 != 0 {
			xShift = 0.5
		}
		cy := float64(row) * 0.5
		dy := gy - cy
		if math.Abs(dy) > waveR {
			continue
		}
		col := math.Floor(gx - xShift + 0.5)
		cx := col + xShift
		dx := gx - cx
		r := math.Hypot(dx, dy)
		if r <= waveR {
			bestFound = true
			bestR = r / waveR
			break
		}
	}

	if !bestFound {
		return twlpMotif{}
	}

	// Four concentric crisp ocean-wave arcs per scale (outer rim + 3 inner rings + center crest).
	const rings = 4.0
	ringPhase := math.Abs(twlpWrap01(bestR*rings) - 0.5)
	// Crisp arc band with clean paper valleys between concentric ink/gold arcs.
	arcMask := 1.0 - twlpSmoothstep(0.16, 0.28, ringPhase)
	// Emphasize the outermost rim of each scale so overlapping scales read unmistakably.
	outerRim := 1.0 - twlpSmoothstep(0.02, 0.06, math.Abs(bestR-0.96))
	centerCrest := 1.0 - twlpSmoothstep(0.10, 0.17, bestR)

	mask := math.Max(arcMask, math.Max(outerRim, centerCrest))
	emboss := twlpClamp01(0.68*arcMask + 0.30*outerRim + 0.22*centerCrest)
	// Gold-ink lacquer sheen on Seigaiha arcs.
	foil := 0.52 * (0.60 + 0.40*emboss)
	rib := math.Cos(bestR * rings * 2.0 * math.Pi)

	return twlpMotif{
		mask:      twlpClamp01(mask),
		emboss:    twlpClamp01(emboss),
		foil:      twlpClamp01(foil),
		ribDetail: rib,
	}
}

// twlpEvalTrellis evaluates vintage geometric quatrefoil / diamond lattice parlor wallpaper
// with subtle medallion intersections.
func twlpEvalTrellis(u, v float64, scale int) twlpMotif {
	s := float64(scale)
	fx := twlpWrap01(u * s)
	fy := twlpWrap01(v * s)

	// 1. Crisscrossing diamond lattice bands (strictly periodic in [0, 1)^2).
	dDiag1 := math.Abs(twlpWrap01(fx-fy+0.5) - 0.5)
	dDiag2 := math.Abs(twlpWrap01(fx+fy+0.5) - 0.5)
	dLattice := math.Min(dDiag1, dDiag2)

	// Outer lattice ribbon + delicate inner pinstripe groove.
	latticeOuter := 1.0 - twlpSmoothstep(0.032, 0.050, dLattice)
	latticeGroove := 1.0 - twlpSmoothstep(0.008, 0.018, dLattice)
	lattice := twlpClamp01(latticeOuter - 0.32*latticeGroove)

	// 2. Scalloped quatrefoil ring centered at (0.5, 0.5) inside each diamond opening.
	cx := fx - 0.5
	cy := fy - 0.5
	const lobeOff = 0.145
	const lobeRad = 0.155
	dLobe := math.Min(
		math.Min(math.Hypot(cx-lobeOff, cy)-lobeRad, math.Hypot(cx+lobeOff, cy)-lobeRad),
		math.Min(math.Hypot(cx, cy-lobeOff)-lobeRad, math.Hypot(cx, cy+lobeOff)-lobeRad),
	)
	quatrefoil := 1.0 - twlpSmoothstep(0.014, 0.030, math.Abs(dLobe))

	// Small central floral pip inside the quatrefoil.
	centerPip := 1.0 - twlpSmoothstep(0.042, 0.062, math.Hypot(cx, cy))

	// 3. Raised medallion bosses at lattice intersections (0, 0) and (0.5, 0) / (0, 0.5).
	dCorner := math.Hypot(twlpWrapSigned(fx), twlpWrapSigned(fy))
	dMidX := math.Hypot(fx-0.5, twlpWrapSigned(fy))
	dMidY := math.Hypot(twlpWrapSigned(fx), fy-0.5)
	dNode := math.Min(dCorner, math.Min(dMidX, dMidY))
	medallionRing := 1.0 - twlpSmoothstep(0.012, 0.025, math.Abs(dNode-0.085))
	medallionBoss := 1.0 - twlpSmoothstep(0.036, 0.055, dNode)

	mask := math.Max(lattice, math.Max(quatrefoil, math.Max(centerPip, math.Max(medallionRing, medallionBoss))))
	emboss := twlpClamp01(0.68*lattice + 0.78*quatrefoil*(1.0-lattice) + 0.25*medallionBoss + 0.20*centerPip)
	emboss = math.Max(emboss, math.Max(quatrefoil*0.78, math.Max(medallionBoss*0.95, centerPip*0.85)))
	foil := 0.42 * (0.55 + 0.45*emboss)
	rib := math.Sin((fx + fy) * 16.0 * math.Pi)

	return twlpMotif{
		mask:      twlpClamp01(mask),
		emboss:    twlpClamp01(emboss),
		foil:      twlpClamp01(foil),
		ribDetail: rib,
	}
}

// twlpPeriodicFBM evaluates multi-octave strictly periodic 2D value noise on [0, 1)^2.
func twlpPeriodicFBM(u, v float64, basePX, basePY, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	px := basePX
	py := basePY
	for i := range octaves {
		sum += amp * twlpPeriodicValueNoise(u, v, px, py, seed+int64(i)*997)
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

// twlpPeriodicValueNoise evaluates smoothly interpolated 2D value noise periodic with integer (px, py).
func twlpPeriodicValueNoise(u, v float64, px, py int, seed int64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := twlpWrap01(u) * float64(px)
	y := twlpWrap01(v) * float64(py)
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)

	x0 = twlpModInt(x0, px)
	y0 = twlpModInt(y0, py)
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	n00 := twlpHash01(x0, y0, seed)
	n10 := twlpHash01(x1, y0, seed)
	n01 := twlpHash01(x0, y1, seed)
	n11 := twlpHash01(x1, y1, seed)

	nx0 := twlpLerp(n00, n10, sx)
	nx1 := twlpLerp(n01, n11, sx)
	return twlpLerp(nx0, nx1, sy)
}

func twlpHash01(x, y int, seed int64) float64 {
	h := uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) / float64(uint64(1)<<53)
}

func twlpParseHexRGB(raw string) ([3]float64, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	return [3]float64{
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}, nil
}

func twlpSeamMAE(img *image.NRGBA) (horiz, vert float64) {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	if w < 2 || h < 2 {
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
	horiz = hSum / (float64(h) * 3.0 * 255.0)

	vSum := 0.0
	topOff := 0
	botOff := (h - 1) * img.Stride
	for x := range w {
		oT := topOff + x*4
		oB := botOff + x*4
		vSum += math.Abs(float64(img.Pix[oT+0])-float64(img.Pix[oB+0])) +
			math.Abs(float64(img.Pix[oT+1])-float64(img.Pix[oB+1])) +
			math.Abs(float64(img.Pix[oT+2])-float64(img.Pix[oB+2]))
	}
	vert = vSum / (float64(w) * 3.0 * 255.0)
	return horiz, vert
}

func twlpWrap01(v float64) float64 {
	w := v - math.Floor(v)
	if w >= 1.0 {
		return 0.0
	}
	return w
}

func twlpWrapSigned(v float64) float64 {
	w := twlpWrap01(v)
	if w > 0.5 {
		return w - 1.0
	}
	return w
}

func twlpModInt(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func twlpClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func twlpLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func twlpLerpRGB(a, b [3]float64, t float64) [3]float64 {
	t = twlpClamp01(t)
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func twlpScaleRGB(c [3]float64, k float64) [3]float64 {
	return [3]float64{c[0] * k, c[1] * k, c[2] * k}
}

func twlpMulRGB(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] * b[0], a[1] * b[1], a[2] * b[2]}
}

func twlpSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := twlpClamp01((x - e0) / (e1 - e0))
	return t * t * (3.0 - 2.0*t)
}

func twlpQuantizeU8(v float64) uint8 {
	q := int(math.Round(twlpClamp01(v) * 255.0))
	if q < 0 {
		return 0
	}
	if q > 255 {
		return 255
	}
	return uint8(q)
}

func twlpRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
