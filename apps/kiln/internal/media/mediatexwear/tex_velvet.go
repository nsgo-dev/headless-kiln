package mediatexwear

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexVelvetPreset names a procedural velvet upholstery, brocade, or drapery preset.
type TexVelvetPreset string

const (
	TexVelvetCrushed  TexVelvetPreset = "crushed"
	TexVelvetTufted   TexVelvetPreset = "tufted"
	TexVelvetDamask   TexVelvetPreset = "damask"
	TexVelvetCorduroy TexVelvetPreset = "corduroy"
	TexVelvetCurtain  TexVelvetPreset = "curtain"
)

// TexVelvetMode names the primary PBR output channel rendered by texvelvet.
type TexVelvetMode string

const (
	TexVelvetAlbedo    TexVelvetMode = "albedo"
	TexVelvetNormal    TexVelvetMode = "normal"
	TexVelvetRoughness TexVelvetMode = "roughness"
	TexVelvetHeight    TexVelvetMode = "height"
	TexVelvetAO        TexVelvetMode = "ao"
)

const (
	DefaultTexVelvetWidth        = 512
	DefaultTexVelvetHeight       = 512
	MinTexVelvetDim              = 16
	MaxTexVelvetDim              = 4096
	DefaultTexVelvetPreset       = TexVelvetCrushed
	DefaultTexVelvetMode         = TexVelvetAlbedo
	DefaultTexVelvetScale        = 1.0
	MinTexVelvetScale            = 0.25
	MaxTexVelvetScale            = 16.0
	DefaultTexVelvetPileStrength = 0.75
	MinTexVelvetPileStrength     = 0.0
	MaxTexVelvetPileStrength     = 1.0
	DefaultTexVelvetSheen        = 0.70
	MinTexVelvetSheen            = 0.0
	MaxTexVelvetSheen            = 1.0
	DefaultTexVelvetCrushAmount  = 0.65
	MinTexVelvetCrushAmount      = 0.0
	MaxTexVelvetCrushAmount      = 1.0
	DefaultTexVelvetTuftCount    = 4
	MinTexVelvetTuftCount        = 1
	MaxTexVelvetTuftCount        = 16
	DefaultTexVelvetSeed         = int64(1)
)

// ListTexVelvetPresets returns all supported velvet presets in canonical order.
func ListTexVelvetPresets() []string {
	return []string{
		string(TexVelvetCrushed),
		string(TexVelvetTufted),
		string(TexVelvetDamask),
		string(TexVelvetCorduroy),
		string(TexVelvetCurtain),
	}
}

// ParseTexVelvetPreset validates and normalizes a velvet preset name.
func ParseTexVelvetPreset(raw string) (TexVelvetPreset, error) {
	p := TexVelvetPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexVelvetCrushed, TexVelvetTufted, TexVelvetDamask, TexVelvetCorduroy, TexVelvetCurtain:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex velvet preset %q (want %s)", raw, strings.Join(ListTexVelvetPresets(), ", "))
	}
}

// ListTexVelvetModes returns all supported output PBR channel modes in canonical order.
func ListTexVelvetModes() []string {
	return []string{
		string(TexVelvetAlbedo),
		string(TexVelvetNormal),
		string(TexVelvetRoughness),
		string(TexVelvetHeight),
		string(TexVelvetAO),
	}
}

// ParseTexVelvetMode validates and normalizes a velvet output mode name.
func ParseTexVelvetMode(raw string) (TexVelvetMode, error) {
	m := TexVelvetMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexVelvetAlbedo, TexVelvetNormal, TexVelvetRoughness, TexVelvetHeight, TexVelvetAO:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex velvet mode %q (want %s)", raw, strings.Join(ListTexVelvetModes(), ", "))
	}
}

// TexVelvetOptions configures procedural seamless velvet PBR texture synthesis.
type TexVelvetOptions struct {
	Width        int
	Height       int
	Preset       TexVelvetPreset
	Mode         TexVelvetMode
	Scale        float64
	PileStrength float64
	Sheen        float64
	CrushAmount  float64
	TuftCount    int
	Seed         int64
	OutNormal    string
	OutRoughness string
	OutHeight    string
	OutAO        string
}

// DefaultTexVelvetOptions returns TexVelvetOptions populated with defaults.
func DefaultTexVelvetOptions() TexVelvetOptions {
	return TexVelvetOptions{
		Width:        DefaultTexVelvetWidth,
		Height:       DefaultTexVelvetHeight,
		Preset:       DefaultTexVelvetPreset,
		Mode:         DefaultTexVelvetMode,
		Scale:        DefaultTexVelvetScale,
		PileStrength: DefaultTexVelvetPileStrength,
		Sheen:        DefaultTexVelvetSheen,
		CrushAmount:  DefaultTexVelvetCrushAmount,
		TuftCount:    DefaultTexVelvetTuftCount,
		Seed:         DefaultTexVelvetSeed,
	}
}

// TexVelvetMaps holds the full synthesized velvet PBR map set.
type TexVelvetMaps struct {
	Albedo    *image.NRGBA
	Normal    *image.NRGBA
	Roughness *image.NRGBA
	Height    *image.NRGBA
	AO        *image.NRGBA
}

// MapForMode returns the PBR map corresponding to mode.
func (m TexVelvetMaps) MapForMode(mode TexVelvetMode) *image.NRGBA {
	switch mode {
	case TexVelvetNormal:
		return m.Normal
	case TexVelvetRoughness:
		return m.Roughness
	case TexVelvetHeight:
		return m.Height
	case TexVelvetAO:
		return m.AO
	default:
		return m.Albedo
	}
}

