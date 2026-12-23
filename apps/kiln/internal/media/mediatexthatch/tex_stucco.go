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

// TexStuccoPreset names a procedural stucco and plaster surface preset.
type TexStuccoPreset string

const (
	TexStuccoMediterranean TexStuccoPreset = "mediterranean"
	TexStuccoTuscan        TexStuccoPreset = "tuscan"
	TexStuccoAdobe         TexStuccoPreset = "adobe"
	TexStuccoWeathered     TexStuccoPreset = "weathered"
	TexStuccoVenetian      TexStuccoPreset = "venetian"
)

// TexStuccoMode names the primary output channel synthesized by GenerateTexStucco.
type TexStuccoMode string

const (
	TexStuccoModeAlbedo    TexStuccoMode = "albedo"
	TexStuccoModeNormal    TexStuccoMode = "normal"
	TexStuccoModeRoughness TexStuccoMode = "roughness"
	TexStuccoModeHeight    TexStuccoMode = "height"
	TexStuccoModeAO        TexStuccoMode = "ao"
)

const (
	DefaultTexStuccoWidth          = 512
	DefaultTexStuccoHeight         = 512
	MinTexStuccoDim                = 1
	MaxTexStuccoDim                = 4096
	DefaultTexStuccoPreset         = TexStuccoMediterranean
	DefaultTexStuccoMode           = TexStuccoModeAlbedo
	DefaultTexStuccoScale          = 4.0
	MinTexStuccoScale              = 0.5
	MaxTexStuccoScale              = 32.0
	DefaultTexStuccoTrowelStrength = 0.5
	MinTexStuccoTrowelStrength     = 0.0
	MaxTexStuccoTrowelStrength     = 1.0
	DefaultTexStuccoGrit           = 0.4
	MinTexStuccoGrit               = 0.0
	MaxTexStuccoGrit               = 1.0
	DefaultTexStuccoCrackDensity   = 0.25
	MinTexStuccoCrackDensity       = 0.0
	MaxTexStuccoCrackDensity       = 1.0
	DefaultTexStuccoWeathering     = 0.3
	MinTexStuccoWeathering         = 0.0
	MaxTexStuccoWeathering         = 1.0
	DefaultTexStuccoSeed           = int64(1)
)

// ListTexStuccoPresets returns all supported stucco presets in canonical order.
func ListTexStuccoPresets() []string {
	return []string{
		string(TexStuccoMediterranean),
		string(TexStuccoTuscan),
		string(TexStuccoAdobe),
		string(TexStuccoWeathered),
		string(TexStuccoVenetian),
	}
}

// ParseTexStuccoPreset validates and normalizes a stucco preset name.
func ParseTexStuccoPreset(raw string) (TexStuccoPreset, error) {
	p := TexStuccoPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexStuccoMediterranean, TexStuccoTuscan, TexStuccoAdobe, TexStuccoWeathered, TexStuccoVenetian:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex stucco preset %q (want %s)", raw, strings.Join(ListTexStuccoPresets(), ", "))
	}
}

// ListTexStuccoModes returns all supported output channel modes in canonical order.
func ListTexStuccoModes() []string {
	return []string{
		string(TexStuccoModeAlbedo),
		string(TexStuccoModeNormal),
		string(TexStuccoModeRoughness),
		string(TexStuccoModeHeight),
		string(TexStuccoModeAO),
	}
}

// ParseTexStuccoMode validates and normalizes a stucco output mode.
func ParseTexStuccoMode(raw string) (TexStuccoMode, error) {
	m := TexStuccoMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexStuccoModeAlbedo, TexStuccoModeNormal, TexStuccoModeRoughness, TexStuccoModeHeight, TexStuccoModeAO:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex stucco mode %q (want %s)", raw, strings.Join(ListTexStuccoModes(), ", "))
	}
}

// TexStuccoOptions configures GenerateTexStucco, GenerateTexStuccoSet, and GenerateTexStuccoFiles.
// Zero-value fields use defaults; set the *Set flags to explicitly pass 0 for float parameters.
type TexStuccoOptions struct {
	Width             int
	Height            int
	Preset            TexStuccoPreset
	Mode              TexStuccoMode
	Scale             float64
	TrowelStrength    float64
	TrowelStrengthSet bool
	Grit              float64
	GritSet           bool
	CrackDensity      float64
	CrackDensitySet   bool
	Weathering        float64
	WeatheringSet     bool
	Seed              int64
}

// DefaultTexStuccoOptions returns TexStuccoOptions populated with defaults.
func DefaultTexStuccoOptions() TexStuccoOptions {
	return TexStuccoOptions{
		Width:             DefaultTexStuccoWidth,
		Height:            DefaultTexStuccoHeight,
		Preset:            DefaultTexStuccoPreset,
		Mode:              DefaultTexStuccoMode,
		Scale:             DefaultTexStuccoScale,
		TrowelStrength:    DefaultTexStuccoTrowelStrength,
		TrowelStrengthSet: true,
		Grit:              DefaultTexStuccoGrit,
		GritSet:           true,
		CrackDensity:      DefaultTexStuccoCrackDensity,
		CrackDensitySet:   true,
		Weathering:        DefaultTexStuccoWeathering,
		WeatheringSet:     true,
		Seed:              DefaultTexStuccoSeed,
	}
}

// TexStuccoOutputs specifies the primary output path and optional companion PBR map paths.
type TexStuccoOutputs struct {
	Primary   string
	Normal    string
	Roughness string
	Height    string
	AO        string
}

// TexStuccoMaps holds the rendered PBR images from a single evaluation pass.
type TexStuccoMaps struct {
	Primary   *image.NRGBA
	Albedo    *image.NRGBA
	Normal    *image.NRGBA
	Roughness *image.NRGBA
	Height    *image.NRGBA
	AO        *image.NRGBA
}

