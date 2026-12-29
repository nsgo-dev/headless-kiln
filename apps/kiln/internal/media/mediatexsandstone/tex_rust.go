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

// TexRustMode names a procedural corrosion, rust, peeling paint, or patina synthesis mode.
type TexRustMode string

const (
	TexRustIronRust     TexRustMode = "iron-rust"
	TexRustPeelingPaint TexRustMode = "peeling-paint"
	TexRustVerdigris    TexRustMode = "verdigris"
	TexRustRainStreaks  TexRustMode = "rain-streaks"
)

const (
	DefaultTexRustMode     = TexRustIronRust
	DefaultTexRustWidth    = 512
	DefaultTexRustHeight   = 512
	MinTexRustDim          = 16
	MaxTexRustDim          = 4096
	DefaultTexRustCoverage = 0.55
	MinTexRustCoverage     = 0.05
	MaxTexRustCoverage     = 0.95
	DefaultTexRustScale    = 6
	MinTexRustScale        = 1
	MaxTexRustScale        = 32
	DefaultTexRustDrips    = 0.35
	MinTexRustDrips        = 0.0
	MaxTexRustDrips        = 1.0
	DefaultTexRustSeed     = int64(1)
)

const trstTwoPi = 2.0 * math.Pi

// ListTexRustModes returns all supported texrust mode names in canonical order.
func ListTexRustModes() []string {
	return []string{
		string(TexRustIronRust),
		string(TexRustPeelingPaint),
		string(TexRustVerdigris),
		string(TexRustRainStreaks),
	}
}

// ParseTexRustMode validates and normalizes a texrust mode name.
func ParseTexRustMode(raw string) (TexRustMode, error) {
	m := TexRustMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexRustIronRust, TexRustPeelingPaint, TexRustVerdigris, TexRustRainStreaks:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex rust mode %q (want %s)", raw, strings.Join(ListTexRustModes(), ", "))
	}
}

// TexRustOptions configures GenerateTexRust and GenerateTexRustFile.
// Zero-value fields use defaults; set DripsSet to explicitly pass Drips=0.
type TexRustOptions struct {
	Width     int
	Height    int
	Mode      TexRustMode
	Coverage  float64
	Scale     int
	Drips     float64
	DripsSet  bool
	BaseColor string
	RustColor string
	MaskOnly  bool
	Seed      int64
}

// DefaultTexRustOptions returns TexRustOptions populated with defaults.
func DefaultTexRustOptions() TexRustOptions {
	return TexRustOptions{
		Width:    DefaultTexRustWidth,
		Height:   DefaultTexRustHeight,
		Mode:     DefaultTexRustMode,
		Coverage: DefaultTexRustCoverage,
		Scale:    DefaultTexRustScale,
		Drips:    DefaultTexRustDrips,
		DripsSet: true,
		Seed:     DefaultTexRustSeed,
	}
}

// TexRustReport summarizes a generated seamless tileable corrosion or rust PBR texture.
type TexRustReport struct {
	Output             string  `json:"output,omitempty"`
	Width              int     `json:"width"`
	Height             int     `json:"height"`
	Mode               string  `json:"mode"`
	Coverage           float64 `json:"coverage"`
	ActualRustFraction float64 `json:"actualRustFraction"`
	MaskOnly           bool    `json:"maskOnly"`
	SeamlessEdgeDiff   float64 `json:"seamlessEdgeDiff"`
}

type trstParams struct {
	width     int
	height    int
	mode      TexRustMode
	coverage  float64
	scale     int
	drips     float64
	baseColor [3]float64
	rustColor [3]float64
	maskOnly  bool
	seed      int64
}

type trstVoronoiSample struct {
	f1     float64
	f2     float64
	edge   float64
	cellID float64
}