// TexVelvetReport summarizes a generated velvet PBR texture or texture set.
type TexVelvetReport struct {
	Output          string  `json:"output,omitempty"`
	NormalOutput    string  `json:"normalOutput,omitempty"`
	RoughnessOutput string  `json:"roughnessOutput,omitempty"`
	HeightOutput    string  `json:"heightOutput,omitempty"`
	AOOutput        string  `json:"aoOutput,omitempty"`
	Width           int     `json:"width"`
	Height          int     `json:"height"`
	Preset          string  `json:"preset"`
	Mode            string  `json:"mode"`
	Scale           float64 `json:"scale"`
	PileStrength    float64 `json:"pileStrength"`
	Sheen           float64 `json:"sheen"`
	CrushAmount     float64 `json:"crushAmount"`
	TuftCount       int     `json:"tuftCount"`
	Seed            int64   `json:"seed"`
	MeanHeight      float64 `json:"meanHeight"`
	MeanRoughness   float64 `json:"meanRoughness"`
	MeanAO          float64 `json:"meanAO"`
	MeanLuminance   float64 `json:"meanLuminance"`
	ContrastStdDev  float64 `json:"contrastStdDev"`
}

type tvlvParams struct {
	width        int
	height       int
	preset       TexVelvetPreset
	mode         TexVelvetMode
	scale        float64
	pileStrength float64
	sheen        float64
	crushAmount  float64
	tuftCount    int
	seed         int64
}

type tvlvSample struct {
	albedo    [3]float64
	height    float64
	roughness float64
	ao        float64
	napX      float64
	napY      float64
}

// GenerateVelvet synthesizes a single seamless velvet PBR map for opts.Mode.
func GenerateVelvet(opts TexVelvetOptions) (*image.NRGBA, TexVelvetReport, error) {
	maps, report, err := GenerateVelvetSet(opts)
	if err != nil {
		return nil, TexVelvetReport{}, err
	}
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexVelvetMode
	}
	return maps.MapForMode(mode), report, nil
}

// GenerateVelvetSet synthesizes all five seamless PBR maps (albedo, normal, roughness, height, AO).
func GenerateVelvetSet(opts TexVelvetOptions) (TexVelvetMaps, TexVelvetReport, error) {
	p, err := tvlvResolveParams(opts)
	if err != nil {
		return TexVelvetMaps{}, TexVelvetReport{}, err
	}

	rect := image.Rect(0, 0, p.width, p.height)
	maps := TexVelvetMaps{
		Albedo:    image.NewNRGBA(rect),
		Normal:    image.NewNRGBA(rect),
		Roughness: image.NewNRGBA(rect),
		Height:    image.NewNRGBA(rect),
		AO:        image.NewNRGBA(rect),
	}

	total := p.width * p.height
	heightBuf := make([]float64, total)
	aoBuf := make([]float64, total)
	napXBuf := make([]float64, total)
	napYBuf := make([]float64, total)

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	var heightSum, roughSum float64
	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowIdx := y * p.width
		rowOff := y * maps.Albedo.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := tvlvEvalPixel(p, u, v)

			idx := rowIdx + x
			heightBuf[idx] = s.height
			aoBuf[idx] = s.ao
			napXBuf[idx] = s.napX
			napYBuf[idx] = s.napY

			heightSum += s.height
			roughSum += s.roughness

			o := rowOff + x*4
			maps.Albedo.Pix[o+0] = tvlvQuantizeU8(s.albedo[0])
			maps.Albedo.Pix[o+1] = tvlvQuantizeU8(s.albedo[1])
			maps.Albedo.Pix[o+2] = tvlvQuantizeU8(s.albedo[2])
			maps.Albedo.Pix[o+3] = 255

			hv := tvlvQuantizeU8(s.height)
			maps.Height.Pix[o+0] = hv
			maps.Height.Pix[o+1] = hv
			maps.Height.Pix[o+2] = hv
			maps.Height.Pix[o+3] = 255

			rv := tvlvQuantizeU8(s.roughness)
			maps.Roughness.Pix[o+0] = rv
			maps.Roughness.Pix[o+1] = rv
			maps.Roughness.Pix[o+2] = rv
			maps.Roughness.Pix[o+3] = 255
		}
	}

	// Second pass: derive seamless tangent-space normals and local cavity AO from the heightfield.
	normalScale := tvlvNormalStrength(p)
	napTilt := (0.14 + 0.26*p.crushAmount) * (0.35 + 0.65*p.pileStrength)

	var aoSum float64
	for y := range p.height {
		ym := tvlvMod(y-1, p.height)
		yp := tvlvMod(y+1, p.height)
		rowM := ym * p.width
		row0 := y * p.width
		rowP := yp * p.width
		rowOff := y * maps.Normal.Stride

		for x := range p.width {
			xm := tvlvMod(x-1, p.width)
			xp := tvlvMod(x+1, p.width)

			hL := heightBuf[row0+xm]
			hR := heightBuf[row0+xp]
			hU := heightBuf[rowM+x]
			hD := heightBuf[rowP+x]
			hUL := heightBuf[rowM+xm]
			hUR := heightBuf[rowM+xp]
			hDL := heightBuf[rowP+xm]
			hDR := heightBuf[rowP+xp]

			// Periodic 3x3 Sobel gradient for smooth, artifact-free tangent-space normals.
			gx := (hUR + 2.0*hR + hDR) - (hUL + 2.0*hL + hDL)
			gy := (hDL + 2.0*hD + hDR) - (hUL + 2.0*hU + hUR)

			idx := row0 + x
			nx := -gx*0.25*normalScale + napXBuf[idx]*napTilt
			ny := -gy*0.25*normalScale + napYBuf[idx]*napTilt
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			o := rowOff + x*4
			maps.Normal.Pix[o+0] = tvlvQuantizeU8(nx*0.5 + 0.5)
			maps.Normal.Pix[o+1] = tvlvQuantizeU8(ny*0.5 + 0.5)
			maps.Normal.Pix[o+2] = tvlvQuantizeU8(nz*0.5 + 0.5)
			maps.Normal.Pix[o+3] = 255

			// Blend analytical cavity AO with subtle heightfield micro-cavity darkening.
			avgNb := (hL + hR + hU + hD + hUL + hUR + hDL + hDR) * 0.125
			cavity := math.Max(0, avgNb-heightBuf[idx])
			aoVal := tvlvClamp01(aoBuf[idx] * (1.0 - tvlvClamp01(cavity*2.2)))
			aoSum += aoVal

			av := tvlvQuantizeU8(aoVal)
			maps.AO.Pix[o+0] = av
			maps.AO.Pix[o+1] = av
			maps.AO.Pix[o+2] = av
			maps.AO.Pix[o+3] = 255
		}
	}

	// Compute luminance and contrast metrics on the primary selected mode image.
	primary := maps.MapForMode(p.mode)
	var lumaSum, lumaSqSum float64
	for y := range p.height {
		rowOff := y * primary.Stride
		for x := range p.width {
			o := rowOff + x*4
			luma := (0.2126*float64(primary.Pix[o+0]) +
				0.7152*float64(primary.Pix[o+1]) +
				0.0722*float64(primary.Pix[o+2])) / 255.0
			lumaSum += luma
			lumaSqSum += luma * luma
		}
	}

	n := float64(total)
	meanLuma := lumaSum / n
	variance := math.Max(0, lumaSqSum/n-meanLuma*meanLuma)

	report := TexVelvetReport{
		Width:          p.width,
		Height:         p.height,
		Preset:         string(p.preset),
		Mode:           string(p.mode),
		Scale:          tvlvRound6(p.scale),
		PileStrength:   tvlvRound6(p.pileStrength),
		Sheen:          tvlvRound6(p.sheen),
		CrushAmount:    tvlvRound6(p.crushAmount),
		TuftCount:      p.tuftCount,
		Seed:           p.seed,
		MeanHeight:     tvlvRound6(heightSum / n),
		MeanRoughness:  tvlvRound6(roughSum / n),
		MeanAO:         tvlvRound6(aoSum / n),
		MeanLuminance:  tvlvRound6(meanLuma),
		ContrastStdDev: tvlvRound6(math.Sqrt(variance)),
	}
	return maps, report, nil
}

