package mediatexthatch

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

// TexStainedGlassPattern names a procedural stained-glass architectural or tile pattern.
type TexStainedGlassPattern string

const (
	TexStainedGlassRose    TexStainedGlassPattern = "rose"
	TexStainedGlassLancet  TexStainedGlassPattern = "lancet"
	TexStainedGlassDiamond TexStainedGlassPattern = "diamond"
	TexStainedGlassMosaic  TexStainedGlassPattern = "mosaic"
	TexStainedGlassArcane  TexStainedGlassPattern = "arcane"
)

// TexStainedGlassMode names the output PBR channel rendered by texstainedglass.
type TexStainedGlassMode string

const (
	TexStainedGlassAlbedo    TexStainedGlassMode = "albedo"
	TexStainedGlassEmissive  TexStainedGlassMode = "emissive"
	TexStainedGlassRoughness TexStainedGlassMode = "roughness"
	TexStainedGlassMask      TexStainedGlassMode = "mask"
)

// TexStainedGlassPalette names a curated jewel-toned stained-glass color palette.
type TexStainedGlassPalette string

const (
	TexStainedGlassCathedral TexStainedGlassPalette = "cathedral"
	TexStainedGlassRoyal     TexStainedGlassPalette = "royal"
	TexStainedGlassArcanePal TexStainedGlassPalette = "arcane"
	TexStainedGlassWarm      TexStainedGlassPalette = "warm"
	TexStainedGlassIce       TexStainedGlassPalette = "ice"
)

const (
	DefaultTexStainedGlassWidth     = 512
	DefaultTexStainedGlassHeight    = 512
	MinTexStainedGlassDim           = 1
	MaxTexStainedGlassDim           = 4096
	DefaultTexStainedGlassPattern   = TexStainedGlassRose
	DefaultTexStainedGlassMode      = TexStainedGlassAlbedo
	DefaultTexStainedGlassPalette   = TexStainedGlassCathedral
	DefaultTexStainedGlassPetals    = 12
	MinTexStainedGlassPetals        = 4
	MaxTexStainedGlassPetals        = 24
	DefaultTexStainedGlassScale     = 8
	MinTexStainedGlassScale         = 2
	MaxTexStainedGlassScale         = 64
	DefaultTexStainedGlassLead      = 0.04
	MinTexStainedGlassLead          = 0.01
	MaxTexStainedGlassLead          = 0.15
	DefaultTexStainedGlassLeadColor = "#1c1e22"
	DefaultTexStainedGlassSeed      = int64(1)
)

// ListTexStainedGlassPatterns returns all supported stained-glass patterns in canonical order.
func ListTexStainedGlassPatterns() []string {
	return []string{
		string(TexStainedGlassRose),
		string(TexStainedGlassLancet),
		string(TexStainedGlassDiamond),
		string(TexStainedGlassMosaic),
		string(TexStainedGlassArcane),
	}
}

// ParseTexStainedGlassPattern validates and normalizes a stained-glass pattern name.
func ParseTexStainedGlassPattern(raw string) (TexStainedGlassPattern, error) {
	p := TexStainedGlassPattern(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexStainedGlassRose, TexStainedGlassLancet, TexStainedGlassDiamond, TexStainedGlassMosaic, TexStainedGlassArcane:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex stainedglass pattern %q (want %s)", raw, strings.Join(ListTexStainedGlassPatterns(), ", "))
	}
}

// ListTexStainedGlassModes returns all supported stained-glass output modes in canonical order.
func ListTexStainedGlassModes() []string {
	return []string{
		string(TexStainedGlassAlbedo),
		string(TexStainedGlassEmissive),
		string(TexStainedGlassRoughness),
		string(TexStainedGlassMask),
	}
}

// ParseTexStainedGlassMode validates and normalizes a stained-glass output mode.
func ParseTexStainedGlassMode(raw string) (TexStainedGlassMode, error) {
	m := TexStainedGlassMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexStainedGlassAlbedo, TexStainedGlassEmissive, TexStainedGlassRoughness, TexStainedGlassMask:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex stainedglass mode %q (want %s)", raw, strings.Join(ListTexStainedGlassModes(), ", "))
	}
}

// ListTexStainedGlassPalettes returns all supported stained-glass palettes in canonical order.
func ListTexStainedGlassPalettes() []string {
	return []string{
		string(TexStainedGlassCathedral),
		string(TexStainedGlassRoyal),
		string(TexStainedGlassArcanePal),
		string(TexStainedGlassWarm),
		string(TexStainedGlassIce),
	}
}

// ParseTexStainedGlassPalette validates and normalizes a stained-glass palette name.
func ParseTexStainedGlassPalette(raw string) (TexStainedGlassPalette, error) {
	p := TexStainedGlassPalette(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexStainedGlassCathedral, TexStainedGlassRoyal, TexStainedGlassArcanePal, TexStainedGlassWarm, TexStainedGlassIce:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex stainedglass palette %q (want %s)", raw, strings.Join(ListTexStainedGlassPalettes(), ", "))
	}
}

// TexStainedGlassOptions configures stained-glass procedural texture generation.
type TexStainedGlassOptions struct {
	Width        int
	Height       int
	Pattern      TexStainedGlassPattern
	Mode         TexStainedGlassMode
	Palette      TexStainedGlassPalette
	Petals       int
	Scale        int
	Lead         float64
	LeadColor    string
	Seed         int64
	OutEmissive  string
	OutRoughness string
	OutMask      string
}

// DefaultTexStainedGlassOptions returns TexStainedGlassOptions populated with defaults.
func DefaultTexStainedGlassOptions() TexStainedGlassOptions {
	return TexStainedGlassOptions{
		Width:     DefaultTexStainedGlassWidth,
		Height:    DefaultTexStainedGlassHeight,
		Pattern:   DefaultTexStainedGlassPattern,
		Mode:      DefaultTexStainedGlassMode,
		Palette:   DefaultTexStainedGlassPalette,
		Petals:    DefaultTexStainedGlassPetals,
		Scale:     DefaultTexStainedGlassScale,
		Lead:      DefaultTexStainedGlassLead,
		LeadColor: DefaultTexStainedGlassLeadColor,
		Seed:      DefaultTexStainedGlassSeed,
	}
}

