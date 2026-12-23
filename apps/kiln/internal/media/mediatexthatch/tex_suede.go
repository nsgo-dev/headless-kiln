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

// TexSuedePreset names a procedural suede, nubuck, or microsuede material preset.
type TexSuedePreset string

const (
	TexSuedeBuckskin   TexSuedePreset = "buckskin"
	TexSuedeNubuck     TexSuedePreset = "nubuck"
	TexSuedeAlcantara  TexSuedePreset = "alcantara"
	TexSuedeStitched   TexSuedePreset = "stitched"
	TexSuedeDistressed TexSuedePreset = "distressed"
)

// TexSuedeMode names the primary output PBR channel rendered by texsuede.
type TexSuedeMode string

const (
	TexSuedeAlbedo    TexSuedeMode = "albedo"
	TexSuedeNormal    TexSuedeMode = "normal"
	TexSuedeRoughness TexSuedeMode = "roughness"
	TexSuedeHeight    TexSuedeMode = "height"
	TexSuedeAO        TexSuedeMode = "ao"
)

const (
	DefaultTexSuedeWidth       = 512
	DefaultTexSuedeHeight      = 512
	MinTexSuedeDim             = 1
	MaxTexSuedeDim             = 4096
	DefaultTexSuedePreset      = TexSuedeBuckskin
	DefaultTexSuedeMode        = TexSuedeAlbedo
	DefaultTexSuedeScale       = 4.0
	MinTexSuedeScale           = 0.5
	MaxTexSuedeScale           = 16.0
	DefaultTexSuedeNapStrength = 0.55
	MinTexSuedeNapStrength     = 0.0
	MaxTexSuedeNapStrength     = 1.0
	DefaultTexSuedeGrainScale  = 1.0
	MinTexSuedeGrainScale      = 0.25
	MaxTexSuedeGrainScale      = 4.0
	DefaultTexSuedeScuffAmount = 0.35
	MinTexSuedeScuffAmount     = 0.0
	MaxTexSuedeScuffAmount     = 1.0
	DefaultTexSuedeStitching   = 0.5
	MinTexSuedeStitching       = 0.0
	MaxTexSuedeStitching       = 1.0
	DefaultTexSuedeSeed        = int64(1)
)

// ListTexSuedePresets returns all supported suede presets in canonical order.
func ListTexSuedePresets() []string {
	return []string{
		string(TexSuedeBuckskin),
		string(TexSuedeNubuck),
		string(TexSuedeAlcantara),
		string(TexSuedeStitched),
		string(TexSuedeDistressed),
	}
}

// ParseTexSuedePreset validates and normalizes a suede preset name.
func ParseTexSuedePreset(raw string) (TexSuedePreset, error) {
	p := TexSuedePreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexSuedeBuckskin, TexSuedeNubuck, TexSuedeAlcantara, TexSuedeStitched, TexSuedeDistressed:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex suede preset %q (want %s)", raw, strings.Join(ListTexSuedePresets(), ", "))
	}
}

// ListTexSuedeModes returns all supported suede output modes in canonical order.
func ListTexSuedeModes() []string {
	return []string{
		string(TexSuedeAlbedo),
		string(TexSuedeNormal),
		string(TexSuedeRoughness),
		string(TexSuedeHeight),
		string(TexSuedeAO),
	}
}

// ParseTexSuedeMode validates and normalizes a suede output mode.
func ParseTexSuedeMode(raw string) (TexSuedeMode, error) {
	m := TexSuedeMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexSuedeAlbedo, TexSuedeNormal, TexSuedeRoughness, TexSuedeHeight, TexSuedeAO:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex suede mode %q (want %s)", raw, strings.Join(ListTexSuedeModes(), ", "))
	}
}

// TexSuedeOptions configures seamless procedural suede PBR texture generation.
type TexSuedeOptions struct {
	Width        int
	Height       int
	Preset       TexSuedePreset
	Mode         TexSuedeMode
	Scale        float64
	NapStrength  float64
	GrainScale   float64
	ScuffAmount  float64
	Stitching    float64
	Seed         int64
	OutNormal    string
	OutRoughness string
	OutHeight    string
	OutAO        string
}

// DefaultTexSuedeOptions returns TexSuedeOptions populated with defaults.
func DefaultTexSuedeOptions() TexSuedeOptions {
	return TexSuedeOptions{
		Width:       DefaultTexSuedeWidth,
		Height:      DefaultTexSuedeHeight,
		Preset:      DefaultTexSuedePreset,
		Mode:        DefaultTexSuedeMode,
		Scale:       DefaultTexSuedeScale,
		NapStrength: DefaultTexSuedeNapStrength,
		GrainScale:  DefaultTexSuedeGrainScale,
		ScuffAmount: DefaultTexSuedeScuffAmount,
		Stitching:   DefaultTexSuedeStitching,
		Seed:        DefaultTexSuedeSeed,
	}
}

// TexSuedeReport summarizes a generated suede texture or PBR map set.
type TexSuedeReport struct {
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
	NapStrength     float64 `json:"napStrength"`
	GrainScale      float64 `json:"grainScale"`
	ScuffAmount     float64 `json:"scuffAmount"`
	Stitching       float64 `json:"stitching"`
	Seed            int64   `json:"seed"`
	MeanHeight      float64 `json:"meanHeight"`
	MeanRoughness   float64 `json:"meanRoughness"`
	MeanAO          float64 `json:"meanAO"`
	MeanLuminance   float64 `json:"meanLuminance"`
	ContrastStdDev  float64 `json:"contrastStdDev"`
}

// TexSuedeOutputs holds the primary image and full seamless PBR map set.
type TexSuedeOutputs struct {
	Primary   *image.NRGBA
	Albedo    *image.NRGBA
	Normal    *image.NRGBA
	Roughness *image.NRGBA
	Height    *image.NRGBA
	AO        *image.NRGBA
}