// GenerateVelvetFile synthesizes the velvet texture set and writes the primary map to outPath
// plus any optional companion maps configured via OutNormal, OutRoughness, OutHeight, OutAO.
func GenerateVelvetFile(outPath string, opts TexVelvetOptions) (TexVelvetReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexVelvetReport{}, fmt.Errorf("media: output path is required")
	}

	maps, report, err := GenerateVelvetSet(opts)
	if err != nil {
		return TexVelvetReport{}, err
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexVelvetMode
	}
	if err := tvlvWritePNGPath(outPath, maps.MapForMode(mode)); err != nil {
		return TexVelvetReport{}, err
	}
	report.Output = outPath

	if strings.TrimSpace(opts.OutNormal) != "" {
		if err := tvlvWritePNGPath(opts.OutNormal, maps.Normal); err != nil {
			return TexVelvetReport{}, err
		}
		report.NormalOutput = opts.OutNormal
	}
	if strings.TrimSpace(opts.OutRoughness) != "" {
		if err := tvlvWritePNGPath(opts.OutRoughness, maps.Roughness); err != nil {
			return TexVelvetReport{}, err
		}
		report.RoughnessOutput = opts.OutRoughness
	}
	if strings.TrimSpace(opts.OutHeight) != "" {
		if err := tvlvWritePNGPath(opts.OutHeight, maps.Height); err != nil {
			return TexVelvetReport{}, err
		}
		report.HeightOutput = opts.OutHeight
	}
	if strings.TrimSpace(opts.OutAO) != "" {
		if err := tvlvWritePNGPath(opts.OutAO, maps.AO); err != nil {
			return TexVelvetReport{}, err
		}
		report.AOOutput = opts.OutAO
	}
	return report, nil
}

func tvlvWritePNGPath(path string, img image.Image) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(path, img)
}

func tvlvResolveParams(opts TexVelvetOptions) (tvlvParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexVelvetWidth
	}
	if w < MinTexVelvetDim || w > MaxTexVelvetDim {
		return tvlvParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexVelvetDim, MaxTexVelvetDim, w)
	}
	h := opts.Height
	if h == 0 {
		h = DefaultTexVelvetHeight
	}
	if h < MinTexVelvetDim || h > MaxTexVelvetDim {
		return tvlvParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexVelvetDim, MaxTexVelvetDim, h)
	}

	preset := opts.Preset
	if preset == "" {
		preset = DefaultTexVelvetPreset
	}
	preset, err := ParseTexVelvetPreset(string(preset))
	if err != nil {
		return tvlvParams{}, err
	}

	mode := opts.Mode
	if mode == "" {
		mode = DefaultTexVelvetMode
	}
	mode, err = ParseTexVelvetMode(string(mode))
	if err != nil {
		return tvlvParams{}, err
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexVelvetScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < MinTexVelvetScale || scale > MaxTexVelvetScale {
		return tvlvParams{}, fmt.Errorf("media: scale must be between %g and %g, got %v", MinTexVelvetScale, MaxTexVelvetScale, scale)
	}

	pile := opts.PileStrength
	if math.IsNaN(pile) || math.IsInf(pile, 0) || pile < MinTexVelvetPileStrength || pile > MaxTexVelvetPileStrength {
		return tvlvParams{}, fmt.Errorf("media: pileStrength must be between %g and %g, got %v", MinTexVelvetPileStrength, MaxTexVelvetPileStrength, pile)
	}

	sheen := opts.Sheen
	if math.IsNaN(sheen) || math.IsInf(sheen, 0) || sheen < MinTexVelvetSheen || sheen > MaxTexVelvetSheen {
		return tvlvParams{}, fmt.Errorf("media: sheen must be between %g and %g, got %v", MinTexVelvetSheen, MaxTexVelvetSheen, sheen)
	}

	crush := opts.CrushAmount
	if math.IsNaN(crush) || math.IsInf(crush, 0) || crush < MinTexVelvetCrushAmount || crush > MaxTexVelvetCrushAmount {
		return tvlvParams{}, fmt.Errorf("media: crushAmount must be between %g and %g, got %v", MinTexVelvetCrushAmount, MaxTexVelvetCrushAmount, crush)
	}

	tuft := opts.TuftCount
	if tuft == 0 {
		tuft = DefaultTexVelvetTuftCount
	}
	if tuft < MinTexVelvetTuftCount || tuft > MaxTexVelvetTuftCount {
		return tvlvParams{}, fmt.Errorf("media: tuftCount must be between %d and %d, got %d", MinTexVelvetTuftCount, MaxTexVelvetTuftCount, tuft)
	}

	return tvlvParams{
		width:        w,
		height:       h,
		preset:       preset,
		mode:         mode,
		scale:        scale,
		pileStrength: pile,
		sheen:        sheen,
		crushAmount:  crush,
		tuftCount:    tuft,
		seed:         opts.Seed,
	}, nil
}