// TexStainedGlassReport summarizes a generated stained-glass texture or PBR map set.
type TexStainedGlassReport struct {
	Output          string  `json:"output,omitempty"`
	EmissiveOutput  string  `json:"emissiveOutput,omitempty"`
	RoughnessOutput string  `json:"roughnessOutput,omitempty"`
	MaskOutput      string  `json:"maskOutput,omitempty"`
	Width           int     `json:"width"`
	Height          int     `json:"height"`
	Pattern         string  `json:"pattern"`
	Mode            string  `json:"mode"`
	Palette         string  `json:"palette"`
	Petals          int     `json:"petals"`
	Scale           int     `json:"scale"`
	Lead            float64 `json:"lead"`
	LeadColor       string  `json:"leadColor"`
	Seed            int64   `json:"seed"`
	GlassFraction   float64 `json:"glassFraction"`
	MeanLuminance   float64 `json:"meanLuminance"`
	ContrastStdDev  float64 `json:"contrastStdDev"`
}

// TexStainedGlassOutputs holds the primary image and any optional companion PBR maps.
type TexStainedGlassOutputs struct {
	Primary   *image.NRGBA
	Emissive  *image.NRGBA
	Roughness *image.NRGBA
	Mask      *image.NRGBA
}

type tsglParams struct {
	width         int
	height        int
	pattern       TexStainedGlassPattern
	mode          TexStainedGlassMode
	palette       TexStainedGlassPalette
	petals        int
	scale         int
	lead          float64
	leadColor     [3]float64
	leadColorHex  string
	seed          int64
	paletteColors [][3]float64
	aaWidth       float64
	noiseFreq     int
}

type tsglSample struct {
	paneID     uint64
	colorSlot  uint64
	edgeDist   float64 // distance to nearest lead came centerline (in UV or cell units matching leadWidth)
	leadWidth  float64 // half-width of the lead came in the same units as edgeDist
	isStone    bool    // true outside the window frame on architectural patterns
	stoneDist  float64 // distance into the stone surround
	radialGlow float64 // 0..1 backlit bias within the window
	aaScale    float64 // anti-aliasing width in the same units as edgeDist
}

type tsglShaded struct {
	albedo    [3]float64
	emissive  [3]float64
	roughness float64
	mask      float64
}

// GenerateTexStainedGlass synthesizes a single stained-glass texture for opts.Mode.
func GenerateTexStainedGlass(opts TexStainedGlassOptions) (*image.NRGBA, TexStainedGlassReport, error) {
	out, report, err := tsglGenerate(opts, false, false, false)
	if err != nil {
		return nil, TexStainedGlassReport{}, err
	}
	return out.Primary, report, nil
}

// GenerateTexStainedGlassSet synthesizes the primary mode image plus any requested companion PBR maps.
func GenerateTexStainedGlassSet(opts TexStainedGlassOptions, wantEmissive, wantRoughness, wantMask bool) (TexStainedGlassOutputs, TexStainedGlassReport, error) {
	return tsglGenerate(opts, wantEmissive, wantRoughness, wantMask)
}

// GenerateTexStainedGlassFile synthesizes the stained-glass texture (and any optional companion maps
// configured via opts.OutEmissive, opts.OutRoughness, opts.OutMask) and writes them atomically as PNGs.
func GenerateTexStainedGlassFile(outPath string, opts TexStainedGlassOptions) (TexStainedGlassReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexStainedGlassReport{}, fmt.Errorf("media: output path is required")
	}
	wantEmissive := strings.TrimSpace(opts.OutEmissive) != ""
	wantRoughness := strings.TrimSpace(opts.OutRoughness) != ""
	wantMask := strings.TrimSpace(opts.OutMask) != ""

	outputs, report, err := tsglGenerate(opts, wantEmissive, wantRoughness, wantMask)
	if err != nil {
		return TexStainedGlassReport{}, err
	}
	if err := tsglWritePNGPath(outPath, outputs.Primary); err != nil {
		return TexStainedGlassReport{}, err
	}
	report.Output = outPath

	if wantEmissive {
		if err := tsglWritePNGPath(opts.OutEmissive, outputs.Emissive); err != nil {
			return TexStainedGlassReport{}, err
		}
		report.EmissiveOutput = opts.OutEmissive
	}
	if wantRoughness {
		if err := tsglWritePNGPath(opts.OutRoughness, outputs.Roughness); err != nil {
			return TexStainedGlassReport{}, err
		}
		report.RoughnessOutput = opts.OutRoughness
	}
	if wantMask {
		if err := tsglWritePNGPath(opts.OutMask, outputs.Mask); err != nil {
			return TexStainedGlassReport{}, err
		}
		report.MaskOutput = opts.OutMask
	}
	return report, nil
}

func tsglWritePNGPath(path string, img image.Image) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(path, img)
}