// TexStuccoReport summarizes a generated procedural stucco PBR texture set.
type TexStuccoReport struct {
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
	TrowelStrength   float64 `json:"trowelStrength"`
	Grit             float64 `json:"grit"`
	CrackDensity     float64 `json:"crackDensity"`
	Weathering       float64 `json:"weathering"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	CrackCoverage    float64 `json:"crackCoverage"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tstcParams struct {
	width          int
	height         int
	preset         TexStuccoPreset
	mode           TexStuccoMode
	scale          float64
	baseFreq       int
	trowelStrength float64
	grit           float64
	crackDensity   float64
	weathering     float64
	seed           int64
}

type tstcSample struct {
	albedo    [3]float64
	height    float64
	roughness float64
	crack     float64
	cavity    float64
}

// GenerateTexStucco synthesizes a single seamless procedural stucco PBR map
// according to opts.Mode.
func GenerateTexStucco(opts TexStuccoOptions) (*image.NRGBA, TexStuccoReport, error) {
	p, err := tstcResolveParams(opts)
	if err != nil {
		return nil, TexStuccoReport{}, err
	}
	wantAlbedo := p.mode == TexStuccoModeAlbedo
	wantNormal := p.mode == TexStuccoModeNormal
	wantRoughness := p.mode == TexStuccoModeRoughness
	wantHeight := p.mode == TexStuccoModeHeight
	wantAO := p.mode == TexStuccoModeAO

	maps, report := tstcRender(p, wantAlbedo, wantNormal, wantRoughness, wantHeight, wantAO)
	return maps.Primary, report, nil
}

// GenerateTexStuccoSet synthesizes the primary mode image plus any requested
// companion PBR maps (normal, roughness, height, AO) in a single evaluation pass.
func GenerateTexStuccoSet(opts TexStuccoOptions, wantNormal, wantRoughness, wantHeight, wantAO bool) (TexStuccoMaps, TexStuccoReport, error) {
	p, err := tstcResolveParams(opts)
	if err != nil {
		return TexStuccoMaps{}, TexStuccoReport{}, err
	}
	wantAlbedo := p.mode == TexStuccoModeAlbedo
	switch p.mode {
	case TexStuccoModeNormal:
		wantNormal = true
	case TexStuccoModeRoughness:
		wantRoughness = true
	case TexStuccoModeHeight:
		wantHeight = true
	case TexStuccoModeAO:
		wantAO = true
	}
	maps, report := tstcRender(p, wantAlbedo, wantNormal, wantRoughness, wantHeight, wantAO)
	return maps, report, nil
}

// GenerateTexStuccoFiles generates a seamless stucco texture and writes the
// primary PNG plus any requested companion PBR maps.
func GenerateTexStuccoFiles(out TexStuccoOutputs, opts TexStuccoOptions) (TexStuccoReport, error) {
	if strings.TrimSpace(out.Primary) == "" {
		return TexStuccoReport{}, fmt.Errorf("media: primary output path is required")
	}
	wantNormal := strings.TrimSpace(out.Normal) != ""
	wantRoughness := strings.TrimSpace(out.Roughness) != ""
	wantHeight := strings.TrimSpace(out.Height) != ""
	wantAO := strings.TrimSpace(out.AO) != ""

	maps, report, err := GenerateTexStuccoSet(opts, wantNormal, wantRoughness, wantHeight, wantAO)
	if err != nil {
		return TexStuccoReport{}, err
	}

	if err := tstcWritePNGFile(out.Primary, maps.Primary); err != nil {
		return TexStuccoReport{}, err
	}
	report.Output = out.Primary

	if wantNormal {
		if err := tstcWritePNGFile(out.Normal, maps.Normal); err != nil {
			return TexStuccoReport{}, err
		}
		report.OutNormal = out.Normal
	}
	if wantRoughness {
		if err := tstcWritePNGFile(out.Roughness, maps.Roughness); err != nil {
			return TexStuccoReport{}, err
		}
		report.OutRoughness = out.Roughness
	}
	if wantHeight {
		if err := tstcWritePNGFile(out.Height, maps.Height); err != nil {
			return TexStuccoReport{}, err
		}
		report.OutHeight = out.Height
	}
	if wantAO {
		if err := tstcWritePNGFile(out.AO, maps.AO); err != nil {
			return TexStuccoReport{}, err
		}
		report.OutAO = out.AO
	}
	return report, nil
}

func tstcWritePNGFile(path string, img *image.NRGBA) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(path, img)
}

func tstcResolveParams(opts TexStuccoOptions) (tstcParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexStuccoWidth
	}
	if w < MinTexStuccoDim || w > MaxTexStuccoDim {
		return tstcParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexStuccoDim, MaxTexStuccoDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexStuccoHeight
	}
	if h < MinTexStuccoDim || h > MaxTexStuccoDim {
		return tstcParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexStuccoDim, MaxTexStuccoDim, h)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexStuccoPreset
	}
	preset, err := ParseTexStuccoPreset(string(preset))
	if err != nil {
		return tstcParams{}, fmt.Errorf("media: %w", err)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexStuccoMode
	}
	mode, err = ParseTexStuccoMode(string(mode))
	if err != nil {
		return tstcParams{}, fmt.Errorf("media: %w", err)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexStuccoScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < MinTexStuccoScale || scale > MaxTexStuccoScale {
		return tstcParams{}, fmt.Errorf("media: scale must be between %g and %g, got %v", MinTexStuccoScale, MaxTexStuccoScale, scale)
	}

	trowel := opts.TrowelStrength
	if !opts.TrowelStrengthSet && trowel == 0 {
		trowel = DefaultTexStuccoTrowelStrength
	}
	if math.IsNaN(trowel) || math.IsInf(trowel, 0) || trowel < MinTexStuccoTrowelStrength || trowel > MaxTexStuccoTrowelStrength {
		return tstcParams{}, fmt.Errorf("media: trowel strength must be between %g and %g, got %v", MinTexStuccoTrowelStrength, MaxTexStuccoTrowelStrength, trowel)
	}

	grit := opts.Grit
	if !opts.GritSet && grit == 0 {
		grit = DefaultTexStuccoGrit
	}
	if math.IsNaN(grit) || math.IsInf(grit, 0) || grit < MinTexStuccoGrit || grit > MaxTexStuccoGrit {
		return tstcParams{}, fmt.Errorf("media: grit must be between %g and %g, got %v", MinTexStuccoGrit, MaxTexStuccoGrit, grit)
	}

	cracks := opts.CrackDensity
	if !opts.CrackDensitySet && cracks == 0 {
		cracks = DefaultTexStuccoCrackDensity
	}
	if math.IsNaN(cracks) || math.IsInf(cracks, 0) || cracks < MinTexStuccoCrackDensity || cracks > MaxTexStuccoCrackDensity {
		return tstcParams{}, fmt.Errorf("media: crack density must be between %g and %g, got %v", MinTexStuccoCrackDensity, MaxTexStuccoCrackDensity, cracks)
	}

	weathering := opts.Weathering
	if !opts.WeatheringSet && weathering == 0 {
		weathering = DefaultTexStuccoWeathering
	}
	if math.IsNaN(weathering) || math.IsInf(weathering, 0) || weathering < MinTexStuccoWeathering || weathering > MaxTexStuccoWeathering {
		return tstcParams{}, fmt.Errorf("media: weathering must be between %g and %g, got %v", MinTexStuccoWeathering, MaxTexStuccoWeathering, weathering)
	}

	// Quantize spatial frequency to an integer period >= 1 for strict periodic wrap.
	baseFreq := int(math.Round(scale))
	if baseFreq < 1 {
		baseFreq = 1
	}

	return tstcParams{
		width:          w,
		height:         h,
		preset:         preset,
		mode:           mode,
		scale:          scale,
		baseFreq:       baseFreq,
		trowelStrength: trowel,
		grit:           grit,
		crackDensity:   cracks,
		weathering:     weathering,
		seed:           opts.Seed,
	}, nil
}

