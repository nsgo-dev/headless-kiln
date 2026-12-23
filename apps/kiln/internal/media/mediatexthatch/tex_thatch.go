package mediatexthatch

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexThatchPreset names a procedural thatch roofing or matting material preset.
type TexThatchPreset string

const (
	TexThatchPresetStraw    TexThatchPreset = "straw"
	TexThatchPresetPalm     TexThatchPreset = "palm"
	TexThatchPresetMossy    TexThatchPreset = "mossy"
	TexThatchPresetKayabuki TexThatchPreset = "kayabuki"
	TexThatchPresetWoven    TexThatchPreset = "woven"
)

// TexThatchMode names the primary output PBR channel synthesized by GenerateTexThatch.
type TexThatchMode string

const (
	TexThatchModeAlbedo    TexThatchMode = "albedo"
	TexThatchModeNormal    TexThatchMode = "normal"
	TexThatchModeRoughness TexThatchMode = "roughness"
	TexThatchModeHeight    TexThatchMode = "height"
	TexThatchModeAO        TexThatchMode = "ao"
)

const (
	DefaultTexThatchWidth        = 512
	DefaultTexThatchHeight       = 512
	MinTexThatchDim              = 1
	MaxTexThatchDim              = 4096
	DefaultTexThatchPreset       = TexThatchPresetStraw
	DefaultTexThatchMode         = TexThatchModeAlbedo
	DefaultTexThatchScale        = 1.0
	MinTexThatchScale            = 0.25
	MaxTexThatchScale            = 8.0
	DefaultTexThatchTiers        = 4
	MinTexThatchTiers            = 1
	MaxTexThatchTiers            = 32
	DefaultTexThatchStalkDensity = 1.0
	MinTexThatchStalkDensity     = 0.25
	MaxTexThatchStalkDensity     = 4.0
	DefaultTexThatchWeathering   = 0.35
	MinTexThatchWeathering       = 0.0
	MaxTexThatchWeathering       = 1.0
	DefaultTexThatchMossAmount   = 0.25
	MinTexThatchMossAmount       = 0.0
	MaxTexThatchMossAmount       = 1.0
	DefaultTexThatchSeed         = int64(1)
)

// ListTexThatchPresets returns all supported thatch presets in canonical order.
func ListTexThatchPresets() []string {
	return []string{
		string(TexThatchPresetStraw),
		string(TexThatchPresetPalm),
		string(TexThatchPresetMossy),
		string(TexThatchPresetKayabuki),
		string(TexThatchPresetWoven),
	}
}

// ParseTexThatchPreset validates and normalizes a thatch preset name.
func ParseTexThatchPreset(raw string) (TexThatchPreset, error) {
	p := TexThatchPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexThatchPresetStraw, TexThatchPresetPalm, TexThatchPresetMossy, TexThatchPresetKayabuki, TexThatchPresetWoven:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex thatch preset %q (want %s)", raw, strings.Join(ListTexThatchPresets(), ", "))
	}
}

// ListTexThatchModes returns all supported PBR output modes in canonical order.
func ListTexThatchModes() []string {
	return []string{
		string(TexThatchModeAlbedo),
		string(TexThatchModeNormal),
		string(TexThatchModeRoughness),
		string(TexThatchModeHeight),
		string(TexThatchModeAO),
	}
}

// ParseTexThatchMode validates and normalizes a thatch output channel mode.
func ParseTexThatchMode(raw string) (TexThatchMode, error) {
	m := TexThatchMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexThatchModeAlbedo, TexThatchModeNormal, TexThatchModeRoughness, TexThatchModeHeight, TexThatchModeAO:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex thatch mode %q (want %s)", raw, strings.Join(ListTexThatchModes(), ", "))
	}
}

// TexThatchOptions configures GenerateTexThatch, GenerateTexThatchSet, and GenerateTexThatchFiles.
// Zero-value fields use defaults; set WeatheringSet or MossAmountSet to explicitly pass 0.
type TexThatchOptions struct {
	Width         int
	Height        int
	Preset        TexThatchPreset
	Mode          TexThatchMode
	Scale         float64
	Tiers         int
	StalkDensity  float64
	Weathering    float64
	WeatheringSet bool
	MossAmount    float64
	MossAmountSet bool
	Seed          int64
}

// DefaultTexThatchOptions returns TexThatchOptions populated with defaults.
func DefaultTexThatchOptions() TexThatchOptions {
	return TexThatchOptions{
		Width:         DefaultTexThatchWidth,
		Height:        DefaultTexThatchHeight,
		Preset:        DefaultTexThatchPreset,
		Mode:          DefaultTexThatchMode,
		Scale:         DefaultTexThatchScale,
		Tiers:         DefaultTexThatchTiers,
		StalkDensity:  DefaultTexThatchStalkDensity,
		Weathering:    DefaultTexThatchWeathering,
		WeatheringSet: true,
		MossAmount:    DefaultTexThatchMossAmount,
		MossAmountSet: true,
		Seed:          DefaultTexThatchSeed,
	}
}

// TexThatchOutputs specifies the primary output path and optional companion PBR map paths.
type TexThatchOutputs struct {
	Primary   string
	Normal    string
	Roughness string
	Height    string
	AO        string
}

// TexThatchMaps holds the rendered PBR images from a single evaluation pass.
type TexThatchMaps struct {
	Primary   *image.NRGBA
	Albedo    *image.NRGBA
	Normal    *image.NRGBA
	Roughness *image.NRGBA
	Height    *image.NRGBA
	AO        *image.NRGBA
}

