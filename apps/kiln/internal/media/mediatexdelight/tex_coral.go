package mediatexdelight

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexCoralPreset names a procedural coral surface preset.
type TexCoralPreset string

const (
	TexCoralBrain     TexCoralPreset = "brain"
	TexCoralHoneycomb TexCoralPreset = "honeycomb"
	TexCoralBleached  TexCoralPreset = "bleached"
	TexCoralReef      TexCoralPreset = "reef"
	TexCoralBiolum    TexCoralPreset = "biolum"
)

// TexCoralMode names the primary PBR map channel rendered by texcoral.
type TexCoralMode string

const (
	TexCoralAlbedo    TexCoralMode = "albedo"
	TexCoralNormal    TexCoralMode = "normal"
	TexCoralRoughness TexCoralMode = "roughness"
	TexCoralHeight    TexCoralMode = "height"
	TexCoralAO        TexCoralMode = "ao"
)

const (
	DefaultTexCoralWidth          = 512
	DefaultTexCoralHeight         = 512
	MinTexCoralDim                = 1
	MaxTexCoralDim                = 4096
	DefaultTexCoralPreset         = TexCoralBrain
	DefaultTexCoralMode           = TexCoralAlbedo
	DefaultTexCoralScale          = 1.0
	MinTexCoralScale              = 0.25
	MaxTexCoralScale              = 8.0
	DefaultTexCoralRidgeFreq      = 1.0
	MinTexCoralRidgeFreq          = 0.25
	MaxTexCoralRidgeFreq          = 4.0
	DefaultTexCoralPoreDepth      = 0.55
	MinTexCoralPoreDepth          = 0.0
	MaxTexCoralPoreDepth          = 1.0
	DefaultTexCoralWetness        = 0.45
	MinTexCoralWetness            = 0.0
	MaxTexCoralWetness            = 1.0
	DefaultTexCoralColorVariation = 0.5
	MinTexCoralColorVariation     = 0.0
	MaxTexCoralColorVariation     = 1.0
	DefaultTexCoralSeed           = int64(1)
)

// ListTexCoralPresets returns all supported coral presets in canonical order.
func ListTexCoralPresets() []string {
	return []string{
		string(TexCoralBrain),
		string(TexCoralHoneycomb),
		string(TexCoralBleached),
		string(TexCoralReef),
		string(TexCoralBiolum),
	}
}

// ParseTexCoralPreset validates and normalizes a coral preset name.
func ParseTexCoralPreset(raw string) (TexCoralPreset, error) {
	p := TexCoralPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexCoralBrain, TexCoralHoneycomb, TexCoralBleached, TexCoralReef, TexCoralBiolum:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex coral preset %q (want %s)", raw, strings.Join(ListTexCoralPresets(), ", "))
	}
}

// ListTexCoralModes returns all supported coral PBR output modes in canonical order.
func ListTexCoralModes() []string {
	return []string{
		string(TexCoralAlbedo),
		string(TexCoralNormal),
		string(TexCoralRoughness),
		string(TexCoralHeight),
		string(TexCoralAO),
	}
}

// ParseTexCoralMode validates and normalizes a coral output mode.
func ParseTexCoralMode(raw string) (TexCoralMode, error) {
	m := TexCoralMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexCoralAlbedo, TexCoralNormal, TexCoralRoughness, TexCoralHeight, TexCoralAO:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex coral mode %q (want %s)", raw, strings.Join(ListTexCoralModes(), ", "))
	}
}

// TexCoralOptions configures procedural seamless coral PBR texture generation.
type TexCoralOptions struct {
	Width          int
	Height         int
	Preset         TexCoralPreset
	Mode           TexCoralMode
	Scale          float64
	RidgeFreq      float64
	PoreDepth      float64
	Wetness        float64
	ColorVariation float64
	Seed           int64
	OutNormal      string
	OutRoughness   string
	OutHeight      string
	OutAO          string
}

// DefaultTexCoralOptions returns TexCoralOptions populated with defaults.
func DefaultTexCoralOptions() TexCoralOptions {
	return TexCoralOptions{
		Width:          DefaultTexCoralWidth,
		Height:         DefaultTexCoralHeight,
		Preset:         DefaultTexCoralPreset,
		Mode:           DefaultTexCoralMode,
		Scale:          DefaultTexCoralScale,
		RidgeFreq:      DefaultTexCoralRidgeFreq,
		PoreDepth:      DefaultTexCoralPoreDepth,
		Wetness:        DefaultTexCoralWetness,
		ColorVariation: DefaultTexCoralColorVariation,
		Seed:           DefaultTexCoralSeed,
	}
}

// TexCoralOutputs holds the primary image and any requested companion PBR maps.
type TexCoralOutputs struct {
	Primary   *image.NRGBA
	Albedo    *image.NRGBA
	Normal    *image.NRGBA
	Roughness *image.NRGBA
	Height    *image.NRGBA
	AO        *image.NRGBA
}

// TexCoralReport summarizes a generated coral texture or PBR map set.
type TexCoralReport struct {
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
	RidgeFreq       float64 `json:"ridgeFreq"`
	PoreDepth       float64 `json:"poreDepth"`
	Wetness         float64 `json:"wetness"`
	ColorVariation  float64 `json:"colorVariation"`
	Seed            int64   `json:"seed"`
	MeanHeight      float64 `json:"meanHeight"`
	MeanRoughness   float64 `json:"meanRoughness"`
	MeanAO          float64 `json:"meanAO"`
	MeanLuminance   float64 `json:"meanLuminance"`
	ContrastStdDev  float64 `json:"contrastStdDev"`
}

type tcrlParams struct {
	width          int
	height         int
	preset         TexCoralPreset
	mode           TexCoralMode
	scale          float64
	ridgeFreq      float64
	poreDepth      float64
	wetness        float64
	colorVariation float64
	seed           int64
}

