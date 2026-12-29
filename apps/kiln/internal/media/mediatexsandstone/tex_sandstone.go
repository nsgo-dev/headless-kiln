package mediatexsandstone

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexSandstoneStyle names a procedural desert sandstone cliff or masonry style.
type TexSandstoneStyle string

const (
	TexSandstoneCanyon   TexSandstoneStyle = "canyon"
	TexSandstoneDesert   TexSandstoneStyle = "desert"
	TexSandstoneBlocks   TexSandstoneStyle = "blocks"
	TexSandstoneBadlands TexSandstoneStyle = "badlands"
	TexSandstoneCliff    TexSandstoneStyle = "cliff"
)

// TexSandstoneMode names the output PBR channel rendered by texsandstone.
type TexSandstoneMode string

const (
	TexSandstoneAlbedo    TexSandstoneMode = "albedo"
	TexSandstoneHeight    TexSandstoneMode = "height"
	TexSandstoneRoughness TexSandstoneMode = "roughness"
	TexSandstoneMask      TexSandstoneMode = "mask"
)

const (
	DefaultTexSandstoneWidth   = 512
	DefaultTexSandstoneHeight  = 512
	MinTexSandstoneDim         = 1
	MaxTexSandstoneDim         = 4096
	DefaultTexSandstoneStyle   = TexSandstoneCanyon
	DefaultTexSandstoneMode    = TexSandstoneAlbedo
	DefaultTexSandstoneStrata  = 10
	MinTexSandstoneStrata      = 3
	MaxTexSandstoneStrata      = 24
	DefaultTexSandstoneErosion = 0.45
	MinTexSandstoneErosion     = 0.0
	MaxTexSandstoneErosion     = 1.0
	DefaultTexSandstoneColor1  = "#c86d3b"
	DefaultTexSandstoneColor2  = "#e2b07a"
	DefaultTexSandstoneSeed    = int64(1)
)

// ListTexSandstoneStyles returns all supported sandstone styles in canonical order.
func ListTexSandstoneStyles() []string {
	return []string{
		string(TexSandstoneCanyon),
		string(TexSandstoneDesert),
		string(TexSandstoneBlocks),
		string(TexSandstoneBadlands),
		string(TexSandstoneCliff),
	}
}

// ParseTexSandstoneStyle validates and normalizes a sandstone style name.
func ParseTexSandstoneStyle(raw string) (TexSandstoneStyle, error) {
	s := TexSandstoneStyle(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case TexSandstoneCanyon, TexSandstoneDesert, TexSandstoneBlocks, TexSandstoneBadlands, TexSandstoneCliff:
		return s, nil
	default:
		return "", fmt.Errorf("unknown gen tex sandstone style %q (want %s)", raw, strings.Join(ListTexSandstoneStyles(), ", "))
	}
}

// ListTexSandstoneModes returns all supported sandstone output modes in canonical order.
func ListTexSandstoneModes() []string {
	return []string{
		string(TexSandstoneAlbedo),
		string(TexSandstoneHeight),
		string(TexSandstoneRoughness),
		string(TexSandstoneMask),
	}
}

// ParseTexSandstoneMode validates and normalizes a sandstone output mode.
func ParseTexSandstoneMode(raw string) (TexSandstoneMode, error) {
	m := TexSandstoneMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexSandstoneAlbedo, TexSandstoneHeight, TexSandstoneRoughness, TexSandstoneMask:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex sandstone mode %q (want %s)", raw, strings.Join(ListTexSandstoneModes(), ", "))
	}
}

// TexSandstoneOptions configures procedural stratified sandstone PBR texture generation.
type TexSandstoneOptions struct {
	Width        int
	Height       int
	Style        TexSandstoneStyle
	Mode         TexSandstoneMode
	Strata       int
	Erosion      float64
	Color1       string
	Color2       string
	Seed         int64
	OutHeight    string
	OutRoughness string
	OutMask      string
}

// DefaultTexSandstoneOptions returns TexSandstoneOptions populated with defaults.
func DefaultTexSandstoneOptions() TexSandstoneOptions {
	return TexSandstoneOptions{
		Width:   DefaultTexSandstoneWidth,
		Height:  DefaultTexSandstoneHeight,
		Style:   DefaultTexSandstoneStyle,
		Mode:    DefaultTexSandstoneMode,
		Strata:  DefaultTexSandstoneStrata,
		Erosion: DefaultTexSandstoneErosion,
		Color1:  DefaultTexSandstoneColor1,
		Color2:  DefaultTexSandstoneColor2,
		Seed:    DefaultTexSandstoneSeed,
	}
}

// TexSandstoneReport summarizes a generated sandstone texture or PBR map set.
type TexSandstoneReport struct {
	Output          string  `json:"output,omitempty"`
	HeightOutput    string  `json:"heightOutput,omitempty"`
	RoughnessOutput string  `json:"roughnessOutput,omitempty"`
	MaskOutput      string  `json:"maskOutput,omitempty"`
	Width           int     `json:"width"`
	Height          int     `json:"height"`
	Style           string  `json:"style"`
	Mode            string  `json:"mode"`
	Strata          int     `json:"strata"`
	Erosion         float64 `json:"erosion"`
	Color1          string  `json:"color1"`
	Color2          string  `json:"color2"`
	Seed            int64   `json:"seed"`
	RockFraction    float64 `json:"rockFraction"`
	MeanHeight      float64 `json:"meanHeight"`
	MeanRoughness   float64 `json:"meanRoughness"`
	MeanLuminance   float64 `json:"meanLuminance"`
	ContrastStdDev  float64 `json:"contrastStdDev"`
}

