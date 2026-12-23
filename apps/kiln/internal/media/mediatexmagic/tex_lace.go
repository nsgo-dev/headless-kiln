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

// TexLacePreset names a procedural seamless lace fabric style.
type TexLacePreset string

const (
	TexLaceChantilly TexLacePreset = "chantilly"
	TexLaceGothic    TexLacePreset = "gothic"
	TexLaceCrochet   TexLacePreset = "crochet"
	TexLaceFiligree  TexLacePreset = "filigree"
	TexLaceCurtain   TexLacePreset = "curtain"
)

// TexLaceMode names the primary output PBR channel rendered by texlace.
type TexLaceMode string

const (
	TexLaceAlbedo    TexLaceMode = "albedo"
	TexLaceNormal    TexLaceMode = "normal"
	TexLaceRoughness TexLaceMode = "roughness"
	TexLaceHeight    TexLaceMode = "height"
	TexLaceAO        TexLaceMode = "ao"
)

const (
	DefaultTexLaceWidth           = 512
	DefaultTexLaceHeight          = 512
	MinTexLaceDim                 = 1
	MaxTexLaceDim                 = 4096
	DefaultTexLacePreset          = TexLaceChantilly
	DefaultTexLaceMode            = TexLaceAlbedo
	DefaultTexLaceScale           = 1.0
	MinTexLaceScale               = 0.25
	MaxTexLaceScale               = 8.0
	DefaultTexLaceThreadThickness = 0.5
	MinTexLaceThreadThickness     = 0.1
	MaxTexLaceThreadThickness     = 1.0
	DefaultTexLaceMotifDensity    = 0.55
	MinTexLaceMotifDensity        = 0.0
	MaxTexLaceMotifDensity        = 1.0
	DefaultTexLaceNetDensity      = 0.55
	MinTexLaceNetDensity          = 0.0
	MaxTexLaceNetDensity          = 1.0
	DefaultTexLaceWear            = 0.15
	MinTexLaceWear                = 0.0
	MaxTexLaceWear                = 1.0
	DefaultTexLaceSeed            = int64(1)
)

// ListTexLacePresets returns all supported lace presets in canonical order.
func ListTexLacePresets() []string {
	return []string{
		string(TexLaceChantilly),
		string(TexLaceGothic),
		string(TexLaceCrochet),
		string(TexLaceFiligree),
		string(TexLaceCurtain),
	}
}

// ParseTexLacePreset validates and normalizes a lace preset name.
func ParseTexLacePreset(raw string) (TexLacePreset, error) {
	p := TexLacePreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexLaceChantilly, TexLaceGothic, TexLaceCrochet, TexLaceFiligree, TexLaceCurtain:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex lace preset %q (want %s)", raw, strings.Join(ListTexLacePresets(), ", "))
	}
}

// ListTexLaceModes returns all supported lace PBR output modes in canonical order.
func ListTexLaceModes() []string {
	return []string{
		string(TexLaceAlbedo),
		string(TexLaceNormal),
		string(TexLaceRoughness),
		string(TexLaceHeight),
		string(TexLaceAO),
	}
}

// ParseTexLaceMode validates and normalizes a lace output mode.
func ParseTexLaceMode(raw string) (TexLaceMode, error) {
	m := TexLaceMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexLaceAlbedo, TexLaceNormal, TexLaceRoughness, TexLaceHeight, TexLaceAO:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex lace mode %q (want %s)", raw, strings.Join(ListTexLaceModes(), ", "))
	}
}

// TexLaceOptions configures seamless procedural lace PBR texture synthesis.
type TexLaceOptions struct {
	Width           int
	Height          int
	Preset          TexLacePreset
	Mode            TexLaceMode
	Scale           float64
	ThreadThickness float64
	MotifDensity    float64
	NetDensity      float64
	Wear            float64
	Seed            int64
	OutNormal       string
	OutRoughness    string
	OutHeight       string
	OutAO           string
}

// DefaultTexLaceOptions returns TexLaceOptions populated with defaults.
func DefaultTexLaceOptions() TexLaceOptions {
	return TexLaceOptions{
		Width:           DefaultTexLaceWidth,
		Height:          DefaultTexLaceHeight,
		Preset:          DefaultTexLacePreset,
		Mode:            DefaultTexLaceMode,
		Scale:           DefaultTexLaceScale,
		ThreadThickness: DefaultTexLaceThreadThickness,
		MotifDensity:    DefaultTexLaceMotifDensity,
		NetDensity:      DefaultTexLaceNetDensity,
		Wear:            DefaultTexLaceWear,
		Seed:            DefaultTexLaceSeed,
	}
}

// TexLaceReport summarizes a generated lace texture or PBR map set.
type TexLaceReport struct {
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
	ThreadThickness float64 `json:"threadThickness"`
	MotifDensity    float64 `json:"motifDensity"`
	NetDensity      float64 `json:"netDensity"`
	Wear            float64 `json:"wear"`
	Seed            int64   `json:"seed"`
	ThreadCoverage  float64 `json:"threadCoverage"`
	MeanAlpha       float64 `json:"meanAlpha"`
	MeanHeight      float64 `json:"meanHeight"`
	MeanRoughness   float64 `json:"meanRoughness"`
	MeanAO          float64 `json:"meanAO"`
	MeanLuminance   float64 `json:"meanLuminance"`
	ContrastStdDev  float64 `json:"contrastStdDev"`
}

// TexLaceOutputs holds the primary image and any optional companion PBR maps.
type TexLaceOutputs struct {
	Primary   *image.NRGBA
	Albedo    *image.NRGBA
	Normal    *image.NRGBA
	Roughness *image.NRGBA
	Height    *image.NRGBA
	AO        *image.NRGBA
}

type tlceParams struct {
	width           int
	height          int
	preset          TexLacePreset
	mode            TexLaceMode
	scale           float64
	threadThickness float64
	motifDensity    float64
	netDensity      float64
	wear            float64
	seed            int64

	// Strictly integer lattice repeat counts derived from scale and density to guarantee seamless wrap.
	motifX int
	motifY int
	netX   int
	netY   int
}

type tlceSample struct {
	albedo    [3]float64
	alpha     float64
	height    float64
	roughness float64
	aoHint    float64
	coverage  float64
}

// GenerateTexLace synthesizes a single seamless lace PBR texture for opts.Mode.
func GenerateTexLace(opts TexLaceOptions) (*image.NRGBA, TexLaceReport, error) {
	out, report, err := tlceGenerate(opts, false, false, false, false)
	if err != nil {
		return nil, TexLaceReport{}, err
	}
	return out.Primary, report, nil
}

// GenerateTexLaceSet synthesizes the primary mode image plus any requested companion PBR maps.
func GenerateTexLaceSet(opts TexLaceOptions, wantNormal, wantRoughness, wantHeight, wantAO bool) (TexLaceOutputs, TexLaceReport, error) {
	return tlceGenerate(opts, wantNormal, wantRoughness, wantHeight, wantAO)
}

