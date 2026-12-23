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

// TexCorkPreset names a procedural cork material preset.
type TexCorkPreset string

const (
	TexCorkBoard   TexCorkPreset = "board"
	TexCorkNatural TexCorkPreset = "natural"
	TexCorkSmoked  TexCorkPreset = "smoked"
	TexCorkRaw     TexCorkPreset = "raw"
	TexCorkTiled   TexCorkPreset = "tiled"
)

// TexCorkMode names the primary PBR map channel emitted by texcork.
type TexCorkMode string

const (
	TexCorkAlbedo    TexCorkMode = "albedo"
	TexCorkNormal    TexCorkMode = "normal"
	TexCorkRoughness TexCorkMode = "roughness"
	TexCorkHeight    TexCorkMode = "height"
	TexCorkAO        TexCorkMode = "ao"
)

const (
	DefaultTexCorkWidth          = 512
	DefaultTexCorkHeight         = 512
	MinTexCorkDim                = 1
	MaxTexCorkDim                = 4096
	DefaultTexCorkPreset         = TexCorkBoard
	DefaultTexCorkMode           = TexCorkAlbedo
	DefaultTexCorkScale          = 1.0
	MinTexCorkScale              = 0.25
	MaxTexCorkScale              = 8.0
	DefaultTexCorkGrainSize      = 1.0
	MinTexCorkGrainSize          = 0.25
	MaxTexCorkGrainSize          = 4.0
	DefaultTexCorkPoreDepth      = 0.55
	MinTexCorkPoreDepth          = 0.0
	MaxTexCorkPoreDepth          = 1.0
	DefaultTexCorkColorVariation = 0.50
	MinTexCorkColorVariation     = 0.0
	MaxTexCorkColorVariation     = 1.0
	DefaultTexCorkWear           = 0.25
	MinTexCorkWear               = 0.0
	MaxTexCorkWear               = 1.0
	DefaultTexCorkSeed           = int64(1)
)

// ListTexCorkPresets returns all supported cork presets in canonical order.
func ListTexCorkPresets() []string {
	return []string{
		string(TexCorkBoard),
		string(TexCorkNatural),
		string(TexCorkSmoked),
		string(TexCorkRaw),
		string(TexCorkTiled),
	}
}

// ParseTexCorkPreset validates and normalizes a cork preset name.
func ParseTexCorkPreset(raw string) (TexCorkPreset, error) {
	p := TexCorkPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexCorkBoard, TexCorkNatural, TexCorkSmoked, TexCorkRaw, TexCorkTiled:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex cork preset %q (want %s)", raw, strings.Join(ListTexCorkPresets(), ", "))
	}
}

// ListTexCorkModes returns all supported cork PBR output modes in canonical order.
func ListTexCorkModes() []string {
	return []string{
		string(TexCorkAlbedo),
		string(TexCorkNormal),
		string(TexCorkRoughness),
		string(TexCorkHeight),
		string(TexCorkAO),
	}
}

// ParseTexCorkMode validates and normalizes a cork PBR output mode.
func ParseTexCorkMode(raw string) (TexCorkMode, error) {
	m := TexCorkMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexCorkAlbedo, TexCorkNormal, TexCorkRoughness, TexCorkHeight, TexCorkAO:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex cork mode %q (want %s)", raw, strings.Join(ListTexCorkModes(), ", "))
	}
}

// TexCorkOptions configures procedural seamless cork PBR texture generation.
type TexCorkOptions struct {
	Width          int
	Height         int
	Preset         TexCorkPreset
	Mode           TexCorkMode
	Scale          float64
	GrainSize      float64
	PoreDepth      float64
	ColorVariation float64
	Wear           float64
	Seed           int64
	OutNormal      string
	OutRoughness   string
	OutHeight      string
	OutAO          string
}

// DefaultTexCorkOptions returns TexCorkOptions populated with defaults.
func DefaultTexCorkOptions() TexCorkOptions {
	return TexCorkOptions{
		Width:          DefaultTexCorkWidth,
		Height:         DefaultTexCorkHeight,
		Preset:         DefaultTexCorkPreset,
		Mode:           DefaultTexCorkMode,
		Scale:          DefaultTexCorkScale,
		GrainSize:      DefaultTexCorkGrainSize,
		PoreDepth:      DefaultTexCorkPoreDepth,
		ColorVariation: DefaultTexCorkColorVariation,
		Wear:           DefaultTexCorkWear,
		Seed:           DefaultTexCorkSeed,
	}
}

// TexCorkReport summarizes a generated cork texture or PBR map set.
type TexCorkReport struct {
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
	GrainSize       float64 `json:"grainSize"`
	PoreDepth       float64 `json:"poreDepth"`
	ColorVariation  float64 `json:"colorVariation"`
	Wear            float64 `json:"wear"`
	Seed            int64   `json:"seed"`
	PoreFraction    float64 `json:"poreFraction"`
	MeanHeight      float64 `json:"meanHeight"`
	MeanRoughness   float64 `json:"meanRoughness"`
	MeanAO          float64 `json:"meanAO"`
	MeanLuminance   float64 `json:"meanLuminance"`
	ContrastStdDev  float64 `json:"contrastStdDev"`
}

// TexCorkOutputs holds the primary image and any requested companion PBR maps.
type TexCorkOutputs struct {
	Primary   *image.NRGBA
	Albedo    *image.NRGBA
	Normal    *image.NRGBA
	Roughness *image.NRGBA
	Height    *image.NRGBA
	AO        *image.NRGBA
}

type tcrkParams struct {
	width          int
	height         int
	preset         TexCorkPreset
	mode           TexCorkMode
	scale          float64
	grainSize      float64
	poreDepth      float64
	colorVariation float64
	wear           float64
	seed           int64
}

type tcrkPixel struct {
	albedo    [3]float64
	height    float64
	roughness float64
	ao        float64
	pore      float64
}

// GenerateCork synthesizes a single seamless cork texture for opts.Mode.
func GenerateCork(opts TexCorkOptions) (*image.NRGBA, TexCorkReport, error) {
	out, report, err := tcrkGenerate(opts, false, false, false, false)
	if err != nil {
		return nil, TexCorkReport{}, err
	}
	return out.Primary, report, nil
}

// GenerateCorkSet synthesizes the primary mode image plus any requested companion PBR maps.
func GenerateCorkSet(opts TexCorkOptions, wantNormal, wantRoughness, wantHeight, wantAO bool) (TexCorkOutputs, TexCorkReport, error) {
	return tcrkGenerate(opts, wantNormal, wantRoughness, wantHeight, wantAO)
}