type tcrlSample struct {
	albedo    [3]float64
	height    float64
	roughness float64
	ao        float64
}

// GenerateCoral synthesizes a single coral PBR texture for opts.Mode.
func GenerateCoral(opts TexCoralOptions) (*image.NRGBA, TexCoralReport, error) {
	out, rep, err := tcrlGenerate(opts, false, false, false, false)
	if err != nil {
		return nil, TexCoralReport{}, err
	}
	return out.Primary, rep, nil
}

// GenerateCoralSet synthesizes the primary mode image plus any requested companion PBR maps.
func GenerateCoralSet(opts TexCoralOptions, wantNormal, wantRoughness, wantHeight, wantAO bool) (TexCoralOutputs, TexCoralReport, error) {
	return tcrlGenerate(opts, wantNormal, wantRoughness, wantHeight, wantAO)
}

// GenerateCoralFile synthesizes the coral texture and any optional companion PBR maps
// configured via opts.OutNormal, opts.OutRoughness, opts.OutHeight, and opts.OutAO,
// writing each as a PNG file.
func GenerateCoralFile(outPath string, opts TexCoralOptions) (TexCoralReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexCoralReport{}, fmt.Errorf("media: output path is required")
	}
	wantNormal := strings.TrimSpace(opts.OutNormal) != ""
	wantRoughness := strings.TrimSpace(opts.OutRoughness) != ""
	wantHeight := strings.TrimSpace(opts.OutHeight) != ""
	wantAO := strings.TrimSpace(opts.OutAO) != ""

	outputs, report, err := tcrlGenerate(opts, wantNormal, wantRoughness, wantHeight, wantAO)
	if err != nil {
		return TexCoralReport{}, err
	}
	if err := tcrlWritePNGPath(outPath, outputs.Primary); err != nil {
		return TexCoralReport{}, err
	}
	report.Output = outPath

	if wantNormal {
		if err := tcrlWritePNGPath(opts.OutNormal, outputs.Normal); err != nil {
			return TexCoralReport{}, err
		}
		report.NormalOutput = opts.OutNormal
	}
	if wantRoughness {
		if err := tcrlWritePNGPath(opts.OutRoughness, outputs.Roughness); err != nil {
			return TexCoralReport{}, err
		}
		report.RoughnessOutput = opts.OutRoughness
	}
	if wantHeight {
		if err := tcrlWritePNGPath(opts.OutHeight, outputs.Height); err != nil {
			return TexCoralReport{}, err
		}
		report.HeightOutput = opts.OutHeight
	}
	if wantAO {
		if err := tcrlWritePNGPath(opts.OutAO, outputs.AO); err != nil {
			return TexCoralReport{}, err
		}
		report.AOOutput = opts.OutAO
	}
	return report, nil
}

func tcrlWritePNGPath(path string, img image.Image) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(path, img)
}

func tcrlResolveParams(opts TexCoralOptions) (tcrlParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexCoralWidth
	}
	if w < MinTexCoralDim || w > MaxTexCoralDim {
		return tcrlParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexCoralDim, MaxTexCoralDim, w)
	}
	h := opts.Height
	if h == 0 {
		h = DefaultTexCoralHeight
	}
	if h < MinTexCoralDim || h > MaxTexCoralDim {
		return tcrlParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexCoralDim, MaxTexCoralDim, h)
	}

	preset := opts.Preset
	if preset == "" {
		preset = DefaultTexCoralPreset
	}
	preset, err := ParseTexCoralPreset(string(preset))
	if err != nil {
		return tcrlParams{}, err
	}

	mode := opts.Mode
	if mode == "" {
		mode = DefaultTexCoralMode
	}
	mode, err = ParseTexCoralMode(string(mode))
	if err != nil {
		return tcrlParams{}, err
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexCoralScale
	}
	if err := tcrlValidateFloat("scale", scale, MinTexCoralScale, MaxTexCoralScale); err != nil {
		return tcrlParams{}, err
	}

	ridgeFreq := opts.RidgeFreq
	if ridgeFreq == 0 {
		ridgeFreq = DefaultTexCoralRidgeFreq
	}
	if err := tcrlValidateFloat("ridgeFreq", ridgeFreq, MinTexCoralRidgeFreq, MaxTexCoralRidgeFreq); err != nil {
		return tcrlParams{}, err
	}

	if err := tcrlValidateFloat("poreDepth", opts.PoreDepth, MinTexCoralPoreDepth, MaxTexCoralPoreDepth); err != nil {
		return tcrlParams{}, err
	}
	if err := tcrlValidateFloat("wetness", opts.Wetness, MinTexCoralWetness, MaxTexCoralWetness); err != nil {
		return tcrlParams{}, err
	}
	if err := tcrlValidateFloat("colorVariation", opts.ColorVariation, MinTexCoralColorVariation, MaxTexCoralColorVariation); err != nil {
		return tcrlParams{}, err
	}

	return tcrlParams{
		width:          w,
		height:         h,
		preset:         preset,
		mode:           mode,
		scale:          scale,
		ridgeFreq:      ridgeFreq,
		poreDepth:      opts.PoreDepth,
		wetness:        opts.Wetness,
		colorVariation: opts.ColorVariation,
		seed:           opts.Seed,
	}, nil
}