type tsudParams struct {
	width       int
	height      int
	preset      TexSuedePreset
	mode        TexSuedeMode
	scale       float64
	napStrength float64
	grainScale  float64
	scuffAmount float64
	stitching   float64
	seed        int64
	napFreq     int
	grainFreq   int
	panelFreq   int
	normalGain  float64
}

type tsudSample struct {
	albedo    [3]float64
	height    float64
	roughness float64
	aoBias    float64
	napTiltX  float64
	napTiltY  float64
}

type tsudSeamInfo struct {
	groove     float64 // 0..1 recessed seam channel
	stitch     float64 // 0..1 raised thread dash
	hole       float64 // 0..1 needle puncture dimple
	panelEdge  float64 // 0..1 panel edge bevel/darkening
	panelShade float64 // -1..1 subtle per-panel dye lot variation
	threadCol  [3]float64
}

// GenerateSuede synthesizes a single seamless suede texture for opts.Mode.
func GenerateSuede(opts TexSuedeOptions) (*image.NRGBA, TexSuedeReport, error) {
	set, rep, err := tsudGenerate(opts)
	if err != nil {
		return nil, TexSuedeReport{}, err
	}
	return set.Primary, rep, nil
}

// GenerateSuedeSet synthesizes all five seamless suede PBR maps (albedo, normal,
// roughness, height, AO) alongside the selected primary mode image.
func GenerateSuedeSet(opts TexSuedeOptions) (TexSuedeOutputs, TexSuedeReport, error) {
	return tsudGenerate(opts)
}

// GenerateSuedeFiles synthesizes the primary suede texture (and any companion maps
// configured via OutNormal, OutRoughness, OutHeight, OutAO) and writes them as PNGs.
func GenerateSuedeFiles(outPath string, opts TexSuedeOptions) (TexSuedeReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexSuedeReport{}, fmt.Errorf("media: output path is required")
	}

	outputs, report, err := tsudGenerate(opts)
	if err != nil {
		return TexSuedeReport{}, err
	}
	if err := tsudWritePNGPath(outPath, outputs.Primary); err != nil {
		return TexSuedeReport{}, err
	}
	report.Output = outPath

	if p := strings.TrimSpace(opts.OutNormal); p != "" {
		if err := tsudWritePNGPath(p, outputs.Normal); err != nil {
			return TexSuedeReport{}, err
		}
		report.NormalOutput = p
	}
	if p := strings.TrimSpace(opts.OutRoughness); p != "" {
		if err := tsudWritePNGPath(p, outputs.Roughness); err != nil {
			return TexSuedeReport{}, err
		}
		report.RoughnessOutput = p
	}
	if p := strings.TrimSpace(opts.OutHeight); p != "" {
		if err := tsudWritePNGPath(p, outputs.Height); err != nil {
			return TexSuedeReport{}, err
		}
		report.HeightOutput = p
	}
	if p := strings.TrimSpace(opts.OutAO); p != "" {
		if err := tsudWritePNGPath(p, outputs.AO); err != nil {
			return TexSuedeReport{}, err
		}
		report.AOOutput = p
	}
	return report, nil
}

func tsudWritePNGPath(path string, img image.Image) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(path, img)
}

func tsudResolveParams(opts TexSuedeOptions) (tsudParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexSuedeWidth
	}
	if w < MinTexSuedeDim || w > MaxTexSuedeDim {
		return tsudParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexSuedeDim, MaxTexSuedeDim, w)
	}
	h := opts.Height
	if h == 0 {
		h = DefaultTexSuedeHeight
	}
	if h < MinTexSuedeDim || h > MaxTexSuedeDim {
		return tsudParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexSuedeDim, MaxTexSuedeDim, h)
	}

	preset := opts.Preset
	if preset == "" {
		preset = DefaultTexSuedePreset
	}
	preset, err := ParseTexSuedePreset(string(preset))
	if err != nil {
		return tsudParams{}, err
	}

	mode := opts.Mode
	if mode == "" {
		mode = DefaultTexSuedeMode
	}
	mode, err = ParseTexSuedeMode(string(mode))
	if err != nil {
		return tsudParams{}, err
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexSuedeScale
	}
	if err := tsudValidateFloat("scale", scale, MinTexSuedeScale, MaxTexSuedeScale); err != nil {
		return tsudParams{}, err
	}

	if err := tsudValidateFloat("nap-strength", opts.NapStrength, MinTexSuedeNapStrength, MaxTexSuedeNapStrength); err != nil {
		return tsudParams{}, err
	}

	grainScale := opts.GrainScale
	if grainScale == 0 {
		grainScale = DefaultTexSuedeGrainScale
	}
	if err := tsudValidateFloat("grain-scale", grainScale, MinTexSuedeGrainScale, MaxTexSuedeGrainScale); err != nil {
		return tsudParams{}, err
	}

	if err := tsudValidateFloat("scuff-amount", opts.ScuffAmount, MinTexSuedeScuffAmount, MaxTexSuedeScuffAmount); err != nil {
		return tsudParams{}, err
	}
	if err := tsudValidateFloat("stitching", opts.Stitching, MinTexSuedeStitching, MaxTexSuedeStitching); err != nil {
		return tsudParams{}, err
	}

	// Quantize periodic lattice frequencies to positive integers so every octave tiles seamlessly.
	napFreq := max(1, int(math.Round(scale)))
	grainFreq := max(8, int(math.Round(36.0*grainScale*math.Sqrt(scale/4.0))))
	panelFreq := max(1, int(math.Round(scale*0.5)))

	normalGain := 2.4
	switch preset {
	case TexSuedeAlcantara:
		normalGain = 1.65
	case TexSuedeStitched:
		normalGain = 3.1
	case TexSuedeDistressed:
		normalGain = 2.9
	case TexSuedeNubuck:
		normalGain = 2.5
	}

	return tsudParams{
		width:       w,
		height:      h,
		preset:      preset,
		mode:        mode,
		scale:       scale,
		napStrength: opts.NapStrength,
		grainScale:  grainScale,
		scuffAmount: opts.ScuffAmount,
		stitching:   opts.Stitching,
		seed:        opts.Seed,
		napFreq:     napFreq,
		grainFreq:   grainFreq,
		panelFreq:   panelFreq,
		normalGain:  normalGain,
	}, nil
}