// TexThatchReport summarizes a generated procedural thatch texture set.
type TexThatchReport struct {
	Output           string  `json:"output,omitempty"`
	OutNormal        string  `json:"outNormal,omitempty"`
	OutRoughness     string  `json:"outRoughness,omitempty"`
	OutHeight        string  `json:"outHeight,omitempty"`
	OutAO            string  `json:"outAO,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Preset           string  `json:"preset"`
	Mode             string  `json:"mode"`
	Scale            float64 `json:"scale"`
	Tiers            int     `json:"tiers"`
	StalkDensity     float64 `json:"stalkDensity"`
	Weathering       float64 `json:"weathering"`
	MossAmount       float64 `json:"mossAmount"`
	Seed             int64   `json:"seed"`
	MossCoverage     float64 `json:"mossCoverage"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tthcParams struct {
	width        int
	height       int
	preset       TexThatchPreset
	mode         TexThatchMode
	scale        float64
	tiers        int
	stalkDensity float64
	weathering   float64
	mossAmount   float64
	seed         int64

	// Integer periods derived from scale/tiers/stalkDensity for strict wrap periodicity.
	stalkCols   int
	tierCount   int
	noiseFreqX  int
	noiseFreqY  int
	normalScale float64
	effMoss     float64
	palette     tthcPalette
}

type tthcPalette struct {
	baseA   [3]float64
	baseB   [3]float64
	accent  [3]float64
	crevice [3]float64
	aged    [3]float64
	mossA   [3]float64
	mossB   [3]float64
	twineA  [3]float64
	twineB  [3]float64
}

type tthcSample struct {
	albedo    [3]float64
	height    float64
	roughness float64
	ao        float64
	mossMask  float64
}

// GenerateTexThatch synthesizes a single seamless procedural thatch PBR map according to opts.Mode.
func GenerateTexThatch(opts TexThatchOptions) (*image.NRGBA, TexThatchReport, error) {
	p, err := tthcResolveParams(opts)
	if err != nil {
		return nil, TexThatchReport{}, err
	}
	wantAlbedo := p.mode == TexThatchModeAlbedo
	wantNormal := p.mode == TexThatchModeNormal
	wantRoughness := p.mode == TexThatchModeRoughness
	wantHeight := p.mode == TexThatchModeHeight
	wantAO := p.mode == TexThatchModeAO

	maps, report := tthcRender(p, wantAlbedo, wantNormal, wantRoughness, wantHeight, wantAO)
	return maps.Primary, report, nil
}

// GenerateTexThatchSet synthesizes the primary mode image plus any requested companion PBR maps
// (normal, roughness, height, ao) in a single evaluation pass.
func GenerateTexThatchSet(opts TexThatchOptions, wantNormal, wantRoughness, wantHeight, wantAO bool) (TexThatchMaps, TexThatchReport, error) {
	p, err := tthcResolveParams(opts)
	if err != nil {
		return TexThatchMaps{}, TexThatchReport{}, err
	}
	wantAlbedo := p.mode == TexThatchModeAlbedo
	if p.mode == TexThatchModeNormal {
		wantNormal = true
	}
	if p.mode == TexThatchModeRoughness {
		wantRoughness = true
	}
	if p.mode == TexThatchModeHeight {
		wantHeight = true
	}
	if p.mode == TexThatchModeAO {
		wantAO = true
	}
	maps, report := tthcRender(p, wantAlbedo, wantNormal, wantRoughness, wantHeight, wantAO)
	return maps, report, nil
}

// GenerateTexThatchFiles synthesizes seamless thatch textures and writes the primary PNG
// plus any requested companion PBR maps.
func GenerateTexThatchFiles(out TexThatchOutputs, opts TexThatchOptions) (TexThatchReport, error) {
	if strings.TrimSpace(out.Primary) == "" {
		return TexThatchReport{}, fmt.Errorf("media: primary output path is required")
	}
	wantNormal := strings.TrimSpace(out.Normal) != ""
	wantRoughness := strings.TrimSpace(out.Roughness) != ""
	wantHeight := strings.TrimSpace(out.Height) != ""
	wantAO := strings.TrimSpace(out.AO) != ""

	maps, report, err := GenerateTexThatchSet(opts, wantNormal, wantRoughness, wantHeight, wantAO)
	if err != nil {
		return TexThatchReport{}, err
	}

	if err := tthcWritePNGFile(out.Primary, maps.Primary); err != nil {
		return TexThatchReport{}, err
	}
	report.Output = out.Primary

	if wantNormal {
		if err := tthcWritePNGFile(out.Normal, maps.Normal); err != nil {
			return TexThatchReport{}, err
		}
		report.OutNormal = out.Normal
	}
	if wantRoughness {
		if err := tthcWritePNGFile(out.Roughness, maps.Roughness); err != nil {
			return TexThatchReport{}, err
		}
		report.OutRoughness = out.Roughness
	}
	if wantHeight {
		if err := tthcWritePNGFile(out.Height, maps.Height); err != nil {
			return TexThatchReport{}, err
		}
		report.OutHeight = out.Height
	}
	if wantAO {
		if err := tthcWritePNGFile(out.AO, maps.AO); err != nil {
			return TexThatchReport{}, err
		}
		report.OutAO = out.AO
	}
	return report, nil
}

func tthcWritePNGFile(path string, img *image.NRGBA) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(path, img)
}

