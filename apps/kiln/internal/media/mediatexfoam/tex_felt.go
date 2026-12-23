package mediatexfoam

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexFeltPreset names a procedural felt fabric material preset.
type TexFeltPreset string

const (
	TexFeltBaize    TexFeltPreset = "baize"
	TexFeltAcoustic TexFeltPreset = "acoustic"
	TexFeltYurt     TexFeltPreset = "yurt"
	TexFeltCraft    TexFeltPreset = "craft"
	TexFeltHat      TexFeltPreset = "hat"
)

// TexFeltMode names the primary output PBR channel rendered by texfelt.
type TexFeltMode string

const (
	TexFeltAlbedo    TexFeltMode = "albedo"
	TexFeltNormal    TexFeltMode = "normal"
	TexFeltRoughness TexFeltMode = "roughness"
	TexFeltHeight    TexFeltMode = "height"
	TexFeltAO        TexFeltMode = "ao"
)

const (
	DefaultTexFeltWidth        = 512
	DefaultTexFeltHeight       = 512
	MinTexFeltDim              = 1
	MaxTexFeltDim              = 4096
	DefaultTexFeltPreset       = TexFeltBaize
	DefaultTexFeltMode         = TexFeltAlbedo
	DefaultTexFeltScale        = 1.0
	MinTexFeltScale            = 0.25
	MaxTexFeltScale            = 8.0
	DefaultTexFeltFiberDensity = 0.65
	MinTexFeltFiberDensity     = 0.0
	MaxTexFeltFiberDensity     = 1.0
	DefaultTexFeltFuzz         = 0.55
	MinTexFeltFuzz             = 0.0
	MaxTexFeltFuzz             = 1.0
	DefaultTexFeltPilling      = 0.25
	MinTexFeltPilling          = 0.0
	MaxTexFeltPilling          = 1.0
	DefaultTexFeltWear         = 0.30
	MinTexFeltWear             = 0.0
	MaxTexFeltWear             = 1.0
	DefaultTexFeltSeed         = int64(1)
)

// ListTexFeltPresets returns all supported felt presets in canonical order.
func ListTexFeltPresets() []string {
	return []string{
		string(TexFeltBaize),
		string(TexFeltAcoustic),
		string(TexFeltYurt),
		string(TexFeltCraft),
		string(TexFeltHat),
	}
}

// ParseTexFeltPreset validates and normalizes a felt preset name.
func ParseTexFeltPreset(raw string) (TexFeltPreset, error) {
	p := TexFeltPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexFeltBaize, TexFeltAcoustic, TexFeltYurt, TexFeltCraft, TexFeltHat:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex felt preset %q (want %s)", raw, strings.Join(ListTexFeltPresets(), ", "))
	}
}

// ListTexFeltModes returns all supported felt output PBR modes in canonical order.
func ListTexFeltModes() []string {
	return []string{
		string(TexFeltAlbedo),
		string(TexFeltNormal),
		string(TexFeltRoughness),
		string(TexFeltHeight),
		string(TexFeltAO),
	}
}

// ParseTexFeltMode validates and normalizes a felt output mode name.
func ParseTexFeltMode(raw string) (TexFeltMode, error) {
	m := TexFeltMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexFeltAlbedo, TexFeltNormal, TexFeltRoughness, TexFeltHeight, TexFeltAO:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex felt mode %q (want %s)", raw, strings.Join(ListTexFeltModes(), ", "))
	}
}

// TexFeltOptions configures seamless procedural felt PBR texture generation.
type TexFeltOptions struct {
	Width        int
	Height       int
	Preset       TexFeltPreset
	Mode         TexFeltMode
	Scale        float64
	FiberDensity float64
	Fuzz         float64
	Pilling      float64
	Wear         float64
	Seed         int64
	OutNormal    string
	OutRoughness string
	OutHeight    string
	OutAO        string
}

// DefaultTexFeltOptions returns TexFeltOptions populated with default values.
func DefaultTexFeltOptions() TexFeltOptions {
	return TexFeltOptions{
		Width:        DefaultTexFeltWidth,
		Height:       DefaultTexFeltHeight,
		Preset:       DefaultTexFeltPreset,
		Mode:         DefaultTexFeltMode,
		Scale:        DefaultTexFeltScale,
		FiberDensity: DefaultTexFeltFiberDensity,
		Fuzz:         DefaultTexFeltFuzz,
		Pilling:      DefaultTexFeltPilling,
		Wear:         DefaultTexFeltWear,
		Seed:         DefaultTexFeltSeed,
	}
}

// TexFeltReport summarizes a generated felt texture or PBR map set.
type TexFeltReport struct {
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
	FiberDensity    float64 `json:"fiberDensity"`
	Fuzz            float64 `json:"fuzz"`
	Pilling         float64 `json:"pilling"`
	Wear            float64 `json:"wear"`
	Seed            int64   `json:"seed"`
	MeanHeight      float64 `json:"meanHeight"`
	MeanRoughness   float64 `json:"meanRoughness"`
	MeanAO          float64 `json:"meanAO"`
	MeanLuminance   float64 `json:"meanLuminance"`
	ContrastStdDev  float64 `json:"contrastStdDev"`
}

// TexFeltOutputs holds the primary image and any optional companion PBR maps.
type TexFeltOutputs struct {
	Primary   *image.NRGBA
	Albedo    *image.NRGBA
	Normal    *image.NRGBA
	Roughness *image.NRGBA
	Height    *image.NRGBA
	AO        *image.NRGBA
}