func tsglGenerate(opts TexStainedGlassOptions, wantEmissive, wantRoughness, wantMask bool) (TexStainedGlassOutputs, TexStainedGlassReport, error) {
	p, err := tsglResolveParams(opts)
	if err != nil {
		return TexStainedGlassOutputs{}, TexStainedGlassReport{}, err
	}

	rect := image.Rect(0, 0, p.width, p.height)
	primary := image.NewNRGBA(rect)
	var emissiveImg, roughnessImg, maskImg *image.NRGBA
	if wantEmissive {
		emissiveImg = image.NewNRGBA(rect)
	}
	if wantRoughness {
		roughnessImg = image.NewNRGBA(rect)
	}
	if wantMask {
		maskImg = image.NewNRGBA(rect)
	}

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	lumaSum := 0.0
	lumaSqSum := 0.0
	glassSum := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * primary.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			shaded := tsglEvalPixel(p, u, v)
			glassSum += shaded.mask

			o := rowOff + x*4
			r8, g8, b8 := tsglModeBytes(p.mode, shaded)
			primary.Pix[o+0] = r8
			primary.Pix[o+1] = g8
			primary.Pix[o+2] = b8
			primary.Pix[o+3] = 255

			luma := (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
			lumaSum += luma
			lumaSqSum += luma * luma

			if emissiveImg != nil {
				er, eg, eb := tsglModeBytes(TexStainedGlassEmissive, shaded)
				emissiveImg.Pix[o+0] = er
				emissiveImg.Pix[o+1] = eg
				emissiveImg.Pix[o+2] = eb
				emissiveImg.Pix[o+3] = 255
			}
			if roughnessImg != nil {
				rr, rg, rb := tsglModeBytes(TexStainedGlassRoughness, shaded)
				roughnessImg.Pix[o+0] = rr
				roughnessImg.Pix[o+1] = rg
				roughnessImg.Pix[o+2] = rb
				roughnessImg.Pix[o+3] = 255
			}
			if maskImg != nil {
				mr, mg, mb := tsglModeBytes(TexStainedGlassMask, shaded)
				maskImg.Pix[o+0] = mr
				maskImg.Pix[o+1] = mg
				maskImg.Pix[o+2] = mb
				maskImg.Pix[o+3] = 255
			}
		}
	}

	totalPx := float64(p.width * p.height)
	meanLuma := lumaSum / totalPx
	variance := lumaSqSum/totalPx - meanLuma*meanLuma
	if variance < 0 {
		variance = 0
	}

	report := TexStainedGlassReport{
		Width:          p.width,
		Height:         p.height,
		Pattern:        string(p.pattern),
		Mode:           string(p.mode),
		Palette:        string(p.palette),
		Petals:         p.petals,
		Scale:          p.scale,
		Lead:           tsglRound6(p.lead),
		LeadColor:      p.leadColorHex,
		Seed:           p.seed,
		GlassFraction:  tsglRound6(glassSum / totalPx),
		MeanLuminance:  tsglRound6(meanLuma),
		ContrastStdDev: tsglRound6(math.Sqrt(variance)),
	}
	outputs := TexStainedGlassOutputs{
		Primary:   primary,
		Emissive:  emissiveImg,
		Roughness: roughnessImg,
		Mask:      maskImg,
	}
	return outputs, report, nil
}

func tsglResolveParams(opts TexStainedGlassOptions) (tsglParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexStainedGlassWidth
	}
	h := opts.Height
	if h == 0 {
		h = DefaultTexStainedGlassHeight
	}
	if w < MinTexStainedGlassDim || w > MaxTexStainedGlassDim {
		return tsglParams{}, fmt.Errorf("media: gen tex stainedglass width must be between %d and %d, got %d", MinTexStainedGlassDim, MaxTexStainedGlassDim, w)
	}
	if h < MinTexStainedGlassDim || h > MaxTexStainedGlassDim {
		return tsglParams{}, fmt.Errorf("media: gen tex stainedglass height must be between %d and %d, got %d", MinTexStainedGlassDim, MaxTexStainedGlassDim, h)
	}

	pattern := opts.Pattern
	if pattern == "" {
		pattern = DefaultTexStainedGlassPattern
	}
	pattern, err := ParseTexStainedGlassPattern(string(pattern))
	if err != nil {
		return tsglParams{}, fmt.Errorf("media: %w", err)
	}

	mode := opts.Mode
	if mode == "" {
		mode = DefaultTexStainedGlassMode
	}
	mode, err = ParseTexStainedGlassMode(string(mode))
	if err != nil {
		return tsglParams{}, fmt.Errorf("media: %w", err)
	}

	palette := opts.Palette
	if palette == "" {
		palette = DefaultTexStainedGlassPalette
	}
	palette, err = ParseTexStainedGlassPalette(string(palette))
	if err != nil {
		return tsglParams{}, fmt.Errorf("media: %w", err)
	}

	petals := opts.Petals
	if petals == 0 {
		petals = DefaultTexStainedGlassPetals
	}
	if petals < MinTexStainedGlassPetals || petals > MaxTexStainedGlassPetals {
		return tsglParams{}, fmt.Errorf("media: gen tex stainedglass petals must be between %d and %d, got %d", MinTexStainedGlassPetals, MaxTexStainedGlassPetals, petals)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexStainedGlassScale
	}
	if scale < MinTexStainedGlassScale || scale > MaxTexStainedGlassScale {
		return tsglParams{}, fmt.Errorf("media: gen tex stainedglass scale must be between %d and %d, got %d", MinTexStainedGlassScale, MaxTexStainedGlassScale, scale)
	}

	lead := opts.Lead
	if lead == 0 {
		lead = DefaultTexStainedGlassLead
	}
	if math.IsNaN(lead) || math.IsInf(lead, 0) || lead < MinTexStainedGlassLead || lead > MaxTexStainedGlassLead {
		return tsglParams{}, fmt.Errorf("media: gen tex stainedglass lead must be between %g and %g, got %v", MinTexStainedGlassLead, MaxTexStainedGlassLead, lead)
	}

	leadHex := strings.TrimSpace(opts.LeadColor)
	if leadHex == "" {
		leadHex = DefaultTexStainedGlassLeadColor
	}
	leadRGB, normHex, err := tsglParseHexRGB(leadHex)
	if err != nil {
		return tsglParams{}, diag.Usagef("-lead-color: %v", err)
	}

	minDim := float64(w)
	if float64(h) < minDim {
		minDim = float64(h)
	}
	aaWidth := 0.85 / minDim

	return tsglParams{
		width:         w,
		height:        h,
		pattern:       pattern,
		mode:          mode,
		palette:       palette,
		petals:        petals,
		scale:         scale,
		lead:          lead,
		leadColor:     leadRGB,
		leadColorHex:  normHex,
		seed:          opts.Seed,
		paletteColors: tsglPaletteColors(palette),
		aaWidth:       aaWidth,
		noiseFreq:     scale * 2,
	}, nil
}