func tstcRender(p tstcParams, wantAlbedo, wantNormal, wantRoughness, wantHeight, wantAO bool) (TexStuccoMaps, TexStuccoReport) {
	rect := image.Rect(0, 0, p.width, p.height)
	var maps TexStuccoMaps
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

	total := p.width * p.height
	needHeightBuf := wantNormal || wantAO
	var heightBuf []float64
	var cavityBuf []float64
	if needHeightBuf {
		heightBuf = make([]float64, total)
	}
	if wantAO {
		cavityBuf = make([]float64, total)
	}

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)
	roughSum := 0.0
	crackSum := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * p.width
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := tstcEval(p, u, v)
			roughSum += s.roughness
			crackSum += s.crack

			if needHeightBuf {
				heightBuf[rowOff+x] = s.height
			}
			if wantAO {
				cavityBuf[rowOff+x] = s.cavity
			}
			if maps.Albedo != nil {
				o := y*maps.Albedo.Stride + x*4
				maps.Albedo.Pix[o+0] = tstcQuantizeU8(s.albedo[0])
				maps.Albedo.Pix[o+1] = tstcQuantizeU8(s.albedo[1])
				maps.Albedo.Pix[o+2] = tstcQuantizeU8(s.albedo[2])
				maps.Albedo.Pix[o+3] = 255
			}
			if maps.Roughness != nil {
				g := tstcQuantizeU8(s.roughness)
				o := y*maps.Roughness.Stride + x*4
				maps.Roughness.Pix[o+0] = g
				maps.Roughness.Pix[o+1] = g
				maps.Roughness.Pix[o+2] = g
				maps.Roughness.Pix[o+3] = 255
			}
			if maps.Height != nil {
				g := tstcQuantizeU8(s.height)
				o := y*maps.Height.Stride + x*4
				maps.Height.Pix[o+0] = g
				maps.Height.Pix[o+1] = g
				maps.Height.Pix[o+2] = g
				maps.Height.Pix[o+3] = 255
			}
		}
	}

	if maps.Normal != nil {
		tstcBuildNormalMap(maps.Normal, heightBuf, p.width, p.height, tstcNormalStrength(p))
	}
	if maps.AO != nil {
		tstcBuildAOMap(maps.AO, heightBuf, cavityBuf, p.width, p.height)
	}

	switch p.mode {
	case TexStuccoModeNormal:
		maps.Primary = maps.Normal
	case TexStuccoModeRoughness:
		maps.Primary = maps.Roughness
	case TexStuccoModeHeight:
		maps.Primary = maps.Height
	case TexStuccoModeAO:
		maps.Primary = maps.AO
	default:
		maps.Primary = maps.Albedo
	}

	totalPx := float64(total)
	meanLuma := tstcMeanLuma(maps.Primary)
	hSeam, vSeam := tstcSeamMAE(maps.Primary)

	report := TexStuccoReport{
		Width:            p.width,
		Height:           p.height,
		Preset:           string(p.preset),
		Mode:             string(p.mode),
		Scale:            p.scale,
		TrowelStrength:   p.trowelStrength,
		Grit:             p.grit,
		CrackDensity:     p.crackDensity,
		Weathering:       p.weathering,
		Seed:             p.seed,
		MeanLuminance:    tstcRound6(meanLuma),
		MeanRoughness:    tstcRound6(roughSum / totalPx),
		CrackCoverage:    tstcRound6(crackSum / totalPx),
		SeamlessEdgeDiff: tstcRound6(0.5 * (hSeam + vSeam)),
	}
	return maps, report
}

func tstcNormalStrength(p tstcParams) float64 {
	// Scale gradient strength with resolution so normals remain consistent across sizes.
	resScale := float64(p.width+p.height) / 512.0
	if resScale < 0.25 {
		resScale = 0.25
	}
	base := 3.2
	switch p.preset {
	case TexStuccoMediterranean:
		base = 2.6
	case TexStuccoTuscan:
		base = 3.8
	case TexStuccoAdobe:
		base = 4.4
	case TexStuccoWeathered:
		base = 4.8
	case TexStuccoVenetian:
		base = 1.6
	}
	return base * resScale
}

// tstcBuildNormalMap computes a strictly seamless tangent-space normal map from
// a periodic scalar height field using wrapped 3x3 Sobel derivatives.
func tstcBuildNormalMap(dst *image.NRGBA, h []float64, w, ht int, strength float64) {
	for y := range ht {
		ym := (y - 1 + ht) % ht
		yp := (y + 1) % ht
		rowM := ym * w
		row0 := y * w
		rowP := yp * w
		for x := range w {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w

			tl := h[rowM+xm]
			tc := h[rowM+x]
			tr := h[rowM+xp]
			ml := h[row0+xm]
			mr := h[row0+xp]
			bl := h[rowP+xm]
			bc := h[rowP+x]
			br := h[rowP+xp]

			dx := (tr + 2.0*mr + br) - (tl + 2.0*ml + bl)
			dy := (bl + 2.0*bc + br) - (tl + 2.0*tc + tr)

			nx := -dx * strength * 0.25
			ny := -dy * strength * 0.25
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			o := y*dst.Stride + x*4
			dst.Pix[o+0] = tstcQuantizeU8(0.5*nx + 0.5)
			dst.Pix[o+1] = tstcQuantizeU8(0.5*ny + 0.5)
			dst.Pix[o+2] = tstcQuantizeU8(0.5*nz + 0.5)
			dst.Pix[o+3] = 255
		}
	}
}