type tfltPresetSpec struct {
	baseColor     [3]float64
	darkColor     [3]float64
	lightColor    [3]float64
	accentColor   [3]float64
	wearColor     [3]float64
	coarseGrid    int
	fineGrid      int
	fiberThick    float64
	fiberLen      float64
	anisotropy    float64 // 0 = isotropic, 1 = strongly brushed along U
	heatherSpread float64
	accentRate    float64
	baseRoughness float64
	roughSpan     float64
	normalGain    float64
	aoStrength    float64
	pillingBias   float64
	wearBias      float64
	fuzzBias      float64
}

type tfltFiber struct {
	cx, cy float64
	dx, dy float64
	bend   float64
	radius float64
	tone   float64
	accent float64
	depth  float64
}

type tfltFiberGrid struct {
	n      int
	per    int
	fibers []tfltFiber
}

type tfltParams struct {
	width        int
	height       int
	preset       TexFeltPreset
	mode         TexFeltMode
	scale        float64
	fiberDensity float64
	fuzz         float64
	pilling      float64
	wear         float64
	seed         int64
	spec         tfltPresetSpec
	coarseGrid   tfltFiberGrid
	fineGrid     tfltFiberGrid
	pillCells    int
	wearFreq     int
	fuzzFreq     int
}

type tfltSurface struct {
	albedo    [3]float64
	height    float64
	roughness float64
	cavity    float64
}

// GenerateTexFelt synthesizes a single felt texture for opts.Mode.
func GenerateTexFelt(opts TexFeltOptions) (*image.NRGBA, TexFeltReport, error) {
	out, report, err := tfltGenerate(opts, false, false, false, false)
	if err != nil {
		return nil, TexFeltReport{}, err
	}
	return out.Primary, report, nil
}

// GenerateTexFeltSet synthesizes the primary mode image plus any requested companion PBR maps.
func GenerateTexFeltSet(opts TexFeltOptions, wantNormal, wantRoughness, wantHeight, wantAO bool) (TexFeltOutputs, TexFeltReport, error) {
	return tfltGenerate(opts, wantNormal, wantRoughness, wantHeight, wantAO)
}

// GenerateTexFeltFile synthesizes the felt texture (and any optional companion PBR maps
// configured via opts.OutNormal, opts.OutRoughness, opts.OutHeight, opts.OutAO) and writes PNGs.
func GenerateTexFeltFile(outPath string, opts TexFeltOptions) (TexFeltReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexFeltReport{}, fmt.Errorf("media: output path is required")
	}
	wantNormal := strings.TrimSpace(opts.OutNormal) != ""
	wantRoughness := strings.TrimSpace(opts.OutRoughness) != ""
	wantHeight := strings.TrimSpace(opts.OutHeight) != ""
	wantAO := strings.TrimSpace(opts.OutAO) != ""

	outputs, report, err := tfltGenerate(opts, wantNormal, wantRoughness, wantHeight, wantAO)
	if err != nil {
		return TexFeltReport{}, err
	}
	if err := tfltWritePNGPath(outPath, outputs.Primary); err != nil {
		return TexFeltReport{}, err
	}
	report.Output = outPath

	if wantNormal {
		if err := tfltWritePNGPath(opts.OutNormal, outputs.Normal); err != nil {
			return TexFeltReport{}, err
		}
		report.NormalOutput = opts.OutNormal
	}
	if wantRoughness {
		if err := tfltWritePNGPath(opts.OutRoughness, outputs.Roughness); err != nil {
			return TexFeltReport{}, err
		}
		report.RoughnessOutput = opts.OutRoughness
	}
	if wantHeight {
		if err := tfltWritePNGPath(opts.OutHeight, outputs.Height); err != nil {
			return TexFeltReport{}, err
		}
		report.HeightOutput = opts.OutHeight
	}
	if wantAO {
		if err := tfltWritePNGPath(opts.OutAO, outputs.AO); err != nil {
			return TexFeltReport{}, err
		}
		report.AOOutput = opts.OutAO
	}
	return report, nil
}

func tfltWritePNGPath(path string, img image.Image) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(path, img)
}

