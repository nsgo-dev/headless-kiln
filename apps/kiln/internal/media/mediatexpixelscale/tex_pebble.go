package mediatexpixelscale

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexPebblePreset selects a procedural pebble surface preset.
type TexPebblePreset string

const (
	TexPebblePresetRiver  TexPebblePreset = "river"
	TexPebblePresetZen    TexPebblePreset = "zen"
	TexPebblePresetMosaic TexPebblePreset = "mosaic"
	TexPebblePresetBeach  TexPebblePreset = "beach"
	TexPebblePresetStream TexPebblePreset = "stream"
)

// TexPebbleMode selects the primary output PBR channel synthesized by GenerateTexPebble.
type TexPebbleMode string

const (
	TexPebbleModeAlbedo    TexPebbleMode = "albedo"
	TexPebbleModeNormal    TexPebbleMode = "normal"
	TexPebbleModeRoughness TexPebbleMode = "roughness"
	TexPebbleModeHeight    TexPebbleMode = "height"
	TexPebbleModeAO        TexPebbleMode = "ao"
)

const (
	DefaultTexPebbleWidth          = 512
	DefaultTexPebbleHeight         = 512
	MinTexPebbleDim                = 1
	MaxTexPebbleDim                = 4096
	DefaultTexPebblePreset         = TexPebblePresetRiver
	DefaultTexPebbleMode           = TexPebbleModeAlbedo
	DefaultTexPebbleScale          = 1.0
	MinTexPebbleScale              = 0.25
	MaxTexPebbleScale              = 4.0
	DefaultTexPebbleDensity        = 0.78
	MinTexPebbleDensity            = 0.1
	MaxTexPebbleDensity            = 1.0
	DefaultTexPebbleRoundness      = 0.75
	MinTexPebbleRoundness          = 0.0
	MaxTexPebbleRoundness          = 1.0
	DefaultTexPebbleWetness        = 0.30
	MinTexPebbleWetness            = 0.0
	MaxTexPebbleWetness            = 1.0
	DefaultTexPebbleColorVariation = 0.55
	MinTexPebbleColorVariation     = 0.0
	MaxTexPebbleColorVariation     = 1.0
	DefaultTexPebbleGroutDepth     = 0.65
	MinTexPebbleGroutDepth         = 0.0
	MaxTexPebbleGroutDepth         = 1.0
	DefaultTexPebbleSeed           = int64(42)
)

// ListTexPebblePresets returns all supported pebble presets in canonical order.
func ListTexPebblePresets() []string {
	return []string{
		string(TexPebblePresetRiver),
		string(TexPebblePresetZen),
		string(TexPebblePresetMosaic),
		string(TexPebblePresetBeach),
		string(TexPebblePresetStream),
	}
}

// ParseTexPebblePreset validates and normalizes a pebble preset name.
func ParseTexPebblePreset(raw string) (TexPebblePreset, error) {
	p := TexPebblePreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexPebblePresetRiver, TexPebblePresetZen, TexPebblePresetMosaic, TexPebblePresetBeach, TexPebblePresetStream:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex pebble preset %q (want %s)", raw, strings.Join(ListTexPebblePresets(), ", "))
	}
}

// ListTexPebbleModes returns all supported output PBR channel modes in canonical order.
func ListTexPebbleModes() []string {
	return []string{
		string(TexPebbleModeAlbedo),
		string(TexPebbleModeNormal),
		string(TexPebbleModeRoughness),
		string(TexPebbleModeHeight),
		string(TexPebbleModeAO),
	}
}

// ParseTexPebbleMode validates and normalizes a pebble output mode.
func ParseTexPebbleMode(raw string) (TexPebbleMode, error) {
	m := TexPebbleMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexPebbleModeAlbedo, TexPebbleModeNormal, TexPebbleModeRoughness, TexPebbleModeHeight, TexPebbleModeAO:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex pebble mode %q (want %s)", raw, strings.Join(ListTexPebbleModes(), ", "))
	}
}

// TexPebbleOptions configures GenerateTexPebble, GenerateTexPebbleSet, and GenerateTexPebbleFiles.
// Zero-value fields use defaults (or preset-appropriate defaults for Wetness when WetnessSet is false).
type TexPebbleOptions struct {
	Width             int
	Height            int
	Preset            TexPebblePreset
	Mode              TexPebbleMode
	Scale             float64
	Density           float64
	Roundness         float64
	RoundnessSet      bool
	Wetness           float64
	WetnessSet        bool
	ColorVariation    float64
	ColorVariationSet bool
	GroutDepth        float64
	GroutDepthSet     bool
	Seed              int64
}

// DefaultTexPebbleOptions returns TexPebbleOptions populated with default values.
func DefaultTexPebbleOptions() TexPebbleOptions {
	return TexPebbleOptions{
		Width:             DefaultTexPebbleWidth,
		Height:            DefaultTexPebbleHeight,
		Preset:            DefaultTexPebblePreset,
		Mode:              DefaultTexPebbleMode,
		Scale:             DefaultTexPebbleScale,
		Density:           DefaultTexPebbleDensity,
		Roundness:         DefaultTexPebbleRoundness,
		RoundnessSet:      true,
		Wetness:           0,
		WetnessSet:        false,
		ColorVariation:    DefaultTexPebbleColorVariation,
		ColorVariationSet: true,
		GroutDepth:        DefaultTexPebbleGroutDepth,
		GroutDepthSet:     true,
		Seed:              DefaultTexPebbleSeed,
	}
}

// TexPebbleOutputs specifies the primary output path and optional companion PBR map paths.
type TexPebbleOutputs struct {
	Primary   string
	Albedo    string
	Normal    string
	Roughness string
	Height    string
	AO        string
}

// TexPebbleMaps holds the rendered images from a single evaluation pass.
type TexPebbleMaps struct {
	Primary   *image.NRGBA
	Albedo    *image.NRGBA
	Normal    *image.NRGBA
	Roughness *image.NRGBA
	Height    *image.NRGBA
	AO        *image.NRGBA
}

