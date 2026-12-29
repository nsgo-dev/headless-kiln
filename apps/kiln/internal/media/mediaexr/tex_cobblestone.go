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

// TexCobblestonePattern names a built-in procedural stone paving pattern.
type TexCobblestonePattern string

const (
	TexCobblestoneCobble     TexCobblestonePattern = "cobble"
	TexCobblestoneFlagstone  TexCobblestonePattern = "flagstone"
	TexCobblestoneFan        TexCobblestonePattern = "fan"
	TexCobblestoneAshlar     TexCobblestonePattern = "ashlar"
	TexCobblestoneRiverstone TexCobblestonePattern = "riverstone"
)

// TexCobblestoneMode names the primary output channel for the cobblestone PBR synthesizer.
type TexCobblestoneMode string

const (
	TexCobblestoneAlbedo    TexCobblestoneMode = "albedo"
	TexCobblestoneHeight    TexCobblestoneMode = "height"
	TexCobblestoneRoughness TexCobblestoneMode = "roughness"
	TexCobblestoneMask      TexCobblestoneMode = "mask"
)

const (
	DefaultTexCobblestoneWidth       = 512
	DefaultTexCobblestoneHeight      = 512
	MinTexCobblestoneDim             = 1
	MaxTexCobblestoneDim             = 4096
	DefaultTexCobblestonePattern     = TexCobblestoneCobble
	DefaultTexCobblestoneMode        = TexCobblestoneAlbedo
	DefaultTexCobblestoneScale       = 8
	MinTexCobblestoneScale           = 1
	MaxTexCobblestoneScale           = 64
	DefaultTexCobblestoneJitter      = 0.75
	MinTexCobblestoneJitter          = 0.0
	MaxTexCobblestoneJitter          = 1.0
	DefaultTexCobblestoneGap         = 0.08
	MinTexCobblestoneGap             = 0.0
	MaxTexCobblestoneGap             = 0.3
	DefaultTexCobblestoneRoundness   = 0.5
	MinTexCobblestoneRoundness       = 0.0
	MaxTexCobblestoneRoundness       = 1.0
	DefaultTexCobblestoneMoss        = 0.0
	MinTexCobblestoneMoss            = 0.0
	MaxTexCobblestoneMoss            = 1.0
	DefaultTexCobblestoneColor1      = "#8e8a82"
	DefaultTexCobblestoneColor2      = "#5b5852"
	DefaultTexCobblestoneMortarColor = "#3b3730"
	DefaultTexCobblestoneSeed        = int64(1)
)

// ListTexCobblestonePatterns returns all supported cobblestone paving patterns in canonical order.
func ListTexCobblestonePatterns() []string {
	return []string{
		string(TexCobblestoneCobble),
		string(TexCobblestoneFlagstone),
		string(TexCobblestoneFan),
		string(TexCobblestoneAshlar),
		string(TexCobblestoneRiverstone),
	}
}

// ParseTexCobblestonePattern validates and normalizes a cobblestone paving pattern name.
func ParseTexCobblestonePattern(raw string) (TexCobblestonePattern, error) {
	p := TexCobblestonePattern(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexCobblestoneCobble, TexCobblestoneFlagstone, TexCobblestoneFan, TexCobblestoneAshlar, TexCobblestoneRiverstone:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex cobblestone pattern %q (want %s)", raw, strings.Join(ListTexCobblestonePatterns(), ", "))
	}
}

// ListTexCobblestoneModes returns all supported output channel modes in canonical order.
func ListTexCobblestoneModes() []string {
	return []string{
		string(TexCobblestoneAlbedo),
		string(TexCobblestoneHeight),
		string(TexCobblestoneRoughness),
		string(TexCobblestoneMask),
	}
}

// ParseTexCobblestoneMode validates and normalizes an output channel mode name.
func ParseTexCobblestoneMode(raw string) (TexCobblestoneMode, error) {
	m := TexCobblestoneMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexCobblestoneAlbedo, TexCobblestoneHeight, TexCobblestoneRoughness, TexCobblestoneMask:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex cobblestone mode %q (want %s)", raw, strings.Join(ListTexCobblestoneModes(), ", "))
	}
}

// TexCobblestoneOptions configures GenerateTexCobblestone, GenerateTexCobblestoneMaps, and GenerateTexCobblestoneFile.
type TexCobblestoneOptions struct {
	Width        int
	Height       int
	Pattern      TexCobblestonePattern
	Mode         TexCobblestoneMode
	Scale        int
	Jitter       float64
	Gap          float64
	Roundness    float64
	Moss         float64
	Color1       string
	Color2       string
	MortarColor  string
	Seed         int64
	OutHeight    string
	OutRoughness string
	OutMask      string
}

// DefaultTexCobblestoneOptions returns TexCobblestoneOptions populated with defaults.
func DefaultTexCobblestoneOptions() TexCobblestoneOptions {
	return TexCobblestoneOptions{
		Width:       DefaultTexCobblestoneWidth,
		Height:      DefaultTexCobblestoneHeight,
		Pattern:     DefaultTexCobblestonePattern,
		Mode:        DefaultTexCobblestoneMode,
		Scale:       DefaultTexCobblestoneScale,
		Jitter:      DefaultTexCobblestoneJitter,
		Gap:         DefaultTexCobblestoneGap,
		Roundness:   DefaultTexCobblestoneRoundness,
		Moss:        DefaultTexCobblestoneMoss,
		Color1:      DefaultTexCobblestoneColor1,
		Color2:      DefaultTexCobblestoneColor2,
		MortarColor: DefaultTexCobblestoneMortarColor,
		Seed:        DefaultTexCobblestoneSeed,
	}
}

// TexCobblestoneMaps holds all four PBR maps synthesized in a single pass.
type TexCobblestoneMaps struct {
	Albedo    *image.NRGBA
	Height    *image.NRGBA
	Roughness *image.NRGBA
	Mask      *image.NRGBA
}

// TexCobblestoneReport summarizes a generated procedural cobblestone paving texture set.
type TexCobblestoneReport struct {
	Output        string  `json:"output,omitempty"`
	OutHeight     string  `json:"outHeight,omitempty"`
	OutRoughness  string  `json:"outRoughness,omitempty"`
	OutMask       string  `json:"outMask,omitempty"`
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	Pattern       string  `json:"pattern"`
	Mode          string  `json:"mode"`
	Scale         int     `json:"scale"`
	Jitter        float64 `json:"jitter"`
	Gap           float64 `json:"gap"`
	Roundness     float64 `json:"roundness"`
	Moss          float64 `json:"moss"`
	Seed          int64   `json:"seed"`
	StoneFraction float64 `json:"stoneFraction"`
	MossFraction  float64 `json:"mossFraction"`
	MeanLuminance float64 `json:"meanLuminance"`
	HorizSeamMAE  float64 `json:"horizSeamMAE"`
	VertSeamMAE   float64 `json:"vertSeamMAE"`
	SeamMAE       float64 `json:"seamMAE"`
}