// GenerateTexLaceFile synthesizes the lace texture and any companion maps configured on opts and writes them as PNGs.
func GenerateTexLaceFile(outPath string, opts TexLaceOptions) (TexLaceReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexLaceReport{}, fmt.Errorf("media: output path is required")
	}
	wantNormal := strings.TrimSpace(opts.OutNormal) != ""
	wantRoughness := strings.TrimSpace(opts.OutRoughness) != ""
	wantHeight := strings.TrimSpace(opts.OutHeight) != ""
	wantAO := strings.TrimSpace(opts.OutAO) != ""

	outputs, report, err := tlceGenerate(opts, wantNormal, wantRoughness, wantHeight, wantAO)
	if err != nil {
		return TexLaceReport{}, err
	}
	if err := tlceWritePNGPath(outPath, outputs.Primary); err != nil {
		return TexLaceReport{}, err
	}
	report.Output = outPath

	if wantNormal {
		if err := tlceWritePNGPath(opts.OutNormal, outputs.Normal); err != nil {
			return TexLaceReport{}, err
		}
		report.NormalOutput = opts.OutNormal
	}
	if wantRoughness {
		if err := tlceWritePNGPath(opts.OutRoughness, outputs.Roughness); err != nil {
			return TexLaceReport{}, err
		}
		report.RoughnessOutput = opts.OutRoughness
	}
	if wantHeight {
		if err := tlceWritePNGPath(opts.OutHeight, outputs.Height); err != nil {
			return TexLaceReport{}, err
		}
		report.HeightOutput = opts.OutHeight
	}
	if wantAO {
		if err := tlceWritePNGPath(opts.OutAO, outputs.AO); err != nil {
			return TexLaceReport{}, err
		}
		report.AOOutput = opts.OutAO
	}
	return report, nil
}

func tlceWritePNGPath(path string, img image.Image) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(path, img)
}

func tlceResolveParams(opts TexLaceOptions) (tlceParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexLaceWidth
	}
	if w < MinTexLaceDim || w > MaxTexLaceDim {
		return tlceParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexLaceDim, MaxTexLaceDim, w)
	}
	h := opts.Height
	if h == 0 {
		h = DefaultTexLaceHeight
	}
	if h < MinTexLaceDim || h > MaxTexLaceDim {
		return tlceParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexLaceDim, MaxTexLaceDim, h)
	}

	preset := opts.Preset
	if preset == "" {
		preset = DefaultTexLacePreset
	}
	preset, err := ParseTexLacePreset(string(preset))
	if err != nil {
		return tlceParams{}, err
	}

	mode := opts.Mode
	if mode == "" {
		mode = DefaultTexLaceMode
	}
	mode, err = ParseTexLaceMode(string(mode))
	if err != nil {
		return tlceParams{}, err
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexLaceScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < MinTexLaceScale || scale > MaxTexLaceScale {
		return tlceParams{}, fmt.Errorf("media: scale must be between %g and %g, got %v", MinTexLaceScale, MaxTexLaceScale, scale)
	}

	thickness := opts.ThreadThickness
	if thickness == 0 {
		thickness = DefaultTexLaceThreadThickness
	}
	if math.IsNaN(thickness) || math.IsInf(thickness, 0) || thickness < MinTexLaceThreadThickness || thickness > MaxTexLaceThreadThickness {
		return tlceParams{}, fmt.Errorf("media: threadThickness must be between %g and %g, got %v", MinTexLaceThreadThickness, MaxTexLaceThreadThickness, thickness)
	}

	motifDensity := opts.MotifDensity
	if math.IsNaN(motifDensity) || math.IsInf(motifDensity, 0) || motifDensity < MinTexLaceMotifDensity || motifDensity > MaxTexLaceMotifDensity {
		return tlceParams{}, fmt.Errorf("media: motifDensity must be between %g and %g, got %v", MinTexLaceMotifDensity, MaxTexLaceMotifDensity, motifDensity)
	}

	netDensity := opts.NetDensity
	if math.IsNaN(netDensity) || math.IsInf(netDensity, 0) || netDensity < MinTexLaceNetDensity || netDensity > MaxTexLaceNetDensity {
		return tlceParams{}, fmt.Errorf("media: netDensity must be between %g and %g, got %v", MinTexLaceNetDensity, MaxTexLaceNetDensity, netDensity)
	}

	wear := opts.Wear
	if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < MinTexLaceWear || wear > MaxTexLaceWear {
		return tlceParams{}, fmt.Errorf("media: wear must be between %g and %g, got %v", MinTexLaceWear, MaxTexLaceWear, wear)
	}

	// Derive integer periodic cell counts per preset.
	var baseMotifX, baseMotifY, baseNetX, baseNetY float64
	switch preset {
	case TexLaceChantilly:
		baseMotifX = 2.0
		baseMotifY = 2.0
		baseNetX = 12.0 + 16.0*netDensity
		baseNetY = 12.0 + 16.0*netDensity
	case TexLaceGothic:
		baseMotifX = 2.0
		baseMotifY = 2.0
		baseNetX = 10.0 + 14.0*netDensity
		baseNetY = 10.0 + 14.0*netDensity
	case TexLaceCrochet:
		baseMotifX = 3.0
		baseMotifY = 3.0
		baseNetX = 6.0 + 8.0*netDensity
		baseNetY = 6.0 + 8.0*netDensity
	case TexLaceFiligree:
		baseMotifX = 2.0
		baseMotifY = 2.0
		baseNetX = 14.0 + 14.0*netDensity
		baseNetY = 14.0 + 14.0*netDensity
	case TexLaceCurtain:
		baseMotifX = 3.0
		baseMotifY = 3.0
		baseNetX = 16.0 + 20.0*netDensity
		baseNetY = 16.0 + 20.0*netDensity
	}

	motifX := max(1, int(math.Round(baseMotifX*scale)))
	motifY := max(2, 2*int(math.Round(baseMotifY*scale*0.5))) // even for staggered brick wrap
	netX := max(2, int(math.Round(baseNetX*scale)))
	netY := max(2, 2*int(math.Round(baseNetY*scale*0.5))) // even for hexagonal tulle wrap

	return tlceParams{
		width:           w,
		height:          h,
		preset:          preset,
		mode:            mode,
		scale:           scale,
		threadThickness: thickness,
		motifDensity:    motifDensity,
		netDensity:      netDensity,
		wear:            wear,
		seed:            opts.Seed,
		motifX:          motifX,
		motifY:          motifY,
		netX:            netX,
		netY:            netY,
	}, nil
}