func tvlvNormalStrength(p tvlvParams) float64 {
	base := 3.2 + 4.4*p.pileStrength
	switch p.preset {
	case TexVelvetTufted:
		return base * 1.35
	case TexVelvetCorduroy:
		return base * 1.25
	case TexVelvetDamask:
		return base * 1.15
	case TexVelvetCurtain:
		return base * 1.10
	default:
		return base
	}
}

func tvlvScaledFreq(base int, scale float64, minFreq int) int {
	f := int(math.Round(float64(base) * scale))
	if f < minFreq {
		return minFreq
	}
	return f
}

func tvlvEvalPixel(p tvlvParams, u, v float64) tvlvSample {
	switch p.preset {
	case TexVelvetTufted:
		return tvlvEvalTufted(p, u, v)
	case TexVelvetDamask:
		return tvlvEvalDamask(p, u, v)
	case TexVelvetCorduroy:
		return tvlvEvalCorduroy(p, u, v)
	case TexVelvetCurtain:
		return tvlvEvalCurtain(p, u, v)
	default:
		return tvlvEvalCrushed(p, u, v)
	}
}

// tvlvNapVector computes a seamless swirling anisotropic velvet nap direction field.
func tvlvNapVector(u, v float64, freq int, crush float64, seed int64) (nx, ny, sheenAlign, crease float64) {
	warpAmp := 0.06 + 0.14*crush
	wu := u + warpAmp*(tvlvPeriodicFBM(u, v, freq, freq, 3, seed+101)-0.5)
	wv := v + warpAmp*(tvlvPeriodicFBM(u, v, freq, freq, 3, seed+211)-0.5)

	angleNoise := tvlvPeriodicFBM(wu, wv, freq, freq, 3, seed+307)
	detailAngle := tvlvPeriodicFBM(u, v, freq*2, freq*2, 2, seed+409) - 0.5
	angle := (angleNoise*2.0*math.Pi*1.65 + detailAngle*1.2) * (0.25 + 0.75*crush)

	nx = math.Cos(angle)
	ny = math.Sin(angle)

	// Anisotropic grazing reflection relative to a warm studio key direction (0.62, -0.78).
	align := nx*0.62 - ny*0.78
	sheenAlign = tvlvClamp01(0.5 + 0.5*align)

	// Crushed fold crease ridges where brushed nap changes direction sharply.
	ridge := tvlvPeriodicRidgedFBM(wu, wv, freq, freq, 3, seed+509)
	crease = tvlvSmoothstep(0.42, 0.92, ridge) * crush
	return nx, ny, sheenAlign, crease
}

// tvlvMicroPile evaluates high-frequency upright velvet fiber fuzz.
func tvlvMicroPile(u, v float64, scale float64, seed int64) float64 {
	f1 := tvlvScaledFreq(48, scale, 16)
	f2 := tvlvScaledFreq(96, scale, 32)
	n1 := tvlvPeriodicNoise(u, v, f1, f1, seed+613)
	n2 := tvlvPeriodicNoise(u, v, f2, f2, seed+631)
	return 0.62*n1 + 0.38*n2
}

// tvlvEvalCrushed synthesizes lush royal crimson crushed velvet with swirling nap patches,
// shimmering sheen highlights, and dense micro-pile fuzz.
func tvlvEvalCrushed(p tvlvParams, u, v float64) tvlvSample {
	freq := tvlvScaledFreq(3, p.scale, 2)
	nx, ny, sheenAlign, crease := tvlvNapVector(u, v, freq, p.crushAmount, p.seed)
	fuzz := tvlvMicroPile(u, v, p.scale, p.seed+701)
	patch := tvlvPeriodicFBM(u, v, freq*2, freq*2, 3, p.seed+719)

	// Royal crimson palette: deep wine shadow, rich crimson body, luminous rose-crimson sheen.
	deepWine := [3]float64{0.16, 0.02, 0.05}
	royalCrimson := [3]float64{0.46, 0.05, 0.12}
	rubyHighlight := [3]float64{0.76, 0.16, 0.25}
	silkySheen := [3]float64{0.90, 0.36, 0.44}

	// Crushed sheen peaks sharply where brushed fibers catch grazing light.
	sheenCurve := math.Pow(sheenAlign, 1.55) * (0.35 + 0.65*p.crushAmount)
	ridgeGlow := crease * (0.35 + 0.65*sheenAlign)
	sheenFactor := tvlvClamp01((sheenCurve*0.72 + ridgeGlow*0.42) * p.sheen)

	baseCol := tvlvMixRGB(deepWine, royalCrimson, tvlvClamp01(0.28+0.58*sheenAlign+0.18*(patch-0.5)))
	albedo := tvlvMixRGB(baseCol, rubyHighlight, sheenFactor*0.78)
	albedo = tvlvMixRGB(albedo, silkySheen, math.Pow(sheenFactor, 2.2)*0.45*p.sheen)
	albedo = tvlvScaleScalarRGB(albedo, 0.90+0.20*fuzz*p.pileStrength)

	// Height combines soft crushed fold undulations, raised nap patches, and fine velvet fuzz.
	height := tvlvClamp01(
		0.48 +
			0.22*(patch-0.5)*(0.4+0.6*p.crushAmount) +
			0.18*(crease-0.4) +
			0.16*(fuzz-0.5)*p.pileStrength,
	)

	// Roughness: brushed sheen zones are silkier (~0.45), deep upright pile is plush matte (~0.84).
	roughness := tvlvClamp01(0.78 - 0.30*sheenFactor + 0.12*(fuzz-0.5)*p.pileStrength + 0.06*(1.0-patch))

	// AO: gentle darkening in crushed crease troughs.
	ao := tvlvClamp01(0.84 + 0.16*patch - 0.20*(1.0-sheenAlign)*p.crushAmount - 0.08*(1.0-fuzz)*p.pileStrength)

	return tvlvSample{
		albedo:    tvlvClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
		napX:      nx,
		napY:      ny,
	}
}

