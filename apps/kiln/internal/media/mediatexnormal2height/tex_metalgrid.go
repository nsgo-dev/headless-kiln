package mediatexnormal2height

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

// TexMetalGridStyle names a seamless procedural industrial metal grid style.
type TexMetalGridStyle string

const (
	TexMetalGridChainlink  TexMetalGridStyle = "chainlink"
	TexMetalGridPerforated TexMetalGridStyle = "perforated"
	TexMetalGridExpanded   TexMetalGridStyle = "expanded"
	TexMetalGridGrating    TexMetalGridStyle = "grating"
	TexMetalGridHexGrille  TexMetalGridStyle = "hexgrille"
)

// TexMetalGridMode names the primary output channel produced by texmetalgrid.
type TexMetalGridMode string

const (
	TexMetalGridModeAlbedo    TexMetalGridMode = "albedo"
	TexMetalGridModeHeight    TexMetalGridMode = "height"
	TexMetalGridModeRoughness TexMetalGridMode = "roughness"
	TexMetalGridModeMask      TexMetalGridMode = "mask"
)

const (
	DefaultTexMetalGridWidth       = 512
	DefaultTexMetalGridHeight      = 512
	MinTexMetalGridDim             = 1
	MaxTexMetalGridDim             = 4096
	DefaultTexMetalGridStyle       = TexMetalGridChainlink
	DefaultTexMetalGridMode        = TexMetalGridModeAlbedo
	DefaultTexMetalGridScale       = 10
	MinTexMetalGridScale           = 1
	MaxTexMetalGridScale           = 64
	DefaultTexMetalGridThickness   = 0.22
	MinTexMetalGridThickness       = 0.08
	MaxTexMetalGridThickness       = 0.45
	DefaultTexMetalGridTransparent = true
	DefaultTexMetalGridRust        = 0.1
	MinTexMetalGridRust            = 0.0
	MaxTexMetalGridRust            = 1.0
	DefaultTexMetalGridMetalColor  = "#B4BCC4"
	DefaultTexMetalGridRustColor   = "#8C4420"
	DefaultTexMetalGridSeed        = int64(1)
)

// ListTexMetalGridStyles returns all supported metal grid styles in canonical order.
func ListTexMetalGridStyles() []string {
	return []string{
		string(TexMetalGridChainlink),
		string(TexMetalGridPerforated),
		string(TexMetalGridExpanded),
		string(TexMetalGridGrating),
		string(TexMetalGridHexGrille),
	}
}

// ParseTexMetalGridStyle validates and normalizes a metal grid style name.
func ParseTexMetalGridStyle(raw string) (TexMetalGridStyle, error) {
	s := TexMetalGridStyle(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case TexMetalGridChainlink, TexMetalGridPerforated, TexMetalGridExpanded, TexMetalGridGrating, TexMetalGridHexGrille:
		return s, nil
	default:
		return "", fmt.Errorf("unknown gen tex metalgrid style %q (want %s)", raw, strings.Join(ListTexMetalGridStyles(), ", "))
	}
}

// ListTexMetalGridModes returns all supported output modes in canonical order.
func ListTexMetalGridModes() []string {
	return []string{
		string(TexMetalGridModeAlbedo),
		string(TexMetalGridModeHeight),
		string(TexMetalGridModeRoughness),
		string(TexMetalGridModeMask),
	}
}

// ParseTexMetalGridMode validates and normalizes a metal grid output mode name.
func ParseTexMetalGridMode(raw string) (TexMetalGridMode, error) {
	m := TexMetalGridMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexMetalGridModeAlbedo, TexMetalGridModeHeight, TexMetalGridModeRoughness, TexMetalGridModeMask:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex metalgrid mode %q (want %s)", raw, strings.Join(ListTexMetalGridModes(), ", "))
	}
}

// TexMetalGridOptions configures GenerateTexMetalGrid, GenerateTexMetalGridMaps,
// and GenerateTexMetalGridFile.
type TexMetalGridOptions struct {
	Width        int
	Height       int
	Style        TexMetalGridStyle
	Mode         TexMetalGridMode
	Scale        int
	Thickness    float64
	Transparent  bool
	Rust         float64
	MetalColor   string
	RustColor    string
	Seed         int64
	OutHeight    string
	OutRoughness string
	OutMask      string
}

// DefaultTexMetalGridOptions returns TexMetalGridOptions populated with defaults.
func DefaultTexMetalGridOptions() TexMetalGridOptions {
	return TexMetalGridOptions{
		Width:       DefaultTexMetalGridWidth,
		Height:      DefaultTexMetalGridHeight,
		Style:       DefaultTexMetalGridStyle,
		Mode:        DefaultTexMetalGridMode,
		Scale:       DefaultTexMetalGridScale,
		Thickness:   DefaultTexMetalGridThickness,
		Transparent: DefaultTexMetalGridTransparent,
		Rust:        DefaultTexMetalGridRust,
		MetalColor:  DefaultTexMetalGridMetalColor,
		RustColor:   DefaultTexMetalGridRustColor,
		Seed:        DefaultTexMetalGridSeed,
	}
}

// TexMetalGridMaps holds the primary mode image plus any requested auxiliary PBR maps.
type TexMetalGridMaps struct {
	Primary   *image.NRGBA
	Height    *image.NRGBA
	Roughness *image.NRGBA
	Mask      *image.NRGBA
}