func tsudValidateFloat(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tsudGenerate(opts TexSuedeOptions) (TexSuedeOutputs, TexSuedeReport, error) {
	p, err := tsudResolveParams(opts)
	if err != nil {
		return TexSuedeOutputs{}, TexSuedeReport{}, err
	}

	nPix := p.width * p.height
	heights := make([]float64, nPix)
	roughness := make([]float64, nPix)
	aoBias := make([]float64, nPix)
	napTiltX := make([]float64, nPix)
	napTiltY := make([]float64, nPix)

	rect := image.Rect(0, 0, p.width, p.height)
	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	var heightSum, roughSum float64
	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowIdx := y * p.width
		rowOff := y * albedoImg.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := tsudEvalPixel(p, u, v)

			idx := rowIdx + x
			heights[idx] = s.height
			roughness[idx] = s.roughness
			aoBias[idx] = s.aoBias
			napTiltX[idx] = s.napTiltX
			napTiltY[idx] = s.napTiltY

			heightSum += s.height
			roughSum += s.roughness

			o := rowOff + x*4
			albedoImg.Pix[o+0] = tsudQuantizeU8(s.albedo[0])
			albedoImg.Pix[o+1] = tsudQuantizeU8(s.albedo[1])
			albedoImg.Pix[o+2] = tsudQuantizeU8(s.albedo[2])
			albedoImg.Pix[o+3] = 255

			hv := tsudQuantizeU8(s.height)
			heightImg.Pix[o+0] = hv
			heightImg.Pix[o+1] = hv
			heightImg.Pix[o+2] = hv
			heightImg.Pix[o+3] = 255

			rv := tsudQuantizeU8(s.roughness)
			roughImg.Pix[o+0] = rv
			roughImg.Pix[o+1] = rv
			roughImg.Pix[o+2] = rv
			roughImg.Pix[o+3] = 255
		}
	}

	// Second pass: wrapped Sobel tangent-space normal map and wrapped multi-radius cavity AO.
	var aoSum float64
	stepScale := math.Sqrt(float64(p.width*p.height)) / 256.0
	if stepScale < 0.35 {
		stepScale = 0.35
	}
	gain := p.normalGain * stepScale

	for y := range p.height {
		ym1 := tsudMod(y-1, p.height)
		yp1 := tsudMod(y+1, p.height)
		ym2 := tsudMod(y-2, p.height)
		yp2 := tsudMod(y+2, p.height)
		rowOff := y * normalImg.Stride
		for x := range p.width {
			xm1 := tsudMod(x-1, p.width)
			xp1 := tsudMod(x+1, p.width)
			xm2 := tsudMod(x-2, p.width)
			xp2 := tsudMod(x+2, p.width)

			hTL := heights[ym1*p.width+xm1]
			hTC := heights[ym1*p.width+x]
			hTR := heights[ym1*p.width+xp1]
			hML := heights[y*p.width+xm1]
			hC := heights[y*p.width+x]
			hMR := heights[y*p.width+xp1]
			hBL := heights[yp1*p.width+xm1]
			hBC := heights[yp1*p.width+x]
			hBR := heights[yp1*p.width+xp1]

			dx := (hTR + 2.0*hMR + hBR) - (hTL + 2.0*hML + hBL)
			dy := (hBL + 2.0*hBC + hBR) - (hTL + 2.0*hTC + hTR)

			idx := y*p.width + x
			nx := -dx*gain + napTiltX[idx]
			ny := -dy*gain + napTiltY[idx]
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			o := rowOff + x*4
			normalImg.Pix[o+0] = tsudQuantizeU8(nx*0.5 + 0.5)
			normalImg.Pix[o+1] = tsudQuantizeU8(ny*0.5 + 0.5)
			normalImg.Pix[o+2] = tsudQuantizeU8(nz*0.5 + 0.5)
			normalImg.Pix[o+3] = 255

			// Cavity ambient occlusion comparing center height against near and medium wrapped rings.
			avgNear := 0.25 * (hTC + hBC + hML + hMR)
			avgFar := 0.25 * (heights[ym2*p.width+x] + heights[yp2*p.width+x] + heights[y*p.width+xm2] + heights[y*p.width+xp2])
			cavity := math.Max(0, avgNear-hC)*1.65 + math.Max(0, avgFar-hC)*1.15
			ao := tsudClamp01(aoBias[idx] - cavity)
			aoSum += ao

			av := tsudQuantizeU8(ao)
			aoImg.Pix[o+0] = av
			aoImg.Pix[o+1] = av
			aoImg.Pix[o+2] = av
			aoImg.Pix[o+3] = 255
		}
	}

	var primary *image.NRGBA
	switch p.mode {
	case TexSuedeNormal:
		primary = normalImg
	case TexSuedeRoughness:
		primary = roughImg
	case TexSuedeHeight:
		primary = heightImg
	case TexSuedeAO:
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

	report := TexSuedeReport{
		Width:          p.width,
		Height:         p.height,
		Preset:         string(p.preset),
		Mode:           string(p.mode),
		Scale:          tsudRound6(p.scale),
		NapStrength:    tsudRound6(p.napStrength),
		GrainScale:     tsudRound6(p.grainScale),
		ScuffAmount:    tsudRound6(p.scuffAmount),
		Stitching:      tsudRound6(p.stitching),
		Seed:           p.seed,
		MeanHeight:     tsudRound6(heightSum / n),
		MeanRoughness:  tsudRound6(roughSum / n),
		MeanAO:         tsudRound6(aoSum / n),
		MeanLuminance:  tsudRound6(meanLuma),
		ContrastStdDev: tsudRound6(math.Sqrt(variance)),
	}

	return TexSuedeOutputs{
		Primary:   primary,
		Albedo:    albedoImg,
		Normal:    normalImg,
		Roughness: roughImg,
		Height:    heightImg,
		AO:        aoImg,
	}, report, nil
}