// tvlvEvalTufted synthesizes Victorian diamond-buttoned Chesterfield velvet upholstery
// with deep pleated crease channels and recessed button dimples.
func tvlvEvalTufted(p tvlvParams, u, v float64) tvlvSample {
	reps := max(1, int(math.Round(float64(p.tuftCount)*p.scale)))
	fu := u * float64(reps)
	fv := v * float64(reps)

	// Two staggered button lattices at (i, j) and (i+0.5, j+0.5) form a seamless diamond quilt.
	// Distance to nearest button center in cell coordinates:
	du0 := fu - math.Round(fu)
	dv0 := fv - math.Round(fv)
	d0 := math.Hypot(du0, dv0)

	du1 := (fu - 0.5) - math.Round(fu-0.5)
	dv1 := (fv - 0.5) - math.Round(fv-0.5)
	d1 := math.Hypot(du1, dv1)

	var bdx, bdy, bDist float64
	if d0 <= d1 {
		bdx, bdy, bDist = du0, dv0, d0
	} else {
		bdx, bdy, bDist = du1, dv1, d1
	}

	// Diagonal crease channels run along u+v = integer and u-v = integer.
	diagA := math.Abs((fu + fv) - math.Round(fu+fv))
	diagB := math.Abs((fu - fv) - math.Round(fu-fv))
	creaseDist := math.Min(diagA, diagB)

	// Cushion dome profile: plump pillowed diamond surface dropping smoothly into creases.
	cushionA := math.Sin(math.Pi * tvlvFract(fu+fv))
	cushionB := math.Sin(math.Pi * tvlvFract(fu-fv))
	cushion := math.Pow(tvlvClamp01(cushionA*cushionB), 0.52)

	// Deep pleated crease channel.
	creaseDepth := 1.0 - tvlvSmoothstep(0.0, 0.14, creaseDist)

	// Fine radiating tension pleats around each button dimple.
	angle := math.Atan2(bdy, bdx)
	pleatWave := 0.5 + 0.5*math.Cos(4.0*(angle-math.Pi*0.25))
	pleatZone := (1.0 - tvlvSmoothstep(0.07, 0.34, bDist)) * tvlvSmoothstep(0.04, 0.10, bDist)
	radialPleats := pleatZone * pleatWave * 0.22

	// Recessed button dimple + fabric-covered button dome at the center.
	dimple := 1.0 - tvlvSmoothstep(0.05, 0.22, bDist)
	buttonDome := 1.0 - tvlvSmoothstep(0.0, 0.085, bDist)
	buttonProfile := math.Sqrt(tvlvClamp01(1.0 - (bDist/0.085)*(bDist/0.085)))

	// Subtle velvet nap & micro-pile over the tufted upholstery.
	napFreq := tvlvScaledFreq(4, p.scale, 2)
	nx, ny, sheenAlign, _ := tvlvNapVector(u, v, napFreq, p.crushAmount*0.65, p.seed+809)
	fuzz := tvlvMicroPile(u, v, p.scale, p.seed+821)

	// Height composition: plump cushion crown, recessed pleats/creases, dimple well, raised button.
	height := 0.24 + 0.62*cushion - 0.24*creaseDepth - 0.14*radialPleats - 0.34*dimple
	height = tvlvMix(height, 0.42+0.26*buttonProfile, buttonDome)
	height += 0.07 * (fuzz - 0.5) * p.pileStrength
	height = tvlvClamp01(height)

	// Victorian emerald velvet palette with rich jewel-tone highlights.
	deepEmerald := [3]float64{0.02, 0.11, 0.08}
	emeraldBody := [3]float64{0.05, 0.29, 0.22}
	emeraldCrown := [3]float64{0.11, 0.46, 0.35}
	emeraldSheen := [3]float64{0.25, 0.66, 0.52}

	sheenFactor := tvlvClamp01((0.45*cushion + 0.55*sheenAlign) * cushion * p.sheen)
	albedo := tvlvMixRGB(deepEmerald, emeraldBody, tvlvClamp01(0.25+0.75*cushion))
	albedo = tvlvMixRGB(albedo, emeraldCrown, cushion*0.55)
	albedo = tvlvMixRGB(albedo, emeraldSheen, sheenFactor*0.58)
	// Slightly darker tufted button rim and bright crown.
	albedo = tvlvMixRGB(albedo, tvlvScaleScalarRGB(emeraldBody, 0.85+0.45*buttonProfile), buttonDome)
	albedo = tvlvScaleScalarRGB(albedo, 0.91+0.18*fuzz*p.pileStrength)

	// Deep AO inside button dimple ring and pleated crease channels.
	dimpleRing := dimple * (1.0 - buttonDome*0.72)
	ao := tvlvClamp01(1.0 - 0.62*dimpleRing - 0.44*creaseDepth - 0.16*radialPleats - 0.06*(1.0-fuzz)*p.pileStrength)
	albedo = tvlvScaleScalarRGB(albedo, 0.45+0.55*ao)

	// Roughness: taut velvet cushion crown shows soft sheen (~0.52), deep creases & dimples are matte (~0.90).
	roughness := tvlvClamp01(0.76 - 0.24*sheenFactor + 0.16*creaseDepth + 0.14*dimpleRing + 0.08*(fuzz-0.5)*p.pileStrength)

	return tvlvSample{
		albedo:    tvlvClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
		napX:      nx * (0.4 + 0.6*cushion),
		napY:      ny * (0.4 + 0.6*cushion),
	}
}