// tstcBuildAOMap computes a strictly seamless ambient occlusion map by comparing
// each pixel's height against wrapped multi-ring neighborhood averages plus local cavity.
func tstcBuildAOMap(dst *image.NRGBA, h, cavity []float64, w, ht int) {
	offsets := [8][2]int{
		{-1, 0}, {1, 0}, {0, -1}, {0, 1},
		{-2, -2}, {2, -2}, {-2, 2}, {2, 2},
	}
	for y := range ht {
		row0 := y * w
		for x := range w {
			center := h[row0+x]
			occ := 0.0
			for _, d := range offsets {
				nx := (x + d[0]%w + w) % w
				ny := (y + d[1]%ht + ht) % ht
				diff := h[ny*w+nx] - center
				if diff > 0 {
					occ += diff
				}
			}
			occ = (occ / float64(len(offsets))) * 2.4
			ao := tstcClamp01(1.0 - occ - cavity[row0+x]*0.45)
			g := tstcQuantizeU8(ao)
			o := y*dst.Stride + x*4
			dst.Pix[o+0] = g
			dst.Pix[o+1] = g
			dst.Pix[o+2] = g
			dst.Pix[o+3] = 255
		}
	}
}

func tstcEval(p tstcParams, u, v float64) tstcSample {
	u -= math.Floor(u)
	v -= math.Floor(v)

	bf := p.baseFreq
	gritFreq := tstcClampInt(bf*10, 16, 128)
	fineGritFreq := tstcClampInt(bf*22, 32, 256)

	// Shared strictly periodic multi-scale fields.
	broadWall := tstcPeriodicFBM(u, v, bf, bf, 3, p.seed+101)
	midMottle := tstcPeriodicFBM(u, v, bf*2, bf*2, 4, p.seed+211)
	trowelWave, trowelRidge, trowelStreak := tstcTrowelField(u, v, bf, p.seed+307)
	mineralGrit := tstcPeriodicFBM(u, v, gritFreq, gritFreq, 2, p.seed+409)
	fineGrain := tstcPeriodicValue(u, v, fineGritFreq, fineGritFreq, p.seed+503)*2.0 - 1.0

	// Domain-warped periodic Worley crack network.
	warpAmp := 0.045 / float64(bf)
	wu := u + warpAmp*midMottle
	wv := v + warpAmp*tstcPeriodicFBM(u, v, bf*2, bf*2, 3, p.seed+613)
	crackCells := tstcClampInt(bf*2, 2, 48)
	_, _, crackEdge, _ := tstcPeriodicWorley(wu, wv, crackCells, crackCells, p.seed+709)

	// Micro-pitting (air bubbles / lime pinholes).
	pitFreq := tstcClampInt(bf*8, 12, 96)
	pitF1, _, _, pitID := tstcPeriodicWorley(u, v, pitFreq, pitFreq, p.seed+821)
	pitHash := tstcHash1F(pitID, p.seed+911)
	microPit := 0.0
	if pitHash > 0.62 {
		pitRadius := 0.14 + 0.12*(pitHash-0.62)/0.38
		if pitF1 < pitRadius {
			microPit = 1.0 - tstcSmoothstep(0.0, pitRadius, pitF1)
		}
	}

	switch p.preset {
	case TexStuccoTuscan:
		return tstcEvalTuscan(p, u, v, broadWall, midMottle, trowelWave, trowelRidge, mineralGrit, fineGrain, crackEdge, microPit)
	case TexStuccoAdobe:
		return tstcEvalAdobe(p, u, v, broadWall, midMottle, trowelWave, trowelRidge, mineralGrit, fineGrain, crackEdge, microPit)
	case TexStuccoWeathered:
		return tstcEvalWeathered(p, u, v, broadWall, midMottle, trowelWave, trowelRidge, mineralGrit, fineGrain, crackEdge, microPit)
	case TexStuccoVenetian:
		return tstcEvalVenetian(p, u, v, broadWall, midMottle, trowelWave, trowelRidge, trowelStreak, mineralGrit, fineGrain, crackEdge)
	default:
		return tstcEvalMediterranean(p, u, v, broadWall, midMottle, trowelWave, trowelRidge, mineralGrit, fineGrain, crackEdge, microPit)
	}
}

// Mediterranean: sun-baked Greek whitewashed lime plaster with subtle trowel sweeps and gentle micro-pitting.
func tstcEvalMediterranean(p tstcParams, u, v, broadWall, midMottle, trowelWave, trowelRidge, mineralGrit, fineGrain, crackEdge, microPit float64) tstcSample {
	crackMask := 0.0
	if p.crackDensity > 0 {
		thresh := 0.008 + 0.022*p.crackDensity
		mod := tstcPeriodicFBM(u, v, p.baseFreq, p.baseFreq, 2, p.seed+1103)
		if mod > 0.35-0.75*p.crackDensity {
			crackMask = (1.0 - tstcSmoothstep(0.0, thresh, crackEdge)) * (0.45 + 0.55*p.crackDensity)
		}
	}

	// Sun-bleached chalky lime wash palette.
	baseA := [3]float64{0.955, 0.942, 0.910}
	baseB := [3]float64{0.895, 0.875, 0.832}
	warmDust := [3]float64{0.810, 0.770, 0.700}

	washT := tstcClamp01(0.5 + 0.35*broadWall + 0.25*midMottle)
	col := tstcLerpRGB(baseA, baseB, washT)

	// Gentle sun-chalking & dust accumulation in recesses.
	weatherPatch := tstcClamp01(0.5 + 0.5*tstcPeriodicFBM(u, v, p.baseFreq, p.baseFreq, 3, p.seed+1201))
	dustFactor := weatherPatch * p.weathering * 0.22
	col = tstcLerpRGB(col, warmDust, dustFactor)

	// Subtle trowel sheen brightening on ridge crests, slight darkening in pits and cracks.
	crestTint := (trowelRidge - 0.3) * 0.03 * p.trowelStrength
	gritTint := (mineralGrit*0.018 + fineGrain*0.010) * p.grit
	pitDark := microPit * (0.08 + 0.06*p.weathering)
	crackDark := crackMask * 0.22

	albedo := [3]float64{
		tstcClamp01(col[0] + crestTint + gritTint - pitDark - crackDark),
		tstcClamp01(col[1] + crestTint + gritTint - pitDark - crackDark),
		tstcClamp01(col[2] + crestTint*0.9 + gritTint - pitDark*1.05 - crackDark),
	}

	height := tstcClamp01(
		0.56 +
			0.11*broadWall +
			0.14*trowelWave*p.trowelStrength +
			0.07*trowelRidge*p.trowelStrength +
			0.045*mineralGrit*p.grit +
			0.020*fineGrain*p.grit -
			0.12*microPit -
			0.26*crackMask,
	)

	roughness := tstcClamp01(
		0.76 +
			0.06*midMottle +
			0.08*p.grit*(0.5+0.5*mineralGrit) -
			0.06*trowelRidge*p.trowelStrength +
			0.08*microPit +
			0.12*crackMask +
			0.05*p.weathering*weatherPatch,
	)

	cavity := tstcClamp01(0.65*crackMask + 0.45*microPit)
	return tstcSample{albedo: albedo, height: height, roughness: roughness, crack: crackMask, cavity: cavity}
}

