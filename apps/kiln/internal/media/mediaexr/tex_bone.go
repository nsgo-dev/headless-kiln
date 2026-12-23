package mediaexr

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// TexBonePreset names a procedural seamless bone material preset.
type TexBonePreset string

const (
	TexBoneWeathered TexBonePreset = "weathered"
	TexBoneIvory     TexBonePreset = "ivory"
	TexBonePorous    TexBonePreset = "porous"
	TexBoneFossil    TexBonePreset = "fossil"
	TexBoneOssuary   TexBonePreset = "ossuary"
)

// TexBoneMode names the primary output PBR channel rendered by texbone.
type TexBoneMode string

const (
	TexBoneAlbedo    TexBoneMode = "albedo"
	TexBoneNormal    TexBoneMode = "normal"
	TexBoneRoughness TexBoneMode = "roughness"
	TexBoneHeight    TexBoneMode = "height"
	TexBoneAO        TexBoneMode = "ao"
)

const (
	DefaultTexBoneWidth        = 512
	DefaultTexBoneHeight       = 512
	MinTexBoneDim              = 16
	MaxTexBoneDim              = 4096
	DefaultTexBonePreset       = TexBoneWeathered
	DefaultTexBoneMode         = TexBoneAlbedo
	DefaultTexBoneScale        = 1.0
	MinTexBoneScale            = 0.25
	MaxTexBoneScale            = 8.0
	DefaultTexBoneCrackDensity = 0.45
	MinTexBoneCrackDensity     = 0.0
	MaxTexBoneCrackDensity     = 1.0
	DefaultTexBonePorosity     = 0.35
	MinTexBonePorosity         = 0.0
	MaxTexBonePorosity         = 1.0
	DefaultTexBoneAging        = 0.45
	MinTexBoneAging            = 0.0
	MaxTexBoneAging            = 1.0
	DefaultTexBoneGloss        = 0.30
	MinTexBoneGloss            = 0.0
	MaxTexBoneGloss            = 1.0
	DefaultTexBoneSeed         = int64(1)
)

// ListTexBonePresets returns all supported bone material presets in canonical order.
func ListTexBonePresets() []string {
	return []string{
		string(TexBoneWeathered),
		string(TexBoneIvory),
		string(TexBonePorous),
		string(TexBoneFossil),
		string(TexBoneOssuary),
	}
}

// ParseTexBonePreset validates and normalizes a bone preset name.
func ParseTexBonePreset(raw string) (TexBonePreset, error) {
	p := TexBonePreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexBoneWeathered, TexBoneIvory, TexBonePorous, TexBoneFossil, TexBoneOssuary:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex bone preset %q (want %s)", raw, strings.Join(ListTexBonePresets(), ", "))
	}
}

// ListTexBoneModes returns all supported bone output modes in canonical order.
func ListTexBoneModes() []string {
	return []string{
		string(TexBoneAlbedo),
		string(TexBoneNormal),
		string(TexBoneRoughness),
		string(TexBoneHeight),
		string(TexBoneAO),
	}
}

// ParseTexBoneMode validates and normalizes a bone output mode name.
func ParseTexBoneMode(raw string) (TexBoneMode, error) {
	m := TexBoneMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexBoneAlbedo, TexBoneNormal, TexBoneRoughness, TexBoneHeight, TexBoneAO:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex bone mode %q (want %s)", raw, strings.Join(ListTexBoneModes(), ", "))
	}
}

// TexBoneOptions configures procedural seamless bone PBR texture synthesis.
type TexBoneOptions struct {
	Width        int
	Height       int
	Preset       TexBonePreset
	Mode         TexBoneMode
	Scale        float64
	CrackDensity float64
	Porosity     float64
	Aging        float64
	Gloss        float64
	Seed         int64
	OutNormal    string
	OutRoughness string
	OutHeight    string
	OutAO        string
}

// DefaultTexBoneOptions returns TexBoneOptions populated with defaults.
func DefaultTexBoneOptions() TexBoneOptions {
	return TexBoneOptions{
		Width:        DefaultTexBoneWidth,
		Height:       DefaultTexBoneHeight,
		Preset:       DefaultTexBonePreset,
		Mode:         DefaultTexBoneMode,
		Scale:        DefaultTexBoneScale,
		CrackDensity: DefaultTexBoneCrackDensity,
		Porosity:     DefaultTexBonePorosity,
		Aging:        DefaultTexBoneAging,
		Gloss:        DefaultTexBoneGloss,
		Seed:         DefaultTexBoneSeed,
	}
}

// TexBoneReport summarizes a generated bone texture or PBR map set.
type TexBoneReport struct {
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
	CrackDensity    float64 `json:"crackDensity"`
	Porosity        float64 `json:"porosity"`
	Aging           float64 `json:"aging"`
	Gloss           float64 `json:"gloss"`
	Seed            int64   `json:"seed"`
	MeanHeight      float64 `json:"meanHeight"`
	MeanRoughness   float64 `json:"meanRoughness"`
	MeanAO          float64 `json:"meanAO"`
	MeanLuminance   float64 `json:"meanLuminance"`
	ContrastStdDev  float64 `json:"contrastStdDev"`
}

// TexBoneOutputs holds the primary image and any optional companion PBR maps.
type TexBoneOutputs struct {
	Primary   *image.NRGBA
	Albedo    *image.NRGBA
	Normal    *image.NRGBA
	Roughness *image.NRGBA
	Height    *image.NRGBA
	AO        *image.NRGBA
}

type tbonParams struct {
	width        int
	height       int
	preset       TexBonePreset
	mode         TexBoneMode
	scale        float64
	crackDensity float64
	porosity     float64
	aging        float64
	gloss        float64
	seed         int64
	normalStr    float64
}