func tlceGenerate(opts TexLaceOptions, wantNormal, wantRoughness, wantHeight, wantAO bool) (TexLaceOutputs, TexLaceReport, error) {
	p, err := tlceResolveParams(opts)
	if err != nil {
		return TexLaceOutputs{}, TexLaceReport{}, err
	}

	nPix := p.width * p.height
	heights := make([]float64, nPix)
	roughnesses := make([]float64, nPix)
	aoHints := make([]float64, nPix)
	albedos := make([][3]float64, nPix)
	alphas := make([]float64, nPix)

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	var covSum, alphaSum, heightSum, roughSum float64
	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowIdx := y * p.width
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := tlceEvalPixel(p, u, v)
			idx := rowIdx + x
			heights[idx] = s.height
			roughnesses[idx] = s.roughness
			aoHints[idx] = s.aoHint
			albedos[idx] = s.albedo
			alphas[idx] = s.alpha

			covSum += s.coverage
			alphaSum += s.alpha
			heightSum += s.height
			roughSum += s.roughness
		}
	}

	// Pass 2: compute seamless periodic heightfield AO and tangent-space normal map.
	aoVals := make([]float64, nPix)
	aoRadius1 := max(1, min(p.width, p.height)/128)
	aoRadius2 := max(2, min(p.width, p.height)/48)
	var aoSum float64
	for y := range p.height {
		rowIdx := y * p.width
		for x := range p.width {
			idx := rowIdx + x
			h0 := heights[idx]
			occ := tlceComputePeriodicAO(heights, p.width, p.height, x, y, h0, aoRadius1, aoRadius2)
			ao := tlceClamp01(aoHints[idx] * (1.0 - 0.52*occ))
			ao = math.Max(0.14, ao)
			aoVals[idx] = ao
			aoSum += ao
		}
	}

	needAlbedo := p.mode == TexLaceAlbedo
	needNormal := wantNormal || p.mode == TexLaceNormal
	needRough := wantRoughness || p.mode == TexLaceRoughness
	needHeight := wantHeight || p.mode == TexLaceHeight
	needAO := wantAO || p.mode == TexLaceAO

	rect := image.Rect(0, 0, p.width, p.height)
	var albedoImg, normalImg, roughImg, heightImg, aoImg *image.NRGBA
	if needAlbedo {
		albedoImg = image.NewNRGBA(rect)
	}
	if needNormal {
		normalImg = image.NewNRGBA(rect)
	}
	if needRough {
		roughImg = image.NewNRGBA(rect)
	}
	if needHeight {
		heightImg = image.NewNRGBA(rect)
	}
	if needAO {
		aoImg = image.NewNRGBA(rect)
	}

	// Scale normal gradient strength proportionally so relief crispness is consistent across resolutions.
	normalStrength := 3.4 * (float64(min(p.width, p.height)) / 256.0)
	if normalStrength < 1.6 {
		normalStrength = 1.6
	}
	if normalStrength > 6.5 {
		normalStrength = 6.5
	}

	for y := range p.height {
		rowIdx := y * p.width
		for x := range p.width {
			idx := rowIdx + x
			o := y*p.width*4 + x*4

			if albedoImg != nil {
				// Modulate albedo gently with AO so crevices between threads read clearly.
				aoShade := 0.72 + 0.28*aoVals[idx]
				col := albedos[idx]
				albedoImg.Pix[o+0] = tlceQuantizeU8(col[0] * aoShade)
				albedoImg.Pix[o+1] = tlceQuantizeU8(col[1] * aoShade)
				albedoImg.Pix[o+2] = tlceQuantizeU8(col[2] * aoShade)
				albedoImg.Pix[o+3] = tlceQuantizeU8(alphas[idx])
			}
			if normalImg != nil {
				nx, ny, nz := tlceComputePeriodicNormal(heights, p.width, p.height, x, y, normalStrength)
				normalImg.Pix[o+0] = tlceQuantizeU8(nx*0.5 + 0.5)
				normalImg.Pix[o+1] = tlceQuantizeU8(ny*0.5 + 0.5)
				normalImg.Pix[o+2] = tlceQuantizeU8(nz*0.5 + 0.5)
				normalImg.Pix[o+3] = 255
			}
			if roughImg != nil {
				rv := tlceQuantizeU8(roughnesses[idx])
				roughImg.Pix[o+0] = rv
				roughImg.Pix[o+1] = rv
				roughImg.Pix[o+2] = rv
				roughImg.Pix[o+3] = 255
			}
			if heightImg != nil {
				hv := tlceQuantizeU8(heights[idx])
				heightImg.Pix[o+0] = hv
				heightImg.Pix[o+1] = hv
				heightImg.Pix[o+2] = hv
				heightImg.Pix[o+3] = 255
			}
			if aoImg != nil {
				av := tlceQuantizeU8(aoVals[idx])
				aoImg.Pix[o+0] = av
				aoImg.Pix[o+1] = av
				aoImg.Pix[o+2] = av
				aoImg.Pix[o+3] = 255
			}
		}
	}

	var primary *image.NRGBA
	switch p.mode {
	case TexLaceNormal:
		primary = normalImg
	case TexLaceRoughness:
		primary = roughImg
	case TexLaceHeight:
		primary = heightImg
	case TexLaceAO:
		primary = aoImg
	default:
		primary = albedoImg
	}

	var lumaSum, lumaSqSum float64
	for i := 0; i < len(primary.Pix); i += 4 {
		luma := (0.2126*float64(primary.Pix[i+0]) + 0.7152*float64(primary.Pix[i+1]) + 0.0722*float64(primary.Pix[i+2])) / 255.0
		lumaSum += luma
		lumaSqSum += luma * luma
	}

	n := float64(nPix)
	meanLuma := lumaSum / n
	variance := math.Max(0, lumaSqSum/n-meanLuma*meanLuma)

	report := TexLaceReport{
		Width:           p.width,
		Height:          p.height,
		Preset:          string(p.preset),
		Mode:            string(p.mode),
		Scale:           tlceRound6(p.scale),
		ThreadThickness: tlceRound6(p.threadThickness),
		MotifDensity:    tlceRound6(p.motifDensity),
		NetDensity:      tlceRound6(p.netDensity),
		Wear:            tlceRound6(p.wear),
		Seed:            p.seed,
		ThreadCoverage:  tlceRound6(covSum / n),
		MeanAlpha:       tlceRound6(alphaSum / n),
		MeanHeight:      tlceRound6(heightSum / n),
		MeanRoughness:   tlceRound6(roughSum / n),
		MeanAO:          tlceRound6(aoSum / n),
		MeanLuminance:   tlceRound6(meanLuma),
		ContrastStdDev:  tlceRound6(math.Sqrt(variance)),
	}

	return TexLaceOutputs{
		Primary:   primary,
		Albedo:    albedoImg,
		Normal:    normalImg,
		Roughness: roughImg,
		Height:    heightImg,
		AO:        aoImg,
	}, report, nil
}

func tlceEvalPixel(p tlceParams, u, v float64) tlceSample {
	switch p.preset {
	case TexLaceGothic:
		return tlceEvalGothic(p, u, v)
	case TexLaceCrochet:
		return tlceEvalCrochet(p, u, v)
	case TexLaceFiligree:
		return tlceEvalFiligree(p, u, v)
	case TexLaceCurtain:
		return tlceEvalCurtain(p, u, v)
	default:
		return tlceEvalChantilly(p, u, v)
	}
}