func tsglPaletteColors(pal TexStainedGlassPalette) [][3]float64 {
	switch pal {
	case TexStainedGlassRoyal:
		return [][3]float64{
			tsglMustHex("#5b1f82"), // imperial purple
			tsglMustHex("#9e1938"), // burgundy ruby
			tsglMustHex("#173679"), // royal navy
			tsglMustHex("#d9a42b"), // antique gold
			tsglMustHex("#c42b47"), // crimson
			tsglMustHex("#3e489c"), // royal indigo
			tsglMustHex("#e5d7b8"), // ivory pearl
		}
	case TexStainedGlassArcanePal:
		return [][3]float64{
			tsglMustHex("#1ad4e6"), // electric cyan
			tsglMustHex("#7e35e8"), // arcane violet
			tsglMustHex("#2c2fa8"), // astral indigo
			tsglMustHex("#d93898"), // mystic magenta
			tsglMustHex("#1ba89b"), // ethereal teal
			tsglMustHex("#f0c243"), // starlight gold
			tsglMustHex("#5478f0"), // leyline blue
		}
	case TexStainedGlassWarm:
		return [][3]float64{
			tsglMustHex("#d93221"), // fiery vermilion
			tsglMustHex("#e88317"), // molten amber
			tsglMustHex("#f2bd2e"), // honey gold
			tsglMustHex("#a62626"), // deep ruby
			tsglMustHex("#c7561e"), // burnt sienna
			tsglMustHex("#e3a024"), // warm ochre
			tsglMustHex("#8c1d2c"), // garnet
		}
	case TexStainedGlassIce:
		return [][3]float64{
			tsglMustHex("#35c9e8"), // glacier cyan
			tsglMustHex("#82d8f5"), // pale frost blue
			tsglMustHex("#1c65b8"), // deep cerulean
			tsglMustHex("#6a8ee0"), // periwinkle
			tsglMustHex("#c9ebf7"), // silver ice
			tsglMustHex("#1d99a8"), // arctic teal
			tsglMustHex("#3b87d4"), // winter sky
		}
	default: // cathedral
		return [][3]float64{
			tsglMustHex("#1b46b8"), // cathedral cobalt
			tsglMustHex("#c71f2d"), // ruby crimson
			tsglMustHex("#1c8c4a"), // emerald green
			tsglMustHex("#e6a21c"), // amber gold
			tsglMustHex("#6e299e"), // amethyst violet
			tsglMustHex("#1d73b8"), // sapphire
			tsglMustHex("#d95326"), // vermilion glass
		}
	}
}

func tsglEvalPixel(p tsglParams, u, v float64) tsglShaded {
	var s tsglSample
	switch p.pattern {
	case TexStainedGlassLancet:
		s = tsglEvalLancet(p, u, v)
	case TexStainedGlassDiamond:
		s = tsglEvalDiamond(p, u, v)
	case TexStainedGlassMosaic:
		s = tsglEvalMosaic(p, u, v)
	case TexStainedGlassArcane:
		s = tsglEvalArcane(p, u, v)
	default:
		s = tsglEvalRose(p, u, v)
	}

	// Compute anti-aliased lead/stone coverage mask.
	var leadFactor float64
	if s.isStone {
		leadFactor = 1.0
	} else {
		aa := s.aaScale
		if aa <= 0 {
			aa = p.aaWidth
		}
		leadFactor = 1.0 - tsglSmoothstep(s.leadWidth-aa, s.leadWidth+aa, s.edgeDist)
	}
	glassMask := tsglClamp01(1.0 - leadFactor)

	// Per-pane deterministic palette selection and subtle per-pane tint variation.
	pal := p.paletteColors
	palIdx := int(tsglHashU64(s.colorSlot^uint64(p.seed)*0x9e3779b97f4a7c15) % uint64(len(pal)))
	baseColor := pal[palIdx]

	paneHash := tsglHashU64(s.paneID ^ uint64(p.seed)*0xbf58476d1ce4e5b9)
	paneTint := tsglHashFloat(paneHash)        // [0, 1)
	paneShift := tsglHashFloat(paneHash >> 17) // [0, 1)
	paneOffU := tsglHashFloat(paneHash >> 33)  // [0, 1)
	paneOffV := tsglHashFloat(paneHash >> 47)  // [0, 1)

	// Periodic hand-blown cathedral glass ripple/mottle noise (strictly periodic on [0,1)^2).
	freq1 := p.noiseFreq
	if freq1 < 8 {
		freq1 = 8
	}
	freq2 := freq1 * 2
	n1 := tsglPeriodicValueNoise(u+paneOffU, v+paneOffV, freq1, p.seed+101)
	n2 := tsglPeriodicValueNoise(u+paneOffV*0.5, v+paneOffU*0.5, freq2, p.seed+313)
	mottle := 0.65*n1 + 0.35*n2 // [0, 1]

	// Subtle edge darkening (putty & bevel AO) adjacent to lead cames.
	bevelSpan := s.leadWidth * 2.2
	if bevelSpan < p.aaWidth*3.0 {
		bevelSpan = p.aaWidth * 3.0
	}
	cameAO := 0.72 + 0.28*tsglSmoothstep(s.leadWidth, s.leadWidth+bevelSpan, s.edgeDist)

	// Glass albedo: vibrant jewel tone with hand-blown thickness mottle and came AO.
	mottleGain := (0.84 + 0.30*mottle) * (0.92 + 0.16*paneTint) * cameAO
	glassAlbedo := [3]float64{
		tsglClamp01(baseColor[0]*mottleGain + 0.03*(paneShift-0.5)),
		tsglClamp01(baseColor[1]*mottleGain + 0.03*(paneTint-0.5)),
		tsglClamp01(baseColor[2]*mottleGain + 0.03*(mottle-0.5)),
	}

	// Backlit stained-glass emissive: boosted luminous jewel transmission, pure black on lead/stone.
	backlit := (0.82 + 0.34*mottle) * (0.85 + 0.25*s.radialGlow) * (0.55 + 0.45*cameAO)
	// Lift saturation & brightness slightly for cathedral sunlight transmission.
	glassEmissive := [3]float64{
		tsglClamp01(math.Pow(tsglClamp01(baseColor[0]), 0.82) * backlit * 1.18),
		tsglClamp01(math.Pow(tsglClamp01(baseColor[1]), 0.82) * backlit * 1.18),
		tsglClamp01(math.Pow(tsglClamp01(baseColor[2]), 0.82) * backlit * 1.18),
	}

	// Lead came vs stone tracery shading.
	var frameAlbedo [3]float64
	var frameRough float64
	if s.isStone {
		stoneGrain := tsglPeriodicValueNoise(u, v, 24, p.seed+709)*0.6 +
			tsglPeriodicValueNoise(u, v, 48, p.seed+919)*0.4
		stoneScale := 0.72 + 0.32*stoneGrain
		frameAlbedo = [3]float64{
			tsglClamp01(p.leadColor[0]*stoneScale + 0.025*stoneGrain),
			tsglClamp01(p.leadColor[1]*stoneScale + 0.025*stoneGrain),
			tsglClamp01(p.leadColor[2]*stoneScale + 0.022*stoneGrain),
		}
		frameRough = tsglClamp01(0.82 + 0.10*stoneGrain)
	} else {
		// Rounded metallic lead came profile: subtle highlight along the centerline.
		profile := 0.0
		if s.leadWidth > 0 {
			profile = tsglClamp01(1.0 - s.edgeDist/s.leadWidth)
		}
		cameSheen := 0.88 + 0.28*profile*profile
		frameAlbedo = [3]float64{
			tsglClamp01(p.leadColor[0]*cameSheen + 0.04*profile),
			tsglClamp01(p.leadColor[1]*cameSheen + 0.04*profile),
			tsglClamp01(p.leadColor[2]*cameSheen + 0.045*profile),
		}
		frameRough = tsglClamp01(0.64 + 0.12*(1.0-profile))
	}

	// Glossy cathedral glass roughness with subtle ripple modulation.
	glassRough := tsglClamp01(0.09 + 0.12*mottle + 0.04*(1.0-cameAO))

	albedo := [3]float64{
		tsglMix(frameAlbedo[0], glassAlbedo[0], glassMask),
		tsglMix(frameAlbedo[1], glassAlbedo[1], glassMask),
		tsglMix(frameAlbedo[2], glassAlbedo[2], glassMask),
	}
	emissive := [3]float64{
		glassEmissive[0] * glassMask,
		glassEmissive[1] * glassMask,
		glassEmissive[2] * glassMask,
	}
	roughness := tsglMix(frameRough, glassRough, glassMask)

	return tsglShaded{
		albedo:    albedo,
		emissive:  emissive,
		roughness: roughness,
		mask:      glassMask,
	}
}

