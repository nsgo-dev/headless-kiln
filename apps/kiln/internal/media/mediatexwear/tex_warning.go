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

// TexWarningStyle names a procedural industrial hazard warning texture layout.
type TexWarningStyle string

const (
	TexWarningStripes   TexWarningStyle = "stripes"
	TexWarningChevron   TexWarningStyle = "chevron"
	TexWarningBorder    TexWarningStyle = "border"
	TexWarningRadiation TexWarningStyle = "radiation"
	TexWarningAirlock   TexWarningStyle = "airlock"
)

// TexWarningMode names the primary output channel produced by texwarning.
type TexWarningMode string

const (
	TexWarningModeAlbedo    TexWarningMode = "albedo"
	TexWarningModeRoughness TexWarningMode = "roughness"
	TexWarningModeMetallic  TexWarningMode = "metallic"
	TexWarningModeMask      TexWarningMode = "mask"
)

const (
	DefaultTexWarningWidth   = 512
	DefaultTexWarningHeight  = 512
	MinTexWarningDim         = 1
	MaxTexWarningDim         = 4096
	DefaultTexWarningStyle   = TexWarningStripes
	DefaultTexWarningMode    = TexWarningModeAlbedo
	DefaultTexWarningStripes = 6
	MinTexWarningStripes     = 2
	MaxTexWarningStripes     = 24
	DefaultTexWarningWear    = 0.3
	MinTexWarningWear        = 0.0
	MaxTexWarningWear        = 1.0
	DefaultTexWarningColor1  = "#f2b705"
	DefaultTexWarningColor2  = "#1c1e21"
	DefaultTexWarningSeed    = int64(1)
)

// ListTexWarningStyles returns all supported hazard warning styles in canonical order.
func ListTexWarningStyles() []string {
	return []string{
		string(TexWarningStripes),
		string(TexWarningChevron),
		string(TexWarningBorder),
		string(TexWarningRadiation),
		string(TexWarningAirlock),
	}
}

// ParseTexWarningStyle validates and normalizes a hazard warning style name.
func ParseTexWarningStyle(raw string) (TexWarningStyle, error) {
	s := TexWarningStyle(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case TexWarningStripes, TexWarningChevron, TexWarningBorder, TexWarningRadiation, TexWarningAirlock:
		return s, nil
	default:
		return "", fmt.Errorf("unknown gen tex warning style %q (want %s)", raw, strings.Join(ListTexWarningStyles(), ", "))
	}
}

// ListTexWarningModes returns all supported output modes in canonical order.
func ListTexWarningModes() []string {
	return []string{
		string(TexWarningModeAlbedo),
		string(TexWarningModeRoughness),
		string(TexWarningModeMetallic),
		string(TexWarningModeMask),
	}
}

// ParseTexWarningMode validates and normalizes a hazard warning output mode name.
func ParseTexWarningMode(raw string) (TexWarningMode, error) {
	m := TexWarningMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexWarningModeAlbedo, TexWarningModeRoughness, TexWarningModeMetallic, TexWarningModeMask:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex warning mode %q (want %s)", raw, strings.Join(ListTexWarningModes(), ", "))
	}
}

// TexWarningOptions configures GenerateTexWarning, GenerateTexWarningMaps,
// and GenerateTexWarningFile.
type TexWarningOptions struct {
	Width        int
	Height       int
	Style        TexWarningStyle
	Mode         TexWarningMode
	Stripes      int
	Wear         float64
	Color1       string
	Color2       string
	Seed         int64
	OutRoughness string
	OutMetallic  string
	OutMask      string
}

// DefaultTexWarningOptions returns TexWarningOptions populated with defaults.
func DefaultTexWarningOptions() TexWarningOptions {
	return TexWarningOptions{
		Width:   DefaultTexWarningWidth,
		Height:  DefaultTexWarningHeight,
		Style:   DefaultTexWarningStyle,
		Mode:    DefaultTexWarningMode,
		Stripes: DefaultTexWarningStripes,
		Wear:    DefaultTexWarningWear,
		Color1:  DefaultTexWarningColor1,
		Color2:  DefaultTexWarningColor2,
		Seed:    DefaultTexWarningSeed,
	}
}

// TexWarningMaps holds the primary mode image plus any requested auxiliary PBR maps.
type TexWarningMaps struct {
	Primary   *image.NRGBA
	Roughness *image.NRGBA
	Metallic  *image.NRGBA
	Mask      *image.NRGBA
}