type tcblsRGB [3]float64

type tcblsAshlarRow struct {
	y0     float64
	y1     float64
	offset float64
	edges  []float64 // cumulative normalized X boundaries in [0, 1]
}

type tcblsParams struct {
	width       int
	height      int
	pattern     TexCobblestonePattern
	mode        TexCobblestoneMode
	scale       int
	jitter      float64
	gap         float64
	roundness   float64
	moss        float64
	color1      tcblsRGB
	color2      tcblsRGB
	mortarColor tcblsRGB
	seed        int64
	ashlarRows  []tcblsAshlarRow
}

type tcblsSample struct {
	albedo    tcblsRGB
	height    float64
	roughness float64
	mask      float64
	mossAmt   float64
}

type tcblsVoronoiHit struct {
	f1       float64
	f2       float64
	edgeDist float64 // exact perpendicular distance to closest Voronoi cell border
	dx       float64 // signed vector from cell site to sample point in cell space
	dy       float64
	cellX    int
	cellY    int
	cellHash float64
}

// GenerateTexCobblestone synthesizes a strictly 2D-periodic procedural cobblestone PBR texture
// for the primary channel specified by opts.Mode.
func GenerateTexCobblestone(opts TexCobblestoneOptions) (*image.NRGBA, TexCobblestoneReport, error) {
	p, err := tcblsResolve(opts)
	if err != nil {
		return nil, TexCobblestoneReport{}, err
	}
	wantA := p.mode == TexCobblestoneAlbedo
	wantH := p.mode == TexCobblestoneHeight
	wantR := p.mode == TexCobblestoneRoughness
	wantM := p.mode == TexCobblestoneMask

	maps, report := tcblsRender(p, wantA, wantH, wantR, wantM)
	return tcblsPickMode(maps, p.mode), report, nil
}

// GenerateTexCobblestoneMaps synthesizes all four PBR channels (albedo, height, roughness, mask)
// in a single strictly 2D-periodic pass.
func GenerateTexCobblestoneMaps(opts TexCobblestoneOptions) (TexCobblestoneMaps, TexCobblestoneReport, error) {
	p, err := tcblsResolve(opts)
	if err != nil {
		return TexCobblestoneMaps{}, TexCobblestoneReport{}, err
	}
	maps, report := tcblsRender(p, true, true, true, true)
	return maps, report, nil
}

// GenerateTexCobblestoneFile synthesizes a cobblestone texture and writes the primary -o PNG
// plus any requested companion maps (OutHeight, OutRoughness, OutMask) in a single pass.
func GenerateTexCobblestoneFile(outPath string, opts TexCobblestoneOptions) (TexCobblestoneReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexCobblestoneReport{}, fmt.Errorf("media: output path is required")
	}
	p, err := tcblsResolve(opts)
	if err != nil {
		return TexCobblestoneReport{}, err
	}

	outH := strings.TrimSpace(opts.OutHeight)
	outR := strings.TrimSpace(opts.OutRoughness)
	outM := strings.TrimSpace(opts.OutMask)

	wantA := p.mode == TexCobblestoneAlbedo
	wantH := p.mode == TexCobblestoneHeight || outH != ""
	wantR := p.mode == TexCobblestoneRoughness || outR != ""
	wantM := p.mode == TexCobblestoneMask || outM != ""

	maps, report := tcblsRender(p, wantA, wantH, wantR, wantM)

	if err := tcblsWritePNG(outPath, tcblsPickMode(maps, p.mode)); err != nil {
		return TexCobblestoneReport{}, err
	}
	report.Output = outPath

	if outH != "" {
		if err := tcblsWritePNG(outH, maps.Height); err != nil {
			return TexCobblestoneReport{}, err
		}
		report.OutHeight = outH
	}
	if outR != "" {
		if err := tcblsWritePNG(outR, maps.Roughness); err != nil {
			return TexCobblestoneReport{}, err
		}
		report.OutRoughness = outR
	}
	if outM != "" {
		if err := tcblsWritePNG(outM, maps.Mask); err != nil {
			return TexCobblestoneReport{}, err
		}
		report.OutMask = outM
	}
	return report, nil
}

func tcblsPickMode(maps TexCobblestoneMaps, mode TexCobblestoneMode) *image.NRGBA {
	switch mode {
	case TexCobblestoneHeight:
		return maps.Height
	case TexCobblestoneRoughness:
		return maps.Roughness
	case TexCobblestoneMask:
		return maps.Mask
	default:
		return maps.Albedo
	}
}

func tcblsWritePNG(outPath string, img *image.NRGBA) error {
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return WritePNG(outPath, img)
}

func tcblsResolve(opts TexCobblestoneOptions) (tcblsParams, error) {
	pattern := opts.Pattern
	if strings.TrimSpace(string(pattern)) == "" {
		pattern = DefaultTexCobblestonePattern
	}
	pattern, err := ParseTexCobblestonePattern(string(pattern))
	if err != nil {
		return tcblsParams{}, fmt.Errorf("media: %w", err)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexCobblestoneMode
	}
	mode, err = ParseTexCobblestoneMode(string(mode))
	if err != nil {
		return tcblsParams{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w < MinTexCobblestoneDim || w > MaxTexCobblestoneDim {
		return tcblsParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexCobblestoneDim, MaxTexCobblestoneDim, w)
	}
	h := opts.Height
	if h < MinTexCobblestoneDim || h > MaxTexCobblestoneDim {
		return tcblsParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexCobblestoneDim, MaxTexCobblestoneDim, h)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexCobblestoneScale
	}
	if scale < MinTexCobblestoneScale || scale > MaxTexCobblestoneScale {
		return tcblsParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexCobblestoneScale, MaxTexCobblestoneScale, scale)
	}

	if err := tcblsCheckFloat("jitter", opts.Jitter, MinTexCobblestoneJitter, MaxTexCobblestoneJitter); err != nil {
		return tcblsParams{}, err
	}
	if err := tcblsCheckFloat("gap", opts.Gap, MinTexCobblestoneGap, MaxTexCobblestoneGap); err != nil {
		return tcblsParams{}, err
	}
	if err := tcblsCheckFloat("roundness", opts.Roundness, MinTexCobblestoneRoundness, MaxTexCobblestoneRoundness); err != nil {
		return tcblsParams{}, err
	}
	if err := tcblsCheckFloat("moss", opts.Moss, MinTexCobblestoneMoss, MaxTexCobblestoneMoss); err != nil {
		return tcblsParams{}, err
	}

	c1Str := opts.Color1
	if strings.TrimSpace(c1Str) == "" {
		c1Str = DefaultTexCobblestoneColor1
	}
	c1, err := tcblsParseHexColor(c1Str)
	if err != nil {
		return tcblsParams{}, diag.Usagef("-color1: %v", err)
	}

	c2Str := opts.Color2
	if strings.TrimSpace(c2Str) == "" {
		c2Str = DefaultTexCobblestoneColor2
	}
	c2, err := tcblsParseHexColor(c2Str)
	if err != nil {
		return tcblsParams{}, diag.Usagef("-color2: %v", err)
	}

	mcStr := opts.MortarColor
	if strings.TrimSpace(mcStr) == "" {
		mcStr = DefaultTexCobblestoneMortarColor
	}
	mc, err := tcblsParseHexColor(mcStr)
	if err != nil {
		return tcblsParams{}, diag.Usagef("-mortar-color: %v", err)
	}

	p := tcblsParams{
		width:       w,
		height:      h,
		pattern:     pattern,
		mode:        mode,
		scale:       scale,
		jitter:      opts.Jitter,
		gap:         opts.Gap,
		roundness:   opts.Roundness,
		moss:        opts.Moss,
		color1:      c1,
		color2:      c2,
		mortarColor: mc,
		seed:        opts.Seed,
	}
	if pattern == TexCobblestoneAshlar {
		p.ashlarRows = tcblsBuildAshlarCourses(scale, opts.Jitter, opts.Seed)
	}
	return p, nil
}

