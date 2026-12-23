package mediatexmagic

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexHoundstoothPreset names a procedural woven houndstooth fabric preset.
type TexHoundstoothPreset string

const (
	TexHoundstoothClassic    TexHoundstoothPreset = "classic"
	TexHoundstoothTweed      TexHoundstoothPreset = "tweed"
	TexHoundstoothPuppytooth TexHoundstoothPreset = "puppytooth"
	TexHoundstoothGlencheck  TexHoundstoothPreset = "glencheck"
	TexHoundstoothUpholstery TexHoundstoothPreset = "upholstery"
)

// TexHoundstoothMode names the primary output PBR channel rendered by texhoundstooth.
type TexHoundstoothMode string

const (
	TexHoundstoothAlbedo    TexHoundstoothMode = "albedo"
	TexHoundstoothNormal    TexHoundstoothMode = "normal"
	TexHoundstoothRoughness TexHoundstoothMode = "roughness"
	TexHoundstoothHeight    TexHoundstoothMode = "height"
	TexHoundstoothAO        TexHoundstoothMode = "ao"
)

const (
	DefaultTexHoundstoothWidth       = 512
	DefaultTexHoundstoothHeight      = 512
	MinTexHoundstoothDim             = 1
	MaxTexHoundstoothDim             = 4096
	DefaultTexHoundstoothPreset      = TexHoundstoothClassic
	DefaultTexHoundstoothMode        = TexHoundstoothAlbedo
	DefaultTexHoundstoothScale       = 4
	MinTexHoundstoothScale           = 1
	MaxTexHoundstoothScale           = 32
	DefaultTexHoundstoothThreadCount = 8
	MinTexHoundstoothThreadCount     = 4
	MaxTexHoundstoothThreadCount     = 32
	DefaultTexHoundstoothWeaveDepth  = 0.55
	MinTexHoundstoothWeaveDepth      = 0.0
	MaxTexHoundstoothWeaveDepth      = 1.0
	DefaultTexHoundstoothFuzz        = 0.35
	MinTexHoundstoothFuzz            = 0.0
	MaxTexHoundstoothFuzz            = 1.0
	DefaultTexHoundstoothWear        = 0.15
	MinTexHoundstoothWear            = 0.0
	MaxTexHoundstoothWear            = 1.0
	DefaultTexHoundstoothSeed        = int64(1)
)

// ListTexHoundstoothPresets returns all supported houndstooth presets in canonical order.
func ListTexHoundstoothPresets() []string {
	return []string{
		string(TexHoundstoothClassic),
		string(TexHoundstoothTweed),
		string(TexHoundstoothPuppytooth),
		string(TexHoundstoothGlencheck),
		string(TexHoundstoothUpholstery),
	}
}

// ParseTexHoundstoothPreset validates and normalizes a houndstooth preset name.
func ParseTexHoundstoothPreset(raw string) (TexHoundstoothPreset, error) {
	p := TexHoundstoothPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexHoundstoothClassic, TexHoundstoothTweed, TexHoundstoothPuppytooth, TexHoundstoothGlencheck, TexHoundstoothUpholstery:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex houndstooth preset %q (want %s)", raw, strings.Join(ListTexHoundstoothPresets(), ", "))
	}
}

// ListTexHoundstoothModes returns all supported houndstooth output PBR modes in canonical order.
func ListTexHoundstoothModes() []string {
	return []string{
		string(TexHoundstoothAlbedo),
		string(TexHoundstoothNormal),
		string(TexHoundstoothRoughness),
		string(TexHoundstoothHeight),
		string(TexHoundstoothAO),
	}
}

// ParseTexHoundstoothMode validates and normalizes a houndstooth output mode.
func ParseTexHoundstoothMode(raw string) (TexHoundstoothMode, error) {
	m := TexHoundstoothMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexHoundstoothAlbedo, TexHoundstoothNormal, TexHoundstoothRoughness, TexHoundstoothHeight, TexHoundstoothAO:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex houndstooth mode %q (want %s)", raw, strings.Join(ListTexHoundstoothModes(), ", "))
	}
}

// TexHoundstoothOptions configures procedural woven houndstooth PBR texture generation.
type TexHoundstoothOptions struct {
	Width        int
	Height       int
	Preset       TexHoundstoothPreset
	Mode         TexHoundstoothMode
	Scale        int
	ThreadCount  int
	WeaveDepth   float64
	Fuzz         float64
	Wear         float64
	Seed         int64
	OutNormal    string
	OutRoughness string
	OutHeight    string
	OutAO        string
}

// DefaultTexHoundstoothOptions returns TexHoundstoothOptions populated with defaults.
func DefaultTexHoundstoothOptions() TexHoundstoothOptions {
	return TexHoundstoothOptions{
		Width:       DefaultTexHoundstoothWidth,
		Height:      DefaultTexHoundstoothHeight,
		Preset:      DefaultTexHoundstoothPreset,
		Mode:        DefaultTexHoundstoothMode,
		Scale:       DefaultTexHoundstoothScale,
		ThreadCount: DefaultTexHoundstoothThreadCount,
		WeaveDepth:  DefaultTexHoundstoothWeaveDepth,
		Fuzz:        DefaultTexHoundstoothFuzz,
		Wear:        DefaultTexHoundstoothWear,
		Seed:        DefaultTexHoundstoothSeed,
	}
}