func tsglModeBytes(mode TexStainedGlassMode, s tsglShaded) (uint8, uint8, uint8) {
	switch mode {
	case TexStainedGlassEmissive:
		return tsglQuantizeU8(s.emissive[0]), tsglQuantizeU8(s.emissive[1]), tsglQuantizeU8(s.emissive[2])
	case TexStainedGlassRoughness:
		g := tsglQuantizeU8(s.roughness)
		return g, g, g
	case TexStainedGlassMask:
		g := tsglQuantizeU8(s.mask)
		return g, g, g
	default:
		return tsglQuantizeU8(s.albedo[0]), tsglQuantizeU8(s.albedo[1]), tsglQuantizeU8(s.albedo[2])
	}
}

// tsglEvalRose evaluates a circular Gothic cathedral rose window with radial symmetry.
func tsglEvalRose(p tsglParams, u, v float64) tsglSample {
	dx := u - 0.5
	dy := v - 0.5
	r := math.Hypot(dx, dy)
	theta := math.Atan2(dy, dx)
	if theta < 0 {
		theta += 2 * math.Pi
	}

	baseLead := p.lead * 0.14
	outerR := 0.465

	if r > outerR+baseLead*1.4 {
		return tsglSample{
			isStone:   true,
			stoneDist: r - outerR,
			aaScale:   p.aaWidth,
		}
	}

	petals := float64(p.petals)
	sectorAngle := (2 * math.Pi) / petals
	halfSector := 0.5 * sectorAngle

	// Scalloped Gothic petal ring radii.
	petalWave := math.Abs(math.Cos(theta * petals * 0.5))
	r0 := 0.105
	r1 := 0.225 + 0.018*petalWave
	r2 := 0.365 + 0.020*math.Abs(math.Sin(theta*petals*0.5))
	r3 := outerR

	// Distance to concentric rings.
	dRing0 := math.Abs(r - r0)
	dRing1 := math.Abs(r - r1)
	dRing2 := math.Abs(r - r2)
	dRing3 := math.Abs(r - r3)

	// Determine ring index and radial spoke distance.
	var ringIdx uint64
	var sectorIdx uint64
	var dSpoke float64
	edgeDist := dRing3
	leadW := baseLead

	switch {
	case r < r0:
		ringIdx = 0
		sectorIdx = 0
		// Central medallion with small inner trefoil spokes.
		dSpoke = r * tsglAngularEdgeDist(theta, 2*math.Pi/float64(p.petals/2+2))
		if r < 0.045 {
			dSpoke = 1.0
		}
		edgeDist = math.Min(dRing0, dSpoke)
	case r < r1:
		ringIdx = 1
		sectorIdx = uint64(math.Floor(theta / sectorAngle))
		dSpoke = r * tsglAngularEdgeDist(theta, sectorAngle)
		edgeDist = math.Min(math.Min(dRing0, dRing1), dSpoke)
	case r < r2:
		ringIdx = 2
		// Offset by half a petal for classic Gothic rose tracery rhythm.
		shifted := math.Mod(theta+halfSector, 2*math.Pi)
		sectorIdx = uint64(math.Floor(shifted / sectorAngle))
		dSpoke = r * tsglAngularEdgeDist(shifted, sectorAngle)
		// Subtle sub-rib splitting each petal lobe.
		subDist := r * tsglAngularEdgeDist(theta, sectorAngle)
		if r > r1+0.055 {
			dSpoke = math.Min(dSpoke, subDist)
			if math.Mod(shifted, sectorAngle) > halfSector {
				sectorIdx = sectorIdx*2 + 1
			} else {
				sectorIdx = sectorIdx * 2
			}
		}
		edgeDist = math.Min(math.Min(dRing1, dRing2), dSpoke)
	default:
		ringIdx = 3
		subAngle := sectorAngle * 0.5
		sectorIdx = uint64(math.Floor(theta / subAngle))
		dSpoke = r * tsglAngularEdgeDist(theta, subAngle)
		edgeDist = math.Min(math.Min(dRing2, dRing3), dSpoke)
		if dRing3 < edgeDist*1.01 {
			leadW = baseLead * 1.45
		}
	}

	// Enforce outer stone rim cleanly.
	if r > outerR {
		edgeDist = 0
		leadW = baseLead * 1.45
	}

	// Symmetric color slot per ring (alternating petals), unique paneID for mottle.
	symMod := uint64(2)
	if p.petals%3 == 0 && ringIdx == 2 {
		symMod = 3
	}
	colorSlot := ringIdx*17 + (sectorIdx % symMod) + 1
	paneID := ringIdx*1009 + sectorIdx + 1

	return tsglSample{
		paneID:     paneID,
		colorSlot:  colorSlot,
		edgeDist:   edgeDist,
		leadWidth:  leadW,
		radialGlow: tsglClamp01(1.0 - (r/outerR)*0.45),
		aaScale:    p.aaWidth,
	}
}