func tcblsRender(p tcblsParams, wantA, wantH, wantR, wantM bool) (TexCobblestoneMaps, TexCobblestoneReport) {
	rect := image.Rect(0, 0, p.width, p.height)
	var maps TexCobblestoneMaps
	if wantA {
		maps.Albedo = image.NewNRGBA(rect)
	}
	if wantH {
		maps.Height = image.NewNRGBA(rect)
	}
	if wantR {
		maps.Roughness = image.NewNRGBA(rect)
	}
	if wantM {
		maps.Mask = image.NewNRGBA(rect)
	}

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	var stoneSum, mossSum, lumaSum float64
	for y := 0; y < p.height; y++ {
		v := float64(y) * invH
		rowOff := y * p.width * 4
		for x := 0; x < p.width; x++ {
			u := float64(x) * invW
			s := tcblsEval(p, u, v)
			o := rowOff + x*4

			if wantA {
				maps.Albedo.Pix[o+0] = tcblsQuantizeU8(s.albedo[0])
				maps.Albedo.Pix[o+1] = tcblsQuantizeU8(s.albedo[1])
				maps.Albedo.Pix[o+2] = tcblsQuantizeU8(s.albedo[2])
				maps.Albedo.Pix[o+3] = 255
			}
			if wantH {
				hv := tcblsQuantizeU8(s.height)
				maps.Height.Pix[o+0] = hv
				maps.Height.Pix[o+1] = hv
				maps.Height.Pix[o+2] = hv
				maps.Height.Pix[o+3] = 255
			}
			if wantR {
				rv := tcblsQuantizeU8(s.roughness)
				maps.Roughness.Pix[o+0] = rv
				maps.Roughness.Pix[o+1] = rv
				maps.Roughness.Pix[o+2] = rv
				maps.Roughness.Pix[o+3] = 255
			}
			if wantM {
				mv := tcblsQuantizeU8(s.mask)
				maps.Mask.Pix[o+0] = mv
				maps.Mask.Pix[o+1] = mv
				maps.Mask.Pix[o+2] = mv
				maps.Mask.Pix[o+3] = 255
			}

			stoneSum += s.mask
			mossSum += s.mossAmt

			var pr, pg, pb float64
			switch p.mode {
			case TexCobblestoneHeight:
				pr, pg, pb = s.height, s.height, s.height
			case TexCobblestoneRoughness:
				pr, pg, pb = s.roughness, s.roughness, s.roughness
			case TexCobblestoneMask:
				pr, pg, pb = s.mask, s.mask, s.mask
			default:
				pr, pg, pb = s.albedo[0], s.albedo[1], s.albedo[2]
			}
			lumaSum += 0.2126*tcblsClamp01(pr) + 0.7152*tcblsClamp01(pg) + 0.0722*tcblsClamp01(pb)
		}
	}

	primary := tcblsPickMode(maps, p.mode)
	hSeam, vSeam := tcblsSeamMAE(primary)
	totalPx := float64(p.width * p.height)

	report := TexCobblestoneReport{
		Width:         p.width,
		Height:        p.height,
		Pattern:       string(p.pattern),
		Mode:          string(p.mode),
		Scale:         p.scale,
		Jitter:        p.jitter,
		Gap:           p.gap,
		Roundness:     p.roundness,
		Moss:          p.moss,
		Seed:          p.seed,
		StoneFraction: stoneSum / totalPx,
		MossFraction:  mossSum / totalPx,
		MeanLuminance: lumaSum / totalPx,
		HorizSeamMAE:  hSeam,
		VertSeamMAE:   vSeam,
		SeamMAE:       0.5 * (hSeam + vSeam),
	}
	return maps, report
}

func tcblsEval(p tcblsParams, u, v float64) tcblsSample {
	u = tcblsWrap01(u)
	v = tcblsWrap01(v)

	switch p.pattern {
	case TexCobblestoneFlagstone:
		return tcblsEvalFlagstone(p, u, v)
	case TexCobblestoneFan:
		return tcblsEvalFan(p, u, v)
	case TexCobblestoneAshlar:
		return tcblsEvalAshlar(p, u, v)
	case TexCobblestoneRiverstone:
		return tcblsEvalRiverstone(p, u, v)
	default:
		return tcblsEvalCobble(p, u, v)
	}
}