func tfltPresetConfig(preset TexFeltPreset) tfltPresetSpec {
	switch preset {
	case TexFeltAcoustic:
		return tfltPresetSpec{
			baseColor:     [3]float64{0.27, 0.29, 0.32},
			darkColor:     [3]float64{0.14, 0.16, 0.19},
			lightColor:    [3]float64{0.64, 0.67, 0.71},
			accentColor:   [3]float64{0.78, 0.80, 0.84},
			wearColor:     [3]float64{0.44, 0.46, 0.49},
			coarseGrid:    16,
			fineGrid:      36,
			fiberThick:    0.10,
			fiberLen:      0.56,
			anisotropy:    0.08,
			heatherSpread: 0.92,
			accentRate:    0.26,
			baseRoughness: 0.86,
			roughSpan:     0.10,
			normalGain:    2.6,
			aoStrength:    0.58,
			pillingBias:   0.65,
			wearBias:      0.55,
			fuzzBias:      0.85,
		}
	case TexFeltYurt:
		return tfltPresetSpec{
			baseColor:     [3]float64{0.82, 0.76, 0.65},
			darkColor:     [3]float64{0.56, 0.48, 0.37},
			lightColor:    [3]float64{0.93, 0.89, 0.80},
			accentColor:   [3]float64{0.39, 0.33, 0.26},
			wearColor:     [3]float64{0.73, 0.66, 0.54},
			coarseGrid:    12,
			fineGrid:      26,
			fiberThick:    0.15,
			fiberLen:      0.62,
			anisotropy:    0.05,
			heatherSpread: 0.68,
			accentRate:    0.14,
			baseRoughness: 0.91,
			roughSpan:     0.08,
			normalGain:    3.4,
			aoStrength:    0.72,
			pillingBias:   1.25,
			wearBias:      0.90,
			fuzzBias:      1.15,
		}
	case TexFeltCraft:
		return tfltPresetSpec{
			baseColor:     [3]float64{0.56, 0.16, 0.23},
			darkColor:     [3]float64{0.34, 0.08, 0.13},
			lightColor:    [3]float64{0.74, 0.28, 0.34},
			accentColor:   [3]float64{0.78, 0.57, 0.18},
			wearColor:     [3]float64{0.20, 0.46, 0.48},
			coarseGrid:    14,
			fineGrid:      32,
			fiberThick:    0.12,
			fiberLen:      0.52,
			anisotropy:    0.0,
			heatherSpread: 0.52,
			accentRate:    0.16,
			baseRoughness: 0.88,
			roughSpan:     0.09,
			normalGain:    2.5,
			aoStrength:    0.55,
			pillingBias:   1.10,
			wearBias:      0.70,
			fuzzBias:      1.10,
		}
	case TexFeltHat:
		return tfltPresetSpec{
			baseColor:     [3]float64{0.27, 0.23, 0.20},
			darkColor:     [3]float64{0.16, 0.13, 0.11},
			lightColor:    [3]float64{0.42, 0.36, 0.32},
			accentColor:   [3]float64{0.50, 0.44, 0.38},
			wearColor:     [3]float64{0.38, 0.33, 0.29},
			coarseGrid:    22,
			fineGrid:      44,
			fiberThick:    0.08,
			fiberLen:      0.58,
			anisotropy:    0.72,
			heatherSpread: 0.34,
			accentRate:    0.08,
			baseRoughness: 0.72,
			roughSpan:     0.12,
			normalGain:    1.45,
			aoStrength:    0.34,
			pillingBias:   0.35,
			wearBias:      0.65,
			fuzzBias:      0.60,
		}
	default: // TexFeltBaize
		return tfltPresetSpec{
			baseColor:     [3]float64{0.07, 0.42, 0.25},
			darkColor:     [3]float64{0.04, 0.28, 0.16},
			lightColor:    [3]float64{0.13, 0.54, 0.34},
			accentColor:   [3]float64{0.18, 0.58, 0.38},
			wearColor:     [3]float64{0.36, 0.60, 0.47},
			coarseGrid:    20,
			fineGrid:      42,
			fiberThick:    0.09,
			fiberLen:      0.48,
			anisotropy:    0.12,
			heatherSpread: 0.30,
			accentRate:    0.07,
			baseRoughness: 0.87,
			roughSpan:     0.10,
			normalGain:    1.85,
			aoStrength:    0.42,
			pillingBias:   0.40,
			wearBias:      1.05,
			fuzzBias:      0.75,
		}
	}
}

func tfltResolveParams(opts TexFeltOptions) (tfltParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexFeltWidth
	}
	if w < MinTexFeltDim || w > MaxTexFeltDim {
		return tfltParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexFeltDim, MaxTexFeltDim, w)
	}
	h := opts.Height
	if h == 0 {
		h = DefaultTexFeltHeight
	}
	if h < MinTexFeltDim || h > MaxTexFeltDim {
		return tfltParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexFeltDim, MaxTexFeltDim, h)
	}

	preset := opts.Preset
	if preset == "" {
		preset = DefaultTexFeltPreset
	}
	preset, err := ParseTexFeltPreset(string(preset))
	if err != nil {
		return tfltParams{}, err
	}

	mode := opts.Mode
	if mode == "" {
		mode = DefaultTexFeltMode
	}
	mode, err = ParseTexFeltMode(string(mode))
	if err != nil {
		return tfltParams{}, err
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexFeltScale
	}
	if err := tfltCheckFloat("scale", scale, MinTexFeltScale, MaxTexFeltScale); err != nil {
		return tfltParams{}, err
	}
	if err := tfltCheckFloat("fiberDensity", opts.FiberDensity, MinTexFeltFiberDensity, MaxTexFeltFiberDensity); err != nil {
		return tfltParams{}, err
	}
	if err := tfltCheckFloat("fuzz", opts.Fuzz, MinTexFeltFuzz, MaxTexFeltFuzz); err != nil {
		return tfltParams{}, err
	}
	if err := tfltCheckFloat("pilling", opts.Pilling, MinTexFeltPilling, MaxTexFeltPilling); err != nil {
		return tfltParams{}, err
	}
	if err := tfltCheckFloat("wear", opts.Wear, MinTexFeltWear, MaxTexFeltWear); err != nil {
		return tfltParams{}, err
	}

	spec := tfltPresetConfig(preset)

	// Round all periodic grid counts to integers so every field wraps cleanly at u=0/1 and v=0/1.
	coarseN := max(4, int(math.Round(float64(spec.coarseGrid)*scale)))
	fineN := max(8, int(math.Round(float64(spec.fineGrid)*scale)))
	pillCells := max(4, int(math.Round(10.0*scale)))
	wearFreq := max(2, int(math.Round(3.0*scale)))
	fuzzFreq := max(8, int(math.Round(28.0*scale)))

	// Higher fiber density adds more overlapping strands per cell.
	coarsePer := 1 + int(math.Round(opts.FiberDensity*2.0))
	finePer := 1 + int(math.Round(opts.FiberDensity*2.0))

	coarseGrid := tfltBuildFiberGrid(coarseN, coarsePer, spec, 1.0, opts.Seed+101)
	fineGrid := tfltBuildFiberGrid(fineN, finePer, spec, 0.78, opts.Seed+509)

	return tfltParams{
		width:        w,
		height:       h,
		preset:       preset,
		mode:         mode,
		scale:        scale,
		fiberDensity: opts.FiberDensity,
		fuzz:         opts.Fuzz,
		pilling:      opts.Pilling,
		wear:         opts.Wear,
		seed:         opts.Seed,
		spec:         spec,
		coarseGrid:   coarseGrid,
		fineGrid:     fineGrid,
		pillCells:    pillCells,
		wearFreq:     wearFreq,
		fuzzFreq:     fuzzFreq,
	}, nil
}