func tthcResolveParams(opts TexThatchOptions) (tthcParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexThatchWidth
	}
	if w < MinTexThatchDim || w > MaxTexThatchDim {
		return tthcParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexThatchDim, MaxTexThatchDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexThatchHeight
	}
	if h < MinTexThatchDim || h > MaxTexThatchDim {
		return tthcParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexThatchDim, MaxTexThatchDim, h)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexThatchPreset
	}
	preset, err := ParseTexThatchPreset(string(preset))
	if err != nil {
		return tthcParams{}, fmt.Errorf("media: %w", err)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexThatchMode
	}
	mode, err = ParseTexThatchMode(string(mode))
	if err != nil {
		return tthcParams{}, fmt.Errorf("media: %w", err)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexThatchScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < MinTexThatchScale || scale > MaxTexThatchScale {
		return tthcParams{}, fmt.Errorf("media: scale must be between %g and %g, got %v", MinTexThatchScale, MaxTexThatchScale, scale)
	}

	tiers := opts.Tiers
	if tiers == 0 {
		tiers = DefaultTexThatchTiers
	}
	if tiers < MinTexThatchTiers || tiers > MaxTexThatchTiers {
		return tthcParams{}, fmt.Errorf("media: tiers must be between %d and %d, got %d", MinTexThatchTiers, MaxTexThatchTiers, tiers)
	}

	density := opts.StalkDensity
	if density == 0 {
		density = DefaultTexThatchStalkDensity
	}
	if math.IsNaN(density) || math.IsInf(density, 0) || density < MinTexThatchStalkDensity || density > MaxTexThatchStalkDensity {
		return tthcParams{}, fmt.Errorf("media: stalkDensity must be between %g and %g, got %v", MinTexThatchStalkDensity, MaxTexThatchStalkDensity, density)
	}

	weathering := opts.Weathering
	if !opts.WeatheringSet && weathering == 0 {
		weathering = DefaultTexThatchWeathering
	}
	if math.IsNaN(weathering) || math.IsInf(weathering, 0) || weathering < MinTexThatchWeathering || weathering > MaxTexThatchWeathering {
		return tthcParams{}, fmt.Errorf("media: weathering must be between %g and %g, got %v", MinTexThatchWeathering, MaxTexThatchWeathering, weathering)
	}

	moss := opts.MossAmount
	if !opts.MossAmountSet && moss == 0 {
		moss = DefaultTexThatchMossAmount
	}
	if math.IsNaN(moss) || math.IsInf(moss, 0) || moss < MinTexThatchMossAmount || moss > MaxTexThatchMossAmount {
		return tthcParams{}, fmt.Errorf("media: mossAmount must be between %g and %g, got %v", MinTexThatchMossAmount, MaxTexThatchMossAmount, moss)
	}

	// Compute integer periodic frequencies for seamless wrapping across all scales.
	tierCount := tthcClampInt(int(math.Round(float64(tiers)*scale)), 1, 128)
	baseCols := 44.0
	normalScale := 4.8
	effMoss := 0.0

	switch preset {
	case TexThatchPresetStraw:
		baseCols = 42.0
		normalScale = 5.2
		if moss > 0 {
			effMoss = tthcClamp01(moss * 0.35)
		}
	case TexThatchPresetPalm:
		baseCols = 6.0
		normalScale = 5.6
		if moss > 0 {
			effMoss = tthcClamp01(moss * 0.25)
		}
	case TexThatchPresetMossy:
		baseCols = 48.0
		normalScale = 5.0
		if moss > 0 {
			effMoss = tthcClamp01(math.Pow(moss, 0.55) * 1.15)
		}
	case TexThatchPresetKayabuki:
		baseCols = 68.0
		normalScale = 4.6
		if moss > 0 {
			effMoss = tthcClamp01(moss * 0.45)
		}
	case TexThatchPresetWoven:
		baseCols = 52.0
		normalScale = 4.9
		if moss > 0 {
			effMoss = tthcClamp01(moss * 0.20)
		}
	}

	stalkCols := tthcClampInt(int(math.Round(baseCols*density*scale)), 4, 256)
	noiseFreqX := tthcClampInt(int(math.Round(6.0*scale)), 2, 64)
	noiseFreqY := tthcClampInt(int(math.Round(6.0*scale)), 2, 64)

	return tthcParams{
		width:        w,
		height:       h,
		preset:       preset,
		mode:         mode,
		scale:        scale,
		tiers:        tiers,
		stalkDensity: density,
		weathering:   weathering,
		mossAmount:   moss,
		seed:         opts.Seed,
		stalkCols:    stalkCols,
		tierCount:    tierCount,
		noiseFreqX:   noiseFreqX,
		noiseFreqY:   noiseFreqY,
		normalScale:  normalScale,
		effMoss:      effMoss,
		palette:      tthcPresetPalette(preset),
	}, nil
}

func tthcPresetPalette(preset TexThatchPreset) tthcPalette {
	switch preset {
	case TexThatchPresetPalm:
		return tthcPalette{
			baseA:   [3]float64{0.73, 0.56, 0.34}, // warm sandy-brown palm frond
			baseB:   [3]float64{0.58, 0.41, 0.24}, // deeper sun-cured frond
			accent:  [3]float64{0.82, 0.67, 0.44}, // sunlit bleached leaflet rib
			crevice: [3]float64{0.19, 0.13, 0.07}, // deep frond under-shadow
			aged:    [3]float64{0.57, 0.50, 0.41}, // weathered dry palm grey-tan
			mossA:   [3]float64{0.31, 0.45, 0.20},
			mossB:   [3]float64{0.22, 0.33, 0.15},
			twineA:  [3]float64{0.42, 0.30, 0.18},
			twineB:  [3]float64{0.29, 0.20, 0.12},
		}
	case TexThatchPresetMossy:
		return tthcPalette{
			baseA:   [3]float64{0.49, 0.44, 0.37}, // aged village grey-brown reed
			baseB:   [3]float64{0.36, 0.32, 0.26}, // damp darkened reed
			accent:  [3]float64{0.59, 0.54, 0.45}, // dry weathered stalk highlight
			crevice: [3]float64{0.13, 0.12, 0.09}, // deep wet seam shadow
			aged:    [3]float64{0.43, 0.41, 0.38}, // silvered damp reed
			mossA:   [3]float64{0.30, 0.46, 0.19}, // lush damp green moss
			mossB:   [3]float64{0.19, 0.31, 0.13}, // deep forest moss
			twineA:  [3]float64{0.34, 0.27, 0.19},
			twineB:  [3]float64{0.23, 0.18, 0.12},
		}
	case TexThatchPresetKayabuki:
		return tthcPalette{
			baseA:   [3]float64{0.44, 0.42, 0.39}, // finely trimmed dark-silver mountain reed
			baseB:   [3]float64{0.31, 0.30, 0.28}, // smoked charcoal-taupe reed
			accent:  [3]float64{0.55, 0.53, 0.49}, // silvered reed sheen
			crevice: [3]float64{0.11, 0.11, 0.10}, // crisp dark horizontal tier shadow
			aged:    [3]float64{0.38, 0.38, 0.37}, // silver-ash mountain patina
			mossA:   [3]float64{0.26, 0.38, 0.19}, // subtle mountain moss
			mossB:   [3]float64{0.18, 0.27, 0.14},
			twineA:  [3]float64{0.28, 0.24, 0.19},
			twineB:  [3]float64{0.19, 0.16, 0.13},
		}
	case TexThatchPresetWoven:
		return tthcPalette{
			baseA:   [3]float64{0.72, 0.60, 0.39}, // dry rustic grass matting
			baseB:   [3]float64{0.58, 0.46, 0.29}, // toasted reed tone
			accent:  [3]float64{0.81, 0.70, 0.49}, // bright dry straw highlight
			crevice: [3]float64{0.21, 0.16, 0.09}, // compressed bind shadow
			aged:    [3]float64{0.58, 0.53, 0.44}, // sun-faded grass
			mossA:   [3]float64{0.32, 0.44, 0.21},
			mossB:   [3]float64{0.22, 0.32, 0.15},
			twineA:  [3]float64{0.44, 0.31, 0.19}, // twisted hemp/jute twine
			twineB:  [3]float64{0.28, 0.19, 0.11}, // twine groove shadow
		}
	default: // TexThatchPresetStraw
		return tthcPalette{
			baseA:   [3]float64{0.79, 0.63, 0.31}, // golden-ochre wheat straw
			baseB:   [3]float64{0.64, 0.47, 0.21}, // warm amber straw
			accent:  [3]float64{0.88, 0.74, 0.42}, // bright sun-kissed wheat stalk
			crevice: [3]float64{0.20, 0.14, 0.06}, // deep bundle course shadow
			aged:    [3]float64{0.58, 0.52, 0.41}, // weathered straw grey-gold
			mossA:   [3]float64{0.32, 0.46, 0.20},
			mossB:   [3]float64{0.22, 0.34, 0.14},
			twineA:  [3]float64{0.42, 0.31, 0.18},
			twineB:  [3]float64{0.29, 0.20, 0.11},
		}
	}
}