// TexSandstoneOutputs holds the primary image and any optional companion PBR maps.
type TexSandstoneOutputs struct {
	Primary   *image.NRGBA
	Height    *image.NRGBA
	Roughness *image.NRGBA
	Mask      *image.NRGBA
}

type tsndsBand struct {
	hardness float64
	tone     float64
	mineral  float64
	subFreq  float64
	phase    float64
}

type tsndsParams struct {
	width     int
	height    int
	style     TexSandstoneStyle
	mode      TexSandstoneMode
	strata    int
	erosion   float64
	color1    [3]float64
	color2    [3]float64
	color1Hex string
	color2Hex string
	seed      int64
	bands     []tsndsBand
}

type tsndsShaded struct {
	albedo    [3]float64
	height    float64
	roughness float64
	mask      float64
}

// GenerateTexSandstone synthesizes a single sandstone texture for opts.Mode.
func GenerateTexSandstone(opts TexSandstoneOptions) (*image.NRGBA, TexSandstoneReport, error) {
	out, report, err := tsndsGenerate(opts, false, false, false)
	if err != nil {
		return nil, TexSandstoneReport{}, err
	}
	return out.Primary, report, nil
}

// GenerateTexSandstoneSet synthesizes the primary mode image plus any requested companion PBR maps.
func GenerateTexSandstoneSet(opts TexSandstoneOptions, wantHeight, wantRoughness, wantMask bool) (TexSandstoneOutputs, TexSandstoneReport, error) {
	return tsndsGenerate(opts, wantHeight, wantRoughness, wantMask)
}

// GenerateTexSandstoneFile synthesizes the sandstone texture (and any optional companion maps
// configured via opts.OutHeight, opts.OutRoughness, opts.OutMask) and writes them as PNGs.
func GenerateTexSandstoneFile(outPath string, opts TexSandstoneOptions) (TexSandstoneReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexSandstoneReport{}, fmt.Errorf("media: output path is required")
	}
	wantHeight := strings.TrimSpace(opts.OutHeight) != ""
	wantRoughness := strings.TrimSpace(opts.OutRoughness) != ""
	wantMask := strings.TrimSpace(opts.OutMask) != ""

	outputs, report, err := tsndsGenerate(opts, wantHeight, wantRoughness, wantMask)
	if err != nil {
		return TexSandstoneReport{}, err
	}
	if err := tsndsWritePNGPath(outPath, outputs.Primary); err != nil {
		return TexSandstoneReport{}, err
	}
	report.Output = outPath

	if wantHeight {
		if err := tsndsWritePNGPath(opts.OutHeight, outputs.Height); err != nil {
			return TexSandstoneReport{}, err
		}
		report.HeightOutput = opts.OutHeight
	}
	if wantRoughness {
		if err := tsndsWritePNGPath(opts.OutRoughness, outputs.Roughness); err != nil {
			return TexSandstoneReport{}, err
		}
		report.RoughnessOutput = opts.OutRoughness
	}
	if wantMask {
		if err := tsndsWritePNGPath(opts.OutMask, outputs.Mask); err != nil {
			return TexSandstoneReport{}, err
		}
		report.MaskOutput = opts.OutMask
	}
	return report, nil
}

func tsndsWritePNGPath(path string, img image.Image) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(path, img)
}

func tsndsResolveParams(opts TexSandstoneOptions) (tsndsParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexSandstoneWidth
	}
	if w < MinTexSandstoneDim || w > MaxTexSandstoneDim {
		return tsndsParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexSandstoneDim, MaxTexSandstoneDim, w)
	}
	h := opts.Height
	if h == 0 {
		h = DefaultTexSandstoneHeight
	}
	if h < MinTexSandstoneDim || h > MaxTexSandstoneDim {
		return tsndsParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexSandstoneDim, MaxTexSandstoneDim, h)
	}

	style := opts.Style
	if style == "" {
		style = DefaultTexSandstoneStyle
	}
	style, err := ParseTexSandstoneStyle(string(style))
	if err != nil {
		return tsndsParams{}, err
	}

	mode := opts.Mode
	if mode == "" {
		mode = DefaultTexSandstoneMode
	}
	mode, err = ParseTexSandstoneMode(string(mode))
	if err != nil {
		return tsndsParams{}, err
	}

	strata := opts.Strata
	if strata == 0 {
		strata = DefaultTexSandstoneStrata
	}
	if strata < MinTexSandstoneStrata || strata > MaxTexSandstoneStrata {
		return tsndsParams{}, fmt.Errorf("media: strata must be between %d and %d, got %d", MinTexSandstoneStrata, MaxTexSandstoneStrata, strata)
	}

	erosion := opts.Erosion
	if math.IsNaN(erosion) || math.IsInf(erosion, 0) || erosion < MinTexSandstoneErosion || erosion > MaxTexSandstoneErosion {
		return tsndsParams{}, fmt.Errorf("media: erosion must be between %g and %g, got %v", MinTexSandstoneErosion, MaxTexSandstoneErosion, erosion)
	}

	c1Raw := strings.TrimSpace(opts.Color1)
	if c1Raw == "" {
		c1Raw = DefaultTexSandstoneColor1
	}
	c1, c1Hex, err := tsndsParseHexRGB(c1Raw)
	if err != nil {
		return tsndsParams{}, diag.Usagef("-color1: %v", err)
	}

	c2Raw := strings.TrimSpace(opts.Color2)
	if c2Raw == "" {
		c2Raw = DefaultTexSandstoneColor2
	}
	c2, c2Hex, err := tsndsParseHexRGB(c2Raw)
	if err != nil {
		return tsndsParams{}, diag.Usagef("-color2: %v", err)
	}

	bands := make([]tsndsBand, strata)
	for i := range strata {
		h0 := tsndsHash2D(i, 11, opts.Seed)
		h1 := tsndsHash2D(i, 29, opts.Seed)
		h2 := tsndsHash2D(i, 53, opts.Seed)
		h3 := tsndsHash2D(i, 79, opts.Seed)
		h4 := tsndsHash2D(i, 101, opts.Seed)
		// Alternate bias slightly so adjacent beds contrast in protrusion and mineral hue.
		alt := float64(i%2)*0.22 - 0.11
		bands[i] = tsndsBand{
			hardness: tsndsClamp01(0.28 + 0.64*tsndsHashFloat(h0) + alt),
			tone:     tsndsClamp01(0.12 + 0.76*tsndsHashFloat(h1) - alt*0.8),
			mineral:  tsndsHashFloat(h2),
			subFreq:  2.0 + math.Floor(tsndsHashFloat(h3)*3.0),
			phase:    tsndsHashFloat(h4) * 2.0 * math.Pi,
		}
	}

	return tsndsParams{
		width:     w,
		height:    h,
		style:     style,
		mode:      mode,
		strata:    strata,
		erosion:   erosion,
		color1:    c1,
		color2:    c2,
		color1Hex: c1Hex,
		color2Hex: c2Hex,
		seed:      opts.Seed,
		bands:     bands,
	}, nil
}