// GenerateCorkFile synthesizes the cork texture (and any companion maps configured via
// opts.OutNormal, opts.OutRoughness, opts.OutHeight, opts.OutAO) and writes them as PNGs.
func GenerateCorkFile(outPath string, opts TexCorkOptions) (TexCorkReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexCorkReport{}, fmt.Errorf("media: output path is required")
	}
	wantNormal := strings.TrimSpace(opts.OutNormal) != ""
	wantRoughness := strings.TrimSpace(opts.OutRoughness) != ""
	wantHeight := strings.TrimSpace(opts.OutHeight) != ""
	wantAO := strings.TrimSpace(opts.OutAO) != ""

	outputs, report, err := tcrkGenerate(opts, wantNormal, wantRoughness, wantHeight, wantAO)
	if err != nil {
		return TexCorkReport{}, err
	}
	if err := tcrkWritePNGPath(outPath, outputs.Primary); err != nil {
		return TexCorkReport{}, err
	}
	report.Output = outPath

	if wantNormal {
		if err := tcrkWritePNGPath(opts.OutNormal, outputs.Normal); err != nil {
			return TexCorkReport{}, err
		}
		report.NormalOutput = opts.OutNormal
	}
	if wantRoughness {
		if err := tcrkWritePNGPath(opts.OutRoughness, outputs.Roughness); err != nil {
			return TexCorkReport{}, err
		}
		report.RoughnessOutput = opts.OutRoughness
	}
	if wantHeight {
		if err := tcrkWritePNGPath(opts.OutHeight, outputs.Height); err != nil {
			return TexCorkReport{}, err
		}
		report.HeightOutput = opts.OutHeight
	}
	if wantAO {
		if err := tcrkWritePNGPath(opts.OutAO, outputs.AO); err != nil {
			return TexCorkReport{}, err
		}
		report.AOOutput = opts.OutAO
	}
	return report, nil
}

func tcrkWritePNGPath(path string, img image.Image) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(path, img)
}

func tcrkResolveParams(opts TexCorkOptions) (tcrkParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexCorkWidth
	}
	if w < MinTexCorkDim || w > MaxTexCorkDim {
		return tcrkParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexCorkDim, MaxTexCorkDim, w)
	}
	h := opts.Height
	if h == 0 {
		h = DefaultTexCorkHeight
	}
	if h < MinTexCorkDim || h > MaxTexCorkDim {
		return tcrkParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexCorkDim, MaxTexCorkDim, h)
	}

	preset := opts.Preset
	if preset == "" {
		preset = DefaultTexCorkPreset
	}
	preset, err := ParseTexCorkPreset(string(preset))
	if err != nil {
		return tcrkParams{}, err
	}

	mode := opts.Mode
	if mode == "" {
		mode = DefaultTexCorkMode
	}
	mode, err = ParseTexCorkMode(string(mode))
	if err != nil {
		return tcrkParams{}, err
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexCorkScale
	}
	if err := tcrkCheckRange("scale", scale, MinTexCorkScale, MaxTexCorkScale); err != nil {
		return tcrkParams{}, err
	}

	grainSize := opts.GrainSize
	if grainSize == 0 {
		grainSize = DefaultTexCorkGrainSize
	}
	if err := tcrkCheckRange("grain-size", grainSize, MinTexCorkGrainSize, MaxTexCorkGrainSize); err != nil {
		return tcrkParams{}, err
	}

	if err := tcrkCheckRange("pore-depth", opts.PoreDepth, MinTexCorkPoreDepth, MaxTexCorkPoreDepth); err != nil {
		return tcrkParams{}, err
	}
	if err := tcrkCheckRange("color-variation", opts.ColorVariation, MinTexCorkColorVariation, MaxTexCorkColorVariation); err != nil {
		return tcrkParams{}, err
	}
	if err := tcrkCheckRange("wear", opts.Wear, MinTexCorkWear, MaxTexCorkWear); err != nil {
		return tcrkParams{}, err
	}

	return tcrkParams{
		width:          w,
		height:         h,
		preset:         preset,
		mode:           mode,
		scale:          scale,
		grainSize:      grainSize,
		poreDepth:      opts.PoreDepth,
		colorVariation: opts.ColorVariation,
		wear:           opts.Wear,
		seed:           opts.Seed,
	}, nil
}

func tcrkCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tcrkGenerate(opts TexCorkOptions, wantNormal, wantRoughness, wantHeight, wantAO bool) (TexCorkOutputs, TexCorkReport, error) {
	p, err := tcrkResolveParams(opts)
	if err != nil {
		return TexCorkOutputs{}, TexCorkReport{}, err
	}

	total := p.width * p.height
	buf := make([]tcrkPixel, total)
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		row := y * p.width
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			buf[row+x] = tcrkEvalPixel(p, u, v)
		}
	}

	// Refine AO with a periodic local cavity term derived from the height field.
	aoOut := make([]float64, total)
	for y := range p.height {
		ym := tcrkMod(y-1, p.height)
		yp := tcrkMod(y+1, p.height)
		ym2 := tcrkMod(y-2, p.height)
		yp2 := tcrkMod(y+2, p.height)
		row := y * p.width
		for x := range p.width {
			xm := tcrkMod(x-1, p.width)
			xp := tcrkMod(x+1, p.width)
			xm2 := tcrkMod(x-2, p.width)
			xp2 := tcrkMod(x+2, p.width)

			h0 := buf[row+x].height
			avg1 := 0.25 * (buf[row+xm].height + buf[row+xp].height + buf[ym*p.width+x].height + buf[yp*p.width+x].height)
			avg2 := 0.25 * (buf[row+xm2].height + buf[row+xp2].height + buf[ym2*p.width+x].height + buf[yp2*p.width+x].height)
			cavity := math.Max(0, (0.6*avg1+0.4*avg2)-h0)
			cavityAO := tcrkClamp01(1.0 - cavity*2.4)
			aoOut[row+x] = tcrkClamp01(buf[row+x].ao * (0.72 + 0.28*cavityAO))
		}
	}

	rect := image.Rect(0, 0, p.width, p.height)
	needAlbedo := p.mode == TexCorkAlbedo
	needNormal := wantNormal || p.mode == TexCorkNormal
	needRoughness := wantRoughness || p.mode == TexCorkRoughness
	needHeight := wantHeight || p.mode == TexCorkHeight
	needAO := wantAO || p.mode == TexCorkAO

	var albedoImg, normalImg, roughImg, heightImg, aoImg *image.NRGBA
	if needAlbedo {
		albedoImg = image.NewNRGBA(rect)
	}
	if needNormal {
		normalImg = image.NewNRGBA(rect)
	}
	if needRoughness {
		roughImg = image.NewNRGBA(rect)
	}
	if needHeight {
		heightImg = image.NewNRGBA(rect)
	}
	if needAO {
		aoImg = image.NewNRGBA(rect)
	}

	normStrength := tcrkNormalStrength(p)

	var poreSum, heightSum, roughSum, aoSum float64
	for y := range p.height {
		ym := tcrkMod(y-1, p.height)
		yp := tcrkMod(y+1, p.height)
		row := y * p.width
		for x := range p.width {
			idx := row + x
			px := buf[idx]
			aoVal := aoOut[idx]

			poreSum += px.pore
			heightSum += px.height
			roughSum += px.roughness
			aoSum += aoVal

			o := y*p.width*4 + x*4
			if albedoImg != nil {
				albedoImg.Pix[o+0] = tcrkQuantizeU8(px.albedo[0])
				albedoImg.Pix[o+1] = tcrkQuantizeU8(px.albedo[1])
				albedoImg.Pix[o+2] = tcrkQuantizeU8(px.albedo[2])
				albedoImg.Pix[o+3] = 255
			}
			if normalImg != nil {
				xm := tcrkMod(x-1, p.width)
				xp := tcrkMod(x+1, p.width)
				hTL := buf[ym*p.width+xm].height
				hTC := buf[ym*p.width+x].height
				hTR := buf[ym*p.width+xp].height
				hML := buf[row+xm].height
				hMR := buf[row+xp].height
				hBL := buf[yp*p.width+xm].height
				hBC := buf[yp*p.width+x].height
				hBR := buf[yp*p.width+xp].height

				dhx := ((hTR + 2.0*hMR + hBR) - (hTL + 2.0*hML + hBL)) * 0.25
				dhy := ((hBL + 2.0*hBC + hBR) - (hTL + 2.0*hTC + hTR)) * 0.25

				nx := -dhx * normStrength
				ny := dhy * normStrength
				nz := 1.0
				invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
				nx *= invLen
				ny *= invLen
				nz *= invLen

				normalImg.Pix[o+0] = tcrkQuantizeU8(nx*0.5 + 0.5)
				normalImg.Pix[o+1] = tcrkQuantizeU8(ny*0.5 + 0.5)
				normalImg.Pix[o+2] = tcrkQuantizeU8(nz*0.5 + 0.5)
				normalImg.Pix[o+3] = 255
			}
			if roughImg != nil {
				rv := tcrkQuantizeU8(px.roughness)
				roughImg.Pix[o+0] = rv
				roughImg.Pix[o+1] = rv
				roughImg.Pix[o+2] = rv
				roughImg.Pix[o+3] = 255
			}
			if heightImg != nil {
				hv := tcrkQuantizeU8(px.height)
				heightImg.Pix[o+0] = hv
				heightImg.Pix[o+1] = hv
				heightImg.Pix[o+2] = hv
				heightImg.Pix[o+3] = 255
			}
			if aoImg != nil {
				av := tcrkQuantizeU8(aoVal)
				aoImg.Pix[o+0] = av
				aoImg.Pix[o+1] = av
				aoImg.Pix[o+2] = av
				aoImg.Pix[o+3] = 255
			}
		}
	}

	var primary *image.NRGBA
	switch p.mode {
	case TexCorkNormal:
		primary = normalImg
	case TexCorkRoughness:
		primary = roughImg
	case TexCorkHeight:
		primary = heightImg
	case TexCorkAO:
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
	n := float64(total)
	meanLuma := lumaSum / n
	variance := math.Max(0, lumaSqSum/n-meanLuma*meanLuma)

	report := TexCorkReport{
		Width:          p.width,
		Height:         p.height,
		Preset:         string(p.preset),
		Mode:           string(p.mode),
		Scale:          tcrkRound6(p.scale),
		GrainSize:      tcrkRound6(p.grainSize),
		PoreDepth:      tcrkRound6(p.poreDepth),
		ColorVariation: tcrkRound6(p.colorVariation),
		Wear:           tcrkRound6(p.wear),
		Seed:           p.seed,
		PoreFraction:   tcrkRound6(poreSum / n),
		MeanHeight:     tcrkRound6(heightSum / n),
		MeanRoughness:  tcrkRound6(roughSum / n),
		MeanAO:         tcrkRound6(aoSum / n),
		MeanLuminance:  tcrkRound6(meanLuma),
		ContrastStdDev: tcrkRound6(math.Sqrt(variance)),
	}

	outputs := TexCorkOutputs{
		Primary: primary,
		Albedo:  albedoImg,
	}
	if wantNormal {
		outputs.Normal = normalImg
	}
	if wantRoughness {
		outputs.Roughness = roughImg
	}
	if wantHeight {
		outputs.Height = heightImg
	}
	if wantAO {
		outputs.AO = aoImg
	}
	return outputs, report, nil
}

func tcrkNormalStrength(p tcrkParams) float64 {
	base := 3.0
	switch p.preset {
	case TexCorkNatural:
		base = 2.2
	case TexCorkRaw:
		base = 4.6
	case TexCorkSmoked:
		base = 3.4
	case TexCorkTiled:
		base = 3.6
	}
	return base * (0.65 + 0.70*p.poreDepth)
}

func tcrkEvalPixel(p tcrkParams, u, v float64) tcrkPixel {
	switch p.preset {
	case TexCorkNatural:
		return tcrkEvalNatural(p, u, v)
	case TexCorkSmoked:
		return tcrkEvalSmoked(p, u, v)
	case TexCorkRaw:
		return tcrkEvalRaw(p, u, v)
	case TexCorkTiled:
		return tcrkEvalTiled(p, u, v)
	default:
		return tcrkEvalBoard(p, u, v)
	}
}