type tbonSample struct {
	albedo    [3]float64
	height    float64
	roughness float64
	ao        float64
}

// GenerateBone synthesizes a single procedural seamless bone texture for opts.Mode.
func GenerateBone(opts TexBoneOptions) (*image.NRGBA, TexBoneReport, error) {
	out, report, err := tbonGenerate(opts, false, false, false, false)
	if err != nil {
		return nil, TexBoneReport{}, err
	}
	return out.Primary, report, nil
}

// GenerateBoneSet synthesizes the primary mode image plus any requested companion PBR maps.
func GenerateBoneSet(opts TexBoneOptions, wantNormal, wantRoughness, wantHeight, wantAO bool) (TexBoneOutputs, TexBoneReport, error) {
	return tbonGenerate(opts, wantNormal, wantRoughness, wantHeight, wantAO)
}

// GenerateBoneFile synthesizes the bone texture (and any optional companion maps
// configured via opts.OutNormal, opts.OutRoughness, opts.OutHeight, opts.OutAO) and writes them as PNGs.
func GenerateBoneFile(outPath string, opts TexBoneOptions) (TexBoneReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexBoneReport{}, fmt.Errorf("media: output path is required")
	}
	wantNormal := strings.TrimSpace(opts.OutNormal) != ""
	wantRoughness := strings.TrimSpace(opts.OutRoughness) != ""
	wantHeight := strings.TrimSpace(opts.OutHeight) != ""
	wantAO := strings.TrimSpace(opts.OutAO) != ""

	outputs, report, err := tbonGenerate(opts, wantNormal, wantRoughness, wantHeight, wantAO)
	if err != nil {
		return TexBoneReport{}, err
	}
	if err := tbonWritePNGPath(outPath, outputs.Primary); err != nil {
		return TexBoneReport{}, err
	}
	report.Output = outPath

	if wantNormal {
		if err := tbonWritePNGPath(opts.OutNormal, outputs.Normal); err != nil {
			return TexBoneReport{}, err
		}
		report.NormalOutput = opts.OutNormal
	}
	if wantRoughness {
		if err := tbonWritePNGPath(opts.OutRoughness, outputs.Roughness); err != nil {
			return TexBoneReport{}, err
		}
		report.RoughnessOutput = opts.OutRoughness
	}
	if wantHeight {
		if err := tbonWritePNGPath(opts.OutHeight, outputs.Height); err != nil {
			return TexBoneReport{}, err
		}
		report.HeightOutput = opts.OutHeight
	}
	if wantAO {
		if err := tbonWritePNGPath(opts.OutAO, outputs.AO); err != nil {
			return TexBoneReport{}, err
		}
		report.AOOutput = opts.OutAO
	}
	return report, nil
}

func tbonWritePNGPath(path string, img image.Image) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return WritePNG(path, img)
}

func tbonResolveParams(opts TexBoneOptions) (tbonParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexBoneWidth
	}
	if w < MinTexBoneDim || w > MaxTexBoneDim {
		return tbonParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexBoneDim, MaxTexBoneDim, w)
	}
	h := opts.Height
	if h == 0 {
		h = DefaultTexBoneHeight
	}
	if h < MinTexBoneDim || h > MaxTexBoneDim {
		return tbonParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexBoneDim, MaxTexBoneDim, h)
	}

	preset := opts.Preset
	if preset == "" {
		preset = DefaultTexBonePreset
	}
	preset, err := ParseTexBonePreset(string(preset))
	if err != nil {
		return tbonParams{}, err
	}

	mode := opts.Mode
	if mode == "" {
		mode = DefaultTexBoneMode
	}
	mode, err = ParseTexBoneMode(string(mode))
	if err != nil {
		return tbonParams{}, err
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexBoneScale
	}
	if err := tbonCheckFloat("scale", scale, MinTexBoneScale, MaxTexBoneScale); err != nil {
		return tbonParams{}, err
	}
	if err := tbonCheckFloat("crackDensity", opts.CrackDensity, MinTexBoneCrackDensity, MaxTexBoneCrackDensity); err != nil {
		return tbonParams{}, err
	}
	if err := tbonCheckFloat("porosity", opts.Porosity, MinTexBonePorosity, MaxTexBonePorosity); err != nil {
		return tbonParams{}, err
	}
	if err := tbonCheckFloat("aging", opts.Aging, MinTexBoneAging, MaxTexBoneAging); err != nil {
		return tbonParams{}, err
	}
	if err := tbonCheckFloat("gloss", opts.Gloss, MinTexBoneGloss, MaxTexBoneGloss); err != nil {
		return tbonParams{}, err
	}

	normalStr := 2.4
	switch preset {
	case TexBoneIvory:
		normalStr = 1.2
	case TexBonePorous:
		normalStr = 3.2
	case TexBoneFossil:
		normalStr = 2.6
	case TexBoneOssuary:
		normalStr = 3.8
	}

	return tbonParams{
		width:        w,
		height:       h,
		preset:       preset,
		mode:         mode,
		scale:        scale,
		crackDensity: opts.CrackDensity,
		porosity:     opts.Porosity,
		aging:        opts.Aging,
		gloss:        opts.Gloss,
		seed:         opts.Seed,
		normalStr:    normalStr,
	}, nil
}