func tsndsGenerate(opts TexSandstoneOptions, wantHeight, wantRoughness, wantMask bool) (TexSandstoneOutputs, TexSandstoneReport, error) {
	p, err := tsndsResolveParams(opts)
	if err != nil {
		return TexSandstoneOutputs{}, TexSandstoneReport{}, err
	}

	rect := image.Rect(0, 0, p.width, p.height)
	primary := image.NewNRGBA(rect)
	var heightImg, roughnessImg, maskImg *image.NRGBA
	if wantHeight {
		heightImg = image.NewNRGBA(rect)
	}
	if wantRoughness {
		roughnessImg = image.NewNRGBA(rect)
	}
	if wantMask {
		maskImg = image.NewNRGBA(rect)
	}

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	var rockSum, heightSum, roughSum, lumaSum, lumaSqSum float64
	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * primary.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			shaded := tsndsEvalPixel(p, u, v)

			rockSum += shaded.mask
			heightSum += shaded.height
			roughSum += shaded.roughness

			o := rowOff + x*4
			r8, g8, b8 := tsndsModeBytes(p.mode, shaded)
			primary.Pix[o+0] = r8
			primary.Pix[o+1] = g8
			primary.Pix[o+2] = b8
			primary.Pix[o+3] = 255

			luma := (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
			lumaSum += luma
			lumaSqSum += luma * luma

			if heightImg != nil {
				hv := tsndsQuantizeU8(shaded.height)
				heightImg.Pix[o+0] = hv
				heightImg.Pix[o+1] = hv
				heightImg.Pix[o+2] = hv
				heightImg.Pix[o+3] = 255
			}
			if roughnessImg != nil {
				rv := tsndsQuantizeU8(shaded.roughness)
				roughnessImg.Pix[o+0] = rv
				roughnessImg.Pix[o+1] = rv
				roughnessImg.Pix[o+2] = rv
				roughnessImg.Pix[o+3] = 255
			}
			if maskImg != nil {
				mv := tsndsQuantizeU8(shaded.mask)
				maskImg.Pix[o+0] = mv
				maskImg.Pix[o+1] = mv
				maskImg.Pix[o+2] = mv
				maskImg.Pix[o+3] = 255
			}
		}
	}

	n := float64(p.width * p.height)
	meanLuma := lumaSum / n
	variance := math.Max(0, lumaSqSum/n-meanLuma*meanLuma)

	report := TexSandstoneReport{
		Width:          p.width,
		Height:         p.height,
		Style:          string(p.style),
		Mode:           string(p.mode),
		Strata:         p.strata,
		Erosion:        tsndsRound6(p.erosion),
		Color1:         p.color1Hex,
		Color2:         p.color2Hex,
		Seed:           p.seed,
		RockFraction:   tsndsRound6(rockSum / n),
		MeanHeight:     tsndsRound6(heightSum / n),
		MeanRoughness:  tsndsRound6(roughSum / n),
		MeanLuminance:  tsndsRound6(meanLuma),
		ContrastStdDev: tsndsRound6(math.Sqrt(variance)),
	}
	return TexSandstoneOutputs{
		Primary:   primary,
		Height:    heightImg,
		Roughness: roughnessImg,
		Mask:      maskImg,
	}, report, nil
}

func tsndsModeBytes(mode TexSandstoneMode, s tsndsShaded) (uint8, uint8, uint8) {
	switch mode {
	case TexSandstoneHeight:
		v := tsndsQuantizeU8(s.height)
		return v, v, v
	case TexSandstoneRoughness:
		v := tsndsQuantizeU8(s.roughness)
		return v, v, v
	case TexSandstoneMask:
		v := tsndsQuantizeU8(s.mask)
		return v, v, v
	default:
		return tsndsQuantizeU8(s.albedo[0]), tsndsQuantizeU8(s.albedo[1]), tsndsQuantizeU8(s.albedo[2])
	}
}