// TexHoundstoothReport summarizes a generated houndstooth texture or PBR map set.
type TexHoundstoothReport struct {
	Output          string  `json:"output,omitempty"`
	NormalOutput    string  `json:"normalOutput,omitempty"`
	RoughnessOutput string  `json:"roughnessOutput,omitempty"`
	HeightOutput    string  `json:"heightOutput,omitempty"`
	AOOutput        string  `json:"aoOutput,omitempty"`
	Width           int     `json:"width"`
	Height          int     `json:"height"`
	Preset          string  `json:"preset"`
	Mode            string  `json:"mode"`
	Scale           int     `json:"scale"`
	ThreadCount     int     `json:"threadCount"`
	WeaveDepth      float64 `json:"weaveDepth"`
	Fuzz            float64 `json:"fuzz"`
	Wear            float64 `json:"wear"`
	Seed            int64   `json:"seed"`
	DarkFraction    float64 `json:"darkFraction"`
	MeanHeight      float64 `json:"meanHeight"`
	MeanRoughness   float64 `json:"meanRoughness"`
	MeanAO          float64 `json:"meanAO"`
	MeanLuminance   float64 `json:"meanLuminance"`
	ContrastStdDev  float64 `json:"contrastStdDev"`
}

// TexHoundstoothOutputs holds the primary image and any requested companion PBR maps.
type TexHoundstoothOutputs struct {
	Primary   *image.NRGBA
	Albedo    *image.NRGBA
	Normal    *image.NRGBA
	Roughness *image.NRGBA
	Height    *image.NRGBA
	AO        *image.NRGBA
}

type thndPresetSpec struct {
	darkCol       [3]float64
	lightCol      [3]float64
	accentCol1    [3]float64 // rust nep / crimson overcheck / yarn shadow tint
	accentCol2    [3]float64 // dark espresso nep / slate-blue overcheck
	repeatMult    int        // multiplier applied to Scale for natural preset motif density
	baseRoughness float64
	sheenStrength float64 // specular/satin crown smoothing
	slubAmount    float64 // organic yarn diameter and color slubbing
	fuzzScale     float64
	reliefScale   float64
	basketCord    bool // heavyweight doubled basketweave cord profile
	glenPlaid     bool // alternating houndstooth + hairline blocks + windowpane overcheck
}

type thndParams struct {
	width        int
	height       int
	preset       TexHoundstoothPreset
	mode         TexHoundstoothMode
	scale        int
	threadCount  int
	weaveDepth   float64
	fuzz         float64
	wear         float64
	seed         int64
	spec         thndPresetSpec
	motifThreads int // threads per houndstooth motif (multiple of 4)
	totalThreads int // total warp/weft threads across tile (multiple of 4)
}

type thndPixelSample struct {
	albedo    [3]float64
	height    float64
	roughness float64
	baseAO    float64
	darkMask  float64
}

// GenerateTexHoundstooth synthesizes a single seamless houndstooth texture for opts.Mode.
func GenerateTexHoundstooth(opts TexHoundstoothOptions) (*image.NRGBA, TexHoundstoothReport, error) {
	out, report, err := thndGenerate(opts, false, false, false, false)
	if err != nil {
		return nil, TexHoundstoothReport{}, err
	}
	return out.Primary, report, nil
}

// GenerateTexHoundstoothSet synthesizes the primary mode image plus any requested companion PBR maps.
func GenerateTexHoundstoothSet(opts TexHoundstoothOptions, wantNormal, wantRoughness, wantHeight, wantAO bool) (TexHoundstoothOutputs, TexHoundstoothReport, error) {
	return thndGenerate(opts, wantNormal, wantRoughness, wantHeight, wantAO)
}

// GenerateTexHoundstoothFile synthesizes the houndstooth texture (and any optional companion maps
// configured via opts.OutNormal, opts.OutRoughness, opts.OutHeight, opts.OutAO) and writes them as PNGs.
func GenerateTexHoundstoothFile(outPath string, opts TexHoundstoothOptions) (TexHoundstoothReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexHoundstoothReport{}, fmt.Errorf("media: output path is required")
	}
	wantNormal := strings.TrimSpace(opts.OutNormal) != ""
	wantRoughness := strings.TrimSpace(opts.OutRoughness) != ""
	wantHeight := strings.TrimSpace(opts.OutHeight) != ""
	wantAO := strings.TrimSpace(opts.OutAO) != ""

	outputs, report, err := thndGenerate(opts, wantNormal, wantRoughness, wantHeight, wantAO)
	if err != nil {
		return TexHoundstoothReport{}, err
	}
	if err := thndWritePNGPath(outPath, outputs.Primary); err != nil {
		return TexHoundstoothReport{}, err
	}
	report.Output = outPath

	if wantNormal {
		if err := thndWritePNGPath(opts.OutNormal, outputs.Normal); err != nil {
			return TexHoundstoothReport{}, err
		}
		report.NormalOutput = opts.OutNormal
	}
	if wantRoughness {
		if err := thndWritePNGPath(opts.OutRoughness, outputs.Roughness); err != nil {
			return TexHoundstoothReport{}, err
		}
		report.RoughnessOutput = opts.OutRoughness
	}
	if wantHeight {
		if err := thndWritePNGPath(opts.OutHeight, outputs.Height); err != nil {
			return TexHoundstoothReport{}, err
		}
		report.HeightOutput = opts.OutHeight
	}
	if wantAO {
		if err := thndWritePNGPath(opts.OutAO, outputs.AO); err != nil {
			return TexHoundstoothReport{}, err
		}
		report.AOOutput = opts.OutAO
	}
	return report, nil
}