func tfltCheckFloat(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tfltBuildFiberGrid(n, per int, spec tfltPresetSpec, thickScale float64, seed int64) tfltFiberGrid {
	fibers := make([]tfltFiber, n*n*per)
	for cy := range n {
		for cx := range n {
			base := (cy*n + cx) * per
			for k := range per {
				h0 := tfltHash3D(cx, cy, k*7+1, seed)
				h1 := tfltHash3D(cx, cy, k*7+2, seed)
				h2 := tfltHash3D(cx, cy, k*7+3, seed)
				h3 := tfltHash3D(cx, cy, k*7+4, seed)
				h4 := tfltHash3D(cx, cy, k*7+5, seed)
				h5 := tfltHash3D(cx, cy, k*7+6, seed)
				h6 := tfltHash3D(cx, cy, k*7+7, seed)

				// Brushed felt (hat) biases fiber angles around horizontal; isotropic felt spans [0, pi).
				rawAngle := tfltHashFloat(h2) * math.Pi
				if spec.anisotropy > 0 {
					centered := (tfltHashFloat(h2) - 0.5) * math.Pi
					rawAngle = centered * (1.0 - 0.78*spec.anisotropy)
				}
				length := spec.fiberLen * (0.68 + 0.55*tfltHashFloat(h3))
				if length > 0.85 {
					length = 0.85
				}
				halfLen := 0.5 * length
				bend := (tfltHashFloat(h4) - 0.5) * 0.34 * (1.0 - 0.65*spec.anisotropy)
				radius := spec.fiberThick * thickScale * (0.72 + 0.55*tfltHashFloat(h5))

				accent := 0.0
				if tfltHashFloat(h6) < spec.accentRate {
					accent = 1.0
				}

				fibers[base+k] = tfltFiber{
					cx:     tfltHashFloat(h0),
					cy:     tfltHashFloat(h1),
					dx:     math.Cos(rawAngle) * halfLen,
					dy:     math.Sin(rawAngle) * halfLen,
					bend:   bend,
					radius: radius,
					tone:   tfltHashFloat(tfltHash3D(cx, cy, k*13+19, seed)),
					accent: accent,
					depth:  0.35 + 0.65*tfltHashFloat(tfltHash3D(cx, cy, k*13+29, seed)),
				}
			}
		}
	}
	return tfltFiberGrid{n: n, per: per, fibers: fibers}
}

func tfltGenerate(opts TexFeltOptions, wantNormal, wantRoughness, wantHeight, wantAO bool) (TexFeltOutputs, TexFeltReport, error) {
	p, err := tfltResolveParams(opts)
	if err != nil {
		return TexFeltOutputs{}, TexFeltReport{}, err
	}

	nPix := p.width * p.height
	albedos := make([][3]float64, nPix)
	heights := make([]float64, nPix)
	roughs := make([]float64, nPix)
	cavities := make([]float64, nPix)

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		row := y * p.width
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := tfltEvalSurface(p, u, v)
			idx := row + x
			albedos[idx] = s.albedo
			heights[idx] = s.height
			roughs[idx] = s.roughness
			cavities[idx] = s.cavity
		}
	}

	// Derive seamless tangent-space normals and neighborhood cavity AO from the wrapped height buffer.
	aoVals := make([]float64, nPix)
	normals := make([][3]float64, nPix)
	needNormal := wantNormal || p.mode == TexFeltNormal
	tfltComputeAO(p, heights, cavities, aoVals)
	if needNormal {
		tfltComputeNormals(p, heights, normals)
	}

	rect := image.Rect(0, 0, p.width, p.height)
	primary := image.NewNRGBA(rect)
	albedoImg := image.NewNRGBA(rect)
	var normalImg, roughImg, heightImg, aoImg *image.NRGBA
	if wantNormal {
		normalImg = image.NewNRGBA(rect)
	}
	if wantRoughness {
		roughImg = image.NewNRGBA(rect)
	}
	if wantHeight {
		heightImg = image.NewNRGBA(rect)
	}
	if wantAO {
		aoImg = image.NewNRGBA(rect)
	}

	var heightSum, roughSum, aoSum, lumaSum, lumaSqSum float64
	for y := range p.height {
		row := y * p.width
		rowOff := y * primary.Stride
		for x := range p.width {
			idx := row + x
			o := rowOff + x*4

			// Bake subtle micro-AO into albedo so deep matted crevices read with depth.
			aoShade := tfltMix(0.76, 1.0, aoVals[idx])
			alb := tfltClampRGB(tfltScaleScalarRGB(albedos[idx], aoShade))
			ar, ag, ab := tfltQuantizeU8(alb[0]), tfltQuantizeU8(alb[1]), tfltQuantizeU8(alb[2])
			albedoImg.Pix[o+0] = ar
			albedoImg.Pix[o+1] = ag
			albedoImg.Pix[o+2] = ab
			albedoImg.Pix[o+3] = 255

			hv := tfltQuantizeU8(heights[idx])
			rv := tfltQuantizeU8(roughs[idx])
			av := tfltQuantizeU8(aoVals[idx])

			var nr, ng, nb uint8
			if needNormal {
				nrm := normals[idx]
				nr = tfltQuantizeU8(0.5*nrm[0] + 0.5)
				ng = tfltQuantizeU8(0.5*nrm[1] + 0.5)
				nb = tfltQuantizeU8(0.5*nrm[2] + 0.5)
			}

			var pr, pg, pb uint8
			switch p.mode {
			case TexFeltNormal:
				pr, pg, pb = nr, ng, nb
			case TexFeltRoughness:
				pr, pg, pb = rv, rv, rv
			case TexFeltHeight:
				pr, pg, pb = hv, hv, hv
			case TexFeltAO:
				pr, pg, pb = av, av, av
			default:
				pr, pg, pb = ar, ag, ab
			}
			primary.Pix[o+0] = pr
			primary.Pix[o+1] = pg
			primary.Pix[o+2] = pb
			primary.Pix[o+3] = 255

			heightSum += heights[idx]
			roughSum += roughs[idx]
			aoSum += aoVals[idx]
			luma := (0.2126*float64(pr) + 0.7152*float64(pg) + 0.0722*float64(pb)) / 255.0
			lumaSum += luma
			lumaSqSum += luma * luma

			if normalImg != nil {
				normalImg.Pix[o+0] = nr
				normalImg.Pix[o+1] = ng
				normalImg.Pix[o+2] = nb
				normalImg.Pix[o+3] = 255
			}
			if roughImg != nil {
				roughImg.Pix[o+0] = rv
				roughImg.Pix[o+1] = rv
				roughImg.Pix[o+2] = rv
				roughImg.Pix[o+3] = 255
			}
			if heightImg != nil {
				heightImg.Pix[o+0] = hv
				heightImg.Pix[o+1] = hv
				heightImg.Pix[o+2] = hv
				heightImg.Pix[o+3] = 255
			}
			if aoImg != nil {
				aoImg.Pix[o+0] = av
				aoImg.Pix[o+1] = av
				aoImg.Pix[o+2] = av
				aoImg.Pix[o+3] = 255
			}
		}
	}

	invN := 1.0 / float64(nPix)
	meanLuma := lumaSum * invN
	variance := math.Max(0, lumaSqSum*invN-meanLuma*meanLuma)

	report := TexFeltReport{
		Width:          p.width,
		Height:         p.height,
		Preset:         string(p.preset),
		Mode:           string(p.mode),
		Scale:          tfltRound6(p.scale),
		FiberDensity:   tfltRound6(p.fiberDensity),
		Fuzz:           tfltRound6(p.fuzz),
		Pilling:        tfltRound6(p.pilling),
		Wear:           tfltRound6(p.wear),
		Seed:           p.seed,
		MeanHeight:     tfltRound6(heightSum * invN),
		MeanRoughness:  tfltRound6(roughSum * invN),
		MeanAO:         tfltRound6(aoSum * invN),
		MeanLuminance:  tfltRound6(meanLuma),
		ContrastStdDev: tfltRound6(math.Sqrt(variance)),
	}
	return TexFeltOutputs{
		Primary:   primary,
		Albedo:    albedoImg,
		Normal:    normalImg,
		Roughness: roughImg,
		Height:    heightImg,
		AO:        aoImg,
	}, report, nil
}