// tlceEvalChantilly synthesizes delicate ivory-white Victorian floral medallion lace
// with radial rosette petals linked by fine hexagonal tulle net threads.
func tlceEvalChantilly(p tlceParams, u, v float64) tlceSample {
	// Subtle organic cloth tension wobble (strictly periodic).
	wobAmp := 0.004 + 0.010*p.wear
	wu := u + wobAmp*(tlcePeriodicFBM(u, v, 4, 4, 2, p.seed+101)-0.5)
	wv := v + wobAmp*(tlcePeriodicFBM(u, v, 4, 4, 2, p.seed+137)-0.5)

	// 1. Fine hexagonal bobbinet tulle net.
	netHalf := 0.065 + 0.085*p.threadThickness
	netCov, netH, _ := tlceHexNet(wu, wv, p.netX, p.netY, netHalf)
	// Wear occasionally frays/snags small gaps in the fine tulle net.
	wearNoise := tlcePeriodicFBM(u, v, 6, 6, 3, p.seed+191)
	if p.wear > 0 {
		snag := tlceSmoothstep(0.74-0.28*p.wear, 0.88-0.20*p.wear, wearNoise)
		netCov *= 1.0 - 0.80*p.wear*snag
	}
	netCov *= 0.25 + 0.75*tlceSmoothstep(0.0, 0.25, p.netDensity+0.12)

	// 2. Staggered Victorian floral rosette medallions + connecting leafy sprigs.
	cx, cy, cellID := tlceStaggeredCell(wu, wv, p.motifX, p.motifY)
	r := math.Hypot(cx, cy)
	ang := math.Atan2(cy, cx)
	cellRot := tlceHashFloat(cellID) * math.Pi * 0.25
	a := ang + cellRot

	motifScale := 0.24 + 0.20*p.motifDensity
	petalCount := 8.0
	petalWave := math.Abs(math.Cos(a * petalCount * 0.5))
	outerR := motifScale * (0.64 + 0.36*math.Pow(petalWave, 0.75))
	innerEyeR := motifScale * 0.20

	// Delicate satin-stitch floral fill inside petals (excluding center eyelet).
	petalFill := (1.0 - tlceSmoothstep(outerR-0.025, outerR+0.015, r)) * tlceSmoothstep(innerEyeR-0.015, innerEyeR+0.02, r)
	// Radial silk stitch rib texture inside petals.
	stitchWave := 0.5 + 0.5*math.Sin(a*petalCount*5.0+r*36.0)
	petalFill *= 0.72 + 0.28*stitchWave

	// Raised cordonnet outline thread tracing petal scallops, center eyelet, and petal veins.
	cordW := 0.018 + 0.026*p.threadThickness
	outerCord := tlceThreadProfile(math.Abs(r-outerR), cordW)
	eyeCord := tlceThreadProfile(math.Abs(r-innerEyeR), cordW*0.9)
	// Radial petal divider veins.
	veinAng := math.Abs(math.Sin(a * petalCount * 0.5))
	veinDist := r * veinAng
	veinMask := tlceThreadProfile(veinDist, cordW*0.55) * (1.0 - tlceSmoothstep(outerR*0.86, outerR, r)) * tlceSmoothstep(innerEyeR, innerEyeR+0.04, r)

	// Connecting vine scrolls between neighboring medallions.
	vineR := motifScale * 1.18
	vineWave := math.Sin(a*4.0) * 0.055
	vineCord := tlceThreadProfile(math.Abs(r-(vineR+vineWave)), cordW*0.75) * (0.55 + 0.45*math.Cos(a*4.0))
	// Point d'esprit tiny embroidered dots around the medallion.
	dotAng := math.Mod(a+math.Pi, math.Pi/4.0) - math.Pi/8.0
	dotDist := math.Hypot(r-motifScale*1.04, r*dotAng)
	dotMask := tlceThreadProfile(dotDist, cordW*0.95) * p.motifDensity

	cordonnet := math.Max(math.Max(outerCord, eyeCord), math.Max(veinMask*0.85, math.Max(vineCord*0.8, dotMask)))
	motifMask := tlceClamp01(math.Max(petalFill*0.85, cordonnet)) * tlceSmoothstep(0.0, 0.12, p.motifDensity+0.06)

	// Fine silk fiber micro-grain.
	fiber := tlcePeriodicFBM(u, v, 32, 32, 3, p.seed+223)

	// Combine layers: open cutout -> tulle net -> satin petal fill -> raised cordonnet.
	coverage := tlceClamp01(math.Max(netCov*0.78, motifMask))
	height := 0.03
	height = math.Max(height, netCov*(0.24+0.12*netH))
	height = math.Max(height, petalFill*(0.46+0.12*stitchWave+0.04*fiber))
	height = math.Max(height, cordonnet*(0.76+0.18*tlceYarnTwist(a*8.0, r*30.0, 1.0)+0.04*fiber))
	height = tlceClamp01(height)

	// Color: antique ivory-white motifs, translucent pearl tulle, dark backing contrast in cutouts.
	voidCol := [3]float64{0.11, 0.10, 0.11}
	netCol := [3]float64{0.85, 0.82, 0.77}
	fillCol := [3]float64{0.93, 0.90, 0.85}
	cordCol := [3]float64{0.97, 0.95, 0.90}

	albedo := tlceMixRGB(voidCol, netCol, netCov)
	albedo = tlceMixRGB(albedo, fillCol, petalFill*0.92)
	albedo = tlceMixRGB(albedo, cordCol, cordonnet)
	albedo = tlceScaleScalarRGB(albedo, 0.94+0.10*fiber)

	// Subtle antique tea-staining patina with wear.
	if p.wear > 0 {
		stain := tlcePeriodicFBM(u, v, 3, 3, 3, p.seed+257)
		teaCol := [3]float64{0.82, 0.74, 0.60}
		albedo = tlceMixRGB(albedo, teaCol, p.wear*0.35*stain*coverage)
	}

	// Cutout alpha: sheer void (~0.06), fine net (~0.62), satin fill (~0.88), cordonnet (~0.99).
	alpha := tlceClamp01(0.06 + 0.58*netCov + 0.84*petalFill + 0.95*cordonnet)

	// Roughness: silk cordonnet is slightly lustrous (~0.56), petal fill ~0.68, net ~0.76, void ~0.92.
	roughness := 0.92
	roughness = tlceMix(roughness, 0.76, netCov)
	roughness = tlceMix(roughness, 0.66, petalFill)
	roughness = tlceMix(roughness, 0.55, cordonnet)
	roughness = tlceClamp01(roughness + 0.08*p.wear*wearNoise + 0.04*(fiber-0.5))

	// Local crevice AO along cordonnet borders.
	aoHint := tlceClamp01(1.0 - 0.22*(1.0-cordonnet)*petalFill - 0.14*(1.0-coverage))

	return tlceSample{
		albedo:    tlceClampRGB(albedo),
		alpha:     alpha,
		height:    height,
		roughness: roughness,
		aoHint:    aoHint,
		coverage:  coverage,
	}
}