func tsndsEvalPixel(p tsndsParams, u, v float64) tsndsShaded {
	switch p.style {
	case TexSandstoneDesert:
		return tsndsEvalDesert(p, u, v)
	case TexSandstoneBlocks:
		return tsndsEvalBlocks(p, u, v)
	case TexSandstoneBadlands:
		return tsndsEvalBadlands(p, u, v)
	case TexSandstoneCliff:
		return tsndsEvalCliff(p, u, v)
	default:
		return tsndsEvalCanyon(p, u, v)
	}
}

type tsndsStrataSample struct {
	hardness float64 // 0..1 hard ledge vs eroded shale recess
	tone     float64 // 0..1 blend between color1 and color2
	mineral  float64 // 0..1 mineral accent selector
	ledgeAO  float64 // 0..1 overhang shadow right below hard ledges
	lamina   float64 // 0..1 fine sub-bedding ripple
	bandSeam float64 // 0..1 bedding plane seam (1 in seam)
}

func tsndsSampleStrata(p tsndsParams, u, v, warpAmp, crossAmp float64, seedOff int64) tsndsStrataSample {
	// Anisotropic domain warp: wider along U than V to mimic horizontal wind/sediment undulations.
	wLow := tsndsPeriodicFBM(u, v, 2, 2, 3, p.seed+101+seedOff) - 0.5
	wMed := tsndsPeriodicFBM(u, v, 6, 3, 2, p.seed+211+seedOff) - 0.5
	harm := 0.25 * math.Sin(2.0*math.Pi*u+float64(p.seed%17))

	sv := v*float64(p.strata) + warpAmp*(wLow*1.8+wMed*0.65+harm)
	su := u + crossAmp*(wLow*0.14+wMed*0.05)

	idxF := math.Floor(sv)
	frac := sv - idxF
	idx0 := tsndsMod(int(idxF), p.strata)
	idx1 := tsndsMod(idx0+1, p.strata)
	b0 := p.bands[idx0]
	b1 := p.bands[idx1]

	// Crisp stepped bedding transition between adjacent strata.
	blend := tsndsSmoothstep(0.82, 1.0, frac)
	hardness := tsndsMix(b0.hardness, b1.hardness, blend)
	tone := tsndsMix(b0.tone, b1.tone, blend)
	mineral := tsndsMix(b0.mineral, b1.mineral, blend)

	// Fine internal micro-laminations inside each stratum.
	lamWave := 0.5 + 0.5*math.Sin(2.0*math.Pi*(frac*b0.subFreq+0.35*math.Sin(2.0*math.Pi*su*2.0+b0.phase)))
	lamNoise := tsndsPeriodicFBM(su, v, 8, p.strata*2, 2, p.seed+307+seedOff)
	lamina := 0.55*lamWave + 0.45*lamNoise

	// Bedding plane seam where a hard stratum overhangs a softer layer below.
	seamDist := math.Min(frac, 1.0-frac)
	bandSeam := 1.0 - tsndsSmoothstep(0.0, 0.09+0.05*p.erosion, seamDist)

	// Under-ledge ambient occlusion just below hard ledges (low frac in next band or top of recessed band).
	stepDrop := math.Max(0, b0.hardness-b1.hardness)
	ledgeAO := stepDrop * (1.0 - tsndsSmoothstep(0.0, 0.26, 1.0-frac))

	return tsndsStrataSample{
		hardness: tsndsClamp01(hardness),
		tone:     tsndsClamp01(tone),
		mineral:  tsndsClamp01(mineral),
		ledgeAO:  tsndsClamp01(ledgeAO),
		lamina:   tsndsClamp01(lamina),
		bandSeam: tsndsClamp01(bandSeam),
	}
}