func thndWritePNGPath(path string, img image.Image) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(path, img)
}

func thndPresetSpecFor(preset TexHoundstoothPreset) thndPresetSpec {
	switch preset {
	case TexHoundstoothTweed:
		return thndPresetSpec{
			darkCol:       [3]float64{0.31, 0.19, 0.11}, // chestnut brown
			lightCol:      [3]float64{0.83, 0.76, 0.63}, // warm oatmeal cream
			accentCol1:    [3]float64{0.62, 0.25, 0.13}, // rust wool fleck
			accentCol2:    [3]float64{0.18, 0.11, 0.07}, // dark espresso slub
			repeatMult:    1,
			baseRoughness: 0.84,
			sheenStrength: 0.04,
			slubAmount:    0.75,
			fuzzScale:     1.35,
			reliefScale:   1.05,
		}
	case TexHoundstoothPuppytooth:
		return thndPresetSpec{
			darkCol:       [3]float64{0.10, 0.15, 0.26}, // tailored navy
			lightCol:      [3]float64{0.92, 0.90, 0.85}, // fine ivory
			accentCol1:    [3]float64{0.18, 0.24, 0.37}, // steel-blue sheen
			accentCol2:    [3]float64{0.78, 0.77, 0.73}, // cool suiting undertone
			repeatMult:    2,
			baseRoughness: 0.62,
			sheenStrength: 0.22,
			slubAmount:    0.12,
			fuzzScale:     0.45,
			reliefScale:   0.78,
		}
	case TexHoundstoothGlencheck:
		return thndPresetSpec{
			darkCol:       [3]float64{0.16, 0.17, 0.20}, // British charcoal
			lightCol:      [3]float64{0.84, 0.83, 0.79}, // heather off-white
			accentCol1:    [3]float64{0.58, 0.13, 0.16}, // crimson overcheck
			accentCol2:    [3]float64{0.18, 0.30, 0.48}, // slate-blue overcheck
			repeatMult:    1,
			baseRoughness: 0.76,
			sheenStrength: 0.10,
			slubAmount:    0.25,
			fuzzScale:     0.75,
			reliefScale:   0.92,
			glenPlaid:     true,
		}
	case TexHoundstoothUpholstery:
		return thndPresetSpec{
			darkCol:       [3]float64{0.39, 0.10, 0.15}, // heavyweight burgundy
			lightCol:      [3]float64{0.89, 0.84, 0.74}, // warm upholstery cream
			accentCol1:    [3]float64{0.24, 0.06, 0.09}, // deep wine shadow
			accentCol2:    [3]float64{0.73, 0.66, 0.54}, // flax backing yarn
			repeatMult:    1,
			baseRoughness: 0.82,
			sheenStrength: 0.07,
			slubAmount:    0.45,
			fuzzScale:     0.95,
			reliefScale:   1.38,
			basketCord:    true,
		}
	default: // TexHoundstoothClassic
		return thndPresetSpec{
			darkCol:       [3]float64{0.08, 0.085, 0.095}, // tailored charcoal-black
			lightCol:      [3]float64{0.93, 0.915, 0.885}, // crisp ivory-white
			accentCol1:    [3]float64{0.16, 0.165, 0.18},  // wool twist highlight
			accentCol2:    [3]float64{0.79, 0.775, 0.74},  // soft wool core
			repeatMult:    1,
			baseRoughness: 0.78,
			sheenStrength: 0.08,
			slubAmount:    0.22,
			fuzzScale:     0.90,
			reliefScale:   1.0,
		}
	}
}