// tlceEvalGothic synthesizes dramatic jet-black Victorian mourning lace
// with arched cobweb filigree motifs and scalloped diamond mesh.
func tlceEvalGothic(p tlceParams, u, v float64) tlceSample {
	wobAmp := 0.003 + 0.009*p.wear
	wu := u + wobAmp*(tlcePeriodicFBM(u, v, 4, 4, 2, p.seed+307)-0.5)
	wv := v + wobAmp*(tlcePeriodicFBM(u, v, 4, 4, 2, p.seed+331)-0.5)

	// 1. Scalloped diamond mourning veil mesh.
	netHalf := 0.055 + 0.075*p.threadThickness
	netCov, netH, _ := tlceDiamondNet(wu, wv, p.netX, p.netY, netHalf, 0.08)
	wearNoise := tlcePeriodicFBM(u, v, 6, 6, 3, p.seed+359)
	if p.wear > 0 {
		fray := tlceSmoothstep(0.70-0.25*p.wear, 0.86-0.18*p.wear, wearNoise)
		netCov *= 1.0 - 0.75*p.wear*fray
	}
	netCov *= 0.25 + 0.75*tlceSmoothstep(0.0, 0.25, p.netDensity+0.12)

	// 2. Arched cobweb filigree medallions.
	cx, cy, _ := tlceStaggeredCell(wu, wv, p.motifX, p.motifY)
	r := math.Hypot(cx, cy)
	ang := math.Atan2(cy, cx)

	motifScale := 0.28 + 0.20*p.motifDensity
	spokes := 8.0
	spokeW := 0.014 + 0.022*p.threadThickness

	// Radial cobweb spokes.
	spokeAng := math.Abs(math.Sin(ang * spokes * 0.5))
	spokeDist := r * spokeAng
	spokeMask := tlceThreadProfile(spokeDist, spokeW*0.75) * (1.0 - tlceSmoothstep(motifScale*0.95, motifScale*1.08, r))

	// Concentric drooping catenary web arcs.
	catenary := 1.0 - 0.14*math.Cos(ang*spokes)
	var webRings float64
	for _, frac := range []float64{0.26, 0.50, 0.74, 0.96} {
		rr := motifScale * frac * catenary
		ring := tlceThreadProfile(math.Abs(r-rr), spokeW*(0.75+0.35*frac))
		if ring > webRings {
			webRings = ring
		}
	}

	// Pointed Gothic ogee arch frame around each medallion cell.
	archDist := math.Abs(math.Abs(cx)*1.12 + math.Pow(math.Abs(cy), 0.85)*0.92 - motifScale*1.16)
	archCord := tlceThreadProfile(archDist, spokeW*1.15)
	// Teardrop picot accent at arch apexes.
	apexDist := math.Hypot(cx, math.Abs(cy)-motifScale*1.05)
	apexDot := tlceThreadProfile(apexDist, spokeW*1.25)

	// Solid black embroidered center rosette.
	centerFill := 1.0 - tlceSmoothstep(motifScale*0.16, motifScale*0.23, r)

	cordonnet := math.Max(math.Max(spokeMask, webRings), math.Max(archCord, apexDot))
	motifMask := tlceClamp01(math.Max(centerFill*0.92, cordonnet)) * tlceSmoothstep(0.0, 0.12, p.motifDensity+0.06)

	fiber := tlcePeriodicFBM(u, v, 36, 36, 3, p.seed+389)

	coverage := tlceClamp01(math.Max(netCov*0.72, motifMask))
	height := 0.02
	height = math.Max(height, netCov*(0.22+0.12*netH))
	height = math.Max(height, centerFill*(0.56+0.06*fiber))
	height = math.Max(height, cordonnet*(0.74+0.20*tlceYarnTwist(ang*6.0+r*24.0, r*20.0, 1.0)+0.04*fiber))
	height = tlceClamp01(height)

	// Jet-black mourning silk palette with subtle graphite-plum sheen on raised cordonnet.
	voidCol := [3]float64{0.03, 0.03, 0.04}
	netCol := [3]float64{0.08, 0.08, 0.10}
	fillCol := [3]float64{0.10, 0.09, 0.12}
	cordCol := [3]float64{0.19, 0.18, 0.22}

	albedo := tlceMixRGB(voidCol, netCol, netCov)
	albedo = tlceMixRGB(albedo, fillCol, centerFill)
	albedo = tlceMixRGB(albedo, cordCol, cordonnet)
	albedo = tlceScaleScalarRGB(albedo, 0.90+0.18*fiber)

	if p.wear > 0 {
		dustCol := [3]float64{0.28, 0.27, 0.30}
		albedo = tlceMixRGB(albedo, dustCol, p.wear*0.28*wearNoise*cordonnet)
	}

	alpha := tlceClamp01(0.05 + 0.56*netCov + 0.90*centerFill + 0.96*cordonnet)

	// Matte silk crepe backing (~0.78), satin black cordonnet (~0.56), void (~0.94).
	roughness := 0.94
	roughness = tlceMix(roughness, 0.78, netCov)
	roughness = tlceMix(roughness, 0.70, centerFill)
	roughness = tlceMix(roughness, 0.56, cordonnet)
	roughness = tlceClamp01(roughness + 0.08*p.wear*wearNoise + 0.04*(fiber-0.5))

	aoHint := tlceClamp01(1.0 - 0.20*(1.0-cordonnet)*netCov - 0.15*(1.0-coverage))

	return tlceSample{
		albedo:    tlceClampRGB(albedo),
		alpha:     alpha,
		height:    height,
		roughness: roughness,
		aoHint:    aoHint,
		coverage:  coverage,
	}
}

// tlceEvalCrochet synthesizes chunky handmade off-white cotton granny-wheel crochet lattice
// with twisted yarn relief and wide open chain-stitch voids.
func tlceEvalCrochet(p tlceParams, u, v float64) tlceSample {
	// Handmade yarn tension irregularity (periodic).
	wobAmp := 0.008 + 0.014*p.wear
	wu := u + wobAmp*(tlcePeriodicFBM(u, v, 5, 5, 2, p.seed+409)-0.5)
	wv := v + wobAmp*(tlcePeriodicFBM(u, v, 5, 5, 2, p.seed+433)-0.5)

	// Orthogonal repeating granny-wheel cells.
	fx := wu * float64(p.motifX)
	fy := wv * float64(p.motifY)
	cx := fx - math.Floor(fx) - 0.5
	cy := fy - math.Floor(fy) - 0.5

	r := math.Hypot(cx, cy)
	ang := math.Atan2(cy, cx)

	// Thick cotton yarn radius.
	yarnW := 0.036 + 0.042*p.threadThickness
	wheelR := 0.27 + 0.11*p.motifDensity
	innerR := wheelR * 0.34

	// 1. Magic-circle center ring and chunky scalloped outer wheel rim.
	innerRing := tlceThreadProfile(math.Abs(r-innerR), yarnW*0.92)
	picotWave := 0.028 * math.Cos(ang*12.0)
	outerRing := tlceThreadProfile(math.Abs(r-(wheelR+picotWave)), yarnW*1.05)

	// 2. 12 double-crochet radial spokes connecting inner ring to outer rim.
	spokes := 12.0
	spokeDist := r * math.Abs(math.Sin(ang*spokes*0.5))
	spokeMask := tlceThreadProfile(spokeDist, yarnW*0.72) *
		tlceSmoothstep(innerR-yarnW*0.4, innerR+yarnW*0.3, r) *
		(1.0 - tlceSmoothstep(wheelR-yarnW*0.2, wheelR+yarnW*0.5, r))

	// 3. Chain-stitch bridges linking neighboring granny wheels horizontally, vertically, and diagonally.
	hBridge := tlceThreadProfile(math.Abs(cy)+0.012*math.Sin(cx*24.0), yarnW*0.78) * tlceSmoothstep(wheelR-0.02, wheelR+0.04, math.Abs(cx))
	vBridge := tlceThreadProfile(math.Abs(cx)+0.012*math.Sin(cy*24.0), yarnW*0.78) * tlceSmoothstep(wheelR-0.02, wheelR+0.04, math.Abs(cy))

	// Secondary corner lattice ring where 4 wheels meet (controlled by netDensity).
	cornerX := math.Abs(cx) - 0.5
	cornerY := math.Abs(cy) - 0.5
	cornerR := math.Hypot(cornerX, cornerY)
	cornerAng := math.Atan2(cornerY, cornerX)
	cornerRingR := 0.14 + 0.08*p.netDensity
	cornerRing := tlceThreadProfile(math.Abs(cornerR-cornerRingR), yarnW*0.75) * tlceSmoothstep(0.0, 0.2, p.netDensity+0.15)
	diagDist := math.Abs(math.Abs(cx) - math.Abs(cy))
	diagBridge := tlceThreadProfile(diagDist, yarnW*0.65) * tlceSmoothstep(wheelR-0.01, wheelR+0.05, r) * (0.35 + 0.65*p.netDensity)

	// Combine crochet yarn elements and compute twisted 3-ply yarn relief.
	yarnMask := math.Max(math.Max(innerRing, outerRing), spokeMask)
	bridgeMask := math.Max(math.Max(hBridge, vBridge), math.Max(cornerRing, diagBridge))
	totalYarn := tlceClamp01(math.Max(yarnMask, bridgeMask))

	// Twisted cotton ply relief along rings & spokes.
	twistRing := tlceYarnTwist(ang*18.0, (r-wheelR)*48.0, 1.0)
	twistSpoke := tlceYarnTwist(r*42.0, spokeDist*60.0, 1.0)
	twistCorner := tlceYarnTwist(cornerAng*10.0, (cornerR-cornerRingR)*48.0, 1.0)
	twist := 0.5*twistRing + 0.35*twistSpoke + 0.15*twistCorner

	fuzz := tlcePeriodicFBM(u, v, 40, 40, 3, p.seed+461)
	wearNoise := tlcePeriodicFBM(u, v, 6, 6, 3, p.seed+487)

	// Cylindrical yarn height with prominent ply ridges.
	yarnProfile := math.Sqrt(tlceClamp01(totalYarn * (2.0 - totalYarn)))
	height := 0.02
	if totalYarn > 0.01 {
		height = math.Max(height, 0.18+0.64*yarnProfile+0.15*twist*totalYarn+0.03*(fuzz-0.5))
	}
	height = tlceClamp01(height)

	// Warm unbleached rustic off-white cotton with taupe-flax shadow in ply grooves.
	voidCol := [3]float64{0.10, 0.09, 0.08}
	shadowCotton := [3]float64{0.76, 0.71, 0.62}
	brightCotton := [3]float64{0.93, 0.89, 0.81}
	yarnCol := tlceMixRGB(shadowCotton, brightCotton, tlceClamp01(0.35+0.45*yarnProfile+0.22*twist))
	yarnCol = tlceScaleScalarRGB(yarnCol, 0.93+0.12*fuzz)

	if p.wear > 0 {
		agedCol := [3]float64{0.78, 0.70, 0.56}
		yarnCol = tlceMixRGB(yarnCol, agedCol, p.wear*0.32*wearNoise)
	}

	albedo := tlceMixRGB(voidCol, yarnCol, totalYarn)
	// True open crochet holes have very low alpha; chunky cotton yarn is opaque.
	alpha := tlceClamp01(0.03 + 0.97*tlceSmoothstep(0.08, 0.42, totalYarn))

	// Fuzzy matte cotton yarn: high roughness ~0.79..0.95.
	roughness := tlceClamp01(tlceMix(0.95, 0.80+0.10*(1.0-twist)+0.06*p.wear*wearNoise+0.04*(fuzz-0.5), totalYarn))

	// Deep ply-groove AO.
	aoHint := tlceClamp01(1.0 - 0.24*(1.0-twist)*totalYarn - 0.12*(1.0-totalYarn))

	return tlceSample{
		albedo:    tlceClampRGB(albedo),
		alpha:     alpha,
		height:    height,
		roughness: roughness,
		aoHint:    aoHint,
		coverage:  totalYarn,
	}
}