// tcblsEvalCobble synthesizes classic irregular Voronoi cobblestones with domed caps
// and recessed dirt/mortar joints.
func tcblsEvalCobble(p tcblsParams, u, v float64) tcblsSample {
	n := p.scale
	// Low-amplitude periodic warp gives stones organic hand-laid curvature.
	warpAmp := (0.014 + 0.020*p.jitter) / float64(n)
	wu := tcblsWrap01(u + (tcblsFBMPeriodic(u, v, n, 3, p.seed+101)-0.5)*warpAmp)
	wv := tcblsWrap01(v + (tcblsFBMPeriodic(u, v, n, 3, p.seed+211)-0.5)*warpAmp)

	hit := tcblsVoronoiPeriodic(wu, wv, n, p.jitter, p.seed+17)

	// Per-stone attributes.
	hColor := tcblsHash01(hit.cellX, hit.cellY, p.seed+311)
	hHeight := tcblsHash01(hit.cellX, hit.cellY, p.seed+419)
	hTiltX := (tcblsHash01(hit.cellX, hit.cellY, p.seed+523) - 0.5) * 0.22
	hTiltY := (tcblsHash01(hit.cellX, hit.cellY, p.seed+631) - 0.5) * 0.22
	hRough := tcblsHash01(hit.cellX, hit.cellY, p.seed+739)

	// Joint and bevel distances in Voronoi cell space.
	joint := p.gap * 0.65
	bevel := 0.03 + 0.24*p.roundness
	stoneMask := tcblsSmoothstep(joint, joint+0.025, hit.edgeDist)

	// Rounded dome profile from joint edge up to the crown.
	edgeT := tcblsClamp01((hit.edgeDist - joint) / math.Max(bevel, 1e-4))
	dome := math.Pow(tcblsSmoothstep(0, 1, edgeT), tcblsLerp(0.35, 0.78, p.roundness))
	radialDome := tcblsClamp01(1.0 - hit.f1*hit.f1*0.28*p.roundness)
	crown := dome * (0.82 + 0.18*radialDome)

	// Per-stone height jitter + subtle planar tilt.
	stoneBase := 0.72 + 0.20*(hHeight-0.5) + hTiltX*hit.dx + hTiltY*hit.dy
	micro := tcblsFBMPeriodic(u, v, n*4, 3, p.seed+853)
	speckle := tcblsFBMPeriodic(u, v, n*8, 2, p.seed+967)
	mortarGrain := tcblsFBMPeriodic(u, v, n*6, 3, p.seed+1087)

	mortarH := 0.06 + 0.10*mortarGrain
	stoneH := tcblsClamp01(stoneBase*crown + (micro-0.5)*0.07 + (speckle-0.5)*0.03)
	height := tcblsLerp(mortarH, stoneH, stoneMask)

	// Stone color variation + micro weathering.
	stoneCol := tcblsLerpRGB(p.color1, p.color2, hColor)
	stoneCol = tcblsScaleRGB(stoneCol, 0.88+0.18*micro+0.08*(speckle-0.5))
	// Subtle darkening near crevices (ambient occlusion).
	ao := 0.78 + 0.22*tcblsSmoothstep(joint, joint+bevel*1.2, hit.edgeDist)
	stoneCol = tcblsScaleRGB(stoneCol, ao)

	mortarCol := tcblsScaleRGB(p.mortarColor, 0.84+0.32*mortarGrain)
	albedo := tcblsLerpRGB(mortarCol, stoneCol, stoneMask)

	stoneRough := tcblsClamp01(0.42 + 0.18*hRough + 0.14*(1.0-micro) - 0.10*crown)
	mortarRough := tcblsClamp01(0.84 + 0.14*mortarGrain)
	roughness := tcblsLerp(mortarRough, stoneRough, stoneMask)

	return tcblsApplyMoss(p, u, v, albedo, height, roughness, stoneMask, hit.edgeDist, joint)
}

// tcblsEvalFlagstone synthesizes larger angular polygonal flagstones with flatter worn tops
// and subtle internal surface cracks.
func tcblsEvalFlagstone(p tcblsParams, u, v float64) tcblsSample {
	// Flagstones are larger slabs than standard cobbles.
	n := (p.scale*3 + 3) / 4
	if n < 2 {
		n = 2
	}
	warpAmp := (0.006 + 0.010*p.jitter) / float64(n)
	wu := tcblsWrap01(u + (tcblsFBMPeriodic(u, v, n, 2, p.seed+131)-0.5)*warpAmp)
	wv := tcblsWrap01(v + (tcblsFBMPeriodic(u, v, n, 2, p.seed+239)-0.5)*warpAmp)

	hit := tcblsVoronoiPeriodic(wu, wv, n, p.jitter, p.seed+31)

	hColor := tcblsHash01(hit.cellX, hit.cellY, p.seed+347)
	hHeight := tcblsHash01(hit.cellX, hit.cellY, p.seed+457)
	hTiltX := (tcblsHash01(hit.cellX, hit.cellY, p.seed+563) - 0.5) * 0.10
	hTiltY := (tcblsHash01(hit.cellX, hit.cellY, p.seed+673) - 0.5) * 0.10
	hCrackProb := tcblsHash01(hit.cellX, hit.cellY, p.seed+787)

	joint := p.gap * 0.55
	bevel := 0.02 + 0.10*p.roundness
	stoneMask := tcblsSmoothstep(joint, joint+0.018, hit.edgeDist)

	// Flatter worn plateau with crisp chamfered edges.
	edgeT := tcblsClamp01((hit.edgeDist - joint) / math.Max(bevel, 1e-4))
	plateau := math.Pow(tcblsSmoothstep(0, 1, edgeT), tcblsLerp(0.25, 0.55, p.roundness))

	// Subtle secondary surface cracks on ~55% of flagstones.
	crack := 0.0
	if hCrackProb > 0.45 && stoneMask > 0.2 {
		cHit := tcblsVoronoiPeriodic(u, v, n*2, 0.85, p.seed+911)
		cMask := 1.0 - tcblsSmoothstep(0.008, 0.032, cHit.edgeDist)
		cFade := tcblsSmoothstep(joint+0.04, joint+0.12, hit.edgeDist)
		crack = cMask * cFade * 0.65
	}

	micro := tcblsFBMPeriodic(u, v, n*4, 4, p.seed+1019)
	vein := tcblsFBMPeriodic(u, v, n*2, 3, p.seed+1129)
	mortarGrain := tcblsFBMPeriodic(u, v, n*6, 3, p.seed+1237)

	stoneBase := 0.80 + 0.14*(hHeight-0.5) + hTiltX*hit.dx + hTiltY*hit.dy
	stoneH := tcblsClamp01(stoneBase*plateau + (micro-0.5)*0.05 - crack*0.24)
	mortarH := 0.08 + 0.10*mortarGrain
	height := tcblsLerp(mortarH, stoneH, stoneMask)

	stoneCol := tcblsLerpRGB(p.color1, p.color2, hColor)
	stoneCol = tcblsScaleRGB(stoneCol, 0.86+0.16*micro+0.10*(vein-0.5))
	stoneCol = tcblsScaleRGB(stoneCol, 1.0-crack*0.38)
	ao := 0.82 + 0.18*tcblsSmoothstep(joint, joint+bevel*1.5, hit.edgeDist)
	stoneCol = tcblsScaleRGB(stoneCol, ao)

	mortarCol := tcblsScaleRGB(p.mortarColor, 0.85+0.30*mortarGrain)
	albedo := tcblsLerpRGB(mortarCol, stoneCol, stoneMask)

	stoneRough := tcblsClamp01(0.46 + 0.18*(1.0-micro) + crack*0.28)
	mortarRough := tcblsClamp01(0.86 + 0.12*mortarGrain)
	roughness := tcblsLerp(mortarRough, stoneRough, stoneMask)

	return tcblsApplyMoss(p, u, v, albedo, height, roughness, stoneMask, hit.edgeDist, joint)
}

