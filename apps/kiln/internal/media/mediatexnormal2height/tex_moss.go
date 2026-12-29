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

// TexMossStyle names a seamless procedural moss/lichen surface style.
type TexMossStyle string

const (
	TexMossStyleCushion TexMossStyle = "cushion"
	TexMossStyleLichen  TexMossStyle = "lichen"
	TexMossStyleClover  TexMossStyle = "clover"
	TexMossStyleSwamp   TexMossStyle = "swamp"
	TexMossStyleRuin    TexMossStyle = "ruin"
)

// TexMossMode names the primary output channel produced by texmoss.
type TexMossMode string

const (
	TexMossModeAlbedo    TexMossMode = "albedo"
	TexMossModeHeight    TexMossMode = "height"
	TexMossModeRoughness TexMossMode = "roughness"
	TexMossModeMask      TexMossMode = "mask"
)

const (
	DefaultTexMossWidth     = 512
	DefaultTexMossHeight    = 512
	MinTexMossDim           = 1
	MaxTexMossDim           = 4096
	DefaultTexMossStyle     = TexMossStyleCushion
	DefaultTexMossMode      = TexMossModeAlbedo
	DefaultTexMossScale     = 8.0
	MinTexMossScale         = 1.0
	MaxTexMossScale         = 64.0
	DefaultTexMossCoverage  = 0.75
	MinTexMossCoverage      = 0.0
	MaxTexMossCoverage      = 1.0
	DefaultTexMossColor1    = "#5a8a32"
	DefaultTexMossColor2    = "#294a1a"
	DefaultTexMossBaseColor = "#3d362d"
	DefaultTexMossSeed      = int64(1)
)

// ListTexMossStyles returns all supported moss styles in canonical order.
func ListTexMossStyles() []string {
	return []string{
		string(TexMossStyleCushion),
		string(TexMossStyleLichen),
		string(TexMossStyleClover),
		string(TexMossStyleSwamp),
		string(TexMossStyleRuin),
	}
}

// ParseTexMossStyle validates and normalizes a moss style name.
func ParseTexMossStyle(raw string) (TexMossStyle, error) {
	s := TexMossStyle(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case TexMossStyleCushion, TexMossStyleLichen, TexMossStyleClover, TexMossStyleSwamp, TexMossStyleRuin:
		return s, nil
	default:
		return "", fmt.Errorf("unknown gen tex moss style %q (want %s)", raw, strings.Join(ListTexMossStyles(), ", "))
	}
}

// ListTexMossModes returns all supported output modes in canonical order.
func ListTexMossModes() []string {
	return []string{
		string(TexMossModeAlbedo),
		string(TexMossModeHeight),
		string(TexMossModeRoughness),
		string(TexMossModeMask),
	}
}

// ParseTexMossMode validates and normalizes a moss output mode name.
func ParseTexMossMode(raw string) (TexMossMode, error) {
	m := TexMossMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexMossModeAlbedo, TexMossModeHeight, TexMossModeRoughness, TexMossModeMask:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex moss mode %q (want %s)", raw, strings.Join(ListTexMossModes(), ", "))
	}
}

// TexMossOptions configures GenerateTexMoss, GenerateTexMossMaps, and GenerateTexMossFile.
type TexMossOptions struct {
	Width        int
	Height       int
	Style        TexMossStyle
	Mode         TexMossMode
	Scale        float64
	Coverage     float64
	CoverageSet  bool
	MossColor1   string
	MossColor2   string
	BaseColor    string
	Seed         int64
	OutHeight    string
	OutRoughness string
	OutMask      string
}

// DefaultTexMossOptions returns TexMossOptions populated with defaults.
func DefaultTexMossOptions() TexMossOptions {
	return TexMossOptions{
		Width:       DefaultTexMossWidth,
		Height:      DefaultTexMossHeight,
		Style:       DefaultTexMossStyle,
		Mode:        DefaultTexMossMode,
		Scale:       DefaultTexMossScale,
		Coverage:    DefaultTexMossCoverage,
		CoverageSet: true,
		MossColor1:  DefaultTexMossColor1,
		MossColor2:  DefaultTexMossColor2,
		BaseColor:   DefaultTexMossBaseColor,
		Seed:        DefaultTexMossSeed,
	}
}

// TexMossMaps holds the primary mode image plus any requested auxiliary PBR maps.
type TexMossMaps struct {
	Primary   *image.NRGBA
	Height    *image.NRGBA
	Roughness *image.NRGBA
	Mask      *image.NRGBA
}