// TexPebbleReport summarizes a synthesized procedural pebble PBR texture set.
type TexPebbleReport struct {
	Output           string  `json:"output,omitempty"`
	OutAlbedo        string  `json:"outAlbedo,omitempty"`
	OutNormal        string  `json:"outNormal,omitempty"`
	OutRoughness     string  `json:"outRoughness,omitempty"`
	OutHeight        string  `json:"outHeight,omitempty"`
	OutAO            string  `json:"outAO,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Preset           string  `json:"preset"`
	Mode             string  `json:"mode"`
	Scale            float64 `json:"scale"`
	Density          float64 `json:"density"`
	Roundness        float64 `json:"roundness"`
	Wetness          float64 `json:"wetness"`
	ColorVariation   float64 `json:"colorVariation"`
	GroutDepth       float64 `json:"groutDepth"`
	Seed             int64   `json:"seed"`
	PebbleCoverage   float64 `json:"pebbleCoverage"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tpblParams struct {
	width          int
	height         int
	preset         TexPebblePreset
	mode           TexPebbleMode
	scale          float64
	density        float64
	roundness      float64
	wetness        float64
	colorVariation float64
	groutDepth     float64
	seed           int64

	gridPrimary   int
	gridSecondary int
	useSecondary  bool
	aaWidth       float64
}

type tpblHit struct {
	inside    bool
	rNorm     float64
	dome      float64
	height    float64
	edgeFade  float64
	cellX     int
	cellY     int
	layer     int
	localX    float64
	localY    float64
	bandIndex int
}

type tpblSample struct {
	albedo    [3]float64
	height    float64
	roughness float64
	ao        float64
	coverage  float64
}

// GenerateTexPebble synthesizes a single seamless procedural pebble PBR map
// according to opts.Mode.
func GenerateTexPebble(opts TexPebbleOptions) (*image.NRGBA, TexPebbleReport, error) {
	p, err := tpblResolveParams(opts)
	if err != nil {
		return nil, TexPebbleReport{}, err
	}
	wantAlbedo := p.mode == TexPebbleModeAlbedo
	wantNormal := p.mode == TexPebbleModeNormal
	wantRoughness := p.mode == TexPebbleModeRoughness
	wantHeight := p.mode == TexPebbleModeHeight
	wantAO := p.mode == TexPebbleModeAO

	maps, report := tpblRender(p, wantAlbedo, wantNormal, wantRoughness, wantHeight, wantAO)
	return maps.Primary, report, nil
}

// GenerateTexPebbleSet synthesizes the primary mode image plus any requested
// companion PBR maps in a single deterministic evaluation pass.
func GenerateTexPebbleSet(opts TexPebbleOptions, wantAlbedo, wantNormal, wantRoughness, wantHeight, wantAO bool) (TexPebbleMaps, TexPebbleReport, error) {
	p, err := tpblResolveParams(opts)
	if err != nil {
		return TexPebbleMaps{}, TexPebbleReport{}, err
	}
	switch p.mode {
	case TexPebbleModeAlbedo:
		wantAlbedo = true
	case TexPebbleModeNormal:
		wantNormal = true
	case TexPebbleModeRoughness:
		wantRoughness = true
	case TexPebbleModeHeight:
		wantHeight = true
	case TexPebbleModeAO:
		wantAO = true
	}
	maps, report := tpblRender(p, wantAlbedo, wantNormal, wantRoughness, wantHeight, wantAO)
	return maps, report, nil
}

// GenerateTexPebbleFiles generates a seamless pebble texture set and writes
// the primary PNG plus any requested companion PBR maps.
func GenerateTexPebbleFiles(out TexPebbleOutputs, opts TexPebbleOptions) (TexPebbleReport, error) {
	if strings.TrimSpace(out.Primary) == "" {
		return TexPebbleReport{}, fmt.Errorf("media: primary output path is required")
	}
	wantAlbedo := strings.TrimSpace(out.Albedo) != ""
	wantNormal := strings.TrimSpace(out.Normal) != ""
	wantRoughness := strings.TrimSpace(out.Roughness) != ""
	wantHeight := strings.TrimSpace(out.Height) != ""
	wantAO := strings.TrimSpace(out.AO) != ""

	maps, report, err := GenerateTexPebbleSet(opts, wantAlbedo, wantNormal, wantRoughness, wantHeight, wantAO)
	if err != nil {
		return TexPebbleReport{}, err
	}

	if err := tpblWritePNGFile(out.Primary, maps.Primary); err != nil {
		return TexPebbleReport{}, err
	}
	report.Output = out.Primary

	if wantAlbedo {
		if err := tpblWritePNGFile(out.Albedo, maps.Albedo); err != nil {
			return TexPebbleReport{}, err
		}
		report.OutAlbedo = out.Albedo
	}
	if wantNormal {
		if err := tpblWritePNGFile(out.Normal, maps.Normal); err != nil {
			return TexPebbleReport{}, err
		}
		report.OutNormal = out.Normal
	}
	if wantRoughness {
		if err := tpblWritePNGFile(out.Roughness, maps.Roughness); err != nil {
			return TexPebbleReport{}, err
		}
		report.OutRoughness = out.Roughness
	}
	if wantHeight {
		if err := tpblWritePNGFile(out.Height, maps.Height); err != nil {
			return TexPebbleReport{}, err
		}
		report.OutHeight = out.Height
	}
	if wantAO {
		if err := tpblWritePNGFile(out.AO, maps.AO); err != nil {
			return TexPebbleReport{}, err
		}
		report.OutAO = out.AO
	}
	return report, nil
}

func tpblWritePNGFile(path string, img *image.NRGBA) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(path, img)
}

func tpblPresetDefaultWetness(preset TexPebblePreset) float64 {
	switch preset {
	case TexPebblePresetZen:
		return 0.15
	case TexPebblePresetMosaic:
		return 0.10
	case TexPebblePresetBeach:
		return 0.05
	case TexPebblePresetStream:
		return 0.85
	default: // river
		return DefaultTexPebbleWetness
	}
}