func tthcRender(p tthcParams, wantAlbedo, wantNormal, wantRoughness, wantHeight, wantAO bool) (TexThatchMaps, TexThatchReport) {
	rect := image.Rect(0, 0, p.width, p.height)
	var maps TexThatchMaps
	if wantAlbedo {
		maps.Albedo = image.NewNRGBA(rect)
	}
	if wantNormal {
		maps.Normal = image.NewNRGBA(rect)
	}
	if wantRoughness {
		maps.Roughness = image.NewNRGBA(rect)
	}
	if wantHeight {
		maps.Height = image.NewNRGBA(rect)
	}
	if wantAO {
		maps.AO = image.NewNRGBA(rect)
	}

	nPx := p.width * p.height
	heightBuf := make([]float64, nPx)
	aoBuf := make([]float64, nPx)

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)
	mossSum := 0.0
	roughSum := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * p.width
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := tthcEval(p, u, v)

			heightBuf[rowOff+x] = s.height
			aoBuf[rowOff+x] = s.ao
			mossSum += s.mossMask
			roughSum += s.roughness

			if maps.Albedo != nil {
				o := y*maps.Albedo.Stride + x*4
				maps.Albedo.Pix[o+0] = tthcQuantizeU8(s.albedo[0])
				maps.Albedo.Pix[o+1] = tthcQuantizeU8(s.albedo[1])
				maps.Albedo.Pix[o+2] = tthcQuantizeU8(s.albedo[2])
				maps.Albedo.Pix[o+3] = 255
			}
			if maps.Roughness != nil {
				g := tthcQuantizeU8(s.roughness)
				o := y*maps.Roughness.Stride + x*4
				maps.Roughness.Pix[o+0] = g
				maps.Roughness.Pix[o+1] = g
				maps.Roughness.Pix[o+2] = g
				maps.Roughness.Pix[o+3] = 255
			}
			if maps.Height != nil {
				g := tthcQuantizeU8(s.height)
				o := y*maps.Height.Stride + x*4
				maps.Height.Pix[o+0] = g
				maps.Height.Pix[o+1] = g
				maps.Height.Pix[o+2] = g
				maps.Height.Pix[o+3] = 255
			}
		}
	}

	// Refine AO with wrapped height-field cavity occlusion so crevices and stepped tiers
	// receive physically consistent multi-scale ambient darkening with zero border seams.
	aoSum := 0.0
	r1 := tthcClampInt(int(math.Round(float64(tthcMinInt(p.width, p.height))/64.0)), 1, 6)
	r2 := r1 * 2
	for y := range p.height {
		yM1 := tthcMod(y-r1, p.height) * p.width
		yP1 := tthcMod(y+r1, p.height) * p.width
		yM2 := tthcMod(y-r2, p.height) * p.width
		yP2 := tthcMod(y+r2, p.height) * p.width
		y0 := y * p.width
		for x := range p.width {
			xM1 := tthcMod(x-r1, p.width)
			xP1 := tthcMod(x+r1, p.width)
			xM2 := tthcMod(x-r2, p.width)
			xP2 := tthcMod(x+r2, p.width)

			hc := heightBuf[y0+x]
			avgNear := 0.25 * (heightBuf[y0+xM1] + heightBuf[y0+xP1] + heightBuf[yM1+x] + heightBuf[yP1+x])
			avgFar := 0.25 * (heightBuf[y0+xM2] + heightBuf[y0+xP2] + heightBuf[yM2+x] + heightBuf[yP2+x])
			cavity := math.Max(0.0, avgNear-hc)*0.9 + math.Max(0.0, avgFar-hc)*0.65
			finalAO := tthcClamp01(aoBuf[y0+x] * (1.0 - tthcClamp01(cavity*1.35)*0.55))
			aoBuf[y0+x] = finalAO
			aoSum += finalAO

			if maps.AO != nil {
				g := tthcQuantizeU8(finalAO)
				o := y*maps.AO.Stride + x*4
				maps.AO.Pix[o+0] = g
				maps.AO.Pix[o+1] = g
				maps.AO.Pix[o+2] = g
				maps.AO.Pix[o+3] = 255
			}
		}
	}

	// Synthesize wrapped tangent-space normal map from the continuous height buffer (OpenGL +Y up).
	if maps.Normal != nil {
		strength := p.normalScale * (float64(tthcMinInt(p.width, p.height)) / 512.0)
		if strength < 1.2 {
			strength = 1.2
		}
		for y := range p.height {
			ym := tthcMod(y-1, p.height) * p.width
			y0 := y * p.width
			yp := tthcMod(y+1, p.height) * p.width
			for x := range p.width {
				xm := tthcMod(x-1, p.width)
				xp := tthcMod(x+1, p.width)

				// Wrapped 3x3 Sobel filter for smooth, seam-free gradients.
				tl := heightBuf[ym+xm]
				tc := heightBuf[ym+x]
				tr := heightBuf[ym+xp]
				ml := heightBuf[y0+xm]
				mr := heightBuf[y0+xp]
				bl := heightBuf[yp+xm]
				bc := heightBuf[yp+x]
				br := heightBuf[yp+xp]

				dx := ((tr + 2.0*mr + br) - (tl + 2.0*ml + bl)) * 0.25
				dy := ((bl + 2.0*bc + br) - (tl + 2.0*tc + tr)) * 0.25

				nx := -dx * strength
				ny := dy * strength
				nz := 1.0
				invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
				nx *= invLen
				ny *= invLen
				nz *= invLen

				o := y*maps.Normal.Stride + x*4
				maps.Normal.Pix[o+0] = tthcQuantizeU8(nx*0.5 + 0.5)
				maps.Normal.Pix[o+1] = tthcQuantizeU8(ny*0.5 + 0.5)
				maps.Normal.Pix[o+2] = tthcQuantizeU8(nz*0.5 + 0.5)
				maps.Normal.Pix[o+3] = 255
			}
		}
	}

	switch p.mode {
	case TexThatchModeNormal:
		maps.Primary = maps.Normal
	case TexThatchModeRoughness:
		maps.Primary = maps.Roughness
	case TexThatchModeHeight:
		maps.Primary = maps.Height
	case TexThatchModeAO:
		maps.Primary = maps.AO
	default:
		maps.Primary = maps.Albedo
	}

	totalPx := float64(nPx)
	meanLuma := tthcMeanLuma(maps.Primary)
	hSeam, vSeam := tthcSeamMAE(maps.Primary)

	report := TexThatchReport{
		Width:            p.width,
		Height:           p.height,
		Preset:           string(p.preset),
		Mode:             string(p.mode),
		Scale:            p.scale,
		Tiers:            p.tiers,
		StalkDensity:     p.stalkDensity,
		Weathering:       p.weathering,
		MossAmount:       p.mossAmount,
		Seed:             p.seed,
		MossCoverage:     tthcRound6(mossSum / totalPx),
		MeanLuminance:    tthcRound6(meanLuma),
		MeanRoughness:    tthcRound6(roughSum / totalPx),
		MeanAO:           tthcRound6(aoSum / totalPx),
		SeamlessEdgeDiff: tthcRound6(0.5 * (hSeam + vSeam)),
	}
	return maps, report
}