func tsudEvalPixel(p tsudParams, u, v float64) tsudSample {
	switch p.preset {
	case TexSuedeNubuck:
		return tsudEvalNubuck(p, u, v)
	case TexSuedeAlcantara:
		return tsudEvalAlcantara(p, u, v)
	case TexSuedeStitched:
		return tsudEvalStitched(p, u, v)
	case TexSuedeDistressed:
		return tsudEvalDistressed(p, u, v)
	default:
		return tsudEvalBuckskin(p, u, v)
	}
}

// tsudNapField evaluates the sweeping directional nap clouds and micro-fiber suede grain.
type tsudNapField struct {
	cloud   float64 // 0..1 broad finger-brush nap shading
	streak  float64 // 0..1 anisotropic brush stroke fiber pattern
	grain   float64 // 0..1 fine velvety micro-fiber grain
	speckle float64 // 0..1 ultra-fine fiber tip sparkle
	tiltX   float64 // subtle tangent-space normal tilt from fiber lean
	tiltY   float64
}

func tsudSampleNap(p tsudParams, u, v float64, anisoX, anisoY int, seedOff int64) tsudNapField {
	// Domain-warped low-frequency nap clouds produce suede's signature light/dark brushed patches.
	wX := (tsudPeriodicFBM(u, v, p.napFreq, p.napFreq, 3, p.seed+101+seedOff) - 0.5) * (0.12 + 0.16*p.napStrength)
	wY := (tsudPeriodicFBM(u, v, p.napFreq, p.napFreq, 3, p.seed+137+seedOff) - 0.5) * (0.12 + 0.16*p.napStrength)
	wu := u + wX
	wv := v + wY

	cloud := tsudPeriodicFBM(wu, wv, p.napFreq, p.napFreq, 3, p.seed+173+seedOff)
	streak := tsudPeriodicFBM(wu, wv, max(2, p.napFreq*anisoX), max(2, p.napFreq*anisoY), 3, p.seed+211+seedOff)
	grain := tsudPeriodicFBM(u, v, p.grainFreq, p.grainFreq, 3, p.seed+257+seedOff)
	speckle := tsudPeriodicNoise(u, v, p.grainFreq*2, p.grainFreq*2, p.seed+307+seedOff)

	angle := tsudPeriodicFBM(u, v, max(1, p.napFreq), max(1, p.napFreq), 2, p.seed+353+seedOff) * 2.0 * math.Pi
	tiltMag := 0.16 * p.napStrength * (0.5 + 0.5*grain)

	return tsudNapField{
		cloud:   cloud,
		streak:  streak,
		grain:   grain,
		speckle: speckle,
		tiltX:   math.Cos(angle) * tiltMag,
		tiltY:   math.Sin(angle) * tiltMag,
	}
}

// tsudEvalScuffs returns (scuffStreak, burnishSpot) in 0..1 representing directional scratches
// and smooth compressed/oiled wear spots.
func tsudEvalScuffs(p tsudParams, u, v float64, seedOff int64) (float64, float64) {
	if p.scuffAmount <= 0 {
		return 0, 0
	}
	wU := u + 0.05*(tsudPeriodicFBM(u, v, max(2, p.napFreq), max(2, p.napFreq), 2, p.seed+401+seedOff)-0.5)
	wV := v + 0.05*(tsudPeriodicFBM(u, v, max(2, p.napFreq), max(2, p.napFreq), 2, p.seed+419+seedOff)-0.5)

	// Anisotropic directional scuff streaks at two crossing orientations.
	r1 := tsudPeriodicRidgedFBM(wU, wV, max(2, p.napFreq*2), max(4, p.napFreq*6), 3, p.seed+443+seedOff)
	r2 := tsudPeriodicRidgedFBM(wU, wV, max(4, p.napFreq*5), max(2, p.napFreq*2), 2, p.seed+467+seedOff)
	scuff := math.Max(tsudSmoothstep(0.64, 0.94, r1), tsudSmoothstep(0.70, 0.96, r2)*0.75) * p.scuffAmount

	// Burnished high-wear patches where nap fibers have been flattened smooth.
	burnishRaw := tsudPeriodicFBM(u, v, max(1, p.napFreq), max(1, p.napFreq), 3, p.seed+499+seedOff)
	burnish := tsudSmoothstep(0.56, 0.84, burnishRaw) * p.scuffAmount
	return tsudClamp01(scuff), tsudClamp01(burnish)
}