// Tuscan: warm ochre/terracotta hand-troweled stucco with mottled patina and mineral grain.
func tstcEvalTuscan(p tstcParams, u, v, broadWall, midMottle, trowelWave, trowelRidge, mineralGrit, fineGrain, crackEdge, microPit float64) tstcSample {
	crackMask := 0.0
	if p.crackDensity > 0 {
		thresh := 0.010 + 0.028*p.crackDensity
		mod := tstcPeriodicFBM(u, v, p.baseFreq, p.baseFreq, 2, p.seed+2111)
		if mod > 0.25-0.80*p.crackDensity {
			crackMask = (1.0 - tstcSmoothstep(0.0, thresh, crackEdge)) * (0.50 + 0.50*p.crackDensity)
		}
	}

	ochre := [3]float64{0.825, 0.565, 0.345}
	terracotta := [3]float64{0.710, 0.405, 0.235}
	sunGold := [3]float64{0.875, 0.695, 0.465}
	patinaLime := [3]float64{0.835, 0.775, 0.665}

	mottle1 := tstcClamp01(0.5 + 0.55*broadWall + 0.35*midMottle)
	mottle2 := tstcClamp01(0.5 + 0.5*tstcPeriodicFBM(u, v, p.baseFreq*2, p.baseFreq*2, 3, p.seed+2207))
	col := tstcLerpRGB(terracotta, ochre, mottle1)
	col = tstcLerpRGB(col, sunGold, mottle2*0.35)

	// Mineral lime patina mottling driven by weathering.
	patina := tstcSmoothstep(0.45, 0.85, mottle2) * p.weathering * 0.42
	col = tstcLerpRGB(col, patinaLime, patina)

	// Warm quartz & dark mineral sand specks.
	speck := tstcClamp01(fineGrain*0.5 + 0.5)
	mineralShift := (mineralGrit*0.045 + (speck-0.5)*0.055) * p.grit
	ridgeHighlight := (trowelRidge - 0.25) * 0.055 * p.trowelStrength
	crackDark := crackMask * 0.28
	pitDark := microPit * 0.10

	albedo := [3]float64{
		tstcClamp01(col[0] + ridgeHighlight + mineralShift - crackDark - pitDark),
		tstcClamp01(col[1] + ridgeHighlight*0.85 + mineralShift*0.85 - crackDark*0.9 - pitDark),
		tstcClamp01(col[2] + ridgeHighlight*0.65 + mineralShift*0.7 - crackDark*0.8 - pitDark),
	}

	height := tstcClamp01(
		0.52 +
			0.14*broadWall +
			0.20*trowelWave*p.trowelStrength +
			0.10*trowelRidge*p.trowelStrength +
			0.075*mineralGrit*p.grit +
			0.035*fineGrain*p.grit -
			0.10*microPit -
			0.30*crackMask,
	)

	roughness := tstcClamp01(
		0.72 +
			0.07*midMottle +
			0.12*p.grit*(0.5+0.5*mineralGrit) -
			0.08*trowelRidge*p.trowelStrength +
			0.08*p.weathering*patina +
			0.14*crackMask,
	)

	cavity := tstcClamp01(0.70*crackMask + 0.40*microPit)
	return tstcSample{albedo: albedo, height: height, roughness: roughness, crack: crackMask, cavity: cavity}
}