// tcblsEvalFan synthesizes strictly 2D-periodic European arched peacock-fan cobblestone paving.
func tcblsEvalFan(p tcblsParams, u, v float64) tcblsSample {
	// Number of fan arches across X; Y has 2*fc staggered rows (always even for strict periodicity).
	fc := (p.scale + 1) / 3
	if fc < 1 {
		fc = 1
	}
	fcF := float64(fc)
	rowsY := 2 * fc
	rowsYF := float64(rowsY)

	const archRadius = 0.74 // in fan-unit coordinates; covers 100% of the staggered lattice since hypot(0.5,0.5)=0.7071 < 0.74
	rings := 5
	if p.scale >= 12 {
		rings = 6
	}

	// Offset UV by a small irrational-like fraction of one fan cell so the tile
	// border does not sit directly on fan origin singularities.
	u = tcblsWrap01(u + 0.19/fcF)
	v = tcblsWrap01(v + 0.27/rowsYF)

	// Find the winning fan origin covering (u, v) with smallest non-negative ly (overlapping scale rule).
	baseRow := int(math.Floor(v * rowsYF))
	bestFound := false
	bestLY := 1e9
	bestAbsLX := 1e9
	bestLX := 0.0
	bestR := 0.0
	bestFanI := 0
	bestFanJ := 0

	// Track distance to the closest overlapping upper fan's outer arch so seam joints are crisp.
	upperArchClearance := 1e9

	for dr := 1; dr >= -2; dr-- {
		rj := tcblsMod(baseRow+dr, rowsY)
		cy := float64(rj) / rowsYF
		dyUV := tcblsWrap01(v - cy)
		ly := dyUV * fcF
		if ly > archRadius+0.05 {
			continue
		}
		stagger := 0.5 * float64(rj&1)
		baseCol := int(math.Floor(u*fcF - stagger + 0.5))
		for dc := -1; dc <= 1; dc++ {
			ci := tcblsMod(baseCol+dc, fc)
			cx := tcblsWrap01((float64(ci) + stagger) / fcF)
			dxUV := tcblsWrapSigned(u - cx)
			lx := dxUV * fcF
			r := math.Hypot(lx, ly)
			if r <= archRadius {
				if !bestFound || ly < bestLY-1e-9 || (math.Abs(ly-bestLY) <= 1e-9 && math.Abs(lx) < bestAbsLX) {
					bestFound = true
					bestLY = ly
					bestAbsLX = math.Abs(lx)
					bestLX = lx
					bestR = r
					bestFanI = ci
					bestFanJ = rj
				}
			} else if ly < bestLY {
				// This upper/closer fan does not cover (u,v); record how close its outer arch is.
				if d := r - archRadius; d < upperArchClearance {
					upperArchClearance = d
				}
			}
		}
	}

	// Compute polar coordinates inside the winning fan.
	theta := math.Atan2(bestLY, bestLX) // [0, pi]
	ringStep := archRadius / float64(rings)
	ringIdx := int(math.Floor(bestR / ringStep))
	if ringIdx < 0 {
		ringIdx = 0
	}
	if ringIdx >= rings {
		ringIdx = rings - 1
	}

	rInner := float64(ringIdx) * ringStep
	rOuter := float64(ringIdx+1) * ringStep
	rMid := 0.5 * (rInner + rOuter)

	// Number of cobbles along this semicircular ring proportional to arc length.
	nStones := int(math.Round(math.Pi * rMid / (ringStep * 0.92)))
	if nStones < 3 {
		nStones = 3
	}
	dTheta := math.Pi / float64(nStones)
	ringStagger := 0.5 * float64(ringIdx&1) * dTheta
	// Slight per-stone angular jitter controlled by p.jitter.
	thetaShifted := theta + ringStagger
	stoneIdx := int(math.Floor(thetaShifted / dTheta))
	stoneFrac := (thetaShifted / dTheta) - float64(stoneIdx)

	// Per-stone deterministic ID combining fan origin, ring, and angular index.
	idX := bestFanI*31 + ringIdx*7 + stoneIdx
	idY := bestFanJ*37 + ringIdx*13
	hColor := tcblsHash01(idX, idY, p.seed+317)
	hHeight := tcblsHash01(idX, idY, p.seed+431)
	hRough := tcblsHash01(idX, idY, p.seed+541)
	hJitter := (tcblsHash01(idX, idY, p.seed+647) - 0.5) * 0.16 * p.jitter

	// Distance to radial and angular joints in normalized stone-ring units.
	radialDist := math.Min(bestR-rInner, rOuter-bestR) / ringStep
	arcDist := math.Min(stoneFrac, 1.0-stoneFrac) * (dTheta * math.Max(bestR, ringStep*0.35)) / ringStep
	archRimDist := (archRadius - bestR) / ringStep
	sideSeamDist := (0.5 - math.Abs(bestLX)) / ringStep
	upperDist := upperArchClearance / ringStep

	edgeDist := math.Min(radialDist, arcDist)
	edgeDist = math.Min(edgeDist, archRimDist)
	edgeDist = math.Min(edgeDist, sideSeamDist)
	edgeDist = math.Min(edgeDist, upperDist)
	edgeDist = math.Max(0, edgeDist+hJitter*0.18)

	joint := p.gap * 0.72
	bevel := 0.04 + 0.24*p.roundness
	stoneMask := tcblsSmoothstep(joint, joint+0.032, edgeDist)

	edgeT := tcblsClamp01((edgeDist - joint) / math.Max(bevel, 1e-4))
	dome := math.Pow(tcblsSmoothstep(0, 1, edgeT), tcblsLerp(0.35, 0.75, p.roundness))

	micro := tcblsFBMPeriodic(u, v, p.scale*4, 3, p.seed+863)
	mortarGrain := tcblsFBMPeriodic(u, v, p.scale*6, 3, p.seed+977)

	stoneBase := 0.74 + 0.18*(hHeight-0.5)
	stoneH := tcblsClamp01(stoneBase*dome + (micro-0.5)*0.06)
	mortarH := 0.06 + 0.10*mortarGrain
	height := tcblsLerp(mortarH, stoneH, stoneMask)

	stoneCol := tcblsLerpRGB(p.color1, p.color2, hColor)
	stoneCol = tcblsScaleRGB(stoneCol, 0.87+0.20*micro)
	ao := 0.78 + 0.22*tcblsSmoothstep(joint, joint+bevel*1.2, edgeDist)
	stoneCol = tcblsScaleRGB(stoneCol, ao)

	mortarCol := tcblsScaleRGB(p.mortarColor, 0.84+0.32*mortarGrain)
	albedo := tcblsLerpRGB(mortarCol, stoneCol, stoneMask)

	stoneRough := tcblsClamp01(0.40 + 0.18*hRough + 0.14*(1.0-micro) - 0.08*dome)
	mortarRough := tcblsClamp01(0.84 + 0.14*mortarGrain)
	roughness := tcblsLerp(mortarRough, stoneRough, stoneMask)

	return tcblsApplyMoss(p, u, v, albedo, height, roughness, stoneMask, edgeDist, joint)
}