func tpblResolveParams(opts TexPebbleOptions) (tpblParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexPebbleWidth
	}
	if w < MinTexPebbleDim || w > MaxTexPebbleDim {
		return tpblParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexPebbleDim, MaxTexPebbleDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexPebbleHeight
	}
	if h < MinTexPebbleDim || h > MaxTexPebbleDim {
		return tpblParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexPebbleDim, MaxTexPebbleDim, h)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexPebblePreset
	}
	preset, err := ParseTexPebblePreset(string(preset))
	if err != nil {
		return tpblParams{}, fmt.Errorf("media: %w", err)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexPebbleMode
	}
	mode, err = ParseTexPebbleMode(string(mode))
	if err != nil {
		return tpblParams{}, fmt.Errorf("media: %w", err)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexPebbleScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < MinTexPebbleScale || scale > MaxTexPebbleScale {
		return tpblParams{}, fmt.Errorf("media: scale must be between %g and %g, got %v", MinTexPebbleScale, MaxTexPebbleScale, scale)
	}

	density := opts.Density
	if density == 0 {
		density = DefaultTexPebbleDensity
	}
	if math.IsNaN(density) || math.IsInf(density, 0) || density < MinTexPebbleDensity || density > MaxTexPebbleDensity {
		return tpblParams{}, fmt.Errorf("media: density must be between %g and %g, got %v", MinTexPebbleDensity, MaxTexPebbleDensity, density)
	}

	roundness := opts.Roundness
	if !opts.RoundnessSet && roundness == 0 {
		roundness = DefaultTexPebbleRoundness
	}
	if math.IsNaN(roundness) || math.IsInf(roundness, 0) || roundness < MinTexPebbleRoundness || roundness > MaxTexPebbleRoundness {
		return tpblParams{}, fmt.Errorf("media: roundness must be between %g and %g, got %v", MinTexPebbleRoundness, MaxTexPebbleRoundness, roundness)
	}

	wetness := opts.Wetness
	if !opts.WetnessSet && wetness == 0 {
		wetness = tpblPresetDefaultWetness(preset)
	}
	if math.IsNaN(wetness) || math.IsInf(wetness, 0) || wetness < MinTexPebbleWetness || wetness > MaxTexPebbleWetness {
		return tpblParams{}, fmt.Errorf("media: wetness must be between %g and %g, got %v", MinTexPebbleWetness, MaxTexPebbleWetness, wetness)
	}

	colorVar := opts.ColorVariation
	if !opts.ColorVariationSet && colorVar == 0 {
		colorVar = DefaultTexPebbleColorVariation
	}
	if math.IsNaN(colorVar) || math.IsInf(colorVar, 0) || colorVar < MinTexPebbleColorVariation || colorVar > MaxTexPebbleColorVariation {
		return tpblParams{}, fmt.Errorf("media: colorVariation must be between %g and %g, got %v", MinTexPebbleColorVariation, MaxTexPebbleColorVariation, colorVar)
	}

	groutDepth := opts.GroutDepth
	if !opts.GroutDepthSet && groutDepth == 0 {
		groutDepth = DefaultTexPebbleGroutDepth
	}
	if math.IsNaN(groutDepth) || math.IsInf(groutDepth, 0) || groutDepth < MinTexPebbleGroutDepth || groutDepth > MaxTexPebbleGroutDepth {
		return tpblParams{}, fmt.Errorf("media: groutDepth must be between %g and %g, got %v", MinTexPebbleGroutDepth, MaxTexPebbleGroutDepth, groutDepth)
	}

	baseGrid := 8.0
	useSecondary := true
	switch preset {
	case TexPebblePresetZen:
		baseGrid = 7.0
	case TexPebblePresetMosaic:
		baseGrid = 12.0
		useSecondary = false
	case TexPebblePresetBeach:
		baseGrid = 10.0
	case TexPebblePresetStream:
		baseGrid = 7.0
	}

	gridPrimary := tpblClampInt(int(math.Round(baseGrid*scale)), 2, 48)
	if preset == TexPebblePresetMosaic {
		// Round to a multiple of 3 (min 6) so 3-color courtyard bands wrap seamlessly vertically.
		gridPrimary = ((gridPrimary + 1) / 3) * 3
		if gridPrimary < 6 {
			gridPrimary = 6
		}
	}
	gridSecondary := tpblClampInt(gridPrimary*2, 4, 64)

	minDim := float64(w)
	if float64(h) < minDim {
		minDim = float64(h)
	}
	aaWidth := tpblClamp(float64(gridPrimary)/minDim*1.35, 0.015, 0.14)

	return tpblParams{
		width:          w,
		height:         h,
		preset:         preset,
		mode:           mode,
		scale:          scale,
		density:        density,
		roundness:      roundness,
		wetness:        wetness,
		colorVariation: colorVar,
		groutDepth:     groutDepth,
		seed:           opts.Seed,
		gridPrimary:    gridPrimary,
		gridSecondary:  gridSecondary,
		useSecondary:   useSecondary,
		aaWidth:        aaWidth,
	}, nil
}