// GenerateTexRust synthesizes a strictly 2D-periodic seamless tileable rust, peeling paint, verdigris, or rain-streak texture.
func GenerateTexRust(opts TexRustOptions) (*image.NRGBA, TexRustReport, error) {
	p, err := trstResolve(opts)
	if err != nil {
		return nil, TexRustReport{}, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	rustSum := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW

			var rgb [3]float64
			var corrosion float64

			switch p.mode {
			case TexRustPeelingPaint:
				rgb, corrosion = trstEvalPeelingPaint(u, v, p)
			case TexRustVerdigris:
				rgb, corrosion = trstEvalVerdigris(u, v, p)
			case TexRustRainStreaks:
				rgb, corrosion = trstEvalRainStreaks(u, v, p)
			default: // TexRustIronRust
				rgb, corrosion = trstEvalIronRust(u, v, p)
			}

			corrosion = trstClamp01(corrosion)
			rustSum += corrosion

			o := rowOff + x*4
			if p.maskOnly {
				g := trstQuantizeU8(corrosion)
				img.Pix[o+0] = g
				img.Pix[o+1] = g
				img.Pix[o+2] = g
				img.Pix[o+3] = 255
			} else {
				img.Pix[o+0] = trstQuantizeU8(rgb[0])
				img.Pix[o+1] = trstQuantizeU8(rgb[1])
				img.Pix[o+2] = trstQuantizeU8(rgb[2])
				img.Pix[o+3] = 255
			}
		}
	}

	hDiff, vDiff := trstSeamMAE(img)
	report := TexRustReport{
		Width:              p.width,
		Height:             p.height,
		Mode:               string(p.mode),
		Coverage:           trstRound6(p.coverage),
		ActualRustFraction: trstRound6(rustSum / float64(p.width*p.height)),
		MaskOnly:           p.maskOnly,
		SeamlessEdgeDiff:   trstRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexRustFile generates a seamless rust/corrosion texture and writes it atomically as PNG.
func GenerateTexRustFile(outPath string, opts TexRustOptions) (TexRustReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexRustReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexRust(opts)
	if err != nil {
		return TexRustReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexRustReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexRustReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func trstDefaultPalette(mode TexRustMode) (baseHex, rustHex string) {
	switch mode {
	case TexRustPeelingPaint:
		return "#3C5E6B", "#A6451A"
	case TexRustVerdigris:
		return "#6E4932", "#46B59C"
	case TexRustRainStreaks:
		return "#5A616A", "#9B4A22"
	default: // TexRustIronRust
		return "#464D56", "#B34B1D"
	}
}

func trstResolve(opts TexRustOptions) (trstParams, error) {
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexRustMode
	}
	mode, err := ParseTexRustMode(string(mode))
	if err != nil {
		return trstParams{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexRustWidth
	}
	if w < MinTexRustDim || w > MaxTexRustDim {
		return trstParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexRustDim, MaxTexRustDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexRustHeight
	}
	if h < MinTexRustDim || h > MaxTexRustDim {
		return trstParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexRustDim, MaxTexRustDim, h)
	}

	coverage := opts.Coverage
	if coverage == 0 {
		coverage = DefaultTexRustCoverage
	}
	if math.IsNaN(coverage) || math.IsInf(coverage, 0) || coverage < MinTexRustCoverage || coverage > MaxTexRustCoverage {
		return trstParams{}, fmt.Errorf("media: coverage must be between %g and %g, got %v", MinTexRustCoverage, MaxTexRustCoverage, coverage)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexRustScale
	}
	if scale < MinTexRustScale || scale > MaxTexRustScale {
		return trstParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexRustScale, MaxTexRustScale, scale)
	}

	drips := opts.Drips
	if !opts.DripsSet && drips == 0 {
		drips = DefaultTexRustDrips
	}
	if math.IsNaN(drips) || math.IsInf(drips, 0) || drips < MinTexRustDrips || drips > MaxTexRustDrips {
		return trstParams{}, fmt.Errorf("media: drips must be between %g and %g, got %v", MinTexRustDrips, MaxTexRustDrips, drips)
	}

	defBase, defRust := trstDefaultPalette(mode)

	baseStr := strings.TrimSpace(opts.BaseColor)
	if baseStr == "" {
		baseStr = defBase
	}
	baseCol, err := trstParseHexRGB(baseStr)
	if err != nil {
		return trstParams{}, diag.Usagef("-base: %v", err)
	}

	rustStr := strings.TrimSpace(opts.RustColor)
	if rustStr == "" {
		rustStr = defRust
	}
	rustCol, err := trstParseHexRGB(rustStr)
	if err != nil {
		return trstParams{}, diag.Usagef("-rust: %v", err)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexRustSeed
	}

	return trstParams{
		width:     w,
		height:    h,
		mode:      mode,
		coverage:  coverage,
		scale:     scale,
		drips:     drips,
		baseColor: baseCol,
		rustColor: rustCol,
		maskOnly:  opts.MaskOnly,
		seed:      seed,
	}, nil
}

// trstEvalIronRust synthesizes multi-tone orange/ochre/dark-oxide iron rust blooming over bare gunmetal steel.
func trstEvalIronRust(u, v float64, p trstParams) ([3]float64, float64) {
	wu, wv := trstDomainWarp(u, v, p.scale, p.scale, 0.22, p.seed+101)
	raw := trstIronRustField(wu, wv, p.scale, p.seed)

	// Gravity-driven rust drip bleeding downward from upper rust patches.
	drip := trstDripBleed(u, v, p.scale, p.drips, p.seed+307, func(su, sv float64) float64 {
		return trstApplyCoverage(trstIronRustField(su, sv, p.scale, p.seed), p.coverage, 0.24)
	})

	baseCorrosion := trstApplyCoverage(raw, p.coverage, 0.22)
	corrosion := trstClamp01(max(baseCorrosion, drip*0.85))

	// Bare gunmetal steel with brushed micro-grain and subtle surface variation.
	grain := trstFBM(u, v, p.scale*2, p.scale*6, 3, p.seed+503)
	steelDark := trstScaleRGB(p.baseColor, 0.72)
	steelLight := trstScaleRGB(p.baseColor, 1.18)
	metalRGB := trstLerpRGB(steelDark, steelLight, trstSmoothstep(0.25, 0.78, grain))

	// Darken steel slightly along active corrosion borders (oxide halo).
	halo := trstSmoothstep(0.02, 0.28, corrosion) * (1.0 - trstSmoothstep(0.28, 0.65, corrosion))
	metalRGB = trstLerpRGB(metalRGB, trstScaleRGB(p.baseColor, 0.55), halo*0.55)

	// Multi-tone iron oxide: deep dark hematite core, mid burnt orange, bright ochre bloom.
	oxideDark := trstTintRGB(p.rustColor, [3]float64{0.34, 0.26, 0.22})
	oxideMid := p.rustColor
	oxideOchre := trstBlendHighlight(p.rustColor, [3]float64{0.92, 0.62, 0.24}, 0.42)

	toneNoise := trstFBM(wu+0.19, wv+0.41, p.scale*2, p.scale*2, 4, p.seed+617)
	pits := trstFBM(u+0.31, v+0.17, p.scale*4, p.scale*4, 3, p.seed+733)

	rustRGB := trstLerpRGB(oxideDark, oxideMid, trstSmoothstep(0.22, 0.62, toneNoise))
	rustRGB = trstLerpRGB(rustRGB, oxideOchre, trstSmoothstep(0.58, 0.88, toneNoise)*(0.55+0.45*pits))
	// Heaviest corroded cores darken into rough dark oxide crust.
	crust := trstSmoothstep(0.74, 0.98, corrosion) * trstSmoothstep(0.35, 0.75, 1.0-pits)
	rustRGB = trstLerpRGB(rustRGB, oxideDark, crust*0.65)

	outRGB := trstLerpRGB(metalRGB, rustRGB, trstSmoothstep(0.05, 0.92, corrosion))
	return outRGB, corrosion
}

func trstIronRustField(u, v float64, scale int, seed int64) float64 {
	macro := trstFBM(u, v, scale, scale, 5, seed+17)
	vor := trstVoronoi(u, v, scale*2, scale*2, seed+79)
	bloom := 1.0 - trstClamp01(vor.f1)
	pits := trstFBM(u+0.43, v+0.29, scale*3, scale*3, 3, seed+151)
	return trstClamp01(0.58*macro + 0.24*bloom + 0.18*pits)
}

// trstEvalPeelingPaint synthesizes flaking industrial paint where chipped Voronoi islands expose dark primer and raw rust.
func trstEvalPeelingPaint(u, v float64, p trstParams) ([3]float64, float64) {
	// Organic domain warp makes chipped flake boundaries irregular.
	wu, wv := trstDomainWarp(u, v, p.scale*2, p.scale*2, 0.18, p.seed+1009)
	vor := trstVoronoi(wu, wv, p.scale*2, p.scale*2, p.seed+1103)

	// Combine macro corrosion field with per-flake random propensity so whole islands flake off cleanly.
	macro := trstFBM(u, v, p.scale, p.scale, 4, p.seed+1201)
	flakeScore := trstClamp01(0.62*macro + 0.38*vor.cellID)
	threshold := 1.0 - p.coverage

	// Crisp chip transition with a narrow primer step around the flake perimeter.
	chipped := trstSmoothstep(threshold-0.06, threshold+0.06, flakeScore)
	// Flake edges peel first, creating jagged cracks along Voronoi boundaries.
	crackPeel := (1.0 - trstSmoothstep(0.02, 0.14, vor.edge)) * trstSmoothstep(threshold-0.18, threshold+0.08, flakeScore)
	baseChip := trstClamp01(max(chipped, crackPeel*0.85))

	// Vertical rust drips bleeding down over intact paint from chipped areas above.
	drip := trstDripBleed(u, v, p.scale, p.drips, p.seed+1307, func(su, sv float64) float64 {
		svMacro := trstFBM(su, sv, p.scale, p.scale, 3, p.seed+1201)
		return trstSmoothstep(threshold-0.08, threshold+0.12, svMacro)
	})

	corrosion := trstClamp01(max(baseChip, drip*0.72))

	// Intact painted hull with subtle weathering wear and chalking.
	wear := trstFBM(u+0.13, v+0.27, p.scale*3, p.scale*3, 3, p.seed+1409)
	paintRGB := trstLerpRGB(trstScaleRGB(p.baseColor, 0.86), trstScaleRGB(p.baseColor, 1.10), wear)

	// Slight bright lip along the intact paint edge right next to a flake chip.
	paintLip := trstSmoothstep(0.05, 0.22, baseChip) * (1.0 - trstSmoothstep(0.22, 0.45, baseChip))
	paintRGB = trstBlendHighlight(paintRGB, [3]float64{0.92, 0.92, 0.90}, paintLip*0.22)

	// Dark grey-brown industrial primer exposed just inside the chipped edge.
	primerRGB := [3]float64{0.18, 0.19, 0.21}
	primerBand := trstSmoothstep(0.18, 0.42, baseChip) * (1.0 - trstSmoothstep(0.52, 0.78, baseChip))

	// Raw pitted rust deep inside chipped islands.
	rustDetail := trstFBM(wu+0.51, wv+0.19, p.scale*3, p.scale*3, 4, p.seed+1511)
	rustDark := trstTintRGB(p.rustColor, [3]float64{0.38, 0.28, 0.22})
	rustBright := trstBlendHighlight(p.rustColor, [3]float64{0.94, 0.58, 0.22}, 0.35)
	rustRGB := trstLerpRGB(rustDark, rustBright, trstSmoothstep(0.22, 0.82, rustDetail))

	// Composite: intact paint -> primer band -> deep raw rust, plus drip staining over paint.
	outRGB := trstLerpRGB(paintRGB, primerRGB, trstClamp01(primerBand+trstSmoothstep(0.20, 0.50, baseChip)*0.65))
	outRGB = trstLerpRGB(outRGB, rustRGB, trstSmoothstep(0.45, 0.88, baseChip))
	if drip > 0.01 {
		stainRGB := trstLerpRGB(rustDark, p.rustColor, 0.55)
		outRGB = trstLerpRGB(outRGB, stainRGB, drip*(1.0-baseChip)*0.68)
	}
	return outRGB, corrosion
}

// trstEvalVerdigris synthesizes oxidized turquoise/mint copper-bronze patina pooling in crevices.
func trstEvalVerdigris(u, v float64, p trstParams) ([3]float64, float64) {
	wu, wv := trstDomainWarp(u, v, p.scale, p.scale, 0.24, p.seed+2003)

	// Crevice pooling from Voronoi borders + ridged folds + macro oxidation blooms.
	vor := trstVoronoi(wu, wv, p.scale, p.scale, p.seed+2111)
	crevice := 1.0 - trstSmoothstep(0.0, 0.34, vor.edge)
	ridged := trstRidgedFBM(wu+0.17, wv+0.31, p.scale, p.scale, 3, p.seed+2207)
	macro := trstFBM(wu, wv, p.scale, p.scale, 4, p.seed+2309)

	raw := trstClamp01(0.52*macro + 0.26*ridged + 0.22*crevice)
	basePatina := trstApplyCoverage(raw, p.coverage, 0.32)

	// Rainwater-carried copper-carbonate streaks running down from patina pools.
	drip := trstDripBleed(u, v, p.scale, p.drips, p.seed+2411, func(su, sv float64) float64 {
		m := trstFBM(su, sv, p.scale, p.scale, 4, p.seed+2309)
		return trstApplyCoverage(m, p.coverage, 0.28)
	})

	corrosion := trstClamp01(max(basePatina, drip*0.80))

	// Aged copper-bronze base with warm tarnished sheen.
	bronzeVar := trstFBM(u+0.23, v+0.11, p.scale*2, p.scale*2, 4, p.seed+2503)
	copperDark := trstScaleRGB(p.baseColor, 0.58)
	copperWarm := trstScaleRGB(p.baseColor, 1.24)
	metalRGB := trstLerpRGB(copperDark, copperWarm, trstSmoothstep(0.20, 0.80, bronzeVar))

	// Multi-tone verdigris patina: dark teal oxidation -> turquoise -> chalky pale mint crust.
	patinaDeep := trstTintRGB(p.rustColor, [3]float64{0.35, 0.52, 0.50})
	patinaMid := p.rustColor
	patinaChalk := trstBlendHighlight(p.rustColor, [3]float64{0.82, 0.96, 0.90}, 0.48)

	chalkNoise := trstFBM(wu+0.41, wv+0.67, p.scale*3, p.scale*3, 3, p.seed+2609)
	patinaRGB := trstLerpRGB(patinaDeep, patinaMid, trstSmoothstep(0.18, 0.62, corrosion))
	patinaRGB = trstLerpRGB(patinaRGB, patinaChalk, trstSmoothstep(0.55, 0.92, corrosion)*trstSmoothstep(0.30, 0.78, chalkNoise))

	outRGB := trstLerpRGB(metalRGB, patinaRGB, trstSmoothstep(0.06, 0.88, corrosion))
	return outRGB, corrosion
}

// trstEvalRainStreaks synthesizes gravity-driven vertical rust-drip and water-stain streaks down weathered metal.
func trstEvalRainStreaks(u, v float64, p trstParams) ([3]float64, float64) {
	// Anisotropic horizontal meander so vertical streaks wobble slightly like real runoff.
	meander := (trstFBM(u, v, p.scale, max(1, p.scale/2), 3, p.seed+3001) - 0.5) * (0.14 / float64(p.scale))
	mu := u + meander

	// Narrow vertical runoff channels (high horizontal frequency, low vertical frequency).
	px := p.scale * 4
	py := max(1, p.scale/2)
	channels := trstFBM(mu, v, px, py, 4, p.seed+3109)
	fineLines := trstRidgedFBM(mu+0.19, v+0.07, p.scale*6, max(1, p.scale/2), 3, p.seed+3203)

	// Upper rust/grime source field.
	source := trstFBM(u, v, p.scale, p.scale, 4, p.seed+3301)

	// Rain-streaks mode always emphasizes downward bleeding, further boosted by p.drips.
	effDrips := 0.45 + 0.55*p.drips
	drip := trstDripBleed(u, v, p.scale, effDrips, p.seed+3407, func(su, sv float64) float64 {
		s := trstFBM(su, sv, p.scale, p.scale, 3, p.seed+3301)
		return trstApplyCoverage(s, p.coverage, 0.25)
	})

	streakRaw := trstClamp01(0.36*source + 0.38*channels + 0.26*fineLines)
	baseStreak := trstApplyCoverage(streakRaw, p.coverage, 0.26)
	corrosion := trstClamp01(max(baseStreak*0.82, drip))

	// Weathered galvanized/industrial metal sheet base.
	sheetVar := trstFBM(u+0.31, v+0.53, p.scale*2, p.scale*2, 4, p.seed+3511)
	metalRGB := trstLerpRGB(trstScaleRGB(p.baseColor, 0.78), trstScaleRGB(p.baseColor, 1.15), sheetVar)

	// Water-stain dark grime tails transitioning into warm iron-oxide streak heads.
	grimeRGB := trstTintRGB(p.baseColor, [3]float64{0.46, 0.42, 0.38})
	oxideDark := trstTintRGB(p.rustColor, [3]float64{0.42, 0.30, 0.24})
	oxideWarm := trstBlendHighlight(p.rustColor, [3]float64{0.92, 0.56, 0.24}, 0.28)

	streakTone := trstSmoothstep(0.28, 0.82, source*0.6+fineLines*0.4)
	stainRGB := trstLerpRGB(grimeRGB, oxideDark, trstSmoothstep(0.15, 0.60, corrosion))
	stainRGB = trstLerpRGB(stainRGB, oxideWarm, streakTone*trstSmoothstep(0.42, 0.90, corrosion))

	outRGB := trstLerpRGB(metalRGB, stainRGB, trstSmoothstep(0.05, 0.90, corrosion))
	return outRGB, corrosion
}

// trstDripBleed samples a periodic source field upward along -v to simulate gravity-driven
// downward rust drips while remaining strictly 100% periodic across v=0 and v=1.
func trstDripBleed(u, v float64, scale int, drips float64, seed int64, sourceFn func(su, sv float64) float64) float64 {
	if drips <= 0 {
		return 0
	}
	px := scale * 4
	py := max(1, scale/2)
	meander := (trstFBM(u, v, scale, py, 2, seed+11) - 0.5) * (0.08 / float64(scale))
	channel := trstFBM(u+meander, v, px, py, 3, seed+37)
	channelMask := trstSmoothstep(0.32, 0.78, channel)
	if channelMask <= 0.001 {
		return 0
	}

	const steps = 6
	maxReach := (0.06 + 0.16*drips) * (6.0 / float64(max(scale, 3)))
	if maxReach > 0.35 {
		maxReach = 0.35
	}
	best := 0.0
	for k := 1; k <= steps; k++ {
		frac := float64(k) / float64(steps)
		sv := v - frac*maxReach
		src := sourceFn(u+meander*frac, sv)
		decay := math.Exp(-frac * (2.6 - 1.3*drips))
		val := src * decay * channelMask * drips
		if val > best {
			best = val
		}
	}
	return trstClamp01(best)
}

// trstDomainWarp shifts (u, v) by a strictly periodic fBm displacement vector.
func trstDomainWarp(u, v float64, px, py int, strength float64, seed int64) (float64, float64) {
	if strength == 0 {
		return u, v
	}
	ampX := strength / float64(px)
	ampY := strength / float64(py)
	wx := (trstFBM(u, v, px, py, 3, seed+31) - 0.5) * 2.0 * ampX
	wy := (trstFBM(u+0.37, v+0.19, px, py, 3, seed+97) - 0.5) * 2.0 * ampY
	return u + wx, v + wy
}

// trstApplyCoverage maps a [0, 1] noise field through coverage and edge softness into [0, 1].
func trstApplyCoverage(raw, coverage, softness float64) float64 {
	threshold := 1.0 - coverage
	halfSoft := softness * 0.5
	return trstSmoothstep(threshold-halfSoft, threshold+halfSoft, raw)
}

// trstFBM evaluates multi-octave strictly periodic 2D gradient noise normalized to [0, 1].
func trstFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	ampSum := 0.0
	fx := px
	fy := py
	for i := range octaves {
		n := trstPerlin(u, v, fx, fy, seed+int64(i)*104729)
		sum += n * amp
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return trstClamp01(sum / ampSum)
}

// trstRidgedFBM evaluates multi-octave periodic ridged noise (1 - |2n - 1|)^2 normalized to [0, 1].
func trstRidgedFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	ampSum := 0.0
	fx := px
	fy := py
	for i := range octaves {
		n := trstPerlin(u, v, fx, fy, seed+int64(i)*1299709)
		r := 1.0 - math.Abs(2.0*n-1.0)
		r = r * r
		sum += r * amp
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return trstClamp01(sum / ampSum)
}

// trstPerlin evaluates strictly periodic 2D gradient noise with integer periods (px, py), mapped to [0, 1].
func trstPerlin(u, v float64, px, py int, seed int64) float64 {
	fx := u * float64(px)
	fy := v * float64(py)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := trstMod(x0, px)
	iy0 := trstMod(y0, py)
	ix1 := trstMod(x0+1, px)
	iy1 := trstMod(y0+1, py)

	n00 := trstGradDot(ix0, iy0, tx, ty, seed)
	n10 := trstGradDot(ix1, iy0, tx-1.0, ty, seed)
	n01 := trstGradDot(ix0, iy1, tx, ty-1.0, seed)
	n11 := trstGradDot(ix1, iy1, tx-1.0, ty-1.0, seed)

	sx := trstFade(tx)
	sy := trstFade(ty)

	nx0 := trstLerp(n00, n10, sx)
	nx1 := trstLerp(n01, n11, sx)
	n := trstLerp(nx0, nx1, sy)

	return trstClamp01(0.5 + 0.5*n*1.35)
}

func trstGradDot(ix, iy int, dx, dy float64, seed int64) float64 {
	angle := trstHash2F(ix, iy, seed) * trstTwoPi
	return math.Cos(angle)*dx + math.Sin(angle)*dy
}

// trstVoronoi evaluates strictly periodic 2D Voronoi F1, F2, edge distance (F2-F1), and winning cell ID.
func trstVoronoi(u, v float64, px, py int, seed int64) trstVoronoiSample {
	fx := u * float64(px)
	fy := v * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	lx := fx - float64(ix)
	ly := fy - float64(iy)

	d1 := math.Inf(1)
	d2 := math.Inf(1)
	cellID := 0.0

	for dy := -1; dy <= 1; dy++ {
		cy := trstMod(iy+dy, py)
		for dx := -1; dx <= 1; dx++ {
			cx := trstMod(ix+dx, px)
			ox := 0.12 + 0.76*trstHash2F(cx, cy, seed+13)
			oy := 0.12 + 0.76*trstHash2F(cx, cy, seed+41)
			rx := float64(dx) + ox - lx
			ry := float64(dy) + oy - ly
			dist := math.Hypot(rx, ry)
			if dist < d1 {
				d2 = d1
				d1 = dist
				cellID = trstHash2F(cx, cy, seed+89)
			} else if dist < d2 {
				d2 = dist
			}
		}
	}
	return trstVoronoiSample{
		f1:     d1,
		f2:     d2,
		edge:   d2 - d1,
		cellID: cellID,
	}
}

// trstSeamMAE measures normalized RGB channel mean absolute error across horizontal (x=0 vs x=W-1)
// and vertical (y=0 vs y=H-1) tile wrap borders.
func trstSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}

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