// tsglEvalLancet evaluates a tall Gothic pointed-arch cathedral lancet window.
func tsglEvalLancet(p tsglParams, u, v float64) tsglSample {
	x := u - 0.5
	ax := math.Abs(x)
	y := 1.0 - v // 0 at bottom sill, 1 at top apex

	baseLead := p.lead * 0.14

	// Equilateral pointed Gothic arch geometry:
	// Half-width W = 0.36, springing y0 = 0.46, apex yApex = 0.94, cx = 0.14, R = 0.50.
	const (
		winW    = 0.36
		y0      = 0.46
		cx      = 0.14
		archR   = 0.50
		yBottom = 0.05
	)

	var dArch float64
	if y >= y0 {
		dArch = archR - math.Hypot(ax+cx, y-y0)
	} else {
		dArch = winW - ax
	}
	dWindow := math.Min(dArch, y-yBottom)

	if dWindow < -baseLead*1.4 {
		return tsglSample{
			isStone:   true,
			stoneDist: -dWindow,
			aaScale:   p.aaWidth,
		}
	}
	if dWindow < 0 {
		return tsglSample{
			edgeDist:  0,
			leadWidth: baseLead * 1.4,
			aaScale:   p.aaWidth,
		}
	}

	// Inner border band of width 0.072 following the pointed arch & vertical jambs.
	const borderW = 0.072
	edgeDist := dWindow
	leadW := baseLead
	if dWindow < borderW {
		// Border strip subdivided into alternating jewel border panes.
		dBorderInner := borderW - dWindow
		edgeDist = math.Min(edgeDist, dBorderInner)

		// Subdivide perimeter along arc/height.
		var perimCoord float64
		if y >= y0 {
			ang := math.Atan2(y-y0, ax+cx)
			perimCoord = 0.41 + ang*archR
		} else {
			perimCoord = y - yBottom
		}
		step := 0.075
		seg := math.Floor(perimCoord / step)
		frac := perimCoord/step - seg
		dSeg := math.Min(frac, 1.0-frac) * step
		edgeDist = math.Min(edgeDist, dSeg)

		segIdx := uint64(math.Max(0, seg))
		sideBit := uint64(0)
		if x >= 0 {
			sideBit = 1
		}
		return tsglSample{
			paneID:     5000 + sideBit*500 + segIdx,
			colorSlot:  100 + (segIdx % 2),
			edgeDist:   edgeDist,
			leadWidth:  leadW,
			radialGlow: tsglClamp01(0.65 + 0.35*(1.0-ax/winW)),
			aaScale:    p.aaWidth,
		}
	}

	// Distance to inner border seam.
	dBorderEdge := dWindow - borderW
	edgeDist = math.Min(edgeDist, dBorderEdge)

	// Upper Gothic trefoil tracery head centered at (0, 0.67).
	const (
		rosetteY = 0.675
		rosetteR = 0.115
	)
	drRosette := math.Hypot(x, y-rosetteY)
	if drRosette < rosetteR {
		dRosEdge := rosetteR - drRosette
		theta := math.Atan2(y-rosetteY, x)
		if theta < 0 {
			theta += 2 * math.Pi
		}
		// 6-fold trefoil/rosette division inside the lancet head.
		secAng := math.Pi / 3.0
		secIdx := uint64(math.Floor(theta / secAng))
		dSpoke := drRosette * tsglAngularEdgeDist(theta, secAng)
		dCore := math.Abs(drRosette - 0.042)
		d := math.Min(dRosEdge, dCore)
		var paneID, colorSlot uint64
		if drRosette < 0.042 {
			paneID = 9001
			colorSlot = 31
		} else {
			d = math.Min(d, dSpoke)
			paneID = 9100 + secIdx
			colorSlot = 40 + (secIdx % 2)
		}
		return tsglSample{
			paneID:     paneID,
			colorSlot:  colorSlot,
			edgeDist:   d,
			leadWidth:  leadW,
			radialGlow: 1.0,
			aaScale:    p.aaWidth,
		}
	}
	edgeDist = math.Min(edgeDist, drRosette-rosetteR)

	// Central vertical mullion and horizontal transom bars below the rosette.
	const transomY = 0.50
	dTransom := math.Abs(y - transomY)
	edgeDist = math.Min(edgeDist, dTransom)

	if y >= transomY {
		// Upper spandrel panes flanking the trefoil rosette.
		dCenter := ax
		edgeDist = math.Min(edgeDist, dCenter)
		side := uint64(0)
		if x >= 0 {
			side = 1
		}
		// Subtle horizontal split near apex.
		dApexBar := math.Abs(y - 0.78)
		edgeDist = math.Min(edgeDist, dApexBar)
		tier := uint64(0)
		if y >= 0.78 {
			tier = 1
		}
		return tsglSample{
			paneID:     7000 + tier*10 + side,
			colorSlot:  50 + tier,
			edgeDist:   edgeDist,
			leadWidth:  leadW,
			radialGlow: 0.92,
			aaScale:    p.aaWidth,
		}
	}

	// Lower main lancet field: central medallion + leaded diamond quarries.
	const (
		medY = 0.30
		medR = 0.105
	)
	drMed := math.Hypot(x, y-medY)
	if drMed < medR {
		dMedEdge := medR - drMed
		dInner := math.Abs(drMed - 0.052)
		theta := math.Atan2(y-medY, x)
		if theta < 0 {
			theta += 2 * math.Pi
		}
		secAng := math.Pi / 4.0
		secIdx := uint64(math.Floor(theta / secAng))
		dSpoke := drMed * tsglAngularEdgeDist(theta, secAng)
		d := math.Min(dMedEdge, dInner)
		var paneID, colorSlot uint64
		if drMed < 0.052 {
			paneID = 8001
			colorSlot = 61
		} else {
			d = math.Min(d, dSpoke)
			paneID = 8100 + secIdx
			colorSlot = 70 + (secIdx % 2)
		}
		return tsglSample{
			paneID:     paneID,
			colorSlot:  colorSlot,
			edgeDist:   d,
			leadWidth:  leadW,
			radialGlow: 0.98,
			aaScale:    p.aaWidth,
		}
	}
	edgeDist = math.Min(edgeDist, drMed-medR)

	// Diamond quarry field in the lower lancet panels.
	qScale := 7.0
	a := (x + y) * qScale
	b := (x - y) * qScale
	ia := int(math.Floor(a))
	ib := int(math.Floor(b))
	fa := a - float64(ia)
	fb := b - float64(ib)
	dQuarry := math.Min(math.Min(fa, 1.0-fa), math.Min(fb, 1.0-fb)) * (0.7071067811865476 / qScale)
	edgeDist = math.Min(edgeDist, dQuarry)

	// Central vertical mullion in the lower field.
	edgeDist = math.Min(edgeDist, ax)

	paneHash := tsglHash2D(ia+1000, ib+1000, p.seed+23)
	return tsglSample{
		paneID:     paneHash,
		colorSlot:  paneHash,
		edgeDist:   edgeDist,
		leadWidth:  leadW,
		radialGlow: tsglClamp01(0.75 + 0.25*(1.0-ax/winW)),
		aaScale:    p.aaWidth,
	}
}