func tpblRender(p tpblParams, wantAlbedo, wantNormal, wantRoughness, wantHeight, wantAO bool) (TexPebbleMaps, TexPebbleReport) {
	rect := image.Rect(0, 0, p.width, p.height)
	var maps TexPebbleMaps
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

	totalPx := p.width * p.height
	heightBuf := make([]float64, totalPx)
	aoBaseBuf := make([]float64, totalPx)

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	coverageSum := 0.0
	roughSum := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * p.width
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := tpblEval(p, u, v)
			idx := rowOff + x
			heightBuf[idx] = s.height
			aoBaseBuf[idx] = s.ao
			coverageSum += s.coverage
			roughSum += s.roughness

			if maps.Albedo != nil {
				o := y*maps.Albedo.Stride + x*4
				maps.Albedo.Pix[o+0] = tpblQuantizeU8(s.albedo[0])
				maps.Albedo.Pix[o+1] = tpblQuantizeU8(s.albedo[1])
				maps.Albedo.Pix[o+2] = tpblQuantizeU8(s.albedo[2])
				maps.Albedo.Pix[o+3] = 255
			}
			if maps.Height != nil {
				g := tpblQuantizeU8(s.height)
				o := y*maps.Height.Stride + x*4
				maps.Height.Pix[o+0] = g
				maps.Height.Pix[o+1] = g
				maps.Height.Pix[o+2] = g
				maps.Height.Pix[o+3] = 255
			}
			if maps.Roughness != nil {
				g := tpblQuantizeU8(s.roughness)
				o := y*maps.Roughness.Stride + x*4
				maps.Roughness.Pix[o+0] = g
				maps.Roughness.Pix[o+1] = g
				maps.Roughness.Pix[o+2] = g
				maps.Roughness.Pix[o+3] = 255
			}
		}
	}

	// Second pass: compute periodic horizon-aware AO and tangent-space normal map
	// directly from the seamless continuous height field.
	aoSum := 0.0
	rSmall := tpblClampInt(p.width/96, 1, 5)
	rLarge := tpblClampInt(p.width/32, 2, 14)

	minDim := p.width
	if p.height < minDim {
		minDim = p.height
	}
	normalStrength := (2.4 + 4.2*p.groutDepth) * (float64(minDim) / 256.0)
	if normalStrength < 1.2 {
		normalStrength = 1.2
	}
	if normalStrength > 14.0 {
		normalStrength = 14.0
	}

	for y := range p.height {
		ym := (y - 1 + p.height) % p.height
		yp := (y + 1) % p.height
		rowOff := y * p.width
		for x := range p.width {
			idx := rowOff + x
			hC := heightBuf[idx]

			// Combine analytical crevice AO with periodic neighborhood height occlusion.
			occ := tpblSamplePeriodicOcclusion(heightBuf, p.width, p.height, x, y, hC, rSmall, rLarge)
			aoVal := tpblClamp01(aoBaseBuf[idx] * (1.0 - occ*(0.28+0.34*p.groutDepth)))
			aoSum += aoVal

			if maps.AO != nil {
				g := tpblQuantizeU8(aoVal)
				o := y*maps.AO.Stride + x*4
				maps.AO.Pix[o+0] = g
				maps.AO.Pix[o+1] = g
				maps.AO.Pix[o+2] = g
				maps.AO.Pix[o+3] = 255
			}

			if maps.Normal != nil {
				xm := (x - 1 + p.width) % p.width
				xp := (x + 1) % p.width

				hTL := heightBuf[ym*p.width+xm]
				hTC := heightBuf[ym*p.width+x]
				hTR := heightBuf[ym*p.width+xp]
				hML := heightBuf[rowOff+xm]
				hMR := heightBuf[rowOff+xp]
				hBL := heightBuf[yp*p.width+xm]
				hBC := heightBuf[yp*p.width+x]
				hBR := heightBuf[yp*p.width+xp]

				// Sobel derivatives (periodic wrap across tile edges).
				dhdx := ((hTR + 2.0*hMR + hBR) - (hTL + 2.0*hML + hBL)) * 0.125
				dhdy := ((hBL + 2.0*hBC + hBR) - (hTL + 2.0*hTC + hTR)) * 0.125

				nx := -dhdx * normalStrength
				ny := dhdy * normalStrength
				nz := 1.0
				invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
				nx *= invLen
				ny *= invLen
				nz *= invLen

				o := y*maps.Normal.Stride + x*4
				maps.Normal.Pix[o+0] = tpblQuantizeU8(0.5 + 0.5*nx)
				maps.Normal.Pix[o+1] = tpblQuantizeU8(0.5 + 0.5*ny)
				maps.Normal.Pix[o+2] = tpblQuantizeU8(0.5 + 0.5*nz)
				maps.Normal.Pix[o+3] = 255
			}
		}
	}

	switch p.mode {
	case TexPebbleModeNormal:
		maps.Primary = maps.Normal
	case TexPebbleModeRoughness:
		maps.Primary = maps.Roughness
	case TexPebbleModeHeight:
		maps.Primary = maps.Height
	case TexPebbleModeAO:
		maps.Primary = maps.AO
	default:
		maps.Primary = maps.Albedo
	}

	fTotal := float64(totalPx)
	meanLuma := tpblMeanLuma(maps.Primary)
	hSeam, vSeam := tpblSeamMAE(maps.Primary)

	report := TexPebbleReport{
		Width:            p.width,
		Height:           p.height,
		Preset:           string(p.preset),
		Mode:             string(p.mode),
		Scale:            tpblRound6(p.scale),
		Density:          tpblRound6(p.density),
		Roundness:        tpblRound6(p.roundness),
		Wetness:          tpblRound6(p.wetness),
		ColorVariation:   tpblRound6(p.colorVariation),
		GroutDepth:       tpblRound6(p.groutDepth),
		Seed:             p.seed,
		PebbleCoverage:   tpblRound6(coverageSum / fTotal),
		MeanLuminance:    tpblRound6(meanLuma),
		MeanRoughness:    tpblRound6(roughSum / fTotal),
		MeanAO:           tpblRound6(aoSum / fTotal),
		SeamlessEdgeDiff: tpblRound6(0.5 * (hSeam + vSeam)),
	}
	return maps, report
}

func tpblSamplePeriodicOcclusion(buf []float64, w, h, x, y int, hC float64, rSmall, rLarge int) float64 {
	// 8 compass directions at two periodic radii.
	dirs := [8][2]int{
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{1, 1}, {-1, 1}, {1, -1}, {-1, -1},
	}
	occ := 0.0
	for _, d := range dirs {
		sx := (x + d[0]*rSmall + w) % w
		sy := (y + d[1]*rSmall + h) % h
		diff := buf[sy*w+sx] - hC
		if diff > 0 {
			occ += tpblClamp01(diff * 2.4)
		}
		lx := (x + d[0]*rLarge + w) % w
		ly := (y + d[1]*rLarge + h) % h
		diffL := buf[ly*w+lx] - hC
		if diffL > 0 {
			occ += tpblClamp01(diffL*1.8) * 0.65
		}
	}
	return tpblClamp01(occ / 13.2)
}