// trstParseHexRGB parses #RRGGBB (or RRGGBB / #RGB) into normalized [0, 1] RGB channels.
func trstParseHexRGB(s string) ([3]float64, error) {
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

// trstHash2F returns a deterministic pseudo-random float64 in [0, 1) from (x, y, seed).
func trstHash2F(x, y int, seed int64) float64 {
	h := uint64(0x6a09e667f3bcc908) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func trstFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func trstSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := trstClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func trstMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func trstClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func trstLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func trstLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func trstScaleRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{
		trstClamp01(c[0] * s),
		trstClamp01(c[1] * s),
		trstClamp01(c[2] * s),
	}
}

func trstTintRGB(c, mul [3]float64) [3]float64 {
	return [3]float64{
		trstClamp01(c[0] * mul[0]),
		trstClamp01(c[1] * mul[1]),
		trstClamp01(c[2] * mul[2]),
	}
}

func trstBlendHighlight(c, hi [3]float64, t float64) [3]float64 {
	return [3]float64{
		trstClamp01(c[0] + (hi[0]-c[0])*t),
		trstClamp01(c[1] + (hi[1]-c[1])*t),
		trstClamp01(c[2] + (hi[2]-c[2])*t),
	}
}

func trstQuantizeU8(v float64) uint8 {
	return uint8(math.Round(trstClamp01(v) * 255.0))
}

func trstRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