// tvlvEvalDamask synthesizes ornate Baroque floral/medallion raised velvet pile over a satin gold/plum ground.
func tvlvEvalDamask(p tvlvParams, u, v float64) tvlvSample {
	reps := max(1, int(math.Round(2.0*p.scale)))
	// Local periodic cell coordinates in [-0.5, 0.5] for 4-fold mirror-symmetric Baroque ornament.
	cx := tvlvFract(u*float64(reps)) - 0.5
	cy := tvlvFract(v*float64(reps)) - 0.5
	ax := math.Abs(cx)
	ay := math.Abs(cy)

	r := math.Hypot(cx, cy)
	theta := math.Atan2(cy, cx)

	// 1. Central Baroque floral medallion rosette.
	petalMod := 0.22 + 0.055*math.Cos(8.0*theta) + 0.030*math.Cos(4.0*theta)
	rosette := 1.0 - tvlvSmoothstep(petalMod-0.025, petalMod+0.025, r)
	innerRing := tvlvSmoothstep(0.06, 0.085, r) * (1.0 - tvlvSmoothstep(0.115, 0.14, r))
	centerGem := 1.0 - tvlvSmoothstep(0.032, 0.052, r)
	rosetteMask := tvlvClamp01(rosette*(1.0-0.65*innerRing) + centerGem)

	// 2. Flowing ogee scrollwork vine framing each medallion.
	ogeeVal := math.Cos(2.0*math.Pi*cx) + math.Cos(2.0*math.Pi*cy)
	ogeeBand := 1.0 - tvlvSmoothstep(0.10, 0.24, math.Abs(ogeeVal))
	scrollLobe := 0.5 + 0.5*math.Sin(4.0*math.Pi*(ax+ay)+0.8*math.Cos(4.0*math.Pi*(ax-ay)))
	ogeeMask := tvlvClamp01(ogeeBand * (0.65 + 0.35*scrollLobe))

	// 3. Corner acanthus fleuron at cell corners (±0.5, ±0.5).
	kx := 0.5 - ax
	ky := 0.5 - ay
	kr := math.Hypot(kx, ky)
	kTheta := math.Atan2(ky, kx)
	fleuronRad := 0.16 + 0.045*math.Cos(4.0*kTheta)
	fleuronMask := 1.0 - tvlvSmoothstep(fleuronRad-0.02, fleuronRad+0.02, kr)

	// Combined embossed velvet pile motif mask (1 = raised velvet pile, 0 = satin ground).
	rawMotif := math.Max(rosetteMask, math.Max(ogeeMask, fleuronMask))
	motif := tvlvSmoothstep(0.28, 0.72, rawMotif)
	edgeHalo := 4.0 * motif * (1.0 - motif)

	// Fine satin twill micro-weave on the recessed ground.
	satinFreq := tvlvScaledFreq(64, p.scale, 24)
	satinWeave := 0.5 + 0.5*math.Sin(2.0*math.Pi*(u*float64(satinFreq)+v*float64(satinFreq)*0.5))

	// Swirling nap & micro-pile on the raised velvet motif.
	napFreq := tvlvScaledFreq(4, p.scale, 2)
	nx, ny, sheenAlign, _ := tvlvNapVector(u, v, napFreq, p.crushAmount, p.seed+907)
	fuzz := tvlvMicroPile(u, v, p.scale, p.seed+919)

	// Height: embossed velvet pile sits distinctly above the flat satin ground.
	velvetH := 0.62 + 0.22*p.pileStrength + 0.12*(fuzz-0.5)*p.pileStrength + 0.06*(sheenAlign-0.5)
	satinH := 0.24 + 0.04*(satinWeave-0.5)
	height := tvlvClamp01(tvlvMix(satinH, velvetH, motif))

	// Palette: royal plum-burgundy raised velvet over antique champagne-gold satin ground.
	plumDeep := [3]float64{0.18, 0.04, 0.13}
	plumVelvet := [3]float64{0.38, 0.08, 0.24}
	plumSheen := [3]float64{0.68, 0.24, 0.44}

	goldShadow := [3]float64{0.55, 0.41, 0.18}
	goldSatin := [3]float64{0.78, 0.62, 0.30}
	goldHighlight := [3]float64{0.91, 0.78, 0.46}

	velvetSheen := tvlvClamp01(math.Pow(sheenAlign, 1.4) * p.sheen)
	velvetCol := tvlvMixRGB(plumDeep, plumVelvet, 0.35+0.65*sheenAlign)
	velvetCol = tvlvMixRGB(velvetCol, plumSheen, velvetSheen*0.62)
	velvetCol = tvlvScaleScalarRGB(velvetCol, 0.90+0.20*fuzz*p.pileStrength)

	satinGlow := tvlvClamp01((0.5 + 0.5*math.Sin(2.0*math.Pi*(u-v)*float64(reps))) * p.sheen)
	satinCol := tvlvMixRGB(goldShadow, goldSatin, 0.45+0.35*satinWeave)
	satinCol = tvlvMixRGB(satinCol, goldHighlight, satinGlow*0.48)

	albedo := tvlvMixRGB(satinCol, velvetCol, motif)

	// AO: crisp contact shadow along the stepped edge of the embossed velvet motif.
	ao := tvlvClamp01(1.0 - 0.34*edgeHalo*(0.4+0.6*p.pileStrength) - 0.12*(1.0-motif) - 0.06*(1.0-fuzz)*motif*p.pileStrength)
	albedo = tvlvScaleScalarRGB(albedo, 0.68+0.32*ao)

	// Roughness: lustrous satin ground (~0.36) vs plush matte raised velvet pile (~0.76).
	satinRough := 0.34 + 0.10*(1.0-satinGlow) + 0.05*(1.0-satinWeave)
	velvetRough := 0.80 - 0.24*velvetSheen + 0.10*(fuzz-0.5)*p.pileStrength
	roughness := tvlvClamp01(tvlvMix(satinRough, velvetRough, motif))

	return tvlvSample{
		albedo:    tvlvClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
		napX:      nx * motif,
		napY:      ny * motif,
	}
}