type tfltFiberHit struct {
	profile float64 // 0..1 strand height contribution
	tone    float64 // 0..1 winning strand color tone
	accent  float64 // 0..1 winning strand accent weight
	overlap float64 // 0..1 density of overlapping fibers
}

func tfltSampleFiberGrid(g tfltFiberGrid, u, v float64) tfltFiberHit {
	nf := float64(g.n)
	gx := u * nf
	gy := v * nf
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))

	var bestProfile float64
	var bestTone float64
	var bestAccent float64
	var sumProfile float64

	for dy := -1; dy <= 1; dy++ {
		ny := tfltMod(iy+dy, g.n)
		cellY := float64(iy + dy)
		for dx := -1; dx <= 1; dx++ {
			nx := tfltMod(ix+dx, g.n)
			cellX := float64(ix + dx)
			base := (ny*g.n + nx) * g.per
			for k := range g.per {
				f := g.fibers[base+k]
				cx := cellX + f.cx
				cy := cellY + f.cy

				// Project pixel into fiber local frame (along-axis s, perpendicular q).
				rx := gx - cx
				ry := gy - cy
				lenSq := f.dx*f.dx + f.dy*f.dy
				if lenSq < 1e-9 {
					continue
				}
				invLen := 1.0 / math.Sqrt(lenSq)
				tx := f.dx * invLen
				ty := f.dy * invLen
				halfLen := math.Sqrt(lenSq)

				along := rx*tx + ry*ty
				if along < -halfLen-f.radius || along > halfLen+f.radius {
					continue
				}
				uSeg := tfltClamp(along/halfLen, -1.0, 1.0)
				// Subtle quadratic bow perpendicular to the fiber axis.
				curveOff := f.bend * (1.0 - uSeg*uSeg)
				perp := (-rx*ty + ry*tx) - curveOff
				endExcess := math.Max(0, math.Abs(along)-halfLen)
				dist := math.Sqrt(perp*perp + endExcess*endExcess)
				if dist >= f.radius {
					continue
				}

				// Cylindrical cross-section profile tapered gently at fiber tips.
				radial := 1.0 - (dist/f.radius)*(dist/f.radius)
				tipTaper := 1.0 - 0.35*uSeg*uSeg
				prof := math.Sqrt(math.Max(0, radial)) * tipTaper * f.depth
				sumProfile += prof
				if prof > bestProfile {
					bestProfile = prof
					bestTone = f.tone
					bestAccent = f.accent
				}
			}
		}
	}

	return tfltFiberHit{
		profile: tfltClamp01(bestProfile),
		tone:    bestTone,
		accent:  bestAccent,
		overlap: tfltClamp01(sumProfile * 0.55),
	}
}