// tsudEvalSeam evaluates periodic leather panel seams and single- or double-row saddle stitching.
func tsudEvalSeam(p tsudParams, u, v float64, doubleRow bool, strength float64, threadCol [3]float64, seedOff int64) tsudSeamInfo {
	if strength <= 0.001 {
		return tsudSeamInfo{threadCol: threadCol}
	}

	cols := max(1, p.panelFreq)
	rows := max(1, p.panelFreq)

	// Gentle organic hand-stitched seam wobble.
	wobU := 0.004 * (tsudPeriodicFBM(u, v, cols*2, rows*2, 2, p.seed+601+seedOff) - 0.5)
	wobV := 0.004 * (tsudPeriodicFBM(u, v, cols*2, rows*2, 2, p.seed+613+seedOff) - 0.5)

	gu := (u+wobU)*float64(cols) + 0.5
	gv := (v+wobV)*float64(rows) + 0.5
	colIdx := tsudMod(int(math.Floor(gu)), cols)
	rowIdx := tsudMod(int(math.Floor(gv)), rows)
	fu := gu - math.Floor(gu)
	fv := gv - math.Floor(gv)

	panelShade := (tsudHashFloat(tsudHash2D(colIdx, rowIdx, p.seed+631+seedOff)) - 0.5) * 2.0

	// Distance to nearest vertical or horizontal panel seam in panel-cell units.
	distU := math.Min(fu, 1.0-fu)
	distV := math.Min(fv, 1.0-fv)

	// Choose the nearer seam axis and track the coordinate along that seam for stitch dashes.
	seamDist := distU
	along := fv
	if distV < distU {
		seamDist = distV
		along = fu
	}

	// Recessed V-groove along the panel join.
	grooveWidth := 0.018
	groove := (1.0 - tsudSmoothstep(0.0, grooveWidth, seamDist)) * strength
	panelEdge := (1.0 - tsudSmoothstep(grooveWidth, grooveWidth*3.2, seamDist)) * strength

	// Stitch dashes running parallel to the seam.
	dashCount := 18.0
	if !doubleRow {
		dashCount = 24.0
	}
	tAlong := along * dashCount
	dashFrac := tAlong - math.Floor(tAlong)

	// Suppress stitches right at panel corners so seams intersect cleanly.
	cornerClear := tsudSmoothstep(0.035, 0.075, math.Max(distU, distV))

	evalRow := func(offset float64) (float64, float64) {
		lat := math.Abs(seamDist - offset)
		threadHalfW := 0.0055
		if !doubleRow {
			threadHalfW = 0.0042
		}
		latProfile := 1.0 - tsudSmoothstep(threadHalfW*0.35, threadHalfW, lat)

		// Capsule dash from 0.16..0.78 along each stitch period, needle holes at 0.14 and 0.80.
		dashBody := tsudSmoothstep(0.14, 0.24, dashFrac) * (1.0 - tsudSmoothstep(0.72, 0.82, dashFrac))
		stitchVal := latProfile * dashBody

		h1 := math.Hypot((dashFrac-0.14)/0.10, lat/(threadHalfW*1.35))
		h2 := math.Hypot((dashFrac-0.80)/0.10, lat/(threadHalfW*1.35))
		holeVal := math.Max(1.0-tsudSmoothstep(0.25, 1.0, h1), 1.0-tsudSmoothstep(0.25, 1.0, h2))
		return stitchVal, holeVal
	}

	var stitch, hole float64
	if doubleRow {
		s1, h1 := evalRow(0.034)
		s2, h2 := evalRow(0.062)
		stitch = math.Max(s1, s2)
		hole = math.Max(h1, h2)
	} else {
		stitch, hole = evalRow(0.030)
	}

	stitch *= cornerClear * strength
	hole *= cornerClear * strength

	return tsudSeamInfo{
		groove:     tsudClamp01(groove),
		stitch:     tsudClamp01(stitch),
		hole:       tsudClamp01(hole),
		panelEdge:  tsudClamp01(panelEdge),
		panelShade: panelShade,
		threadCol:  threadCol,
	}
}

func tsudApplySeam(base tsudSample, seam tsudSeamInfo) tsudSample {
	if seam.groove <= 0 && seam.stitch <= 0 && seam.hole <= 0 && seam.panelEdge <= 0 {
		return base
	}
	albedo := base.albedo
	height := base.height
	rough := base.roughness
	ao := base.aoBias

	// Subtle per-panel dye lot shift across stitched panels.
	albedo = tsudScaleRGB(albedo, 1.0+0.045*seam.panelShade)

	// Recessed seam groove darkens edges and pulls height down cleanly.
	albedo = tsudScaleRGB(albedo, 1.0-0.10*seam.panelEdge-0.38*seam.groove)
	height -= 0.34 * seam.groove
	ao -= 0.44 * seam.groove

	// Needle puncture holes around each stitch end.
	albedo = tsudScaleRGB(albedo, 1.0-0.30*seam.hole)
	height -= 0.14 * seam.hole
	ao -= 0.28 * seam.hole

	// Raised waxed-linen saddle-stitch thread sits proudly above the suede surface.
	if seam.stitch > 0.001 {
		albedo = tsudMixRGB(albedo, seam.threadCol, seam.stitch*0.92)
		height = tsudMix(height, 0.88, seam.stitch*0.78)
		rough = tsudMix(rough, 0.56, seam.stitch*0.75)
		ao = tsudMix(ao, 0.98, seam.stitch*0.55)
	}

	return tsudSample{
		albedo:    tsudClampRGB(albedo),
		height:    tsudClamp01(height),
		roughness: tsudClamp01(rough),
		aoBias:    tsudClamp01(ao),
		napTiltX:  base.napTiltX * (1.0 - seam.stitch),
		napTiltY:  base.napTiltY * (1.0 - seam.stitch),
	}
}