// tvlvEvalCorduroy synthesizes soft vertical ribbed velveteen wales with fine woven valley channels.
func tvlvEvalCorduroy(p tvlvParams, u, v float64) tvlvSample {
	wales := tvlvScaledFreq(14, p.scale, 4)

	// Subtle organic warp so vertical ribs feel like real soft cloth rather than rigid metal.
	wobble := (0.004 + 0.010*p.crushAmount) * (tvlvPeriodicFBM(u, v, 3, 3, 2, p.seed+1009) - 0.5)
	wu := u + wobble

	walePos := wu*float64(wales) + 0.5
	waleFrac := tvlvFract(walePos)
	waleIdx := tvlvMod(int(math.Floor(walePos)), wales)
	waleVar := tvlvHashFloat(tvlvHash2D(waleIdx, 19, p.seed+1021)) - 0.5

	// Distance from valley center (0 at valley edges 0/1, 1 at wale crown).
	distFromValley := math.Min(waleFrac, 1.0-waleFrac) * 2.0
	valleyWidth := 0.18
	waleMask := tvlvSmoothstep(valleyWidth*0.40, valleyWidth*1.45, distFromValley)

	// Rounded plush arch cross-section of each velveteen wale.
	archT := tvlvClamp01((distFromValley - valleyWidth*0.5) / (1.0 - valleyWidth*0.5))
	waleArch := math.Pow(math.Sin(archT*math.Pi*0.5), 0.72)

	// Fine horizontal cut-pile fiber tufts running across each wale + woven backing in valleys.
	tuftFreqV := tvlvScaledFreq(84, p.scale, 28)
	cutPile := 0.5 + 0.5*math.Sin(2.0*math.Pi*v*float64(tuftFreqV)+1.6*tvlvPeriodicNoise(u, v, wales*2, 16, p.seed+1033))
	backingWeave := 0.5 + 0.5*math.Sin(2.0*math.Pi*(u*float64(wales*4)+v*float64(tuftFreqV)*0.5))
	fuzz := tvlvMicroPile(u, v, p.scale, p.seed+1049)

	// Soft crushed sheen patches drifting vertically along the corduroy wales.
	napFreq := tvlvScaledFreq(3, p.scale, 2)
	nx, ny, sheenAlign, _ := tvlvNapVector(u, v, napFreq, p.crushAmount*0.75, p.seed+1061)

	// Height: plush raised rounded wales separated by deep narrow woven valleys.
	waleH := 0.34 + (0.48+0.06*waleVar)*waleArch + 0.10*(cutPile-0.5)*p.pileStrength + 0.06*(fuzz-0.5)*p.pileStrength
	valleyH := 0.12 + 0.05*backingWeave
	height := tvlvClamp01(tvlvMix(valleyH, waleH, waleMask))

	// Warm cognac-chestnut corduroy velveteen palette.
	valleyBrown := [3]float64{0.14, 0.06, 0.03}
	waleBase := [3]float64{0.37, 0.16, 0.09}
	waleCrown := [3]float64{0.54, 0.26, 0.14}
	waleSheen := [3]float64{0.76, 0.45, 0.28}

	sheenFactor := tvlvClamp01(math.Pow(waleArch, 1.3) * (0.42 + 0.58*sheenAlign) * p.sheen)
	waleCol := tvlvMixRGB(waleBase, waleCrown, tvlvClamp01(0.25+0.68*waleArch+0.12*waleVar))
	waleCol = tvlvMixRGB(waleCol, waleSheen, sheenFactor*0.58)
	waleCol = tvlvScaleScalarRGB(waleCol, 0.90+0.14*cutPile*p.pileStrength+0.08*(fuzz-0.5)*p.pileStrength)

	valleyCol := tvlvScaleScalarRGB(valleyBrown, 0.85+0.30*backingWeave)
	albedo := tvlvMixRGB(valleyCol, waleCol, waleMask)

	// AO: deeply shadowed narrow valleys between raised ribs.
	ao := tvlvClamp01(0.28 + 0.72*tvlvMix(0.0, 0.45+0.55*waleArch, waleMask) - 0.06*(1.0-fuzz)*p.pileStrength)
	albedo = tvlvScaleScalarRGB(albedo, 0.55+0.45*ao)

	// Roughness: soft velveteen crowns (~0.56..0.76), rough woven valley backing (~0.92).
	waleRough := 0.76 - 0.22*sheenFactor + 0.08*(fuzz-0.5)*p.pileStrength
	valleyRough := 0.90 + 0.05*(1.0-backingWeave)
	roughness := tvlvClamp01(tvlvMix(valleyRough, waleRough, waleMask))

	return tvlvSample{
		albedo:    tvlvClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
		napX:      nx * waleMask,
		napY:      ny * waleMask,
	}
}