// tcrkEvalBoard synthesizes classic tan pressed-granule office bulletin-board cork
// with multi-tone angular cork chips, dark binder crevices, and subtle pin-hole marks.
func tcrkEvalBoard(p tcrkParams, u, v float64) tcrkPixel {
	cells := tcrkFreq(18.0*p.scale/p.grainSize, 4, 96)
	fineCells := tcrkFreq(float64(cells)*2.0, 8, 160)
	warpFreq := tcrkFreq(6.0*p.scale, 2, 48)

	// Organic fracture warp so pressed cork chips have ragged natural edges.
	wu := u + 0.018*(tcrkPeriodicFBM(u, v, warpFreq, warpFreq, 3, p.seed+101)-0.5)
	wv := v + 0.018*(tcrkPeriodicFBM(u, v, warpFreq, warpFreq, 3, p.seed+137)-0.5)

	_, _, edge1, id1 := tcrkPeriodicVoronoi(wu, wv, cells, cells, 0.88, p.seed+211)
	_, _, edge2, id2 := tcrkPeriodicVoronoi(wu+0.007, wv-0.005, fineCells, fineCells, 0.90, p.seed+251)

	// Binder crevices between pressed cork granules.
	creviceWidth := 0.065 + 0.095*p.poreDepth
	crevice1 := 1.0 - tcrkSmoothstep(0.012, creviceWidth, edge1)
	crevice2 := (1.0 - tcrkSmoothstep(0.008, creviceWidth*0.75, edge2)) * 0.45
	crevice := tcrkClamp01(math.Max(crevice1, crevice2*crevice1+crevice2*0.35))

	// Per-granule internal fibrous micro-grain and tone.
	chipTone := tcrkHashFloat(id1)
	chipWarmth := tcrkHashFloat(tcrkHashU64(id1 ^ 0x517cc1b727220a95))
	chipHeight := (tcrkHashFloat(tcrkHashU64(id1^0x94d049bb133111eb)) - 0.5) * 0.16
	subTone := tcrkHashFloat(id2)

	fiberFreq := tcrkFreq(36.0*p.scale/math.Sqrt(p.grainSize), 8, 192)
	fiber := tcrkPeriodicFBM(u, v, fiberFreq, fiberFreq, 3, p.seed+307)
	speck := tcrkPeriodicNoise(u, v, tcrkFreq(96.0*p.scale, 16, 256), tcrkFreq(96.0*p.scale, 16, 256), p.seed+349)

	// Sparse push-pin holes & scuff wear on bulletin boards.
	pinHole := 0.0
	if p.wear > 0.001 {
		pinCells := tcrkFreq(5.0*p.scale, 2, 24)
		pd1, _, _, pid := tcrkPeriodicVoronoi(u, v, pinCells, pinCells, 0.82, p.seed+401)
		if tcrkHashFloat(pid) < 0.22+0.48*p.wear {
			pinRad := 0.055 + 0.035*tcrkHashFloat(tcrkHashU64(pid^0x243f6a8885a308d3))
			pinHole = (1.0 - tcrkSmoothstep(pinRad*0.35, pinRad, pd1)) * (0.45 + 0.55*p.wear)
		}
	}
	scuff := tcrkPeriodicFBM(u, v, tcrkFreq(5.0*p.scale, 2, 32), tcrkFreq(5.0*p.scale, 2, 32), 3, p.seed+443)
	wearFade := tcrkSmoothstep(0.55, 0.88, scuff) * p.wear * 0.35

	// Height combines raised chips, fibrous micro-relief, recessed binder crevices, and pin holes.
	height := 0.68 + chipHeight + 0.08*(fiber-0.5) + 0.03*(speck-0.5)
	height -= (0.28 + 0.34*p.poreDepth) * crevice
	height -= 0.42 * pinHole
	height = tcrkClamp01(height)

	// Warm pressed cork palette: pale buff, classic honey tan, toasted amber, dark binder umber.
	paleBuff := [3]float64{0.85, 0.70, 0.50}
	classicTan := [3]float64{0.75, 0.56, 0.36}
	toastedAmber := [3]float64{0.58, 0.39, 0.23}
	binderCol := [3]float64{0.25, 0.16, 0.09}

	toneParam := 0.5 + (chipTone-0.5)*(0.25+0.95*p.colorVariation) + (subTone-0.5)*0.12*p.colorVariation
	toneParam = tcrkClamp01(toneParam)
	var chipCol [3]float64
	if toneParam < 0.5 {
		chipCol = tcrkMixRGB(toastedAmber, classicTan, toneParam*2.0)
	} else {
		chipCol = tcrkMixRGB(classicTan, paleBuff, (toneParam-0.5)*2.0)
	}
	// Subtle reddish/ochre tint variation per chip.
	warmShift := (chipWarmth - 0.5) * 0.08 * p.colorVariation
	chipCol[0] += warmShift
	chipCol[2] -= warmShift * 0.6
	chipCol = tcrkScaleScalarRGB(chipCol, 0.90+0.18*fiber+0.06*(speck-0.5))

	// Dusty wear lifts worn patches slightly toward pale chalky tan.
	chipCol = tcrkMixRGB(chipCol, [3]float64{0.82, 0.72, 0.58}, wearFade)

	albedo := tcrkMixRGB(chipCol, binderCol, crevice*(0.55+0.35*p.poreDepth))
	albedo = tcrkMixRGB(albedo, [3]float64{0.11, 0.07, 0.04}, pinHole*0.88)

	ao := tcrkClamp01(1.0 - (0.30+0.38*p.poreDepth)*crevice - 0.65*pinHole)
	albedo = tcrkScaleScalarRGB(albedo, 0.78+0.22*ao)

	roughness := tcrkClamp01(0.79 + 0.07*(1.0-fiber) + 0.13*crevice + 0.10*pinHole - 0.05*wearFade)
	pore := tcrkClamp01(math.Max(crevice*(0.6+0.4*p.poreDepth), pinHole))

	return tcrkPixel{
		albedo:    tcrkClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
		pore:      pore,
	}
}