func tcrlValidateFloat(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tcrlGenerate(opts TexCoralOptions, wantNormal, wantRoughness, wantHeight, wantAO bool) (TexCoralOutputs, TexCoralReport, error) {
	p, err := tcrlResolveParams(opts)
	if err != nil {
		return TexCoralOutputs{}, TexCoralReport{}, err
	}

	total := p.width * p.height
	albedoBuf := make([][3]float64, total)
	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	baseAOBuf := make([]float64, total)

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	var heightSum, roughSum float64
	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		row := y * p.width
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := tcrlEvalPixel(p, u, v)
			idx := row + x
			albedoBuf[idx] = s.albedo
			heightBuf[idx] = s.height
			roughBuf[idx] = s.roughness
			baseAOBuf[idx] = s.ao
			heightSum += s.height
			roughSum += s.roughness
		}
	}

	// Compute wrapped cavity AO combining height-horizon occlusion with analytical pore/valley AO.
	aoBuf := tcrlComputeAO(heightBuf, baseAOBuf, p.width, p.height)
	var aoSum float64
	for _, v := range aoBuf {
		aoSum += v
	}

	// Allocate requested image buffers.
	rect := image.Rect(0, 0, p.width, p.height)
	needAlbedo := p.mode == TexCoralAlbedo
	needNormal := wantNormal || p.mode == TexCoralNormal
	needRough := wantRoughness || p.mode == TexCoralRoughness
	needHeight := wantHeight || p.mode == TexCoralHeight
	needAO := wantAO || p.mode == TexCoralAO

	var albedoImg, normalImg, roughImg, heightImg, aoImg *image.NRGBA
	if needAlbedo {
		albedoImg = image.NewNRGBA(rect)
		for y := range p.height {
			rowOff := y * albedoImg.Stride
			rowIdx := y * p.width
			for x := range p.width {
				c := albedoBuf[rowIdx+x]
				o := rowOff + x*4
				albedoImg.Pix[o+0] = tcrlQuantizeU8(c[0])
				albedoImg.Pix[o+1] = tcrlQuantizeU8(c[1])
				albedoImg.Pix[o+2] = tcrlQuantizeU8(c[2])
				albedoImg.Pix[o+3] = 255
			}
		}
	}
	if needNormal {
		normalStrength := tcrlNormalStrength(p)
		normalImg = tcrlBuildNormalMap(heightBuf, p.width, p.height, normalStrength)
	}
	if needRough {
		roughImg = tcrlBuildGrayscaleMap(roughBuf, p.width, p.height)
	}
	if needHeight {
		heightImg = tcrlBuildGrayscaleMap(heightBuf, p.width, p.height)
	}
	if needAO {
		aoImg = tcrlBuildGrayscaleMap(aoBuf, p.width, p.height)
	}

	var primary *image.NRGBA
	switch p.mode {
	case TexCoralNormal:
		primary = normalImg
	case TexCoralRoughness:
		primary = roughImg
	case TexCoralHeight:
		primary = heightImg
	case TexCoralAO:
		primary = aoImg
	default:
		primary = albedoImg
	}

	var lumaSum, lumaSqSum float64
	for i := 0; i < len(primary.Pix); i += 4 {
		luma := (0.2126*float64(primary.Pix[i]) + 0.7152*float64(primary.Pix[i+1]) + 0.0722*float64(primary.Pix[i+2])) / 255.0
		lumaSum += luma
		lumaSqSum += luma * luma
	}

	n := float64(total)
	meanLuma := lumaSum / n
	variance := math.Max(0, lumaSqSum/n-meanLuma*meanLuma)

	report := TexCoralReport{
		Width:          p.width,
		Height:         p.height,
		Preset:         string(p.preset),
		Mode:           string(p.mode),
		Scale:          tcrlRound6(p.scale),
		RidgeFreq:      tcrlRound6(p.ridgeFreq),
		PoreDepth:      tcrlRound6(p.poreDepth),
		Wetness:        tcrlRound6(p.wetness),
		ColorVariation: tcrlRound6(p.colorVariation),
		Seed:           p.seed,
		MeanHeight:     tcrlRound6(heightSum / n),
		MeanRoughness:  tcrlRound6(roughSum / n),
		MeanAO:         tcrlRound6(aoSum / n),
		MeanLuminance:  tcrlRound6(meanLuma),
		ContrastStdDev: tcrlRound6(math.Sqrt(variance)),
	}

	out := TexCoralOutputs{
		Primary: primary,
		Albedo:  albedoImg,
	}
	if wantNormal {
		out.Normal = normalImg
	}
	if wantRoughness {
		out.Roughness = roughImg
	}
	if wantHeight {
		out.Height = heightImg
	}
	if wantAO {
		out.AO = aoImg
	}
	return out, report, nil
}

func tcrlNormalStrength(p tcrlParams) float64 {
	base := 3.2 + 1.6*p.poreDepth
	switch p.preset {
	case TexCoralBrain:
		return base * 1.15
	case TexCoralHoneycomb:
		return base * 1.25
	case TexCoralBleached:
		return base * 1.05
	case TexCoralReef:
		return base * 1.10
	case TexCoralBiolum:
		return base * 1.15
	default:
		return base
	}
}

func tcrlBuildGrayscaleMap(buf []float64, w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		rowOff := y * img.Stride
		rowIdx := y * w
		for x := range w {
			v := tcrlQuantizeU8(buf[rowIdx+x])
			o := rowOff + x*4
			img.Pix[o+0] = v
			img.Pix[o+1] = v
			img.Pix[o+2] = v
			img.Pix[o+3] = 255
		}
	}
	return img
}