// tlceEvalFiligree synthesizes opulent metallic-gold embroidered court lace
// with low-roughness metallic bullion thread highlights.
func tlceEvalFiligree(p tlceParams, u, v float64) tlceSample {
	wobAmp := 0.002 + 0.006*p.wear
	wu := u + wobAmp*(tlcePeriodicFBM(u, v, 4, 4, 2, p.seed+509)-0.5)
	wv := v + wobAmp*(tlcePeriodicFBM(u, v, 4, 4, 2, p.seed+523)-0.5)

	// 1. Fine silk-organza diamond backing mesh.
	netHalf := 0.05 + 0.065*p.threadThickness
	netCov, netH, _ := tlceDiamondNet(wu, wv, p.netX, p.netY, netHalf, 0.04)
	netCov *= 0.25 + 0.75*tlceSmoothstep(0.0, 0.25, p.netDensity+0.12)

	// 2. Royal baroque bullion scrollwork inside staggered diamond cartouches.
	cx, cy, _ := tlceStaggeredCell(wu, wv, p.motifX, p.motifY)
	ax := math.Abs(cx)
	ay := math.Abs(cy)
	r := math.Hypot(cx, cy)
	ang := math.Atan2(cy, cx)

	motifScale := 0.28 + 0.18*p.motifDensity
	bullionW := 0.019 + 0.026*p.threadThickness

	// Diamond cartouche outer frame with baroque ogee pinch.
	cartoucheD := math.Abs((ax + ay) - motifScale*1.28 + 0.04*math.Cos(ang*4.0))
	cartouche := tlceThreadProfile(cartoucheD, bullionW*1.1)

	// 4-fold baroque volute / S-scrolls inside each quadrant.
	scx := ax - motifScale*0.34
	scy := ay - motifScale*0.34
	sr := math.Hypot(scx, scy)
	sang := math.Atan2(scy, scx)
	spiralTarget := motifScale * (0.14 + 0.12*(0.5+0.5*math.Sin(sang*2.0+sr*14.0)))
	scroll := tlceThreadProfile(math.Abs(sr-spiralTarget), bullionW*0.85) * (1.0 - tlceSmoothstep(motifScale*0.34, motifScale*0.44, sr))

	// Central embossed fleur / quatrefoil medallion.
	quatR := motifScale * (0.28 + 0.14*math.Cos(ang*4.0))
	quatFill := 1.0 - tlceSmoothstep(quatR-0.02, quatR+0.015, r)
	quatBorder := tlceThreadProfile(math.Abs(r-quatR), bullionW*1.15)

	// Metallic sequin/pearl studs at cardinal tips.
	studDist := math.Min(
		math.Hypot(ax-motifScale*0.72, ay),
		math.Hypot(ax, ay-motifScale*0.72),
	)
	stud := tlceThreadProfile(studDist, bullionW*1.35)

	bullion := math.Max(math.Max(cartouche, scroll), math.Max(quatBorder, stud))
	goldMask := tlceClamp01(math.Max(bullion, quatFill*0.88)) * tlceSmoothstep(0.0, 0.12, p.motifDensity+0.08)

	// Fine braided metallic bullion twist.
	twist := tlceYarnTwist(ang*24.0+r*48.0, (ax+ay)*42.0, 1.0)
	microGrain := tlcePeriodicFBM(u, v, 40, 40, 3, p.seed+557)
	wearNoise := tlcePeriodicFBM(u, v, 5, 5, 3, p.seed+577)

	coverage := tlceClamp01(math.Max(netCov*0.70, goldMask))
	height := 0.03
	height = math.Max(height, netCov*(0.20+0.10*netH))
	height = math.Max(height, quatFill*(0.54+0.10*microGrain))
	height = math.Max(height, bullion*(0.78+0.18*twist+0.03*microGrain))
	height = tlceClamp01(height)

	// Opulent royal gold bullion palette over deep espresso-bronze sheer net.
	voidCol := [3]float64{0.08, 0.06, 0.05}
	netCol := [3]float64{0.42, 0.34, 0.22}
	deepGold := [3]float64{0.64, 0.47, 0.17}
	brightGold := [3]float64{0.96, 0.83, 0.42}
	goldCol := tlceMixRGB(deepGold, brightGold, tlceClamp01(0.32+0.42*bullion+0.26*twist))
	goldCol = tlceScaleScalarRGB(goldCol, 0.94+0.10*microGrain)

	if p.wear > 0 {
		tarnishCol := [3]float64{0.34, 0.26, 0.15}
		goldCol = tlceMixRGB(goldCol, tarnishCol, p.wear*0.42*wearNoise)
	}

	albedo := tlceMixRGB(voidCol, netCol, netCov)
	albedo = tlceMixRGB(albedo, goldCol, goldMask)

	alpha := tlceClamp01(0.07 + 0.56*netCov + 0.94*goldMask)

	// Distinctly low roughness on metallic gold bullion threads (~0.22..0.38) vs matte net (~0.76).
	goldRough := tlceClamp01(0.24 + 0.10*(1.0-twist) + 0.22*p.wear*wearNoise + 0.04*(microGrain-0.5))
	roughness := 0.92
	roughness = tlceMix(roughness, 0.76, netCov)
	roughness = tlceMix(roughness, goldRough+0.08, quatFill)
	roughness = tlceMix(roughness, goldRough, bullion)
	roughness = tlceClamp01(roughness)

	aoHint := tlceClamp01(1.0 - 0.20*(1.0-bullion)*quatFill - 0.16*(1.0-coverage))

	return tlceSample{
		albedo:    tlceClampRGB(albedo),
		alpha:     alpha,
		height:    height,
		roughness: roughness,
		aoHint:    aoHint,
		coverage:  coverage,
	}
}