// TexMossReport summarizes a generated procedural moss texture set.
type TexMossReport struct {
	Output         string  `json:"output,omitempty"`
	OutHeight      string  `json:"outHeight,omitempty"`
	OutRoughness   string  `json:"outRoughness,omitempty"`
	OutMask        string  `json:"outMask,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Style          string  `json:"style"`
	Mode           string  `json:"mode"`
	Scale          float64 `json:"scale"`
	Coverage       float64 `json:"coverage"`
	Seed           int64   `json:"seed"`
	MossFraction   float64 `json:"mossFraction"`
	MeanLuminance  float64 `json:"meanLuminance"`
	ContrastStdDev float64 `json:"contrastStdDev"`
	HorizSeamMAE   float64 `json:"horizSeamMAE"`
	VertSeamMAE    float64 `json:"vertSeamMAE"`
}

type tmssParams struct {
	width         int
	height        int
	style         TexMossStyle
	mode          TexMossMode
	scale         float64
	baseFreq      int
	coverage      float64
	mossColor1    [3]float64
	mossColor2    [3]float64
	baseColor     [3]float64
	seed          int64
	wantHeight    bool
	wantRoughness bool
	wantMask      bool
}

type tmssSample struct {
	albedo    [3]float64
	height    float64
	roughness float64
	mask      float64
}

type tmssVoronoiResult struct {
	f1     float64
	f2     float64
	edge   float64
	cellID float64
	dx     float64
	dy     float64
}

// GenerateTexMoss synthesizes a single primary moss texture matching opts.Mode.
func GenerateTexMoss(opts TexMossOptions) (*image.NRGBA, TexMossReport, error) {
	maps, report, err := GenerateTexMossMaps(opts)
	if err != nil {
		return nil, TexMossReport{}, err
	}
	return maps.Primary, report, nil
}

// GenerateTexMossMaps synthesizes the primary mode image and any auxiliary maps
// requested via OutHeight, OutRoughness, or OutMask in a single deterministic pass.
func GenerateTexMossMaps(opts TexMossOptions) (TexMossMaps, TexMossReport, error) {
	p, err := tmssResolveParams(opts)
	if err != nil {
		return TexMossMaps{}, TexMossReport{}, err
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
	mossCount := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * primary.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := tmssEval(p, u, v)

			if s.mask >= 0.5 {
				mossCount += 1.0
			}

			var r8, g8, b8 uint8
			switch p.mode {
			case TexMossModeHeight:
				q := tmssQuantizeU8(s.height)
				r8, g8, b8 = q, q, q
			case TexMossModeRoughness:
				q := tmssQuantizeU8(s.roughness)
				r8, g8, b8 = q, q, q
			case TexMossModeMask:
				q := tmssQuantizeU8(s.mask)
				r8, g8, b8 = q, q, q
			default: // TexMossModeAlbedo
				r8 = tmssQuantizeU8(s.albedo[0])
				g8 = tmssQuantizeU8(s.albedo[1])
				b8 = tmssQuantizeU8(s.albedo[2])
			}

			o := rowOff + x*4
			primary.Pix[o+0] = r8
			primary.Pix[o+1] = g8
			primary.Pix[o+2] = b8
			primary.Pix[o+3] = 255

			if heightImg != nil {
				q := tmssQuantizeU8(s.height)
				heightImg.Pix[o+0] = q
				heightImg.Pix[o+1] = q
				heightImg.Pix[o+2] = q
				heightImg.Pix[o+3] = 255
			}
			if roughImg != nil {
				q := tmssQuantizeU8(s.roughness)
				roughImg.Pix[o+0] = q
				roughImg.Pix[o+1] = q
				roughImg.Pix[o+2] = q
				roughImg.Pix[o+3] = 255
			}
			if maskImg != nil {
				q := tmssQuantizeU8(s.mask)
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

	hSeam, vSeam := tmssSeamMAE(primary)

	report := TexMossReport{
		Width:          p.width,
		Height:         p.height,
		Style:          string(p.style),
		Mode:           string(p.mode),
		Scale:          tmssRound6(p.scale),
		Coverage:       tmssRound6(p.coverage),
		Seed:           p.seed,
		MossFraction:   tmssRound6(mossCount / totalPx),
		MeanLuminance:  tmssRound6(meanLuma),
		ContrastStdDev: tmssRound6(math.Sqrt(variance)),
		HorizSeamMAE:   tmssRound6(hSeam),
		VertSeamMAE:    tmssRound6(vSeam),
	}
	return TexMossMaps{
		Primary:   primary,
		Height:    heightImg,
		Roughness: roughImg,
		Mask:      maskImg,
	}, report, nil
}

// GenerateTexMossFile synthesizes moss texture(s) and writes PNG output(s).
func GenerateTexMossFile(outPath string, opts TexMossOptions) (TexMossReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexMossReport{}, fmt.Errorf("media: output path is required")
	}
	maps, report, err := GenerateTexMossMaps(opts)
	if err != nil {
		return TexMossReport{}, err
	}
	if err := tmssWritePNGFile(outPath, maps.Primary); err != nil {
		return TexMossReport{}, err
	}
	report.Output = outPath

	if p := strings.TrimSpace(opts.OutHeight); p != "" && maps.Height != nil {
		if err := tmssWritePNGFile(p, maps.Height); err != nil {
			return TexMossReport{}, err
		}
		report.OutHeight = p
	}
	if p := strings.TrimSpace(opts.OutRoughness); p != "" && maps.Roughness != nil {
		if err := tmssWritePNGFile(p, maps.Roughness); err != nil {
			return TexMossReport{}, err
		}
		report.OutRoughness = p
	}
	if p := strings.TrimSpace(opts.OutMask); p != "" && maps.Mask != nil {
		if err := tmssWritePNGFile(p, maps.Mask); err != nil {
			return TexMossReport{}, err
		}
		report.OutMask = p
	}

	return report, nil
}

func tmssWritePNGFile(outPath string, img *image.NRGBA) error {
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(outPath, img)
}

func tmssResolveParams(opts TexMossOptions) (tmssParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexMossWidth
	}
	if w < MinTexMossDim || w > MaxTexMossDim {
		return tmssParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexMossDim, MaxTexMossDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexMossHeight
	}
	if h < MinTexMossDim || h > MaxTexMossDim {
		return tmssParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexMossDim, MaxTexMossDim, h)
	}

	style := opts.Style
	if strings.TrimSpace(string(style)) == "" {
		style = DefaultTexMossStyle
	}
	style, err := ParseTexMossStyle(string(style))
	if err != nil {
		return tmssParams{}, fmt.Errorf("media: %w", err)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexMossMode
	}
	mode, err = ParseTexMossMode(string(mode))
	if err != nil {
		return tmssParams{}, fmt.Errorf("media: %w", err)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexMossScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < MinTexMossScale || scale > MaxTexMossScale {
		return tmssParams{}, fmt.Errorf("media: scale must be between %g and %g, got %v", MinTexMossScale, MaxTexMossScale, scale)
	}
	baseFreq := int(math.Round(scale))
	if baseFreq < 1 {
		baseFreq = 1
	}

	coverage := opts.Coverage
	if !opts.CoverageSet && coverage == 0 {
		coverage = DefaultTexMossCoverage
	}
	if math.IsNaN(coverage) || math.IsInf(coverage, 0) || coverage < MinTexMossCoverage || coverage > MaxTexMossCoverage {
		return tmssParams{}, fmt.Errorf("media: coverage must be between %g and %g, got %v", MinTexMossCoverage, MaxTexMossCoverage, coverage)
	}

	mc1Raw := opts.MossColor1
	if strings.TrimSpace(mc1Raw) == "" {
		mc1Raw = DefaultTexMossColor1
	}
	mc1, err := tmssParseHexRGB(mc1Raw)
	if err != nil {
		return tmssParams{}, diag.Usagef("-moss-color1: %v", err)
	}

	mc2Raw := opts.MossColor2
	if strings.TrimSpace(mc2Raw) == "" {
		mc2Raw = DefaultTexMossColor2
	}
	mc2, err := tmssParseHexRGB(mc2Raw)
	if err != nil {
		return tmssParams{}, diag.Usagef("-moss-color2: %v", err)
	}

	baseRaw := opts.BaseColor
	if strings.TrimSpace(baseRaw) == "" {
		baseRaw = DefaultTexMossBaseColor
	}
	baseCol, err := tmssParseHexRGB(baseRaw)
	if err != nil {
		return tmssParams{}, diag.Usagef("-base-color: %v", err)
	}

	return tmssParams{
		width:         w,
		height:        h,
		style:         style,
		mode:          mode,
		scale:         scale,
		baseFreq:      baseFreq,
		coverage:      coverage,
		mossColor1:    mc1,
		mossColor2:    mc2,
		baseColor:     baseCol,
		seed:          opts.Seed,
		wantHeight:    strings.TrimSpace(opts.OutHeight) != "",
		wantRoughness: strings.TrimSpace(opts.OutRoughness) != "",
		wantMask:      strings.TrimSpace(opts.OutMask) != "",
	}, nil
}

func tmssEval(p tmssParams, u, v float64) tmssSample {
	switch p.style {
	case TexMossStyleLichen:
		return tmssEvalLichen(p, u, v)
	case TexMossStyleClover:
		return tmssEvalClover(p, u, v)
	case TexMossStyleSwamp:
		return tmssEvalSwamp(p, u, v)
	case TexMossStyleRuin:
		return tmssEvalRuin(p, u, v)
	default:
		return tmssEvalCushion(p, u, v)
	}
}

// tmssCoverageMask maps a [0, 1] organic growth field and target coverage [0, 1]
// into a clean splatmask with crisp yet organic transitions.
func tmssCoverageMask(field, coverage, softness float64) float64 {
	if coverage <= 0 {
		return 0
	}
	if coverage >= 1 {
		return 1
	}
	// Bias threshold so coverage directly tracks expected mask area across [0, 1].
	thresh := 1.0 - coverage
	return tmssSmoothstep(thresh-softness, thresh+softness, field)
}

// tmssEvalCushion synthesizes velvety pillowed woodland cushion moss with
// clustered organic mounds, fine mossy fuzz micro-texture, and dark damp crevices.
func tmssEvalCushion(p tmssParams, u, v float64) tmssSample {
	f := p.baseFreq
	seed := p.seed

	// Domain warp for organic non-polygonal cushion silhouettes.
	warpFreq := tmssMaxInt(2, f/2)
	du := tmssFBMSigned(u, v, warpFreq, 3, 0.5, seed+101) * (0.34 / float64(f))
	dv := tmssFBMSigned(u, v, warpFreq, 3, 0.5, seed+211) * (0.34 / float64(f))
	wu, wv := u+du, v+dv

	// Primary cushion domes and secondary sub-mounds.
	vorBig := tmssVoronoi(wu, wv, f, 0.88, seed+307)
	vorSub := tmssVoronoi(wu, wv, f*2, 0.85, seed+409)

	domeBig := tmssClamp01(1.0 - math.Pow(vorBig.f1/0.74, 1.65))
	domeSub := tmssClamp01(1.0 - math.Pow(vorSub.f1/0.76, 1.5))
	crevice := tmssSmoothstep(0.015, 0.24, vorBig.edge)
	cushionDome := tmssClamp01(domeBig*0.72+domeSub*0.28) * (0.35 + 0.65*crevice)

	// Fine velvety micro-tuft fuzz.
	tuftVor := tmssVoronoi(u, v, f*5, 0.9, seed+521)
	tuft := tmssClamp01(1.0 - tuftVor.f1*1.35)
	fuzz := tmssFBM01(u, v, f*4, 3, 0.55, seed+613)
	velvet := tmssClamp01(tuft*0.55 + fuzz*0.45)

	// Macro woodland colony density field.
	macro := tmssFBM01(u, v, tmssMaxInt(2, f/2), 4, 0.52, seed+719)
	growthField := tmssClamp01(macro*0.58 + cushionDome*0.32 + fuzz*0.10)
	mask := tmssCoverageMask(growthField, p.coverage, 0.085)

	// Damp woodland soil substrate with dark humus grit.
	soilGrain := tmssFBM01(u, v, f*3, 4, 0.55, seed+823)
	soilPebble := tmssSmoothstep(0.68, 0.85, tmssFBM01(u, v, f*6, 2, 0.5, seed+919))
	soilCol := tmssScaleRGB(p.baseColor, 0.62+0.55*soilGrain)
	soilCol = tmssLerpRGB(soilCol, tmssScaleRGB(p.baseColor, 1.25), soilPebble*0.35)
	soilHeight := 0.08 + 0.14*soilGrain + 0.06*soilPebble
	soilRough := tmssClamp01(0.76 - 0.10*soilGrain + 0.08*soilPebble)

	// Velvety moss albedo: bright tips on cushion peaks, deep emerald in crevices.
	tipFactor := tmssClamp01(cushionDome*0.65 + velvet*0.35 + (vorBig.cellID-0.5)*0.22)
	mossCol := tmssLerpRGB(p.mossColor2, p.mossColor1, tipFactor)
	// Warm sunlit chartreuse tip sheen on top of domes.
	tipHighlight := tmssSmoothstep(0.62, 0.96, cushionDome*0.7+velvet*0.3)
	warmTip := [3]float64{
		tmssClamp01(p.mossColor1[0]*1.18 + 0.08),
		tmssClamp01(p.mossColor1[1]*1.14 + 0.06),
		tmssClamp01(p.mossColor1[2] * 0.82),
	}
	mossCol = tmssLerpRGB(mossCol, warmTip, tipHighlight*0.32)

	// Deep crevice ambient occlusion.
	ao := 0.42 + 0.58*tmssClamp01(crevice*0.68+cushionDome*0.32)
	mossCol = tmssScaleRGB(mossCol, ao)

	mossHeight := tmssClamp01(0.32 + 0.52*cushionDome + 0.14*velvet)
	mossRough := tmssClamp01(0.89 + 0.08*velvet - 0.04*(1.0-crevice))

	// Darken soil right along moss contact edge for contact AO.
	contactAO := 1.0 - 0.35*tmssSmoothstep(0.05, 0.45, mask)*(1.0-mask)
	albedo := tmssLerpRGB(tmssScaleRGB(soilCol, contactAO), mossCol, mask)
	height := tmssLerp(soilHeight, mossHeight, mask)
	roughness := tmssLerp(soilRough, mossRough, mask)

	return tmssSample{
		albedo:    albedo,
		height:    tmssClamp01(height),
		roughness: tmssClamp01(roughness),
		mask:      tmssClamp01(mask),
	}
}

// tmssEvalLichen synthesizes pale sage/yellow-green crusty rock lichen colonies
// with scalloped Voronoi ring margins over dark weathered stone.
func tmssEvalLichen(p tmssParams, u, v float64) tmssSample {
	f := p.baseFreq
	seed := p.seed

	// Weathered dark stone substrate.
	rockMacro := tmssFBM01(u, v, tmssMaxInt(2, f/2), 4, 0.55, seed+1103)
	rockCrack := tmssRidgedFBM(u, v, f, 3, seed+1201)
	rockSpeck := tmssFBM01(u, v, f*6, 3, 0.55, seed+1307)
	stoneBase := tmssLerpRGB(p.baseColor, [3]float64{0.26, 0.27, 0.29}, 0.35)
	stoneCol := tmssScaleRGB(stoneBase, 0.58+0.52*rockMacro)
	stoneCol = tmssScaleRGB(stoneCol, 0.72+0.28*(1.0-tmssSmoothstep(0.68, 0.92, rockCrack)))
	stoneCol = tmssScaleRGB(stoneCol, 0.88+0.24*rockSpeck)
	stoneHeight := tmssClamp01(0.16 + 0.20*rockMacro - 0.10*tmssSmoothstep(0.70, 0.95, rockCrack) + 0.04*rockSpeck)
	stoneRough := tmssClamp01(0.64 + 0.16*rockSpeck + 0.08*rockCrack)

	// Lichen rosette colonies with scalloped radial margins.
	warpFreq := tmssMaxInt(2, f/2)
	du := tmssFBMSigned(u, v, warpFreq, 3, 0.5, seed+1409) * (0.22 / float64(f))
	dv := tmssFBMSigned(u, v, warpFreq, 3, 0.5, seed+1511) * (0.22 / float64(f))
	vor := tmssVoronoi(u+du, v+dv, f, 0.82, seed+1601)

	angle := math.Atan2(vor.dy, vor.dx)
	lobeCount := 6.0 + math.Floor(vor.cellID*5.0)
	scallop := 0.08*math.Sin(angle*lobeCount+vor.cellID*6.28318530718) +
		0.04*math.Cos(angle*(lobeCount*2.0)-vor.cellID*3.14159265359)
	edgeNoise := tmssFBMSigned(u, v, f*3, 3, 0.55, seed+1709) * 0.11

	// Effective colony radius with scalloped edge.
	rNorm := vor.f1 + scallop + edgeNoise
	colonyPresence := tmssFBM01(u, v, tmssMaxInt(2, f/2), 3, 0.5, seed+1801)
	colonyField := tmssClamp01((1.0-rNorm*1.22)*0.72 + colonyPresence*0.28 + (vor.cellID-0.5)*0.12)
	mask := tmssCoverageMask(colonyField, p.coverage, 0.045)

	// Scalloped thallus rim and concentric crusty growth rings.
	rimBand := tmssSmoothstep(0.05, 0.45, mask) * (1.0 - tmssSmoothstep(0.65, 0.98, mask))
	rings := 0.5 + 0.5*math.Sin(rNorm*26.0+vor.cellID*6.28318530718)
	crustGrain := tmssFBM01(u, v, f*5, 3, 0.55, seed+1907)

	// Pale sage / chartreuse-yellow-green lichen palette anchored to moss colors.
	sageTint := [3]float64{
		tmssLerp(p.mossColor1[0], 0.72, 0.48),
		tmssLerp(p.mossColor1[1], 0.78, 0.48),
		tmssLerp(p.mossColor1[2], 0.56, 0.48),
	}
	rimTint := [3]float64{
		tmssClamp01(sageTint[0]*1.12 + 0.08),
		tmssClamp01(sageTint[1]*1.12 + 0.07),
		tmssClamp01(sageTint[2]*0.96 + 0.03),
	}
	innerTint := tmssLerpRGB(p.mossColor2, sageTint, 0.58)
	lichenCol := tmssLerpRGB(innerTint, sageTint, 0.35+0.45*crustGrain+0.20*rings)
	lichenCol = tmssLerpRGB(lichenCol, rimTint, tmssClamp01(rimBand*1.4))
	// Subtle colony-to-colony hue shift (some yellower, some cooler sage).
	if vor.cellID > 0.55 {
		yellowLichen := [3]float64{0.76, 0.77, 0.38}
		lichenCol = tmssLerpRGB(lichenCol, yellowLichen, (vor.cellID-0.55)*0.55)
	}
	// Slight edge shadow under crust lip.
	crustAO := 0.65 + 0.35*tmssSmoothstep(0.0, 0.25, vor.edge)
	lichenCol = tmssScaleRGB(lichenCol, crustAO)

	lichenHeight := tmssClamp01(0.46 + 0.16*crustGrain + 0.08*rings + 0.14*rimBand)
	lichenRough := tmssClamp01(0.86 + 0.09*crustGrain + 0.03*rimBand)

	contactAO := 1.0 - 0.32*rimBand
	albedo := tmssLerpRGB(tmssScaleRGB(stoneCol, contactAO), lichenCol, mask)
	height := tmssLerp(stoneHeight, lichenHeight, mask)
	roughness := tmssLerp(stoneRough, lichenRough, mask)

	return tmssSample{
		albedo:    albedo,
		height:    tmssClamp01(height),
		roughness: tmssClamp01(roughness),
		mask:      tmssClamp01(mask),
	}
}

// tmssEvalClover synthesizes rich forest floor moss studded with dense tiny
// 3-leaf clover clusters and scattered fallen pine/soil flecks.
func tmssEvalClover(p tmssParams, u, v float64) tmssSample {
	f := p.baseFreq
	seed := p.seed

	// Rich woodland soil with scattered fallen pine needles and organic flecks.
	soilNoise := tmssFBM01(u, v, f*2, 4, 0.55, seed+2111)
	soilCol := tmssScaleRGB(p.baseColor, 0.55+0.55*soilNoise)
	soilHeight := 0.08 + 0.16*soilNoise
	soilRough := tmssClamp01(0.78 - 0.08*soilNoise)

	// Pine needle / twig flecks via directional Voronoi streaks.
	needleVor := tmssVoronoi(u, v, f*3, 0.92, seed+2203)
	nAng := needleVor.cellID * 6.28318530718
	ca, sa := math.Cos(nAng), math.Sin(nAng)
	lx := needleVor.dx*ca + needleVor.dy*sa
	ly := -needleVor.dx*sa + needleVor.dy*ca
	needleMask := 0.0
	if needleVor.cellID > 0.58 {
		if math.Abs(lx) < 0.34 && math.Abs(ly) < 0.042 {
			needleMask = tmssSmoothstep(0.042, 0.015, math.Abs(ly)) * tmssSmoothstep(0.34, 0.24, math.Abs(lx))
		}
	}
	pineCol := [3]float64{0.42, 0.27, 0.14}
	soilCol = tmssLerpRGB(soilCol, pineCol, needleMask*0.75)
	soilHeight += needleMask * 0.04

	// Lush forest floor moss carpet.
	macro := tmssFBM01(u, v, tmssMaxInt(2, f/2), 4, 0.52, seed+2309)
	tuft := tmssFBM01(u, v, f*4, 3, 0.55, seed+2411)
	growthField := tmssClamp01(macro*0.65 + tuft*0.35)
	baseMossMask := tmssCoverageMask(growthField, p.coverage, 0.08)

	mossCol := tmssLerpRGB(p.mossColor2, p.mossColor1, tmssClamp01(0.25+0.55*tuft+0.20*macro))
	mossHeight := tmssClamp01(0.30 + 0.28*macro + 0.14*tuft)
	mossRough := tmssClamp01(0.90 + 0.06*tuft)

	// Dense tiny 3-leaf clover clusters on top of moss.
	cloverFreq := f * 3
	cVor := tmssVoronoi(u, v, cloverFreq, 0.85, seed+2503)
	cloverMask := 0.0
	cloverVein := 0.0
	cloverCup := 0.0
	if cVor.cellID < 0.74 {
		rot := cVor.cellID * 12.56637061436
		r := math.Hypot(cVor.dx, cVor.dy)
		theta := math.Atan2(cVor.dy, cVor.dx) + rot
		// Three heart-lobed leaflets arranged at 120-degree intervals.
		lobe := 0.5 + 0.5*math.Cos(3.0*theta)
		leafRad := (0.14 + 0.26*math.Pow(lobe, 0.65)) * (0.78 + 0.35*tmssHash1F(int(cVor.cellID*1000), seed+2609))
		if r < leafRad && r > 0.025 {
			cloverMask = tmssSmoothstep(leafRad, leafRad-0.045, r) * tmssSmoothstep(0.025, 0.055, r)
			// Pale V-shaped chevron mark mid-leaflet.
			midR := r / leafRad
			cloverVein = tmssSmoothstep(0.42, 0.54, midR) * (1.0 - tmssSmoothstep(0.60, 0.74, midR))
			cloverCup = tmssClamp01(1.0 - math.Abs(midR-0.55)*1.8)
		}
	}
	// Clovers grow where moss is present.
	cloverMask *= tmssSmoothstep(0.20, 0.55, baseMossMask)

	cloverBright := [3]float64{
		tmssClamp01(p.mossColor1[0]*1.08 + 0.04),
		tmssClamp01(p.mossColor1[1]*1.18 + 0.06),
		tmssClamp01(p.mossColor1[2]*0.95 + 0.02),
	}
	cloverChevron := [3]float64{
		tmssClamp01(cloverBright[0]*1.22 + 0.08),
		tmssClamp01(cloverBright[1]*1.15 + 0.08),
		tmssClamp01(cloverBright[2]*1.18 + 0.06),
	}
	cloverCol := tmssLerpRGB(cloverBright, cloverChevron, cloverVein*0.42)
	cloverCol = tmssScaleRGB(cloverCol, 0.80+0.25*cloverCup)

	mossCol = tmssLerpRGB(mossCol, cloverCol, cloverMask)
	// A few fallen pine needles resting on top of the moss edge too.
	mossCol = tmssLerpRGB(mossCol, pineCol, needleMask*(1.0-cloverMask)*0.35)
	mossHeight = tmssClamp01(mossHeight + cloverMask*(0.14+0.08*cloverCup))
	mossRough = tmssLerp(mossRough, 0.66, cloverMask)

	mask := tmssClamp01(math.Max(baseMossMask, cloverMask))
	contactAO := 1.0 - 0.30*tmssSmoothstep(0.05, 0.45, mask)*(1.0-mask)
	albedo := tmssLerpRGB(tmssScaleRGB(soilCol, contactAO), mossCol, mask)
	height := tmssLerp(soilHeight, mossHeight, mask)
	roughness := tmssLerp(soilRough, mossRough, mask)

	return tmssSample{
		albedo:    albedo,
		height:    tmssClamp01(height),
		roughness: tmssClamp01(roughness),
		mask:      tmssClamp01(mask),
	}
}

// tmssEvalSwamp synthesizes damp dark olive/emerald bog peat moss with wet dark
// organic pools and fibrous tendrils.
func tmssEvalSwamp(p tmssParams, u, v float64) tmssSample {
	f := p.baseFreq
	seed := p.seed

	// Undulating bog terrain: low basins form dark reflective organic water pools.
	warpFreq := tmssMaxInt(2, f/2)
	du := tmssFBMSigned(u, v, warpFreq, 3, 0.5, seed+3109) * (0.45 / float64(f))
	dv := tmssFBMSigned(u, v, warpFreq, 3, 0.5, seed+3203) * (0.45 / float64(f))
	wu, wv := u+du, v+dv

	bogMacro := tmssFBM01(wu, wv, tmssMaxInt(2, f/2), 4, 0.52, seed+3301)
	tendril := tmssRidgedFBM(wu, wv, f*2, 4, seed+3407)
	peatSpongy := tmssFBM01(u, v, f*4, 3, 0.55, seed+3511)

	growthField := tmssClamp01(bogMacro*0.64 + tendril*0.24 + peatSpongy*0.12)
	mask := tmssCoverageMask(growthField, p.coverage, 0.09)

	// Wet murky bog pool substrate.
	poolRipple := tmssFBM01(u, v, f*3, 3, 0.5, seed+3607)
	poolCol := [3]float64{
		p.baseColor[0] * 0.42,
		p.baseColor[1]*0.46 + 0.025*poolRipple,
		p.baseColor[2] * 0.40,
	}
	// Murky duckweed/algae film near pool margins.
	marginFilm := tmssSmoothstep(0.10, 0.48, mask) * (1.0 - mask)
	poolCol = tmssLerpRGB(poolCol, tmssScaleRGB(p.mossColor2, 0.72), marginFilm*0.55)
	poolHeight := 0.05 + 0.06*poolRipple
	// Wet pools are glossy/smooth; damp peat edges transition to rougher.
	poolRough := tmssClamp01(0.14 + 0.14*poolRipple + 0.25*marginFilm)

	// Dark olive/emerald damp bog peat moss with fibrous sphagnum tendrils.
	oliveMoss1 := [3]float64{
		p.mossColor1[0] * 0.76,
		p.mossColor1[1] * 0.80,
		p.mossColor1[2] * 0.68,
	}
	oliveMoss2 := [3]float64{
		p.mossColor2[0] * 0.68,
		p.mossColor2[1] * 0.76,
		p.mossColor2[2] * 0.64,
	}
	tendrilHighlight := tmssSmoothstep(0.52, 0.88, tendril)
	mossCol := tmssLerpRGB(oliveMoss2, oliveMoss1, tmssClamp01(0.25+0.45*peatSpongy+0.35*tendrilHighlight))
	// Damp sheen darkens recessed bog crevices.
	mossAO := 0.50 + 0.50*tmssClamp01(bogMacro*0.6+tendril*0.4)
	mossCol = tmssScaleRGB(mossCol, mossAO)

	mossHeight := tmssClamp01(0.26 + 0.44*bogMacro + 0.22*tendril + 0.08*peatSpongy)
	// Damp peat moss is slightly less dry than woodland cushion moss.
	mossRough := tmssClamp01(0.78 + 0.14*peatSpongy - 0.06*(1.0-bogMacro))

	albedo := tmssLerpRGB(poolCol, mossCol, mask)
	height := tmssLerp(poolHeight, mossHeight, mask)
	roughness := tmssLerp(poolRough, mossRough, mask)

	return tmssSample{
		albedo:    albedo,
		height:    tmssClamp01(height),
		roughness: tmssClamp01(roughness),
		mask:      tmssClamp01(mask),
	}
}

// tmssEvalRuin synthesizes patchy creeping moss islands growing over fractured
// gray ruin stone, prioritizing stone joints and cracks as coverage grows.
func tmssEvalRuin(p tmssParams, u, v float64) tmssSample {
	f := p.baseFreq
	seed := p.seed

	// Fractured ruin stone slabs via warped Voronoi cells + micro-cracks.
	stoneFreq := tmssMaxInt(2, f/2)
	sdu := tmssFBMSigned(u, v, stoneFreq*2, 2, 0.5, seed+4111) * (0.12 / float64(stoneFreq))
	sdv := tmssFBMSigned(u, v, stoneFreq*2, 2, 0.5, seed+4201) * (0.12 / float64(stoneFreq))
	stoneVor := tmssVoronoi(u+sdu, v+sdv, stoneFreq, 0.72, seed+4327)

	crackSeam := 1.0 - tmssSmoothstep(0.02, 0.14, stoneVor.edge)
	microCrack := tmssSmoothstep(0.76, 0.94, tmssRidgedFBM(u, v, f*2, 3, seed+4409))
	stoneGrain := tmssFBM01(u, v, f*4, 4, 0.55, seed+4507)

	// Cool weathered ruin stone palette anchored to baseColor.
	grayStone := tmssLerpRGB(p.baseColor, [3]float64{0.46, 0.47, 0.48}, 0.52)
	slabTone := 0.80 + 0.34*stoneVor.cellID
	stoneCol := tmssScaleRGB(grayStone, slabTone*(0.76+0.34*stoneGrain))
	// Darken mortar seams and micro-cracks.
	seamDark := tmssClamp01(crackSeam*0.85 + microCrack*0.55)
	stoneCol = tmssScaleRGB(stoneCol, 1.0-0.62*seamDark)
	stoneHeight := tmssClamp01(0.36 + 0.10*stoneVor.cellID + 0.08*stoneGrain - 0.28*crackSeam - 0.10*microCrack)
	stoneRough := tmssClamp01(0.60 + 0.18*stoneGrain + 0.14*seamDark)

	// Creeping moss islands: preferentially colonize stone joints & cracks first.
	mossMacro := tmssFBM01(u, v, tmssMaxInt(2, f/2), 4, 0.52, seed+4603)
	mossRagged := tmssFBM01(u, v, f*3, 3, 0.55, seed+4703)
	crackBias := 1.0 - tmssSmoothstep(0.0, 0.28, stoneVor.edge)
	growthField := tmssClamp01(mossMacro*0.52 + crackBias*0.30 + mossRagged*0.18)
	mask := tmssCoverageMask(growthField, p.coverage, 0.065)

	// Pillowy creeping moss micro-tufts on top of the stone.
	tuftVor := tmssVoronoi(u, v, f*4, 0.88, seed+4801)
	tuftDome := tmssClamp01(1.0 - tuftVor.f1*1.3)
	mossCol := tmssLerpRGB(p.mossColor2, p.mossColor1, tmssClamp01(0.25+0.50*tuftDome+0.25*mossRagged))
	mossAO := 0.52 + 0.48*tmssClamp01(tuftDome*0.6+mask*0.4)
	mossCol = tmssScaleRGB(mossCol, mossAO)

	mossHeight := tmssClamp01(0.54 + 0.26*tuftDome + 0.14*mossRagged - 0.08*crackSeam)
	mossRough := tmssClamp01(0.89 + 0.07*tuftDome)

	// Dark damp stain on stone right around creeping moss borders.
	dampBorder := tmssSmoothstep(0.02, 0.38, mask) * (1.0 - mask)
	stoneCol = tmssScaleRGB(stoneCol, 1.0-0.36*dampBorder)
	stoneRough = tmssClamp01(stoneRough - 0.10*dampBorder)

	albedo := tmssLerpRGB(stoneCol, mossCol, mask)
	height := tmssLerp(stoneHeight, mossHeight, mask)
	roughness := tmssLerp(stoneRough, mossRough, mask)

	return tmssSample{
		albedo:    albedo,
		height:    tmssClamp01(height),
		roughness: tmssClamp01(roughness),
		mask:      tmssClamp01(mask),
	}
}

// tmssVoronoi evaluates strictly periodic 2D Voronoi cells on [0, 1)^2 with integer period freq.
func tmssVoronoi(u, v float64, freq int, jitter float64, seed int64) tmssVoronoiResult {
	if freq < 1 {
		freq = 1
	}
	x := u * float64(freq)
	y := v * float64(freq)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	f1 := 1e9
	f2 := 1e9
	bestID := 0.0
	bestDX := 0.0
	bestDY := 0.0

	for oy := -1; oy <= 1; oy++ {
		cy := tmssMod(iy+oy, freq)
		for ox := -1; ox <= 1; ox++ {
			cx := tmssMod(ix+ox, freq)
			px := 0.5 + (tmssHash3F(cx, cy, 0, seed)-0.5)*jitter
			py := 0.5 + (tmssHash3F(cx, cy, 1, seed)-0.5)*jitter
			dx := float64(ox) + px - fx
			dy := float64(oy) + py - fy
			d := math.Hypot(dx, dy)
			if d < f1 {
				f2 = f1
				f1 = d
				bestID = tmssHash3F(cx, cy, 2, seed)
				bestDX = -dx
				bestDY = -dy
			} else if d < f2 {
				f2 = d
			}
		}
	}

	return tmssVoronoiResult{
		f1:     f1,
		f2:     f2,
		edge:   f2 - f1,
		cellID: bestID,
		dx:     bestDX,
		dy:     bestDY,
	}
}

// tmssFBM01 evaluates multi-octave periodic value FBM in [0, 1].
func tmssFBM01(u, v float64, baseFreq, octaves int, persistence float64, seed int64) float64 {
	return tmssClamp01(0.5 + 0.5*tmssFBMSigned(u, v, baseFreq, octaves, persistence, seed))
}

// tmssFBMSigned evaluates multi-octave periodic value FBM in [-1, 1].
func tmssFBMSigned(u, v float64, baseFreq, octaves int, persistence float64, seed int64) float64 {
	if baseFreq < 1 {
		baseFreq = 1
	}
	sum := 0.0
	norm := 0.0
	amp := 1.0
	freq := baseFreq
	for i := range octaves {
		n := tmssPeriodicNoise(u, v, freq, seed+int64(i)*997)
		sum += (n*2.0 - 1.0) * amp
		norm += amp
		amp *= persistence
		freq *= 2
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

// tmssRidgedFBM evaluates multi-octave periodic ridged noise in [0, 1].
func tmssRidgedFBM(u, v float64, baseFreq, octaves int, seed int64) float64 {
	if baseFreq < 1 {
		baseFreq = 1
	}
	sum := 0.0
	norm := 0.0
	amp := 1.0
	freq := baseFreq
	for i := range octaves {
		n := tmssPeriodicNoise(u, v, freq, seed+int64(i)*1237)
		ridge := 1.0 - math.Abs(n*2.0-1.0)
		ridge *= ridge
		sum += ridge * amp
		norm += amp
		amp *= 0.5
		freq *= 2
	}
	if norm == 0 {
		return 0
	}
	return tmssClamp01(sum / norm)
}

// tmssPeriodicNoise evaluates smooth 2D value noise strictly periodic on [0, 1)^2.
func tmssPeriodicNoise(u, v float64, freq int, seed int64) float64 {
	x := u * float64(freq)
	y := v * float64(freq)
	ix0 := int(math.Floor(x))
	iy0 := int(math.Floor(y))
	tx := x - float64(ix0)
	ty := y - float64(iy0)

	sx := tx * tx * tx * (tx*(tx*6.0-15.0) + 10.0)
	sy := ty * ty * ty * (ty*(ty*6.0-15.0) + 10.0)

	x0 := tmssMod(ix0, freq)
	x1 := tmssMod(ix0+1, freq)
	y0 := tmssMod(iy0, freq)
	y1 := tmssMod(iy0+1, freq)

	v00 := tmssHash2F(x0, y0, seed)
	v10 := tmssHash2F(x1, y0, seed)
	v01 := tmssHash2F(x0, y1, seed)
	v11 := tmssHash2F(x1, y1, seed)

	nx0 := tmssLerp(v00, v10, sx)
	nx1 := tmssLerp(v01, v11, sx)
	return tmssLerp(nx0, nx1, sy)
}

func tmssSeamMAE(img *image.NRGBA) (horiz, vert float64) {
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

func tmssHash1F(x int, seed int64) float64 {
	return tmssHash3F(x, 0, 0, seed)
}

func tmssHash2F(x, y int, seed int64) float64 {
	return tmssHash3F(x, y, 0, seed)
}

func tmssHash3F(x, y, z int, seed int64) float64 {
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

func tmssParseHexRGB(s string) ([3]float64, error) {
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

func tmssSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tmssClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tmssMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tmssMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tmssClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tmssLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tmssLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		tmssLerp(a[0], b[0], t),
		tmssLerp(a[1], b[1], t),
		tmssLerp(a[2], b[2], t),
	}
}

func tmssScaleRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{
		tmssClamp01(c[0] * s),
		tmssClamp01(c[1] * s),
		tmssClamp01(c[2] * s),
	}
}

func tmssQuantizeU8(v float64) uint8 {
	v = tmssClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tmssRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