// tcrlBuildNormalMap derives a seamless tangent-space normal map (+X right, +Y up, +Z out)
// from a wrapped heightfield using a 3x3 Sobel kernel.
func tcrlBuildNormalMap(heightBuf []float64, w, h int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	// Scale gradient strength gently with resolution so normals remain consistent across sizes.
	resFactor := math.Sqrt(float64(w*h)) / 256.0
	if resFactor < 0.5 {
		resFactor = 0.5
	}
	if resFactor > 2.0 {
		resFactor = 2.0
	}
	k := strength * resFactor

	for y := range h {
		ym := tcrlMod(y-1, h)
		yp := tcrlMod(y+1, h)
		rowOff := y * img.Stride
		for x := range w {
			xm := tcrlMod(x-1, w)
			xp := tcrlMod(x+1, w)

			tl := heightBuf[ym*w+xm]
			t := heightBuf[ym*w+x]
			tr := heightBuf[ym*w+xp]
			l := heightBuf[y*w+xm]
			r := heightBuf[y*w+xp]
			bl := heightBuf[yp*w+xm]
			b := heightBuf[yp*w+x]
			br := heightBuf[yp*w+xp]

			dhdx := (tr + 2.0*r + br) - (tl + 2.0*l + bl)
			dhdy := (bl + 2.0*b + br) - (tl + 2.0*t + tr)

			nx := -dhdx * k
			ny := dhdy * k
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			o := rowOff + x*4
			img.Pix[o+0] = tcrlQuantizeU8(0.5*nx + 0.5)
			img.Pix[o+1] = tcrlQuantizeU8(0.5*ny + 0.5)
			img.Pix[o+2] = tcrlQuantizeU8(0.5*nz + 0.5)
			img.Pix[o+3] = 255
		}
	}
	return img
}

// tcrlComputeAO blends wrapped multi-radius height cavity occlusion with analytical crevice AO.
func tcrlComputeAO(heightBuf, baseAOBuf []float64, w, h int) []float64 {
	out := make([]float64, w*h)
	r1 := max(1, min(w, h)/64)
	r2 := max(2, min(w, h)/24)
	offsets := [][2]int{
		{-r1, 0}, {r1, 0}, {0, -r1}, {0, r1},
		{-r1, -r1}, {r1, -r1}, {-r1, r1}, {r1, r1},
		{-r2, 0}, {r2, 0}, {0, -r2}, {0, r2},
	}
	invCount := 1.0 / float64(len(offsets))
	for y := range h {
		rowIdx := y * w
		for x := range w {
			idx := rowIdx + x
			hc := heightBuf[idx]
			var occ float64
			for _, off := range offsets {
				nx := tcrlMod(x+off[0], w)
				ny := tcrlMod(y+off[1], h)
				diff := heightBuf[ny*w+nx] - hc
				if diff > 0 {
					occ += diff
				}
			}
			cavityAO := tcrlClamp01(1.0 - occ*invCount*3.6)
			out[idx] = tcrlClamp01(0.55*baseAOBuf[idx] + 0.45*cavityAO)
		}
	}
	return out
}

func tcrlEvalPixel(p tcrlParams, u, v float64) tcrlSample {
	switch p.preset {
	case TexCoralHoneycomb:
		return tcrlEvalHoneycomb(p, u, v)
	case TexCoralBleached:
		return tcrlEvalBleached(p, u, v)
	case TexCoralReef:
		return tcrlEvalReef(p, u, v)
	case TexCoralBiolum:
		return tcrlEvalBiolum(p, u, v)
	default:
		return tcrlEvalBrain(p, u, v)
	}
}

func tcrlScaledFreq(base int, scale float64) int {
	f := int(math.Round(float64(base) * scale))
	if f < 1 {
		return 1
	}
	return f
}

// tcrlEvalBrain synthesizes organic meandering labyrinthine brain-coral ridges and deep valleys
// with warm coral-orange/gold crests and micro-ridged septa.
func tcrlEvalBrain(p tcrlParams, u, v float64) tcrlSample {
	fWarp := tcrlScaledFreq(3, p.scale)
	fField := tcrlScaledFreq(4, p.scale)
	fSepta := tcrlScaledFreq(28, p.scale)
	fPore := tcrlScaledFreq(40, p.scale)

	// Two-stage periodic domain warp produces natural twisting Turing-like meanders.
	w1u := tcrlPeriodicFBM(u, v, fWarp, fWarp, 3, p.seed+101) - 0.5
	w1v := tcrlPeriodicFBM(u, v, fWarp, fWarp, 3, p.seed+137) - 0.5
	wu := u + 0.16*w1u
	wv := v + 0.16*w1v

	w2u := tcrlPeriodicFBM(wu, wv, fWarp*2, fWarp*2, 2, p.seed+179) - 0.5
	w2v := tcrlPeriodicFBM(wu, wv, fWarp*2, fWarp*2, 2, p.seed+211) - 0.5
	mu := wu + 0.06*w2u
	mv := wv + 0.06*w2v

	// Periodic scalar field folded into continuous labyrinth ridges and valleys.
	phi := tcrlPeriodicFBM(mu, mv, fField, fField, 3, p.seed+251)
	labyrinthPhase := 2.0 * math.Pi * (3.8 * p.ridgeFreq) * phi
	wave := 0.5 + 0.5*math.Sin(labyrinthPhase)

	// Rounded fleshy ridge profile with deep narrow valleys.
	ridge := math.Pow(tcrlSmoothstep(0.08, 0.92, wave), 0.72)
	valley := 1.0 - ridge
	crestMask := tcrlSmoothstep(0.58, 0.96, ridge)

	// Fine perpendicular calcareous septa ridges along the walls and crests.
	septaFreq := math.Max(1.0, p.ridgeFreq)
	septaField := tcrlPeriodicFBM(mu, mv, fSepta, fSepta, 2, p.seed+307)
	septaWave := 0.5 + 0.5*math.Sin(2.0*math.Pi*(septaField*2.5*septaFreq+phi*8.0))
	septa := (septaWave - 0.5) * (0.14 + 0.16*p.poreDepth) * (0.35 + 0.65*ridge)

	// Fine calcareous micro-pores and organic surface grain.
	poreVal, _, _, _ := tcrlPeriodicVoronoi(u, v, fPore, fPore, 0.85, p.seed+359)
	porePit := (1.0 - tcrlSmoothstep(0.0, 0.28, poreVal)) * p.poreDepth
	grain := tcrlPeriodicFBM(u, v, fPore*2, fPore*2, 2, p.seed+401)

	height := tcrlClamp01(0.14 + 0.74*ridge + septa - 0.16*porePit + 0.04*(grain-0.5))

	// Warm coral-orange and golden crests transitioning to deep rust/olive-umber valleys.
	patch := tcrlPeriodicFBM(u, v, tcrlScaledFreq(2, p.scale), tcrlScaledFreq(2, p.scale), 3, p.seed+443)
	valleyCol := [3]float64{0.24, 0.14, 0.11}
	midCoral := [3]float64{0.82, 0.37, 0.20}
	goldCrest := [3]float64{0.95, 0.72, 0.34}
	amberVar := [3]float64{0.88, 0.29, 0.31}

	crestCol := tcrlMixRGB(goldCrest, amberVar, tcrlClamp01((patch-0.35)*1.4)*p.colorVariation)
	bodyCol := tcrlMixRGB(valleyCol, midCoral, tcrlSmoothstep(0.10, 0.65, ridge))
	albedo := tcrlMixRGB(bodyCol, crestCol, crestMask*0.82)
	// Highlight fine septa ribs slightly pale calcareous cream.
	albedo = tcrlMixRGB(albedo, [3]float64{0.96, 0.88, 0.72}, tcrlClamp01(septa*2.2)*0.32)
	albedo = tcrlScaleScalarRGB(albedo, 0.92+0.12*grain-0.18*porePit)

	// Wet mucus sheen lowers roughness on living coral crests while keeping deep pores matte.
	wetFactor := p.wetness * (0.45 + 0.55*ridge)
	roughness := tcrlClamp01(0.76 - 0.44*wetFactor + 0.16*valley + 0.12*porePit + 0.05*(grain-0.5))
	ao := tcrlClamp01(0.26 + 0.74*ridge - 0.28*porePit)

	return tcrlSample{
		albedo:    tcrlClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
	}
}

