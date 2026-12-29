package mediatexdelight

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

// TexAsphaltStyle names a seamless procedural urban asphalt road surface style.
type TexAsphaltStyle string

const (
	TexAsphaltFresh     TexAsphaltStyle = "fresh"
	TexAsphaltWeathered TexAsphaltStyle = "weathered"
	TexAsphaltHighway   TexAsphaltStyle = "highway"
	TexAsphaltDashed    TexAsphaltStyle = "dashed"
	TexAsphaltCrosswalk TexAsphaltStyle = "crosswalk"
)

// TexAsphaltMode names the primary output channel produced by texasphalt.
type TexAsphaltMode string

const (
	TexAsphaltModeAlbedo    TexAsphaltMode = "albedo"
	TexAsphaltModeHeight    TexAsphaltMode = "height"
	TexAsphaltModeRoughness TexAsphaltMode = "roughness"
	TexAsphaltModeMask      TexAsphaltMode = "mask"
)

const (
	DefaultTexAsphaltWidth      = 512
	DefaultTexAsphaltHeight     = 512
	MinTexAsphaltDim            = 1
	MaxTexAsphaltDim            = 4096
	DefaultTexAsphaltStyle      = TexAsphaltWeathered
	DefaultTexAsphaltMode       = TexAsphaltModeAlbedo
	DefaultTexAsphaltCracks     = 0.25
	MinTexAsphaltCracks         = 0.0
	MaxTexAsphaltCracks         = 1.0
	DefaultTexAsphaltPuddles    = 0.0
	MinTexAsphaltPuddles        = 0.0
	MaxTexAsphaltPuddles        = 1.0
	DefaultTexAsphaltWear       = 0.3
	MinTexAsphaltWear           = 0.0
	MaxTexAsphaltWear           = 1.0
	DefaultTexAsphaltBaseColor  = "#3a3d42"
	DefaultTexAsphaltPaintColor = "#e6e2d5"
	DefaultTexAsphaltSeed       = int64(1)
)

// ListTexAsphaltStyles returns all supported asphalt surface styles in canonical order.
func ListTexAsphaltStyles() []string {
	return []string{
		string(TexAsphaltFresh),
		string(TexAsphaltWeathered),
		string(TexAsphaltHighway),
		string(TexAsphaltDashed),
		string(TexAsphaltCrosswalk),
	}
}

// ParseTexAsphaltStyle validates and normalizes an asphalt style name.
func ParseTexAsphaltStyle(raw string) (TexAsphaltStyle, error) {
	s := TexAsphaltStyle(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case TexAsphaltFresh, TexAsphaltWeathered, TexAsphaltHighway, TexAsphaltDashed, TexAsphaltCrosswalk:
		return s, nil
	default:
		return "", fmt.Errorf("unknown gen tex asphalt style %q (want %s)", raw, strings.Join(ListTexAsphaltStyles(), ", "))
	}
}

// ListTexAsphaltModes returns all supported output modes in canonical order.
func ListTexAsphaltModes() []string {
	return []string{
		string(TexAsphaltModeAlbedo),
		string(TexAsphaltModeHeight),
		string(TexAsphaltModeRoughness),
		string(TexAsphaltModeMask),
	}
}

// ParseTexAsphaltMode validates and normalizes an asphalt output mode name.
func ParseTexAsphaltMode(raw string) (TexAsphaltMode, error) {
	m := TexAsphaltMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexAsphaltModeAlbedo, TexAsphaltModeHeight, TexAsphaltModeRoughness, TexAsphaltModeMask:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex asphalt mode %q (want %s)", raw, strings.Join(ListTexAsphaltModes(), ", "))
	}
}

// TexAsphaltOptions configures GenerateTexAsphalt, GenerateTexAsphaltMaps,
// and GenerateTexAsphaltFile.
type TexAsphaltOptions struct {
	Width        int
	Height       int
	Style        TexAsphaltStyle
	Mode         TexAsphaltMode
	Cracks       float64
	Puddles      float64
	Wear         float64
	BaseColor    string
	PaintColor   string
	Seed         int64
	OutHeight    string
	OutRoughness string
	OutMask      string
}

// DefaultTexAsphaltOptions returns TexAsphaltOptions populated with defaults.
func DefaultTexAsphaltOptions() TexAsphaltOptions {
	return TexAsphaltOptions{
		Width:      DefaultTexAsphaltWidth,
		Height:     DefaultTexAsphaltHeight,
		Style:      DefaultTexAsphaltStyle,
		Mode:       DefaultTexAsphaltMode,
		Cracks:     DefaultTexAsphaltCracks,
		Puddles:    DefaultTexAsphaltPuddles,
		Wear:       DefaultTexAsphaltWear,
		BaseColor:  DefaultTexAsphaltBaseColor,
		PaintColor: DefaultTexAsphaltPaintColor,
		Seed:       DefaultTexAsphaltSeed,
	}
}