func tthcEval(p tthcParams, u, v float64) tthcSample {
	u -= math.Floor(u)
	v -= math.Floor(v)

	switch p.preset {
	case TexThatchPresetPalm:
		return tthcEvalPalm(p, u, v)
	case TexThatchPresetWoven:
		return tthcEvalWoven(p, u, v)
	default:
		return tthcEvalLayeredReed(p, u, v)
	}
}

// tthcEvalLayeredReed synthesizes straw, mossy, and kayabuki layered horizontal-tier thatch.
func tthcEvalLayeredReed(p tthcParams, u, v float64) tthcSample {
	// Organic eave wave along U; kayabuki is finely sheared and straight, mossy is most irregular.
	eaveAmp := 0.085
	splayAmt := 0.18
	crispness := 0.16
	if p.preset == TexThatchPresetKayabuki {
		eaveAmp = 0.025
		splayAmt = 0.06
		crispness = 0.09
	} else if p.preset == TexThatchPresetMossy {
		eaveAmp = 0.115
		splayAmt = 0.22
		crispness = 0.19
	}

	eaveWarp := tthcPeriodicFBM(u, v, p.noiseFreqX, p.tierCount, 3, p.seed+101) * eaveAmp
	// Half-tier phase offset keeps horizontal course steps away from the v=0/v=1 tile seam.
	fy := v*float64(p.tierCount) + 0.5 + eaveWarp
	tierRaw := int(math.Floor(fy))
	tierIdx := tthcMod(tierRaw, p.tierCount)
	tierV := fy - float64(tierRaw) // 0 at top under overhanging course, 1 at sheared bottom eave

	// Stepped overlap height ramp: lower eaves protrude outward, upper edge tucks under previous course.
	tierSlope := 0.30 + 0.42*math.Pow(tierV, 0.72)
	// Deep shadow trough directly beneath the overhanging eave of the upper tier.
	eaveShadow := tthcSmoothstep(0.0, crispness, tierV)
	// Crisp sheared butt-end edge right at the bottom lip of the course.
	buttLip := 1.0 - 0.24*tthcSmoothstep(0.92, 1.0, tierV)

	// Evaluate 3 stacked overlapping layers of individual stalks/reeds.
	bestH := 0.0
	bestTone := 0.5
	bestEdge := 0.0
	bestRib := 0.5

	for layer := range 3 {
		cols := p.stalkCols + layer*7
		layerSeed := p.seed + int64(layer)*10007 + int64(tierIdx)*313
		// Slight horizontal stagger per tier and layer.
		tierShift := tthcHash2F(tierIdx, layer, p.seed+409)
		// Subtle organic splay/sway down the stalk length.
		sway := tthcPeriodicFBM(u, v, p.noiseFreqX*2, p.tierCount*2, 2, p.seed+int64(layer)*2029) * splayAmt / float64(cols)
		fx := (u + tierShift + sway) * float64(cols)
		colRaw := int(math.Floor(fx))

		// Check neighbor stalks (-1, 0, +1) so tilted stalks overlap smoothly without clipping.
		for dc := -1; dc <= 1; dc++ {
			cRaw := colRaw + dc
			cMod := tthcMod(cRaw, cols)
			rTilt := (tthcHash2F(cMod, tierIdx, layerSeed+17) - 0.5) * splayAmt * 2.2
			rOff := (tthcHash2F(cMod, tierIdx, layerSeed+53) - 0.5) * 0.35
			rWidth := 0.42 + 0.24*tthcHash2F(cMod, tierIdx, layerSeed+97)
			rElev := 0.55 + 0.45*tthcHash2F(cMod, tierIdx, layerSeed+131)
			rTone := tthcHash2F(cMod, tierIdx, layerSeed+193)
			rLen := 0.72 + 0.35*tthcHash2F(cMod, tierIdx, layerSeed+241)

			// Stalk local lateral coordinate relative to stalk centerline.
			center := float64(cRaw) + 0.5 + rOff + rTilt*(tierV-0.5)
			dist := math.Abs(fx-center) / rWidth
			if dist >= 1.0 {
				continue
			}

			// Stalks occasionally terminate slightly before the eave edge for frayed organic depth.
			lenMask := 1.0 - tthcSmoothstep(rLen-0.08, rLen+0.02, tierV)
			if p.preset == TexThatchPresetKayabuki {
				lenMask = 1.0 // cleanly trimmed Japanese mountain reed
			}

			// Cylindrical stalk cross-section.
			cyl := math.Sqrt(math.Max(0.0, 1.0-dist*dist))
			// Subtle internode ring along wheat straw stalks.
			nodeBump := 0.0
			if p.preset == TexThatchPresetStraw {
				nodePhase := math.Mod(tierV*2.4+tthcHash2F(cMod, tierIdx, layerSeed+311), 1.0)
				if math.Abs(nodePhase-0.5) < 0.05 {
					nodeBump = 0.06 * (1.0 - math.Abs(nodePhase-0.5)/0.05)
				}
			}

			layerWeight := 0.68 + 0.16*float64(layer)
			stalkH := (cyl*0.48+0.52)*rElev*layerWeight*(0.25+0.75*lenMask) + nodeBump
			if stalkH > bestH {
				bestH = stalkH
				bestTone = rTone
				bestEdge = cyl
				bestRib = 0.5 + 0.5*math.Sin(dist*math.Pi*2.0)
			}
		}
	}

	// Fine longitudinal fibrous grain along each stalk.
	fiberGrain := tthcPeriodicFBM(u, v, tthcClampInt(p.stalkCols*2, 16, 256), p.tierCount*4, 2, p.seed+7717)
	// Macro weathering streaks running downward with rain runoff.
	rainStreak := tthcPeriodicFBM(u, v, p.noiseFreqX*2, tthcClampInt(p.noiseFreqY/2, 2, 32), 3, p.seed+9103)
	weatherNoise := tthcClamp01(0.5 + 0.5*rainStreak)

	// Combine tier slope, stalk profile, and fine fiber height.
	heightVal := tthcClamp01((tierSlope*0.58 + bestH*0.42 + fiberGrain*0.035) * buttLip * (0.45 + 0.55*eaveShadow))

	// Base reed/straw color blend.
	pal := p.palette
	rgb := tthcLerpRGB(pal.baseB, pal.baseA, tthcClamp01(bestTone*0.85+0.15*bestEdge))
	// Sunlit highlight on raised stalk ridges.
	highlight := tthcSmoothstep(0.62, 0.95, bestEdge) * (0.35 + 0.25*bestRib) * eaveShadow
	rgb = tthcLerpRGB(rgb, pal.accent, highlight*0.45)

	// Weathering: sun-bleaching/graying + dark rain-runoff streaks.
	if p.weathering > 0 {
		bleach := tthcClamp01(p.weathering * (0.45 + 0.55*weatherNoise))
		rgb = tthcLerpRGB(rgb, pal.aged, bleach*0.72)
		stain := tthcSmoothstep(0.55, 0.95, 1.0-weatherNoise) * p.weathering * 0.28
		rgb = tthcLerpRGB(rgb, pal.crevice, stain)
	}

	// Intrinsic ambient occlusion in stalk crevices and beneath tier overhangs.
	stalkAO := tthcLerp(0.42, 1.0, tthcSmoothstep(0.05, 0.65, bestEdge))
	tierAO := tthcLerp(0.24, 1.0, eaveShadow)
	aoVal := tthcClamp01(stalkAO * tierAO * (0.88 + 0.12*buttLip))

	// Crevice darkening in albedo.
	creviceFactor := 1.0 - aoVal
	rgb = tthcLerpRGB(rgb, pal.crevice, tthcClamp01(creviceFactor*0.78))

	// Roughness for dry stalks vs weathered/crevice zones.
	baseRough := 0.76
	if p.preset == TexThatchPresetMossy {
		baseRough = 0.82
	} else if p.preset == TexThatchPresetKayabuki {
		baseRough = 0.80
	}
	roughVal := tthcClamp01(baseRough + 0.12*(1.0-bestEdge) + 0.08*p.weathering - 0.06*highlight + 0.04*fiberGrain)

	// Moss colonization concentrated along damp horizontal tier seams and shaded crevices.
	mossMask := 0.0
	if p.effMoss > 0 {
		seamBias := 1.0 - tthcSmoothstep(0.0, 0.58, tierV)
		mossClump := 0.5 + 0.5*tthcPeriodicFBM(u, v, p.noiseFreqX*2, p.noiseFreqY*2, 3, p.seed+14207)
		mossDetail := 0.5 + 0.5*tthcPeriodicFBM(u, v, p.noiseFreqX*5, p.noiseFreqY*5, 2, p.seed+16381)
		mossScore := mossClump*0.65 + seamBias*0.45 + (1.0-aoVal)*0.20 + mossDetail*0.15
		thresh := 1.18 - p.effMoss*0.92
		mossMask = tthcSmoothstep(thresh-0.14, thresh+0.14, mossScore)
		if mossMask > 0 {
			mossRGB := tthcLerpRGB(pal.mossB, pal.mossA, tthcClamp01(mossDetail*0.85+0.15*eaveShadow))
			rgb = tthcLerpRGB(rgb, mossRGB, mossMask*0.92)
			roughVal = tthcLerp(roughVal, 0.90+0.06*(1.0-mossDetail), mossMask)
			heightVal = tthcClamp01(heightVal + mossMask*(0.055+0.04*mossDetail))
			aoVal = tthcLerp(aoVal, tthcClamp01(aoVal*0.92+0.08), mossMask*0.5)
		}
	}

	return tthcSample{
		albedo:    tthcClampRGB(rgb),
		height:    heightVal,
		roughness: tthcClamp01(roughVal),
		ao:        aoVal,
		mossMask:  mossMask,
	}
}