// tcrkEvalNatural synthesizes fine-grained warm golden wine-stopper cork
// with elongated dark lenticel pores and soft velvety roughness.
func tcrkEvalNatural(p tcrkParams, u, v float64) tcrkPixel {
	// Subtle natural growth bands running gently across the cork cylinder.
	bandFreq := tcrkFreq(6.0*p.scale, 2, 32)
	bandWarp := 0.045 * (tcrkPeriodicFBM(u, v, tcrkFreq(3.0*p.scale, 2, 24), tcrkFreq(3.0*p.scale, 2, 24), 3, p.seed+503) - 0.5)
	band := 0.5 + 0.5*math.Sin(2.0*math.Pi*(v*float64(bandFreq)+bandWarp*float64(bandFreq)))

	// Fine cellular suberin texture.
	cellFreq := tcrkFreq(44.0*p.scale/p.grainSize, 10, 220)
	suberin := tcrkPeriodicFBM(u, v, cellFreq, cellFreq, 4, p.seed+521)
	microCell := tcrkPeriodicNoise(u, v, tcrkFreq(110.0*p.scale, 24, 256), tcrkFreq(110.0*p.scale, 24, 256), p.seed+547)

	// Elongated lenticel pores stretched horizontally along U (classic wine-stopper channels).
	lentX := tcrkFreq(7.0*p.scale/math.Sqrt(p.grainSize), 2, 40)
	lentY := tcrkFreq(24.0*p.scale/p.grainSize, 6, 128)
	lwu := u + 0.015*(tcrkPeriodicFBM(u, v, tcrkFreq(5.0*p.scale, 2, 32), tcrkFreq(5.0*p.scale, 2, 32), 2, p.seed+563)-0.5)
	lwv := v + 0.012*(tcrkPeriodicFBM(u, v, tcrkFreq(5.0*p.scale, 2, 32), tcrkFreq(5.0*p.scale, 2, 32), 2, p.seed+577)-0.5)

	d1, _, _, lid := tcrkPeriodicVoronoi(lwu, lwv, lentX, lentY, 0.86, p.seed+593)
	lentActive := tcrkHashFloat(lid)
	lentThreshold := 0.30 + 0.34*p.poreDepth
	lenticel := 0.0
	if lentActive < lentThreshold {
		rad := 0.16 + 0.18*tcrkHashFloat(tcrkHashU64(lid^0x9e3779b97f4a7c15))
		// Irregular ragged edges on lenticel pit.
		jagged := (suberin - 0.5) * 0.08
		lenticel = 1.0 - tcrkSmoothstep(rad*0.25, rad+jagged, d1)
		lenticel *= 0.45 + 0.55*p.poreDepth
	}

	// Secondary fine pin-prick pores.
	p2X := tcrkFreq(18.0*p.scale/p.grainSize, 4, 80)
	p2Y := tcrkFreq(40.0*p.scale/p.grainSize, 8, 160)
	d2, _, _, lid2 := tcrkPeriodicVoronoi(lwu+0.011, lwv+0.007, p2X, p2Y, 0.85, p.seed+613)
	finePore := 0.0
	if tcrkHashFloat(lid2) < 0.18+0.25*p.poreDepth {
		finePore = (1.0 - tcrkSmoothstep(0.05, 0.18, d2)) * (0.35 + 0.50*p.poreDepth)
	}
	pore := tcrkClamp01(math.Max(lenticel, finePore*0.78))

	// Subtle handling stain / corkscrew wear.
	stainField := tcrkPeriodicFBM(u, v, tcrkFreq(3.0*p.scale, 2, 24), tcrkFreq(3.0*p.scale, 2, 24), 3, p.seed+641)
	stain := tcrkSmoothstep(0.52, 0.86, stainField) * p.wear

	height := 0.76 + 0.05*(band-0.5) + 0.07*(suberin-0.5) + 0.025*(microCell-0.5)
	height -= (0.34 + 0.38*p.poreDepth) * pore
	height = tcrkClamp01(height)

	// Warm golden wine-stopper palette.
	goldLight := [3]float64{0.87, 0.74, 0.54}
	goldMid := [3]float64{0.78, 0.62, 0.41}
	amberBand := [3]float64{0.68, 0.50, 0.31}
	lentCol := [3]float64{0.27, 0.16, 0.09}
	stainCol := [3]float64{0.50, 0.30, 0.22}

	varMix := tcrkClamp01(0.5 + (band-0.5)*(0.35+0.65*p.colorVariation) + (suberin-0.5)*0.40*p.colorVariation)
	bodyCol := tcrkMixRGB(amberBand, goldLight, varMix)
	bodyCol = tcrkMixRGB(bodyCol, goldMid, 0.25)
	bodyCol = tcrkScaleScalarRGB(bodyCol, 0.93+0.12*suberin+0.04*(microCell-0.5))
	bodyCol = tcrkMixRGB(bodyCol, stainCol, stain*0.35)

	albedo := tcrkMixRGB(bodyCol, lentCol, pore*(0.65+0.30*p.poreDepth))
	ao := tcrkClamp01(1.0 - (0.35+0.42*p.poreDepth)*pore)
	albedo = tcrkScaleScalarRGB(albedo, 0.80+0.20*ao)

	// Soft velvety matte stopper body (~0.68-0.75) vs rough porous lenticels (~0.92).
	roughness := tcrkClamp01(0.68 + 0.07*(1.0-suberin) + 0.22*pore + 0.04*stain)

	return tcrkPixel{
		albedo:    tcrkClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
		pore:      pore,
	}
}