// tsndsEvalCanyon synthesizes Grand-Canyon / Navajo red-ochre stratified cliff sandstone.
func tsndsEvalCanyon(p tsndsParams, u, v float64) tsndsShaded {
	warpAmp := 0.35 + 1.35*p.erosion
	st := tsndsSampleStrata(p, u, v, warpAmp, 0.25+0.4*p.erosion, 0)

	// Vertical stress fractures via horizontally compressed periodic Voronoi.
	wu := u + 0.035*(tsndsPeriodicFBM(u, v, 4, 4, 2, p.seed+401)-0.5)*(0.4+p.erosion)
	wv := v + 0.025*(tsndsPeriodicFBM(u, v, 4, 4, 2, p.seed+409)-0.5)*(0.4+p.erosion)
	_, _, edgeDist, _ := tsndsPeriodicVoronoi(wu, wv, 6, 3, 0.78, p.seed+503)
	crackWidth := 0.018 + 0.042*p.erosion
	crack := (1.0 - tsndsSmoothstep(0.0, crackWidth, edgeDist)) * (0.35 + 0.65*p.erosion)

	// Secondary finer rock spall & quartz micro-grain.
	grit := tsndsPeriodicFBM(u, v, 32, 32, 3, p.seed+601)
	speckle := tsndsPeriodicNoise(u, v, 96, 96, p.seed+617)
	pocketNoise := tsndsPeriodicFBM(u, v, 12, 8, 3, p.seed+631)

	// Height combines protruding hard strata, micro-laminations, bedding seams, and vertical cracks.
	baseH := 0.28 + 0.56*st.hardness + 0.09*(st.lamina-0.5)
	baseH -= 0.16 * st.bandSeam * (0.4 + 0.6*p.erosion)
	baseH -= 0.42 * crack
	baseH += 0.08*(grit-0.5) + 0.03*(speckle-0.5)
	height := tsndsClamp01(baseH)

	// Dusty sand accumulates in recessed soft-shale shelves and vertical cracks.
	dust := tsndsClamp01((1.0-st.hardness)*0.55 + st.bandSeam*0.45 + crack*0.7 + (pocketNoise-0.5)*0.25)

	// Rich multi-band iron-oxide & ochre coloration between color1 and color2.
	rustAccent := tsndsScaleRGB(p.color1, 0.78, 0.62, 0.55)
	buffAccent := tsndsMixRGB(p.color2, [3]float64{0.93, 0.84, 0.69}, 0.30)
	bandCol := tsndsMixRGB(p.color1, p.color2, st.tone)
	if st.mineral < 0.35 {
		bandCol = tsndsMixRGB(bandCol, rustAccent, (0.35-st.mineral)*1.4)
	} else if st.mineral > 0.72 {
		bandCol = tsndsMixRGB(bandCol, buffAccent, (st.mineral-0.72)*1.5)
	}
	bandCol = tsndsScaleScalarRGB(bandCol, 0.90+0.18*st.lamina)

	// Gritty quartz speckle & dust pockets.
	dustCol := tsndsMixRGB(p.color2, [3]float64{0.84, 0.72, 0.56}, 0.45)
	albedo := tsndsMixRGB(bandCol, dustCol, dust*0.38)
	albedo = tsndsScaleScalarRGB(albedo, 0.94+0.12*grit+0.06*(speckle-0.5))

	// Crevice & under-ledge AO.
	ao := tsndsClamp01(1.0 - 0.55*crack - 0.28*st.ledgeAO - 0.18*st.bandSeam)
	albedo = tsndsScaleScalarRGB(albedo, ao)

	// Roughness: wind-polished hard strata faces ~0.70 vs rough dusty recesses/cracks ~0.90.
	roughness := tsndsClamp01(0.70 + 0.18*(1.0-st.hardness) + 0.10*dust + 0.08*crack + 0.05*(grit-0.5))

	// Mask: 1 on solid hard rock faces, 0 in deep cracks & deeply recessed seams.
	mask := tsndsClamp01(tsndsSmoothstep(0.28, 0.58, height) * (1.0 - 0.92*crack) * (1.0 - 0.45*st.bandSeam))

	return tsndsShaded{
		albedo:    tsndsClampRGB(albedo),
		height:    height,
		roughness: roughness,
		mask:      mask,
	}
}

// tsndsEvalDesert synthesizes warm golden-tan wind-swept desert sandstone with rippled erosion shelves.
func tsndsEvalDesert(p tsndsParams, u, v float64) tsndsShaded {
	warpAmp := 0.45 + 1.65*p.erosion
	st := tsndsSampleStrata(p, u, v, warpAmp, 0.45+0.55*p.erosion, 17)

	// Wind-carved horizontal ripples & yardang flutes.
	windRipple := 0.5 + 0.5*math.Sin(2.0*math.Pi*(v*float64(p.strata*2)+0.45*tsndsPeriodicFBM(u, v, 3, 2, 3, p.seed+701)))
	windFlute := tsndsPeriodicFBM(u, v, 4, 16, 3, p.seed+719)

	// Softer shallow crevices instead of harsh cliff cracks.
	_, _, edgeDist, _ := tsndsPeriodicVoronoi(u, v, 4, 3, 0.85, p.seed+733)
	crevice := (1.0 - tsndsSmoothstep(0.0, 0.025+0.035*p.erosion, edgeDist)) * (0.25 + 0.55*p.erosion)

	grit := tsndsPeriodicFBM(u, v, 36, 36, 3, p.seed+743)
	speckle := tsndsPeriodicNoise(u, v, 96, 96, p.seed+751)

	height := tsndsClamp01(0.32 + 0.44*st.hardness + 0.14*windRipple + 0.08*(windFlute-0.5) - 0.14*st.bandSeam - 0.28*crevice + 0.06*(grit-0.5))

	// Golden-tan warm bias shifting color1/color2 toward sunlit desert sand.
	warmGold := [3]float64{0.89, 0.75, 0.53}
	paleSand := [3]float64{0.94, 0.85, 0.68}
	c1Warm := tsndsMixRGB(p.color1, warmGold, 0.35)
	c2Warm := tsndsMixRGB(p.color2, paleSand, 0.28)
	bandCol := tsndsMixRGB(c1Warm, c2Warm, tsndsClamp01(0.20+0.70*st.tone+0.12*windRipple))

	// Dusty sand fills eroded leeward shelves and crevices.
	dust := tsndsClamp01((1.0-st.hardness)*0.65 + (1.0-windRipple)*0.30 + crevice*0.75)
	sandCol := tsndsMixRGB(c2Warm, paleSand, 0.45)
	albedo := tsndsMixRGB(bandCol, sandCol, dust*0.50)
	albedo = tsndsScaleScalarRGB(albedo, 0.93+0.10*grit+0.06*(speckle-0.5))

	ao := tsndsClamp01(1.0 - 0.34*crevice - 0.20*st.ledgeAO - 0.14*st.bandSeam)
	albedo = tsndsScaleScalarRGB(albedo, ao)

	roughness := tsndsClamp01(0.73 + 0.16*dust + 0.08*crevice + 0.05*(grit-0.5))
	mask := tsndsClamp01(tsndsSmoothstep(0.30, 0.60, height) * (1.0 - 0.85*crevice))

	return tsndsShaded{
		albedo:    tsndsClampRGB(albedo),
		height:    height,
		roughness: roughness,
		mask:      mask,
	}
}