// Adobe: earthy southwestern mud-plaster wall with straw flecks, soft undulating bumps, and sun-dried cracks.
func tstcEvalAdobe(p tstcParams, u, v, broadWall, midMottle, trowelWave, trowelRidge, mineralGrit, fineGrain, crackEdge, microPit float64) tstcSample {
	// Sun-dried mud shrinkage cracks (wider and more organic than lime hairline cracks).
	crackMask := 0.0
	if p.crackDensity > 0 {
		thresh := 0.014 + 0.042*p.crackDensity
		mod := tstcPeriodicFBM(u, v, p.baseFreq, p.baseFreq, 2, p.seed+3109)
		if mod > 0.15-0.85*p.crackDensity {
			crackMask = (1.0 - tstcSmoothstep(0.0, thresh, crackEdge)) * (0.55 + 0.45*p.crackDensity)
		}
	}

	// Chopped golden straw flecks embedded in the clay wall.
	strawFreq := tstcClampInt(p.baseFreq*6, 12, 72)
	strawMask := tstcStrawFlecks(u, v, strawFreq, p.seed+3203)

	clayLight := [3]float64{0.735, 0.565, 0.420}
	clayDark := [3]float64{0.585, 0.420, 0.295}
	strawCol := [3]float64{0.845, 0.745, 0.525}
	rainWash := [3]float64{0.515, 0.375, 0.270}

	// Soft undulating hand-shaped wall lumps.
	lump := tstcPeriodicFBM(u, v, p.baseFreq, p.baseFreq, 2, p.seed+3307)
	col := tstcLerpRGB(clayDark, clayLight, tstcClamp01(0.5+0.45*broadWall+0.3*midMottle))

	// Vertical rain-wash weathering streaks.
	streak := tstcClamp01(0.5 + 0.5*tstcPeriodicFBM(u, v, p.baseFreq*3, p.baseFreq, 3, p.seed+3407))
	col = tstcLerpRGB(col, rainWash, streak*p.weathering*0.32)

	// Embed straw flecks (less visible inside deep cracks).
	strawVis := strawMask * (1.0 - 0.8*crackMask)
	col = tstcLerpRGB(col, strawCol, strawVis*0.78)

	gritShift := (mineralGrit*0.04 + fineGrain*0.03) * p.grit
	crackDark := crackMask * 0.30
	pitDark := microPit * 0.08

	albedo := [3]float64{
		tstcClamp01(col[0] + gritShift - crackDark - pitDark),
		tstcClamp01(col[1] + gritShift*0.9 - crackDark*0.95 - pitDark),
		tstcClamp01(col[2] + gritShift*0.8 - crackDark*0.9 - pitDark),
	}

	height := tstcClamp01(
		0.54 +
			0.18*lump +
			0.14*trowelWave*p.trowelStrength +
			0.05*trowelRidge*p.trowelStrength +
			0.07*mineralGrit*p.grit +
			0.03*fineGrain*p.grit +
			0.04*strawVis -
			0.09*microPit -
			0.34*crackMask,
	)

	roughness := tstcClamp01(
		0.84 +
			0.05*midMottle +
			0.08*p.grit*(0.5+0.5*mineralGrit) -
			0.10*strawVis +
			0.05*p.weathering*streak +
			0.10*crackMask,
	)

	cavity := tstcClamp01(0.80*crackMask + 0.35*microPit)
	return tstcSample{albedo: albedo, height: height, roughness: roughness, crack: crackMask, cavity: cavity}
}

// Weathered: aged flaking stucco with hairline crazing cracks, damp staining, and exposed gritty undercoat patches.
func tstcEvalWeathered(p tstcParams, u, v, broadWall, midMottle, trowelWave, trowelRidge, mineralGrit, fineGrain, crackEdge, microPit float64) tstcSample {
	// Flaking / spalling patch field revealing recessed gritty undercoat.
	spallNoise := 0.5 + 0.5*tstcPeriodicFBM(u, v, p.baseFreq, p.baseFreq, 4, p.seed+4111)
	spallDetail := 0.5 + 0.5*tstcPeriodicFBM(u, v, p.baseFreq*3, p.baseFreq*3, 3, p.seed+4217)
	spallField := 0.65*spallNoise + 0.35*spallDetail
	spallThresh := 0.78 - 0.36*p.weathering
	undercoatMask := tstcSmoothstep(spallThresh-0.035, spallThresh+0.035, spallField)
	// Raised flaky lip right at the boundary of exposed undercoat.
	flakeLip := 4.0 * undercoatMask * (1.0 - undercoatMask)

	// Dense hairline crazing cracks on the remaining topcoat.
	crackMask := 0.0
	if p.crackDensity > 0 {
		thresh := 0.012 + 0.036*p.crackDensity
		c1 := 1.0 - tstcSmoothstep(0.0, thresh, crackEdge)
		// Secondary finer crazing network.
		fineCells := tstcClampInt(p.baseFreq*4, 4, 64)
		_, _, fineEdge, _ := tstcPeriodicWorley(u, v, fineCells, fineCells, p.seed+4327)
		c2 := (1.0 - tstcSmoothstep(0.0, thresh*0.65, fineEdge)) * 0.65
		crackMask = tstcClamp01(math.Max(c1, c2)) * (1.0 - 0.65*undercoatMask) * (0.45 + 0.55*p.crackDensity)
	}

	topCoatA := [3]float64{0.835, 0.805, 0.745}
	topCoatB := [3]float64{0.745, 0.705, 0.640}
	underCoatA := [3]float64{0.525, 0.495, 0.455}
	underCoatB := [3]float64{0.405, 0.380, 0.350}
	dampStain := [3]float64{0.355, 0.360, 0.305}

	topCol := tstcLerpRGB(topCoatB, topCoatA, tstcClamp01(0.5+0.4*broadWall+0.3*midMottle))
	underCol := tstcLerpRGB(underCoatB, underCoatA, tstcClamp01(0.5+0.5*mineralGrit+0.35*fineGrain))
	col := tstcLerpRGB(topCol, underCol, undercoatMask)

	// Vertical damp staining streaks driven by weathering.
	dampNoise := tstcClamp01(0.5 + 0.5*tstcPeriodicFBM(u, v, p.baseFreq*2, p.baseFreq, 4, p.seed+4409))
	dampMask := tstcSmoothstep(0.38, 0.82, dampNoise) * p.weathering * 0.58
	col = tstcLerpRGB(col, dampStain, dampMask)

	gritShift := (mineralGrit*0.04 + fineGrain*0.035) * (p.grit + 0.5*undercoatMask)
	crackDark := crackMask * 0.32
	lipShade := flakeLip * 0.08
	pitDark := microPit * 0.10

	albedo := [3]float64{
		tstcClamp01(col[0] + gritShift - crackDark - lipShade - pitDark),
		tstcClamp01(col[1] + gritShift - crackDark - lipShade - pitDark),
		tstcClamp01(col[2] + gritShift - crackDark - lipShade - pitDark),
	}

	topH := 0.68 + 0.10*broadWall + 0.12*trowelWave*p.trowelStrength + 0.06*trowelRidge*p.trowelStrength + 0.04*mineralGrit*p.grit
	underH := 0.34 + 0.08*broadWall + 0.11*mineralGrit*(0.5+0.5*p.grit) + 0.055*fineGrain*(0.5+0.5*p.grit)
	height := tstcClamp01(tstcLerp(topH, underH, undercoatMask) + 0.03*flakeLip - 0.10*microPit - 0.28*crackMask)

	topR := 0.75 + 0.08*p.grit*(0.5+0.5*mineralGrit) - 0.05*trowelRidge*p.trowelStrength
	underR := 0.91 + 0.06*fineGrain
	roughness := tstcClamp01(tstcLerp(topR, underR, undercoatMask) + 0.08*crackMask - 0.08*dampMask)

	cavity := tstcClamp01(0.75*crackMask + 0.55*flakeLip + 0.35*microPit)
	return tstcSample{albedo: albedo, height: height, roughness: roughness, crack: crackMask, cavity: cavity}
}