// tcrkEvalSmoked synthesizes rich roasted espresso-brown architectural acoustic cork
// with high-contrast toasted granules and deep dark pores.
func tcrkEvalSmoked(p tcrkParams, u, v float64) tcrkPixel {
	cells := tcrkFreq(14.0*p.scale/p.grainSize, 4, 84)
	fineCells := tcrkFreq(float64(cells)*2.0, 8, 160)
	warpFreq := tcrkFreq(5.0*p.scale, 2, 40)

	wu := u + 0.022*(tcrkPeriodicFBM(u, v, warpFreq, warpFreq, 3, p.seed+701)-0.5)
	wv := v + 0.022*(tcrkPeriodicFBM(u, v, warpFreq, warpFreq, 3, p.seed+727)-0.5)

	_, _, edge1, id1 := tcrkPeriodicVoronoi(wu, wv, cells, cells, 0.90, p.seed+751)
	_, _, edge2, id2 := tcrkPeriodicVoronoi(wu-0.008, wv+0.006, fineCells, fineCells, 0.88, p.seed+773)

	gapW := 0.075 + 0.11*p.poreDepth
	crevice1 := 1.0 - tcrkSmoothstep(0.015, gapW, edge1)
	crevice2 := (1.0 - tcrkSmoothstep(0.010, gapW*0.75, edge2)) * 0.55
	pore := tcrkClamp01(math.Max(crevice1, crevice2*0.65))

	// Acoustic micro-pits inside roasted granules.
	fiberFreq := tcrkFreq(32.0*p.scale/math.Sqrt(p.grainSize), 8, 180)
	fiber := tcrkPeriodicFBM(u, v, fiberFreq, fiberFreq, 3, p.seed+797)
	charPit := tcrkSmoothstep(0.68, 0.92, 1.0-fiber) * (0.35 + 0.65*p.poreDepth)

	chipTone := tcrkHashFloat(id1)
	chipAlt := tcrkHashFloat(id2)
	chipElev := (tcrkHashFloat(tcrkHashU64(id1^0xbf58476d1ce4e5b9)) - 0.5) * 0.22

	// High-contrast roasted espresso palette.
	charDark := [3]float64{0.12, 0.07, 0.04}
	espresso := [3]float64{0.23, 0.14, 0.09}
	roastedUmber := [3]float64{0.42, 0.27, 0.16}
	caramelHighlight := [3]float64{0.56, 0.38, 0.23}
	creviceCol := [3]float64{0.07, 0.04, 0.025}

	// Stretch contrast strongly for smoked acoustic cork.
	tVal := tcrkSmoothstep(0.12, 0.88, chipTone)
	tVal = tcrkClamp01(0.45 + (tVal-0.45)*(0.35+0.95*p.colorVariation) + (chipAlt-0.5)*0.15*p.colorVariation)
	var chipCol [3]float64
	switch {
	case tVal < 0.35:
		chipCol = tcrkMixRGB(charDark, espresso, tVal/0.35)
	case tVal < 0.78:
		chipCol = tcrkMixRGB(espresso, roastedUmber, (tVal-0.35)/0.43)
	default:
		chipCol = tcrkMixRGB(roastedUmber, caramelHighlight, (tVal-0.78)/0.22)
	}
	chipCol = tcrkScaleScalarRGB(chipCol, 0.86+0.24*fiber)

	// Wear burnishes high granule edges slightly lighter/warmer.
	edgeWear := tcrkSmoothstep(0.06, 0.16, edge1) * (1.0 - tcrkSmoothstep(0.16, 0.28, edge1)) * p.wear
	chipCol = tcrkMixRGB(chipCol, caramelHighlight, edgeWear*0.42)

	totalPore := tcrkClamp01(math.Max(pore, charPit*0.65))
	height := 0.66 + chipElev + 0.09*(fiber-0.5) - (0.34+0.36*p.poreDepth)*totalPore
	height = tcrkClamp01(height)

	albedo := tcrkMixRGB(chipCol, creviceCol, totalPore*(0.65+0.30*p.poreDepth))
	ao := tcrkClamp01(1.0 - (0.36+0.44*p.poreDepth)*totalPore)
	albedo = tcrkScaleScalarRGB(albedo, 0.74+0.26*ao)

	roughness := tcrkClamp01(0.82 + 0.08*(1.0-fiber) + 0.11*totalPore - 0.08*edgeWear)

	return tcrkPixel{
		albedo:    tcrkClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
		pore:      totalPore,
	}
}

// tcrkEvalRaw synthesizes a rugged thick cork-oak bark sheet with deep fissures
// and dusty lichen-tan ridges.
func tcrkEvalRaw(p tcrkParams, u, v float64) tcrkPixel {
	// Vertically elongated bark plates separated by deep gnarled fissures.
	plateX := tcrkFreq(8.0*p.scale/p.grainSize, 3, 48)
	plateY := tcrkFreq(3.0*p.scale/p.grainSize, 2, 24)
	warpFreq := tcrkFreq(4.0*p.scale, 2, 32)

	wu := u + 0.042*(tcrkPeriodicFBM(u, v, warpFreq, warpFreq, 3, p.seed+809)-0.5)
	wv := v + 0.032*(tcrkPeriodicFBM(u, v, warpFreq, warpFreq, 3, p.seed+823)-0.5)

	_, _, edge1, id1 := tcrkPeriodicVoronoi(wu, wv, plateX, plateY, 0.85, p.seed+853)
	_, _, edge2, _ := tcrkPeriodicVoronoi(wu+0.015, wv-0.01, plateX*2, plateY*2, 0.88, p.seed+877)

	fissureW := 0.075 + 0.13*p.poreDepth
	mainFissure := 1.0 - tcrkSmoothstep(0.015, fissureW, edge1)
	subCrack := (1.0 - tcrkSmoothstep(0.01, fissureW*0.65, edge2)) * 0.55
	fissure := tcrkClamp01(math.Max(mainFissure, subCrack))

	// Craggy bark ridge relief & flaky outer crust.
	ridge := tcrkPeriodicRidgedFBM(wu, wv, tcrkFreq(10.0*p.scale, 3, 64), tcrkFreq(5.0*p.scale, 2, 32), 4, p.seed+907)
	grit := tcrkPeriodicFBM(u, v, tcrkFreq(32.0*p.scale, 8, 160), tcrkFreq(32.0*p.scale, 8, 160), 3, p.seed+929)
	lichenField := tcrkPeriodicFBM(u, v, tcrkFreq(6.0*p.scale, 2, 40), tcrkFreq(6.0*p.scale, 2, 40), 3, p.seed+947)

	plateElev := (tcrkHashFloat(id1) - 0.5) * 0.18
	plateTone := tcrkHashFloat(tcrkHashU64(id1 ^ 0x517cc1b727220a95))

	height := 0.62 + plateElev + 0.20*(ridge-0.5) + 0.08*(grit-0.5)
	height -= (0.38 + 0.42*p.poreDepth) * fissure
	height = tcrkClamp01(height)

	// Raw cork-oak bark palette: dusty lichen-tan outer ridges, warm reddish cork inner bark, deep fissure umber.
	innerBark := [3]float64{0.47, 0.30, 0.18}
	rawCork := [3]float64{0.62, 0.48, 0.33}
	dustyRidge := [3]float64{0.74, 0.66, 0.53}
	lichenTint := [3]float64{0.69, 0.68, 0.57}
	fissureCol := [3]float64{0.16, 0.10, 0.06}

	baseTone := tcrkClamp01(0.45 + (plateTone-0.5)*(0.35+0.85*p.colorVariation) + 0.25*(ridge-0.5))
	barkCol := tcrkMixRGB(innerBark, rawCork, baseTone)
	// Raised outer bark ridges collect dusty pale weathering.
	ridgeDust := tcrkSmoothstep(0.50, 0.85, height) * (0.40 + 0.50*p.wear)
	barkCol = tcrkMixRGB(barkCol, dustyRidge, ridgeDust)
	// Dusty pale lichen patches on exposed weathered ridges.
	lichenMask := tcrkSmoothstep(0.58, 0.84, lichenField) * tcrkSmoothstep(0.45, 0.72, height) * (0.25 + 0.65*p.wear)
	barkCol = tcrkMixRGB(barkCol, lichenTint, lichenMask*0.55)
	barkCol = tcrkScaleScalarRGB(barkCol, 0.88+0.20*grit)

	albedo := tcrkMixRGB(barkCol, fissureCol, fissure*(0.65+0.30*p.poreDepth))
	ao := tcrkClamp01(1.0 - (0.42+0.44*p.poreDepth)*fissure - 0.14*(1.0-ridge))
	albedo = tcrkScaleScalarRGB(albedo, 0.74+0.26*ao)

	roughness := tcrkClamp01(0.85 + 0.08*(1.0-ridge) + 0.08*fissure + 0.04*lichenMask)

	return tcrkPixel{
		albedo:    tcrkClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
		pore:      fissure,
	}
}