// tcblsBuildAshlarCourses builds strictly periodic staggered rectangular dungeon courses.
func tcblsBuildAshlarCourses(scale int, jitter float64, seed int64) []tcblsAshlarRow {
	rows := scale
	if rows < 2 {
		rows = 2
	}
	// Varied course heights summing to 1.0 for strict Y periodicity.
	rawH := make([]float64, rows)
	sumH := 0.0
	for r := 0; r < rows; r++ {
		h := 1.0 + (tcblsHash01(r, 0, seed+1901)-0.5)*0.55*jitter
		rawH[r] = h
		sumH += h
	}

	out := make([]tcblsAshlarRow, rows)
	y := 0.0
	for r := 0; r < rows; r++ {
		yNext := y + rawH[r]/sumH
		if r == rows-1 {
			yNext = 1.0
		}
		// Fewer wider slabs per row than rows so ashlar blocks read as rectangular slabs.
		cols := (scale + 1) / 2
		if cols < 2 {
			cols = 2
		}
		rawW := make([]float64, cols)
		sumW := 0.0
		for c := 0; c < cols; c++ {
			w := 1.0 + (tcblsHash01(c, r, seed+2017)-0.5)*0.70*jitter
			rawW[c] = w
			sumW += w
		}
		edges := make([]float64, cols+1)
		edges[0] = 0
		acc := 0.0
		for c := 0; c < cols; c++ {
			acc += rawW[c] / sumW
			if c == cols-1 {
				acc = 1.0
			}
			edges[c+1] = acc
		}
		// Running-bond stagger per row.
		offset := math.Mod(float64(r)*0.5+(tcblsHash01(r, 17, seed+2131)-0.5)*0.25*jitter, 1.0)
		if offset < 0 {
			offset += 1.0
		}
		out[r] = tcblsAshlarRow{
			y0:     y,
			y1:     yNext,
			offset: offset,
			edges:  edges,
		}
		y = yNext
	}
	return out
}

// tcblsEvalAshlar synthesizes medieval dungeon rectangular stone slabs in varied staggered courses.
func tcblsEvalAshlar(p tcblsParams, u, v float64) tcblsSample {
	// Subtle periodic edge wobble so hand-hewn dungeon slabs are not razor-straight.
	wobbleAmp := (0.004 + 0.008*p.jitter) / float64(p.scale)
	// Offset V by half a course so the tile border passes through stone interiors
	// rather than splitting directly along a horizontal mortar seam.
	vShift := 0.5 / float64(len(p.ashlarRows))
	wu := tcblsWrap01(u + (tcblsFBMPeriodic(u, v, p.scale*2, 2, p.seed+2243)-0.5)*wobbleAmp)
	wv := tcblsWrap01(v + vShift + (tcblsFBMPeriodic(u, v, p.scale*2, 2, p.seed+2357)-0.5)*wobbleAmp)

	// Locate course row.
	rowIdx := len(p.ashlarRows) - 1
	for i, row := range p.ashlarRows {
		if wv >= row.y0 && wv < row.y1 {
			rowIdx = i
			break
		}
	}
	row := p.ashlarRows[rowIdx]
	rowH := row.y1 - row.y0
	localY := (wv - row.y0) / math.Max(rowH, 1e-6)

	// Locate stone column inside the staggered course.
	su := tcblsWrap01(wu + row.offset)
	colIdx := len(row.edges) - 2
	for c := 0; c < len(row.edges)-1; c++ {
		if su >= row.edges[c] && su < row.edges[c+1] {
			colIdx = c
			break
		}
	}
	colW := row.edges[colIdx+1] - row.edges[colIdx]
	localX := (su - row.edges[colIdx]) / math.Max(colW, 1e-6)

	// Convert edge distances into uniform isotropic units (relative to average course height).
	avgH := 1.0 / float64(len(p.ashlarRows))
	distY := math.Min(localY, 1.0-localY) * (rowH / avgH)
	distX := math.Min(localX, 1.0-localX) * (colW / avgH)
	edgeDist := math.Min(distX, distY)

	hColor := tcblsHash01(colIdx, rowIdx, p.seed+2473)
	hHeight := tcblsHash01(colIdx, rowIdx, p.seed+2591)
	hTiltX := (tcblsHash01(colIdx, rowIdx, p.seed+2699) - 0.5) * 0.12
	hTiltY := (tcblsHash01(colIdx, rowIdx, p.seed+2803) - 0.5) * 0.12
	hRough := tcblsHash01(colIdx, rowIdx, p.seed+2909)

	joint := p.gap * 0.55
	bevel := 0.03 + 0.16*p.roundness
	stoneMask := tcblsSmoothstep(joint, joint+0.022, edgeDist)

	edgeT := tcblsClamp01((edgeDist - joint) / math.Max(bevel, 1e-4))
	crown := math.Pow(tcblsSmoothstep(0, 1, edgeT), tcblsLerp(0.28, 0.60, p.roundness))

	micro := tcblsFBMPeriodic(u, v, p.scale*4, 4, p.seed+3019)
	pitting := tcblsFBMPeriodic(u, v, p.scale*8, 2, p.seed+3137)
	mortarGrain := tcblsFBMPeriodic(u, v, p.scale*6, 3, p.seed+3253)

	stoneBase := 0.78 + 0.16*(hHeight-0.5) + hTiltX*(localX-0.5) + hTiltY*(localY-0.5)
	pitDip := 0.0
	if pitting < 0.28 {
		pitDip = (0.28 - pitting) * 0.25
	}
	stoneH := tcblsClamp01(stoneBase*crown + (micro-0.5)*0.06 - pitDip)
	mortarH := 0.05 + 0.09*mortarGrain
	height := tcblsLerp(mortarH, stoneH, stoneMask)

	stoneCol := tcblsLerpRGB(p.color1, p.color2, hColor)
	stoneCol = tcblsScaleRGB(stoneCol, 0.86+0.18*micro-pitDip*0.45)
	ao := 0.80 + 0.20*tcblsSmoothstep(joint, joint+bevel*1.3, edgeDist)
	stoneCol = tcblsScaleRGB(stoneCol, ao)

	mortarCol := tcblsScaleRGB(p.mortarColor, 0.84+0.32*mortarGrain)
	albedo := tcblsLerpRGB(mortarCol, stoneCol, stoneMask)

	stoneRough := tcblsClamp01(0.50 + 0.16*hRough + 0.16*(1.0-micro) + pitDip*0.5)
	mortarRough := tcblsClamp01(0.86 + 0.12*mortarGrain)
	roughness := tcblsLerp(mortarRough, stoneRough, stoneMask)

	return tcblsApplyMoss(p, u, v, albedo, height, roughness, stoneMask, edgeDist, joint)
}