func tbonCheckFloat(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tbonGenerate(opts TexBoneOptions, wantNormal, wantRoughness, wantHeight, wantAO bool) (TexBoneOutputs, TexBoneReport, error) {
	p, err := tbonResolveParams(opts)
	if err != nil {
		return TexBoneOutputs{}, TexBoneReport{}, err
	}

	nPix := p.width * p.height
	heights := make([]float64, nPix)
	roughnesses := make([]float64, nPix)
	aos := make([]float64, nPix)
	albedos := make([][3]float64, nPix)

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowIdx := y * p.width
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := tbonEvalPixel(p, u, v)
			idx := rowIdx + x
			albedos[idx] = s.albedo
			heights[idx] = s.height
			roughnesses[idx] = s.roughness
			aos[idx] = s.ao
		}
	}

	// Refine AO with local height cavity occlusion on the seamless torus.
	refinedAO := make([]float64, nPix)
	for y := range p.height {
		yU := tbonMod(y-1, p.height) * p.width
		yM := y * p.width
		yD := tbonMod(y+1, p.height) * p.width
		for x := range p.width {
			xL := tbonMod(x-1, p.width)
			xR := tbonMod(x+1, p.width)
			hC := heights[yM+x]
			avgNbr := (heights[yU+xL] + heights[yU+x] + heights[yU+xR] +
				heights[yM+xL] + heights[yM+xR] +
				heights[yD+xL] + heights[yD+x] + heights[yD+xR]) * 0.125
			cavity := math.Max(0, avgNbr-hC)
			refinedAO[yM+x] = tbonClamp01(aos[yM+x] * (1.0 - tbonClamp01(cavity*2.2)*0.35))
		}
	}

	rect := image.Rect(0, 0, p.width, p.height)
	needAlbedo := p.mode == TexBoneAlbedo
	needNormal := wantNormal || p.mode == TexBoneNormal
	needRoughness := wantRoughness || p.mode == TexBoneRoughness
	needHeight := wantHeight || p.mode == TexBoneHeight
	needAO := wantAO || p.mode == TexBoneAO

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

	var heightSum, roughSum, aoSum float64
	for y := range p.height {
		yU := tbonMod(y-1, p.height) * p.width
		yM := y * p.width
		yD := tbonMod(y+1, p.height) * p.width
		rowOff := y * p.width * 4
		for x := range p.width {
			idx := yM + x
			o := rowOff + x*4

			hVal := heights[idx]
			rVal := roughnesses[idx]
			aVal := refinedAO[idx]
			heightSum += hVal
			roughSum += rVal
			aoSum += aVal

			if albedoImg != nil {
				c := albedos[idx]
				albedoImg.Pix[o+0] = tbonQuantizeU8(c[0])
				albedoImg.Pix[o+1] = tbonQuantizeU8(c[1])
				albedoImg.Pix[o+2] = tbonQuantizeU8(c[2])
				albedoImg.Pix[o+3] = 255
			}
			if normalImg != nil {
				xL := tbonMod(x-1, p.width)
				xR := tbonMod(x+1, p.width)
				gx := (heights[yU+xR] + 2.0*heights[yM+xR] + heights[yD+xR]) -
					(heights[yU+xL] + 2.0*heights[yM+xL] + heights[yD+xL])
				gy := (heights[yD+xL] + 2.0*heights[yD+x] + heights[yD+xR]) -
					(heights[yU+xL] + 2.0*heights[yU+x] + heights[yU+xR])
				nx := -gx * p.normalStr
				ny := gy * p.normalStr
				nz := 1.0
				invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
				nx *= invLen
				ny *= invLen
				nz *= invLen
				normalImg.Pix[o+0] = tbonQuantizeU8(0.5*nx + 0.5)
				normalImg.Pix[o+1] = tbonQuantizeU8(0.5*ny + 0.5)
				normalImg.Pix[o+2] = tbonQuantizeU8(0.5*nz + 0.5)
				normalImg.Pix[o+3] = 255
			}
			if roughImg != nil {
				rv := tbonQuantizeU8(rVal)
				roughImg.Pix[o+0] = rv
				roughImg.Pix[o+1] = rv
				roughImg.Pix[o+2] = rv
				roughImg.Pix[o+3] = 255
			}
			if heightImg != nil {
				hv := tbonQuantizeU8(hVal)
				heightImg.Pix[o+0] = hv
				heightImg.Pix[o+1] = hv
				heightImg.Pix[o+2] = hv
				heightImg.Pix[o+3] = 255
			}
			if aoImg != nil {
				av := tbonQuantizeU8(aVal)
				aoImg.Pix[o+0] = av
				aoImg.Pix[o+1] = av
				aoImg.Pix[o+2] = av
				aoImg.Pix[o+3] = 255
			}
		}
	}

	var primary *image.NRGBA
	switch p.mode {
	case TexBoneNormal:
		primary = normalImg
	case TexBoneRoughness:
		primary = roughImg
	case TexBoneHeight:
		primary = heightImg
	case TexBoneAO:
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

	report := TexBoneReport{
		Width:          p.width,
		Height:         p.height,
		Preset:         string(p.preset),
		Mode:           string(p.mode),
		Scale:          tbonRound6(p.scale),
		CrackDensity:   tbonRound6(p.crackDensity),
		Porosity:       tbonRound6(p.porosity),
		Aging:          tbonRound6(p.aging),
		Gloss:          tbonRound6(p.gloss),
		Seed:           p.seed,
		MeanHeight:     tbonRound6(heightSum / n),
		MeanRoughness:  tbonRound6(roughSum / n),
		MeanAO:         tbonRound6(aoSum / n),
		MeanLuminance:  tbonRound6(meanLuma),
		ContrastStdDev: tbonRound6(math.Sqrt(variance)),
	}

	out := TexBoneOutputs{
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

func tbonEvalPixel(p tbonParams, u, v float64) tbonSample {
	switch p.preset {
	case TexBoneIvory:
		return tbonEvalIvory(p, u, v)
	case TexBonePorous:
		return tbonEvalPorous(p, u, v)
	case TexBoneFossil:
		return tbonEvalFossil(p, u, v)
	case TexBoneOssuary:
		return tbonEvalOssuary(p, u, v)
	default:
		return tbonEvalWeathered(p, u, v)
	}
}

func tbonFreq(base int, scale float64) int {
	f := int(math.Round(float64(base) * scale))
	if f < 1 {
		return 1
	}
	return f
}

// tbonEvalWeathered synthesizes sun-bleached cortical bone with longitudinal fibrous
// striations, hairline desiccation cracks, and dusty ochre crevices.
func tbonEvalWeathered(p tbonParams, u, v float64) tbonSample {
	fx := tbonFreq(4, p.scale)
	fy := tbonFreq(18, p.scale)

	// Domain-warped longitudinal Haversian canal striations.
	warpV := 0.035 * (tbonPeriodicFBM(u, v, tbonFreq(3, p.scale), tbonFreq(3, p.scale), 3, p.seed+11) - 0.5)
	fibers := tbonPeriodicFBM(u, v+warpV, fx, fy, 4, p.seed+31)
	fineFibers := tbonPeriodicRidgedFBM(u, v+warpV*0.6, tbonFreq(8, p.scale), tbonFreq(36, p.scale), 2, p.seed+53)

	// Hairline desiccation cracks via stretched periodic Voronoi edges.
	crackMask := 0.0
	if p.crackDensity > 0 {
		wu := u + 0.028*(tbonPeriodicFBM(u, v, tbonFreq(5, p.scale), tbonFreq(5, p.scale), 2, p.seed+71)-0.5)
		wv := v + 0.022*(tbonPeriodicFBM(u, v, tbonFreq(5, p.scale), tbonFreq(5, p.scale), 2, p.seed+89)-0.5)
		cCellsX := tbonFreq(4+int(math.Round(4*p.crackDensity)), p.scale)
		cCellsY := tbonFreq(7+int(math.Round(5*p.crackDensity)), p.scale)
		_, _, edgeDist, _ := tbonPeriodicVoronoi(wu, wv, cCellsX, cCellsY, 0.82, p.seed+107)
		crackWidth := 0.018 + 0.032*p.crackDensity
		primaryCrack := (1.0 - tbonSmoothstep(0.0, crackWidth, edgeDist)) * (0.35 + 0.65*p.crackDensity)

		// Secondary longitudinal split cracks.
		_, _, edgeDist2, _ := tbonPeriodicVoronoi(wu, wv, tbonFreq(3, p.scale), tbonFreq(14, p.scale), 0.72, p.seed+131)
		splitCrack := (1.0 - tbonSmoothstep(0.0, 0.014+0.022*p.crackDensity, edgeDist2)) * p.crackDensity * 0.75
		crackMask = tbonClamp01(math.Max(primaryCrack, splitCrack))
	}

	// Micro-pitting and weathered cortical pores.
	poreMask := 0.0
	if p.porosity > 0 {
		pCells := tbonFreq(22, p.scale)
		d1, _, _, cellID := tbonPeriodicVoronoi(u, v, pCells, pCells, 0.85, p.seed+157)
		poreRadius := (0.14 + 0.22*p.porosity) * (0.55 + 0.45*tbonHashFloat(cellID))
		poreMask = (1.0 - tbonSmoothstep(poreRadius*0.45, poreRadius, d1)) * p.porosity
	}

	// Broad sun-bleaching & dusty ochre staining patches.
	blotch := tbonPeriodicFBM(u, v, tbonFreq(3, p.scale), tbonFreq(3, p.scale), 3, p.seed+191)
	grit := tbonPeriodicFBM(u, v, tbonFreq(28, p.scale), tbonFreq(28, p.scale), 3, p.seed+211)

	// Height: smooth bone cortex with fibrous grooves, pitted pores, and incised cracks.
	h := 0.68 + 0.14*(fibers-0.5) + 0.07*(fineFibers-0.5) + 0.05*(grit-0.5)
	h -= 0.44 * crackMask
	h -= 0.22 * poreMask
	height := tbonClamp01(h)

	// Albedo: chalky bleached bone vs warm aged cream and dusty ochre crevices.
	bleached := [3]float64{0.91, 0.88, 0.81}
	agedBone := [3]float64{0.77, 0.69, 0.55}
	ochreDust := [3]float64{0.56, 0.43, 0.27}
	creviceDark := [3]float64{0.26, 0.19, 0.12}

	baseCol := tbonMixRGB(bleached, agedBone, tbonClamp01(0.18+0.68*p.aging*blotch+0.16*(1.0-fibers)))
	baseCol = tbonScaleScalarRGB(baseCol, 0.93+0.12*fineFibers+0.06*(grit-0.5))

	// Dusty ochre collects along low fibers, pores, and cracks.
	dustAmt := tbonClamp01(crackMask*0.75 + poreMask*0.60 + (1.0-fibers)*0.25*p.aging)
	albedo := tbonMixRGB(baseCol, ochreDust, dustAmt*0.55)
	albedo = tbonMixRGB(albedo, creviceDark, crackMask*0.65+poreMask*0.30)

	ao := tbonClamp01(1.0 - 0.68*crackMask - 0.38*poreMask - 0.10*(1.0-fibers))
	albedo = tbonScaleScalarRGB(albedo, 0.55+0.45*ao)

	// Roughness: dry chalky cortical bone ~0.72-0.86, lowered by gloss.
	baseRough := 0.72 + 0.10*p.aging + 0.14*crackMask + 0.10*poreMask + 0.06*(grit-0.5)
	roughness := tbonClamp01(tbonMix(baseRough, 0.22+0.18*crackMask, p.gloss*0.78))

	return tbonSample{
		albedo:    tbonClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
	}
}

// tbonEvalIvory synthesizes satin-polished cream elephant/whale ivory with subtle
// Schreger cross-hatching and warm patina.
func tbonEvalIvory(p tbonParams, u, v float64) tbonSample {
	// Schreger lines: subtle intersecting diagonal engine-turned cross-hatching.
	nSchreger := tbonFreq(10, p.scale)
	wU := 0.045 * (tbonPeriodicFBM(u, v, tbonFreq(3, p.scale), tbonFreq(3, p.scale), 3, p.seed+307) - 0.5)
	wV := 0.045 * (tbonPeriodicFBM(u, v, tbonFreq(3, p.scale), tbonFreq(3, p.scale), 3, p.seed+331) - 0.5)
	phaseA := 2.0 * math.Pi * (float64(nSchreger)*(u+v) + float64(nSchreger)*0.5*(wU+wV))
	phaseB := 2.0 * math.Pi * (float64(nSchreger)*(u-v) + float64(nSchreger)*0.5*(wU-wV))
	schregerA := 0.5 + 0.5*math.Sin(phaseA)
	schregerB := 0.5 + 0.5*math.Sin(phaseB)
	schreger := 0.5*(schregerA+schregerB) + 0.25*(schregerA*schregerB-0.25)

	// Gentle concentric dentin growth bands.
	bandFreq := tbonFreq(4, p.scale)
	dentinBand := 0.5 + 0.5*math.Sin(2.0*math.Pi*(float64(bandFreq)*v+0.4*tbonPeriodicFBM(u, v, tbonFreq(2, p.scale), tbonFreq(2, p.scale), 2, p.seed+353)))

	// Subtle age-check hairline fissures.
	checkMask := 0.0
	if p.crackDensity > 0 {
		wu := u + 0.02*(tbonPeriodicFBM(u, v, tbonFreq(4, p.scale), tbonFreq(4, p.scale), 2, p.seed+373)-0.5)
		wv := v + 0.02*(tbonPeriodicFBM(u, v, tbonFreq(4, p.scale), tbonFreq(4, p.scale), 2, p.seed+389)-0.5)
		_, _, edgeDist, _ := tbonPeriodicVoronoi(wu, wv, tbonFreq(3, p.scale), tbonFreq(9, p.scale), 0.78, p.seed+401)
		checkMask = (1.0 - tbonSmoothstep(0.0, 0.010+0.018*p.crackDensity, edgeDist)) * p.crackDensity * 0.75
	}

	// Ultra-fine satin micro-grain modulated by porosity.
	microGrain := tbonPeriodicFBM(u, v, tbonFreq(32, p.scale), tbonFreq(32, p.scale), 3, p.seed+419)
	patinaNoise := tbonPeriodicFBM(u, v, tbonFreq(3, p.scale), tbonFreq(3, p.scale), 3, p.seed+433)

	// Height: smooth satin surface with delicate Schreger relief and thin age checks.
	h := 0.78 + 0.05*(schreger-0.5) + 0.04*(dentinBand-0.5) + 0.03*p.porosity*(microGrain-0.5) - 0.28*checkMask
	height := tbonClamp01(h)

	// Albedo: warm alabaster cream ivory with honey-amber patina.
	pureIvory := [3]float64{0.96, 0.93, 0.85}
	warmCream := [3]float64{0.90, 0.83, 0.69}
	amberPatina := [3]float64{0.76, 0.62, 0.40}
	checkColor := [3]float64{0.44, 0.33, 0.20}

	albedo := tbonMixRGB(pureIvory, warmCream, tbonClamp01(0.25+0.35*schreger+0.25*dentinBand))
	albedo = tbonMixRGB(albedo, amberPatina, tbonClamp01(p.aging*(0.22+0.55*patinaNoise)))
	albedo = tbonMixRGB(albedo, checkColor, checkMask*0.70)
	albedo = tbonScaleScalarRGB(albedo, 0.97+0.05*p.porosity*(microGrain-0.5))

	ao := tbonClamp01(1.0 - 0.48*checkMask - 0.04*(1.0-schreger))
	albedo = tbonScaleScalarRGB(albedo, 0.72+0.28*ao)

	// Roughness: satin-polished ivory ~0.18-0.36, even glossier with high gloss.
	baseRough := 0.32 + 0.10*p.aging + 0.10*p.porosity*(microGrain-0.5) + 0.22*checkMask
	roughness := tbonClamp01(tbonMix(baseRough, 0.12+0.14*checkMask, 0.30+0.65*p.gloss))

	return tbonSample{
		albedo:    tbonClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
	}
}

// tbonEvalPorous synthesizes spongy trabecular/cancellous bone interior with fine
// cellular pores and dark marrow pockets.
func tbonEvalPorous(p tbonParams, u, v float64) tbonSample {
	// Slight organic warp so trabecular cells look biological rather than polygonal.
	wu := u + 0.025*(tbonPeriodicFBM(u, v, tbonFreq(5, p.scale), tbonFreq(5, p.scale), 3, p.seed+503)-0.5)
	wv := v + 0.025*(tbonPeriodicFBM(u, v, tbonFreq(5, p.scale), tbonFreq(5, p.scale), 3, p.seed+521)-0.5)

	// Primary trabecular foam lattice.
	c1 := tbonFreq(10+int(math.Round(8*p.porosity)), p.scale)
	d1, _, edge1, id1 := tbonPeriodicVoronoi(wu, wv, c1, c1, 0.88, p.seed+541)
	strutWidth1 := 0.16 - 0.07*p.porosity
	strut1 := 1.0 - tbonSmoothstep(strutWidth1*0.45, strutWidth1*1.35, edge1)

	// Secondary finer cancellous pores inside trabeculae and pockets.
	c2 := tbonFreq(22+int(math.Round(12*p.porosity)), p.scale)
	d2, _, edge2, _ := tbonPeriodicVoronoi(wu, wv, c2, c2, 0.86, p.seed+563)
	strut2 := 1.0 - tbonSmoothstep(0.05, 0.15, edge2)

	// Cavity depth: 1 inside marrow pocket, 0 on bone trabecular wall.
	cellDepth := 0.65 + 0.35*tbonHashFloat(id1)
	pore1 := tbonSmoothstep(0.06, 0.34, edge1) * (1.0 - tbonSmoothstep(0.45, 0.72, d1)*0.25) * cellDepth
	pore2 := tbonSmoothstep(0.06, 0.28, edge2) * (0.45 + 0.55*p.porosity)
	cavity := tbonClamp01(math.Max(pore1*(0.55+0.45*p.porosity), pore2*0.65*(1.0-strut1*0.65)))

	// Optional fracture lines slicing through trabecular struts.
	crack := 0.0
	if p.crackDensity > 0 {
		_, _, cEdge, _ := tbonPeriodicVoronoi(wu, wv, tbonFreq(4, p.scale), tbonFreq(4, p.scale), 0.82, p.seed+587)
		crack = (1.0 - tbonSmoothstep(0.0, 0.015+0.025*p.crackDensity, cEdge)) * p.crackDensity
	}

	grit := tbonPeriodicFBM(u, v, tbonFreq(32, p.scale), tbonFreq(32, p.scale), 3, p.seed+607)
	stain := tbonPeriodicFBM(u, v, tbonFreq(4, p.scale), tbonFreq(4, p.scale), 3, p.seed+619)

	// Height: elevated bright bone struts, deeply recessed marrow pockets.
	strutH := 0.76 + 0.14*strut1 + 0.06*strut2 + 0.05*(grit-0.5)
	pocketH := 0.10 + 0.08*(1.0-d2) + 0.04*(grit-0.5)
	height := tbonClamp01(tbonMix(strutH, pocketH, cavity) - 0.32*crack)

	// Albedo: pale cream trabeculae, reddish-brown dried marrow pockets.
	boneStrut := [3]float64{0.85, 0.78, 0.65}
	agedStrut := [3]float64{0.68, 0.56, 0.41}
	marrowMid := [3]float64{0.39, 0.23, 0.16}
	marrowDeep := [3]float64{0.18, 0.10, 0.07}

	strutCol := tbonMixRGB(boneStrut, agedStrut, tbonClamp01(0.20+0.65*p.aging*stain))
	marrowCol := tbonMixRGB(marrowMid, marrowDeep, tbonClamp01(0.35+0.50*cavity+0.25*p.aging))
	albedo := tbonMixRGB(strutCol, marrowCol, tbonSmoothstep(0.18, 0.82, cavity))
	albedo = tbonMixRGB(albedo, marrowDeep, crack*0.75)
	albedo = tbonScaleScalarRGB(albedo, 0.92+0.14*grit)

	ao := tbonClamp01(1.0 - 0.76*cavity - 0.45*crack)
	albedo = tbonScaleScalarRGB(albedo, 0.42+0.58*ao)

	// Roughness: porous cancellous bone is rough and matte (~0.74-0.94), modulated by gloss.
	baseRough := tbonMix(0.74+0.08*p.aging, 0.93, cavity) + 0.06*crack + 0.05*(grit-0.5)
	roughness := tbonClamp01(tbonMix(baseRough, 0.34+0.30*cavity, p.gloss*0.70))

	return tbonSample{
		albedo:    tbonClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
	}
}

// tbonEvalFossil synthesizes dark mineralized brown-and-ochre petrified dinosaur bone
// with crystalline amber/calcite mineral veins and high gloss.
func tbonEvalFossil(p tbonParams, u, v float64) tbonSample {
	// Longitudinal permineralized bone grain.
	warpV := 0.04 * (tbonPeriodicFBM(u, v, tbonFreq(3, p.scale), tbonFreq(3, p.scale), 3, p.seed+701) - 0.5)
	grain := tbonPeriodicFBM(u, v+warpV, tbonFreq(5, p.scale), tbonFreq(20, p.scale), 4, p.seed+719)
	mineralBlotch := tbonPeriodicFBM(u, v, tbonFreq(4, p.scale), tbonFreq(4, p.scale), 4, p.seed+733)

	// Crystalline amber/calcite mineral veins along fossil fracture lines.
	wu := u + 0.035*(tbonPeriodicFBM(u, v, tbonFreq(5, p.scale), tbonFreq(5, p.scale), 2, p.seed+751)-0.5)
	wv := v + 0.035*(tbonPeriodicFBM(u, v, tbonFreq(5, p.scale), tbonFreq(5, p.scale), 2, p.seed+769)-0.5)
	vCells := tbonFreq(5+int(math.Round(5*p.crackDensity)), p.scale)
	_, _, veinEdge, _ := tbonPeriodicVoronoi(wu, wv, vCells, vCells, 0.84, p.seed+787)
	veinWidth := 0.022 + 0.038*p.crackDensity
	veinMask := (1.0 - tbonSmoothstep(0.0, veinWidth, veinEdge)) * (0.25 + 0.75*p.crackDensity)
	veinCore := (1.0 - tbonSmoothstep(0.0, veinWidth*0.42, veinEdge)) * (0.25 + 0.75*p.crackDensity)

	// Mineralized osteon pores (tiny dark/ochre dots).
	poreMask := 0.0
	if p.porosity > 0 {
		pCells := tbonFreq(24, p.scale)
		d1, _, _, id := tbonPeriodicVoronoi(u, v, pCells, pCells, 0.85, p.seed+809)
		r := (0.12 + 0.20*p.porosity) * (0.5 + 0.5*tbonHashFloat(id))
		poreMask = (1.0 - tbonSmoothstep(r*0.4, r, d1)) * p.porosity
	}

	crystalSparkle := tbonPeriodicRidgedFBM(u, v, tbonFreq(24, p.scale), tbonFreq(24, p.scale), 2, p.seed+827)

	// Height: dense petrified bone with slight groove along veins and raised crystalline seam core.
	h := 0.62 + 0.14*(grain-0.5) + 0.10*(mineralBlotch-0.5) - 0.18*veinMask + 0.12*veinCore - 0.14*poreMask + 0.04*(crystalSparkle-0.5)
	height := tbonClamp01(h)

	// Albedo: dark espresso-brown & charcoal mineralized bone with ochre blotches and amber-gold crystal veins.
	darkFossil := [3]float64{0.20, 0.14, 0.10}
	midUmber := [3]float64{0.38, 0.25, 0.16}
	ochreMineral := [3]float64{0.62, 0.42, 0.21}
	amberVein := [3]float64{0.84, 0.60, 0.26}
	calciteCore := [3]float64{0.93, 0.82, 0.58}

	boneCol := tbonMixRGB(darkFossil, midUmber, tbonClamp01(0.30+0.60*grain))
	boneCol = tbonMixRGB(boneCol, ochreMineral, tbonClamp01(mineralBlotch*(0.35+0.45*p.aging)))
	boneCol = tbonMixRGB(boneCol, darkFossil, poreMask*0.55)

	veinCol := tbonMixRGB(amberVein, calciteCore, tbonClamp01(veinCore*0.65+crystalSparkle*0.35))
	albedo := tbonMixRGB(boneCol, veinCol, veinMask*0.88)

	ao := tbonClamp01(1.0 - 0.28*(veinMask-veinCore*0.6) - 0.26*poreMask - 0.08*(1.0-grain))
	albedo = tbonScaleScalarRGB(albedo, 0.65+0.35*ao)

	// Roughness: naturally glossy polished fossil ~0.20-0.42, crystalline veins extra glassy.
	baseRough := 0.36 + 0.12*p.aging*(1.0-mineralBlotch) + 0.14*poreMask - 0.16*veinMask
	roughness := tbonClamp01(tbonMix(baseRough, 0.10+0.08*poreMask, 0.28+0.68*p.gloss))

	return tbonSample{
		albedo:    tbonClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
	}
}

// tbonEvalOssuary synthesizes a dense medieval catacomb stacked femur/rib bone wall
// with deep mortar/shadow gaps between horizontal bone rows.
func tbonEvalOssuary(p tbonParams, u, v float64) tbonSample {
	rows := max(4, tbonFreq(6, p.scale))
	cols := max(2, tbonFreq(3, p.scale))

	// Subtle organic undulation so stacked bone rows settle naturally.
	wobbleV := 0.08 * (tbonPeriodicFBM(u, v, tbonFreq(3, p.scale), tbonFreq(3, p.scale), 2, p.seed+907) - 0.5)
	vScaled := v*float64(rows) + wobbleV
	rowF := math.Floor(vScaled)
	rowFrac := vScaled - rowF
	row := tbonMod(int(rowF), rows)

	// Per-row horizontal running-bond stagger (strictly periodic in U and V).
	rowShift := 0.5*float64(row%2) + 0.24*(tbonHashFloat(tbonHash2D(row, 19, p.seed+919))-0.5)
	uScaled := u*float64(cols) + rowShift
	colF := math.Floor(uScaled)
	colFrac := uScaled - colF
	col := tbonMod(int(colF), cols)

	boneHash := tbonHash2D(col, row, p.seed+941)
	boneTone := tbonHashFloat(boneHash)
	boneHeightBias := (tbonHashFloat(tbonHash2D(col, row, p.seed+967)) - 0.5) * 0.12
	boneThick := 0.76 + 0.16*tbonHashFloat(tbonHash2D(col, row, p.seed+983))

	// Slight epiphysis flare near bone ends (colFrac near 0 or 1) like stacked femurs.
	endDist := math.Min(colFrac, 1.0-colFrac)
	epiphysisFlare := 0.14 * (1.0 - tbonSmoothstep(0.05, 0.24, endDist))
	halfRadY := tbonClamp01(0.46*boneThick + epiphysisFlare)

	// Centered distance across cylindrical bone shaft in Y and bone end-cap in X.
	dy := math.Abs(rowFrac-0.5) / math.Max(0.20, halfRadY)
	endGap := 0.055
	endMask := tbonSmoothstep(endGap*0.5, endGap+0.09, endDist)

	// Cylindrical shaft profile: smooth circular arch across the bone diameter.
	var cylProfile float64
	if dy < 1.0 {
		cylProfile = math.Sqrt(math.Max(0, 1.0-dy*dy))
	}
	boneMask := tbonClamp01(tbonSmoothstep(0.05, 0.26, cylProfile) * endMask)

	// Surface details on each bone: longitudinal striations, hairline cracks, micro-pores.
	striation := tbonPeriodicFBM(u, v, tbonFreq(4, p.scale), tbonFreq(28, p.scale), 3, p.seed+1009)
	crack := 0.0
	if p.crackDensity > 0 {
		_, _, edgeDist, _ := tbonPeriodicVoronoi(u, v, tbonFreq(6, p.scale), tbonFreq(10, p.scale), 0.82, p.seed+1031)
		crack = (1.0 - tbonSmoothstep(0.0, 0.014+0.024*p.crackDensity, edgeDist)) * p.crackDensity * boneMask
	}
	pore := 0.0
	if p.porosity > 0 {
		pCells := tbonFreq(24, p.scale)
		d1, _, _, id := tbonPeriodicVoronoi(u, v, pCells, pCells, 0.85, p.seed+1049)
		r := (0.12 + 0.18*p.porosity) * (0.5 + 0.5*tbonHashFloat(id))
		pore = (1.0 - tbonSmoothstep(r*0.4, r, d1)) * p.porosity * boneMask
	}
	grime := tbonPeriodicFBM(u, v, tbonFreq(8, p.scale), tbonFreq(8, p.scale), 3, p.seed+1069)

	// Height: rounded bone shafts protrude strongly; deep dark shadow gaps between rows.
	shaftH := 0.34 + 0.56*cylProfile*endMask + boneHeightBias + 0.05*(striation-0.5) - 0.24*crack - 0.14*pore
	gapH := 0.05 + 0.04*grime
	height := tbonClamp01(tbonMix(gapH, shaftH, boneMask))

	// Albedo: aged catacomb bones in varied pale cream/ochre/soot tones vs deep dark mortar gaps.
	paleBone := [3]float64{0.84, 0.78, 0.67}
	dustyBone := [3]float64{0.66, 0.57, 0.43}
	sootBone := [3]float64{0.44, 0.37, 0.28}
	gapShadow := [3]float64{0.11, 0.09, 0.07}

	boneCol := tbonMixRGB(paleBone, dustyBone, tbonClamp01(0.20+0.65*boneTone+0.15*(1.0-striation)))
	boneCol = tbonMixRGB(boneCol, sootBone, tbonClamp01(p.aging*(0.20+0.55*grime)+(1.0-cylProfile)*0.30))
	boneCol = tbonMixRGB(boneCol, gapShadow, crack*0.65+pore*0.35)

	albedo := tbonMixRGB(gapShadow, boneCol, boneMask)

	// Deep AO inside catacomb gaps and along lower cylindrical sides of stacked bones.
	ao := tbonClamp01(tbonMix(0.14, 0.48+0.52*cylProfile, boneMask) - 0.45*crack - 0.25*pore)
	albedo = tbonScaleScalarRGB(albedo, 0.45+0.55*ao)

	// Roughness: dusty catacomb bones ~0.72-0.86, mortar/shadow gaps very rough ~0.94.
	boneRough := 0.72 + 0.12*p.aging + 0.10*crack + 0.08*pore + 0.05*(grime-0.5)
	baseRough := tbonMix(0.94, boneRough, boneMask)
	roughness := tbonClamp01(tbonMix(baseRough, tbonMix(0.70, 0.26, boneMask), p.gloss*0.72))

	return tbonSample{
		albedo:    tbonClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
	}
}

// --- Strictly periodic seamless noise & Voronoi primitives ---

func tbonPeriodicNoise(u, v float64, freqX, freqY int, seed int64) float64 {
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

	x0 := tbonMod(ix, freqX)
	x1 := tbonMod(ix+1, freqX)
	y0 := tbonMod(iy, freqY)
	y1 := tbonMod(iy+1, freqY)

	n00 := tbonHashFloat(tbonHash2D(x0, y0, seed))
	n10 := tbonHashFloat(tbonHash2D(x1, y0, seed))
	n01 := tbonHashFloat(tbonHash2D(x0, y1, seed))
	n11 := tbonHashFloat(tbonHash2D(x1, y1, seed))

	nx0 := n00 + (n10-n00)*ux
	nx1 := n01 + (n11-n01)*ux
	return nx0 + (nx1-nx0)*uy
}

func tbonPeriodicFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := freqX, freqY
	for i := range octaves {
		sum += amp * tbonPeriodicNoise(u, v, fx, fy, seed+int64(i)*97)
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

func tbonPeriodicRidgedFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := freqX, freqY
	for i := range octaves {
		n := tbonPeriodicNoise(u, v, fx, fy, seed+int64(i)*131)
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

func tbonPeriodicVoronoi(u, v float64, cellsX, cellsY int, jitter float64, seed int64) (d1, d2, edgeDist float64, cellID uint64) {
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
			nx := tbonMod(cx+dx, cellsX)
			ny := tbonMod(cy+dy, cellsY)
			h1 := tbonHash2D(nx, ny, seed)
			h2 := tbonHash2D(nx, ny, seed+199)
			ox := 0.5 + (tbonHashFloat(h1)-0.5)*jitter
			oy := 0.5 + (tbonHashFloat(h2)-0.5)*jitter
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

func tbonHash2D(x, y int, seed int64) uint64 {
	h := uint64(seed) ^ 0x517cc1b727220a95
	h ^= uint64(int64(x)) * 0x9e3779b97f4a7c15
	h = tbonHashU64(h)
	h ^= uint64(int64(y)) * 0xbf58476d1ce4e5b9
	return tbonHashU64(h)
}

func tbonHashU64(x uint64) uint64 {
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	return x
}

func tbonHashFloat(h uint64) float64 {
	return float64(h&0xffffff) / float64(0x1000000)
}

func tbonMod(a, n int) int {
	m := a % n
	if m < 0 {
		m += n
	}
	return m
}

func tbonSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := tbonClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tbonMix(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tbonMixRGB(a, b [3]float64, t float64) [3]float64 {
	t = tbonClamp01(t)
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tbonScaleScalarRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{c[0] * s, c[1] * s, c[2] * s}
}

func tbonClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tbonClampRGB(c [3]float64) [3]float64 {
	return [3]float64{tbonClamp01(c[0]), tbonClamp01(c[1]), tbonClamp01(c[2])}
}

func tbonQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tbonClamp01(v) * 255.0))
}

func tbonRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