func thndResolveParams(opts TexHoundstoothOptions) (thndParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexHoundstoothWidth
	}
	if w < MinTexHoundstoothDim || w > MaxTexHoundstoothDim {
		return thndParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexHoundstoothDim, MaxTexHoundstoothDim, w)
	}
	h := opts.Height
	if h == 0 {
		h = DefaultTexHoundstoothHeight
	}
	if h < MinTexHoundstoothDim || h > MaxTexHoundstoothDim {
		return thndParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexHoundstoothDim, MaxTexHoundstoothDim, h)
	}

	preset := opts.Preset
	if preset == "" {
		preset = DefaultTexHoundstoothPreset
	}
	preset, err := ParseTexHoundstoothPreset(string(preset))
	if err != nil {
		return thndParams{}, err
	}

	mode := opts.Mode
	if mode == "" {
		mode = DefaultTexHoundstoothMode
	}
	mode, err = ParseTexHoundstoothMode(string(mode))
	if err != nil {
		return thndParams{}, err
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexHoundstoothScale
	}
	if scale < MinTexHoundstoothScale || scale > MaxTexHoundstoothScale {
		return thndParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexHoundstoothScale, MaxTexHoundstoothScale, scale)
	}

	threadCount := opts.ThreadCount
	if threadCount == 0 {
		threadCount = DefaultTexHoundstoothThreadCount
	}
	if threadCount < MinTexHoundstoothThreadCount || threadCount > MaxTexHoundstoothThreadCount {
		return thndParams{}, fmt.Errorf("media: threadCount must be between %d and %d, got %d", MinTexHoundstoothThreadCount, MaxTexHoundstoothThreadCount, threadCount)
	}

	if err := thndValidateUnit("weaveDepth", opts.WeaveDepth, MinTexHoundstoothWeaveDepth, MaxTexHoundstoothWeaveDepth); err != nil {
		return thndParams{}, err
	}
	if err := thndValidateUnit("fuzz", opts.Fuzz, MinTexHoundstoothFuzz, MaxTexHoundstoothFuzz); err != nil {
		return thndParams{}, err
	}
	if err := thndValidateUnit("wear", opts.Wear, MinTexHoundstoothWear, MaxTexHoundstoothWear); err != nil {
		return thndParams{}, err
	}

	spec := thndPresetSpecFor(preset)
	// Round motif thread count to a multiple of 4 so 2/2 twill interlacing wraps seamlessly.
	motifThreads := max(4, ((threadCount+2)/4)*4)
	if spec.glenPlaid {
		// Glen-check combines a houndstooth block + hairline stripe block per repeat.
		motifThreads = max(16, motifThreads*2)
	}
	totalThreads := scale * spec.repeatMult * motifThreads

	return thndParams{
		width:        w,
		height:       h,
		preset:       preset,
		mode:         mode,
		scale:        scale,
		threadCount:  threadCount,
		weaveDepth:   opts.WeaveDepth,
		fuzz:         opts.Fuzz,
		wear:         opts.Wear,
		seed:         opts.Seed,
		spec:         spec,
		motifThreads: motifThreads,
		totalThreads: totalThreads,
	}, nil
}