// TexWarningReport summarizes a generated procedural industrial hazard warning texture set.
type TexWarningReport struct {
	Output         string  `json:"output,omitempty"`
	OutRoughness   string  `json:"outRoughness,omitempty"`
	OutMetallic    string  `json:"outMetallic,omitempty"`
	OutMask        string  `json:"outMask,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Style          string  `json:"style"`
	Mode           string  `json:"mode"`
	Stripes        int     `json:"stripes"`
	Wear           float64 `json:"wear"`
	Color1         string  `json:"color1"`
	Color2         string  `json:"color2"`
	Seed           int64   `json:"seed"`
	MaskCoverage   float64 `json:"maskCoverage"`
	WearFraction   float64 `json:"wearFraction"`
	MeanLuminance  float64 `json:"meanLuminance"`
	ContrastStdDev float64 `json:"contrastStdDev"`
	HorizSeamMAE   float64 `json:"horizSeamMAE"`
	VertSeamMAE    float64 `json:"vertSeamMAE"`
}

type twrnParams struct {
	width         int
	height        int
	style         TexWarningStyle
	mode          TexWarningMode
	stripes       int
	wear          float64
	color1Hex     string
	color2Hex     string
	color1        [3]float64
	color2        [3]float64
	seed          int64
	aa            float64
	wantRoughness bool
	wantMetallic  bool
	wantMask      bool
}

type twrnSample struct {
	albedo    [3]float64
	roughness float64
	metallic  float64
	mask      float64
	chip      float64
}

// GenerateTexWarning synthesizes a single primary industrial hazard texture matching opts.Mode.
func GenerateTexWarning(opts TexWarningOptions) (*image.NRGBA, TexWarningReport, error) {
	maps, report, err := GenerateTexWarningMaps(opts)
	if err != nil {
		return nil, TexWarningReport{}, err
	}
	return maps.Primary, report, nil
}

// GenerateTexWarningMaps synthesizes the primary mode image and any auxiliary maps
// requested via OutRoughness, OutMetallic, or OutMask in a single deterministic pass.
func GenerateTexWarningMaps(opts TexWarningOptions) (TexWarningMaps, TexWarningReport, error) {
	p, err := twrnResolveParams(opts)
	if err != nil {
		return TexWarningMaps{}, TexWarningReport{}, err
	}

	primary := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	var roughImg, metalImg, maskImg *image.NRGBA
	if p.wantRoughness {
		roughImg = image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	}
	if p.wantMetallic {
		metalImg = image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	}
	if p.wantMask {
		maskImg = image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	}

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	lumaSum := 0.0
	lumaSqSum := 0.0
	maskCount := 0.0
	wearCount := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * primary.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := twrnEval(p, u, v)

			if s.mask >= 0.5 {
				maskCount += 1.0
			}
			if s.chip > 0.25 {
				wearCount += 1.0
			}

			var r8, g8, b8 uint8
			switch p.mode {
			case TexWarningModeRoughness:
				q := twrnQuantizeU8(s.roughness)
				r8, g8, b8 = q, q, q
			case TexWarningModeMetallic:
				q := twrnQuantizeU8(s.metallic)
				r8, g8, b8 = q, q, q
			case TexWarningModeMask:
				q := twrnQuantizeU8(s.mask)
				r8, g8, b8 = q, q, q
			default: // TexWarningModeAlbedo
				r8 = twrnQuantizeU8(s.albedo[0])
				g8 = twrnQuantizeU8(s.albedo[1])
				b8 = twrnQuantizeU8(s.albedo[2])
			}

			o := rowOff + x*4
			primary.Pix[o+0] = r8
			primary.Pix[o+1] = g8
			primary.Pix[o+2] = b8
			primary.Pix[o+3] = 255

			if roughImg != nil {
				q := twrnQuantizeU8(s.roughness)
				roughImg.Pix[o+0] = q
				roughImg.Pix[o+1] = q
				roughImg.Pix[o+2] = q
				roughImg.Pix[o+3] = 255
			}
			if metalImg != nil {
				q := twrnQuantizeU8(s.metallic)
				metalImg.Pix[o+0] = q
				metalImg.Pix[o+1] = q
				metalImg.Pix[o+2] = q
				metalImg.Pix[o+3] = 255
			}
			if maskImg != nil {
				q := twrnQuantizeU8(s.mask)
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

	hSeam, vSeam := twrnSeamMAE(primary)

	report := TexWarningReport{
		Width:          p.width,
		Height:         p.height,
		Style:          string(p.style),
		Mode:           string(p.mode),
		Stripes:        p.stripes,
		Wear:           p.wear,
		Color1:         p.color1Hex,
		Color2:         p.color2Hex,
		Seed:           p.seed,
		MaskCoverage:   twrnRound6(maskCount / totalPx),
		WearFraction:   twrnRound6(wearCount / totalPx),
		MeanLuminance:  twrnRound6(meanLuma),
		ContrastStdDev: twrnRound6(math.Sqrt(variance)),
		HorizSeamMAE:   twrnRound6(hSeam),
		VertSeamMAE:    twrnRound6(vSeam),
	}
	return TexWarningMaps{
		Primary:   primary,
		Roughness: roughImg,
		Metallic:  metalImg,
		Mask:      maskImg,
	}, report, nil
}

// GenerateTexWarningFile synthesizes industrial hazard texture(s) and writes PNG output(s).
func GenerateTexWarningFile(outPath string, opts TexWarningOptions) (TexWarningReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexWarningReport{}, fmt.Errorf("media: output path is required")
	}
	maps, report, err := GenerateTexWarningMaps(opts)
	if err != nil {
		return TexWarningReport{}, err
	}
	if err := twrnWritePNGFile(outPath, maps.Primary); err != nil {
		return TexWarningReport{}, err
	}
	report.Output = outPath

	if p := strings.TrimSpace(opts.OutRoughness); p != "" && maps.Roughness != nil {
		if err := twrnWritePNGFile(p, maps.Roughness); err != nil {
			return TexWarningReport{}, err
		}
		report.OutRoughness = p
	}
	if p := strings.TrimSpace(opts.OutMetallic); p != "" && maps.Metallic != nil {
		if err := twrnWritePNGFile(p, maps.Metallic); err != nil {
			return TexWarningReport{}, err
		}
		report.OutMetallic = p
	}
	if p := strings.TrimSpace(opts.OutMask); p != "" && maps.Mask != nil {
		if err := twrnWritePNGFile(p, maps.Mask); err != nil {
			return TexWarningReport{}, err
		}
		report.OutMask = p
	}

	return report, nil
}

func twrnWritePNGFile(outPath string, img *image.NRGBA) error {
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(outPath, img)
}

func twrnResolveParams(opts TexWarningOptions) (twrnParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexWarningWidth
	}
	if w < MinTexWarningDim || w > MaxTexWarningDim {
		return twrnParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexWarningDim, MaxTexWarningDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexWarningHeight
	}
	if h < MinTexWarningDim || h > MaxTexWarningDim {
		return twrnParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexWarningDim, MaxTexWarningDim, h)
	}

	style := opts.Style
	if strings.TrimSpace(string(style)) == "" {
		style = DefaultTexWarningStyle
	}
	style, err := ParseTexWarningStyle(string(style))
	if err != nil {
		return twrnParams{}, fmt.Errorf("media: %w", err)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexWarningMode
	}
	mode, err = ParseTexWarningMode(string(mode))
	if err != nil {
		return twrnParams{}, fmt.Errorf("media: %w", err)
	}

	stripes := opts.Stripes
	if stripes == 0 {
		stripes = DefaultTexWarningStripes
	}
	if stripes < MinTexWarningStripes || stripes > MaxTexWarningStripes {
		return twrnParams{}, fmt.Errorf("media: stripes must be between %d and %d, got %d", MinTexWarningStripes, MaxTexWarningStripes, stripes)
	}

	wear := opts.Wear
	if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < MinTexWarningWear || wear > MaxTexWarningWear {
		return twrnParams{}, fmt.Errorf("media: wear must be between %g and %g, got %v", MinTexWarningWear, MaxTexWarningWear, wear)
	}

	c1Hex := strings.TrimSpace(opts.Color1)
	if c1Hex == "" {
		c1Hex = DefaultTexWarningColor1
	}
	c1, err := twrnParseHexRGB(c1Hex)
	if err != nil {
		return twrnParams{}, diag.Usagef("-color1: %v", err)
	}

	c2Hex := strings.TrimSpace(opts.Color2)
	if c2Hex == "" {
		c2Hex = DefaultTexWarningColor2
	}
	c2, err := twrnParseHexRGB(c2Hex)
	if err != nil {
		return twrnParams{}, diag.Usagef("-color2: %v", err)
	}

	minDim := w
	if h < minDim {
		minDim = h
	}
	aa := math.Max(1.25/float64(minDim), 1e-4)

	return twrnParams{
		width:         w,
		height:        h,
		style:         style,
		mode:          mode,
		stripes:       stripes,
		wear:          wear,
		color1Hex:     c1Hex,
		color2Hex:     c2Hex,
		color1:        c1,
		color2:        c2,
		seed:          opts.Seed,
		aa:            aa,
		wantRoughness: strings.TrimSpace(opts.OutRoughness) != "",
		wantMetallic:  strings.TrimSpace(opts.OutMetallic) != "",
		wantMask:      strings.TrimSpace(opts.OutMask) != "",
	}, nil
}

// twrnEval evaluates albedo, roughness, metallic, and clean stripe/symbol mask at normalized (u, v).
func twrnEval(p twrnParams, u, v float64) twrnSample {
	switch p.style {
	case TexWarningChevron:
		return twrnEvalChevron(p, u, v)
	case TexWarningBorder:
		return twrnEvalBorder(p, u, v)
	case TexWarningRadiation:
		return twrnEvalRadiation(p, u, v)
	case TexWarningAirlock:
		return twrnEvalAirlock(p, u, v)
	default:
		return twrnEvalStripes(p, u, v)
	}
}

// twrnStripeWave evaluates a seamless anti-aliased 50/50 square wave for phase t,
// returning the clean mask in [0, 1] and an edge proximity factor in [0, 1] for paint chipping.
func twrnStripeWave(t, aaPhase float64) (mask, edgeProx float64) {
	frac := t - math.Floor(t)
	// Signed distance inside the [0, 0.5) band, periodic across 0/1.
	// Distance to nearest boundary (0, 0.5, 1.0):
	d0 := math.Min(frac, 1.0-frac)
	dHalf := math.Abs(frac - 0.5)
	distToEdge := math.Min(d0, dHalf)

	// Smoothly transition across 0 and 0.5.
	rise := twrnSmoothstep(0.0, aaPhase, frac) * (1.0 - twrnSmoothstep(1.0-aaPhase, 1.0, frac))
	fall := 1.0 - twrnSmoothstep(0.5-aaPhase, 0.5+aaPhase, frac)
	mask = twrnClamp01(rise * fall)

	edgeProx = 1.0 - twrnSmoothstep(0.0, 0.14, distToEdge)
	return mask, edgeProx
}

// twrnEvalStripes renders 45-degree diagonal yellow-and-black safety hazard stripes.
func twrnEvalStripes(p twrnParams, u, v float64) twrnSample {
	freq := float64(p.stripes)
	t := (u + v) * freq
	aaPhase := math.Min(0.22, p.aa*freq*1.414)
	mask, edgeProx := twrnStripeWave(t, aaPhase)

	baseAlbedo := twrnLerpRGB(p.color2, p.color1, mask)
	return twrnApplyPaintedSurface(p, u, v, baseAlbedo, mask, edgeProx, 0.45, 0.0, 1.0)
}

// twrnEvalChevron renders directional V-shaped industrial safety chevron arrows.
func twrnEvalChevron(p twrnParams, u, v float64) twrnSample {
	freq := float64(p.stripes)
	// Symmetric triangle wave across u: 1 at u=0 and u=1, 0 at u=0.5 (strictly periodic in u).
	triU := math.Abs(2.0*u - 1.0)
	t := (v + 0.5*triU) * freq
	aaPhase := math.Min(0.22, p.aa*freq*1.414)
	mask, edgeProx := twrnStripeWave(t, aaPhase)

	// Extra wear along the central chevron spine (u=0.5) and wrap spine (u=0/1).
	spineDist := math.Min(math.Abs(u-0.5), math.Min(u, 1.0-u))
	spineEdge := 1.0 - twrnSmoothstep(0.0, 0.035, spineDist)
	edgeProx = math.Max(edgeProx, spineEdge*0.65)

	baseAlbedo := twrnLerpRGB(p.color2, p.color1, mask)
	return twrnApplyPaintedSurface(p, u, v, baseAlbedo, mask, edgeProx, 0.45, 0.0, 1.0)
}

// twrnEvalBorder renders top & bottom hazard stripe bands framing a dark brushed-steel
// central plate with subtle bolt dots.
func twrnEvalBorder(p twrnParams, u, v float64) twrnSample {
	const bandH = 0.20
	const bevelW = 0.018

	// Distance from top/bottom edges: periodic in v because band covers [0, 0.20] and [0.80, 1.0].
	dvEdge := math.Min(v, 1.0-v)
	inBand := 1.0 - twrnSmoothstep(bandH-p.aa, bandH+p.aa, dvEdge)

	freq := float64(p.stripes)
	t := (u + v) * freq
	aaPhase := math.Min(0.22, p.aa*freq*1.414)
	stripeMask, stripeEdge := twrnStripeWave(t, aaPhase)

	// Bevel seam separating hazard bands from the central steel plate.
	seamDist := math.Abs(dvEdge - bandH)
	seamMask := 1.0 - twrnSmoothstep(bevelW*0.35, bevelW, seamDist)

	// Brushed dark steel central plate.
	brush := twrnFBM(u, v, 4, 48, 3, p.seed+101)
	panelNoise := twrnFBM(u, v, 8, 8, 3, p.seed+107)
	steelTone := 0.19 + 0.08*brush + 0.04*(panelNoise-0.5)
	plateAlbedo := [3]float64{steelTone * 0.96, steelTone, steelTone * 1.06}

	// Subtle horizontal recessed seam across plate center (v = 0.5).
	midSeam := 1.0 - twrnSmoothstep(0.002, 0.009, math.Abs(v-0.5))
	plateAlbedo = twrnScaleRGB(plateAlbedo, 1.0-0.45*midSeam)

	// Evenly spaced recessed industrial bolt dots along v = 0.28 and v = 0.72.
	boltCount := p.stripes
	if boltCount < 4 {
		boltCount = 4
	}
	bu := u * float64(boltCount)
	bCell := bu - math.Floor(bu) - 0.5
	boltDX := bCell / float64(boltCount)
	boltDY := math.Min(math.Abs(v-0.28), math.Abs(v-0.72))
	boltR := math.Hypot(boltDX, boltDY)
	boltBody := 1.0 - twrnSmoothstep(0.014, 0.018, boltR)
	boltRim := twrnSmoothstep(0.011, 0.015, boltR) * (1.0 - twrnSmoothstep(0.016, 0.022, boltR))
	// Dark recessed ring + metallic bolt head highlight.
	plateAlbedo = twrnScaleRGB(plateAlbedo, 1.0-0.55*boltRim)
	plateAlbedo = twrnLerpRGB(plateAlbedo, [3]float64{0.34, 0.36, 0.39}, boltBody*0.75)

	plateRough := twrnClamp01(0.36 + 0.09*(0.5-brush) + 0.25*boltRim + 0.15*midSeam)
	plateMetal := twrnClamp01(0.84 - 0.30*boltRim - 0.20*midSeam)

	// Hazard band painted surface.
	bandAlbedo := twrnLerpRGB(p.color2, p.color1, stripeMask)
	bandEdge := math.Max(stripeEdge, seamMask)

	// Composite band vs central steel plate.
	baseAlbedo := twrnLerpRGB(plateAlbedo, bandAlbedo, inBand)
	baseAlbedo = twrnScaleRGB(baseAlbedo, 1.0-0.55*seamMask)
	baseRough := twrnLerp(plateRough, 0.45, inBand)
	baseRough = twrnLerp(baseRough, 0.72, seamMask)
	baseMetal := twrnLerp(plateMetal, 0.0, inBand)

	// Paint chipping applies strongly to the painted hazard bands and edges, lightly to steel plate.
	paintWeight := inBand
	edgeProx := twrnLerp(seamMask+boltRim*0.5, bandEdge, inBand)
	cleanMask := stripeMask * inBand

	return twrnApplyPaintedSurface(p, u, v, baseAlbedo, cleanMask, edgeProx, baseRough, baseMetal, paintWeight)
}

// twrnEvalRadiation renders an iconic trefoil radiation hazard placard with a weathered
// industrial border frame.
func twrnEvalRadiation(p twrnParams, u, v float64) twrnSample {
	// Outer border frame (solid dark charcoal at edges so borders wrap cleanly).
	margin := math.Min(math.Min(u, 1.0-u), math.Min(v, 1.0-v))
	outerFrame := 1.0 - twrnSmoothstep(0.055-p.aa, 0.055+p.aa, margin)
	// Inner accent black pinstripe at margin [0.085, 0.105].
	innerLine := twrnSmoothstep(0.082-p.aa, 0.082+p.aa, margin) * (1.0 - twrnSmoothstep(0.102-p.aa, 0.102+p.aa, margin))

	// Trefoil radiation symbol centered at (0.5, 0.5).
	dx := u - 0.5
	dy := v - 0.5
	r := math.Hypot(dx, dy)
	ang := math.Atan2(dy, dx) // [-pi, pi], +Y is down

	// Central dot: r <= 0.068.
	centerDot := 1.0 - twrnSmoothstep(0.068-p.aa, 0.068+p.aa, r)

	// Three 60-degree blades: inner radius 0.108, outer radius 0.305.
	// Standard ISO 361 orientations in Y-down image coords: -150 deg, -30 deg, +90 deg.
	bladeRadial := twrnSmoothstep(0.108-p.aa, 0.108+p.aa, r) * (1.0 - twrnSmoothstep(0.305-p.aa, 0.305+p.aa, r))
	bladeAngular := 0.0
	bladeCenters := [3]float64{math.Pi / 2.0, -math.Pi / 6.0, -5.0 * math.Pi / 6.0}
	angAA := p.aa / math.Max(r, 0.08)
	halfBlade := math.Pi / 6.0 // 30 degrees half-angle => 60 degrees total per blade
	for _, bc := range bladeCenters {
		da := twrnAngleDiff(ang, bc)
		w := 1.0 - twrnSmoothstep(halfBlade-angAA, halfBlade+angAA, da)
		if w > bladeAngular {
			bladeAngular = w
		}
	}
	trefoil := math.Max(centerDot, bladeRadial*bladeAngular)

	// Subtle corner rivets inside the placard frame.
	rivetMask := 0.0
	rivetPts := [4][2]float64{{0.14, 0.14}, {0.86, 0.14}, {0.14, 0.86}, {0.86, 0.86}}
	for _, pt := range rivetPts {
		dr := math.Hypot(u-pt[0], v-pt[1])
		rv := 1.0 - twrnSmoothstep(0.013, 0.018, dr)
		if rv > rivetMask {
			rivetMask = rv
		}
	}

	// Dark symbol + border vs bright safety color1 field.
	darkRegion := math.Max(math.Max(outerFrame, innerLine), trefoil)
	mask := twrnClamp01(1.0 - darkRegion)

	baseAlbedo := twrnLerpRGB(p.color2, p.color1, mask)
	// Metallic corner rivets.
	baseAlbedo = twrnLerpRGB(baseAlbedo, [3]float64{0.42, 0.45, 0.48}, rivetMask*0.85)
	baseRough := twrnLerp(0.45, 0.28, rivetMask)
	baseMetal := twrnLerp(0.0, 0.88, rivetMask)

	// Edge proximity near frame and trefoil silhouette for chipped placard paint.
	frameEdge := 1.0 - twrnSmoothstep(0.0, 0.04, math.Abs(margin-0.055))
	symEdge := 4.0 * mask * (1.0 - mask)
	edgeProx := twrnClamp01(math.Max(frameEdge, symEdge))

	return twrnApplyPaintedSurface(p, u, v, baseAlbedo, mask, edgeProx, baseRough, baseMetal, 1.0-rivetMask)
}

// twrnEvalAirlock renders a sci-fi hangar/airlock floor trim with illuminated amber/red
// caution chevrons, dark recessed tread channel, and glowing edge strips.
func twrnEvalAirlock(p twrnParams, u, v float64) twrnSample {
	dvEdge := math.Min(v, 1.0-v)

	// Outer deck framing: [0, 0.14] and [0.86, 1.0].
	inDeck := 1.0 - twrnSmoothstep(0.14-p.aa, 0.14+p.aa, dvEdge)

	// Glowing edge strips: [0.145, 0.185] and [0.815, 0.855].
	glowStrip := twrnSmoothstep(0.145-p.aa, 0.145+p.aa, dvEdge) * (1.0 - twrnSmoothstep(0.185-p.aa, 0.185+p.aa, dvEdge))
	// Soft halo bleed around the glowing edge strips.
	glowHalo := twrnSmoothstep(0.11, 0.165, dvEdge) * (1.0 - twrnSmoothstep(0.165, 0.22, dvEdge))

	// Recessed central channel: [0.19, 0.81], chevrons inside [0.24, 0.76].
	inChevronBand := twrnSmoothstep(0.24-p.aa, 0.24+p.aa, dvEdge)

	freq := float64(p.stripes)
	dvCenter := math.Abs(v - 0.5)
	// Directional chevrons pointing along +u, strictly periodic in u.
	t := (u - 0.75*dvCenter) * freq
	aaPhase := math.Min(0.22, p.aa*freq*1.35)
	chevWave, chevEdge := twrnStripeWave(t, aaPhase)
	chevMask := chevWave * inChevronBand

	// Brushed dark gunmetal tread & deck ribs.
	brush := twrnFBM(u, v, 6, 40, 3, p.seed+211)
	ribFreq := float64(p.stripes * 2)
	rib := 0.5 + 0.5*math.Sin(u*2.0*math.Pi*ribFreq)
	ribHeight := twrnSmoothstep(0.35, 0.65, rib)

	deckTone := 0.14 + 0.06*ribHeight + 0.04*brush
	deckAlbedo := [3]float64{
		twrnLerp(p.color2[0], deckTone*0.95, 0.65),
		twrnLerp(p.color2[1], deckTone, 0.65),
		twrnLerp(p.color2[2], deckTone*1.08, 0.65),
	}

	// Recessed channel floor: darker gunmetal with subtle diagonal grip micro-tread.
	channelTone := 0.09 + 0.035*brush
	channelAlbedo := [3]float64{
		twrnLerp(p.color2[0]*0.75, channelTone*0.95, 0.55),
		twrnLerp(p.color2[1]*0.75, channelTone, 0.55),
		twrnLerp(p.color2[2]*0.75, channelTone*1.08, 0.55),
	}

	// Illuminated amber/red caution tint derived from color1 (warm emissive lift).
	litAmber := [3]float64{
		twrnClamp01(p.color1[0]*1.06 + 0.06),
		twrnClamp01(p.color1[1]*0.74 + 0.02),
		twrnClamp01(p.color1[2] * 0.32),
	}
	stripGlow := [3]float64{
		twrnClamp01(p.color1[0]*1.10 + 0.10),
		twrnClamp01(p.color1[1]*0.58 + 0.04),
		twrnClamp01(p.color1[2] * 0.22),
	}

	baseAlbedo := twrnLerpRGB(channelAlbedo, deckAlbedo, inDeck)
	// Add soft amber spill onto neighboring metal.
	baseAlbedo = [3]float64{
		twrnClamp01(baseAlbedo[0] + stripGlow[0]*glowHalo*0.20),
		twrnClamp01(baseAlbedo[1] + stripGlow[1]*glowHalo*0.20),
		twrnClamp01(baseAlbedo[2] + stripGlow[2]*glowHalo*0.20),
	}
	baseAlbedo = twrnLerpRGB(baseAlbedo, litAmber, chevMask)
	baseAlbedo = twrnLerpRGB(baseAlbedo, stripGlow, glowStrip)

	litMask := twrnClamp01(math.Max(chevMask, glowStrip))
	baseRough := twrnLerp(0.38-0.06*inDeck+0.08*(1.0-ribHeight)*inDeck, 0.20, litMask)
	baseMetal := twrnLerp(0.78+0.08*inDeck, 0.0, litMask)

	// Wear scuffs the painted/illuminated chevrons and deck edges.
	edgeProx := twrnClamp01(math.Max(chevEdge*inChevronBand, 1.0-twrnSmoothstep(0.0, 0.03, math.Abs(dvEdge-0.14))))
	return twrnApplyPaintedSurface(p, u, v, baseAlbedo, litMask, edgeProx, baseRough, baseMetal, 0.65+0.35*litMask)
}

// twrnApplyPaintedSurface overlays deterministic paint chipping (exposing bare brushed steel),
// micro-scuffing, and industrial grime streaks across albedo, roughness, and metallic channels.
func twrnApplyPaintedSurface(
	p twrnParams,
	u, v float64,
	baseAlbedo [3]float64,
	cleanMask float64,
	edgeProx float64,
	baseRough float64,
	baseMetal float64,
	paintWeight float64,
) twrnSample {
	// Subtle paint micro-variation (orange-peel texture).
	micro := twrnFBM(u, v, 24, 24, 2, p.seed+11)
	albedo := [3]float64{
		twrnClamp01(baseAlbedo[0] * (0.97 + 0.06*micro)),
		twrnClamp01(baseAlbedo[1] * (0.97 + 0.06*micro)),
		twrnClamp01(baseAlbedo[2] * (0.97 + 0.06*micro)),
	}
	rough := twrnClamp01(baseRough + 0.04*(micro-0.5))
	metal := twrnClamp01(baseMetal)

	if p.wear <= 0 {
		return twrnSample{
			albedo:    albedo,
			roughness: rough,
			metallic:  metal,
			mask:      twrnClamp01(cleanMask),
			chip:      0,
		}
	}

	// 1. Paint chipping: concentrated along stripe/border edges and organic wear patches.
	chipFBM := twrnFBM(u, v, 10, 10, 4, p.seed+23)
	chipFine := twrnFBM(u, v, 28, 28, 3, p.seed+37)
	chipCell := 1.0 - twrnWorley(u, v, 14, 14, p.seed+53)

	// Scuff streaks (horizontal/diagonal anisotropic scratches).
	scuffA := twrnFBM(u, v, 6, 36, 3, p.seed+71)
	scuffB := twrnFBM(u, v, 32, 8, 2, p.seed+89)
	scuffField := math.Max(scuffA, scuffB)

	chipField := chipFBM*0.44 + chipFine*0.24 + chipCell*0.18 + edgeProx*0.38 + (scuffField-0.5)*0.22
	chipThresh := 0.96 - 0.56*p.wear
	chipMask := twrnSmoothstep(chipThresh-0.07, chipThresh+0.07, chipField) * paintWeight * (0.35 + 0.65*p.wear)
	chipMask = twrnClamp01(chipMask)

	// Bare scuffed brushed steel exposed beneath chipped paint.
	if chipMask > 1e-4 {
		steelGrain := twrnFBM(u, v, 6, 48, 3, p.seed+131)
		steelVal := 0.58 + 0.16*steelGrain
		steelAlbedo := [3]float64{steelVal * 0.96, steelVal, steelVal * 1.05}
		steelRough := 0.23 + 0.07*(1.0-steelGrain) // ~0.25 shiny exposed metal
		steelMetal := 0.95

		albedo = twrnLerpRGB(albedo, steelAlbedo, chipMask)
		rough = twrnLerp(rough, steelRough, chipMask)
		metal = twrnLerp(metal, steelMetal, chipMask)
	}

	// 2. Industrial grime streaks & oil soot (matte ~0.85 roughness, dielectric).
	streak := twrnFBM(u, v, 16, 3, 4, p.seed+157)
	blotch := twrnFBM(u, v, 6, 6, 3, p.seed+173)
	grimeField := streak*0.58 + blotch*0.32 + edgeProx*0.16
	grimeThresh := 0.88 - 0.48*p.wear
	grimeMask := twrnSmoothstep(grimeThresh-0.14, grimeThresh+0.14, grimeField) * (0.30 + 0.55*p.wear)
	grimeMask = twrnClamp01(grimeMask)

	if grimeMask > 1e-4 {
		soot := [3]float64{0.11, 0.10, 0.085}
		albedo = [3]float64{
			twrnLerp(albedo[0]*twrnLerp(1.0, 0.42, grimeMask), soot[0], grimeMask*0.45),
			twrnLerp(albedo[1]*twrnLerp(1.0, 0.39, grimeMask), soot[1], grimeMask*0.45),
			twrnLerp(albedo[2]*twrnLerp(1.0, 0.35, grimeMask), soot[2], grimeMask*0.45),
		}
		rough = twrnLerp(rough, 0.85, grimeMask)
		metal = twrnLerp(metal, 0.0, grimeMask*0.85)
	}

	return twrnSample{
		albedo:    albedo,
		roughness: twrnClamp01(rough),
		metallic:  twrnClamp01(metal),
		mask:      twrnClamp01(cleanMask),
		chip:      chipMask,
	}
}

// twrnFBM evaluates deterministic 2D periodic fractal Brownian motion in [0, 1].
func twrnFBM(u, v float64, periodX, periodY, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	px := periodX
	py := periodY
	for o := range octaves {
		n := twrnValueNoise2D(u*float64(px), v*float64(py), px, py, seed+int64(o)*1009)
		sum += n * amp
		norm += amp
		amp *= 0.5
		px *= 2
		py *= 2
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func twrnValueNoise2D(x, y float64, periodX, periodY int, seed int64) float64 {
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	ux := fx * fx * fx * (fx*(fx*6.0-15.0) + 10.0)
	uy := fy * fy * fy * (fy*(fy*6.0-15.0) + 10.0)

	x0 := twrnMod(ix, periodX)
	x1 := twrnMod(ix+1, periodX)
	y0 := twrnMod(iy, periodY)
	y1 := twrnMod(iy+1, periodY)

	v00 := twrnHash2F(x0, y0, seed)
	v10 := twrnHash2F(x1, y0, seed)
	v01 := twrnHash2F(x0, y1, seed)
	v11 := twrnHash2F(x1, y1, seed)

	a := twrnLerp(v00, v10, ux)
	b := twrnLerp(v01, v11, ux)
	return twrnLerp(a, b, uy)
}

// twrnWorley evaluates periodic 2D cellular distance in [0, 1].
func twrnWorley(u, v float64, periodX, periodY int, seed int64) float64 {
	x := u * float64(periodX)
	y := v * float64(periodY)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))

	minDist2 := 9.0
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := ix + dx
			cy := iy + dy
			hx := twrnMod(cx, periodX)
			hy := twrnMod(cy, periodY)
			jx := twrnHash2F(hx, hy, seed)
			jy := twrnHash2F(hx, hy, seed^0x517cc1b7)
			ddx := x - (float64(cx) + jx)
			ddy := y - (float64(cy) + jy)
			d2 := ddx*ddx + ddy*ddy
			if d2 < minDist2 {
				minDist2 = d2
			}
		}
	}
	return twrnClamp01(math.Sqrt(minDist2))
}

func twrnSeamMAE(img *image.NRGBA) (horiz, vert float64) {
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

func twrnHash2F(x, y int, seed int64) float64 {
	h := uint64(0x6a09e667f3bcc909) ^
		uint64(seed)*0x9e3779b97f4a7c15 ^
		uint64(int64(x))*0xbf58476d1ce4e5b9 ^
		uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func twrnParseHexRGB(s string) ([3]float64, error) {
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

func twrnAngleDiff(a, b float64) float64 {
	d := math.Mod(a-b+math.Pi, 2.0*math.Pi)
	if d < 0 {
		d += 2.0 * math.Pi
	}
	return math.Abs(d - math.Pi)
}

func twrnSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := twrnClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func twrnMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func twrnClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func twrnLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func twrnLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func twrnScaleRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{
		twrnClamp01(c[0] * s),
		twrnClamp01(c[1] * s),
		twrnClamp01(c[2] * s),
	}
}

func twrnQuantizeU8(v float64) uint8 {
	v = twrnClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func twrnRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