// tthcEvalPalm synthesizes overlapping dried tropical palm fronds with fanned leaflet ribs.
func tthcEvalPalm(p tthcParams, u, v float64) tthcSample {
	frondCols := tthcClampInt(p.stalkCols, 2, 48)
	frondRows := p.tierCount

	// Half-row offset keeps frond tier transitions off the v=0/v=1 tile seam.
	fy := v*float64(frondRows) + 0.5
	rowRaw := int(math.Floor(fy))

	bestH := 0.0
	bestTone := 0.5
	bestRib := 0.0
	bestMidrib := 0.0
	bestEaveShadow := 1.0
	bestTierV := 0.5

	// Evaluate current and upper-neighboring staggered palm frond courses.
	for dr := -1; dr <= 0; dr++ {
		rRaw := rowRaw + dr
		rMod := tthcMod(rRaw, frondRows)
		localV := fy - float64(rRaw) // 0..1 for primary course, 1..1.35 overhang from upper course
		if localV < 0 || localV > 1.32 {
			continue
		}

		stagger := 0.5 * float64(rMod%2)
		fx := u*float64(frondCols) + stagger
		colRaw := int(math.Floor(fx))

		for dc := -1; dc <= 1; dc++ {
			cRaw := colRaw + dc
			cMod := tthcMod(cRaw, frondCols)

			rOffX := (tthcHash2F(cMod, rMod, p.seed+31) - 0.5) * 0.22
			rTilt := (tthcHash2F(cMod, rMod, p.seed+73) - 0.5) * 0.24
			rTone := tthcHash2F(cMod, rMod, p.seed+127)
			rElev := 0.72 + 0.28*tthcHash2F(cMod, rMod, p.seed+181)
			rFan := 0.85 + 0.30*tthcHash2F(cMod, rMod, p.seed+233)

			// Frond local coordinates: lx in [-1, 1] across frond width, ly in [0, 1.32] down length.
			lx := (fx - (float64(cRaw) + 0.5 + rOffX)) + rTilt*(localV-0.5)
			ly := localV

			// Frond silhouette widens gracefully then tapers into serrated leaflet tips.
			halfWidth := (0.48 + 0.28*math.Sin(tthcClamp01(ly/1.25)*math.Pi)) * rFan
			if math.Abs(lx) > halfWidth {
				continue
			}

			// Fanned V-shaped leaflet ribs radiating outward and downward from the central rachis.
			leafCount := 9.0 + 7.0*p.stalkDensity
			fanCoord := ly*leafCount - math.Abs(lx)*leafCount*0.62
			leafPhase := fanCoord - math.Floor(fanCoord)
			// Individual leaflet rounded cross-section + narrow gap between adjacent leaflets.
			leafCross := math.Sin(leafPhase * math.Pi)
			leafletRidge := math.Pow(math.Max(0.0, leafCross), 0.55)

			// Serrated outer edge where leaflet tips terminate.
			tipNoise := 0.10 * math.Sin(fanCoord*2.0*math.Pi)
			edgeDist := (halfWidth - math.Abs(lx)) / halfWidth
			edgeMask := tthcSmoothstep(0.0, 0.14, edgeDist+tipNoise*0.35)
			bottomMask := 1.0 - tthcSmoothstep(1.06+tipNoise, 1.28+tipNoise, ly)
			mask := edgeMask * bottomMask
			if mask <= 0.001 {
				continue
			}

			// Central woody rachis (spine) down lx == 0.
			midrib := 1.0 - tthcSmoothstep(0.02, 0.11, math.Abs(lx))

			// Height increases toward the lower frond tip (shingled overlap) and along midrib/leaflets.
			courseBias := 0.0
			if dr == -1 {
				courseBias = 0.18 // upper overhanging frond sits above the lower course
			}
			frondH := (0.35 + 0.34*tthcClamp01(ly) + 0.20*leafletRidge + 0.14*midrib + courseBias) * rElev * mask

			if frondH > bestH {
				bestH = frondH
				bestTone = rTone
				bestRib = leafletRidge
				bestMidrib = midrib
				bestTierV = tthcClamp01(ly)
				bestEaveShadow = tthcSmoothstep(0.0, 0.22, ly)
			}
		}
	}

	grain := tthcPeriodicFBM(u, v, frondCols*8, frondRows*8, 2, p.seed+5501)
	weatherNoise := 0.5 + 0.5*tthcPeriodicFBM(u, v, p.noiseFreqX*2, p.noiseFreqY*2, 3, p.seed+6133)

	heightVal := tthcClamp01(bestH*0.85 + 0.10 + grain*0.03)
	pal := p.palette

	rgb := tthcLerpRGB(pal.baseB, pal.baseA, tthcClamp01(bestTone*0.75+0.25*bestRib))
	rgb = tthcLerpRGB(rgb, pal.accent, tthcClamp01(bestMidrib*0.55+tthcSmoothstep(0.7, 1.0, bestRib)*0.25))

	if p.weathering > 0 {
		bleach := tthcClamp01(p.weathering * (0.45 + 0.55*weatherNoise))
		rgb = tthcLerpRGB(rgb, pal.aged, bleach*0.70)
	}

	aoVal := tthcClamp01((0.35 + 0.65*bestEaveShadow) * (0.55 + 0.45*bestRib) * (0.5 + 0.5*tthcSmoothstep(0.08, 0.45, bestH)))
	rgb = tthcLerpRGB(rgb, pal.crevice, tthcClamp01((1.0-aoVal)*0.72))

	roughVal := tthcClamp01(0.66 - 0.12*bestMidrib + 0.14*(1.0-bestRib) + 0.12*p.weathering + 0.04*grain)

	mossMask := 0.0
	if p.effMoss > 0 {
		seamBias := 1.0 - tthcSmoothstep(0.0, 0.45, bestTierV)
		mossClump := 0.5 + 0.5*tthcPeriodicFBM(u, v, p.noiseFreqX*2, p.noiseFreqY*2, 3, p.seed+11497)
		mossScore := mossClump*0.65 + seamBias*0.42 + (1.0-aoVal)*0.22
		thresh := 1.20 - p.effMoss*0.92
		mossMask = tthcSmoothstep(thresh-0.14, thresh+0.14, mossScore)
		if mossMask > 0 {
			mossRGB := tthcLerpRGB(pal.mossB, pal.mossA, mossClump)
			rgb = tthcLerpRGB(rgb, mossRGB, mossMask*0.88)
			roughVal = tthcLerp(roughVal, 0.91, mossMask)
			heightVal = tthcClamp01(heightVal + mossMask*0.045)
		}
	}

	return tthcSample{
		albedo:    tthcClampRGB(rgb),
		height:    heightVal,
		roughness: tthcClamp01(roughVal),
		ao:        aoVal,
		mossMask:  mossMask,
	}
}