func tfltEvalSurface(p tfltParams, u, v float64) tfltSurface {
	spec := p.spec

	// Subtle domain warp breaks up any residual grid regularity in fiber placement.
	warpAmp := 0.014 / math.Max(0.5, p.scale)
	wu := u + warpAmp*(tfltPeriodicFBM(u, v, 4, 4, 2, p.seed+17)-0.5)
	wv := v + warpAmp*(tfltPeriodicFBM(u, v, 4, 4, 2, p.seed+31)-0.5)

	coarse := tfltSampleFiberGrid(p.coarseGrid, wu, wv)
	fine := tfltSampleFiberGrid(p.fineGrid, u, v)

	// Macro felt backing undulation (pressed wool density clouds).
	backing := tfltPeriodicFBM(u, v, max(2, p.wearFreq), max(2, p.wearFreq), 3, p.seed+71)
	midMat := tfltPeriodicFBM(u, v, max(4, p.wearFreq*3), max(4, p.wearFreq*3), 3, p.seed+97)

	// Micro-fuzz and directional nap grain.
	fuzzFx := p.fuzzFreq
	fuzzFy := p.fuzzFreq
	if spec.anisotropy > 0.4 {
		// Elongated brushed fur-felt nap along U.
		fuzzFx = max(6, p.fuzzFreq/2)
		fuzzFy = max(12, p.fuzzFreq*2)
	}
	fuzzField := tfltPeriodicFBM(u, v, fuzzFx, fuzzFy, 3, p.seed+139)
	microSpeck := tfltPeriodicNoise(u, v, fuzzFx*2, fuzzFy*2, p.seed+163)
	fuzzAmt := tfltClamp01(p.fuzz * spec.fuzzBias)

	// Wool pilling / fiber clumps via periodic Voronoi cell centers.
	pillAmt := tfltClamp01(p.pilling * spec.pillingBias)
	var pillBump, pillRing float64
	if pillAmt > 0.001 {
		d1, _, _, cellID := tfltPeriodicVoronoi(wu, wv, p.pillCells, p.pillCells, 0.82, p.seed+211)
		// Only a subset of cells form raised pills/clumps so distribution feels organic.
		pillProb := 0.28 + 0.34*pillAmt
		if tfltHashFloat(cellID) < pillProb {
			rad := 0.14 + 0.14*tfltHashFloat(cellID^0x5a5a5a5a)
			pillBump = (1.0 - tfltSmoothstep(0.0, rad, d1)) * pillAmt
			// Subtle shadow collar around the base of each pill.
			pillRing = tfltSmoothstep(rad*0.55, rad*0.95, d1) * (1.0 - tfltSmoothstep(rad*0.95, rad*1.45, d1)) * pillAmt
		}
	}

	// Wear / chalk clouds / ball tracks / brushed sheen / organic mottling.
	wearAmt := tfltClamp01(p.wear * spec.wearBias)
	wearWarpU := u + 0.08*(tfltPeriodicFBM(u, v, 2, 2, 2, p.seed+307)-0.5)
	wearWarpV := v + 0.08*(tfltPeriodicFBM(u, v, 2, 2, 2, p.seed+331)-0.5)
	wearCloud := tfltPeriodicFBM(wearWarpU, wearWarpV, p.wearFreq, p.wearFreq, 3, p.seed+353)
	wearMask := tfltSmoothstep(0.46, 0.84, wearCloud) * wearAmt

	// Preset-specific secondary surface feature.
	var presetTrack, brushedSheen float64
	switch p.preset {
	case TexFeltBaize:
		// Subtle billiard ball-track streaks blended into chalk dust clouds.
		trackNoise := tfltPeriodicFBM(u, v, 2, 8, 2, p.seed+401)
		presetTrack = tfltSmoothstep(0.58, 0.90, trackNoise) * wearAmt * 0.65
	case TexFeltHat:
		// Brushed crown sheen bands along U.
		sheenNoise := tfltPeriodicFBM(u, v, 2, 10, 3, p.seed+419)
		brushedSheen = (sheenNoise - 0.5) * (0.28 + 0.35*wearAmt)
	case TexFeltYurt:
		// Organic boiled-wool clumps and lanolin mottling.
		clump := tfltPeriodicFBM(wu, wv, max(3, p.wearFreq*2), max(3, p.wearFreq*2), 3, p.seed+433)
		wearMask = tfltClamp01(wearMask*0.7 + tfltSmoothstep(0.42, 0.80, clump)*0.45)
	}

	// Combine fiber layers into felt height.
	densityScale := 0.45 + 0.55*p.fiberDensity
	fiberHeight := (0.58*coarse.profile + 0.42*fine.profile) * densityScale
	baseHeight := 0.34 + 0.14*(backing-0.5) + 0.10*(midMat-0.5)
	height := baseHeight + 0.34*fiberHeight + 0.12*fuzzAmt*(fuzzField-0.5) + 0.04*fuzzAmt*(microSpeck-0.5) + 0.22*pillBump
	if p.preset == TexFeltBaize {
		// Smooth tightly pressed baize flattens slightly on worn ball tracks.
		height -= 0.04 * presetTrack
	}
	if p.preset == TexFeltHat {
		// Steam-pressed fur-felt has a compressed, flatter macro profile.
		height = 0.5 + (height-0.5)*0.62
	}
	height = tfltClamp01(height)

	// Albedo synthesis: base wool mat + heathered coarse & fine fibers + accents + fuzz + wear.
	matTone := tfltClamp01(0.5 + (backing-0.5)*0.55 + (midMat-0.5)*0.35)
	albedo := tfltMixRGB(spec.darkColor, spec.baseColor, 0.35+0.65*matTone)

	// Blend coarse fiber color.
	if coarse.profile > 0.001 {
		strandCol := tfltMixRGB(spec.darkColor, spec.lightColor, tfltClamp01(0.5+(coarse.tone-0.5)*spec.heatherSpread))
		if coarse.accent > 0.5 {
			strandCol = tfltMixRGB(strandCol, spec.accentColor, 0.72)
		}
		wCoarse := tfltClamp01(coarse.profile * (0.52 + 0.38*p.fiberDensity))
		albedo = tfltMixRGB(albedo, strandCol, wCoarse)
	}

	// Blend fine surface fiber color.
	if fine.profile > 0.001 {
		fineCol := tfltMixRGB(spec.baseColor, spec.lightColor, tfltClamp01(0.45+(fine.tone-0.5)*spec.heatherSpread))
		if fine.accent > 0.5 {
			fineCol = tfltMixRGB(fineCol, spec.accentColor, 0.65)
		}
		wFine := tfltClamp01(fine.profile * (0.38 + 0.32*p.fiberDensity))
		albedo = tfltMixRGB(albedo, fineCol, wFine)
	}

	// Micro-fuzz brightens and softens fiber tops (velvety scatter).
	fuzzLift := 1.0 + fuzzAmt*(0.14*(fuzzField-0.5)+0.08*(microSpeck-0.5))
	albedo = tfltScaleScalarRGB(albedo, fuzzLift)

	// Pilling nubs are slightly brighter fuzzy tops.
	if pillBump > 0.001 {
		pillCol := tfltMixRGB(albedo, spec.lightColor, 0.35)
		albedo = tfltMixRGB(albedo, pillCol, tfltClamp01(pillBump*0.85))
	}

	// Wear clouds / chalk / brushed sheen.
	switch p.preset {
	case TexFeltBaize:
		chalk := tfltClamp01(wearMask*0.65 + presetTrack*0.55)
		albedo = tfltMixRGB(albedo, spec.wearColor, chalk*0.36)
	case TexFeltCraft:
		// Subtle multi-hue craft felt mottling (burgundy with soft warm/teal rub variation).
		albedo = tfltMixRGB(albedo, spec.wearColor, wearMask*0.18)
	case TexFeltHat:
		albedo = tfltMixRGB(albedo, spec.wearColor, wearMask*0.24)
		albedo = tfltScaleScalarRGB(albedo, 1.0+brushedSheen*0.22)
	default:
		albedo = tfltMixRGB(albedo, spec.wearColor, wearMask*0.28)
	}

	// Roughness: felt is predominantly velvety matte; fuzz & pilling raise roughness,
	// pressed wear & hat sheen slightly lower roughness.
	roughness := spec.baseRoughness
	roughness += spec.roughSpan * (0.45*fuzzAmt*(fuzzField-0.4) + 0.35*pillBump - 0.35*fiberHeight*0.5)
	switch p.preset {
	case TexFeltBaize:
		// Ball tracks slightly burnish the nap while chalk clouds are matte.
		roughness += 0.04*wearMask - 0.05*presetTrack
	case TexFeltHat:
		// Brushed sheen bands have subtly lower roughness.
		roughness -= 0.08*brushedSheen + 0.04*wearMask
	default:
		roughness -= 0.04 * wearMask
	}
	roughness = tfltClamp(roughness, 0.45, 0.99)

	// Local micro-cavity estimate (1 = deeply occluded interstice, 0 = exposed fiber top).
	interstice := (1.0 - tfltClamp01(coarse.overlap*0.65+fine.overlap*0.35)) * (0.45 + 0.55*p.fiberDensity)
	cavity := tfltClamp01(0.45*interstice + 0.35*pillRing + 0.20*(1.0-midMat))

	return tfltSurface{
		albedo:    tfltClampRGB(albedo),
		height:    height,
		roughness: roughness,
		cavity:    cavity,
	}
}