func thndValidateUnit(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func thndGenerate(opts TexHoundstoothOptions, wantNormal, wantRoughness, wantHeight, wantAO bool) (TexHoundstoothOutputs, TexHoundstoothReport, error) {
	p, err := thndResolveParams(opts)
	if err != nil {
		return TexHoundstoothOutputs{}, TexHoundstoothReport{}, err
	}

	nPix := p.width * p.height
	albedoBuf := make([][3]float64, nPix)
	heightBuf := make([]float64, nPix)
	roughBuf := make([]float64, nPix)
	baseAOBuf := make([]float64, nPix)

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	var darkSum, heightSum, roughSum float64
	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowIdx := y * p.width
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := thndEvalPixel(p, u, v)
			idx := rowIdx + x
			albedoBuf[idx] = s.albedo
			heightBuf[idx] = s.height
			roughBuf[idx] = s.roughness
			baseAOBuf[idx] = s.baseAO
			darkSum += s.darkMask
			heightSum += s.height
			roughSum += s.roughness
		}
	}

	// Derive seamless toroidal AO from geometric yarn-pocket occlusion + neighborhood height cavity.
	aoBuf := make([]float64, nPix)
	var aoSum float64
	cavityStrength := (0.28 + 0.42*p.weaveDepth) * p.spec.reliefScale
	for y := range p.height {
		rowIdx := y * p.width
		for x := range p.width {
			idx := rowIdx + x
			hc := heightBuf[idx]
			occ := 0.0
			for _, off := range thndAOOffsets {
				nx := thndMod(x+off[0], p.width)
				ny := thndMod(y+off[1], p.height)
				diff := heightBuf[ny*p.width+nx] - hc
				if diff > 0 {
					occ += diff
				}
			}
			occ /= float64(len(thndAOOffsets))
			ao := thndClamp01(baseAOBuf[idx] * (1.0 - cavityStrength*occ*2.6))
			aoBuf[idx] = ao
			aoSum += ao
		}
	}

	// Apply subtle AO grounding into albedo crevices so albedo matches height/normal relief.
	for i := range nPix {
		aoLift := 0.72 + 0.28*aoBuf[i]
		albedoBuf[i] = thndClampRGB(thndScaleScalarRGB(albedoBuf[i], aoLift))
	}

	rect := image.Rect(0, 0, p.width, p.height)
	needAlbedo := p.mode == TexHoundstoothAlbedo
	needNormal := wantNormal || p.mode == TexHoundstoothNormal
	needRough := wantRoughness || p.mode == TexHoundstoothRoughness
	needHeight := wantHeight || p.mode == TexHoundstoothHeight
	needAO := wantAO || p.mode == TexHoundstoothAO

	var albedoImg, normalImg, roughImg, heightImg, aoImg *image.NRGBA
	if needAlbedo {
		albedoImg = image.NewNRGBA(rect)
		for y := range p.height {
			rowIdx := y * p.width
			rowOff := y * albedoImg.Stride
			for x := range p.width {
				c := albedoBuf[rowIdx+x]
				o := rowOff + x*4
				albedoImg.Pix[o+0] = thndQuantizeU8(c[0])
				albedoImg.Pix[o+1] = thndQuantizeU8(c[1])
				albedoImg.Pix[o+2] = thndQuantizeU8(c[2])
				albedoImg.Pix[o+3] = 255
			}
		}
	}

	if needNormal {
		normalImg = thndBuildNormalMap(p, heightBuf)
	}

	if needRough {
		roughImg = image.NewNRGBA(rect)
		for y := range p.height {
			rowIdx := y * p.width
			rowOff := y * roughImg.Stride
			for x := range p.width {
				rv := thndQuantizeU8(roughBuf[rowIdx+x])
				o := rowOff + x*4
				roughImg.Pix[o+0] = rv
				roughImg.Pix[o+1] = rv
				roughImg.Pix[o+2] = rv
				roughImg.Pix[o+3] = 255
			}
		}
	}

	if needHeight {
		heightImg = image.NewNRGBA(rect)
		for y := range p.height {
			rowIdx := y * p.width
			rowOff := y * heightImg.Stride
			for x := range p.width {
				hv := thndQuantizeU8(heightBuf[rowIdx+x])
				o := rowOff + x*4
				heightImg.Pix[o+0] = hv
				heightImg.Pix[o+1] = hv
				heightImg.Pix[o+2] = hv
				heightImg.Pix[o+3] = 255
			}
		}
	}

	if needAO {
		aoImg = image.NewNRGBA(rect)
		for y := range p.height {
			rowIdx := y * p.width
			rowOff := y * aoImg.Stride
			for x := range p.width {
				av := thndQuantizeU8(aoBuf[rowIdx+x])
				o := rowOff + x*4
				aoImg.Pix[o+0] = av
				aoImg.Pix[o+1] = av
				aoImg.Pix[o+2] = av
				aoImg.Pix[o+3] = 255
			}
		}
	}

	var primary *image.NRGBA
	switch p.mode {
	case TexHoundstoothNormal:
		primary = normalImg
	case TexHoundstoothRoughness:
		primary = roughImg
	case TexHoundstoothHeight:
		primary = heightImg
	case TexHoundstoothAO:
		primary = aoImg
	default:
		primary = albedoImg
	}

	var lumaSum, lumaSqSum float64
	for y := range p.height {
		rowOff := y * primary.Stride
		for x := range p.width {
			o := rowOff + x*4
			luma := (0.2126*float64(primary.Pix[o+0]) + 0.7152*float64(primary.Pix[o+1]) + 0.0722*float64(primary.Pix[o+2])) / 255.0
			lumaSum += luma
			lumaSqSum += luma * luma
		}
	}
	n := float64(nPix)
	meanLuma := lumaSum / n
	variance := math.Max(0, lumaSqSum/n-meanLuma*meanLuma)

	report := TexHoundstoothReport{
		Width:          p.width,
		Height:         p.height,
		Preset:         string(p.preset),
		Mode:           string(p.mode),
		Scale:          p.scale,
		ThreadCount:    p.threadCount,
		WeaveDepth:     thndRound6(p.weaveDepth),
		Fuzz:           thndRound6(p.fuzz),
		Wear:           thndRound6(p.wear),
		Seed:           p.seed,
		DarkFraction:   thndRound6(darkSum / n),
		MeanHeight:     thndRound6(heightSum / n),
		MeanRoughness:  thndRound6(roughSum / n),
		MeanAO:         thndRound6(aoSum / n),
		MeanLuminance:  thndRound6(meanLuma),
		ContrastStdDev: thndRound6(math.Sqrt(variance)),
	}

	var outNormal, outRough, outHeight, outAO *image.NRGBA
	if wantNormal {
		outNormal = normalImg
	}
	if wantRoughness {
		outRough = roughImg
	}
	if wantHeight {
		outHeight = heightImg
	}
	if wantAO {
		outAO = aoImg
	}

	return TexHoundstoothOutputs{
		Primary:   primary,
		Albedo:    albedoImg,
		Normal:    outNormal,
		Roughness: outRough,
		Height:    outHeight,
		AO:        outAO,
	}, report, nil
}

var thndAOOffsets = [8][2]int{
	{-1, 0}, {1, 0}, {0, -1}, {0, 1},
	{-2, -2}, {2, -2}, {-2, 2}, {2, 2},
}

func thndBuildNormalMap(p thndParams, heightBuf []float64) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	// Scale tangent slope strength relative to resolution and weave depth.
	strength := (1.8 + 4.8*p.weaveDepth) * p.spec.reliefScale * (math.Sqrt(float64(p.width*p.height)) / 256.0)
	if strength < 0.25 {
		strength = 0.25
	}
	for y := range p.height {
		ym := thndMod(y-1, p.height)
		yp := thndMod(y+1, p.height)
		rowOff := y * out.Stride
		for x := range p.width {
			xm := thndMod(x-1, p.width)
			xp := thndMod(x+1, p.width)

			// 3x3 Sobel toroidal kernel for crisp, artifact-free yarn slopes.
			tl := heightBuf[ym*p.width+xm]
			tc := heightBuf[ym*p.width+x]
			tr := heightBuf[ym*p.width+xp]
			ml := heightBuf[y*p.width+xm]
			mr := heightBuf[y*p.width+xp]
			bl := heightBuf[yp*p.width+xm]
			bc := heightBuf[yp*p.width+x]
			br := heightBuf[yp*p.width+xp]

			dhdx := ((tr + 2*mr + br) - (tl + 2*ml + bl)) * 0.25
			dhdy := ((bl + 2*bc + br) - (tl + 2*tc + tr)) * 0.25

			nx := -dhdx * strength
			ny := dhdy * strength
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			o := rowOff + x*4
			out.Pix[o+0] = thndQuantizeU8(nx*0.5 + 0.5)
			out.Pix[o+1] = thndQuantizeU8(ny*0.5 + 0.5)
			out.Pix[o+2] = thndQuantizeU8(nz*0.5 + 0.5)
			out.Pix[o+3] = 255
		}
	}
	return out
}