// tvlvEvalCurtain synthesizes deep midnight-blue heavy draped theater velvet with vertical fold shading and plush nap.
func tvlvEvalCurtain(p tvlvParams, u, v float64) tvlvSample {
	folds := tvlvScaledFreq(4, p.scale, 2)

	// Gentle vertical gravity sway keeps the drapery organic while remaining strictly periodic in U and V.
	sway := (0.025 + 0.045*p.crushAmount) * math.Sin(2.0*math.Pi*v+0.8*tvlvPeriodicFBM(u, v, 2, 2, 2, p.seed+1103))
	phase := 2.0 * math.Pi * (u*float64(folds) + sway)

	// Primary heavy pleats + secondary harmonic sub-folds for realistic theater drapery.
	primaryFold := 0.5 + 0.5*math.Cos(phase)
	subFold := 0.5 + 0.5*math.Cos(phase*2.0+1.1+0.4*math.Sin(2.0*math.Pi*v))
	foldRelief := tvlvClamp01(0.76*primaryFold + 0.24*subFold)

	// Soft vertical tension ripples down the length of the hanging drape.
	tension := tvlvPeriodicFBM(u, v, folds*2, 3, 3, p.seed+1117)

	// Plush nap direction and fine velvet pile fuzz.
	napFreq := tvlvScaledFreq(3, p.scale, 2)
	nx, ny, sheenAlign, crease := tvlvNapVector(u, v, napFreq, p.crushAmount*0.8, p.seed+1129)
	fuzz := tvlvMicroPile(u, v, p.scale, p.seed+1151)

	// Height: deep draped vertical folds with subtle plush pile micro-relief.
	height := tvlvClamp01(
		0.14 +
			0.70*foldRelief +
			0.08*(tension-0.5) +
			0.08*(fuzz-0.5)*p.pileStrength,
	)

	// Deep midnight-blue theater curtain velvet palette.
	troughMidnight := [3]float64{0.02, 0.04, 0.11}
	midnightBody := [3]float64{0.06, 0.11, 0.27}
	royalIndigo := [3]float64{0.12, 0.22, 0.48}
	silverBlueSheen := [3]float64{0.30, 0.46, 0.76}

	// Grazing velvet sheen is strongest along the curved shoulders of each vertical fold.
	foldShoulder := math.Sin(tvlvClamp01(foldRelief) * math.Pi)
	sheenFactor := tvlvClamp01((0.55*foldRelief + 0.45*foldShoulder) * (0.35 + 0.65*sheenAlign) * p.sheen)

	albedo := tvlvMixRGB(troughMidnight, midnightBody, tvlvSmoothstep(0.08, 0.62, foldRelief))
	albedo = tvlvMixRGB(albedo, royalIndigo, tvlvSmoothstep(0.45, 0.96, foldRelief)*0.68)
	albedo = tvlvMixRGB(albedo, silverBlueSheen, math.Pow(sheenFactor, 1.35)*0.56)
	albedo = tvlvScaleScalarRGB(albedo, 0.91+0.18*fuzz*p.pileStrength+0.06*(crease-0.5))

	// Deep ambient occlusion inside heavy curtain troughs.
	troughAO := tvlvSmoothstep(0.0, 0.58, foldRelief)
	ao := tvlvClamp01(0.24 + 0.76*troughAO - 0.08*(1.0-tension)*p.crushAmount - 0.05*(1.0-fuzz)*p.pileStrength)
	albedo = tvlvScaleScalarRGB(albedo, 0.50+0.50*ao)

	// Roughness: plush grazing velvet sheen on fold crests (~0.50), deep matte troughs (~0.88).
	roughness := tvlvClamp01(0.84 - 0.30*sheenFactor - 0.06*foldRelief + 0.10*(fuzz-0.5)*p.pileStrength)

	return tvlvSample{
		albedo:    tvlvClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
		napX:      nx,
		napY:      ny,
	}
}

// --- Strictly periodic seamless noise primitives ---

func tvlvPeriodicNoise(u, v float64, freqX, freqY int, seed int64) float64 {
	if freqX < 1 {
		freqX = 1
	}
	if freqY < 1 {
		freqY = 1
	}
	fx := u * float64(freqX)
	fy := v * float64(freqY)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	tx := fx - float64(ix)
	ty := fy - float64(iy)

	ux := tx * tx * tx * (tx*(tx*6.0-15.0) + 10.0)
	uy := ty * ty * ty * (ty*(ty*6.0-15.0) + 10.0)

	x0 := tvlvMod(ix, freqX)
	x1 := tvlvMod(ix+1, freqX)
	y0 := tvlvMod(iy, freqY)
	y1 := tvlvMod(iy+1, freqY)

	n00 := tvlvHashFloat(tvlvHash2D(x0, y0, seed))
	n10 := tvlvHashFloat(tvlvHash2D(x1, y0, seed))
	n01 := tvlvHashFloat(tvlvHash2D(x0, y1, seed))
	n11 := tvlvHashFloat(tvlvHash2D(x1, y1, seed))

	nx0 := n00 + (n10-n00)*ux
	nx1 := n01 + (n11-n01)*ux
	return nx0 + (nx1-nx0)*uy
}

func tvlvPeriodicFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := freqX, freqY
	for i := range octaves {
		sum += amp * tvlvPeriodicNoise(u, v, fx, fy, seed+int64(i)*97)
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tvlvPeriodicRidgedFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := freqX, freqY
	for i := range octaves {
		n := tvlvPeriodicNoise(u, v, fx, fy, seed+int64(i)*131)
		ridge := 1.0 - math.Abs(2.0*n-1.0)
		sum += amp * ridge * ridge
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

// --- Math, hash, and color helpers ---

func tvlvHash2D(x, y int, seed int64) uint64 {
	h := uint64(seed) ^ 0x243f6a8885a308d3
	h ^= uint64(int64(x)) * 0x9e3779b97f4a7c15
	h = tvlvHashU64(h)
	h ^= uint64(int64(y)) * 0xbf58476d1ce4e5b9
	return tvlvHashU64(h)
}

func tvlvHashU64(x uint64) uint64 {
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	return x
}

func tvlvHashFloat(h uint64) float64 {
	return float64(h&0xffffff) / float64(0x1000000)
}

func tvlvMod(a, n int) int {
	m := a % n
	if m < 0 {
		m += n
	}
	return m
}

func tvlvFract(x float64) float64 {
	return x - math.Floor(x)
}

func tvlvSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := tvlvClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tvlvMix(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tvlvMixRGB(a, b [3]float64, t float64) [3]float64 {
	t = tvlvClamp01(t)
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tvlvScaleScalarRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{c[0] * s, c[1] * s, c[2] * s}
}

func tvlvClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tvlvClampRGB(c [3]float64) [3]float64 {
	return [3]float64{tvlvClamp01(c[0]), tvlvClamp01(c[1]), tvlvClamp01(c[2])}
}

func tvlvQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tvlvClamp01(v) * 255.0))
}

func tvlvRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