// tthcEvalWoven synthesizes tightly bound rustic dry-grass/reed matting with horizontal twine lashing bands.
func tthcEvalWoven(p tthcParams, u, v float64) tthcSample {
	cols := p.stalkCols
	bands := p.tierCount

	// Vertical reed bundle columns with gentle organic weave undulation.
	sway := tthcPeriodicFBM(u, v, p.noiseFreqX*2, bands*2, 2, p.seed+809) * 0.22 / float64(cols)
	fx := (u + sway) * float64(cols)
	colRaw := int(math.Floor(fx))
	colIdx := tthcMod(colRaw, cols)
	lx := (fx - float64(colRaw)) - 0.5 // [-0.5, 0.5]

	reedTone := tthcHash2F(colIdx, 0, p.seed+113)
	reedElev := 0.80 + 0.20*tthcHash2F(colIdx, 1, p.seed+227)
	reedCyl := math.Sqrt(math.Max(0.0, 1.0-math.Min(1.0, (lx*2.0)*(lx*2.0))))

	// Secondary fine split-reed striations.
	fineFiber := tthcPeriodicFBM(u, v, tthcClampInt(cols*3, 16, 256), bands*4, 2, p.seed+3313)

	// Horizontal twine lashing bands (half-band offset keeps bands away from v=0/v=1 seam).
	fy := v*float64(bands) + 0.5
	bandRaw := int(math.Floor(fy))
	bandIdx := tthcMod(bandRaw, bands)
	by := (fy - float64(bandRaw)) - 0.5 // [-0.5, 0.5], band centered at 0

	// Subtle vertical wobble of hand-tied twine.
	bandWobble := tthcPeriodicFBM(u, float64(bandIdx)/float64(bands), p.noiseFreqX*2, bands, 2, p.seed+4409) * 0.025
	distBand := math.Abs(by + bandWobble)
	bandHalfW := 0.095
	twineMask := 1.0 - tthcSmoothstep(bandHalfW*0.78, bandHalfW*1.12, distBand)
	// Pinch compression trough immediately above and below each twine lashing band.
	pinchShadow := tthcSmoothstep(bandHalfW, bandHalfW*2.2, distBand)

	// Twisted braided cord profile along the horizontal twine band.
	twineCyl := 0.0
	twistStrand := 0.5
	if twineMask > 0 {
		tNorm := tthcClamp01(distBand / (bandHalfW * 1.12))
		twineCyl = math.Sqrt(math.Max(0.0, 1.0-tNorm*tNorm))
		// Diagonal rope ply twists wrapping strictly periodically around U.
		twistFreq := float64(tthcClampInt(cols/2, 8, 96))
		twistPhase := u*twistFreq*2.0*math.Pi + (by+bandWobble)*18.0
		twistStrand = 0.5 + 0.5*math.Sin(twistPhase)
	}

	// Reed height dips slightly under twine compression, while twine rises cleanly over reeds.
	reedH := (0.34+0.36*reedCyl)*reedElev*(0.72+0.28*pinchShadow) + fineFiber*0.03
	twineH := 0.68 + 0.24*twineCyl + 0.07*twistStrand
	heightVal := tthcClamp01(tthcLerp(reedH, twineH, twineMask))

	pal := p.palette
	reedRGB := tthcLerpRGB(pal.baseB, pal.baseA, tthcClamp01(reedTone*0.75+0.25*reedCyl))
	reedRGB = tthcLerpRGB(reedRGB, pal.accent, tthcSmoothstep(0.65, 1.0, reedCyl)*0.32)

	twineRGB := tthcLerpRGB(pal.twineB, pal.twineA, tthcClamp01(twistStrand*0.75+0.25*twineCyl))

	rgb := tthcLerpRGB(reedRGB, twineRGB, twineMask)

	weatherNoise := 0.5 + 0.5*tthcPeriodicFBM(u, v, p.noiseFreqX*2, p.noiseFreqY*2, 3, p.seed+5903)
	if p.weathering > 0 {
		bleach := tthcClamp01(p.weathering * (0.40 + 0.60*weatherNoise))
		rgb = tthcLerpRGB(rgb, pal.aged, bleach*0.65)
	}

	reedAO := (0.45 + 0.55*reedCyl) * (0.58 + 0.42*pinchShadow)
	twineAO := 0.72 + 0.28*twineCyl*(0.6+0.4*twistStrand)
	aoVal := tthcClamp01(tthcLerp(reedAO, twineAO, twineMask))
	rgb = tthcLerpRGB(rgb, pal.crevice, tthcClamp01((1.0-aoVal)*0.68))

	reedRough := 0.76 + 0.12*(1.0-reedCyl) + 0.08*p.weathering + 0.03*fineFiber
	twineRough := 0.87 + 0.08*(1.0-twistStrand)
	roughVal := tthcClamp01(tthcLerp(reedRough, twineRough, twineMask))

	mossMask := 0.0
	if p.effMoss > 0 {
		bandBias := 1.0 - pinchShadow
		mossClump := 0.5 + 0.5*tthcPeriodicFBM(u, v, p.noiseFreqX*2, p.noiseFreqY*2, 3, p.seed+13109)
		mossScore := mossClump*0.68 + bandBias*0.35 + (1.0-aoVal)*0.18
		thresh := 1.22 - p.effMoss*0.92
		mossMask = tthcSmoothstep(thresh-0.14, thresh+0.14, mossScore)
		if mossMask > 0 {
			mossRGB := tthcLerpRGB(pal.mossB, pal.mossA, mossClump)
			rgb = tthcLerpRGB(rgb, mossRGB, mossMask*0.86)
			roughVal = tthcLerp(roughVal, 0.92, mossMask)
			heightVal = tthcClamp01(heightVal + mossMask*0.04)
		}
	}

	return tthcSample{
		albedo:    tthcClampRGB(rgb),
		height:    heightVal,
		roughness: tthcClamp01(roughVal),
		ao:        aoVal,
		mossMask:  mossMask,
	}
}