// tsndsEvalBlocks synthesizes ancient Egyptian / desert-temple dressed sandstone masonry courses.
func tsndsEvalBlocks(p tsndsParams, u, v float64) tsndsShaded {
	rows := p.strata
	cols := max(2, (rows+1)/2)

	// Subtle erosion wobble on mortar lines so blocks look weathered and wind-rounded.
	wobbleAmp := 0.015 + 0.055*p.erosion
	wobbleU := wobbleAmp * (tsndsPeriodicFBM(u, v, 8, 8, 3, p.seed+809) - 0.5)
	wobbleV := wobbleAmp * (tsndsPeriodicFBM(u, v, 8, 8, 3, p.seed+821) - 0.5)

	vCourse := v*float64(rows) + wobbleV
	rowIdxF := math.Floor(vCourse)
	rowFrac := vCourse - rowIdxF
	row := tsndsMod(int(rowIdxF), rows)

	// Deterministic running-bond horizontal offset per course (strictly periodic in U and V).
	rowOffset := 0.5*float64(row%2) + 0.22*(tsndsHashFloat(tsndsHash2D(row, 13, p.seed))-0.5)
	uBlock := u*float64(cols) + rowOffset + wobbleU
	colIdxF := math.Floor(uBlock)
	colFrac := uBlock - colIdxF
	col := tsndsMod(int(colIdxF), cols)

	blockHash := tsndsHash2D(col, row, p.seed+853)
	blockTone := tsndsHashFloat(blockHash)
	blockHeightOff := (tsndsHashFloat(tsndsHash2D(col, row, p.seed+877)) - 0.5) * 0.14
	blockStrataPhase := tsndsHashFloat(tsndsHash2D(col, row, p.seed+887))

	// Distance to horizontal and vertical mortar joints in normalized block units.
	distY := math.Min(rowFrac, 1.0-rowFrac)
	distX := math.Min(colFrac, 1.0-colFrac) * (float64(rows) / float64(cols))
	edgeDist := math.Min(distX, distY)

	mortarHalf := 0.045 + 0.035*p.erosion
	bevelWidth := 0.08 + 0.11*p.erosion
	mortarMask := tsndsSmoothstep(mortarHalf, mortarHalf+bevelWidth, edgeDist)

	// Occasional wind-eroded chipped edges & pitting on carved sandstone blocks.
	chipNoise := tsndsPeriodicRidgedFBM(u, v, 10, 10, 3, p.seed+907)
	edgeChip := (1.0 - tsndsSmoothstep(mortarHalf, mortarHalf+bevelWidth*1.8, edgeDist)) * chipNoise * 0.35 * p.erosion

	// Sedimentary strata veins running inside each quarried block.
	localV := math.Mod(v+blockStrataPhase, 1.0)
	if localV < 0 {
		localV += 1.0
	}
	vein := 0.5 + 0.5*math.Sin(2.0*math.Pi*(localV*float64(p.strata)+0.35*tsndsPeriodicFBM(u, v, 4, 4, 2, p.seed+919)))
	grit := tsndsPeriodicFBM(u, v, 36, 36, 3, p.seed+929)
	speckle := tsndsPeriodicNoise(u, v, 96, 96, p.seed+941)

	// Height: dressed stone block face is high with rounded bevels; sandy mortar joint is deeply recessed.
	blockFaceH := 0.72 + blockHeightOff + 0.07*(vein-0.5) + 0.06*(grit-0.5) - edgeChip
	mortarH := 0.14 + 0.06*(grit-0.5)
	height := tsndsClamp01(tsndsMix(mortarH, blockFaceH, mortarMask))

	// Block stone color varies per quarried block between color1 and color2.
	stoneCol := tsndsMixRGB(p.color1, p.color2, tsndsClamp01(0.22+0.68*blockTone+0.12*(vein-0.5)))
	stoneCol = tsndsScaleScalarRGB(stoneCol, 0.92+0.12*grit+0.05*(speckle-0.5))

	// Sandy mortar & weathered crevice dust.
	mortarCol := tsndsMixRGB(p.color1, [3]float64{0.62, 0.52, 0.38}, 0.55)
	mortarCol = tsndsScaleScalarRGB(mortarCol, 0.68+0.16*grit)

	albedo := tsndsMixRGB(mortarCol, stoneCol, mortarMask)
	// Subtle darkening inside chipped edges.
	albedo = tsndsScaleScalarRGB(albedo, 1.0-0.25*edgeChip)

	// Roughness: dressed sandstone face ~0.72, sandy mortar & weathered edges ~0.92.
	roughness := tsndsClamp01(tsndsMix(0.92, 0.72+0.08*p.erosion, mortarMask) + 0.05*(grit-0.5) + 0.06*edgeChip)

	// Clean block-vs-mortar mask.
	mask := tsndsClamp01(tsndsSmoothstep(mortarHalf*0.95, mortarHalf+bevelWidth*0.55, edgeDist) * (1.0 - 0.5*edgeChip))

	return tsndsShaded{
		albedo:    tsndsClampRGB(albedo),
		height:    height,
		roughness: roughness,
		mask:      mask,
	}
}