// tcrlEvalHoneycomb synthesizes Voronoi cellular star-coral corallite cups with raised rims
// and recessed dark polyp centers.
func tcrlEvalHoneycomb(p tcrlParams, u, v float64) tcrlSample {
	cells := tcrlScaledFreq(int(math.Round(7.0*p.ridgeFreq)), p.scale)
	if cells < 3 {
		cells = 3
	}
	fWarp := tcrlScaledFreq(4, p.scale)
	fPore := tcrlScaledFreq(36, p.scale)

	// Gentle organic wobble so corallite polygons look biological rather than rigid geometry.
	wu := u + 0.025*(tcrlPeriodicFBM(u, v, fWarp, fWarp, 2, p.seed+503)-0.5)
	wv := v + 0.025*(tcrlPeriodicFBM(u, v, fWarp, fWarp, 2, p.seed+521)-0.5)

	d1, _, edgeDist, rx, ry, cellID := tcrlPeriodicVoronoiVec(wu, wv, cells, cells, 0.62, p.seed+557)
	angle := math.Atan2(ry, rx)

	// Corallite profile: raised wall near cell boundary, sloping inward to recessed polyp cup.
	rimWall := 1.0 - tcrlSmoothstep(0.0, 0.24, edgeDist)
	cupDepth := 1.0 - tcrlSmoothstep(0.06, 0.44, d1)
	midSlope := tcrlClamp01(1.0 - rimWall*0.7 - cupDepth*0.8)

	// Star-coral radial septa (12-16 radiating ribs around each corallite cup).
	septaCount := 12.0 + 4.0*math.Floor(tcrlHashFloat(cellID)*2.0)
	septaRib := 0.5 + 0.5*math.Sin(angle*septaCount+tcrlHashFloat(cellID^0x5a5a)*2.0*math.Pi)
	septaMask := tcrlSmoothstep(0.08, 0.24, d1) * (1.0 - tcrlSmoothstep(0.38, 0.58, d1))
	septaRelief := (septaRib - 0.5) * septaMask * (0.14 + 0.16*p.poreDepth)

	// Calcareous micro-pitting on rims and inter-corallite walls.
	pitNoise := tcrlPeriodicRidgedFBM(u, v, fPore, fPore, 3, p.seed+587)
	pit := (1.0 - pitNoise) * p.poreDepth * 0.16
	grain := tcrlPeriodicFBM(u, v, fPore*2, fPore*2, 2, p.seed+607)

	cupCarve := cupDepth * (0.42 + 0.34*p.poreDepth)
	height := tcrlClamp01(0.56 + 0.34*rimWall - cupCarve + septaRelief - pit + 0.04*(grain-0.5))

	// Warm ochre-tan rims, coral-pink/amber slopes, dark teal-umber recessed polyp centers.
	cellVar := tcrlHashFloat(tcrlHashU64(cellID + 991))
	patch := tcrlPeriodicFBM(u, v, tcrlScaledFreq(2, p.scale), tcrlScaledFreq(2, p.scale), 2, p.seed+641)

	rimCol := tcrlMixRGB([3]float64{0.85, 0.72, 0.52}, [3]float64{0.92, 0.64, 0.44}, cellVar*p.colorVariation)
	slopeCol := tcrlMixRGB([3]float64{0.72, 0.44, 0.32}, [3]float64{0.58, 0.52, 0.30}, patch*p.colorVariation)
	polypCol := tcrlMixRGB([3]float64{0.10, 0.22, 0.21}, [3]float64{0.20, 0.12, 0.18}, cellVar*p.colorVariation)

	albedo := tcrlMixRGB(slopeCol, rimCol, tcrlSmoothstep(0.15, 0.85, rimWall))
	albedo = tcrlMixRGB(albedo, polypCol, tcrlSmoothstep(0.20, 0.88, cupDepth))
	albedo = tcrlMixRGB(albedo, [3]float64{0.92, 0.86, 0.74}, tcrlClamp01(septaRelief*2.5)*0.40*midSlope)
	albedo = tcrlScaleScalarRGB(albedo, 0.93+0.12*grain-0.14*pit)

	// Wet sheen on living polyp rims, slightly rougher calcareous walls.
	roughness := tcrlClamp01(0.78 - 0.38*p.wetness*(0.4+0.6*rimWall) + 0.14*pit + 0.08*cupDepth + 0.04*(grain-0.5))
	ao := tcrlClamp01(0.96 - 0.68*cupDepth - 0.18*pit + 0.06*rimWall)

	return tcrlSample{
		albedo:    tcrlClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
	}
}