// tfltComputeNormals computes wrapped tangent-space normals from the scalar height field using a 3x3 Sobel kernel.
func tfltComputeNormals(p tfltParams, heights []float64, out [][3]float64) {
	w, h := p.width, p.height
	// Scale gradient strength gently with texture resolution so 64px and 512px look consistent.
	resScale := float64(min(w, h)) / 256.0
	if resScale < 0.35 {
		resScale = 0.35
	}
	strength := p.spec.normalGain * math.Sqrt(resScale)

	for y := range h {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		rowM := ym * w
		row0 := y * w
		rowP := yp * w
		for x := range w {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w

			tl := heights[rowM+xm]
			tc := heights[rowM+x]
			tr := heights[rowM+xp]
			ml := heights[row0+xm]
			mr := heights[row0+xp]
			bl := heights[rowP+xm]
			bc := heights[rowP+x]
			br := heights[rowP+xp]

			dx := (tr + 2.0*mr + br) - (tl + 2.0*ml + bl)
			dy := (bl + 2.0*bc + br) - (tl + 2.0*tc + tr)

			nx := -dx * strength
			ny := -dy * strength
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			out[row0+x] = [3]float64{nx * invLen, ny * invLen, nz * invLen}
		}
	}
}

// tfltComputeAO derives a seamless ambient occlusion map combining fiber-interstice cavity
// with wrapped multi-radius neighborhood height horizon occlusion.
func tfltComputeAO(p tfltParams, heights, cavities, out []float64) {
	w, h := p.width, p.height
	r1 := max(1, min(w, h)/64)
	r2 := max(2, min(w, h)/24)
	aoStr := p.spec.aoStrength

	for y := range h {
		row := y * w
		y1m := (y - r1 + h) % h
		y1p := (y + r1) % h
		y2m := (y - r2 + h) % h
		y2p := (y + r2) % h
		for x := range w {
			x1m := (x - r1 + w) % w
			x1p := (x + r1) % w
			x2m := (x - r2 + w) % w
			x2p := (x + r2) % w

			idx := row + x
			hc := heights[idx]

			avg1 := 0.25 * (heights[row+x1m] + heights[row+x1p] + heights[y1m*w+x] + heights[y1p*w+x])
			avg2 := 0.25 * (heights[y2m*w+x2m] + heights[y2m*w+x2p] + heights[y2p*w+x2m] + heights[y2p*w+x2p])

			// Positive when neighbors rise above the center pixel (recessed pocket).
			occ1 := math.Max(0, avg1-hc) * 2.4
			occ2 := math.Max(0, avg2-hc) * 1.6
			occ := aoStr * (0.45*cavities[idx] + 0.35*occ1 + 0.20*occ2)
			out[idx] = tfltClamp(1.0-occ, 0.25, 1.0)
		}
	}
}