// tsndsEvalBadlands synthesizes dramatic high-contrast banded clay-and-sandstone striated desert cliffs.
func tsndsEvalBadlands(p tsndsParams, u, v float64) tsndsShaded {
	warpAmp := 0.50 + 1.55*p.erosion
	st := tsndsSampleStrata(p, u, v, warpAmp, 0.30+0.45*p.erosion, 31)

	// Vertical rain-wash rills / fluted erosion gullies characteristic of badlands clay cliffs.
	rillWarp := 0.04 * (tsndsPeriodicFBM(u, v, 4, 4, 2, p.seed+1009) - 0.5)
	rill := tsndsPeriodicRidgedFBM(u+rillWarp, v, 16, 4, 3, p.seed+1021)
	gully := tsndsSmoothstep(0.45, 0.92, rill) * (0.28 + 0.72*p.erosion)

	grit := tsndsPeriodicFBM(u, v, 32, 32, 3, p.seed+1033)
	speckle := tsndsPeriodicNoise(u, v, 96, 96, p.seed+1049)

	// Sharp contrast between hard caprock ribs and deeply incised clay seams.
	hardRib := tsndsSmoothstep(0.32, 0.72, st.hardness)
	height := tsndsClamp01(0.22 + 0.58*hardRib + 0.14*gully - 0.20*st.bandSeam + 0.06*(grit-0.5))

	// High-contrast 4-mineral banded palette anchored by color1 and color2:
	// terracotta/rust, ochre, pale buff, warm clay.
	rustCol := tsndsMixRGB(p.color1, [3]float64{0.64, 0.24, 0.14}, 0.45)
	ochreCol := tsndsMixRGB(p.color1, p.color2, 0.45)
	buffCol := tsndsMixRGB(p.color2, [3]float64{0.93, 0.88, 0.76}, 0.50)
	clayCol := tsndsMixRGB(p.color1, [3]float64{0.52, 0.38, 0.32}, 0.40)

	var bandCol [3]float64
	switch {
	case st.mineral < 0.25:
		bandCol = tsndsMixRGB(rustCol, ochreCol, st.mineral/0.25)
	case st.mineral < 0.55:
		bandCol = tsndsMixRGB(ochreCol, buffCol, (st.mineral-0.25)/0.30)
	case st.mineral < 0.80:
		bandCol = tsndsMixRGB(buffCol, clayCol, (st.mineral-0.55)/0.25)
	default:
		bandCol = tsndsMixRGB(clayCol, rustCol, (st.mineral-0.80)/0.20)
	}
	bandCol = tsndsScaleScalarRGB(bandCol, 0.86+0.24*st.lamina)

	// Pale silt washes down the rills.
	albedo := tsndsMixRGB(bandCol, buffCol, (1.0-gully)*0.18*p.erosion)
	albedo = tsndsScaleScalarRGB(albedo, 0.93+0.11*grit+0.05*(speckle-0.5))

	ao := tsndsClamp01(1.0 - 0.35*st.ledgeAO - 0.24*st.bandSeam - 0.22*(1.0-hardRib)*(1.0-gully))
	albedo = tsndsScaleScalarRGB(albedo, ao)

	// Clay bands are matte dusty (~0.90), hard sandstone caprock ribs slightly smoother (~0.71).
	roughness := tsndsClamp01(0.71 + 0.19*(1.0-hardRib) + 0.06*st.bandSeam + 0.05*(grit-0.5))
	mask := tsndsClamp01(tsndsSmoothstep(0.32, 0.64, height) * (1.0 - 0.55*st.bandSeam))

	return tsndsShaded{
		albedo:    tsndsClampRGB(albedo),
		height:    height,
		roughness: roughness,
		mask:      mask,
	}
}