// tlceEvalCurtain synthesizes sheer geometric diamond-and-scroll antique window lace drapery.
func tlceEvalCurtain(p tlceParams, u, v float64) tlceSample {
	wobAmp := 0.002 + 0.007*p.wear
	wu := u + wobAmp*(tlcePeriodicFBM(u, v, 4, 4, 2, p.seed+607)-0.5)
	wv := v + wobAmp*(tlcePeriodicFBM(u, v, 4, 4, 2, p.seed+619)-0.5)

	// 1. Airy sheer filet-lace square/diamond drapery mesh.
	netHalf := 0.055 + 0.070*p.threadThickness
	netCov, netH, _ := tlceDiamondNet(wu, wv, p.netX, p.netY, netHalf, 0.02)
	// Delicate vertical warp threads characteristic of woven window lace curtains.
	warpFreq := float64(p.netX * 2)
	warpPhase := math.Abs(tlceWrap01(wu*warpFreq) - 0.5)
	warpThread := (1.0 - tlceSmoothstep(0.04, 0.14, warpPhase)) * 0.42
	sheerNet := tlceClamp01(math.Max(netCov, warpThread*p.netDensity))

	// 2. Geometric diamond-and-scroll antique window lace motifs.
	fx := wu * float64(p.motifX)
	fy := wv * float64(p.motifY)
	cx := fx - math.Floor(fx) - 0.5
	cy := fy - math.Floor(fy) - 0.5
	ax := math.Abs(cx)
	ay := math.Abs(cy)

	motifScale := 0.34 + 0.14*p.motifDensity
	lineW := 0.017 + 0.024*p.threadThickness

	// Outer double-diamond lattice frame.
	dOuter := math.Abs((ax + ay) - motifScale)
	dInner := math.Abs((ax + ay) - motifScale*0.72)
	diamondFrame := math.Max(tlceThreadProfile(dOuter, lineW*1.1), tlceThreadProfile(dInner, lineW*0.75))

	// Delicate interior scroll-cross & quatrefoil diamond star.
	r := math.Hypot(cx, cy)
	ang := math.Atan2(cy, cx)
	starR := motifScale * 0.36 * (0.62 + 0.38*math.Cos(ang*4.0))
	starFill := (1.0 - tlceSmoothstep(starR-0.018, starR+0.014, r)) * 0.85
	starOutline := tlceThreadProfile(math.Abs(r-starR), lineW*0.9)

	// Corner scroll loops inside the diamond spandrels.
	spX := ax - 0.36
	spY := ay - 0.36
	spR := math.Hypot(spX, spY)
	spLoop := tlceThreadProfile(math.Abs(spR-0.11), lineW*0.75)

	embroidery := math.Max(math.Max(diamondFrame, starOutline), spLoop)
	motifMask := tlceClamp01(math.Max(embroidery, starFill)) * tlceSmoothstep(0.0, 0.12, p.motifDensity+0.08)

	slub := tlcePeriodicFBM(u, v, 36, 18, 3, p.seed+653)
	wearNoise := tlcePeriodicFBM(u, v, 4, 4, 3, p.seed+677)

	coverage := tlceClamp01(math.Max(sheerNet*0.65, motifMask))
	height := 0.04
	height = math.Max(height, sheerNet*(0.20+0.12*netH))
	height = math.Max(height, starFill*(0.48+0.06*slub))
	height = math.Max(height, embroidery*(0.72+0.14*tlceYarnTwist((ax+ay)*32.0, (ax-ay)*32.0, 1.0)+0.04*slub))
	height = tlceClamp01(height)

	// Crisp sunlit antique white drapery palette.
	voidCol := [3]float64{0.16, 0.17, 0.19}
	netCol := [3]float64{0.86, 0.87, 0.86}
	motifCol := [3]float64{0.97, 0.96, 0.94}

	albedo := tlceMixRGB(voidCol, netCol, sheerNet)
	albedo = tlceMixRGB(albedo, motifCol, motifMask)
	albedo = tlceScaleScalarRGB(albedo, 0.95+0.08*slub)

	if p.wear > 0 {
		sunCream := [3]float64{0.88, 0.83, 0.72}
		albedo = tlceMixRGB(albedo, sunCream, p.wear*0.30*wearNoise*coverage)
	}

	// Airy sheer curtain translucency.
	alpha := tlceClamp01(0.10 + 0.48*sheerNet + 0.86*motifMask)

	roughness := 0.88
	roughness = tlceMix(roughness, 0.74, sheerNet)
	roughness = tlceMix(roughness, 0.64, motifMask)
	roughness = tlceClamp01(roughness + 0.06*p.wear*wearNoise + 0.04*(slub-0.5))

	aoHint := tlceClamp01(1.0 - 0.16*(1.0-embroidery)*starFill - 0.10*(1.0-coverage))

	return tlceSample{
		albedo:    tlceClampRGB(albedo),
		alpha:     alpha,
		height:    height,
		roughness: roughness,
		aoHint:    aoHint,
		coverage:  coverage,
	}
}

// tlceStaggeredCell maps periodic (u, v) to local coordinates in [-0.5, 0.5]
// of the nearest brick-staggered medallion center (strictly periodic when ny is even).
func tlceStaggeredCell(u, v float64, nx, ny int) (cx, cy float64, cellID uint64) {
	fnx := float64(nx)
	fny := float64(ny)
	gu := u * fnx
	gv := v * fny

	bestD2 := 1e9
	bestX, bestY := 0.0, 0.0
	var bestID uint64

	baseRow := int(math.Floor(gv))
	for dr := -1; dr <= 1; dr++ {
		row := baseRow + dr
		wrappedRow := tlceMod(row, ny)
		stagger := 0.0
		if wrappedRow%2 != 0 {
			stagger = 0.5
		}
		baseCol := int(math.Floor(gu - stagger))
		for dc := -1; dc <= 1; dc++ {
			col := baseCol + dc
			centerU := float64(col) + stagger + 0.5
			centerV := float64(row) + 0.5
			dx := gu - centerU
			dy := gv - centerV
			d2 := dx*dx + dy*dy
			if d2 < bestD2 {
				bestD2 = d2
				bestX = dx
				bestY = dy
				bestID = tlceHash2D(tlceMod(col, nx), wrappedRow, 701)
			}
		}
	}
	return bestX, bestY, bestID
}