// tcrkEvalTiled synthesizes modern chamfered hexagonal acoustic cork wall tiles
// with per-tile granule rotation, subtle elevation/tonal variation, and crisp shadow joints.
func tcrkEvalTiled(p tcrkParams, u, v float64) tcrkPixel {
	// Strictly periodic hexagonal lattice in [0, 1)^2:
	// nx columns along U, ny (always even) staggered rows along V.
	nx := tcrkFreq(4.0*p.scale, 2, 24)
	ny := max(2, 2*int(math.Round(float64(nx)/math.Sqrt(3.0))))

	sx := u * float64(nx)
	syScale := math.Sqrt(3.0) * 0.5
	sy := v * float64(ny) * syScale

	rowEst := int(math.Round(v * float64(ny)))
	colEst := int(math.Round(sx))

	d1 := 1e9
	d2 := 1e9
	var bestRX, bestRY float64
	var tileID uint64

	for dr := -2; dr <= 2; dr++ {
		rRaw := rowEst + dr
		rWrap := tcrkMod(rRaw, ny)
		rowShift := 0.5 * float64(rWrap&1)
		cy := float64(rRaw) * syScale
		for dc := -2; dc <= 2; dc++ {
			cRaw := colEst + dc
			cWrap := tcrkMod(cRaw, nx)
			cx := float64(cRaw) + rowShift
			rx := sx - cx
			ry := sy - cy
			d := math.Hypot(rx, ry)
			if d < d1 {
				d2 = d1
				d1 = d
				bestRX = rx
				bestRY = ry
				tileID = tcrkHash2D(cWrap, rWrap, p.seed+1009)
			} else if d < d2 {
				d2 = d
			}
		}
	}

	// Exact perpendicular distance to nearest hexagonal seam in tile-width units.
	edgeDist := 0.5 * (d2 - d1)

	// Grout gap and chamfered bevel on each acoustic hex tile.
	gapHalf := 0.018 + 0.016*p.poreDepth
	chamferW := 0.048 + 0.025*p.poreDepth
	seamMask := tcrkSmoothstep(gapHalf, gapHalf+chamferW, edgeDist)
	inGroove := 1.0 - tcrkSmoothstep(gapHalf*0.7, gapHalf*1.45, edgeDist)

	// Per-tile deterministic properties: granule rotation angle, tone, and subtle thickness offset.
	angle := tcrkHashFloat(tileID) * 2.0 * math.Pi
	cosA := math.Cos(angle)
	sinA := math.Sin(angle)
	tileTone := tcrkHashFloat(tcrkHashU64(tileID ^ 0x9e3779b97f4a7c15))
	tileElev := (tcrkHashFloat(tcrkHashU64(tileID^0xbf58476d1ce4e5b9)) - 0.5) * 0.09
	tileOffX := tcrkHashFloat(tcrkHashU64(tileID^0x243f6a8885a308d3)) * 37.0
	tileOffY := tcrkHashFloat(tcrkHashU64(tileID^0x94d049bb133111eb)) * 37.0

	// Rotate local tile coordinates so each hex tile has its own cork granule orientation.
	// Because (bestRX, bestRY) and tileID are invariant across texture wrap boundaries,
	// evaluating non-periodic local Voronoi/FBM in rotated tile space is 100% seamless!
	granuleScale := 5.5 / p.grainSize
	lx := (bestRX*cosA-bestRY*sinA)*granuleScale + tileOffX
	ly := (bestRX*sinA+bestRY*cosA)*granuleScale + tileOffY

	// Subtle local warp for organic cork chips inside each tile.
	lwx := lx + 0.16*(tcrkLocalFBM(lx*0.45, ly*0.45, 2, p.seed+1031)-0.5)
	lwy := ly + 0.16*(tcrkLocalFBM(lx*0.45+13.7, ly*0.45-7.3, 2, p.seed+1049)-0.5)

	_, _, chipEdge, chipID := tcrkLocalVoronoi(lwx, lwy, 0.88, p.seed+1069)
	chipTone := tcrkHashFloat(chipID)
	chipCrevice := (1.0 - tcrkSmoothstep(0.015, 0.08+0.09*p.poreDepth, chipEdge)) * (0.55 + 0.45*p.poreDepth)
	fiber := tcrkLocalFBM(lx*2.4, ly*2.4, 3, p.seed+1091)

	// Chamfer edge wear: light scuffing along raised bevel rims.
	chamferBand := tcrkSmoothstep(gapHalf, gapHalf+chamferW*0.6, edgeDist) * (1.0 - tcrkSmoothstep(gapHalf+chamferW*0.6, gapHalf+chamferW*1.6, edgeDist))
	edgeWear := chamferBand * p.wear * (0.45 + 0.55*fiber)

	// Height: recessed shadow joint, beveled chamfer ramp, flat tile face with cork granules.
	tileFaceH := 0.78 + tileElev + 0.06*(fiber-0.5) - (0.16+0.20*p.poreDepth)*chipCrevice
	grooveH := 0.12 + 0.04*(fiber-0.5)
	height := tcrkClamp01(tcrkMix(grooveH, tileFaceH, seamMask))

	// Architectural cork tile palette: warm honey-tan tiles with per-tile tonal variation.
	tileDark := [3]float64{0.56, 0.39, 0.24}
	tileMid := [3]float64{0.73, 0.56, 0.38}
	tileLight := [3]float64{0.84, 0.70, 0.52}
	binderCol := [3]float64{0.26, 0.17, 0.10}
	grooveCol := [3]float64{0.14, 0.09, 0.05}

	tileShift := (tileTone - 0.5) * (0.30 + 0.70*p.colorVariation)
	chipMix := tcrkClamp01(0.5 + tileShift + (chipTone-0.5)*(0.25+0.55*p.colorVariation))
	var corkCol [3]float64
	if chipMix < 0.5 {
		corkCol = tcrkMixRGB(tileDark, tileMid, chipMix*2.0)
	} else {
		corkCol = tcrkMixRGB(tileMid, tileLight, (chipMix-0.5)*2.0)
	}
	corkCol = tcrkScaleScalarRGB(corkCol, 0.91+0.16*fiber)
	corkCol = tcrkMixRGB(corkCol, binderCol, chipCrevice*0.58)
	corkCol = tcrkMixRGB(corkCol, [3]float64{0.86, 0.76, 0.62}, edgeWear*0.42)

	albedo := tcrkMixRGB(grooveCol, corkCol, seamMask)
	ao := tcrkClamp01(1.0 - 0.68*inGroove - 0.22*(1.0-seamMask) - (0.24+0.26*p.poreDepth)*chipCrevice*seamMask)
	albedo = tcrkScaleScalarRGB(albedo, 0.80+0.20*ao)

	roughness := tcrkClamp01(tcrkMix(0.93, 0.76+0.07*(1.0-fiber)+0.12*chipCrevice-0.06*edgeWear, seamMask))
	pore := tcrkClamp01(math.Max(inGroove, chipCrevice*seamMask*0.85))

	return tcrkPixel{
		albedo:    tcrkClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
		pore:      pore,
	}
}