// thndYarnClass classifies a thread's dye role in the loom color-and-weave order.
type thndYarnClass int

const (
	thndYarnLight thndYarnClass = iota
	thndYarnDark
	thndYarnAccent1 // crimson overcheck in glencheck
	thndYarnAccent2 // slate-blue overcheck in glencheck
)

func thndClassifyYarn(p thndParams, idx int) thndYarnClass {
	m := thndMod(idx, p.motifThreads)
	if p.spec.glenPlaid {
		half := p.motifThreads / 2
		// Hairline overcheck windowpane stripes woven into the center of each glen plaid half.
		if m == half+half/2 {
			return thndYarnAccent1
		}
		if m == half/2 {
			return thndYarnAccent2
		}
		if m < half {
			// Houndstooth block: 4-and-4 (or half/2 dark, half/2 light) broken check.
			band := max(2, half/2)
			if thndMod(m, 2*band) < band {
				return thndYarnDark
			}
			return thndYarnLight
		}
		// Hairline pin-check block: alternating 2 dark, 2 light threads.
		if thndMod(m-half, 4) < 2 {
			return thndYarnDark
		}
		return thndYarnLight
	}

	// Standard houndstooth color order: B dark threads followed by B light threads.
	band := p.motifThreads / 2
	if m < band {
		return thndYarnDark
	}
	return thndYarnLight
}