// tlceHexNet evaluates a strictly periodic hexagonal tulle net (bobbinet)
// using Voronoi edge distance on a staggered hex grid (ny must be even).
func tlceHexNet(u, v float64, nx, ny int, lineHalf float64) (coverage, height, edgeDist float64) {
	fnx := float64(nx)
	fny := float64(ny)
	gu := u * fnx
	gv := v * fny

	f1, f2 := 1e9, 1e9
	baseRow := int(math.Floor(gv))
	for dr := -1; dr <= 1; dr++ {
		row := baseRow + dr
		wrappedRow := tlceMod(row, ny)
		stagger := 0.0
		if wrappedRow%2 != 0 {
			stagger = 0.5
		}
		baseCol := int(math.Floor(gu - stagger))
		for dc := -1; dc <= 1; dc++ {
			col := baseCol + dc
			dx := gu - (float64(col) + stagger + 0.5)
			dy := gv - (float64(row) + 0.5)
			d := math.Hypot(dx, dy)
			if d < f1 {
				f2 = f1
				f1 = d
			} else if d < f2 {
				f2 = d
			}
		}
	}

	edgeDist = f2 - f1
	coverage = tlceThreadProfile(edgeDist, lineHalf)
	// Slight knot elevation where 3 hex walls meet (when f1 is large relative to cell center).
	knot := tlceSmoothstep(0.42, 0.62, f1) * coverage
	height = tlceClamp01(math.Sqrt(tlceClamp01(coverage*(2.0-coverage)))*0.85 + 0.25*knot)
	return coverage, height, edgeDist
}

// tlceDiamondNet evaluates a strictly periodic diamond tulle mesh with optional scalloped wave.
func tlceDiamondNet(u, v float64, nx, ny int, lineHalf, scallop float64) (coverage, height, edgeDist float64) {
	a := u*float64(nx) + v*float64(ny)
	b := u*float64(nx) - v*float64(ny)
	if scallop > 0 {
		a += scallop * math.Sin(2.0*math.Pi*b)
		b += scallop * math.Sin(2.0*math.Pi*a)
	}
	da := math.Abs(tlceWrap01(a) - 0.5)
	db := math.Abs(tlceWrap01(b) - 0.5)
	// Normalize distance from line centers (at 0.0/1.0 -> wrap distance to 0.5 is 0.5, so measure distance to integer).
	da = 0.5 - da
	db = 0.5 - db
	edgeDist = math.Min(da, db)
	ca := tlceThreadProfile(da, lineHalf)
	cb := tlceThreadProfile(db, lineHalf)
	coverage = math.Max(ca, cb)
	knot := ca * cb
	height = tlceClamp01(math.Sqrt(tlceClamp01(coverage*(2.0-coverage)))*0.82 + 0.28*knot)
	return coverage, height, edgeDist
}

func tlceThreadProfile(dist, halfWidth float64) float64 {
	if halfWidth <= 1e-6 {
		return 0
	}
	return 1.0 - tlceSmoothstep(halfWidth*0.45, halfWidth*1.25, dist)
}

func tlceYarnTwist(along, across, amp float64) float64 {
	return 0.5 + 0.5*amp*math.Sin(along+across)
}

func tlceComputePeriodicNormal(heights []float64, w, h, x, y int, strength float64) (nx, ny, nz float64) {
	xm := (x - 1 + w) % w
	xp := (x + 1) % w
	ym := (y - 1 + h) % h
	yp := (y + 1) % h

	tl := heights[ym*w+xm]
	tc := heights[ym*w+x]
	tr := heights[ym*w+xp]
	ml := heights[y*w+xm]
	mr := heights[y*w+xp]
	bl := heights[yp*w+xm]
	bc := heights[yp*w+x]
	br := heights[yp*w+xp]

	dhdx := (tr + 2.0*mr + br - tl - 2.0*ml - bl) * 0.125
	dhdy := (bl + 2.0*bc + br - tl - 2.0*tc - tr) * 0.125

	nx = -dhdx * strength
	ny = -dhdy * strength
	nz = 1.0
	invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
	return nx * invLen, ny * invLen, nz * invLen
}

func tlceComputePeriodicAO(heights []float64, w, h, x, y int, h0 float64, r1, r2 int) float64 {
	dirs := [8][2]int{
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{1, 1}, {-1, 1}, {1, -1}, {-1, -1},
	}
	var sum float64
	for _, d := range dirs {
		x1 := (x + d[0]*r1 + w*4) % w
		y1 := (y + d[1]*r1 + h*4) % h
		diff1 := heights[y1*w+x1] - h0
		if diff1 > 0 {
			sum += diff1 * 1.15
		}

		x2 := (x + d[0]*r2 + w*4) % w
		y2 := (y + d[1]*r2 + h*4) % h
		diff2 := heights[y2*w+x2] - h0
		if diff2 > 0 {
			sum += diff2 * 0.65
		}
	}
	return tlceClamp01(sum / 4.2)
}

func tlceHash2D(x, y int, seed int64) uint64 {
	h := uint64(seed) ^ 0x9e3779b97f4a7c15
	h ^= uint64(x)*0xbf58476d1ce4e5b9 + 0x9e3779b97f4a7c15
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h ^= uint64(y)*0x94d049bb133111eb + 0x517cc1b727220a95
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	return h ^ (h >> 31)
}

func tlceHashFloat(h uint64) float64 {
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tlcePeriodicNoise(u, v float64, nx, ny int, seed int64) float64 {
	if nx < 1 {
		nx = 1
	}
	if ny < 1 {
		ny = 1
	}
	gu := u * float64(nx)
	gv := v * float64(ny)
	ix := int(math.Floor(gu))
	iy := int(math.Floor(gv))
	fx := gu - float64(ix)
	fy := gv - float64(iy)

	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	x0 := tlceMod(ix, nx)
	x1 := tlceMod(ix+1, nx)
	y0 := tlceMod(iy, ny)
	y1 := tlceMod(iy+1, ny)

	v00 := tlceHashFloat(tlceHash2D(x0, y0, seed))
	v10 := tlceHashFloat(tlceHash2D(x1, y0, seed))
	v01 := tlceHashFloat(tlceHash2D(x0, y1, seed))
	v11 := tlceHashFloat(tlceHash2D(x1, y1, seed))

	a := v00 + (v10-v00)*sx
	b := v01 + (v11-v01)*sx
	return a + (b-a)*sy
}

func tlcePeriodicFBM(u, v float64, nx, ny, octaves int, seed int64) float64 {
	var sum, norm float64
	amp := 0.5
	fx, fy := nx, ny
	for i := range octaves {
		sum += amp * tlcePeriodicNoise(u, v, fx, fy, seed+int64(i)*131)
		norm += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tlceMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tlceWrap01(x float64) float64 {
	r := x - math.Floor(x)
	if r < 0 {
		r += 1.0
	}
	return r
}

func tlceClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tlceClampRGB(c [3]float64) [3]float64 {
	return [3]float64{tlceClamp01(c[0]), tlceClamp01(c[1]), tlceClamp01(c[2])}
}

func tlceSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := tlceClamp01((x - e0) / (e1 - e0))
	return t * t * (3.0 - 2.0*t)
}

func tlceMix(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tlceMixRGB(a, b [3]float64, t float64) [3]float64 {
	t = tlceClamp01(t)
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tlceScaleScalarRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{c[0] * s, c[1] * s, c[2] * s}
}

func tlceQuantizeU8(v float64) uint8 {
	v = tlceClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tlceRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