// tcblsEvalRiverstone synthesizes smooth rounded river pebbles embedded in deep recessed sand/moss mortar.
func tcblsEvalRiverstone(p tcblsParams, u, v float64) tcblsSample {
	n := p.scale
	warpAmp := (0.012 + 0.018*p.jitter) / float64(n)
	wu := tcblsWrap01(u + (tcblsFBMPeriodic(u, v, n, 2, p.seed+3407)-0.5)*warpAmp)
	wv := tcblsWrap01(v + (tcblsFBMPeriodic(u, v, n, 2, p.seed+3517)-0.5)*warpAmp)

	hit := tcblsVoronoiPeriodic(wu, wv, n, p.jitter, p.seed+43)

	hColor := tcblsHash01(hit.cellX, hit.cellY, p.seed+3623)
	hHeight := tcblsHash01(hit.cellX, hit.cellY, p.seed+3733)
	hAngle := tcblsHash01(hit.cellX, hit.cellY, p.seed+3847) * math.Pi
	hAspect := 0.78 + 0.44*tcblsHash01(hit.cellX, hit.cellY, p.seed+3943)
	hRough := tcblsHash01(hit.cellX, hit.cellY, p.seed+4051)

	// Inscribed smooth ellipsoid inside each Voronoi cell for plump rounded river pebbles.
	ca, sa := math.Cos(hAngle), math.Sin(hAngle)
	rx := hit.dx*ca + hit.dy*sa
	ry := -hit.dx*sa + hit.dy*ca
	ellipR := math.Hypot(rx*hAspect, ry/hAspect)

	// Combine Voronoi border clearance with elliptical pebble radius.
	pebbleMargin := p.gap*0.95 + 0.06
	pebbleRadius := 0.44 - p.gap*0.35
	if pebbleRadius < 0.16 {
		pebbleRadius = 0.16
	}
	radialClear := pebbleRadius - ellipR
	// Smooth minimum of Voronoi edge clearance and elliptical radius rounds corners into river stones.
	edgeClear := hit.edgeDist - pebbleMargin
	pebbleDist := tcblsSmoothMin(edgeClear, radialClear, 0.07+0.08*p.roundness)

	stoneMask := tcblsSmoothstep(0.0, 0.028, pebbleDist)

	// Plump semicircular dome profile for water-worn pebbles.
	normD := tcblsClamp01(pebbleDist / math.Max(pebbleRadius*0.75, 0.12))
	dome := math.Sqrt(tcblsClamp01(1.0 - (1.0-normD)*(1.0-normD)))
	dome = tcblsLerp(normD, dome, 0.55+0.45*p.roundness)

	micro := tcblsFBMPeriodic(u, v, n*4, 3, p.seed+4159)
	sandGrain := tcblsFBMPeriodic(u, v, n*10, 3, p.seed+4271)

	stoneBase := 0.78 + 0.18*(hHeight-0.5)
	stoneH := tcblsClamp01(stoneBase*dome + (micro-0.5)*0.025)
	mortarH := 0.04 + 0.08*sandGrain
	height := tcblsLerp(mortarH, stoneH, stoneMask)

	stoneCol := tcblsLerpRGB(p.color1, p.color2, hColor)
	// Water-worn pebbles have subtle banding and lighter crowns.
	stoneCol = tcblsScaleRGB(stoneCol, 0.86+0.12*micro+0.10*dome)
	ao := 0.74 + 0.26*tcblsSmoothstep(0.0, 0.14, pebbleDist)
	stoneCol = tcblsScaleRGB(stoneCol, ao)

	mortarCol := tcblsScaleRGB(p.mortarColor, 0.82+0.36*sandGrain)
	albedo := tcblsLerpRGB(mortarCol, stoneCol, stoneMask)

	// River pebbles are smoother/shinier on their worn crowns than the sandy mortar bed.
	stoneRough := tcblsClamp01(0.24 + 0.16*hRough + 0.10*(1.0-dome) + 0.06*(1.0-micro))
	mortarRough := tcblsClamp01(0.88 + 0.10*sandGrain)
	roughness := tcblsLerp(mortarRough, stoneRough, stoneMask)

	return tcblsApplyMoss(p, u, v, albedo, height, roughness, stoneMask, pebbleDist+pebbleMargin, pebbleMargin)
}

// tcblsApplyMoss blends organic green moss into mortar crevices and stone rims when p.moss > 0.
func tcblsApplyMoss(p tcblsParams, u, v float64, albedo tcblsRGB, height, roughness, stoneMask, edgeDist, joint float64) tcblsSample {
	mossAmt := 0.0
	if p.moss > 0 {
		// Crevice bias: strongest inside mortar and creeping slightly onto stone bevels.
		crevice := 1.0 - tcblsSmoothstep(joint*0.5, joint+0.12+0.14*p.moss, edgeDist)
		patch := tcblsFBMPeriodic(u, v, p.scale*2, 4, p.seed+5003)
		detail := tcblsFBMPeriodic(u, v, p.scale*6, 2, p.seed+5119)
		threshold := 0.68 - 0.58*p.moss
		growth := tcblsSmoothstep(threshold, threshold+0.26, patch*0.75+detail*0.25+crevice*0.42)
		mossAmt = tcblsClamp01(crevice * growth * (0.45 + 0.55*p.moss))

		if mossAmt > 0 {
			mossDark := tcblsRGB{0.14, 0.25, 0.09}
			mossLight := tcblsRGB{0.31, 0.44, 0.16}
			mossCol := tcblsLerpRGB(mossDark, mossLight, detail)
			albedo = tcblsLerpRGB(albedo, mossCol, mossAmt)
			height = tcblsClamp01(height + mossAmt*(0.06+0.06*detail))
			roughness = tcblsLerp(roughness, 0.88+0.08*(1.0-detail), mossAmt)
		}
	}

	return tcblsSample{
		albedo:    albedo,
		height:    tcblsClamp01(height),
		roughness: tcblsClamp01(roughness),
		mask:      tcblsClamp01(stoneMask),
		mossAmt:   mossAmt,
	}
}