func tpblEval(p tpblParams, u, v float64) tpblSample {
	u -= math.Floor(u)
	v -= math.Floor(v)

	// Evaluate primary pebble layer.
	hit := tpblEvalLayer(p, u, v, p.gridPrimary, 0, p.seed+101)

	// Optional secondary filler pebbles nestled in the gaps between primary stones.
	if p.useSecondary {
		sub := tpblEvalLayer(p, u, v, p.gridSecondary, 1, p.seed+7919)
		if sub.inside {
			// Filler stones sit lower than primary stones so primary stones naturally dominate.
			sub.height *= 0.80
			if !hit.inside || sub.height > hit.height {
				hit = sub
			}
		}
	}

	// Evaluate underlying bed (sand, raked zen sand, mortar, or wet mossy silt).
	bedRGB, bedHeight, bedRough := tpblEvalBed(p, u, v)

	if !hit.inside {
		// Pure bed pixel.
		wetDark := 1.0 - 0.30*p.wetness
		albedo := [3]float64{
			tpblClamp01(bedRGB[0] * wetDark),
			tpblClamp01(bedRGB[1] * wetDark),
			tpblClamp01(bedRGB[2] * wetDark),
		}
		rough := tpblClamp01(tpblLerp(bedRough, 0.16+0.12*bedRough, p.wetness*0.85))
		ao := tpblClamp01(0.76 - 0.38*p.groutDepth)
		return tpblSample{
			albedo:    albedo,
			height:    bedHeight,
			roughness: rough,
			ao:        ao,
			coverage:  0.0,
		}
	}

	// Evaluate pebble surface color, mineral flecks, roughness, and height.
	stoneRGB, stoneRough, microH := tpblEvalStoneSurface(p, hit)

	// Pebble height rises cleanly out of the bed, controlled by groutDepth.
	baseLift := 0.24 + 0.16*(1.0-p.groutDepth)
	stoneH := tpblClamp01(baseLift + (0.94-baseLift)*hit.height + microH*0.035)
	if stoneH < bedHeight {
		stoneH = bedHeight
	}

	mask := hit.edgeFade
	heightVal := tpblLerp(bedHeight, stoneH, mask)

	// Crevice contact AO right around the pebble rim where it meets the bed.
	rimAO := tpblLerp(0.42+0.35*(1.0-p.groutDepth), 1.0, tpblSmoothstep(0.0, 0.32, 1.0-hit.rNorm))
	bedAO := tpblClamp01(0.76 - 0.38*p.groutDepth)
	aoVal := tpblClamp01(tpblLerp(bedAO, rimAO, mask))

	// Apply wetness: darkens porous stone & bed, lowers roughness for glossy sheen.
	wetDarkStone := 1.0 - 0.34*p.wetness
	wetDarkBed := 1.0 - 0.30*p.wetness

	shadedStone := [3]float64{
		tpblClamp01(stoneRGB[0] * wetDarkStone * (0.90 + 0.10*rimAO)),
		tpblClamp01(stoneRGB[1] * wetDarkStone * (0.90 + 0.10*rimAO)),
		tpblClamp01(stoneRGB[2] * wetDarkStone * (0.90 + 0.10*rimAO)),
	}
	shadedBed := [3]float64{
		tpblClamp01(bedRGB[0] * wetDarkBed),
		tpblClamp01(bedRGB[1] * wetDarkBed),
		tpblClamp01(bedRGB[2] * wetDarkBed),
	}

	// Stream preset adds subtle mossy patina creeping up the lower wet rim of cobbles.
	if p.preset == TexPebblePresetStream {
		mossNoise := tpblPeriodicFBM(u, v, p.gridPrimary*3, p.gridPrimary*3, 3, p.seed+9103)
		rimBand := (1.0 - tpblSmoothstep(0.0, 0.38, 1.0-hit.rNorm)) * tpblSmoothstep(0.42, 0.72, mossNoise+0.25)
		if rimBand > 0 {
			mossRGB := [3]float64{0.11, 0.21, 0.08}
			shadedStone[0] = tpblLerp(shadedStone[0], mossRGB[0], rimBand*0.55)
			shadedStone[1] = tpblLerp(shadedStone[1], mossRGB[1], rimBand*0.55)
			shadedStone[2] = tpblLerp(shadedStone[2], mossRGB[2], rimBand*0.55)
			stoneRough = tpblLerp(stoneRough, 0.72, rimBand*0.45)
		}
	}

	albedo := [3]float64{
		tpblLerp(shadedBed[0], shadedStone[0], mask),
		tpblLerp(shadedBed[1], shadedStone[1], mask),
		tpblLerp(shadedBed[2], shadedStone[2], mask),
	}

	wetStoneRough := tpblClamp01(tpblLerp(stoneRough, 0.06+0.12*stoneRough, p.wetness))
	wetBedRough := tpblClamp01(tpblLerp(bedRough, 0.16+0.12*bedRough, p.wetness*0.85))
	roughnessVal := tpblClamp01(tpblLerp(wetBedRough, wetStoneRough, mask))

	return tpblSample{
		albedo:    albedo,
		height:    heightVal,
		roughness: roughnessVal,
		ao:        aoVal,
		coverage:  mask,
	}
}