// TexMetalGridReport summarizes a generated procedural metal grid texture set.
type TexMetalGridReport struct {
	Output         string  `json:"output,omitempty"`
	OutHeight      string  `json:"outHeight,omitempty"`
	OutRoughness   string  `json:"outRoughness,omitempty"`
	OutMask        string  `json:"outMask,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Style          string  `json:"style"`
	Mode           string  `json:"mode"`
	Scale          int     `json:"scale"`
	Thickness      float64 `json:"thickness"`
	Transparent    bool    `json:"transparent"`
	Rust           float64 `json:"rust"`
	Seed           int64   `json:"seed"`
	OpenFraction   float64 `json:"openFraction"`
	MeanLuminance  float64 `json:"meanLuminance"`
	ContrastStdDev float64 `json:"contrastStdDev"`
	HorizSeamMAE   float64 `json:"horizSeamMAE"`
	VertSeamMAE    float64 `json:"vertSeamMAE"`
}

type tmgrParams struct {
	width         int
	height        int
	style         TexMetalGridStyle
	mode          TexMetalGridMode
	scale         int
	thickness     float64
	transparent   bool
	rust          float64
	metalRGB      [3]float64
	rustRGB       [3]float64
	seed          int64
	wantHeight    bool
	wantRoughness bool
	wantMask      bool
}

type tmgrGeomSample struct {
	mask       float64 // [0, 1] solid metal opacity mask (1 = solid metal, 0 = open hole)
	height     float64 // [0, 1] surface height on solid metal
	ao         float64 // [0, 1] local ambient occlusion (crevices / under-wire crossings)
	highlight  float64 // [0, 1] crown / bevel specular highlight bias
	brushDir   float64 // directional brushed metal micro-grain contribution [-1, 1]
	crevice    float64 // [0, 1] rust-trapping crevice / weld / knuckle weight
	strandTone float64 // [-1, 1] subtle deterministic strand/bar tonal variation
}

type tmgrSample struct {
	albedo    [3]float64
	alpha     float64
	height    float64
	roughness float64
	mask      float64
}

// GenerateTexMetalGrid synthesizes a single primary metal grid texture matching opts.Mode.
func GenerateTexMetalGrid(opts TexMetalGridOptions) (*image.NRGBA, TexMetalGridReport, error) {
	maps, report, err := GenerateTexMetalGridMaps(opts)
	if err != nil {
		return nil, TexMetalGridReport{}, err
	}
	return maps.Primary, report, nil
}

// GenerateTexMetalGridMaps synthesizes the primary mode image and any auxiliary maps
// requested via OutHeight, OutRoughness, or OutMask in a single deterministic pass.
func GenerateTexMetalGridMaps(opts TexMetalGridOptions) (TexMetalGridMaps, TexMetalGridReport, error) {
	p, err := tmgrResolveParams(opts)
	if err != nil {
		return TexMetalGridMaps{}, TexMetalGridReport{}, err
	}

	rect := image.Rect(0, 0, p.width, p.height)
	primary := image.NewNRGBA(rect)
	var heightImg, roughImg, maskImg *image.NRGBA
	if p.wantHeight {
		heightImg = image.NewNRGBA(rect)
	}
	if p.wantRoughness {
		roughImg = image.NewNRGBA(rect)
	}
	if p.wantMask {
		maskImg = image.NewNRGBA(rect)
	}

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	// Anti-aliasing footprint in normalized cell units.
	aa := math.Max(0.006, math.Min(0.06, float64(p.scale)/float64(tmgrMinInt(p.width, p.height))*0.85))

	lumaSum := 0.0
	lumaSqSum := 0.0
	openCount := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * primary.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := tmgrEval(p, u, v, aa)

			if s.mask < 0.5 {
				openCount += 1.0
			}

			var r8, g8, b8, a8 uint8
			switch p.mode {
			case TexMetalGridModeHeight:
				q := tmgrQuantizeU8(s.height)
				r8, g8, b8, a8 = q, q, q, 255
			case TexMetalGridModeRoughness:
				q := tmgrQuantizeU8(s.roughness)
				r8, g8, b8, a8 = q, q, q, 255
			case TexMetalGridModeMask:
				q := tmgrQuantizeU8(s.mask)
				r8, g8, b8, a8 = q, q, q, 255
			default: // TexMetalGridModeAlbedo
				r8 = tmgrQuantizeU8(s.albedo[0])
				g8 = tmgrQuantizeU8(s.albedo[1])
				b8 = tmgrQuantizeU8(s.albedo[2])
				a8 = tmgrQuantizeU8(s.alpha)
			}

			o := rowOff + x*4
			primary.Pix[o+0] = r8
			primary.Pix[o+1] = g8
			primary.Pix[o+2] = b8
			primary.Pix[o+3] = a8

			if heightImg != nil {
				q := tmgrQuantizeU8(s.height)
				heightImg.Pix[o+0] = q
				heightImg.Pix[o+1] = q
				heightImg.Pix[o+2] = q
				heightImg.Pix[o+3] = 255
			}
			if roughImg != nil {
				q := tmgrQuantizeU8(s.roughness)
				roughImg.Pix[o+0] = q
				roughImg.Pix[o+1] = q
				roughImg.Pix[o+2] = q
				roughImg.Pix[o+3] = 255
			}
			if maskImg != nil {
				q := tmgrQuantizeU8(s.mask)
				maskImg.Pix[o+0] = q
				maskImg.Pix[o+1] = q
				maskImg.Pix[o+2] = q
				maskImg.Pix[o+3] = 255
			}

			luma := (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
			if p.mode == TexMetalGridModeAlbedo && p.transparent {
				luma *= float64(a8) / 255.0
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

	hSeam, vSeam := tmgrSeamMAE(primary)

	report := TexMetalGridReport{
		Width:          p.width,
		Height:         p.height,
		Style:          string(p.style),
		Mode:           string(p.mode),
		Scale:          p.scale,
		Thickness:      tmgrRound6(p.thickness),
		Transparent:    p.transparent,
		Rust:           tmgrRound6(p.rust),
		Seed:           p.seed,
		OpenFraction:   tmgrRound6(openCount / totalPx),
		MeanLuminance:  tmgrRound6(meanLuma),
		ContrastStdDev: tmgrRound6(math.Sqrt(variance)),
		HorizSeamMAE:   tmgrRound6(hSeam),
		VertSeamMAE:    tmgrRound6(vSeam),
	}
	return TexMetalGridMaps{
		Primary:   primary,
		Height:    heightImg,
		Roughness: roughImg,
		Mask:      maskImg,
	}, report, nil
}

// GenerateTexMetalGridFile synthesizes metal grid texture(s) and writes PNG output(s).
func GenerateTexMetalGridFile(outPath string, opts TexMetalGridOptions) (TexMetalGridReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexMetalGridReport{}, fmt.Errorf("media: output path is required")
	}
	maps, report, err := GenerateTexMetalGridMaps(opts)
	if err != nil {
		return TexMetalGridReport{}, err
	}
	if err := tmgrWritePNGFile(outPath, maps.Primary); err != nil {
		return TexMetalGridReport{}, err
	}
	report.Output = outPath

	if p := strings.TrimSpace(opts.OutHeight); p != "" && maps.Height != nil {
		if err := tmgrWritePNGFile(p, maps.Height); err != nil {
			return TexMetalGridReport{}, err
		}
		report.OutHeight = p
	}
	if p := strings.TrimSpace(opts.OutRoughness); p != "" && maps.Roughness != nil {
		if err := tmgrWritePNGFile(p, maps.Roughness); err != nil {
			return TexMetalGridReport{}, err
		}
		report.OutRoughness = p
	}
	if p := strings.TrimSpace(opts.OutMask); p != "" && maps.Mask != nil {
		if err := tmgrWritePNGFile(p, maps.Mask); err != nil {
			return TexMetalGridReport{}, err
		}
		report.OutMask = p
	}

	return report, nil
}

func tmgrWritePNGFile(outPath string, img *image.NRGBA) error {
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(outPath, img)
}

func tmgrResolveParams(opts TexMetalGridOptions) (tmgrParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexMetalGridWidth
	}
	if w < MinTexMetalGridDim || w > MaxTexMetalGridDim {
		return tmgrParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexMetalGridDim, MaxTexMetalGridDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexMetalGridHeight
	}
	if h < MinTexMetalGridDim || h > MaxTexMetalGridDim {
		return tmgrParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexMetalGridDim, MaxTexMetalGridDim, h)
	}

	style := opts.Style
	if strings.TrimSpace(string(style)) == "" {
		style = DefaultTexMetalGridStyle
	}
	style, err := ParseTexMetalGridStyle(string(style))
	if err != nil {
		return tmgrParams{}, fmt.Errorf("media: %w", err)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexMetalGridMode
	}
	mode, err = ParseTexMetalGridMode(string(mode))
	if err != nil {
		return tmgrParams{}, fmt.Errorf("media: %w", err)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexMetalGridScale
	}
	if scale < MinTexMetalGridScale || scale > MaxTexMetalGridScale {
		return tmgrParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexMetalGridScale, MaxTexMetalGridScale, scale)
	}

	thickness := opts.Thickness
	if thickness == 0 {
		thickness = DefaultTexMetalGridThickness
	}
	if math.IsNaN(thickness) || math.IsInf(thickness, 0) || thickness < MinTexMetalGridThickness || thickness > MaxTexMetalGridThickness {
		return tmgrParams{}, fmt.Errorf("media: thickness must be between %g and %g, got %v", MinTexMetalGridThickness, MaxTexMetalGridThickness, opts.Thickness)
	}

	if math.IsNaN(opts.Rust) || math.IsInf(opts.Rust, 0) || opts.Rust < MinTexMetalGridRust || opts.Rust > MaxTexMetalGridRust {
		return tmgrParams{}, fmt.Errorf("media: rust must be between %g and %g, got %v", MinTexMetalGridRust, MaxTexMetalGridRust, opts.Rust)
	}

	metalHex := strings.TrimSpace(opts.MetalColor)
	if metalHex == "" {
		metalHex = DefaultTexMetalGridMetalColor
	}
	metalRGB, err := tmgrParseHexRGB(metalHex)
	if err != nil {
		return tmgrParams{}, diag.Usagef("-metal-color: %v", err)
	}

	rustHex := strings.TrimSpace(opts.RustColor)
	if rustHex == "" {
		rustHex = DefaultTexMetalGridRustColor
	}
	rustRGB, err := tmgrParseHexRGB(rustHex)
	if err != nil {
		return tmgrParams{}, diag.Usagef("-rust-color: %v", err)
	}

	return tmgrParams{
		width:         w,
		height:        h,
		style:         style,
		mode:          mode,
		scale:         scale,
		thickness:     thickness,
		transparent:   opts.Transparent,
		rust:          opts.Rust,
		metalRGB:      metalRGB,
		rustRGB:       rustRGB,
		seed:          opts.Seed,
		wantHeight:    strings.TrimSpace(opts.OutHeight) != "",
		wantRoughness: strings.TrimSpace(opts.OutRoughness) != "",
		wantMask:      strings.TrimSpace(opts.OutMask) != "",
	}, nil
}

// tmgrEval evaluates albedo, alpha, height, roughness, and cutout mask at periodic UV (u, v) in [0, 1)^2.
func tmgrEval(p tmgrParams, u, v, aa float64) tmgrSample {
	u = tmgrFrac(u)
	v = tmgrFrac(v)

	var g tmgrGeomSample
	switch p.style {
	case TexMetalGridPerforated:
		g = tmgrStylePerforated(p, u, v, aa)
	case TexMetalGridExpanded:
		g = tmgrStyleExpanded(p, u, v, aa)
	case TexMetalGridGrating:
		g = tmgrStyleGrating(p, u, v, aa)
	case TexMetalGridHexGrille:
		g = tmgrStyleHexGrille(p, u, v, aa)
	default: // TexMetalGridChainlink
		g = tmgrStyleChainlink(p, u, v, aa)
	}

	// Strictly tileable periodic multi-scale noise for galvanized spangle, brushed grain, and rust weathering.
	rustPeriod := p.scale * 2
	if rustPeriod < 4 {
		rustPeriod = 4
	}
	finePeriod := p.scale * 6
	if finePeriod < 12 {
		finePeriod = 12
	}
	nCoarse := tmgrPeriodicFBM(u*float64(rustPeriod), v*float64(rustPeriod), rustPeriod, rustPeriod, p.seed+101, 3)
	nFine := tmgrPeriodicValueNoise(u*float64(finePeriod), v*float64(finePeriod), finePeriod, finePeriod, p.seed+307)
	nBrush := tmgrPeriodicValueNoise(u*float64(p.scale*2), v*float64(finePeriod*2), p.scale*2, finePeriod*2, p.seed+521)

	// Rust weathering concentrates in crevices, welds, and knuckles, modulated by periodic FBM.
	rustFactor := 0.0
	if p.rust > 0 {
		creviceBias := g.crevice * 0.42
		field := nCoarse*0.68 + nFine*0.32 + creviceBias
		threshold := 1.02 - p.rust*0.92
		rustFactor = tmgrSmoothstep(threshold-0.22, threshold+0.18, field) * p.rust
		if p.rust > 0.72 {
			rustFactor = tmgrClamp01(rustFactor + (p.rust-0.72)*1.35)
		}
		rustFactor = tmgrClamp01(rustFactor)
	}

	// Metallic steel shading: brushed micro-grain, crown/bevel highlight, AO, and subtle per-strand tone.
	brushMod := 1.0 + 0.08*(nBrush-0.5) + 0.06*g.brushDir
	toneMod := 1.0 + 0.09*g.strandTone
	spangle := 0.94 + 0.12*nFine
	shade := (0.50 + 0.50*g.ao) * (0.84 + 0.28*g.highlight) * brushMod * toneMod * spangle

	metalR := tmgrClamp01(p.metalRGB[0]*shade + 0.08*g.highlight*g.ao)
	metalG := tmgrClamp01(p.metalRGB[1]*shade + 0.08*g.highlight*g.ao)
	metalB := tmgrClamp01(p.metalRGB[2]*shade + 0.09*g.highlight*g.ao)

	// Blend rust/grime weathering onto steel strands.
	if rustFactor > 0 {
		rustShade := (0.56 + 0.44*g.ao) * (0.84 + 0.32*nFine)
		rr := tmgrClamp01(p.rustRGB[0] * rustShade)
		rg := tmgrClamp01(p.rustRGB[1] * rustShade)
		rb := tmgrClamp01(p.rustRGB[2] * rustShade)
		metalR = tmgrLerp(metalR, rr, rustFactor)
		metalG = tmgrLerp(metalG, rg, rustFactor)
		metalB = tmgrLerp(metalB, rb, rustFactor)
	}

	// Albedo output: either alpha cutout (A=0 in open holes, RGB kept clean for mipmap bleeding)
	// or dark recessed industrial backing (A=255).
	var alb [3]float64
	var alpha float64
	if p.transparent {
		alb = [3]float64{metalR, metalG, metalB}
		alpha = g.mask
	} else {
		bgShade := 0.045 + 0.025*nFine
		bg := [3]float64{bgShade * 0.95, bgShade, bgShade * 1.08}
		alb = [3]float64{
			tmgrLerp(bg[0], metalR, g.mask),
			tmgrLerp(bg[1], metalG, g.mask),
			tmgrLerp(bg[2], metalB, g.mask),
		}
		alpha = 1.0
	}

	// Heightmap: metal relief (with slight rust pitting) over 0 in open holes.
	metalHeight := tmgrClamp01(g.height - 0.04*rustFactor*(0.5+0.5*nFine))
	heightVal := tmgrClamp01(metalHeight * g.mask)

	// Roughness map: brushed steel ~0.32 vs rough oxidized rust ~0.85; open holes matte ~0.92.
	steelRough := 0.32 + 0.07*(nFine-0.5) + 0.05*(1.0-g.ao) - 0.04*g.highlight
	rustRough := 0.85 + 0.08*(nFine-0.5)
	metalRough := tmgrClamp01(tmgrLerp(steelRough, rustRough, rustFactor))
	roughVal := tmgrClamp01(tmgrLerp(0.92, metalRough, g.mask))

	return tmgrSample{
		albedo:    alb,
		alpha:     alpha,
		height:    heightVal,
		roughness: roughVal,
		mask:      g.mask,
	}
}

// tmgrStyleChainlink evaluates interlocking galvanized diamond chain-link fence wire
// with alternating over/under twisted knuckles and cylindrical wire height profile.
func tmgrStyleChainlink(p tmgrParams, u, v, aa float64) tmgrGeomSample {
	n := float64(p.scale)
	su := u * n
	sv := v * n

	// Two diagonal wire families at +45 and -45 degrees.
	s1 := tmgrFrac(su + sv)
	s2 := tmgrFrac(su - sv)
	const invSqrt2 = 0.7071067811865476
	dist1 := math.Min(s1, 1.0-s1) * invSqrt2
	dist2 := math.Min(s2, 1.0-s2) * invSqrt2

	// Wire half-width in cell units; strictly < 0.35 so diamond openings stay crisp.
	wireR := p.thickness * 0.42

	// Subtle knuckle bulge right at wire crossings where both diagonals meet.
	crossDist := math.Hypot(dist1, dist2)
	knuckle := 1.0 - tmgrSmoothstep(wireR*0.6, wireR*2.2, crossDist)
	r1 := wireR * (1.0 + 0.14*knuckle)
	r2 := wireR * (1.0 + 0.14*knuckle)

	aaW := aa * invSqrt2
	cov1 := 1.0 - tmgrSmoothstep(r1-aaW, r1+aaW, dist1)
	cov2 := 1.0 - tmgrSmoothstep(r2-aaW, r2+aaW, dist2)
	mask := math.Max(cov1, cov2)

	// Cylindrical cross-section profile for each wire.
	q1 := tmgrClamp01(dist1 / math.Max(r1, 1e-6))
	q2 := tmgrClamp01(dist2 / math.Max(r2, 1e-6))
	cyl1 := math.Sqrt(math.Max(0, 1.0-q1*q1))
	cyl2 := math.Sqrt(math.Max(0, 1.0-q2*q2))

	// Alternating over/under weave strictly periodic for all integer N >= 1:
	// +1 at integer crossings (k, m), -1 at half-integer crossings (k+0.5, m+0.5).
	weaveWave := math.Cos(2.0 * math.Pi * su)
	h1 := (0.34 + 0.50*cyl1) + 0.14*weaveWave*knuckle
	h2 := (0.34 + 0.50*cyl2) - 0.14*weaveWave*knuckle

	// Add slight twisted-wire ridge modulation along the wire axis.
	twist1 := 0.035 * math.Sin(2.0*math.Pi*(su-sv)*2.0) * cyl1
	twist2 := 0.035 * math.Sin(2.0*math.Pi*(su+sv)*2.0) * cyl2
	h1 = tmgrClamp01(h1 + twist1)
	h2 = tmgrClamp01(h2 + twist2)

	// Select upper wire at crossings and apply under-wire AO shadow.
	wire1OnTop := h1 >= h2
	if cov1 > 0.01 && cov2 <= 0.01 {
		wire1OnTop = true
	} else if cov2 > 0.01 && cov1 <= 0.01 {
		wire1OnTop = false
	}

	var heightVal, cyl, ao, strandTone float64
	if wire1OnTop {
		heightVal = h1
		cyl = cyl1
		ao = 0.62 + 0.38*cyl1
		if weaveWave < 0 {
			ao *= 1.0 - 0.25*knuckle
		}
		id := tmgrMod(int(math.Floor(su+sv+0.5)), p.scale)
		strandTone = tmgrHash2F(id, 1, p.seed+17)*2.0 - 1.0
	} else {
		heightVal = h2
		cyl = cyl2
		ao = 0.62 + 0.38*cyl2
		if weaveWave > 0 {
			ao *= 1.0 - 0.25*knuckle
		}
		id := tmgrMod(int(math.Floor(su-sv+0.5)), p.scale)
		strandTone = tmgrHash2F(id, 2, p.seed+29)*2.0 - 1.0
	}

	return tmgrGeomSample{
		mask:       tmgrClamp01(mask),
		height:     tmgrClamp01(heightVal),
		ao:         tmgrClamp01(ao),
		highlight:  tmgrClamp01(cyl*cyl + 0.15*knuckle),
		brushDir:   math.Sin(2.0*math.Pi*(su+sv)*3.0) * 0.35,
		crevice:    tmgrClamp01(knuckle*0.85 + (1.0-cyl)*0.35),
		strandTone: strandTone,
	}
}

// tmgrStylePerforated evaluates a punched sheet-metal industrial grille with staggered
// circular punch holes, stamped bevel rims, and brushed steel surface.
func tmgrStylePerforated(p tmgrParams, u, v, aa float64) tmgrGeomSample {
	n := float64(p.scale)
	su := u * n
	sv := v * n
	lx := tmgrFrac(su)
	ly := tmgrFrac(sv)

	// Two staggered circular punch holes per periodic cell at (0.0, 0.0) and (0.5, 0.5).
	dx1 := tmgrWrapDist(lx, 0.0)
	dy1 := tmgrWrapDist(ly, 0.0)
	dx2 := tmgrWrapDist(lx, 0.5)
	dy2 := tmgrWrapDist(ly, 0.5)

	d1 := math.Hypot(dx1, dy1)
	d2 := math.Hypot(dx2, dy2)
	dHole := math.Min(d1, d2)

	// Higher thickness -> wider solid metal web -> smaller punch hole radius.
	rHole := tmgrClamp(0.3535*(1.0-p.thickness*1.12), 0.11, 0.33)

	// Solid metal mask: 0 inside hole, 1 outside hole.
	mask := tmgrSmoothstep(rHole-aa, rHole+aa, dHole)

	// Stamped chamfer/bevel around each punched hole rim.
	rimWidth := math.Max(0.035, 0.08*(0.35-rHole)+0.025)
	rimT := tmgrSmoothstep(rHole, rHole+rimWidth, dHole)
	heightVal := tmgrLerp(0.46, 0.84, rimT)

	// Subtle directional brushed sheet-metal streaks along X.
	brush := math.Sin(2.0*math.Pi*v*float64(p.scale*12)) * 0.5
	ao := tmgrLerp(0.68, 0.96, rimT)
	highlight := (1.0 - rimT) * 0.65 * mask // Bright specular catch on punched rim chamfer.

	return tmgrGeomSample{
		mask:       tmgrClamp01(mask),
		height:     tmgrClamp01(heightVal),
		ao:         tmgrClamp01(ao),
		highlight:  tmgrClamp01(highlight + 0.18*rimT),
		brushDir:   brush,
		crevice:    tmgrClamp01((1.0 - rimT) * 0.85),
		strandTone: 0.0,
	}
}

// tmgrStyleExpanded evaluates stretched diamond expanded-metal catwalk/security mesh
// with angled beveled strands and flattened diamond bond junctions.
func tmgrStyleExpanded(p tmgrParams, u, v, aa float64) tmgrGeomSample {
	nx := float64(p.scale)
	ny := float64(p.scale * 2) // Elongated 2:1 diamond aspect ratio.
	su := u * nx
	sv := v * ny
	lx := tmgrFrac(su)
	ly := tmgrFrac(sv)

	// Manhattan distance from cell center (0.5, 0.5):
	// m = 0 at center hole, m = 1 at corner holes, m = 0.5 along diamond strand centerlines.
	m := math.Abs(lx-0.5) + math.Abs(ly-0.5)
	signedD := m - 0.5
	dStrand := math.Abs(signedD)

	halfW := p.thickness * 0.52
	aaM := aa * 1.4
	mask := 1.0 - tmgrSmoothstep(halfW-aaM, halfW+aaM, dStrand)

	// Proximity to diamond bond junctions at (0.5, 0), (0.5, 1), (0, 0.5), (1, 0.5).
	nodeA := math.Hypot(lx-0.5, math.Min(ly, 1.0-ly))
	nodeB := math.Hypot(math.Min(lx, 1.0-lx), ly-0.5)
	nodeDist := math.Min(nodeA, nodeB)
	bondFac := 1.0 - tmgrSmoothstep(halfW*0.45, halfW*1.6, nodeDist)

	// Angled strand bevel: expanded metal strands twist so one edge tilts upward.
	across := tmgrClamp(signedD/math.Max(halfW, 1e-6), -1.0, 1.0)
	crown := 1.0 - across*across
	tilt := 0.5 + 0.5*across
	// Flip tilt direction on alternating halves so upper/lower strands catch directional light consistently.
	if ly < 0.5 {
		tilt = 1.0 - tilt
	}
	strandH := 0.42 + 0.34*tilt + 0.16*crown
	heightVal := tmgrLerp(strandH, 0.90, bondFac*0.75)

	ao := 0.62 + 0.24*tilt + 0.14*crown
	highlight := tmgrClamp01(0.55*tilt + 0.35*crown + 0.20*bondFac)

	cellX := tmgrMod(int(math.Floor(su)), p.scale)
	cellY := tmgrMod(int(math.Floor(sv)), p.scale*2)
	strandTone := tmgrHash2F(cellX, cellY, p.seed+43)*2.0 - 1.0

	return tmgrGeomSample{
		mask:       tmgrClamp01(mask),
		height:     tmgrClamp01(heightVal),
		ao:         tmgrClamp01(ao),
		highlight:  highlight,
		brushDir:   across * 0.4,
		crevice:    tmgrClamp01((1.0-tilt)*0.65 + bondFac*0.35),
		strandTone: strandTone * 0.5,
	}
}

// tmgrStyleGrating evaluates heavy welded-steel industrial floor walkway bar grating
// with thick load-bearing bars and thinner recessed perpendicular cross-rods.
func tmgrStyleGrating(p tmgrParams, u, v, aa float64) tmgrGeomSample {
	barCount := p.scale
	rodCount := p.scale / 2
	if rodCount < 1 {
		rodCount = 1
	}

	su := u * float64(barCount)
	sv := v * float64(rodCount)
	lx := tmgrFrac(su)
	ly := tmgrFrac(sv)

	// Thick vertical load-bearing bars centered at lx = 0.5.
	dBar := math.Abs(lx - 0.5)
	barHalfW := p.thickness * 0.46
	barCov := 1.0 - tmgrSmoothstep(barHalfW-aa, barHalfW+aa, dBar)

	// Thin horizontal welded cross-rods centered at ly = 0.5.
	// Scale rod half-width relative to rodCount/barCount so physical thickness stays proportional.
	aspectRatio := float64(rodCount) / float64(barCount)
	rodHalfW := p.thickness * 0.24 * aspectRatio
	aaRod := aa * aspectRatio
	dRod := math.Abs(ly - 0.5)
	rodCov := 1.0 - tmgrSmoothstep(rodHalfW-aaRod, rodHalfW+aaRod, dRod)

	mask := math.Max(barCov, rodCov)

	// Bearing bar flat top with crisp edge bevel and subtle anti-slip serration notches along v.
	barEdge := 1.0 - tmgrSmoothstep(barHalfW*0.72, barHalfW, dBar)
	serration := 0.035 * math.Sin(2.0*math.Pi*v*float64(barCount*4))
	barH := tmgrClamp01(0.76 + 0.16*barEdge + serration)

	// Cross-rod cylindrical profile recessed slightly below the bearing bar top.
	rq := tmgrClamp01(dRod / math.Max(rodHalfW, 1e-6))
	rodCyl := math.Sqrt(math.Max(0, 1.0-rq*rq))
	rodH := 0.38 + 0.32*rodCyl

	// Weld junction proximity where cross-rod meets bearing bar.
	weldProx := (1.0 - tmgrSmoothstep(barHalfW, barHalfW+0.12, dBar)) *
		(1.0 - tmgrSmoothstep(rodHalfW, rodHalfW+0.12*aspectRatio, dRod))

	var heightVal, ao, highlight, brushDir, crevice, strandTone float64
	if barCov >= rodCov*0.95 {
		heightVal = barH
		ao = 0.72 + 0.28*barEdge - 0.14*weldProx*(1.0-barEdge)
		highlight = 0.35 + 0.45*barEdge + 0.12*serration
		brushDir = math.Sin(2.0*math.Pi*u*float64(barCount*6)) * 0.4
		crevice = tmgrClamp01((1.0-barEdge)*0.7 + weldProx*0.5)
		barID := tmgrMod(int(math.Floor(su)), barCount)
		strandTone = tmgrHash2F(barID, 11, p.seed+61)*2.0 - 1.0
	} else {
		heightVal = rodH
		ao = (0.54 + 0.38*rodCyl) * (1.0 - 0.32*weldProx)
		highlight = 0.55 * rodCyl * rodCyl
		brushDir = math.Sin(2.0*math.Pi*v*float64(rodCount*8)) * 0.35
		crevice = tmgrClamp01(weldProx*0.9 + (1.0-rodCyl)*0.4)
		rodID := tmgrMod(int(math.Floor(sv)), rodCount)
		strandTone = tmgrHash2F(rodID, 19, p.seed+73)*2.0 - 1.0
	}

	return tmgrGeomSample{
		mask:       tmgrClamp01(mask),
		height:     tmgrClamp01(heightVal),
		ao:         tmgrClamp01(ao),
		highlight:  tmgrClamp01(highlight),
		brushDir:   brushDir,
		crevice:    crevice,
		strandTone: strandTone * 0.65,
	}
}

// tmgrStyleHexGrille evaluates a strictly tileable hexagonal honeycomb steel vent/speaker grille
// using exact periodic 2-point Voronoi bisector distances.
func tmgrStyleHexGrille(p tmgrParams, u, v, aa float64) tmgrGeomSample {
	nx := p.scale
	ny := int(math.Round(float64(nx) / math.Sqrt(3.0)))
	if ny < 1 {
		ny = 1
	}

	// Metric aspect of one rectangular fundamental cell containing two staggered hex centers.
	aspect := float64(nx) / float64(ny)
	lx := tmgrFrac(u * float64(nx))
	ly := tmgrFrac(v * float64(ny))
	px := lx
	py := ly * aspect

	// Periodic 2-point centered rectangular lattice: centers at (0.5*i, 0.5*j*aspect) where (i+j) is even.
	type pt struct{ x, y float64 }
	var centers [25]pt
	count := 0
	for j := -1; j <= 3; j++ {
		for i := -1; i <= 3; i++ {
			if (i+j)&1 != 0 {
				continue
			}
			centers[count] = pt{
				x: 0.5 * float64(i),
				y: 0.5 * float64(j) * aspect,
			}
			count++
		}
	}

	// Find nearest hex center.
	bestIdx := 0
	bestD2 := math.Inf(1)
	for k := 0; k < count; k++ {
		dx := px - centers[k].x
		dy := py - centers[k].y
		d2 := dx*dx + dy*dy
		if d2 < bestD2 {
			bestD2 = d2
			bestIdx = k
		}
	}
	c0 := centers[bestIdx]

	// Exact Euclidean distance from p to the nearest Voronoi (hex rib) boundary.
	edgeDist := math.Inf(1)
	for k := 0; k < count; k++ {
		if k == bestIdx {
			continue
		}
		vx := centers[k].x - c0.x
		vy := centers[k].y - c0.y
		vLen := math.Hypot(vx, vy)
		if vLen < 1e-9 {
			continue
		}
		mx := 0.5 * (c0.x + centers[k].x)
		my := 0.5 * (c0.y + centers[k].y)
		d := ((mx-px)*vx + (my-py)*vy) / vLen
		if d < edgeDist {
			edgeDist = d
		}
	}
	if edgeDist < 0 {
		edgeDist = 0
	}

	// Hex rib half-width in metric cell units (max half-apothem is 0.5).
	wallHalfW := p.thickness * 0.46
	mask := 1.0 - tmgrSmoothstep(wallHalfW-aa, wallHalfW+aa, edgeDist)

	// Chamfered hex rib height profile: flat top crest near edgeDist=0, beveled slope down to opening.
	q := tmgrClamp01(edgeDist / math.Max(wallHalfW, 1e-6))
	bevel := 1.0 - tmgrSmoothstep(0.45, 1.0, q)
	heightVal := 0.50 + 0.38*bevel

	ao := 0.68 + 0.30*bevel
	highlight := 0.25 + 0.55*bevel

	return tmgrGeomSample{
		mask:       tmgrClamp01(mask),
		height:     tmgrClamp01(heightVal),
		ao:         tmgrClamp01(ao),
		highlight:  tmgrClamp01(highlight),
		brushDir:   math.Sin(2.0*math.Pi*u*float64(nx*6)) * 0.3,
		crevice:    tmgrClamp01((1.0 - bevel) * 0.8),
		strandTone: 0.0,
	}
}

// --- Periodic noise, hashing, color parsing, and metric helpers (tmgr prefix) ---

func tmgrPeriodicFBM(x, y float64, periodX, periodY int, seed int64, octaves int) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	freq := 1.0
	for i := 0; i < octaves; i++ {
		px := periodX * int(freq)
		py := periodY * int(freq)
		sum += amp * tmgrPeriodicValueNoise(x*freq, y*freq, px, py, seed+int64(i*131))
		norm += amp
		amp *= 0.5
		freq *= 2.0
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tmgrPeriodicValueNoise(x, y float64, periodX, periodY int, seed int64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	ux := fx * fx * (3.0 - 2.0*fx)
	uy := fy * fy * (3.0 - 2.0*fy)

	x0 := tmgrMod(ix, periodX)
	x1 := tmgrMod(ix+1, periodX)
	y0 := tmgrMod(iy, periodY)
	y1 := tmgrMod(iy+1, periodY)

	n00 := tmgrHash2F(x0, y0, seed)
	n10 := tmgrHash2F(x1, y0, seed)
	n01 := tmgrHash2F(x0, y1, seed)
	n11 := tmgrHash2F(x1, y1, seed)

	nx0 := tmgrLerp(n00, n10, ux)
	nx1 := tmgrLerp(n01, n11, ux)
	return tmgrLerp(nx0, nx1, uy)
}

func tmgrHash2F(x, y int, seed int64) float64 {
	h := uint64(int64(x)*374761393 + int64(y)*668265263)
	h ^= uint64(seed) * 1442695040888963407
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tmgrParseHexRGB(raw string) ([3]float64, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex RGB color %q (want #RRGGBB)", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex RGB color %q: %w", raw, err)
	}
	return [3]float64{
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}, nil
}

func tmgrSeamMAE(img *image.NRGBA) (horiz, vert float64) {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}

	hSum := 0.0
	for y := 0; y < h; y++ {
		oL := y * img.Stride
		oR := oL + (w-1)*4
		for c := 0; c < 4; c++ {
			hSum += math.Abs(float64(img.Pix[oL+c]) - float64(img.Pix[oR+c]))
		}
	}
	horiz = hSum / float64(h*4*255)

	vSum := 0.0
	lastRow := (h - 1) * img.Stride
	for x := 0; x < w; x++ {
		oT := x * 4
		oB := lastRow + x*4
		for c := 0; c < 4; c++ {
			vSum += math.Abs(float64(img.Pix[oT+c]) - float64(img.Pix[oB+c]))
		}
	}
	vert = vSum / float64(w*4*255)
	return horiz, vert
}

func tmgrWrapDist(a, b float64) float64 {
	d := a - b
	d -= math.Round(d)
	return d
}

func tmgrFrac(v float64) float64 {
	return v - math.Floor(v)
}

func tmgrMod(a, m int) int {
	if m <= 0 {
		return 0
	}
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tmgrMinInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func tmgrClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tmgrClamp01(v float64) float64 {
	return tmgrClamp(v, 0.0, 1.0)
}

func tmgrLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tmgrSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tmgrClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tmgrQuantizeU8(v float64) uint8 {
	v = tmgrClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tmgrRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