// tcrlEvalBleached synthesizes chalky pale-ivory sun-bleached dead coral skeleton
// with porous calcareous pitting.
func tcrlEvalBleached(p tcrlParams, u, v float64) tcrlSample {
	fMacro := tcrlScaledFreq(4, p.scale)
	fCells := tcrlScaledFreq(int(math.Round(9.0*p.ridgeFreq)), p.scale)
	if fCells < 3 {
		fCells = 3
	}
	fPoreMed := tcrlScaledFreq(24, p.scale)
	fPoreFine := tcrlScaledFreq(56, p.scale)

	// Subtle eroded fossil skeletal ridges beneath the chalky pitting.
	wu := u + 0.08*(tcrlPeriodicFBM(u, v, fMacro, fMacro, 3, p.seed+701)-0.5)
	wv := v + 0.08*(tcrlPeriodicFBM(u, v, fMacro, fMacro, 3, p.seed+719)-0.5)
	macro := tcrlPeriodicFBM(wu, wv, fMacro, fMacro, 3, p.seed+733)
	skeletonWave := 0.5 + 0.5*math.Sin(2.0*math.Pi*2.4*p.ridgeFreq*macro)
	skeletonRidge := tcrlSmoothstep(0.20, 0.85, skeletonWave)

	// Multi-scale calcareous sponge-like pores (corallite scars + fine micro-pitting).
	dLarge, _, edgeLarge, _ := tcrlPeriodicVoronoi(wu, wv, fCells, fCells, 0.82, p.seed+751)
	largePore := (1.0 - tcrlSmoothstep(0.05, 0.34, dLarge)) * (0.45 + 0.55*p.poreDepth)
	wallMask := 1.0 - tcrlSmoothstep(0.0, 0.18, edgeLarge)

	dMed, _, _, _ := tcrlPeriodicVoronoi(u, v, fPoreMed, fPoreMed, 0.90, p.seed+773)
	medPore := (1.0 - tcrlSmoothstep(0.04, 0.30, dMed)) * (0.35 + 0.65*p.poreDepth)

	dFine, _, _, _ := tcrlPeriodicVoronoi(u, v, fPoreFine, fPoreFine, 0.92, p.seed+797)
	finePore := (1.0 - tcrlSmoothstep(0.05, 0.32, dFine)) * (0.25 + 0.75*p.poreDepth)

	chalkGrain := tcrlPeriodicFBM(u, v, fPoreFine, fPoreFine, 3, p.seed+821)

	totalPore := tcrlClamp01(0.55*largePore + 0.35*medPore + 0.25*finePore)
	height := tcrlClamp01(0.58 + 0.22*skeletonRidge + 0.12*wallMask - 0.54*totalPore + 0.06*(chalkGrain-0.5))

	// Sun-bleached pale ivory, bone white, and warm limestone-gray dust inside eroded pits.
	ivory := [3]float64{0.93, 0.90, 0.84}
	chalkWhite := [3]float64{0.96, 0.95, 0.92}
	limestonePit := [3]float64{0.71, 0.66, 0.58}
	sunTint := [3]float64{0.89, 0.84, 0.74}

	tintField := tcrlPeriodicFBM(u, v, tcrlScaledFreq(3, p.scale), tcrlScaledFreq(3, p.scale), 2, p.seed+853)
	baseBone := tcrlMixRGB(ivory, chalkWhite, tcrlSmoothstep(0.35, 0.85, skeletonRidge))
	baseBone = tcrlMixRGB(baseBone, sunTint, tintField*0.55*p.colorVariation)
	albedo := tcrlMixRGB(baseBone, limestonePit, totalPore*0.72)
	albedo = tcrlScaleScalarRGB(albedo, 0.95+0.09*chalkGrain)

	// Dead bleached skeleton is chalky and matte even with mild moisture.
	roughness := tcrlClamp01(0.88 - 0.18*p.wetness*(1.0-totalPore) + 0.08*totalPore + 0.04*(chalkGrain-0.5))
	ao := tcrlClamp01(0.98 - 0.66*totalPore - 0.10*(1.0-skeletonRidge))

	return tcrlSample{
		albedo:    tcrlClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
	}
}