func tpblEvalLayer(p tpblParams, u, v float64, grid int, layer int, salt int64) tpblHit {
	fGrid := float64(grid)
	gx := u * fGrid
	gy := v * fGrid
	baseX := int(math.Floor(gx))
	baseY := int(math.Floor(gy))

	best := tpblHit{rNorm: 999.0}

	// Inspect 3x3 periodic neighbor cells around (baseX, baseY).
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := tpblMod(baseX+dx, grid)
			cy := tpblMod(baseY+dy, grid)

			// Presence check controlled by density (especially for secondary filler layer and zen sparse bed).
			existR := tpblHash2F(cx, cy, salt+17)
			keepThreshold := 0.98
			if layer == 1 {
				keepThreshold = 0.45 + 0.45*p.density
			} else if p.preset == TexPebblePresetZen {
				keepThreshold = 0.50 + 0.48*p.density
			} else {
				keepThreshold = 0.55 + 0.45*p.density
			}
			if existR > keepThreshold {
				continue
			}

			// Jittered pebble center in cell coordinates.
			jAmt := 0.68
			if p.preset == TexPebblePresetMosaic {
				jAmt = 0.14
			} else if p.preset == TexPebblePresetZen {
				jAmt = 0.58
			}
			jx := 0.5 + (tpblHash2F(cx, cy, salt+31)-0.5)*jAmt
			jy := 0.5 + (tpblHash2F(cx, cy, salt+53)-0.5)*jAmt

			// Mosaic adds a periodic wave/swirl shift to rows so stones flow in courtyard bands.
			bandIdx := 0
			if p.preset == TexPebblePresetMosaic {
				phase := 2.0 * math.Pi * (float64(cx) + 0.5) / fGrid * 2.0
				wave := 0.28 * math.Sin(phase)
				jy += wave
				bandIdx = tpblMod(cy, 3)
			}

			// Shortest wrapped vector from cell center to sample (gx, gy).
			centerX := float64(baseX+dx) + jx
			centerY := float64(baseY+dy) + jy
			vx := gx - centerX
			vy := gy - centerY

			// Orientation angle.
			var theta float64
			if p.preset == TexPebblePresetMosaic {
				phase := 2.0 * math.Pi * (float64(cx) + 0.5) / fGrid * 2.0
				slope := 0.28 * math.Cos(phase) * (4.0 * math.Pi / fGrid)
				theta = math.Atan(slope) + (tpblHash2F(cx, cy, salt+71)-0.5)*0.18
			} else if p.preset == TexPebblePresetZen {
				theta = (tpblHash2F(cx, cy, salt+71) - 0.5) * 0.75
			} else {
				theta = tpblHash2F(cx, cy, salt+71) * math.Pi
			}

			cosT := math.Cos(theta)
			sinT := math.Sin(theta)
			lx := vx*cosT + vy*sinT
			ly := -vx*sinT + vy*cosT

			// Pebble size & aspect ratio.
			sizeR := tpblHash2F(cx, cy, salt+97)
			aspectR := tpblHash2F(cx, cy, salt+131)

			// Base radius scales with density.
			radScale := 0.30 + 0.26*p.density
			if layer == 1 {
				radScale *= 0.78
			}
			if p.preset == TexPebblePresetMosaic {
				radScale = 0.26 + 0.20*p.density
			}
			rad := radScale * (0.72 + 0.50*sizeR)

			// Aspect ratio: rounder when roundness is high, more elongated when roundness is low or in mosaic bands.
			aspect := 1.0 + (0.20+0.55*(1.0-p.roundness))*aspectR
			if p.preset == TexPebblePresetMosaic {
				aspect = 1.35 + 0.35*aspectR
			}
			rx := rad * math.Sqrt(aspect)
			ry := rad / math.Sqrt(aspect)

			// Normalized elliptical coordinates.
			nx := lx / rx
			ny := ly / ry
			rBase := math.Sqrt(nx*nx + ny*ny)
			if rBase > 1.35 {
				continue
			}

			// Subtle organic harmonic outline perturbation (less bumpy when roundness is high).
			phi := math.Atan2(ny, nx)
			p2 := tpblHash2F(cx, cy, salt+173) * 2.0 * math.Pi
			p3 := tpblHash2F(cx, cy, salt+199) * 2.0 * math.Pi
			wobble := (1.0 - 0.65*p.roundness) * 0.14
			if p.preset == TexPebblePresetBeach {
				wobble *= 1.25
			}
			rMod := 1.0 + wobble*(0.65*math.Cos(2.0*phi+p2)+0.35*math.Cos(3.0*phi+p3))
			rNorm := rBase / rMod

			if rNorm >= 1.0+p.aaWidth {
				continue
			}

			// Rounded dome crown profile.
			rClamped := tpblClamp01(rNorm)
			domeExp := tpblLerp(0.68, 0.34, p.roundness)
			dome := math.Pow(math.Max(0.0, 1.0-rClamped*rClamped), domeExp)

			// Per-stone height variation so neighboring stones catch light differently.
			hBias := 0.74 + 0.26*tpblHash2F(cx, cy, salt+227)
			if p.preset == TexPebblePresetMosaic {
				hBias = 0.86 + 0.14*tpblHash2F(cx, cy, salt+227)
			}
			stoneHeight := dome * hBias

			edgeFade := 1.0 - tpblSmoothstep(1.0-p.aaWidth, 1.0+p.aaWidth, rNorm)
			if edgeFade <= 0 {
				continue
			}

			if !best.inside || stoneHeight*edgeFade > best.height*best.edgeFade {
				best = tpblHit{
					inside:    true,
					rNorm:     rClamped,
					dome:      dome,
					height:    stoneHeight,
					edgeFade:  edgeFade,
					cellX:     cx,
					cellY:     cy,
					layer:     layer,
					localX:    nx,
					localY:    ny,
					bandIndex: bandIdx,
				}
			}
		}
	}

	return best
}

func tpblEvalBed(p tpblParams, u, v float64) (rgb [3]float64, height float64, roughness float64) {
	fineFreq := tpblClampInt(p.gridPrimary*10, 24, 160)
	medFreq := tpblClampInt(p.gridPrimary*3, 8, 64)
	fine := tpblPeriodicFBM(u, v, fineFreq, fineFreq, 2, p.seed+3109)
	med := tpblPeriodicFBM(u, v, medFreq, medFreq, 3, p.seed+3313)

	// Bed base elevation drops as groutDepth increases.
	baseH := tpblClamp(0.28-0.22*p.groutDepth, 0.03, 0.30)

	switch p.preset {
	case TexPebblePresetZen:
		// Raked zen garden sand with periodic sinusoidal grooves.
		rakeFreq := float64(tpblClampInt(p.gridPrimary*3, 12, 64))
		warp := 0.25 * math.Sin(2.0*math.Pi*u*2.0)
		groove := 0.5 + 0.5*math.Sin(2.0*math.Pi*(v*rakeFreq+warp))
		grooveH := (groove - 0.5) * 0.08 * (0.4 + 0.6*p.groutDepth)
		height = tpblClamp01(baseH + grooveH + fine*0.025)
		tone := 0.78 + 0.06*(groove-0.5) + fine*0.045 + med*0.03
		rgb = [3]float64{
			tpblClamp01(tone * 1.02),
			tpblClamp01(tone * 0.99),
			tpblClamp01(tone * 0.92),
		}
		roughness = tpblClamp01(0.88 + fine*0.06)

	case TexPebblePresetMosaic:
		// Warm lime mortar joint bed.
		height = tpblClamp01(baseH + fine*0.02 + med*0.015)
		rgb = [3]float64{
			tpblClamp01(0.56 + fine*0.05 + med*0.03),
			tpblClamp01(0.53 + fine*0.05 + med*0.03),
			tpblClamp01(0.48 + fine*0.04 + med*0.02),
		}
		roughness = tpblClamp01(0.86 + fine*0.07)

	case TexPebblePresetBeach:
		// Dry sun-bleached coastal sand with subtle quartz/shell flecks.
		sparkle := tpblPeriodicFBM(u, v, fineFreq*2, fineFreq*2, 1, p.seed+4409)
		fleck := 0.0
		if sparkle > 0.45 {
			fleck = (sparkle - 0.45) * 0.22
		}
		height = tpblClamp01(baseH + fine*0.03 + med*0.025)
		rgb = [3]float64{
			tpblClamp01(0.74 + fine*0.06 + med*0.04 + fleck),
			tpblClamp01(0.68 + fine*0.05 + med*0.04 + fleck*0.9),
			tpblClamp01(0.57 + fine*0.05 + med*0.03 + fleck*0.7),
		}
		roughness = tpblClamp01(0.90 + fine*0.05 - fleck*0.4)

	case TexPebblePresetStream:
		// Dark wet stream silt with mossy green crevices.
		mossField := tpblPeriodicFBM(u, v, medFreq, medFreq, 3, p.seed+5501)
		mossAmt := tpblSmoothstep(0.05, 0.48, mossField+0.15)
		height = tpblClamp01(baseH + fine*0.025 + med*0.02 + mossAmt*0.02)
		silt := [3]float64{
			tpblClamp01(0.18 + fine*0.04 + med*0.03),
			tpblClamp01(0.17 + fine*0.04 + med*0.03),
			tpblClamp01(0.15 + fine*0.03 + med*0.02),
		}
		moss := [3]float64{
			tpblClamp01(0.12 + fine*0.04),
			tpblClamp01(0.24 + fine*0.06 + med*0.04),
			tpblClamp01(0.09 + fine*0.03),
		}
		rgb = [3]float64{
			tpblLerp(silt[0], moss[0], mossAmt*0.75),
			tpblLerp(silt[1], moss[1], mossAmt*0.75),
			tpblLerp(silt[2], moss[2], mossAmt*0.75),
		}
		roughness = tpblClamp01(tpblLerp(0.76, 0.84, mossAmt) + fine*0.05)

	default: // river
		// Damp warm-gray river sand.
		height = tpblClamp01(baseH + fine*0.03 + med*0.02)
		rgb = [3]float64{
			tpblClamp01(0.45 + fine*0.05 + med*0.035),
			tpblClamp01(0.41 + fine*0.05 + med*0.03),
			tpblClamp01(0.35 + fine*0.04 + med*0.025),
		}
		roughness = tpblClamp01(0.84 + fine*0.06)
	}

	return rgb, height, roughness
}