// tcblsVoronoiPeriodic evaluates strictly 2D-periodic Voronoi F1, F2, and exact Blender-style
// perpendicular Distance-to-Edge on an N x N toroidal cell lattice.
func tcblsVoronoiPeriodic(u, v float64, n int, jitter float64, seed int64) tcblsVoronoiHit {
	nf := float64(n)
	px := u * nf
	py := v * nf
	ix := int(math.Floor(px))
	iy := int(math.Floor(py))

	minD2 := 1e18
	secD2 := 1e18
	var bestDX, bestDY float64
	var bestCX, bestCY int

	// Pass 1: find closest site (F1) and second closest distance (F2).
	for oy := -1; oy <= 1; oy++ {
		for ox := -1; ox <= 1; ox++ {
			cx := tcblsMod(ix+ox, n)
			cy := tcblsMod(iy+oy, n)
			jx := 0.5 + (tcblsHash01(cx, cy, seed+11)-0.5)*jitter
			jy := 0.5 + (tcblsHash01(cx, cy, seed+29)-0.5)*jitter
			sx := float64(ix+ox) + jx
			sy := float64(iy+oy) + jy
			dx := px - sx
			dy := py - sy
			d2 := dx*dx + dy*dy
			if d2 < minD2 {
				secD2 = minD2
				minD2 = d2
				bestDX = dx
				bestDY = dy
				bestCX = cx
				bestCY = cy
			} else if d2 < secD2 {
				secD2 = d2
			}
		}
	}

	// Pass 2: exact perpendicular distance to closest Voronoi cell bisector (Blender Distance to Edge).
	minEdge := 1e18
	// Best site position relative to sample point is (-bestDX, -bestDY).
	for oy := -2; oy <= 2; oy++ {
		for ox := -2; ox <= 2; ox++ {
			cx := tcblsMod(ix+ox, n)
			cy := tcblsMod(iy+oy, n)
			jx := 0.5 + (tcblsHash01(cx, cy, seed+11)-0.5)*jitter
			jy := 0.5 + (tcblsHash01(cx, cy, seed+29)-0.5)*jitter
			sx := float64(ix+ox) + jx
			sy := float64(iy+oy) + jy
			// Vector from sample point to candidate site.
			vx := sx - px
			vy := sy - py
			// Vector from best site to candidate site.
			bx := vx + bestDX
			by := vy + bestDY
			bLen := math.Hypot(bx, by)
			if bLen < 1e-7 {
				continue
			}
			// Midpoint vector from sample point to midpoint of best and candidate sites.
			mx := 0.5 * (-bestDX + vx)
			my := 0.5 * (-bestDY + vy)
			d := (mx*bx + my*by) / bLen
			if d < minEdge {
				minEdge = d
			}
		}
	}
	if minEdge < 0 {
		minEdge = 0
	}

	return tcblsVoronoiHit{
		f1:       math.Sqrt(minD2),
		f2:       math.Sqrt(secD2),
		edgeDist: minEdge,
		dx:       bestDX,
		dy:       bestDY,
		cellX:    bestCX,
		cellY:    bestCY,
		cellHash: tcblsHash01(bestCX, bestCY, seed+47),
	}
}

// tcblsFBMPeriodic evaluates strictly 2D-periodic fractional Brownian motion in [0, 1].
func tcblsFBMPeriodic(u, v float64, basePeriod, octaves int, seed int64) float64 {
	if basePeriod < 1 {
		basePeriod = 1
	}
	sum := 0.0
	amp := 0.5
	norm := 0.0
	period := basePeriod
	for i := 0; i < octaves; i++ {
		sum += amp * tcblsValueNoisePeriodic(u, v, period, seed+int64(i)*197)
		norm += amp
		amp *= 0.5
		period *= 2
	}
	if norm <= 0 {
		return 0.5
	}
	return sum / norm
}

func tcblsValueNoisePeriodic(u, v float64, period int, seed int64) float64 {
	pf := float64(period)
	x := u * pf
	y := v * pf
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)
	// Quintic Hermite smoothstep for C2 continuity across cell boundaries.
	sx := fx * fx * fx * (fx*(fx*6-15) + 10)
	sy := fy * fy * fy * (fy*(fy*6-15) + 10)

	ix0 := tcblsMod(x0, period)
	iy0 := tcblsMod(y0, period)
	ix1 := tcblsMod(x0+1, period)
	iy1 := tcblsMod(y0+1, period)

	v00 := tcblsHash01(ix0, iy0, seed)
	v10 := tcblsHash01(ix1, iy0, seed)
	v01 := tcblsHash01(ix0, iy1, seed)
	v11 := tcblsHash01(ix1, iy1, seed)

	a := tcblsLerp(v00, v10, sx)
	b := tcblsLerp(v01, v11, sx)
	return tcblsLerp(a, b, sy)
}

func tcblsHash01(x, y int, seed int64) float64 {
	h := uint64(0x9e3779b97f4a7c15) ^ uint64(seed)*0xbf58476d1ce4e5b9 ^ uint64(int64(x))*0x94d049bb133111eb ^ uint64(int64(y))*0x243f6a8885a308d3
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tcblsParseHexColor(s string) (tcblsRGB, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return tcblsRGB{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tcblsRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tcblsRGB{
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}, nil
}

func tcblsSeamMAE(img *image.NRGBA) (float64, float64) {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}
	var hSum float64
	for y := 0; y < h; y++ {
		lOff := y * img.Stride
		rOff := lOff + (w-1)*4
		for c := 0; c < 3; c++ {
			hSum += math.Abs(float64(img.Pix[lOff+c]) - float64(img.Pix[rOff+c]))
		}
	}
	hMAE := hSum / (float64(h) * 3.0 * 255.0)

	var vSum float64
	botRow := (h - 1) * img.Stride
	for x := 0; x < w; x++ {
		tOff := x * 4
		bOff := botRow + x*4
		for c := 0; c < 3; c++ {
			vSum += math.Abs(float64(img.Pix[tOff+c]) - float64(img.Pix[bOff+c]))
		}
	}
	vMAE := vSum / (float64(w) * 3.0 * 255.0)
	return hMAE, vMAE
}

func tcblsCheckFloat(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tcblsSmoothMin(a, b, k float64) float64 {
	if k <= 0 {
		return math.Min(a, b)
	}
	h := tcblsClamp01(0.5 + 0.5*(b-a)/k)
	return tcblsLerp(b, a, h) - k*h*(1.0-h)
}

func tcblsMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tcblsWrap01(v float64) float64 {
	v = v - math.Floor(v)
	if v < 0 {
		v += 1.0
	}
	return v
}

func tcblsWrapSigned(v float64) float64 {
	v = v - math.Floor(v+0.5)
	return v
}

func tcblsClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tcblsLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcblsLerpRGB(a, b tcblsRGB, t float64) tcblsRGB {
	return tcblsRGB{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tcblsScaleRGB(c tcblsRGB, s float64) tcblsRGB {
	return tcblsRGB{c[0] * s, c[1] * s, c[2] * s}
}

func tcblsSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tcblsClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tcblsQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tcblsClamp01(v) * 255.0))
}