// --- Seamless periodic noise & math helpers (all tflt-prefixed) ---

func tfltMod(a, n int) int {
	r := a % n
	if r < 0 {
		r += n
	}
	return r
}

func tfltClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tfltClamp01(v float64) float64 {
	return tfltClamp(v, 0.0, 1.0)
}

func tfltMix(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tfltSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := tfltClamp01((x - e0) / (e1 - e0))
	return t * t * (3.0 - 2.0*t)
}

func tfltMixRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tfltScaleScalarRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{c[0] * s, c[1] * s, c[2] * s}
}

func tfltClampRGB(c [3]float64) [3]float64 {
	return [3]float64{tfltClamp01(c[0]), tfltClamp01(c[1]), tfltClamp01(c[2])}
}

func tfltQuantizeU8(v float64) uint8 {
	v = tfltClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tfltRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

func tfltHash2D(x, y int, seed int64) uint64 {
	h := uint64(x)*0x9e3779b185ebca87 ^ uint64(y)*0xc2b2ae3d27d4eb4f ^ uint64(seed)*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}

func tfltHash3D(x, y, z int, seed int64) uint64 {
	h := uint64(x)*0x9e3779b185ebca87 ^ uint64(y)*0xc2b2ae3d27d4eb4f ^ uint64(z)*0x165667b19e3779f9 ^ uint64(seed)*0x27d4eb2f165667c5
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}

func tfltHashFloat(h uint64) float64 {
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tfltPeriodicNoise(u, v float64, px, py int, seed int64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	fx := u * float64(px)
	fy := v * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	tx := fx - float64(ix)
	ty := fy - float64(iy)
	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	x0 := tfltMod(ix, px)
	x1 := tfltMod(ix+1, px)
	y0 := tfltMod(iy, py)
	y1 := tfltMod(iy+1, py)

	v00 := tfltHashFloat(tfltHash2D(x0, y0, seed))
	v10 := tfltHashFloat(tfltHash2D(x1, y0, seed))
	v01 := tfltHashFloat(tfltHash2D(x0, y1, seed))
	v11 := tfltHashFloat(tfltHash2D(x1, y1, seed))

	a := v00 + (v10-v00)*sx
	b := v01 + (v11-v01)*sx
	return a + (b-a)*sy
}

func tfltPeriodicFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := px, py
	for i := range octaves {
		sum += amp * tfltPeriodicNoise(u, v, fx, fy, seed+int64(i)*997)
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0
	}
	return sum / ampSum
}

func tfltPeriodicVoronoi(u, v float64, px, py int, jitter float64, seed int64) (d1, d2, edgeDist float64, cellID uint64) {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	fx := u * float64(px)
	fy := v * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))

	d1 = 1e9
	d2 = 1e9
	for dy := -1; dy <= 1; dy++ {
		ny := tfltMod(iy+dy, py)
		for dx := -1; dx <= 1; dx++ {
			nx := tfltMod(ix+dx, px)
			h := tfltHash2D(nx, ny, seed)
			jx := 0.5 + (tfltHashFloat(h)-0.5)*jitter
			jy := 0.5 + (tfltHashFloat(tfltHash2D(nx, ny, seed+313))-0.5)*jitter
			ox := float64(ix+dx) + jx - fx
			oy := float64(iy+dy) + jy - fy
			d := math.Sqrt(ox*ox + oy*oy)
			if d < d1 {
				d2 = d1
				d1 = d
				cellID = h
			} else if d < d2 {
				d2 = d
			}
		}
	}
	edgeDist = d2 - d1
	return d1, d2, edgeDist, cellID
}