// tthcPeriodicFBM evaluates strictly periodic 2D value-noise FBM on [0, 1)^2 in [-1, 1].
func tthcPeriodicFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	fx := freqX
	fy := freqY
	if fx < 1 {
		fx = 1
	}
	if fy < 1 {
		fy = 1
	}
	for i := range octaves {
		sum += amp * (2.0*tthcPeriodicNoise(u, v, fx, fy, seed+int64(i)*65537) - 1.0)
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

func tthcPeriodicNoise(u, v float64, periodX, periodY int, seed int64) float64 {
	x := u * float64(periodX)
	y := v * float64(periodY)
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)
	ux := fx * fx * (3.0 - 2.0*fx)
	uy := fy * fy * (3.0 - 2.0*fy)

	ix0 := tthcMod(x0, periodX)
	ix1 := tthcMod(x0+1, periodX)
	iy0 := tthcMod(y0, periodY)
	iy1 := tthcMod(y0+1, periodY)

	n00 := tthcHash2F(ix0, iy0, seed)
	n10 := tthcHash2F(ix1, iy0, seed)
	n01 := tthcHash2F(ix0, iy1, seed)
	n11 := tthcHash2F(ix1, iy1, seed)

	nx0 := tthcLerp(n00, n10, ux)
	nx1 := tthcLerp(n01, n11, ux)
	return tthcLerp(nx0, nx1, uy)
}

func tthcHash2F(x, y int, seed int64) float64 {
	h := uint64(x)*0x9E3779B185EBCA87 ^ uint64(y)*0xC2B2AE3D27D4EB4F ^ uint64(seed)*0x165667B19E3779F9
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tthcMeanLuma(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return 0
	}
	sum := 0.0
	for y := range h {
		row := y * img.Stride
		for x := range w {
			o := row + x*4
			r := float64(img.Pix[o+0])
			g := float64(img.Pix[o+1])
			bl := float64(img.Pix[o+2])
			sum += (0.2126*r + 0.7152*g + 0.0722*bl) / 255.0
		}
	}
	return sum / float64(w*h)
}

func tthcSeamMAE(img *image.NRGBA) (float64, float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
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
	vSum := 0.0
	topRow := 0
	botRow := (h - 1) * img.Stride
	for x := range w {
		oT := topRow + x*4
		oB := botRow + x*4
		vSum += math.Abs(float64(img.Pix[oT+0])-float64(img.Pix[oB+0])) +
			math.Abs(float64(img.Pix[oT+1])-float64(img.Pix[oB+1])) +
			math.Abs(float64(img.Pix[oT+2])-float64(img.Pix[oB+2]))
	}
	return hSum / (float64(h) * 3.0 * 255.0), vSum / (float64(w) * 3.0 * 255.0)
}

func tthcSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := tthcClamp01((x - e0) / (e1 - e0))
	return t * t * (3.0 - 2.0*t)
}

func tthcLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tthcLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tthcClampRGB(c [3]float64) [3]float64 {
	return [3]float64{
		tthcClamp01(c[0]),
		tthcClamp01(c[1]),
		tthcClamp01(c[2]),
	}
}

func tthcClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tthcClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tthcMinInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func tthcMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tthcQuantizeU8(v float64) uint8 {
	v = tthcClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tthcRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