func thndEvalPixel(p thndParams, u, v float64) thndPixelSample {
	// Subtle organic fabric tension drift (strictly periodic in U and V) driven by wear and slubbing.
	driftAmp := (0.0012 + 0.0045*p.wear + 0.0022*p.spec.slubAmount) / float64(max(1, p.scale))
	du := driftAmp * (thndPeriodicFBM(u, v, 4, 4, 2, p.seed+17) - 0.5)
	dv := driftAmp * (thndPeriodicFBM(u, v, 4, 4, 2, p.seed+31) - 0.5)

	tu := (u + du) * float64(p.totalThreads)
	tv := (v + dv) * float64(p.totalThreads)

	wxRaw := math.Floor(tu)
	wyRaw := math.Floor(tv)
	fx := tu - wxRaw
	fy := tv - wyRaw

	wx := thndMod(int(wxRaw), p.totalThreads)
	wy := thndMod(int(wyRaw), p.totalThreads)

	// Per-yarn slubbing: slight diameter and dye jitter per individual warp/weft thread.
	warpSlub := (thndHashFloat(thndHash2D(wx, 11, p.seed+101)) - 0.5) * p.spec.slubAmount
	weftSlub := (thndHashFloat(thndHash2D(wy, 23, p.seed+137)) - 0.5) * p.spec.slubAmount
	// Along-yarn thickness slub (periodic along the tile).
	warpAlongSlub := (thndPeriodicNoise(u, v, p.totalThreads, max(4, p.totalThreads/4), p.seed+151) - 0.5) * p.spec.slubAmount
	weftAlongSlub := (thndPeriodicNoise(u, v, max(4, p.totalThreads/4), p.totalThreads, p.seed+173) - 0.5) * p.spec.slubAmount

	// 2/2 right-hand twill interlacing:
	// Warp passes over 2 weft threads (phase 0, 1) and under 2 weft threads (phase 2, 3).
	// Smooth sinusoidal undulation across the 4-thread twill cycle produces authentic diagonal ribs.
	twillPhase := thndMod(wx+wy, 4)
	warpPhase := (float64(twillPhase) + fy) * 0.25 * 2.0 * math.Pi
	weftPhase := (float64(twillPhase) + fx) * 0.25 * 2.0 * math.Pi

	// Warp rises when twillPhase is 0..1 (sin > 0); weft rises when twillPhase is 2..3 (-sin > 0).
	warpArch := math.Sin(warpPhase)
	weftArch := -math.Sin(weftPhase)

	// Yarn cross-section profile across each thread width.
	warpWidth := thndClamp(0.86+0.12*warpSlub+0.08*warpAlongSlub-0.06*p.weaveDepth, 0.62, 0.96)
	weftWidth := thndClamp(0.86+0.12*weftSlub+0.08*weftAlongSlub-0.06*p.weaveDepth, 0.62, 0.96)

	warpCross := thndYarnProfile(fx, warpWidth, p.spec.basketCord)
	weftCross := thndYarnProfile(fy, weftWidth, p.spec.basketCord)

	// Twisted 2-ply yarn micro-ribs angled along each yarn axis.
	plyFreq := float64(max(2, p.threadCount/2)) * 0.5
	warpTwist := 0.5 + 0.5*math.Sin(2.0*math.Pi*(fy*plyFreq+(fx-0.5)*1.4+thndHashFloat(thndHash2D(wx, 41, p.seed))*2.0))
	weftTwist := 0.5 + 0.5*math.Sin(2.0*math.Pi*(fx*plyFreq+(fy-0.5)*1.4+thndHashFloat(thndHash2D(wy, 59, p.seed))*2.0))

	relief := (0.18 + 0.34*p.weaveDepth) * p.spec.reliefScale
	twistAmp := 0.045 + 0.055*p.weaveDepth

	// Compute 3D elevation of warp and weft yarns at this point.
	hWarp := warpCross*(0.52+relief*warpArch+twistAmp*(warpTwist-0.5)+0.04*warpAlongSlub) - (1.0-warpCross)*0.30
	hWeft := weftCross*(0.52+relief*weftArch+twistAmp*(weftTwist-0.5)+0.04*weftAlongSlub) - (1.0-weftCross)*0.30

	// Smooth competition between warp and weft so yarn overlaps have crisp, anti-aliased silhouettes.
	blend := thndSmoothstep(-0.045, 0.045, hWarp-hWeft)
	topCross := thndMix(weftCross, warpCross, blend)
	topTwist := thndMix(weftTwist, warpTwist, blend)
	topArch := thndMix(weftArch, warpArch, blend)

	// Determine yarn dye colors for warp and weft.
	warpClass := thndClassifyYarn(p, wx)
	weftClass := thndClassifyYarn(p, wy)
	warpCol, warpDark := thndYarnColor(p, warpClass, wx, true, u, v, warpSlub)
	weftCol, weftDark := thndYarnColor(p, weftClass, wy, false, u, v, weftSlub)

	baseCol := thndMixRGB(weftCol, warpCol, blend)
	darkMask := thndMix(weftDark, warpDark, blend)

	// Micro-fiber wool fuzz and wispy nap (strictly periodic).
	fuzzPeriod := max(16, p.totalThreads*2)
	fuzzFine := thndPeriodicFBM(u, v, fuzzPeriod, fuzzPeriod, 3, p.seed+307)
	fuzzHair := thndPeriodicNoise(u, v, fuzzPeriod*2, fuzzPeriod*2, p.seed+353)
	fuzzStrength := p.fuzz * p.spec.fuzzScale

	// Wear: localized pilling, subtle fiber abrasion, and slight dye lightening on raised crowns.
	wearPatch := thndPeriodicFBM(u, v, max(4, p.scale*2), max(4, p.scale*2), 3, p.seed+409)
	wearMask := thndSmoothstep(0.32, 0.80, wearPatch) * p.wear
	crownMask := thndClamp01(topCross * (0.55 + 0.45*math.Max(0, topArch)))

	// Final height: highest yarn plus ply twist and fine wool fuzz relief.
	rawH := math.Max(hWarp, hWeft)
	rawH += 0.045 * fuzzStrength * (fuzzFine - 0.5)
	rawH += 0.025 * fuzzStrength * (fuzzHair - 0.5)
	rawH -= 0.06 * wearMask * (1.0 - crownMask)
	// Map raw height cleanly into [0.04, 0.98].
	height := thndClamp01(0.46 + (rawH-0.46)*1.15)

	// Inter-yarn pocket occlusion: deep crevices between yarns and where crossing yarn dips under.
	gapFactor := 1.0 - topCross
	underDip := thndClamp01((-topArch) * 0.5)
	baseAO := thndClamp01(1.0 - (0.34+0.36*p.weaveDepth)*gapFactor - (0.14+0.20*p.weaveDepth)*underDip)

	// Yarn shading: ply twist modulation, wool fuzz halo, tweed neps, and wear fading.
	albedo := thndScaleScalarRGB(baseCol, 0.90+0.16*topTwist+0.06*crownMask)

	// Fuzz softens high-contrast edges slightly by scattering fine fibers across adjacent dark/light yarns.
	fuzzTint := thndMixRGB(p.spec.darkCol, p.spec.lightCol, 0.55)
	albedo = thndMixRGB(albedo, fuzzTint, 0.14*fuzzStrength*(0.5+0.5*fuzzHair))

	// Wear gently fades dark wool toward heather-gray and adds subtle fuzzy pills on crowns.
	fadeTarget := thndMixRGB(albedo, [3]float64{0.62, 0.60, 0.57}, 0.45)
	albedo = thndMixRGB(albedo, fadeTarget, wearMask*0.42)
	pill := thndSmoothstep(0.78, 0.95, fuzzFine) * wearMask * (0.4 + 0.6*fuzzStrength)
	albedo = thndMixRGB(albedo, p.spec.lightCol, pill*0.25)

	// Roughness: matte woven wool (~0.70-0.92), smoother satin crown on puppytooth, rougher in crevices & fuzz.
	rough := p.spec.baseRoughness
	rough -= p.spec.sheenStrength * crownMask
	rough += 0.11 * fuzzStrength * (0.4 + 0.6*fuzzFine)
	rough += 0.10 * gapFactor
	rough += 0.05 * (1.0 - topTwist)
	// Wear polishes raised worsted ribs slightly while roughening pilled areas.
	rough -= 0.08 * wearMask * crownMask * (1.0 - fuzzStrength*0.5)
	rough += 0.06 * pill
	roughness := thndClamp(rough, 0.25, 0.98)

	return thndPixelSample{
		albedo:    thndClampRGB(albedo),
		height:    height,
		roughness: roughness,
		baseAO:    baseAO,
		darkMask:  darkMask,
	}
}