// Venetian: layered satin-burnished marmorino plaster with subtle directional trowel sheen and low-roughness polished streaks.
func tstcEvalVenetian(p tstcParams, u, v, broadWall, midMottle, trowelWave, trowelRidge, trowelStreak, mineralGrit, fineGrain, crackEdge float64) tstcSample {
	// Very fine hairline crazing only when crackDensity is non-zero.
	crackMask := 0.0
	if p.crackDensity > 0 {
		thresh := 0.005 + 0.015*p.crackDensity
		mod := tstcPeriodicFBM(u, v, p.baseFreq, p.baseFreq, 2, p.seed+5107)
		if mod > 0.45-0.75*p.crackDensity {
			crackMask = (1.0 - tstcSmoothstep(0.0, thresh, crackEdge)) * (0.35 + 0.55*p.crackDensity)
		}
	}

	// Layered translucent marmorino marble-lime tones.
	ivoryLight := [3]float64{0.920, 0.892, 0.842}
	warmAlabaster := [3]float64{0.835, 0.790, 0.720}
	burnishedClay := [3]float64{0.760, 0.705, 0.625}
	mineralVein := [3]float64{0.680, 0.635, 0.570}

	layer1 := tstcClamp01(0.5 + 0.45*broadWall + 0.35*trowelWave)
	layer2 := tstcClamp01(0.5 + 0.5*midMottle + 0.35*trowelStreak)
	col := tstcLerpRGB(warmAlabaster, ivoryLight, layer1)
	col = tstcLerpRGB(col, burnishedClay, tstcSmoothstep(0.35, 0.85, layer2)*0.45)

	// Subtle aged marble-dust veining driven by weathering.
	vein := tstcSmoothstep(0.55, 0.92, tstcPeriodicRidged(u, v, p.baseFreq*2, p.baseFreq*2, 3, p.seed+5209))
	col = tstcLerpRGB(col, mineralVein, vein*(0.12+0.25*p.weathering))

	// Directional burnished spatula sheen lift.
	burnish := tstcClamp01(trowelStreak*0.65 + trowelRidge*0.35)
	sheenLift := (burnish - 0.4) * 0.05 * (0.35 + 0.65*p.trowelStrength)
	fineDust := (mineralGrit*0.012 + fineGrain*0.008) * p.grit
	crackDark := crackMask * 0.18

	albedo := [3]float64{
		tstcClamp01(col[0] + sheenLift + fineDust - crackDark),
		tstcClamp01(col[1] + sheenLift + fineDust - crackDark),
		tstcClamp01(col[2] + sheenLift*0.95 + fineDust - crackDark),
	}

	// Shallow, smooth layered marmorino relief.
	height := tstcClamp01(
		0.55 +
			0.05*broadWall +
			0.08*trowelWave*p.trowelStrength +
			0.05*trowelRidge*p.trowelStrength +
			0.018*mineralGrit*p.grit +
			0.008*fineGrain*p.grit -
			0.16*crackMask,
	)

	// Low-roughness satin-burnished streaks contrasting with slightly more matte hollows.
	roughness := tstcClamp01(
		0.36 -
			0.18*burnish*(0.4+0.6*p.trowelStrength) +
			0.09*p.grit*(0.5+0.5*mineralGrit) +
			0.08*p.weathering*(0.5+0.5*midMottle) +
			0.22*crackMask,
	)

	cavity := tstcClamp01(0.55 * crackMask)
	return tstcSample{albedo: albedo, height: height, roughness: roughness, crack: crackMask, cavity: cavity}
}

// tstcTrowelField synthesizes strictly periodic overlapping hand-trowel arc sweeps.
// Returns (wave [-1..1], ridge [0..1], burnishedStreak [0..1]).
func tstcTrowelField(u, v float64, baseFreq int, seed int64) (float64, float64, float64) {
	cellsX := tstcClampInt(baseFreq, 1, 32)
	cellsY := tstcClampInt(baseFreq, 1, 32)

	// Mild periodic warp so trowel arcs feel organic rather than grid-aligned.
	warp := 0.08 / float64(cellsX)
	wu := u + warp*tstcPeriodicFBM(u, v, cellsX*2, cellsY*2, 2, seed+17)
	wv := v + warp*tstcPeriodicFBM(u, v, cellsX*2, cellsY*2, 2, seed+53)

	f1, f2, edgeDist, cellID := tstcPeriodicWorley(wu, wv, cellsX, cellsY, seed+97)

	// Per-cell trowel sweep direction and arc profile.
	angle := tstcHash1F(cellID, seed+131) * 2.0 * math.Pi
	dirPhase := math.Cos(angle)*(u*float64(cellsX)) + math.Sin(angle)*(v*float64(cellsY))
	// Periodic anisotropic streak approximation using warped periodic noise + cell edge crescent.
	arcSlope := math.Sin(f1*math.Pi*1.4 + tstcHash1F(cellID, seed+179)*2.0)
	wave := tstcClamp(arcSlope*0.65+(f2-f1-0.35)*0.7, -1.0, 1.0)

	// Raised plaster lip right along the edge of overlapping trowel passes.
	ridge := 1.0 - tstcSmoothstep(0.0, 0.22, edgeDist)

	// Directional burnished streak modulated by periodic high-frequency sweeps.
	streakNoise := 0.5 + 0.5*tstcPeriodicFBM(u, v, cellsX*3, cellsY, 3, seed+223)
	streakAlt := 0.5 + 0.5*tstcPeriodicFBM(u, v, cellsX, cellsY*3, 3, seed+269)
	mixW := 0.5 + 0.5*math.Cos(2.0*angle)
	aniso := tstcLerp(streakAlt, streakNoise, mixW)
	_ = dirPhase
	burnish := tstcClamp01(0.55*aniso + 0.45*(1.0-f1))

	return wave, ridge, burnish
}