// TexAsphaltMaps holds the primary mode image plus any requested auxiliary PBR maps.
type TexAsphaltMaps struct {
	Primary   *image.NRGBA
	Height    *image.NRGBA
	Roughness *image.NRGBA
	Mask      *image.NRGBA
}

// TexAsphaltReport summarizes a generated procedural asphalt PBR texture set.
type TexAsphaltReport struct {
	Output         string  `json:"output,omitempty"`
	OutHeight      string  `json:"outHeight,omitempty"`
	OutRoughness   string  `json:"outRoughness,omitempty"`
	OutMask        string  `json:"outMask,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Style          string  `json:"style"`
	Mode           string  `json:"mode"`
	Cracks         float64 `json:"cracks"`
	Puddles        float64 `json:"puddles"`
	Wear           float64 `json:"wear"`
	Seed           int64   `json:"seed"`
	PaintFraction  float64 `json:"paintFraction"`
	PuddleFraction float64 `json:"puddleFraction"`
	CrackFraction  float64 `json:"crackFraction"`
	MeanLuminance  float64 `json:"meanLuminance"`
	MeanRoughness  float64 `json:"meanRoughness"`
	ContrastStdDev float64 `json:"contrastStdDev"`
	HorizSeamMAE   float64 `json:"horizSeamMAE"`
	VertSeamMAE    float64 `json:"vertSeamMAE"`
}

type taspParams struct {
	width         int
	height        int
	style         TexAsphaltStyle
	mode          TexAsphaltMode
	cracks        float64
	puddles       float64
	wear          float64
	baseColor     [3]float64
	paintColor    [3]float64
	seed          int64
	wantHeight    bool
	wantRoughness bool
	wantMask      bool
}

type taspSample struct {
	albedo    [3]float64
	height    float64
	roughness float64
	mask      float64
	paint     float64
	puddle    float64
	crack     float64
}

// GenerateTexAsphalt synthesizes a single primary asphalt texture matching opts.Mode.
func GenerateTexAsphalt(opts TexAsphaltOptions) (*image.NRGBA, TexAsphaltReport, error) {
	maps, report, err := GenerateTexAsphaltMaps(opts)
	if err != nil {
		return nil, TexAsphaltReport{}, err
	}
	return maps.Primary, report, nil
}

// GenerateTexAsphaltMaps synthesizes the primary mode image and any auxiliary maps
// requested via OutHeight, OutRoughness, or OutMask in a single deterministic pass.
func GenerateTexAsphaltMaps(opts TexAsphaltOptions) (TexAsphaltMaps, TexAsphaltReport, error) {
	p, err := taspResolveParams(opts)
	if err != nil {
		return TexAsphaltMaps{}, TexAsphaltReport{}, err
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
	roughSum := 0.0
	paintCount := 0.0
	puddleCount := 0.0
	crackCount := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * primary.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := taspEval(p, u, v)

			roughSum += s.roughness
			if s.paint >= 0.35 {
				paintCount += 1.0
			}
			if s.puddle >= 0.35 {
				puddleCount += 1.0
			}
			if s.crack >= 0.35 {
				crackCount += 1.0
			}

			var r8, g8, b8 uint8
			switch p.mode {
			case TexAsphaltModeHeight:
				q := taspQuantizeU8(s.height)
				r8, g8, b8 = q, q, q
			case TexAsphaltModeRoughness:
				q := taspQuantizeU8(s.roughness)
				r8, g8, b8 = q, q, q
			case TexAsphaltModeMask:
				q := taspQuantizeU8(s.mask)
				r8, g8, b8 = q, q, q
			default: // TexAsphaltModeAlbedo
				r8 = taspQuantizeU8(s.albedo[0])
				g8 = taspQuantizeU8(s.albedo[1])
				b8 = taspQuantizeU8(s.albedo[2])
			}

			o := rowOff + x*4
			primary.Pix[o+0] = r8
			primary.Pix[o+1] = g8
			primary.Pix[o+2] = b8
			primary.Pix[o+3] = 255

			if heightImg != nil {
				q := taspQuantizeU8(s.height)
				heightImg.Pix[o+0] = q
				heightImg.Pix[o+1] = q
				heightImg.Pix[o+2] = q
				heightImg.Pix[o+3] = 255
			}
			if roughImg != nil {
				q := taspQuantizeU8(s.roughness)
				roughImg.Pix[o+0] = q
				roughImg.Pix[o+1] = q
				roughImg.Pix[o+2] = q
				roughImg.Pix[o+3] = 255
			}
			if maskImg != nil {
				q := taspQuantizeU8(s.mask)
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

	hSeam, vSeam := taspSeamMAE(primary)

	report := TexAsphaltReport{
		Width:          p.width,
		Height:         p.height,
		Style:          string(p.style),
		Mode:           string(p.mode),
		Cracks:         taspRound6(p.cracks),
		Puddles:        taspRound6(p.puddles),
		Wear:           taspRound6(p.wear),
		Seed:           p.seed,
		PaintFraction:  taspRound6(paintCount / totalPx),
		PuddleFraction: taspRound6(puddleCount / totalPx),
		CrackFraction:  taspRound6(crackCount / totalPx),
		MeanLuminance:  taspRound6(meanLuma),
		MeanRoughness:  taspRound6(roughSum / totalPx),
		ContrastStdDev: taspRound6(math.Sqrt(variance)),
		HorizSeamMAE:   taspRound6(hSeam),
		VertSeamMAE:    taspRound6(vSeam),
	}
	return TexAsphaltMaps{
		Primary:   primary,
		Height:    heightImg,
		Roughness: roughImg,
		Mask:      maskImg,
	}, report, nil
}

// GenerateTexAsphaltFile synthesizes asphalt texture(s) and writes PNG output(s).
func GenerateTexAsphaltFile(outPath string, opts TexAsphaltOptions) (TexAsphaltReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexAsphaltReport{}, fmt.Errorf("media: output path is required")
	}
	maps, report, err := GenerateTexAsphaltMaps(opts)
	if err != nil {
		return TexAsphaltReport{}, err
	}
	if err := taspWritePNGFile(outPath, maps.Primary); err != nil {
		return TexAsphaltReport{}, err
	}
	report.Output = outPath

	if p := strings.TrimSpace(opts.OutHeight); p != "" && maps.Height != nil {
		if err := taspWritePNGFile(p, maps.Height); err != nil {
			return TexAsphaltReport{}, err
		}
		report.OutHeight = p
	}
	if p := strings.TrimSpace(opts.OutRoughness); p != "" && maps.Roughness != nil {
		if err := taspWritePNGFile(p, maps.Roughness); err != nil {
			return TexAsphaltReport{}, err
		}
		report.OutRoughness = p
	}
	if p := strings.TrimSpace(opts.OutMask); p != "" && maps.Mask != nil {
		if err := taspWritePNGFile(p, maps.Mask); err != nil {
			return TexAsphaltReport{}, err
		}
		report.OutMask = p
	}

	return report, nil
}

func taspWritePNGFile(outPath string, img *image.NRGBA) error {
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(outPath, img)
}

func taspResolveParams(opts TexAsphaltOptions) (taspParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexAsphaltWidth
	}
	if w < MinTexAsphaltDim || w > MaxTexAsphaltDim {
		return taspParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexAsphaltDim, MaxTexAsphaltDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexAsphaltHeight
	}
	if h < MinTexAsphaltDim || h > MaxTexAsphaltDim {
		return taspParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexAsphaltDim, MaxTexAsphaltDim, h)
	}

	style := opts.Style
	if strings.TrimSpace(string(style)) == "" {
		style = DefaultTexAsphaltStyle
	}
	style, err := ParseTexAsphaltStyle(string(style))
	if err != nil {
		return taspParams{}, fmt.Errorf("media: %w", err)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexAsphaltMode
	}
	mode, err = ParseTexAsphaltMode(string(mode))
	if err != nil {
		return taspParams{}, fmt.Errorf("media: %w", err)
	}

	if math.IsNaN(opts.Cracks) || math.IsInf(opts.Cracks, 0) || opts.Cracks < MinTexAsphaltCracks || opts.Cracks > MaxTexAsphaltCracks {
		return taspParams{}, fmt.Errorf("media: cracks must be between %g and %g, got %v", MinTexAsphaltCracks, MaxTexAsphaltCracks, opts.Cracks)
	}
	if math.IsNaN(opts.Puddles) || math.IsInf(opts.Puddles, 0) || opts.Puddles < MinTexAsphaltPuddles || opts.Puddles > MaxTexAsphaltPuddles {
		return taspParams{}, fmt.Errorf("media: puddles must be between %g and %g, got %v", MinTexAsphaltPuddles, MaxTexAsphaltPuddles, opts.Puddles)
	}
	if math.IsNaN(opts.Wear) || math.IsInf(opts.Wear, 0) || opts.Wear < MinTexAsphaltWear || opts.Wear > MaxTexAsphaltWear {
		return taspParams{}, fmt.Errorf("media: wear must be between %g and %g, got %v", MinTexAsphaltWear, MaxTexAsphaltWear, opts.Wear)
	}

	baseHex := strings.TrimSpace(opts.BaseColor)
	if baseHex == "" {
		baseHex = DefaultTexAsphaltBaseColor
	}
	baseC, err := taspParseHexRGB(baseHex)
	if err != nil {
		return taspParams{}, diag.Usagef("-base-color: %v", err)
	}

	paintHex := strings.TrimSpace(opts.PaintColor)
	if paintHex == "" {
		paintHex = DefaultTexAsphaltPaintColor
	}
	paintC, err := taspParseHexRGB(paintHex)
	if err != nil {
		return taspParams{}, diag.Usagef("-paint-color: %v", err)
	}

	return taspParams{
		width:         w,
		height:        h,
		style:         style,
		mode:          mode,
		cracks:        opts.Cracks,
		puddles:       opts.Puddles,
		wear:          opts.Wear,
		baseColor:     baseC,
		paintColor:    paintC,
		seed:          opts.Seed,
		wantHeight:    strings.TrimSpace(opts.OutHeight) != "",
		wantRoughness: strings.TrimSpace(opts.OutRoughness) != "",
		wantMask:      strings.TrimSpace(opts.OutMask) != "",
	}, nil
}

// taspEval evaluates albedo, height, roughness, and paint/puddle mask at periodic UV (u, v) in [0, 1)^2.
func taspEval(p taspParams, u, v float64) taspSample {
	u = u - math.Floor(u)
	v = v - math.Floor(v)

	// 1. Multi-scale periodic aggregate grit and macro binder variation.
	macro := taspPeriodicFBM(u, v, 4, 4, 3, p.seed+17)            // [-1, 1]
	medGrit := taspPeriodicFBM(u, v, 20, 20, 3, p.seed+103)       // [-1, 1]
	fineGrit := taspPeriodicNoise(u, v, 72, 72, p.seed+211)*2 - 1 // [-1, 1]
	microSpeck := taspPeriodicNoise(u, v, 144, 144, p.seed+317)   // [0, 1]
	mineralGlint := taspSmoothstep(0.76, 0.96, microSpeck)        // pale quartz flecks
	darkPebble := taspSmoothstep(0.76, 0.96, 1.0-microSpeck)      // dark basalt grains

	// Style-specific base tarmac tone, sun bleaching, patches, roller sheen, and tire tracks.
	base := p.baseColor
	bleach := 0.0
	rollerSheen := 0.0
	tireTrack := 0.0
	oilStain := 0.0
	patchFac := 0.0
	tarSealerStrength := 0.45

	switch p.style {
	case TexAsphaltFresh:
		// Newly paved dark bitumen with subtle longitudinal compaction roller sheen.
		base = [3]float64{base[0] * 0.64, base[1] * 0.64, base[2] * 0.67}
		rollerWave := 0.5 + 0.5*math.Sin(u*2.0*math.Pi*4.0+macro*0.6)
		rollerSheen = rollerWave * 0.14
		tireTrack = taspTireTrackProfile(u, v, p.seed+401) * p.wear * 0.25
		tarSealerStrength = 0.25

	case TexAsphaltWeathered:
		// Sun-bleached urban asphalt with traffic tire-wear bands and aggregate repair patches.
		bleach = 0.22 + 0.14*p.wear
		tireTrack = taspTireTrackProfile(u, v, p.seed+401) * (0.45 + 0.55*p.wear)
		patchNoise := taspPeriodicFBM(u, v, 3, 3, 2, p.seed+509)
		patchFac = taspSmoothstep(0.32, 0.58, patchNoise)
		tarSealerStrength = 0.90

	case TexAsphaltHighway:
		// Two-lane highway tarmac with moderate aging and dual-lane tire polish.
		bleach = 0.08 + 0.10*p.wear
		tireTrack = taspTireTrackProfile(u, v, p.seed+401) * (0.35 + 0.45*p.wear)
		tarSealerStrength = 0.60

	case TexAsphaltDashed:
		// Urban street tarmac with lane-center oil drip streaks.
		bleach = 0.10 + 0.10*p.wear
		tireTrack = taspTireTrackProfile(u, v, p.seed+401) * (0.35 + 0.45*p.wear)
		oilStain = taspOilStainProfile(u, v, p.seed+613) * (0.45 + 0.55*p.wear)
		tarSealerStrength = 0.60

	case TexAsphaltCrosswalk:
		// Darker high-contrast urban tarmac under pedestrian crossing stripes.
		base = [3]float64{base[0] * 0.80, base[1] * 0.80, base[2] * 0.82}
		bleach = 0.04 + 0.08*p.wear
		tireTrack = taspTireTrackProfile(u, v, p.seed+401) * (0.30 + 0.50*p.wear)
		tarSealerStrength = 0.50
	}

	// Compose dry asphalt albedo from base color + sun bleaching + aggregate mineral speckle.
	sunColor := [3]float64{
		taspClamp01(base[0] + 0.18),
		taspClamp01(base[1] + 0.18),
		taspClamp01(base[2] + 0.17),
	}
	albedo := [3]float64{
		taspLerp(base[0], sunColor[0], bleach),
		taspLerp(base[1], sunColor[1], bleach),
		taspLerp(base[2], sunColor[2], bleach),
	}

	// Macro mottling and aggregate grain contrast.
	gritDelta := 0.032*macro + 0.038*medGrit + 0.042*fineGrit
	albedo[0] = taspClamp01(albedo[0] + gritDelta + 0.095*mineralGlint - 0.055*darkPebble)
	albedo[1] = taspClamp01(albedo[1] + gritDelta + 0.092*mineralGlint - 0.055*darkPebble)
	albedo[2] = taspClamp01(albedo[2] + gritDelta + 0.088*mineralGlint - 0.050*darkPebble)

	// Occasional darker/coarser aggregate repair patches on weathered roads.
	if patchFac > 0 {
		patchCol := [3]float64{
			taspClamp01(base[0]*0.82 + 0.05*fineGrit),
			taspClamp01(base[1]*0.83 + 0.05*fineGrit),
			taspClamp01(base[2]*0.85 + 0.05*fineGrit),
		}
		albedo[0] = taspLerp(albedo[0], patchCol[0], patchFac*0.55)
		albedo[1] = taspLerp(albedo[1], patchCol[1], patchFac*0.55)
		albedo[2] = taspLerp(albedo[2], patchCol[2], patchFac*0.55)
	}

	// Subtle tire-track wear bands (polished exposed aggregate looks slightly lighter/dustier).
	if tireTrack > 0 {
		trackLift := 0.055 * tireTrack
		albedo[0] = taspClamp01(albedo[0] + trackLift)
		albedo[1] = taspClamp01(albedo[1] + trackLift)
		albedo[2] = taspClamp01(albedo[2] + trackLift*0.92)
	}

	// Subtle oil-stain center wear on urban dashed streets.
	if oilStain > 0 {
		oilDark := 1.0 - 0.34*oilStain
		albedo[0] *= oilDark
		albedo[1] *= oilDark * 0.99
		albedo[2] *= oilDark * 0.97
	}

	// Dry asphalt height and roughness.
	heightVal := 0.62 + 0.045*macro + 0.075*medGrit + 0.065*fineGrit + 0.035*mineralGlint - 0.035*darkPebble
	if patchFac > 0 {
		heightVal += 0.025 * patchFac
	}

	roughVal := 0.86 - 0.03*macro - 0.04*fineGrit - 0.05*mineralGlint + 0.03*darkPebble
	roughVal -= rollerSheen * 0.45
	roughVal -= tireTrack * 0.10
	roughVal -= oilStain * 0.24
	roughVal = taspClamp01(roughVal)

	// 2. Road paint markings (highway, dashed, crosswalk) weathered/chipped over aggregate.
	paintGeo, paintCol := taspEvalPaintMarking(p, u, v)
	paintFac := 0.0
	if paintGeo > 0 {
		chipField := 0.50*(0.5+0.5*taspPeriodicFBM(u, v, 18, 18, 3, p.seed+701)) +
			0.35*(0.5+0.5*fineGrit) +
			0.15*microSpeck
		// Tire tracks accelerate paint wear across markings.
		localWear := taspClamp01(p.wear + 0.28*tireTrack)
		chipThresh := 0.08 + 0.56*localWear
		intact := taspSmoothstep(chipThresh-0.14, chipThresh+0.14, chipField)
		// Keep paint slightly recessed in deep aggregate troughs.
		paintFac = paintGeo * taspLerp(1.0, intact, 0.25+0.75*localWear)

		// Slight surface dirt modulation on painted stripes.
		paintDirty := 1.0 - 0.14*localWear*(0.5-0.5*macro)
		pCol := [3]float64{
			taspClamp01(paintCol[0]*paintDirty + 0.02*fineGrit),
			taspClamp01(paintCol[1]*paintDirty + 0.02*fineGrit),
			taspClamp01(paintCol[2]*paintDirty + 0.02*fineGrit),
		}
		albedo[0] = taspLerp(albedo[0], pCol[0], paintFac)
		albedo[1] = taspLerp(albedo[1], pCol[1], paintFac)
		albedo[2] = taspLerp(albedo[2], pCol[2], paintFac)

		// Painted markings sit slightly raised above aggregate and are smoother (~0.65).
		heightVal += 0.028 * paintFac
		paintRough := taspClamp01(0.65 + 0.08*localWear - 0.03*fineGrit)
		roughVal = taspLerp(roughVal, paintRough, paintFac)
	}

	// 3. Voronoi / fissure cracks and tar-sealed shoulders.
	crackCore, tarRim := taspEvalCracks(p, u, v)
	if crackCore > 0 || tarRim > 0 {
		// Dark tar sealer rim around cracks (strongest on weathered asphalt).
		if tarRim > 0 && tarSealerStrength > 0 {
			tarMix := tarRim * tarSealerStrength
			tarCol := [3]float64{0.075, 0.078, 0.085}
			albedo[0] = taspLerp(albedo[0], tarCol[0], tarMix*0.72)
			albedo[1] = taspLerp(albedo[1], tarCol[1], tarMix*0.72)
			albedo[2] = taspLerp(albedo[2], tarCol[2], tarMix*0.72)
			roughVal = taspLerp(roughVal, 0.42, tarMix*0.65)
		}
		// Deep dark fissure core.
		if crackCore > 0 {
			fissureCol := [3]float64{0.035, 0.036, 0.040}
			albedo[0] = taspLerp(albedo[0], fissureCol[0], crackCore*0.92)
			albedo[1] = taspLerp(albedo[1], fissureCol[1], crackCore*0.92)
			albedo[2] = taspLerp(albedo[2], fissureCol[2], crackCore*0.92)
			heightVal = taspLerp(heightVal, 0.10, crackCore)
			roughVal = taspLerp(roughVal, 0.92, crackCore*0.75)
			// Cracks break through road paint.
			paintFac *= (1.0 - crackCore*0.85)
		}
	}

	// 4. Wet rain puddles (darkened wet albedo, flat level depression height, mirror-smooth ~0.08 roughness).
	puddleFac, dampRim := taspEvalPuddles(p, u, v, macro)
	if dampRim > 0 {
		// Damp ring around puddle edge: darkened wet asphalt with transitional sheen.
		dampMul := taspLerp(1.0, 0.66, dampRim)
		albedo[0] *= dampMul
		albedo[1] *= dampMul
		albedo[2] *= dampMul * 1.02
		roughVal = taspLerp(roughVal, 0.40, dampRim*0.75)
	}
	if puddleFac > 0 {
		// Wet submerged tarmac darkened with subtle cool sky-reflection lift.
		wetAlbedo := [3]float64{
			taspClamp01(albedo[0]*0.48 + 0.025),
			taspClamp01(albedo[1]*0.50 + 0.030),
			taspClamp01(albedo[2]*0.54 + 0.040),
		}
		albedo[0] = taspLerp(albedo[0], wetAlbedo[0], puddleFac)
		albedo[1] = taspLerp(albedo[1], wetAlbedo[1], puddleFac)
		albedo[2] = taspLerp(albedo[2], wetAlbedo[2], puddleFac)

		// Flat level puddle water plane depresses and levels out micro-relief.
		puddleLevel := 0.36
		heightVal = taspLerp(heightVal, puddleLevel, puddleFac)

		// Mirror-smooth glossy rain puddle (~0.08 roughness).
		roughVal = taspLerp(roughVal, 0.08, puddleFac)
	}

	// Clean paint-marking / puddle mask.
	mask := taspClamp01(math.Max(paintFac, puddleFac))

	return taspSample{
		albedo:    [3]float64{taspClamp01(albedo[0]), taspClamp01(albedo[1]), taspClamp01(albedo[2])},
		height:    taspClamp01(heightVal),
		roughness: taspClamp01(roughVal),
		mask:      mask,
		paint:     paintFac,
		puddle:    puddleFac,
		crack:     crackCore,
	}
}

// taspTireTrackProfile returns a smooth periodic tire-wear band intensity in [0, 1]
// corresponding to two traffic lanes with left/right wheel paths along v.
func taspTireTrackProfile(u, v float64, seed int64) float64 {
	// Slight periodic longitudinal wobble so tire paths look organic.
	wobble := 0.012 * taspPeriodicFBM(u, v, 2, 2, 2, seed)
	uw := u + wobble
	centers := [4]float64{0.18, 0.34, 0.66, 0.82}
	acc := 0.0
	for _, c := range centers {
		d := taspPeriodicDist1D(uw, c)
		acc = math.Max(acc, math.Exp(-(d*d)/(2.0*0.042*0.042)))
	}
	return taspClamp01(acc)
}

// taspOilStainProfile returns subtle periodic lane-center oil-drip streaks in [0, 1].
func taspOilStainProfile(u, v float64, seed int64) float64 {
	wobble := 0.015 * taspPeriodicFBM(u, v, 2, 3, 2, seed)
	uw := u + wobble
	dL := taspPeriodicDist1D(uw, 0.26)
	dR := taspPeriodicDist1D(uw, 0.74)
	band := math.Max(
		math.Exp(-(dL*dL)/(2.0*0.055*0.055)),
		math.Exp(-(dR*dR)/(2.0*0.055*0.055)),
	)
	blotch := 0.5 + 0.5*taspPeriodicFBM(u, v, 3, 5, 3, seed+71)
	return taspClamp01(band * taspSmoothstep(0.28, 0.78, blotch))
}

// taspEvalPaintMarking evaluates geometric paint coverage in [0, 1] and stripe RGB color.
func taspEvalPaintMarking(p taspParams, u, v float64) (float64, [3]float64) {
	const aa = 0.004

	switch p.style {
	case TexAsphaltHighway:
		// Crisp double-yellow centerlines at u=0.476 and u=0.524.
		dY1 := math.Abs(u - 0.476)
		dY2 := math.Abs(u - 0.524)
		yellowLine := math.Max(
			1.0-taspSmoothstep(0.011-aa, 0.011+aa, dY1),
			1.0-taspSmoothstep(0.011-aa, 0.011+aa, dY2),
		)
		// White shoulder edge lines near u=0.065 and u=0.935.
		dS1 := math.Abs(u - 0.065)
		dS2 := math.Abs(u - 0.935)
		shoulderLine := math.Max(
			1.0-taspSmoothstep(0.013-aa, 0.013+aa, dS1),
			1.0-taspSmoothstep(0.013-aa, 0.013+aa, dS2),
		)
		if yellowLine >= shoulderLine && yellowLine > 0 {
			// Warm highway traffic yellow, gently scaled by paint luminance.
			luma := 0.2126*p.paintColor[0] + 0.7152*p.paintColor[1] + 0.0722*p.paintColor[2]
			scale := taspClamp01(0.55 + 0.55*luma)
			yellow := [3]float64{
				taspClamp01(0.92 * scale),
				taspClamp01(0.68 * scale),
				taspClamp01(0.14 * scale),
			}
			return yellowLine, yellow
		}
		return shoulderLine, p.paintColor

	case TexAsphaltDashed:
		// Dashed white center lane markings: 2 dashes per tile along v.
		du := math.Abs(u - 0.5)
		uMask := 1.0 - taspSmoothstep(0.018-aa, 0.018+aa, du)
		fv := math.Mod(v*2.0, 1.0)
		dv := math.Abs(fv - 0.5)
		vMask := 1.0 - taspSmoothstep(0.24-aa*2.0, 0.24+aa*2.0, dv)
		return uMask * vMask, p.paintColor

	case TexAsphaltCrosswalk:
		// Bold zebra crosswalk stripes repeating 5 times across u, spanning v in [0.14, 0.86].
		fu := math.Mod(u*5.0, 1.0)
		du := math.Abs(fu - 0.5)
		uMask := 1.0 - taspSmoothstep(0.28-aa*4.0, 0.28+aa*4.0, du)
		dv := math.Abs(v - 0.5)
		vMask := 1.0 - taspSmoothstep(0.36-aa, 0.36+aa, dv)
		return uMask * vMask, p.paintColor

	default:
		return 0, p.paintColor
	}
}

// taspEvalCracks evaluates strictly periodic Voronoi distance-to-edge road cracks and tar rims.
func taspEvalCracks(p taspParams, u, v float64) (crackCore, tarRim float64) {
	if p.cracks <= 0 {
		return 0, 0
	}

	// Periodic domain warp makes straight Voronoi edges jag organically like asphalt fissures.
	warpU := 0.045 * taspPeriodicFBM(u, v, 5, 5, 3, p.seed+811)
	warpV := 0.045 * taspPeriodicFBM(u, v, 5, 5, 3, p.seed+919)
	wu := u + warpU
	wv := v + warpV

	// Primary macro crack network (4x4 periodic Voronoi cells).
	dPrimary := taspPeriodicVoronoiEdge(wu, wv, 4, p.seed+1009)
	// Secondary finer branching cracks (8x8 periodic Voronoi cells).
	dSecondary := taspPeriodicVoronoiEdge(wu+0.13, wv-0.21, 8, p.seed+1103)

	// Regional crack-cluster mask so moderate -cracks values form realistic localized crack zones.
	zone := 0.5 + 0.5*taspPeriodicFBM(u, v, 3, 3, 2, p.seed+1217)
	zoneThresh := 0.82 - 0.78*p.cracks
	zoneMask := taspSmoothstep(zoneThresh-0.15, zoneThresh+0.15, zone)

	widthPrimary := 0.010 + 0.022*p.cracks
	widthSecondary := 0.008 + 0.018*p.cracks

	c1 := (1.0 - taspSmoothstep(widthPrimary*0.35, widthPrimary, dPrimary)) * zoneMask
	c2 := (1.0 - taspSmoothstep(widthSecondary*0.35, widthSecondary, dSecondary)) * zoneMask * taspSmoothstep(0.20, 0.85, p.cracks)
	crackCore = taspClamp01(math.Max(c1, c2*0.85))

	// Slightly wider tar-sealer band flanking the crack core.
	rimW1 := widthPrimary * 2.6
	rimW2 := widthSecondary * 2.2
	r1 := (1.0 - taspSmoothstep(widthPrimary*0.8, rimW1, dPrimary)) * zoneMask
	r2 := (1.0 - taspSmoothstep(widthSecondary*0.8, rimW2, dSecondary)) * zoneMask * taspSmoothstep(0.25, 0.90, p.cracks)
	tarRim = taspClamp01(math.Max(r1, r2*0.75))

	return crackCore, tarRim
}

// taspEvalPuddles evaluates strictly periodic rain puddle basins and damp rims.
func taspEvalPuddles(p taspParams, u, v, macro float64) (puddleFac, dampRim float64) {
	if p.puddles <= 0 {
		return 0, 0
	}

	// Smooth low-frequency periodic basin heightfield in [0, 1].
	basin := 0.5 + 0.5*taspPeriodicFBM(u, v, 3, 3, 3, p.seed+1409)
	basin = taspClamp01(basin + 0.06*macro)

	// Higher -puddles raises water level so more of the basin fills with puddles.
	waterLevel := 0.24 + 0.56*p.puddles
	puddleFac = 1.0 - taspSmoothstep(waterLevel-0.028, waterLevel+0.022, basin)

	// Damp capillary perimeter ring just outside the standing puddle water.
	dampBand := 1.0 - taspSmoothstep(waterLevel-0.01, waterLevel+0.085, basin)
	dampRim = taspClamp01(dampBand * (1.0 - puddleFac))
	return puddleFac, dampRim
}

// taspPeriodicVoronoiEdge computes exact perpendicular distance to the nearest Voronoi cell
// edge on a strictly periodic n x n grid over [0, 1)^2 (Blender Voronoi Distance-to-Edge).
func taspPeriodicVoronoiEdge(u, v float64, n int, seed int64) float64 {
	u = u - math.Floor(u)
	v = v - math.Floor(v)

	gx := u * float64(n)
	gy := v * float64(n)
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)

	var offsets [9][2]float64
	bestIdx := 0
	bestD2 := 1e9
	idx := 0
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := taspMod(ix+dx, n)
			cy := taspMod(iy+dy, n)
			px := float64(dx) + 0.14 + 0.72*taspHash3F(cx, cy, 0, seed)
			py := float64(dy) + 0.14 + 0.72*taspHash3F(cx, cy, 1, seed)
			rx := px - fx
			ry := py - fy
			offsets[idx] = [2]float64{rx, ry}
			d2 := rx*rx + ry*ry
			if d2 < bestD2 {
				bestD2 = d2
				bestIdx = idx
			}
			idx++
		}
	}

	minRx := offsets[bestIdx][0]
	minRy := offsets[bestIdx][1]
	minEdge := 1e9
	for i := range 9 {
		if i == bestIdx {
			continue
		}
		rx := offsets[i][0]
		ry := offsets[i][1]
		vx := rx - minRx
		vy := ry - minRy
		vl := math.Hypot(vx, vy)
		if vl <= 1e-9 {
			continue
		}
		mx := 0.5 * (minRx + rx)
		my := 0.5 * (minRy + ry)
		d := (mx*vx + my*vy) / vl
		if d < minEdge {
			minEdge = d
		}
	}
	if minEdge < 0 {
		return 0
	}
	return minEdge
}

// taspPeriodicFBM evaluates multi-octave strictly 2D-periodic value noise in [-1, 1].
func taspPeriodicFBM(u, v float64, baseFreqX, baseFreqY, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	fx := baseFreqX
	fy := baseFreqY
	for i := range octaves {
		n := taspPeriodicNoise(u, v, fx, fy, seed+int64(i)*997)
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

// taspPeriodicNoise evaluates smooth 2D value noise strictly periodic on [0, 1)^2.
func taspPeriodicNoise(u, v float64, freqX, freqY int, seed int64) float64 {
	x := u * float64(freqX)
	y := v * float64(freqY)
	ix0 := int(math.Floor(x))
	iy0 := int(math.Floor(y))
	tx := x - float64(ix0)
	ty := y - float64(iy0)

	sx := tx * tx * tx * (tx*(tx*6.0-15.0) + 10.0)
	sy := ty * ty * ty * (ty*(ty*6.0-15.0) + 10.0)

	x0 := taspMod(ix0, freqX)
	x1 := taspMod(ix0+1, freqX)
	y0 := taspMod(iy0, freqY)
	y1 := taspMod(iy0+1, freqY)

	v00 := taspHash2F(x0, y0, seed)
	v10 := taspHash2F(x1, y0, seed)
	v01 := taspHash2F(x0, y1, seed)
	v11 := taspHash2F(x1, y1, seed)

	nx0 := taspLerp(v00, v10, sx)
	nx1 := taspLerp(v01, v11, sx)
	return taspLerp(nx0, nx1, sy)
}

func taspPeriodicDist1D(a, b float64) float64 {
	d := math.Abs(a - b)
	d = d - math.Floor(d)
	if d > 0.5 {
		d = 1.0 - d
	}
	return d
}

func taspSeamMAE(img *image.NRGBA) (horiz, vert float64) {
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

func taspHash2F(x, y int, seed int64) float64 {
	return taspHash3F(x, y, 0, seed)
}

func taspHash3F(x, y, z int, seed int64) float64 {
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

func taspParseHexRGB(s string) ([3]float64, error) {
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

func taspSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := taspClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func taspMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func taspClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func taspLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func taspQuantizeU8(v float64) uint8 {
	v = taspClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func taspRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