// tcrlEvalReef synthesizes vibrant multi-colored living coral crust blending magenta, teal,
// and tangerine patches with wet sheen and staghorn/sea-fan nubs.
func tcrlEvalReef(p tcrlParams, u, v float64) tcrlSample {
	fPatch := tcrlScaledFreq(2, p.scale)
	fNub := tcrlScaledFreq(int(math.Round(10.0*p.ridgeFreq)), p.scale)
	if fNub < 3 {
		fNub = 3
	}
	fBranch := tcrlScaledFreq(5, p.scale)
	fPore := tcrlScaledFreq(36, p.scale)

	// Domain-warped organic colony patches.
	wu := u + 0.12*(tcrlPeriodicFBM(u, v, fPatch*2, fPatch*2, 3, p.seed+907)-0.5)
	wv := v + 0.12*(tcrlPeriodicFBM(u, v, fPatch*2, fPatch*2, 3, p.seed+929)-0.5)

	// Clustered staghorn/sea-fan nubs and encrusted corallite bumps.
	dNub, _, edgeNub, cellID := tcrlPeriodicVoronoi(wu, wv, fNub, fNub, 0.78, p.seed+947)
	nubHeight := 1.0 - tcrlSmoothstep(0.0, 0.58, dNub)
	nubCrevice := 1.0 - tcrlSmoothstep(0.0, 0.14, edgeNub)
	branchRidge := tcrlPeriodicRidgedFBM(wu, wv, fBranch, fBranch, 3, p.seed+971)

	// Fine polyp pores dotting the living coral nubs.
	dPore, _, _, _ := tcrlPeriodicVoronoi(u, v, fPore, fPore, 0.88, p.seed+997)
	pore := (1.0 - tcrlSmoothstep(0.0, 0.25, dPore)) * p.poreDepth
	grain := tcrlPeriodicFBM(u, v, fPore*2, fPore*2, 2, p.seed+1013)

	height := tcrlClamp01(0.22 + 0.42*nubHeight + 0.28*branchRidge - 0.18*nubCrevice - 0.14*pore + 0.04*(grain-0.5))

	// Vibrant tropical reef palette: magenta, sea-teal, and tangerine patches.
	patchA := tcrlPeriodicFBM(wu, wv, fPatch, fPatch, 3, p.seed+1031)
	patchB := tcrlPeriodicFBM(wu, wv, fPatch, fPatch, 3, p.seed+1051)

	magenta := [3]float64{0.86, 0.17, 0.48}
	teal := [3]float64{0.09, 0.67, 0.63}
	tangerine := [3]float64{0.95, 0.46, 0.15}
	baseCoral := [3]float64{0.84, 0.34, 0.38}

	// Compute smooth 3-way colony color blend controlled by colorVariation.
	wMag := tcrlSmoothstep(0.32, 0.68, patchA)
	wTeal := tcrlSmoothstep(0.35, 0.72, patchB) * (1.0 - 0.65*wMag)
	vibrant := tcrlMixRGB(tangerine, magenta, wMag)
	vibrant = tcrlMixRGB(vibrant, teal, wTeal)

	cellShift := (tcrlHashFloat(cellID) - 0.5) * 0.14 * p.colorVariation
	albedo := tcrlMixRGB(baseCoral, vibrant, 0.35+0.65*p.colorVariation)
	// Brighten raised nub tips and darken deep crevices.
	albedo = tcrlMixRGB(albedo, [3]float64{0.98, 0.86, 0.72}, tcrlSmoothstep(0.65, 0.98, nubHeight)*0.24)
	albedo = tcrlScaleScalarRGB(albedo, 0.86+0.20*branchRidge+cellShift-0.24*nubCrevice-0.14*pore)

	// Wet hydrated reef sheen: notably glossy when wetness is high.
	roughness := tcrlClamp01(0.66 - 0.46*p.wetness*(0.45+0.55*nubHeight) + 0.18*nubCrevice + 0.10*pore + 0.04*(grain-0.5))
	ao := tcrlClamp01(0.95 - 0.44*nubCrevice - 0.24*(1.0-branchRidge) - 0.22*pore)

	return tcrlSample{
		albedo:    tcrlClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
	}
}

// tcrlEvalBiolum synthesizes deep-ocean dark indigo coral with glowing cyan and violet
// bioluminescent ridge tips.
func tcrlEvalBiolum(p tcrlParams, u, v float64) tcrlSample {
	fWarp := tcrlScaledFreq(3, p.scale)
	fField := tcrlScaledFreq(4, p.scale)
	fCell := tcrlScaledFreq(int(math.Round(8.0*p.ridgeFreq)), p.scale)
	if fCell < 3 {
		fCell = 3
	}
	fPore := tcrlScaledFreq(38, p.scale)

	// Domain-warped abyssal coral folds combining meandering ridges with cellular polyp nodes.
	wu := u + 0.14*(tcrlPeriodicFBM(u, v, fWarp, fWarp, 3, p.seed+1103)-0.5)
	wv := v + 0.14*(tcrlPeriodicFBM(u, v, fWarp, fWarp, 3, p.seed+1123)-0.5)

	phi := tcrlPeriodicFBM(wu, wv, fField, fField, 3, p.seed+1151)
	ridgeWave := 0.5 + 0.5*math.Sin(2.0*math.Pi*(3.2*p.ridgeFreq)*phi)
	ridge := math.Pow(tcrlSmoothstep(0.10, 0.92, ridgeWave), 0.78)

	dNode, _, edgeNode, _ := tcrlPeriodicVoronoi(wu, wv, fCell, fCell, 0.74, p.seed+1171)
	nodeRim := 1.0 - tcrlSmoothstep(0.0, 0.22, edgeNode)
	nodeCup := 1.0 - tcrlSmoothstep(0.04, 0.34, dNode)

	dPore, _, _, _ := tcrlPeriodicVoronoi(u, v, fPore, fPore, 0.88, p.seed+1193)
	pore := (1.0 - tcrlSmoothstep(0.0, 0.24, dPore)) * p.poreDepth
	grain := tcrlPeriodicFBM(u, v, fPore*2, fPore*2, 2, p.seed+1213)

	combinedRidge := tcrlClamp01(0.68*ridge + 0.32*nodeRim)
	height := tcrlClamp01(0.14 + 0.74*combinedRidge - 0.22*nodeCup*p.poreDepth - 0.14*pore + 0.04*(grain-0.5))

	// Deep indigo abyssal body with bioluminescent cyan & electric violet ridge tips.
	abyssDark := [3]float64{0.05, 0.07, 0.16}
	deepIndigo := [3]float64{0.12, 0.16, 0.34}
	glowCyan := [3]float64{0.10, 0.95, 0.96}
	glowViolet := [3]float64{0.64, 0.28, 0.98}

	glowShift := tcrlPeriodicFBM(u, v, tcrlScaledFreq(3, p.scale), tcrlScaledFreq(3, p.scale), 2, p.seed+1237)
	glowCol := tcrlMixRGB(glowCyan, glowViolet, tcrlClamp01(0.15+0.75*glowShift)*p.colorVariation)

	tipGlow := tcrlSmoothstep(0.60, 0.95, combinedRidge)
	midGlow := tcrlSmoothstep(0.35, 0.75, combinedRidge) * 0.28

	bodyCol := tcrlMixRGB(abyssDark, deepIndigo, tcrlSmoothstep(0.12, 0.70, combinedRidge))
	albedo := tcrlMixRGB(bodyCol, glowCol, tcrlClamp01(midGlow+tipGlow*0.92))
	// Keep dark pores and recessed valleys deeply shadowed.
	albedo = tcrlScaleScalarRGB(albedo, 0.92+0.12*grain-0.20*pore)

	// Smooth gelatinous wet glow tips, rougher dark chitinous valleys.
	roughness := tcrlClamp01(0.74 - 0.48*p.wetness*(0.40+0.60*combinedRidge) - 0.10*tipGlow + 0.14*pore + 0.04*(grain-0.5))
	ao := tcrlClamp01(0.24 + 0.76*combinedRidge - 0.24*nodeCup*p.poreDepth - 0.22*pore)

	return tcrlSample{
		albedo:    tcrlClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
	}
}