// tsudEvalBuckskin synthesizes warm camel-tan brushed deer/calfskin suede with soft directional
// nap clouds, velvety high roughness, and fine micro-fiber grain.
func tsudEvalBuckskin(p tsudParams, u, v float64) tsudSample {
	nap := tsudSampleNap(p, u, v, 2, 1, 0)
	scuff, burnish := tsudEvalScuffs(p, u, v, 0)

	// Warm camel-tan palette: light brushed nap vs deep brushed nap.
	camelDark := [3]float64{0.58, 0.39, 0.24}
	camelMid := [3]float64{0.73, 0.54, 0.36}
	camelLight := [3]float64{0.83, 0.66, 0.47}

	napTone := tsudClamp01(0.5 + (nap.cloud-0.5)*(0.45+0.95*p.napStrength) + (nap.streak-0.5)*0.22*p.napStrength)
	var albedo [3]float64
	if napTone < 0.5 {
		albedo = tsudMixRGB(camelDark, camelMid, napTone*2.0)
	} else {
		albedo = tsudMixRGB(camelMid, camelLight, (napTone-0.5)*2.0)
	}

	// Micro-fiber velvety grain and subtle scuff brightening/burnishing.
	albedo = tsudScaleRGB(albedo, 0.93+0.11*nap.grain+0.05*(nap.speckle-0.5))
	scuffCol := [3]float64{0.86, 0.72, 0.54}
	burnishCol := [3]float64{0.50, 0.33, 0.19}
	albedo = tsudMixRGB(albedo, scuffCol, scuff*0.32)
	albedo = tsudMixRGB(albedo, burnishCol, burnish*0.24)

	height := tsudClamp01(0.50 + 0.14*(nap.cloud-0.5)*p.napStrength + 0.10*(nap.streak-0.5) + 0.14*(nap.grain-0.5) + 0.04*(nap.speckle-0.5) - 0.10*scuff - 0.08*burnish)
	roughness := tsudClamp01(0.84 + 0.08*(nap.grain-0.5) + 0.05*(nap.cloud-0.5)*p.napStrength - 0.14*burnish - 0.06*scuff)
	aoBias := tsudClamp01(0.95 - 0.08*(1.0-nap.grain) - 0.06*scuff)

	sample := tsudSample{
		albedo:    tsudClampRGB(albedo),
		height:    height,
		roughness: roughness,
		aoBias:    aoBias,
		napTiltX:  nap.tiltX,
		napTiltY:  nap.tiltY,
	}

	// Optional subtle panel seam only when stitching is explicitly pushed high.
	extraSeam := tsudSmoothstep(0.55, 1.0, p.stitching)
	if extraSeam > 0 {
		seam := tsudEvalSeam(p, u, v, false, extraSeam*0.75, [3]float64{0.84, 0.75, 0.60}, 11)
		sample = tsudApplySeam(sample, seam)
	}
	return sample
}

// tsudEvalNubuck synthesizes rich saddle-brown weathered work-boot nubuck leather with
// scuff streaks, subtle hide pores, and burnished high-wear spots.
func tsudEvalNubuck(p tsudParams, u, v float64) tsudSample {
	nap := tsudSampleNap(p, u, v, 2, 2, 19)
	scuff, burnish := tsudEvalScuffs(p, u, v, 19)

	// Fine organic hide pores via high-frequency periodic Voronoi pits.
	poreCells := max(12, p.grainFreq)
	d1, _, _, _ := tsudPeriodicVoronoi(u, v, poreCells, poreCells, 0.85, p.seed+701)
	pore := 1.0 - tsudSmoothstep(0.0, 0.24, d1)

	saddleDeep := [3]float64{0.34, 0.19, 0.11}
	saddleBase := [3]float64{0.49, 0.30, 0.17}
	saddleWarm := [3]float64{0.62, 0.41, 0.24}

	napTone := tsudClamp01(0.48 + (nap.cloud-0.5)*(0.35+0.80*p.napStrength) + (nap.streak-0.5)*0.18*p.napStrength)
	var albedo [3]float64
	if napTone < 0.5 {
		albedo = tsudMixRGB(saddleDeep, saddleBase, napTone*2.0)
	} else {
		albedo = tsudMixRGB(saddleBase, saddleWarm, (napTone-0.5)*2.0)
	}

	// Work-boot scuffs lighten scraped top-grain; burnished spots darken & warm.
	albedo = tsudScaleRGB(albedo, 0.94+0.09*nap.grain+0.04*(nap.speckle-0.5)-0.12*pore)
	scuffCol := [3]float64{0.71, 0.52, 0.34}
	burnishCol := [3]float64{0.26, 0.14, 0.08}
	albedo = tsudMixRGB(albedo, scuffCol, scuff*0.44)
	albedo = tsudMixRGB(albedo, burnishCol, burnish*0.42)

	height := tsudClamp01(0.54 + 0.10*(nap.cloud-0.5)*p.napStrength + 0.11*(nap.grain-0.5) - 0.16*pore - 0.14*scuff - 0.10*burnish)
	roughness := tsudClamp01(0.76 + 0.08*(nap.grain-0.5) + 0.05*pore - 0.22*burnish - 0.08*scuff)
	aoBias := tsudClamp01(0.95 - 0.18*pore - 0.08*scuff - 0.05*(1.0-nap.grain))

	sample := tsudSample{
		albedo:    tsudClampRGB(albedo),
		height:    height,
		roughness: roughness,
		aoBias:    aoBias,
		napTiltX:  nap.tiltX * 0.85,
		napTiltY:  nap.tiltY * 0.85,
	}

	extraSeam := tsudSmoothstep(0.55, 1.0, p.stitching)
	if extraSeam > 0 {
		seam := tsudEvalSeam(p, u, v, true, extraSeam*0.85, [3]float64{0.78, 0.63, 0.42}, 23)
		sample = tsudApplySeam(sample, seam)
	}
	return sample
}