// --- Strictly periodic noise & Voronoi primitives ---

func tcrkFreq(v float64, lo, hi int) int {
	n := int(math.Round(v))
	if n < lo {
		return lo
	}
	if n > hi {
		return hi
	}
	return n
}

func tcrkPeriodicNoise(u, v float64, freqX, freqY int, seed int64) float64 {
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

	x0 := tcrkMod(ix, freqX)
	x1 := tcrkMod(ix+1, freqX)
	y0 := tcrkMod(iy, freqY)
	y1 := tcrkMod(iy+1, freqY)

	n00 := tcrkHashFloat(tcrkHash2D(x0, y0, seed))
	n10 := tcrkHashFloat(tcrkHash2D(x1, y0, seed))
	n01 := tcrkHashFloat(tcrkHash2D(x0, y1, seed))
	n11 := tcrkHashFloat(tcrkHash2D(x1, y1, seed))

	nx0 := n00 + (n10-n00)*ux
	nx1 := n01 + (n11-n01)*ux
	return nx0 + (nx1-nx0)*uy
}

func tcrkPeriodicFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := freqX, freqY
	for i := range octaves {
		sum += amp * tcrkPeriodicNoise(u, v, fx, fy, seed+int64(i)*97)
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

func tcrkPeriodicRidgedFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := freqX, freqY
	for i := range octaves {
		n := tcrkPeriodicNoise(u, v, fx, fy, seed+int64(i)*131)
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

func tcrkPeriodicVoronoi(u, v float64, cellsX, cellsY int, jitter float64, seed int64) (d1, d2, edgeDist float64, cellID uint64) {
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
			nx := tcrkMod(cx+dx, cellsX)
			ny := tcrkMod(cy+dy, cellsY)
			h1 := tcrkHash2D(nx, ny, seed)
			h2 := tcrkHash2D(nx, ny, seed+199)
			ox := 0.5 + (tcrkHashFloat(h1)-0.5)*jitter
			oy := 0.5 + (tcrkHashFloat(h2)-0.5)*jitter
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

// --- Local-space noise & Voronoi for rotated per-tile cork granules ---

func tcrkLocalNoise(x, y float64, seed int64) float64 {
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	tx := x - float64(ix)
	ty := y - float64(iy)

	ux := tx * tx * tx * (tx*(tx*6.0-15.0) + 10.0)
	uy := ty * ty * ty * (ty*(ty*6.0-15.0) + 10.0)

	n00 := tcrkHashFloat(tcrkHash2D(ix, iy, seed))
	n10 := tcrkHashFloat(tcrkHash2D(ix+1, iy, seed))
	n01 := tcrkHashFloat(tcrkHash2D(ix, iy+1, seed))
	n11 := tcrkHashFloat(tcrkHash2D(ix+1, iy+1, seed))

	nx0 := n00 + (n10-n00)*ux
	nx1 := n01 + (n11-n01)*ux
	return nx0 + (nx1-nx0)*uy
}

func tcrkLocalFBM(x, y float64, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	freq := 1.0
	for i := range octaves {
		sum += amp * tcrkLocalNoise(x*freq, y*freq, seed+int64(i)*107)
		ampSum += amp
		amp *= 0.5
		freq *= 2.0
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tcrkLocalVoronoi(x, y, jitter float64, seed int64) (d1, d2, edgeDist float64, cellID uint64) {
	cx := int(math.Floor(x))
	cy := int(math.Floor(y))
	d1 = 1e9
	d2 = 1e9
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			nx := cx + dx
			ny := cy + dy
			h1 := tcrkHash2D(nx, ny, seed)
			h2 := tcrkHash2D(nx, ny, seed+223)
			ox := 0.5 + (tcrkHashFloat(h1)-0.5)*jitter
			oy := 0.5 + (tcrkHashFloat(h2)-0.5)*jitter
			rx := float64(nx) + ox - x
			ry := float64(ny) + oy - y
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

func tcrkHash2D(x, y int, seed int64) uint64 {
	h := uint64(seed) ^ 0x6a09e667f3bcc908
	h ^= uint64(int64(x)) * 0x9e3779b97f4a7c15
	h = tcrkHashU64(h)
	h ^= uint64(int64(y)) * 0xbf58476d1ce4e5b9
	return tcrkHashU64(h)
}

func tcrkHashU64(x uint64) uint64 {
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	return x
}

func tcrkHashFloat(h uint64) float64 {
	return float64(h&0xffffff) / float64(0x1000000)
}

func tcrkMod(a, n int) int {
	m := a % n
	if m < 0 {
		m += n
	}
	return m
}

func tcrkSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := tcrkClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tcrkMix(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcrkMixRGB(a, b [3]float64, t float64) [3]float64 {
	t = tcrkClamp01(t)
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tcrkScaleScalarRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{c[0] * s, c[1] * s, c[2] * s}
}

func tcrkClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tcrkClampRGB(c [3]float64) [3]float64 {
	return [3]float64{tcrkClamp01(c[0]), tcrkClamp01(c[1]), tcrkClamp01(c[2])}
}

func tcrkQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tcrkClamp01(v) * 255.0))
}

func tcrkRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