func tpblEvalStoneSurface(p tpblParams, hit tpblHit) (rgb [3]float64, roughness float64, microH float64) {
	stoneSalt := p.seed + int64(hit.layer)*65537
	paletteR := tpblHash2F(hit.cellX, hit.cellY, stoneSalt+401)
	valR := tpblHash2F(hit.cellX, hit.cellY, stoneSalt+443) - 0.5
	warmR := tpblHash2F(hit.cellX, hit.cellY, stoneSalt+467) - 0.5
	roughR := tpblHash2F(hit.cellX, hit.cellY, stoneSalt+499) - 0.5
	offX := (tpblHash2F(hit.cellX, hit.cellY, stoneSalt+521) - 0.5) * 60.0
	offY := (tpblHash2F(hit.cellX, hit.cellY, stoneSalt+547) - 0.5) * 60.0

	// Local mineral grain and subtle veins/flecks (strictly seamless because hit.cellX/Y and localX/Y wrap).
	grain := tpblFBM(hit.localX*4.5+offX, hit.localY*4.5+offY, 3, stoneSalt+601)
	fleck := tpblFBM(hit.localX*14.0+offX+11.3, hit.localY*14.0+offY-7.9, 2, stoneSalt+641)
	strata := math.Sin((hit.localX*3.2+hit.localY*1.4+grain*1.8)*math.Pi) * 0.5

	var base [3]float64
	var baseRough float64

	switch p.preset {
	case TexPebblePresetZen:
		// Polished dark slate and warm cream zen garden pebbles.
		if paletteR < 0.68 {
			// Dark charcoal / river slate.
			base = tpblPickPalette(paletteR/0.68, [][3]float64{
				{0.14, 0.15, 0.17},
				{0.19, 0.20, 0.22},
				{0.24, 0.25, 0.26},
			})
		} else {
			// Warm cream / ivory zen pebble.
			base = tpblPickPalette((paletteR-0.68)/0.32, [][3]float64{
				{0.76, 0.74, 0.69},
				{0.83, 0.80, 0.74},
			})
		}
		baseRough = 0.22

	case TexPebblePresetMosaic:
		// Banded ornamental courtyard mosaic stones (cream, slate, warm terracotta/ochre).
		switch hit.bandIndex {
		case 0:
			base = [3]float64{0.78, 0.74, 0.66}
		case 1:
			base = [3]float64{0.25, 0.27, 0.30}
		default:
			base = [3]float64{0.62, 0.45, 0.35}
		}
		baseRough = 0.40

	case TexPebblePresetBeach:
		// Sun-bleached coastal shingle with quartz/granite flecks.
		base = tpblPickPalette(paletteR, [][3]float64{
			{0.72, 0.69, 0.63},
			{0.62, 0.61, 0.59},
			{0.77, 0.70, 0.58},
			{0.53, 0.48, 0.45},
			{0.68, 0.57, 0.52},
		})
		baseRough = 0.58

	case TexPebblePresetStream:
		// Dark glossy stream cobbles and volcanic basalt shingle.
		base = tpblPickPalette(paletteR, [][3]float64{
			{0.16, 0.17, 0.19},
			{0.22, 0.23, 0.24},
			{0.28, 0.26, 0.24},
			{0.19, 0.22, 0.21},
		})
		baseRough = 0.28

	default: // river
		// Smooth multi-tone river pebbles (warm grays, ochre, slate, sandstone).
		base = tpblPickPalette(paletteR, [][3]float64{
			{0.48, 0.46, 0.42},
			{0.36, 0.37, 0.39},
			{0.58, 0.51, 0.42},
			{0.44, 0.38, 0.34},
			{0.64, 0.61, 0.56},
		})
		baseRough = 0.36
	}

	// Apply colorVariation to per-stone luminance, temperature, and internal mineral texture.
	vShift := valR * 0.24 * p.colorVariation
	wShift := warmR * 0.11 * p.colorVariation
	mineral := (grain*0.07 + strata*0.035) * (0.35 + 0.65*p.colorVariation)

	fleckBoost := 0.0
	if p.preset == TexPebblePresetBeach && math.Abs(fleck) > 0.32 {
		fleckBoost = fleck * 0.16 * (0.4 + 0.6*p.colorVariation)
	} else if math.Abs(fleck) > 0.42 {
		fleckBoost = fleck * 0.08 * p.colorVariation
	}

	rgb = [3]float64{
		tpblClamp01(base[0]*(1.0+vShift) + wShift + mineral + fleckBoost),
		tpblClamp01(base[1]*(1.0+vShift) + mineral + fleckBoost*0.95),
		tpblClamp01(base[2]*(1.0+vShift) - wShift*0.85 + mineral + fleckBoost*0.9),
	}

	roughness = tpblClamp01(baseRough + roughR*0.10 + grain*0.06 - math.Abs(fleckBoost)*0.25)
	microH = grain*0.65 + fleck*0.35
	return rgb, roughness, microH
}