// tsudEvalAlcantara synthesizes sleek dark-charcoal automotive sports-car microsuede
// with ultra-fine uniform nap and subtle seam stitching.
func tsudEvalAlcantara(p tsudParams, u, v float64) tsudSample {
	// Finer uniform microsuede grain and softer, sleeker nap variation.
	fineP := p
	fineP.grainFreq = max(16, int(math.Round(float64(p.grainFreq)*1.5)))
	nap := tsudSampleNap(fineP, u, v, 1, 2, 37)
	scuff, burnish := tsudEvalScuffs(p, u, v, 37)

	charcoalDeep := [3]float64{0.11, 0.12, 0.13}
	charcoalMid := [3]float64{0.17, 0.18, 0.20}
	charcoalSheen := [3]float64{0.25, 0.26, 0.29}

	napTone := tsudClamp01(0.5 + (nap.cloud-0.5)*(0.35+0.75*p.napStrength) + (nap.streak-0.5)*0.14*p.napStrength)
	var albedo [3]float64
	if napTone < 0.5 {
		albedo = tsudMixRGB(charcoalDeep, charcoalMid, napTone*2.0)
	} else {
		albedo = tsudMixRGB(charcoalMid, charcoalSheen, (napTone-0.5)*2.0)
	}

	albedo = tsudScaleRGB(albedo, 0.94+0.10*nap.grain+0.04*(nap.speckle-0.5))
	albedo = tsudMixRGB(albedo, [3]float64{0.28, 0.29, 0.31}, scuff*0.24)
	albedo = tsudMixRGB(albedo, [3]float64{0.09, 0.10, 0.11}, burnish*0.28)

	height := tsudClamp01(0.52 + 0.08*(nap.cloud-0.5)*p.napStrength + 0.09*(nap.grain-0.5) + 0.03*(nap.speckle-0.5) - 0.06*scuff - 0.06*burnish)
	roughness := tsudClamp01(0.81 + 0.06*(nap.grain-0.5) + 0.04*(nap.cloud-0.5)*p.napStrength - 0.12*burnish - 0.04*scuff)
	aoBias := tsudClamp01(0.96 - 0.05*(1.0-nap.grain) - 0.04*scuff)

	sample := tsudSample{
		albedo:    tsudClampRGB(albedo),
		height:    height,
		roughness: roughness,
		aoBias:    aoBias,
		napTiltX:  nap.tiltX * 0.65,
		napTiltY:  nap.tiltY * 0.65,
	}

	// Subtle automotive contrast stitching scaled directly by p.stitching.
	if p.stitching > 0 {
		seam := tsudEvalSeam(p, u, v, false, p.stitching*0.75, [3]float64{0.46, 0.49, 0.54}, 41)
		sample = tsudApplySeam(sample, seam)
	}
	return sample
}

// tsudEvalStitched synthesizes Western desert-tan suede panels joined by recessed
// double-row saddle-stitching seams.
func tsudEvalStitched(p tsudParams, u, v float64) tsudSample {
	nap := tsudSampleNap(p, u, v, 2, 1, 53)
	scuff, burnish := tsudEvalScuffs(p, u, v, 53)

	desertDark := [3]float64{0.55, 0.37, 0.22}
	desertMid := [3]float64{0.71, 0.52, 0.33}
	desertLight := [3]float64{0.82, 0.64, 0.44}

	napTone := tsudClamp01(0.5 + (nap.cloud-0.5)*(0.42+0.88*p.napStrength) + (nap.streak-0.5)*0.20*p.napStrength)
	var albedo [3]float64
	if napTone < 0.5 {
		albedo = tsudMixRGB(desertDark, desertMid, napTone*2.0)
	} else {
		albedo = tsudMixRGB(desertMid, desertLight, (napTone-0.5)*2.0)
	}

	albedo = tsudScaleRGB(albedo, 0.93+0.11*nap.grain+0.04*(nap.speckle-0.5))
	albedo = tsudMixRGB(albedo, [3]float64{0.86, 0.72, 0.53}, scuff*0.30)
	albedo = tsudMixRGB(albedo, [3]float64{0.46, 0.30, 0.17}, burnish*0.28)

	height := tsudClamp01(0.54 + 0.12*(nap.cloud-0.5)*p.napStrength + 0.13*(nap.grain-0.5) + 0.04*(nap.speckle-0.5) - 0.09*scuff - 0.07*burnish)
	roughness := tsudClamp01(0.83 + 0.08*(nap.grain-0.5) + 0.04*(nap.cloud-0.5)*p.napStrength - 0.15*burnish - 0.06*scuff)
	aoBias := tsudClamp01(0.95 - 0.07*(1.0-nap.grain) - 0.06*scuff)

	sample := tsudSample{
		albedo:    tsudClampRGB(albedo),
		height:    height,
		roughness: roughness,
		aoBias:    aoBias,
		napTiltX:  nap.tiltX,
		napTiltY:  nap.tiltY,
	}

	// Prominent double-row Western saddle stitching scaled directly by p.stitching.
	if p.stitching > 0 {
		seam := tsudEvalSeam(p, u, v, true, tsudClamp01(p.stitching*1.35), [3]float64{0.91, 0.86, 0.75}, 59)
		sample = tsudApplySeam(sample, seam)
	}
	return sample
}