// tsndsEvalCliff synthesizes a steep fractured columnar desert cliff face with deep horizontal ledges and vertical jointing.
func tsndsEvalCliff(p tsndsParams, u, v float64) tsndsShaded {
	warpAmp := 0.25 + 0.95*p.erosion
	st := tsndsSampleStrata(p, u, v, warpAmp, 0.18+0.32*p.erosion, 53)

	// Bold columnar vertical jointing via vertically stretched periodic Voronoi.
	wu := u + 0.03*(tsndsPeriodicFBM(u, v, 5, 5, 2, p.seed+1103)-0.5)*(0.4+p.erosion)
	wv := v + 0.02*(tsndsPeriodicFBM(u, v, 5, 5, 2, p.seed+1117)-0.5)*(0.4+p.erosion)
	_, _, colEdge, cellID := tsndsPeriodicVoronoi(wu, wv, 8, 2, 0.65, p.seed+1129)
	jointWidth := 0.028 + 0.050*p.erosion
	vJoint := 1.0 - tsndsSmoothstep(0.0, jointWidth, colEdge)

	// Secondary fracture facets & craggy ridged rock relief.
	facet := tsndsPeriodicRidgedFBM(u, v, 10, 10, 3, p.seed+1151)
	grit := tsndsPeriodicFBM(u, v, 36, 36, 3, p.seed+1163)
	speckle := tsndsPeriodicNoise(u, v, 96, 96, p.seed+1171)

	colShift := (tsndsHashFloat(cellID) - 0.5) * 0.16
	ledgeStep := tsndsSmoothstep(0.25, 0.65, st.hardness)

	height := tsndsClamp01(0.34 + 0.44*ledgeStep + colShift + 0.16*(facet-0.5) - 0.24*st.bandSeam - 0.52*vJoint + 0.06*(grit-0.5))

	// Cliff mineral coloration with per-column subtle rock face variation and deep shadowed ledges.
	baseCol := tsndsMixRGB(p.color1, p.color2, tsndsClamp01(st.tone+colShift*0.7))
	darkRock := tsndsScaleRGB(p.color1, 0.58, 0.50, 0.46)
	albedo := tsndsMixRGB(baseCol, darkRock, 0.22*(1.0-ledgeStep)+0.16*(1.0-facet))
	albedo = tsndsScaleScalarRGB(albedo, 0.92+0.12*grit+0.06*(speckle-0.5))

	// Deep ambient occlusion in vertical joints and overhanging horizontal ledges.
	ao := tsndsClamp01(1.0 - 0.68*vJoint - 0.36*st.ledgeAO - 0.28*st.bandSeam)
	albedo = tsndsScaleScalarRGB(albedo, ao)

	roughness := tsndsClamp01(0.68 + 0.16*(1.0-ledgeStep) + 0.14*vJoint + 0.08*st.bandSeam + 0.05*(grit-0.5))
	mask := tsndsClamp01(tsndsSmoothstep(0.26, 0.56, height) * (1.0 - 0.95*vJoint) * (1.0 - 0.55*st.bandSeam))

	return tsndsShaded{
		albedo:    tsndsClampRGB(albedo),
		height:    height,
		roughness: roughness,
		mask:      mask,
	}
}

// --- Strictly periodic seamless noise & Voronoi primitives ---

func tsndsPeriodicNoise(u, v float64, freqX, freqY int, seed int64) float64 {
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

	x0 := tsndsMod(ix, freqX)
	x1 := tsndsMod(ix+1, freqX)
	y0 := tsndsMod(iy, freqY)
	y1 := tsndsMod(iy+1, freqY)

	n00 := tsndsHashFloat(tsndsHash2D(x0, y0, seed))
	n10 := tsndsHashFloat(tsndsHash2D(x1, y0, seed))
	n01 := tsndsHashFloat(tsndsHash2D(x0, y1, seed))
	n11 := tsndsHashFloat(tsndsHash2D(x1, y1, seed))

	nx0 := n00 + (n10-n00)*ux
	nx1 := n01 + (n11-n01)*ux
	return nx0 + (nx1-nx0)*uy
}

func tsndsPeriodicFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := freqX, freqY
	for i := range octaves {
		sum += amp * tsndsPeriodicNoise(u, v, fx, fy, seed+int64(i)*97)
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

func tsndsPeriodicRidgedFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := freqX, freqY
	for i := range octaves {
		n := tsndsPeriodicNoise(u, v, fx, fy, seed+int64(i)*131)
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

func tsndsPeriodicVoronoi(u, v float64, cellsX, cellsY int, jitter float64, seed int64) (d1, d2, edgeDist float64, cellID uint64) {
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
			nx := tsndsMod(cx+dx, cellsX)
			ny := tsndsMod(cy+dy, cellsY)
			h1 := tsndsHash2D(nx, ny, seed)
			h2 := tsndsHash2D(nx, ny, seed+199)
			ox := 0.5 + (tsndsHashFloat(h1)-0.5)*jitter
			oy := 0.5 + (tsndsHashFloat(h2)-0.5)*jitter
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

func tsndsHash2D(x, y int, seed int64) uint64 {
	h := uint64(seed) ^ 0x243f6a8885a308d3
	h ^= uint64(int64(x)) * 0x9e3779b97f4a7c15
	h = tsndsHashU64(h)
	h ^= uint64(int64(y)) * 0xbf58476d1ce4e5b9
	return tsndsHashU64(h)
}

func tsndsHashU64(x uint64) uint64 {
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	return x
}

func tsndsHashFloat(h uint64) float64 {
	return float64(h&0xffffff) / float64(0x1000000)
}

func tsndsMod(a, n int) int {
	m := a % n
	if m < 0 {
		m += n
	}
	return m
}

func tsndsSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := tsndsClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tsndsMix(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tsndsMixRGB(a, b [3]float64, t float64) [3]float64 {
	t = tsndsClamp01(t)
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tsndsScaleRGB(c [3]float64, sr, sg, sb float64) [3]float64 {
	return [3]float64{c[0] * sr, c[1] * sg, c[2] * sb}
}

func tsndsScaleScalarRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{c[0] * s, c[1] * s, c[2] * s}
}

func tsndsClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tsndsClampRGB(c [3]float64) [3]float64 {
	return [3]float64{tsndsClamp01(c[0]), tsndsClamp01(c[1]), tsndsClamp01(c[2])}
}

func tsndsQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tsndsClamp01(v) * 255.0))
}

func tsndsRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

func tsndsParseHexRGB(raw string) ([3]float64, string, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return [3]float64{}, "", fmt.Errorf("want 3 or 6 hex digits like #c86d3b, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float64{}, "", fmt.Errorf("invalid hex RGB %q: %w", raw, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float64{r, g, b}, "#" + strings.ToLower(s), nil
}