// tstcStrawFlecks evaluates strictly periodic embedded chopped straw segments for adobe walls.
func tstcStrawFlecks(u, v float64, cells int, seed int64) float64 {
	fx := u * float64(cells)
	fy := v * float64(cells)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	lx := fx - float64(ix)
	ly := fy - float64(iy)

	best := 0.0
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := tstcMod(ix+dx, cells)
			cy := tstcMod(iy+dy, cells)
			// Only ~38% of cells contain a visible straw fleck.
			if tstcHash2F(cx, cy, seed+11) > 0.38 {
				continue
			}
			px := float64(dx) + 0.2 + 0.6*tstcHash2F(cx, cy, seed+29)
			py := float64(dy) + 0.2 + 0.6*tstcHash2F(cx, cy, seed+47)
			ang := tstcHash2F(cx, cy, seed+71) * math.Pi
			halfLen := 0.18 + 0.20*tstcHash2F(cx, cy, seed+97)
			thick := 0.032 + 0.018*tstcHash2F(cx, cy, seed+127)

			vx := lx - px
			vy := ly - py
			ca := math.Cos(ang)
			sa := math.Sin(ang)
			proj := tstcClamp(vx*ca+vy*sa, -halfLen, halfLen)
			rx := vx - proj*ca
			ry := vy - proj*sa
			dist := math.Sqrt(rx*rx + ry*ry)
			m := 1.0 - tstcSmoothstep(thick*0.45, thick, dist)
			if m > best {
				best = m
			}
		}
	}
	return best
}

// tstcPeriodicWorley computes strictly periodic 2D Worley cellular distances on [0,1)^2.
// Returns (f1, f2, f2-f1, closestCellID).
func tstcPeriodicWorley(u, v float64, cellsX, cellsY int, seed int64) (float64, float64, float64, uint64) {
	u -= math.Floor(u)
	v -= math.Floor(v)
	fx := u * float64(cellsX)
	fy := v * float64(cellsY)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	lx := fx - float64(ix)
	ly := fy - float64(iy)

	f1 := 1e9
	f2 := 1e9
	var bestID uint64

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := tstcMod(ix+dx, cellsX)
			cy := tstcMod(iy+dy, cellsY)
			jx := 0.12 + 0.76*tstcHash2F(cx, cy, seed+13)
			jy := 0.12 + 0.76*tstcHash2F(cx, cy, seed+37)
			rx := float64(dx) + jx - lx
			ry := float64(dy) + jy - ly
			d := math.Sqrt(rx*rx + ry*ry)
			if d < f1 {
				f2 = f1
				f1 = d
				bestID = uint64(cx)*73856093 ^ uint64(cy)*19349663
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, f2 - f1, bestID
}

// tstcPeriodicFBM evaluates strictly periodic multi-octave value noise in [-1, 1].
func tstcPeriodicFBM(u, v float64, basePx, basePy, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	px := basePx
	py := basePy
	for i := range octaves {
		n := tstcPeriodicValue(u, v, px, py, seed+int64(i)*1013)*2.0 - 1.0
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

// tstcPeriodicRidged evaluates strictly periodic ridged multifractal noise in [0, 1].
func tstcPeriodicRidged(u, v float64, basePx, basePy, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	px := basePx
	py := basePy
	for i := range octaves {
		n := tstcPeriodicValue(u, v, px, py, seed+int64(i)*1597)*2.0 - 1.0
		r := 1.0 - math.Abs(n)
		sum += r * r * amp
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

// tstcPeriodicValue evaluates strictly periodic 2D value noise in [0, 1].
func tstcPeriodicValue(u, v float64, px, py int, seed int64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	u -= math.Floor(u)
	v -= math.Floor(v)
	fx := u * float64(px)
	fy := v * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	tx := tstcFade(fx - float64(ix))
	ty := tstcFade(fy - float64(iy))

	x0 := tstcMod(ix, px)
	x1 := tstcMod(ix+1, px)
	y0 := tstcMod(iy, py)
	y1 := tstcMod(iy+1, py)

	v00 := tstcHash2F(x0, y0, seed)
	v10 := tstcHash2F(x1, y0, seed)
	v01 := tstcHash2F(x0, y1, seed)
	v11 := tstcHash2F(x1, y1, seed)

	a := tstcLerp(v00, v10, tx)
	b := tstcLerp(v01, v11, tx)
	return tstcLerp(a, b, ty)
}

func tstcFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tstcHash2F(x, y int, seed int64) float64 {
	h := uint64(x)*0x9e3779b185ebca87 ^ uint64(y)*0xc2b2ae3d27d4eb4f ^ uint64(seed)*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tstcHash1F(id uint64, seed int64) float64 {
	h := id ^ uint64(seed)*0x9e3779b97f4a7c15
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tstcMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tstcClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tstcClamp01(v float64) float64 {
	return tstcClamp(v, 0.0, 1.0)
}

func tstcClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tstcLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tstcLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tstcSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tstcClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tstcQuantizeU8(v float64) uint8 {
	c := tstcClamp01(v)
	return uint8(math.Round(c * 255.0))
}

func tstcMeanLuma(img *image.NRGBA) float64 {
	if img == nil {
		return 0
	}
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	if w == 0 || h == 0 {
		return 0
	}
	sum := 0.0
	for y := range h {
		for x := range w {
			o := y*img.Stride + x*4
			r := float64(img.Pix[o+0]) / 255.0
			g := float64(img.Pix[o+1]) / 255.0
			b := float64(img.Pix[o+2]) / 255.0
			sum += 0.2126*r + 0.7152*g + 0.0722*b
		}
	}
	return sum / float64(w*h)
}

func tstcSeamMAE(img *image.NRGBA) (float64, float64) {
	if img == nil {
		return 0, 0
	}
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}
	hDiff := 0.0
	for y := range h {
		oL := y * img.Stride
		oR := y*img.Stride + (w-1)*4
		hDiff += (math.Abs(float64(img.Pix[oL+0])-float64(img.Pix[oR+0])) +
			math.Abs(float64(img.Pix[oL+1])-float64(img.Pix[oR+1])) +
			math.Abs(float64(img.Pix[oL+2])-float64(img.Pix[oR+2]))) / (3.0 * 255.0)
	}
	vDiff := 0.0
	for x := range w {
		oT := x * 4
		oB := (h-1)*img.Stride + x*4
		vDiff += (math.Abs(float64(img.Pix[oT+0])-float64(img.Pix[oB+0])) +
			math.Abs(float64(img.Pix[oT+1])-float64(img.Pix[oB+1])) +
			math.Abs(float64(img.Pix[oT+2])-float64(img.Pix[oB+2]))) / (3.0 * 255.0)
	}
	return hDiff / float64(h), vDiff / float64(w)
}

func tstcRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