// tsudEvalDistressed synthesizes rugged olive-brown worn tactical suede with dark oiled
// creases and fuzzy worn patches.
func tsudEvalDistressed(p tsudParams, u, v float64) tsudSample {
	nap := tsudSampleNap(p, u, v, 2, 2, 71)
	scuff, burnish := tsudEvalScuffs(p, u, v, 71)

	// Dark oiled fold creases via warped ridged FBM.
	wU := u + 0.06*(tsudPeriodicFBM(u, v, max(2, p.napFreq), max(2, p.napFreq), 2, p.seed+809)-0.5)
	wV := v + 0.06*(tsudPeriodicFBM(u, v, max(2, p.napFreq), max(2, p.napFreq), 2, p.seed+823)-0.5)
	creaseRaw := tsudPeriodicRidgedFBM(wU, wV, max(2, p.napFreq*2), max(2, p.napFreq*2), 3, p.seed+839)
	crease := tsudSmoothstep(0.58, 0.92, creaseRaw) * (0.35 + 0.65*p.scuffAmount)

	// Fuzzy worn patches where the nap has frayed and lightened.
	fuzzPatch := tsudSmoothstep(0.55, 0.84, tsudPeriodicFBM(u, v, max(2, p.napFreq), max(2, p.napFreq), 3, p.seed+863)) * (0.30 + 0.70*p.napStrength)

	oliveDark := [3]float64{0.23, 0.22, 0.15}
	oliveBase := [3]float64{0.35, 0.34, 0.23}
	oliveWorn := [3]float64{0.48, 0.45, 0.32}

	napTone := tsudClamp01(0.46 + (nap.cloud-0.5)*(0.40+0.85*p.napStrength) + 0.25*fuzzPatch)
	var albedo [3]float64
	if napTone < 0.5 {
		albedo = tsudMixRGB(oliveDark, oliveBase, napTone*2.0)
	} else {
		albedo = tsudMixRGB(oliveBase, oliveWorn, (napTone-0.5)*2.0)
	}

	albedo = tsudScaleRGB(albedo, 0.92+0.12*nap.grain+0.05*(nap.speckle-0.5))
	oiledCol := [3]float64{0.15, 0.14, 0.09}
	albedo = tsudMixRGB(albedo, oiledCol, tsudClamp01(crease*0.62+burnish*0.35))
	albedo = tsudMixRGB(albedo, [3]float64{0.56, 0.52, 0.38}, scuff*0.36)

	height := tsudClamp01(0.50 + 0.13*(nap.cloud-0.5)*p.napStrength + 0.14*(nap.grain-0.5) + 0.08*fuzzPatch - 0.24*crease - 0.11*scuff - 0.08*burnish)
	roughness := tsudClamp01(0.84 + 0.09*fuzzPatch + 0.07*(nap.grain-0.5) - 0.20*burnish - 0.14*crease - 0.05*scuff)
	aoBias := tsudClamp01(0.94 - 0.30*crease - 0.08*scuff - 0.07*(1.0-nap.grain))

	sample := tsudSample{
		albedo:    tsudClampRGB(albedo),
		height:    height,
		roughness: roughness,
		aoBias:    aoBias,
		napTiltX:  nap.tiltX * 1.05,
		napTiltY:  nap.tiltY * 1.05,
	}

	extraSeam := tsudSmoothstep(0.55, 1.0, p.stitching)
	if extraSeam > 0 {
		seam := tsudEvalSeam(p, u, v, true, extraSeam*0.85, [3]float64{0.58, 0.54, 0.40}, 79)
		sample = tsudApplySeam(sample, seam)
	}
	return sample
}

// --- Strictly periodic seamless noise & Voronoi primitives ---

func tsudPeriodicNoise(u, v float64, freqX, freqY int, seed int64) float64 {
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

	x0 := tsudMod(ix, freqX)
	x1 := tsudMod(ix+1, freqX)
	y0 := tsudMod(iy, freqY)
	y1 := tsudMod(iy+1, freqY)

	n00 := tsudHashFloat(tsudHash2D(x0, y0, seed))
	n10 := tsudHashFloat(tsudHash2D(x1, y0, seed))
	n01 := tsudHashFloat(tsudHash2D(x0, y1, seed))
	n11 := tsudHashFloat(tsudHash2D(x1, y1, seed))

	nx0 := n00 + (n10-n00)*ux
	nx1 := n01 + (n11-n01)*ux
	return nx0 + (nx1-nx0)*uy
}

func tsudPeriodicFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := freqX, freqY
	for i := range octaves {
		sum += amp * tsudPeriodicNoise(u, v, fx, fy, seed+int64(i)*97)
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

func tsudPeriodicRidgedFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := freqX, freqY
	for i := range octaves {
		n := tsudPeriodicNoise(u, v, fx, fy, seed+int64(i)*131)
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

func tsudPeriodicVoronoi(u, v float64, cellsX, cellsY int, jitter float64, seed int64) (d1, d2, edgeDist float64, cellID uint64) {
	if cellsX < 1 {
		cellsX = 1
	}
	if cellsY < 1 {
		cellsY = 1
	}
	px := u * float64(cellsX)
	py := v * float64(cellsY)
	cx := int(math.Floor(px))
	cy := int(math.Floor(py))

	d1 = 1e9
	d2 = 1e9
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			nx := tsudMod(cx+dx, cellsX)
			ny := tsudMod(cy+dy, cellsY)
			h1 := tsudHash2D(nx, ny, seed)
			h2 := tsudHash2D(nx, ny, seed+199)
			ox := 0.5 + (tsudHashFloat(h1)-0.5)*jitter
			oy := 0.5 + (tsudHashFloat(h2)-0.5)*jitter
			rx := float64(cx+dx) + ox - px
			ry := float64(cy+dy) + oy - py
			d := math.Hypot(rx, ry)
			if d < d1 {
				d2 = d1
				d1 = d
				cellID = h1
			} else if d < d2 {
				d2 = d
			}
		}
	}
	edgeDist = d2 - d1
	return d1, d2, edgeDist, cellID
}

// --- Math, hash, and color helpers ---

func tsudHash2D(x, y int, seed int64) uint64 {
	h := uint64(seed) ^ 0x517cc1b727220a95
	h ^= uint64(int64(x)) * 0x9e3779b97f4a7c15
	h = tsudHashU64(h)
	h ^= uint64(int64(y)) * 0xbf58476d1ce4e5b9
	return tsudHashU64(h)
}

func tsudHashU64(x uint64) uint64 {
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	return x
}

func tsudHashFloat(h uint64) float64 {
	return float64(h&0xffffff) / float64(0x1000000)
}

func tsudMod(a, n int) int {
	m := a % n
	if m < 0 {
		m += n
	}
	return m
}

func tsudSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := tsudClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tsudMix(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tsudMixRGB(a, b [3]float64, t float64) [3]float64 {
	t = tsudClamp01(t)
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tsudScaleRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{c[0] * s, c[1] * s, c[2] * s}
}

func tsudClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tsudClampRGB(c [3]float64) [3]float64 {
	return [3]float64{tsudClamp01(c[0]), tsudClamp01(c[1]), tsudClamp01(c[2])}
}

func tsudQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tsudClamp01(v) * 255.0))
}

func tsudRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