// tsglEvalDiamond evaluates a seamlessly tileable medieval leaded diamond-quarry window lattice.
func tsglEvalDiamond(p tsglParams, u, v float64) tsglSample {
	s := float64(p.scale)
	a := (u + v) * s
	b := (u - v) * s

	ia := tsglMod(int(math.Floor(a)), p.scale)
	ib := tsglMod(int(math.Floor(b)), p.scale)
	fa := a - math.Floor(a)
	fb := b - math.Floor(b)

	// Distance to nearest diamond edge in cell units.
	dA := math.Min(fa, 1.0-fa)
	dB := math.Min(fb, 1.0-fb)
	edgeDist := math.Min(dA, dB) * 0.7071067811865476

	paneHash := tsglHash2D(ia, ib, p.seed+17)
	return tsglSample{
		paneID:     paneHash,
		colorSlot:  paneHash,
		edgeDist:   edgeDist,
		leadWidth:  p.lead * 0.75,
		radialGlow: 0.88,
		aaScale:    p.aaWidth * s,
	}
}

// tsglEvalMosaic evaluates a seamlessly tileable organic Voronoi stained-glass mosaic
// with exact perpendicular-bisector distance for uniform-width lead cames.
func tsglEvalMosaic(p tsglParams, u, v float64) tsglSample {
	s := float64(p.scale)
	gx := u * s
	gy := v * s
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))

	// First pass: find closest feature point in the 3x3 periodic neighborhood.
	minDistSq := math.MaxFloat64
	var p1x, p1y float64
	var bestIX, bestIY int
	var bestWX, bestWY int

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := ix + dx
			cy := iy + dy
			wx := tsglMod(cx, p.scale)
			wy := tsglMod(cy, p.scale)
			ox, oy := tsglVoronoiOffset(wx, wy, p.seed)
			px := float64(cx) + ox
			py := float64(cy) + oy
			ddx := px - gx
			ddy := py - gy
			d2 := ddx*ddx + ddy*ddy
			if d2 < minDistSq {
				minDistSq = d2
				p1x, p1y = px, py
				bestIX, bestIY = cx, cy
				bestWX, bestWY = wx, wy
			}
		}
	}

	// Second pass: exact distance to Voronoi cell edges (perpendicular bisectors).
	edgeDist := math.MaxFloat64
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := bestIX + dx
			cy := bestIY + dy
			if cx == bestIX && cy == bestIY {
				continue
			}
			wx := tsglMod(cx, p.scale)
			wy := tsglMod(cy, p.scale)
			ox, oy := tsglVoronoiOffset(wx, wy, p.seed)
			p2x := float64(cx) + ox
			p2y := float64(cy) + oy

			vx := p2x - p1x
			vy := p2y - p1y
			lenV := math.Hypot(vx, vy)
			if lenV <= 1e-9 {
				continue
			}
			mx := 0.5*(p1x+p2x) - gx
			my := 0.5*(p1y+p2y) - gy
			d := (mx*vx + my*vy) / lenV
			if d < edgeDist {
				edgeDist = d
			}
		}
	}
	if edgeDist < 0 {
		edgeDist = 0
	}

	paneHash := tsglHash2D(bestWX, bestWY, p.seed+41)
	return tsglSample{
		paneID:     paneHash,
		colorSlot:  paneHash,
		edgeDist:   edgeDist,
		leadWidth:  p.lead * 0.75,
		radialGlow: 0.90,
		aaScale:    p.aaWidth * s,
	}
}