func tpblPickPalette(t float64, colors [][3]float64) [3]float64 {
	if len(colors) == 0 {
		return [3]float64{0.5, 0.5, 0.5}
	}
	if len(colors) == 1 {
		return colors[0]
	}
	t = tpblClamp01(t)
	scaled := t * float64(len(colors)-1)
	i := int(math.Floor(scaled))
	if i >= len(colors)-1 {
		return colors[len(colors)-1]
	}
	f := scaled - float64(i)
	return [3]float64{
		tpblLerp(colors[i][0], colors[i+1][0], f),
		tpblLerp(colors[i][1], colors[i+1][1], f),
		tpblLerp(colors[i][2], colors[i+1][2], f),
	}
}

// --- Deterministic periodic noise and math helpers (tpbl prefix) ---

func tpblHash2U64(x, y int, seed int64) uint64 {
	h := uint64(x)*0x9e3779b185ebca87 ^ uint64(y)*0xc2b2ae3d27d4eb4f ^ uint64(seed)*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}

func tpblHash2F(x, y int, seed int64) float64 {
	return float64(tpblHash2U64(x, y, seed)>>11) / float64(uint64(1)<<53)
}

func tpblValueNoise(x, y float64, seed int64) float64 {
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)
	ux := fx * fx * (3.0 - 2.0*fx)
	uy := fy * fy * (3.0 - 2.0*fy)

	n00 := tpblHash2F(ix, iy, seed)
	n10 := tpblHash2F(ix+1, iy, seed)
	n01 := tpblHash2F(ix, iy+1, seed)
	n11 := tpblHash2F(ix+1, iy+1, seed)

	nx0 := tpblLerp(n00, n10, ux)
	nx1 := tpblLerp(n01, n11, ux)
	return tpblLerp(nx0, nx1, uy)*2.0 - 1.0
}

func tpblFBM(x, y float64, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	freq := 1.0
	for i := range octaves {
		sum += amp * tpblValueNoise(x*freq, y*freq, seed+int64(i)*1009)
		norm += amp
		amp *= 0.5
		freq *= 2.0
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func tpblPeriodicValueNoise(u, v float64, periodX, periodY int, seed int64) float64 {
	px := u * float64(periodX)
	py := v * float64(periodY)
	ix := int(math.Floor(px))
	iy := int(math.Floor(py))
	fx := px - float64(ix)
	fy := py - float64(iy)
	ux := fx * fx * (3.0 - 2.0*fx)
	uy := fy * fy * (3.0 - 2.0*fy)

	x0 := tpblMod(ix, periodX)
	x1 := tpblMod(ix+1, periodX)
	y0 := tpblMod(iy, periodY)
	y1 := tpblMod(iy+1, periodY)

	n00 := tpblHash2F(x0, y0, seed)
	n10 := tpblHash2F(x1, y0, seed)
	n01 := tpblHash2F(x0, y1, seed)
	n11 := tpblHash2F(x1, y1, seed)

	nx0 := tpblLerp(n00, n10, ux)
	nx1 := tpblLerp(n01, n11, ux)
	return tpblLerp(nx0, nx1, uy)*2.0 - 1.0
}

func tpblPeriodicFBM(u, v float64, baseX, baseY, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	px := baseX
	py := baseY
	for i := range octaves {
		sum += amp * tpblPeriodicValueNoise(u, v, px, py, seed+int64(i)*1601)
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

func tpblMod(a, m int) int {
	if m <= 0 {
		return 0
	}
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tpblLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tpblClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tpblClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tpblClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tpblSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := tpblClamp01((x - e0) / (e1 - e0))
	return t * t * (3.0 - 2.0*t)
}

func tpblQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tpblClamp01(v) * 255.0))
}

func tpblRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

func tpblMeanLuma(img *image.NRGBA) float64 {
	if img == nil {
		return 0
	}
	b := img.Bounds()
	n := b.Dx() * b.Dy()
	if n == 0 {
		return 0
	}
	sum := 0.0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			o := img.PixOffset(x, y)
			r := float64(img.Pix[o+0]) / 255.0
			g := float64(img.Pix[o+1]) / 255.0
			bl := float64(img.Pix[o+2]) / 255.0
			sum += 0.2126*r + 0.7152*g + 0.0722*bl
		}
	}
	return sum / float64(n)
}

// tpblSeamMAE computes the normalized mean absolute RGB difference across
// opposite left/right (hSeam) and top/bottom (vSeam) image borders.
func tpblSeamMAE(img *image.NRGBA) (hSeam, vSeam float64) {
	if img == nil {
		return 0, 0
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}
	hSum := 0.0
	for y := 0; y < h; y++ {
		oL := img.PixOffset(b.Min.X, b.Min.Y+y)
		oR := img.PixOffset(b.Max.X-1, b.Min.Y+y)
		for c := range 3 {
			hSum += math.Abs(float64(img.Pix[oL+c]) - float64(img.Pix[oR+c]))
		}
	}
	hSeam = hSum / (float64(h) * 3.0 * 255.0)

	vSum := 0.0
	for x := 0; x < w; x++ {
		oT := img.PixOffset(b.Min.X+x, b.Min.Y)
		oB := img.PixOffset(b.Min.X+x, b.Max.Y-1)
		for c := range 3 {
			vSum += math.Abs(float64(img.Pix[oT+c]) - float64(img.Pix[oB+c]))
		}
	}
	vSeam = vSum / (float64(w) * 3.0 * 255.0)
	return hSeam, vSeam
}