func thndYarnProfile(f, width float64, basketCord bool) float64 {
	// Distance from yarn center in [-1, 1].
	d := (f - 0.5) / (width * 0.5)
	if math.Abs(d) >= 1.0 {
		return 0.0
	}
	base := math.Sqrt(math.Max(0, 1.0-d*d))
	if !basketCord {
		return base
	}
	// Heavyweight upholstery basketweave: twin parallel cord lobes with a crisp center groove.
	sub := math.Abs(math.Abs(d)-0.48) / 0.52
	lobe := math.Sqrt(math.Max(0, 1.0-sub*sub))
	return 0.42*base + 0.58*lobe
}

func thndYarnColor(p thndParams, class thndYarnClass, idx int, isWarp bool, u, v, slub float64) ([3]float64, float64) {
	var base [3]float64
	var isDark float64
	switch class {
	case thndYarnDark:
		base = p.spec.darkCol
		isDark = 1.0
	case thndYarnAccent1:
		base = p.spec.accentCol1
		isDark = 0.75
	case thndYarnAccent2:
		base = p.spec.accentCol2
		isDark = 0.75
	default:
		base = p.spec.lightCol
		isDark = 0.0
	}

	// Subtle per-thread dye lot variation.
	dirSeed := int64(211)
	if !isWarp {
		dirSeed = 257
	}
	dyeJitter := (thndHashFloat(thndHash2D(idx, 73, p.seed+dirSeed)) - 0.5) * (0.06 + 0.12*p.spec.slubAmount)
	col := thndScaleScalarRGB(base, 1.0+dyeJitter+0.06*slub)

	// Tweed-specific Donegal wool flecks (warm rust & espresso neps spun into the yarn).
	if p.preset == TexHoundstoothTweed {
		nepFreq := max(12, p.totalThreads)
		nep := thndPeriodicNoise(u, v, nepFreq, nepFreq, p.seed+509)
		if nep > 0.84 {
			t := thndSmoothstep(0.84, 0.96, nep)
			col = thndMixRGB(col, p.spec.accentCol1, t*0.72)
		} else if nep < 0.14 {
			t := thndSmoothstep(0.14, 0.03, nep)
			col = thndMixRGB(col, p.spec.accentCol2, t*0.58)
		}
	}

	// Subtle directional warp vs weft reflectance nuance (warp yarns are slightly tighter/darker).
	if isWarp {
		col = thndScaleScalarRGB(col, 0.97)
	} else {
		col = thndScaleScalarRGB(col, 1.02)
	}

	return thndClampRGB(col), isDark
}

func thndPeriodicFBM(u, v float64, periodX, periodY, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	px, py := periodX, periodY
	for i := range octaves {
		sum += amp * thndPeriodicNoise(u, v, px, py, seed+int64(i)*131)
		ampSum += amp
		amp *= 0.5
		px *= 2
		py *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func thndPeriodicNoise(u, v float64, periodX, periodY int, seed int64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	x := u * float64(periodX)
	y := v * float64(periodY)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	ux := fx * fx * (3.0 - 2.0*fx)
	uy := fy * fy * (3.0 - 2.0*fy)

	x0 := thndMod(ix, periodX)
	x1 := thndMod(ix+1, periodX)
	y0 := thndMod(iy, periodY)
	y1 := thndMod(iy+1, periodY)

	v00 := thndHashFloat(thndHash2D(x0, y0, seed))
	v10 := thndHashFloat(thndHash2D(x1, y0, seed))
	v01 := thndHashFloat(thndHash2D(x0, y1, seed))
	v11 := thndHashFloat(thndHash2D(x1, y1, seed))

	nx0 := thndMix(v00, v10, ux)
	nx1 := thndMix(v01, v11, ux)
	return thndMix(nx0, nx1, uy)
}

func thndHash2D(x, y int, seed int64) uint64 {
	h := uint64(x)*0x9e3779b185ebca87 ^ uint64(y)*0xc2b2ae3d27d4eb4f ^ uint64(seed)*0x165667b19e3779f9
	h ^= h >> 33
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	h *= 0xc4ceb9fe1a85ec53
	h ^= h >> 33
	return h
}

func thndHashFloat(h uint64) float64 {
	return float64(h>>11) / float64(uint64(1)<<53)
}

func thndMod(a, m int) int {
	if m <= 0 {
		return 0
	}
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func thndMix(a, b, t float64) float64 {
	return a + (b-a)*t
}

func thndMixRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func thndScaleScalarRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{c[0] * s, c[1] * s, c[2] * s}
}

func thndClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func thndClamp01(v float64) float64 {
	return thndClamp(v, 0, 1)
}

func thndClampRGB(c [3]float64) [3]float64 {
	return [3]float64{thndClamp01(c[0]), thndClamp01(c[1]), thndClamp01(c[2])}
}

func thndSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := thndClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func thndQuantizeU8(v float64) uint8 {
	return uint8(math.Round(thndClamp01(v) * 255.0))
}

func thndRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