// tsglEvalArcane evaluates a concentric sacred-geometry circular stained glass
// with overlapping star-polygon tracery.
func tsglEvalArcane(p tsglParams, u, v float64) tsglSample {
	dx := u - 0.5
	dy := v - 0.5
	r := math.Hypot(dx, dy)
	theta := math.Atan2(dy, dx)
	if theta < 0 {
		theta += 2 * math.Pi
	}

	baseLead := p.lead * 0.135
	const (
		rCore  = 0.095
		rInner = 0.215
		rStar  = 0.355
		rRune  = 0.425
		rOuter = 0.470
	)

	if r > rOuter+baseLead*1.4 {
		return tsglSample{
			isStone:   true,
			stoneDist: r - rOuter,
			aaScale:   p.aaWidth,
		}
	}

	// Concentric sacred circles.
	dRings := math.Min(
		math.Min(math.Abs(r-rCore), math.Abs(r-rInner)),
		math.Min(math.Abs(r-rStar), math.Min(math.Abs(r-rRune), math.Abs(r-rOuter))),
	)
	edgeDist := dRings
	leadW := baseLead

	// Overlapping star polygons inscribed inside rStar (two K-gons rotated by pi/K).
	k := p.petals / 2
	if k < 3 {
		k = 3
	}
	dPolyA, insideA := tsglRegularPolySDF(dx, dy, rStar, k, 0.0)
	dPolyB, insideB := tsglRegularPolySDF(dx, dy, rStar, k, math.Pi/float64(k))

	if r <= rStar {
		edgeDist = math.Min(edgeDist, math.Min(dPolyA, dPolyB))
	}

	// Radial geometry rays in outer rune band and border.
	sectorAngle := (2 * math.Pi) / float64(p.petals)
	sectorIdx := uint64(math.Floor(theta / sectorAngle))
	dRay := r * tsglAngularEdgeDist(theta, sectorAngle)

	var ringIdx uint64
	switch {
	case r < rCore:
		ringIdx = 0
	case r < rInner:
		ringIdx = 1
	case r < rStar:
		ringIdx = 2
	case r < rRune:
		ringIdx = 3
		edgeDist = math.Min(edgeDist, dRay)
	default:
		ringIdx = 4
		subAngle := sectorAngle * 0.5
		sectorIdx = uint64(math.Floor(theta / subAngle))
		edgeDist = math.Min(edgeDist, r*tsglAngularEdgeDist(theta, subAngle))
		if math.Abs(r-rOuter) <= edgeDist*1.01 {
			leadW = baseLead * 1.45
		}
	}

	if r > rOuter {
		edgeDist = 0
		leadW = baseLead * 1.45
	}

	polyBits := uint64(0)
	if insideA {
		polyBits |= 1
	}
	if insideB {
		polyBits |= 2
	}

	colorSlot := ringIdx*31 + polyBits*7 + (sectorIdx % 2) + 1
	paneID := ringIdx*2027 + polyBits*101 + sectorIdx + 1

	return tsglSample{
		paneID:     paneID,
		colorSlot:  colorSlot,
		edgeDist:   edgeDist,
		leadWidth:  leadW,
		radialGlow: tsglClamp01(1.0 - (r/rOuter)*0.40),
		aaScale:    p.aaWidth,
	}
}

// tsglRegularPolySDF returns the unsigned distance to the perimeter of a regular k-gon
// of circumradius R rotated by rot, along with whether (x, y) lies inside it.
func tsglRegularPolySDF(x, y, radius float64, k int, rot float64) (float64, bool) {
	fk := float64(k)
	step := (2 * math.Pi) / fk
	halfStep := 0.5 * step
	apothem := radius * math.Cos(halfStep)

	// Fold (x, y) into the canonical wedge centered on the +X axis.
	ang := math.Atan2(y, x) - rot
	ang = math.Mod(ang, step)
	if ang < 0 {
		ang += step
	}
	ang -= halfStep

	r := math.Hypot(x, y)
	px := r * math.Cos(ang)
	py := math.Abs(r * math.Sin(ang))

	halfEdge := radius * math.Sin(halfStep)
	// Signed distance to the edge segment at x = apothem, y in [0, halfEdge].
	dx := px - apothem
	dy := py - halfEdge
	inside := px <= apothem
	if py <= halfEdge {
		return math.Abs(dx), inside
	}
	return math.Hypot(dx, dy), inside
}

func tsglAngularEdgeDist(theta, step float64) float64 {
	m := math.Mod(theta, step)
	if m < 0 {
		m += step
	}
	return math.Min(m, step-m)
}

func tsglVoronoiOffset(wx, wy int, seed int64) (float64, float64) {
	h := tsglHash2D(wx, wy, seed+5)
	ox := 0.14 + 0.72*tsglHashFloat(h)
	oy := 0.14 + 0.72*tsglHashFloat(h>>24)
	return ox, oy
}

// tsglPeriodicValueNoise returns smooth tileable value noise in [0, 1] with integer period freq.
func tsglPeriodicValueNoise(u, v float64, freq int, seed int64) float64 {
	fu := u * float64(freq)
	fv := v * float64(freq)
	x0 := int(math.Floor(fu))
	y0 := int(math.Floor(fv))
	tx := fu - float64(x0)
	ty := fv - float64(y0)

	// Quintic smoothstep interpolation.
	sx := tx * tx * tx * (tx*(tx*6-15) + 10)
	sy := ty * ty * ty * (ty*(ty*6-15) + 10)

	ix0 := tsglMod(x0, freq)
	iy0 := tsglMod(y0, freq)
	ix1 := tsglMod(x0+1, freq)
	iy1 := tsglMod(y0+1, freq)

	v00 := tsglHashFloat(tsglHash2D(ix0, iy0, seed))
	v10 := tsglHashFloat(tsglHash2D(ix1, iy0, seed))
	v01 := tsglHashFloat(tsglHash2D(ix0, iy1, seed))
	v11 := tsglHashFloat(tsglHash2D(ix1, iy1, seed))

	nx0 := tsglMix(v00, v10, sx)
	nx1 := tsglMix(v01, v11, sx)
	return tsglMix(nx0, nx1, sy)
}

func tsglHash2D(x, y int, seed int64) uint64 {
	h := uint64(seed) ^ 0x243f6a8885a308d3
	h ^= uint64(int64(x)) * 0x9e3779b97f4a7c15
	h = tsglHashU64(h)
	h ^= uint64(int64(y)) * 0xbf58476d1ce4e5b9
	return tsglHashU64(h)
}

func tsglHashU64(x uint64) uint64 {
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	return x
}

func tsglHashFloat(h uint64) float64 {
	return float64(h&0xffffff) / float64(0x1000000)
}

func tsglMod(a, n int) int {
	m := a % n
	if m < 0 {
		m += n
	}
	return m
}

func tsglSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := tsglClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tsglMix(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tsglClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tsglQuantizeU8(v float64) uint8 {
	c := tsglClamp01(v)
	return uint8(math.Round(c * 255.0))
}

func tsglRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

func tsglParseHexRGB(raw string) ([3]float64, string, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return [3]float64{}, "", fmt.Errorf("want 3 or 6 hex digits like #1c1e22, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float64{}, "", fmt.Errorf("invalid hex RGB %q: %w", raw, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float64{r, g, b}, "#" + strings.ToLower(s), nil
}

func tsglMustHex(raw string) [3]float64 {
	rgb, _, err := tsglParseHexRGB(raw)
	if err != nil {
		panic(err)
	}
	return rgb
}