// --- Strictly periodic seamless noise & Voronoi primitives ---

func tcrlPeriodicNoise(u, v float64, freqX, freqY int, seed int64) float64 {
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

	x0 := tcrlMod(ix, freqX)
	x1 := tcrlMod(ix+1, freqX)
	y0 := tcrlMod(iy, freqY)
	y1 := tcrlMod(iy+1, freqY)

	n00 := tcrlHashFloat(tcrlHash2D(x0, y0, seed))
	n10 := tcrlHashFloat(tcrlHash2D(x1, y0, seed))
	n01 := tcrlHashFloat(tcrlHash2D(x0, y1, seed))
	n11 := tcrlHashFloat(tcrlHash2D(x1, y1, seed))

	nx0 := n00 + (n10-n00)*ux
	nx1 := n01 + (n11-n01)*ux
	return nx0 + (nx1-nx0)*uy
}

func tcrlPeriodicFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := freqX, freqY
	for i := range octaves {
		sum += amp * tcrlPeriodicNoise(u, v, fx, fy, seed+int64(i)*97)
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

func tcrlPeriodicRidgedFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := freqX, freqY
	for i := range octaves {
		n := tcrlPeriodicNoise(u, v, fx, fy, seed+int64(i)*131)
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

func tcrlPeriodicVoronoi(u, v float64, cellsX, cellsY int, jitter float64, seed int64) (d1, d2, edgeDist float64, cellID uint64) {
	d1, d2, edgeDist, _, _, cellID = tcrlPeriodicVoronoiVec(u, v, cellsX, cellsY, jitter, seed)
	return d1, d2, edgeDist, cellID
}

func tcrlPeriodicVoronoiVec(u, v float64, cellsX, cellsY int, jitter float64, seed int64) (d1, d2, edgeDist, bestRX, bestRY float64, cellID uint64) {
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
			nx := tcrlMod(cx+dx, cellsX)
			ny := tcrlMod(cy+dy, cellsY)
			h1 := tcrlHash2D(nx, ny, seed)
			h2 := tcrlHash2D(nx, ny, seed+199)
			ox := 0.5 + (tcrlHashFloat(h1)-0.5)*jitter
			oy := 0.5 + (tcrlHashFloat(h2)-0.5)*jitter
			rx := float64(cx+dx) + ox - px
			ry := float64(cy+dy) + oy - py
			d := math.Hypot(rx, ry)
			if d < d1 {
				d2 = d1
				d1 = d
				bestRX = rx
				bestRY = ry
				cellID = h1
			} else if d < d2 {
				d2 = d
			}
		}
	}
	edgeDist = d2 - d1
	return d1, d2, edgeDist, bestRX, bestRY, cellID
}

// --- Math, hash, and color helpers ---

func tcrlHash2D(x, y int, seed int64) uint64 {
	h := uint64(seed) ^ 0x243f6a8885a308d3
	h ^= uint64(int64(x)) * 0x9e3779b97f4a7c15
	h = tcrlHashU64(h)
	h ^= uint64(int64(y)) * 0xbf58476d1ce4e5b9
	return tcrlHashU64(h)
}

func tcrlHashU64(x uint64) uint64 {
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	return x
}

func tcrlHashFloat(h uint64) float64 {
	return float64(h&0xffffff) / float64(0x1000000)
}

func tcrlMod(a, n int) int {
	m := a % n
	if m < 0 {
		m += n
	}
	return m
}

func tcrlSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := tcrlClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tcrlMixRGB(a, b [3]float64, t float64) [3]float64 {
	t = tcrlClamp01(t)
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tcrlScaleScalarRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{c[0] * s, c[1] * s, c[2] * s}
}

func tcrlClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tcrlClampRGB(c [3]float64) [3]float64 {
	return [3]float64{tcrlClamp01(c[0]), tcrlClamp01(c[1]), tcrlClamp01(c[2])}
}

func tcrlQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tcrlClamp01(v) * 255.0))
}

func tcrlRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
