package mediaexr

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// TexBambooPreset names a procedural bamboo surface preset.
type TexBambooPreset string

const (
	TexBambooStalks TexBambooPreset = "stalks"
	TexBambooWoven  TexBambooPreset = "woven"
	TexBambooGreen  TexBambooPreset = "green"
	TexBambooSmoked TexBambooPreset = "smoked"
	TexBambooFence  TexBambooPreset = "fence"
)

// TexBambooMode names the primary PBR output channel synthesized by GenerateTexBamboo.
type TexBambooMode string

const (
	TexBambooModeAlbedo    TexBambooMode = "albedo"
	TexBambooModeNormal    TexBambooMode = "normal"
	TexBambooModeRoughness TexBambooMode = "roughness"
	TexBambooModeHeight    TexBambooMode = "height"
	TexBambooModeAO        TexBambooMode = "ao"
)

// Parameter bounds and defaults for GenerateTexBamboo and GenerateTexBambooFiles.
const (
	DefaultTexBambooWidth         = 512
	DefaultTexBambooHeight        = 512
	MinTexBambooDim               = 16
	MaxTexBambooDim               = 4096
	DefaultTexBambooPreset        = TexBambooStalks
	DefaultTexBambooMode          = TexBambooModeAlbedo
	DefaultTexBambooPoles         = 8
	MinTexBambooPoles             = 2
	MaxTexBambooPoles             = 32
	DefaultTexBambooNodeFreq      = 3.0
	MinTexBambooNodeFreq          = 1.0
	MaxTexBambooNodeFreq          = 12.0
	DefaultTexBambooFiberStrength = 0.55
	MinTexBambooFiberStrength     = 0.0
	MaxTexBambooFiberStrength     = 1.0
	DefaultTexBambooWeathering    = 0.25
	MinTexBambooWeathering        = 0.0
	MaxTexBambooWeathering        = 1.0
	DefaultTexBambooGloss         = 0.65
	MinTexBambooGloss             = 0.0
	MaxTexBambooGloss             = 1.0
	DefaultTexBambooSeed          = int64(1)
)

// ListTexBambooPresets returns all supported bamboo presets in canonical order.
func ListTexBambooPresets() []string {
	return []string{
		string(TexBambooStalks),
		string(TexBambooWoven),
		string(TexBambooGreen),
		string(TexBambooSmoked),
		string(TexBambooFence),
	}
}

// ParseTexBambooPreset validates and normalizes a bamboo preset name.
func ParseTexBambooPreset(raw string) (TexBambooPreset, error) {
	p := TexBambooPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexBambooStalks, TexBambooWoven, TexBambooGreen, TexBambooSmoked, TexBambooFence:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex bamboo preset %q (want %s)", raw, strings.Join(ListTexBambooPresets(), ", "))
	}
}

// ListTexBambooModes returns all supported bamboo PBR output modes in canonical order.
func ListTexBambooModes() []string {
	return []string{
		string(TexBambooModeAlbedo),
		string(TexBambooModeNormal),
		string(TexBambooModeRoughness),
		string(TexBambooModeHeight),
		string(TexBambooModeAO),
	}
}

// ParseTexBambooMode validates and normalizes a bamboo output channel mode.
func ParseTexBambooMode(raw string) (TexBambooMode, error) {
	m := TexBambooMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexBambooModeAlbedo, TexBambooModeNormal, TexBambooModeRoughness, TexBambooModeHeight, TexBambooModeAO:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex bamboo mode %q (want %s)", raw, strings.Join(ListTexBambooModes(), ", "))
	}
}

// TexBambooOptions configures GenerateTexBamboo, GenerateTexBambooSet, and GenerateTexBambooFiles.
// Zero-value fields use defaults; set FiberStrengthSet, WeatheringSet, or GlossSet to pass 0 explicitly.
type TexBambooOptions struct {
	Width            int
	Height           int
	Preset           TexBambooPreset
	Mode             TexBambooMode
	Poles            int
	NodeFreq         float64
	FiberStrength    float64
	FiberStrengthSet bool
	Weathering       float64
	WeatheringSet    bool
	Gloss            float64
	GlossSet         bool
	Seed             int64
}

// DefaultTexBambooOptions returns TexBambooOptions populated with defaults.
func DefaultTexBambooOptions() TexBambooOptions {
	return TexBambooOptions{
		Width:            DefaultTexBambooWidth,
		Height:           DefaultTexBambooHeight,
		Preset:           DefaultTexBambooPreset,
		Mode:             DefaultTexBambooMode,
		Poles:            DefaultTexBambooPoles,
		NodeFreq:         DefaultTexBambooNodeFreq,
		FiberStrength:    DefaultTexBambooFiberStrength,
		FiberStrengthSet: true,
		Weathering:       DefaultTexBambooWeathering,
		WeatheringSet:    true,
		Gloss:            DefaultTexBambooGloss,
		GlossSet:         true,
		Seed:             DefaultTexBambooSeed,
	}
}

// TexBambooOutputs specifies the primary output path and optional companion PBR map paths.
type TexBambooOutputs struct {
	Primary   string
	Normal    string
	Roughness string
	Height    string
	AO        string
}

// TexBambooMaps holds the rendered PBR maps from a single evaluation pass.
type TexBambooMaps struct {
	Primary   *image.NRGBA
	Albedo    *image.NRGBA
	Normal    *image.NRGBA
	Roughness *image.NRGBA
	Height    *image.NRGBA
	AO        *image.NRGBA
}

// TexBambooReport summarizes a generated seamless procedural bamboo PBR texture set.
type TexBambooReport struct {
	Output           string  `json:"output,omitempty"`
	OutNormal        string  `json:"outNormal,omitempty"`
	OutRoughness     string  `json:"outRoughness,omitempty"`
	OutHeight        string  `json:"outHeight,omitempty"`
	OutAO            string  `json:"outAO,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Preset           string  `json:"preset"`
	Mode             string  `json:"mode"`
	Poles            int     `json:"poles"`
	NodeFreq         float64 `json:"nodeFreq"`
	FiberStrength    float64 `json:"fiberStrength"`
	Weathering       float64 `json:"weathering"`
	Gloss            float64 `json:"gloss"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tbmbParams struct {
	width         int
	height        int
	preset        TexBambooPreset
	mode          TexBambooMode
	poles         int
	weaveCount    int
	nodeFreq      float64
	nodeCount     int
	fiberStrength float64
	weathering    float64
	gloss         float64
	seed          int64
	poleEdges     []float64
}

type tbmbSample struct {
	albedo    [3]float64
	height    float64
	roughness float64
	ao        float64
}

// GenerateTexBamboo synthesizes a single seamless procedural bamboo PBR map
// according to opts.Mode.
func GenerateTexBamboo(opts TexBambooOptions) (*image.NRGBA, TexBambooReport, error) {
	p, err := tbmbResolveParams(opts)
	if err != nil {
		return nil, TexBambooReport{}, err
	}
	wantAlbedo := p.mode == TexBambooModeAlbedo
	wantNormal := p.mode == TexBambooModeNormal
	wantRoughness := p.mode == TexBambooModeRoughness
	wantHeight := p.mode == TexBambooModeHeight
	wantAO := p.mode == TexBambooModeAO

	maps, report := tbmbRender(p, wantAlbedo, wantNormal, wantRoughness, wantHeight, wantAO)
	return maps.Primary, report, nil
}

// GenerateTexBambooSet synthesizes the primary mode image plus any requested
// companion PBR maps (normal, roughness, height, AO) in a single evaluation pass.
func GenerateTexBambooSet(opts TexBambooOptions, wantNormal, wantRoughness, wantHeight, wantAO bool) (TexBambooMaps, TexBambooReport, error) {
	p, err := tbmbResolveParams(opts)
	if err != nil {
		return TexBambooMaps{}, TexBambooReport{}, err
	}
	wantAlbedo := p.mode == TexBambooModeAlbedo
	if p.mode == TexBambooModeNormal {
		wantNormal = true
	}
	if p.mode == TexBambooModeRoughness {
		wantRoughness = true
	}
	if p.mode == TexBambooModeHeight {
		wantHeight = true
	}
	if p.mode == TexBambooModeAO {
		wantAO = true
	}
	maps, report := tbmbRender(p, wantAlbedo, wantNormal, wantRoughness, wantHeight, wantAO)
	return maps, report, nil
}

// GenerateTexBambooFiles generates a seamless bamboo texture and writes the
// primary PNG plus any requested companion PBR maps atomically.
func GenerateTexBambooFiles(out TexBambooOutputs, opts TexBambooOptions) (TexBambooReport, error) {
	if strings.TrimSpace(out.Primary) == "" {
		return TexBambooReport{}, fmt.Errorf("media: primary output path is required")
	}
	wantNormal := strings.TrimSpace(out.Normal) != ""
	wantRoughness := strings.TrimSpace(out.Roughness) != ""
	wantHeight := strings.TrimSpace(out.Height) != ""
	wantAO := strings.TrimSpace(out.AO) != ""

	maps, report, err := GenerateTexBambooSet(opts, wantNormal, wantRoughness, wantHeight, wantAO)
	if err != nil {
		return TexBambooReport{}, err
	}

	if err := tbmbWritePNGFile(out.Primary, maps.Primary); err != nil {
		return TexBambooReport{}, err
	}
	report.Output = out.Primary

	if wantNormal {
		if err := tbmbWritePNGFile(out.Normal, maps.Normal); err != nil {
			return TexBambooReport{}, err
		}
		report.OutNormal = out.Normal
	}
	if wantRoughness {
		if err := tbmbWritePNGFile(out.Roughness, maps.Roughness); err != nil {
			return TexBambooReport{}, err
		}
		report.OutRoughness = out.Roughness
	}
	if wantHeight {
		if err := tbmbWritePNGFile(out.Height, maps.Height); err != nil {
			return TexBambooReport{}, err
		}
		report.OutHeight = out.Height
	}
	if wantAO {
		if err := tbmbWritePNGFile(out.AO, maps.AO); err != nil {
			return TexBambooReport{}, err
		}
		report.OutAO = out.AO
	}
	return report, nil
}

func tbmbWritePNGFile(path string, img *image.NRGBA) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return WritePNG(path, img)
}

func tbmbResolveParams(opts TexBambooOptions) (tbmbParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexBambooWidth
	}
	if w < MinTexBambooDim || w > MaxTexBambooDim {
		return tbmbParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexBambooDim, MaxTexBambooDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexBambooHeight
	}
	if h < MinTexBambooDim || h > MaxTexBambooDim {
		return tbmbParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexBambooDim, MaxTexBambooDim, h)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexBambooPreset
	}
	preset, err := ParseTexBambooPreset(string(preset))
	if err != nil {
		return tbmbParams{}, fmt.Errorf("media: %w", err)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexBambooMode
	}
	mode, err = ParseTexBambooMode(string(mode))
	if err != nil {
		return tbmbParams{}, fmt.Errorf("media: %w", err)
	}

	poles := opts.Poles
	if poles == 0 {
		poles = DefaultTexBambooPoles
	}
	if poles < MinTexBambooPoles || poles > MaxTexBambooPoles {
		return tbmbParams{}, fmt.Errorf("media: poles must be between %d and %d, got %d", MinTexBambooPoles, MaxTexBambooPoles, poles)
	}

	nodeFreq := opts.NodeFreq
	if nodeFreq == 0 {
		nodeFreq = DefaultTexBambooNodeFreq
	}
	if math.IsNaN(nodeFreq) || math.IsInf(nodeFreq, 0) || nodeFreq < MinTexBambooNodeFreq || nodeFreq > MaxTexBambooNodeFreq {
		return tbmbParams{}, fmt.Errorf("media: nodeFreq must be between %g and %g, got %v", MinTexBambooNodeFreq, MaxTexBambooNodeFreq, nodeFreq)
	}

	fiber := opts.FiberStrength
	if !opts.FiberStrengthSet && fiber == 0 {
		fiber = DefaultTexBambooFiberStrength
	}
	if math.IsNaN(fiber) || math.IsInf(fiber, 0) || fiber < MinTexBambooFiberStrength || fiber > MaxTexBambooFiberStrength {
		return tbmbParams{}, fmt.Errorf("media: fiberStrength must be between %g and %g, got %v", MinTexBambooFiberStrength, MaxTexBambooFiberStrength, fiber)
	}

	weathering := opts.Weathering
	if !opts.WeatheringSet && weathering == 0 {
		weathering = DefaultTexBambooWeathering
	}
	if math.IsNaN(weathering) || math.IsInf(weathering, 0) || weathering < MinTexBambooWeathering || weathering > MaxTexBambooWeathering {
		return tbmbParams{}, fmt.Errorf("media: weathering must be between %g and %g, got %v", MinTexBambooWeathering, MaxTexBambooWeathering, weathering)
	}

	gloss := opts.Gloss
	if !opts.GlossSet && gloss == 0 {
		gloss = DefaultTexBambooGloss
	}
	if math.IsNaN(gloss) || math.IsInf(gloss, 0) || gloss < MinTexBambooGloss || gloss > MaxTexBambooGloss {
		return tbmbParams{}, fmt.Errorf("media: gloss must be between %g and %g, got %v", MinTexBambooGloss, MaxTexBambooGloss, gloss)
	}

	// Integer node count per tile guarantees strict vertical periodicity.
	nodeCount := max(1, int(math.Round(nodeFreq)))

	// 2-over-2 twill herringbone weave requires a multiple of 4 strips for strict 2D periodicity.
	weaveCount := ((poles + 2) / 4) * 4
	if weaveCount < 4 {
		weaveCount = 4
	}

	// Build strictly periodic jittered pole edges across [0, 1) shifted by half a pole
	// so u=0 and u=1 fall on the smooth crown of a pole rather than straddling a steep crevice.
	poleEdges := make([]float64, poles+1)
	jitterAmp := 0.13
	if preset == TexBambooSmoked {
		jitterAmp = 0.04
	}
	for i := range poles {
		j := (tbmbHash2F(i, 17, opts.Seed+503) - 0.5) * 2.0 * jitterAmp
		poleEdges[i] = (float64(i) + 0.5 + j) / float64(poles)
	}
	poleEdges[poles] = poleEdges[0] + 1.0

	return tbmbParams{
		width:         w,
		height:        h,
		preset:        preset,
		mode:          mode,
		poles:         poles,
		weaveCount:    weaveCount,
		nodeFreq:      nodeFreq,
		nodeCount:     nodeCount,
		fiberStrength: fiber,
		weathering:    weathering,
		gloss:         gloss,
		seed:          opts.Seed,
		poleEdges:     poleEdges,
	}, nil
}

func tbmbRender(p tbmbParams, wantAlbedo, wantNormal, wantRoughness, wantHeight, wantAO bool) (TexBambooMaps, TexBambooReport) {
	rect := image.Rect(0, 0, p.width, p.height)
	var maps TexBambooMaps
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

	needHeightBuf := wantNormal || wantAO
	var heightBuf []float64
	var baseAOBuf []float64
	if needHeightBuf {
		heightBuf = make([]float64, p.width*p.height)
	}
	if wantAO {
		baseAOBuf = make([]float64, p.width*p.height)
	}

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)
	roughSum := 0.0
	aoSum := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowIdx := y * p.width
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := tbmbEval(p, u, v)
			roughSum += s.roughness
			aoSum += s.ao

			if needHeightBuf {
				heightBuf[rowIdx+x] = s.height
			}
			if wantAO {
				baseAOBuf[rowIdx+x] = s.ao
			}

			if maps.Albedo != nil {
				o := y*maps.Albedo.Stride + x*4
				maps.Albedo.Pix[o+0] = tbmbQuantizeU8(s.albedo[0])
				maps.Albedo.Pix[o+1] = tbmbQuantizeU8(s.albedo[1])
				maps.Albedo.Pix[o+2] = tbmbQuantizeU8(s.albedo[2])
				maps.Albedo.Pix[o+3] = 255
			}
			if maps.Roughness != nil {
				g := tbmbQuantizeU8(s.roughness)
				o := y*maps.Roughness.Stride + x*4
				maps.Roughness.Pix[o+0] = g
				maps.Roughness.Pix[o+1] = g
				maps.Roughness.Pix[o+2] = g
				maps.Roughness.Pix[o+3] = 255
			}
			if maps.Height != nil {
				g := tbmbQuantizeU8(s.height)
				o := y*maps.Height.Stride + x*4
				maps.Height.Pix[o+0] = g
				maps.Height.Pix[o+1] = g
				maps.Height.Pix[o+2] = g
				maps.Height.Pix[o+3] = 255
			}
		}
	}

	// Second pass: periodic Sobel tangent-space normal map from height buffer.
	if maps.Normal != nil {
		// Scale normal strength relative to resolution so slopes look consistent across sizes.
		scale := 3.2 * (float64(min(p.width, p.height)) / 256.0)
		if scale < 1.8 {
			scale = 1.8
		}
		if scale > 6.5 {
			scale = 6.5
		}
		for y := range p.height {
			ym := tbmbMod(y-1, p.height) * p.width
			yc := y * p.width
			yp := tbmbMod(y+1, p.height) * p.width
			for x := range p.width {
				xm := tbmbMod(x-1, p.width)
				xp := tbmbMod(x+1, p.width)

				hTL := heightBuf[ym+xm]
				hT := heightBuf[ym+x]
				hTR := heightBuf[ym+xp]
				hL := heightBuf[yc+xm]
				hR := heightBuf[yc+xp]
				hBL := heightBuf[yp+xm]
				hB := heightBuf[yp+x]
				hBR := heightBuf[yp+xp]

				dhdx := (hTR + 2.0*hR + hBR) - (hTL + 2.0*hL + hBL)
				dhdy := (hBL + 2.0*hB + hBR) - (hTL + 2.0*hT + hTR)

				nx := -dhdx * scale
				ny := -dhdy * scale
				nz := 1.0
				invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)

				o := y*maps.Normal.Stride + x*4
				maps.Normal.Pix[o+0] = tbmbQuantizeU8(0.5*nx*invLen + 0.5)
				maps.Normal.Pix[o+1] = tbmbQuantizeU8(0.5*ny*invLen + 0.5)
				maps.Normal.Pix[o+2] = tbmbQuantizeU8(0.5*nz*invLen + 0.5)
				maps.Normal.Pix[o+3] = 255
			}
		}
	}

	// Second pass: combine analytic crevice AO with periodic height-cavity AO.
	if maps.AO != nil {
		aoSum = 0.0
		r1 := max(1, min(p.width, p.height)/64)
		r2 := max(2, min(p.width, p.height)/24)
		for y := range p.height {
			rowIdx := y * p.width
			for x := range p.width {
				hc := heightBuf[rowIdx+x]
				occ := 0.0
				for _, rad := range [2]int{r1, r2} {
					ym := tbmbMod(y-rad, p.height) * p.width
					yp := tbmbMod(y+rad, p.height) * p.width
					xm := tbmbMod(x-rad, p.width)
					xp := tbmbMod(x+rad, p.width)
					avg := 0.25 * (heightBuf[rowIdx+xm] + heightBuf[rowIdx+xp] + heightBuf[ym+x] + heightBuf[yp+x])
					if diff := avg - hc; diff > 0 {
						occ += diff
					}
				}
				cavityAO := tbmbClamp01(1.0 - occ*1.35)
				finalAO := tbmbClamp01(baseAOBuf[rowIdx+x] * (0.65 + 0.35*cavityAO))
				aoSum += finalAO

				g := tbmbQuantizeU8(finalAO)
				o := y*maps.AO.Stride + x*4
				maps.AO.Pix[o+0] = g
				maps.AO.Pix[o+1] = g
				maps.AO.Pix[o+2] = g
				maps.AO.Pix[o+3] = 255
			}
		}
	}

	switch p.mode {
	case TexBambooModeNormal:
		maps.Primary = maps.Normal
	case TexBambooModeRoughness:
		maps.Primary = maps.Roughness
	case TexBambooModeHeight:
		maps.Primary = maps.Height
	case TexBambooModeAO:
		maps.Primary = maps.AO
	default:
		maps.Primary = maps.Albedo
	}

	totalPx := float64(p.width * p.height)
	meanLuma := tbmbMeanLuma(maps.Primary)
	hSeam, vSeam := tbmbSeamMAE(maps.Primary)

	report := TexBambooReport{
		Width:            p.width,
		Height:           p.height,
		Preset:           string(p.preset),
		Mode:             string(p.mode),
		Poles:            p.poles,
		NodeFreq:         p.nodeFreq,
		FiberStrength:    p.fiberStrength,
		Weathering:       p.weathering,
		Gloss:            p.gloss,
		Seed:             p.seed,
		MeanLuminance:    tbmbRound6(meanLuma),
		MeanRoughness:    tbmbRound6(roughSum / totalPx),
		MeanAO:           tbmbRound6(aoSum / totalPx),
		SeamlessEdgeDiff: tbmbRound6(0.5 * (hSeam + vSeam)),
	}
	return maps, report
}

func tbmbEval(p tbmbParams, u, v float64) tbmbSample {
	u -= math.Floor(u)
	v -= math.Floor(v)

	switch p.preset {
	case TexBambooWoven:
		return tbmbEvalWoven(p, u, v)
	case TexBambooFence:
		return tbmbEvalFence(p, u, v)
	default:
		return tbmbEvalCulms(p, u, v)
	}
}

// tbmbLookupPole maps periodic u in [0,1) to (poleIdx, localX in [0,1]).
func tbmbLookupPole(p tbmbParams, u float64) (int, float64) {
	uShift := u
	if uShift < p.poleEdges[0] {
		uShift += 1.0
	} else if uShift >= p.poleEdges[p.poles] {
		uShift -= 1.0
	}
	for i := range p.poles {
		if uShift >= p.poleEdges[i] && uShift < p.poleEdges[i+1] {
			w := p.poleEdges[i+1] - p.poleEdges[i]
			return i, (uShift - p.poleEdges[i]) / w
		}
	}
	last := p.poles - 1
	w := p.poleEdges[last+1] - p.poleEdges[last]
	return last, tbmbClamp01((uShift - p.poleEdges[last]) / w)
}

type tbmbPalette struct {
	baseA     [3]float64
	baseB     [3]float64
	fiberDark [3]float64
	nodeLight [3]float64
	nodeDark  [3]float64
	crevice   [3]float64
	weatherA  [3]float64
	weatherB  [3]float64
}

func tbmbPaletteFor(preset TexBambooPreset) tbmbPalette {
	switch preset {
	case TexBambooGreen:
		return tbmbPalette{
			baseA:     [3]float64{0.31, 0.56, 0.22}, // vibrant tropical green
			baseB:     [3]float64{0.46, 0.67, 0.30}, // sun-lit yellow-green
			fiberDark: [3]float64{0.18, 0.37, 0.13}, // deep chlorophyll striation
			nodeLight: [3]float64{0.78, 0.84, 0.59}, // pale waxy nodal sheath ring
			nodeDark:  [3]float64{0.20, 0.31, 0.14}, // nodal groove shadow
			crevice:   [3]float64{0.08, 0.14, 0.06}, // deep inter-culm gap
			weatherA:  [3]float64{0.66, 0.69, 0.44}, // pale dry variegation
			weatherB:  [3]float64{0.44, 0.41, 0.24}, // brownish age freckle
		}
	case TexBambooSmoked:
		return tbmbPalette{
			baseA:     [3]float64{0.24, 0.15, 0.09}, // dark roasted espresso
			baseB:     [3]float64{0.38, 0.24, 0.14}, // caramelized amber-brown
			fiberDark: [3]float64{0.11, 0.06, 0.04}, // charred vascular grain
			nodeLight: [3]float64{0.44, 0.29, 0.17}, // toasted nodal ridge
			nodeDark:  [3]float64{0.08, 0.05, 0.03}, // charred nodal groove
			crevice:   [3]float64{0.04, 0.025, 0.018},
			weatherA:  [3]float64{0.34, 0.26, 0.18}, // smoky ash patina
			weatherB:  [3]float64{0.14, 0.09, 0.06}, // deep scorch blotch
		}
	case TexBambooFence:
		return tbmbPalette{
			baseA:     [3]float64{0.72, 0.60, 0.37}, // weathered golden Japanese bamboo
			baseB:     [3]float64{0.61, 0.52, 0.31}, // olive-tan seasoned culm
			fiberDark: [3]float64{0.41, 0.32, 0.18},
			nodeLight: [3]float64{0.81, 0.72, 0.50},
			nodeDark:  [3]float64{0.30, 0.23, 0.13},
			crevice:   [3]float64{0.12, 0.09, 0.05},
			weatherA:  [3]float64{0.64, 0.61, 0.50}, // silvered garden patina
			weatherB:  [3]float64{0.36, 0.29, 0.19}, // dark rain stain
		}
	default: // TexBambooStalks
		return tbmbPalette{
			baseA:     [3]float64{0.79, 0.65, 0.40}, // warm golden bamboo
			baseB:     [3]float64{0.67, 0.52, 0.29}, // rich honey-tan bamboo
			fiberDark: [3]float64{0.47, 0.34, 0.17},
			nodeLight: [3]float64{0.87, 0.77, 0.55},
			nodeDark:  [3]float64{0.34, 0.24, 0.12},
			crevice:   [3]float64{0.15, 0.10, 0.05},
			weatherA:  [3]float64{0.78, 0.73, 0.59}, // sun-bleached straw patch
			weatherB:  [3]float64{0.44, 0.33, 0.19}, // dark age freckle
		}
	}
}

// tbmbEvalCulms evaluates vertical cylindrical bamboo poles (stalks, green, smoked, and fence base).
func tbmbEvalCulms(p tbmbParams, u, v float64) tbmbSample {
	pal := tbmbPaletteFor(p.preset)
	poleIdx, lx := tbmbLookupPole(p, u)

	// Per-pole deterministic variations (strictly periodic in poleIdx).
	toneR := tbmbHash2F(poleIdx, 101, p.seed)
	brightR := tbmbHash2F(poleIdx, 211, p.seed) - 0.5
	nodePhase := tbmbHash2F(poleIdx, 307, p.seed)
	heightBias := (tbmbHash2F(poleIdx, 409, p.seed) - 0.5) * 0.05

	// Horizontal distance from pole center in [-1, 1].
	cx := 2.0*lx - 1.0
	absX := math.Abs(cx)

	// Crevice gap mask at pole edges.
	gapWidth := 0.055
	if p.preset == TexBambooSmoked {
		gapWidth = 0.04
	}
	poleMask := 1.0 - tbmbSmoothstep(1.0-gapWidth-0.025, 1.0-gapWidth+0.025, absX)

	// Cylindrical cross-section (or slightly flattened chamfered slat for smoked preset).
	normX := tbmbClamp01(absX / (1.0 - gapWidth))
	cyl := math.Sqrt(math.Max(0.0, 1.0-normX*normX))
	if p.preset == TexBambooSmoked {
		// Smoked bamboo slats: flatter crown with smooth beveled shoulders.
		flat := 1.0 - tbmbSmoothstep(0.72, 1.0, normX)*0.75
		cyl = tbmbLerp(cyl, flat, 0.58)
	}

	// Strictly periodic node rings along v with per-pole staggered phase.
	nv := v*float64(p.nodeCount) + nodePhase
	nvFrac := nv - math.Floor(nv)
	// Signed distance to nearest node ring in [-0.5, 0.5].
	dNode := nvFrac - 0.5
	if dNode < -0.5 {
		dNode += 1.0
	}
	absNode := math.Abs(dNode)

	// Double-ridge bamboo nodal ring + narrow recessed sheath groove.
	nodeGroove := math.Exp(-math.Pow(absNode/0.016, 2.0))
	nodeRidge1 := math.Exp(-math.Pow((dNode-0.024)/0.022, 2.0))
	nodeRidge2 := math.Exp(-math.Pow((dNode+0.024)/0.020, 2.0))
	nodeHalo := math.Exp(-math.Pow(absNode/0.085, 2.0))
	nodeBump := 0.14*(nodeRidge1+0.85*nodeRidge2) - 0.07*nodeGroove

	// Subtle internode waist swelling near nodes.
	internodeSwell := 0.03 * nodeHalo

	// Strictly periodic longitudinal vascular fibers.
	fiberFreqX := tbmbClampInt(p.poles*20, 48, 256)
	fiberFreqY := tbmbClampInt(p.nodeCount*2, 4, 24)
	warp := tbmbPeriodicFBM(u, v, p.poles*2, max(2, p.nodeCount), 2, p.seed+701) * 0.004
	fiberFine := tbmbPeriodicFBM(u+warp, v, fiberFreqX, fiberFreqY, 3, p.seed+919)
	fiberMicro := tbmbPeriodicFBM(u-warp*0.5, v, fiberFreqX*2, fiberFreqY*2, 2, p.seed+1231)
	fiberVal := (0.65*fiberFine + 0.35*fiberMicro) * p.fiberStrength

	// Subtle per-pole internode gradient (slightly darker near nodes).
	gradV := 0.5 + 0.5*math.Cos(nvFrac*2.0*math.Pi)

	// Weathering: mottled age spots, sun-bleach patches, and fine checks.
	var weatherSpot, weatherDark, weatherRough float64
	if p.weathering > 0 {
		mottle := tbmbPeriodicFBM(u, v, p.poles*3, max(4, p.nodeCount*3), 4, p.seed+2089)
		freckle := tbmbPeriodicFBM(u, v, p.poles*10, max(12, p.nodeCount*8), 3, p.seed+3109)
		weatherSpot = tbmbSmoothstep(0.18, 0.65, mottle) * p.weathering
		weatherDark = tbmbSmoothstep(0.28, 0.72, freckle) * p.weathering
		weatherRough = (0.55*weatherSpot + 0.45*weatherDark) * 0.42
	}

	// Albedo synthesis.
	base := tbmbLerpRGB(pal.baseA, pal.baseB, toneR)
	base = tbmbScaleRGB(base, 1.0+brightR*0.14-0.06*(1.0-gradV))

	// Apply longitudinal fiber striations.
	fiberMix := tbmbClamp01((0.5 - 0.5*fiberVal) * p.fiberStrength * 0.55)
	col := tbmbLerpRGB(base, pal.fiberDark, fiberMix)
	// Subtle bright silica highlight streaks along fibers.
	if fiberVal > 0.15 {
		col = tbmbAddRGB(col, (fiberVal-0.15)*0.09*p.fiberStrength)
	}

	// Node ring coloration (pale sheath band + dark central groove).
	col = tbmbLerpRGB(col, pal.nodeLight, tbmbClamp01((nodeRidge1+nodeRidge2)*0.48+nodeHalo*0.14))
	col = tbmbLerpRGB(col, pal.nodeDark, tbmbClamp01(nodeGroove*0.72))

	// Weathering mottling & spots.
	col = tbmbLerpRGB(col, pal.weatherA, tbmbClamp01(weatherSpot*0.42))
	col = tbmbLerpRGB(col, pal.weatherB, tbmbClamp01(weatherDark*0.38))

	// Cylindrical self-shading near pole shoulders.
	shoulderShade := 0.68 + 0.32*cyl
	col = tbmbScaleRGB(col, shoulderShade)

	// Blend into deep dark inter-pole crevice.
	albedo := tbmbLerpRGB(pal.crevice, col, poleMask)

	// Height synthesis.
	culmH := 0.16 + 0.64*cyl + internodeSwell + nodeBump + heightBias + fiberVal*0.025 - weatherDark*0.015
	creviceH := 0.04
	heightVal := tbmbClamp01(tbmbLerp(creviceH, culmH, poleMask))

	// Roughness synthesis: waxy silica internodes, rougher node rings & weathering, matte crevices.
	baseRough := 0.62 - 0.44*p.gloss // gloss=1 -> ~0.18, gloss=0 -> ~0.62
	if p.preset == TexBambooSmoked {
		baseRough += 0.08 // satin roasted finish
	} else if p.preset == TexBambooGreen {
		baseRough -= 0.05 // fresh waxy green epidermis
	}
	nodeRough := (nodeRidge1 + nodeRidge2 + nodeGroove) * 0.22
	fiberRough := math.Abs(fiberVal) * 0.08
	culmR := tbmbClamp01(baseRough + nodeRough + fiberRough + weatherRough)
	creviceR := 0.90
	roughnessVal := tbmbClamp01(tbmbLerp(creviceR, culmR, poleMask))

	// Analytic ambient occlusion: bright on pole crown, deep occlusion in crevices and nodal groove.
	culmAO := tbmbClamp01(0.42 + 0.58*math.Pow(cyl, 0.55) - 0.18*nodeGroove)
	creviceAO := 0.10
	aoVal := tbmbClamp01(tbmbLerp(creviceAO, culmAO, poleMask))

	return tbmbSample{
		albedo:    tbmbClampRGB(albedo),
		height:    heightVal,
		roughness: roughnessVal,
		ao:        aoVal,
	}
}

// tbmbEvalFence evaluates a traditional Japanese bamboo privacy fence: vertical bamboo culms
// bound to horizontal split-bamboo cross-rails with dark black hemp twine (shuro-nawa) knots.
func tbmbEvalFence(p tbmbParams, u, v float64) tbmbSample {
	// Start from the vertical bamboo culm backing.
	base := tbmbEvalCulms(p, u, v)
	pal := tbmbPaletteFor(TexBambooFence)

	// Two strictly periodic horizontal cross-rails at v = 0.25 and v = 0.75.
	railHalfH := 0.058
	dRail1 := tbmbWrapDist1(v, 0.25)
	dRail2 := tbmbWrapDist1(v, 0.75)
	railIdx := 0
	dRail := dRail1
	railSigned := tbmbWrapSigned1(v, 0.25)
	if dRail2 < dRail1 {
		dRail = dRail2
		railSigned = tbmbWrapSigned1(v, 0.75)
		railIdx = 1
	}

	// Cast soft contact shadow from horizontal rail onto vertical poles underneath.
	railShadow := 1.0 - 0.42*math.Exp(-math.Pow(math.Max(0.0, dRail-railHalfH)/0.025, 2.0))
	if dRail > railHalfH {
		base.albedo = tbmbScaleRGB(base.albedo, railShadow)
		base.ao = tbmbClamp01(base.ao * railShadow)
	}

	// Evaluate horizontal split-bamboo cross-rail.
	railMask := 1.0 - tbmbSmoothstep(railHalfH-0.004, railHalfH+0.004, dRail)
	out := base
	if railMask > 0.001 {
		ry := tbmbClamp01(math.Abs(railSigned) / railHalfH)
		railCyl := math.Sqrt(math.Max(0.0, 1.0-ry*ry))

		// Horizontal fibers running along u.
		hFiber := tbmbPeriodicFBM(u, v, max(4, p.nodeCount*2), 96, 3, p.seed+4409+int64(railIdx)*97) * p.fiberStrength

		// Horizontal node rings along u (2 nodes per tile, staggered per rail).
		nodePhase := 0.17 + 0.43*float64(railIdx)
		nu := u*2.0 + nodePhase
		nuFrac := nu - math.Floor(nu)
		dNode := nuFrac - 0.5
		if dNode < -0.5 {
			dNode += 1.0
		}
		absNode := math.Abs(dNode)
		nodeGroove := math.Exp(-math.Pow(absNode/0.015, 2.0))
		nodeRidge := math.Exp(-math.Pow((absNode-0.022)/0.018, 2.0))

		railCol := tbmbLerpRGB(pal.baseA, pal.baseB, 0.35+0.3*float64(railIdx))
		railCol = tbmbLerpRGB(railCol, pal.fiberDark, tbmbClamp01((0.5-0.5*hFiber)*p.fiberStrength*0.5))
		railCol = tbmbLerpRGB(railCol, pal.nodeLight, tbmbClamp01(nodeRidge*0.45))
		railCol = tbmbLerpRGB(railCol, pal.nodeDark, tbmbClamp01(nodeGroove*0.7))
		if p.weathering > 0 {
			m := tbmbPeriodicFBM(u, v, 8, 8, 3, p.seed+5209)
			railCol = tbmbLerpRGB(railCol, pal.weatherA, tbmbClamp01(tbmbSmoothstep(0.2, 0.7, m)*p.weathering*0.35))
		}
		railCol = tbmbScaleRGB(railCol, 0.72+0.28*railCyl)

		railH := tbmbClamp01(0.68 + 0.22*railCyl + 0.04*nodeRidge - 0.03*nodeGroove + hFiber*0.015)
		railR := tbmbClamp01(0.60 - 0.40*p.gloss + 0.18*(nodeRidge+nodeGroove) + p.weathering*0.14)
		railAO := tbmbClamp01(0.62 + 0.38*math.Pow(railCyl, 0.6) - 0.12*nodeGroove)

		out.albedo = tbmbLerpRGB(out.albedo, railCol, railMask)
		out.height = tbmbLerp(out.height, railH, railMask)
		out.roughness = tbmbLerp(out.roughness, railR, railMask)
		out.ao = tbmbLerp(out.ao, railAO, railMask)
	}

	// Black hemp twine (shuro-nawa) X-cross knot bindings at periodic pole intersections along each rail.
	knotStride := 2
	if p.poles <= 3 {
		knotStride = 1
	}
	knotCount := max(1, p.poles/knotStride)
	// Place knots at evenly spaced periodic u centers.
	knotStep := 1.0 / float64(knotCount)
	kIdx := int(math.Floor(u / knotStep))
	kCenter := (float64(kIdx) + 0.5) * knotStep
	du := tbmbWrapSigned1(u, kCenter)
	dv := railSigned

	// Bounding region for knot X-wrap and vertical tie bands.
	knotW := math.Min(0.055, knotStep*0.34)
	knotH := railHalfH * 1.18
	if math.Abs(du) < knotW*1.6 && math.Abs(dv) < knotH*1.45 {
		nx := du / knotW
		ny := dv / knotH

		// Two diagonal cord bands forming an X-binding + horizontal center collar.
		dDiag1 := math.Abs(nx-ny) * 0.70710678
		dDiag2 := math.Abs(nx+ny) * 0.70710678
		inBox := tbmbSmoothstep(1.15, 0.88, math.Max(math.Abs(nx), math.Abs(ny)))

		cordHalf := 0.24
		band1 := (1.0 - tbmbSmoothstep(cordHalf-0.05, cordHalf+0.05, dDiag1)) * inBox
		band2 := (1.0 - tbmbSmoothstep(cordHalf-0.05, cordHalf+0.05, dDiag2)) * inBox
		// Center knot nub where the cords cross.
		dCenter := math.Hypot(nx, ny)
		knotNub := 1.0 - tbmbSmoothstep(0.32, 0.44, dCenter)

		twineMask := tbmbClamp01(math.Max(math.Max(band1, band2), knotNub))

		// Soft contact shadow around twine.
		twineHalo := (1.0 - tbmbSmoothstep(cordHalf, cordHalf+0.25, math.Min(dDiag1, dDiag2))) * inBox
		if twineHalo > 0 {
			shadow := 1.0 - 0.35*twineHalo*(1.0-twineMask)
			out.albedo = tbmbScaleRGB(out.albedo, shadow)
			out.ao = tbmbClamp01(out.ao * shadow)
		}

		if twineMask > 0.001 {
			// Twisted hemp cord strand modulation.
			strand := 0.5 + 0.5*math.Sin((nx*18.0+ny*14.0)*math.Pi)
			cordNoise := tbmbPeriodicFBM(u, v, 64, 64, 2, p.seed+7717)
			cordProfile := math.Max(
				math.Max(tbmbClamp01(1.0-dDiag1/cordHalf), tbmbClamp01(1.0-dDiag2/cordHalf)),
				tbmbClamp01(1.0-dCenter/0.44),
			)
			cordArch := math.Sqrt(math.Max(0.0, cordProfile))

			// Deep charcoal-black palm-fiber twine (#1C1917 .. #2E2924).
			twineDark := [3]float64{0.08, 0.07, 0.065}
			twineLight := [3]float64{0.20, 0.18, 0.155}
			twineCol := tbmbLerpRGB(twineDark, twineLight, tbmbClamp01(0.35*strand+0.45*cordArch+0.15*cordNoise+0.1*p.weathering))

			twineH := tbmbClamp01(0.84 + 0.14*cordArch + 0.025*(strand-0.5))
			twineR := tbmbClamp01(0.86 + 0.08*cordNoise)
			twineAO := tbmbClamp01(0.55 + 0.40*cordArch)

			out.albedo = tbmbLerpRGB(out.albedo, twineCol, twineMask)
			out.height = tbmbLerp(out.height, twineH, twineMask)
			out.roughness = tbmbLerp(out.roughness, twineR, twineMask)
			out.ao = tbmbLerp(out.ao, twineAO, twineMask)
		}
	}

	return out
}

// tbmbEvalWoven evaluates a strictly 2D-periodic 2-over-2 twill herringbone woven bamboo basketry
// / tatami reed mat with beveled interlaced split strips, warm honey tones, and overlap contact AO.
func tbmbEvalWoven(p tbmbParams, u, v float64) tbmbSample {
	n := p.weaveCount
	nf := float64(n)

	// Shift by half a cell so tile borders cross strip interiors rather than straddling sharp weave gaps.
	gx := u*nf + 0.5
	gy := v*nf + 0.5
	ix := tbmbMod(int(math.Floor(gx)), n)
	iy := tbmbMod(int(math.Floor(gy)), n)
	fx := gx - math.Floor(gx) // [0, 1) within cell
	fy := gy - math.Floor(gy) // [0, 1) within cell

	// 2-over-2 twill / herringbone pattern: phase in {0,1} => horizontal strip on top,
	// phase in {2,3} => vertical strip on top. Strictly periodic because n % 4 == 0.
	phase := tbmbMod(ix+iy, 4)
	horizOnTop := phase < 2

	// Determine local coordinates along the top strip (sAlong) and across its width (sAcross in [0,1]).
	// Also compute the 2-cell over-arch phase (archT in [0, 1]) so the strip arches smoothly over
	// two crossing strips and dips smoothly at the transition edges.
	var stripID int
	var sAcross, archT float64
	if horizOnTop {
		stripID = iy
		sAcross = fy
		// Horizontal strip is on top for phase 0 (left half of arch) and phase 1 (right half).
		archT = (float64(phase) + fx) * 0.5
	} else {
		stripID = ix + n*7
		sAcross = fx
		// Vertical strip is on top for phase 2 and phase 3.
		archT = (float64(phase-2) + fy) * 0.5
	}

	// Gap between parallel strips (beveled split-bamboo edges).
	gapHalf := 0.045
	edgeDist := math.Min(sAcross, 1.0-sAcross)
	stripMask := tbmbSmoothstep(gapHalf-0.015, gapHalf+0.015, edgeDist)
	bevel := tbmbSmoothstep(gapHalf, gapHalf+0.14, edgeDist)

	// Smooth sinusoidal weave arch along the strip's over-span: highest in the middle (archT=0.5),
	// dipping down where it passes underneath perpendicular strips at archT=0 and archT=1.
	arch := math.Sin(archT * math.Pi) // 0 at crossover edges, 1 at crest
	archSmooth := 0.25 + 0.75*math.Pow(tbmbClamp01(arch), 0.75)

	// Per-strip deterministic warm honey / golden split-bamboo tonal variation.
	toneR := tbmbHash2F(stripID, 313, p.seed)
	warmR := tbmbHash2F(stripID, 617, p.seed) - 0.5

	honeyLight := [3]float64{0.87, 0.71, 0.43}
	honeyMid := [3]float64{0.77, 0.57, 0.30}
	honeyDark := [3]float64{0.58, 0.39, 0.18}
	backing := [3]float64{0.16, 0.10, 0.05}

	base := tbmbLerpRGB(honeyMid, honeyLight, toneR)
	if !horizOnTop {
		// Subtle warp-vs-weft sheen/tone contrast for crisp woven legibility.
		base = tbmbScaleRGB(base, 0.94)
	}
	base[0] = tbmbClamp01(base[0] + warmR*0.04)
	base[2] = tbmbClamp01(base[2] - warmR*0.03)

	// Strictly periodic fine bamboo fibers oriented along each strip's length!
	var fiberVal float64
	if horizOnTop {
		fiberVal = tbmbPeriodicFBM(u, v, max(4, n), tbmbClampInt(n*16, 64, 256), 3, p.seed+6101)
	} else {
		fiberVal = tbmbPeriodicFBM(u, v, tbmbClampInt(n*16, 64, 256), max(4, n), 3, p.seed+6101)
	}
	fiberVal *= p.fiberStrength

	// Subtle occasional split-bamboo node scar along strips.
	var nodeMark float64
	if horizOnTop {
		nu := u*float64(p.nodeCount) + tbmbHash2F(stripID, 907, p.seed)
		d := math.Abs((nu - math.Floor(nu)) - 0.5)
		nodeMark = math.Exp(-math.Pow(d/0.028, 2.0))
	} else {
		nv := v*float64(p.nodeCount) + tbmbHash2F(stripID, 907, p.seed)
		d := math.Abs((nv - math.Floor(nv)) - 0.5)
		nodeMark = math.Exp(-math.Pow(d/0.028, 2.0))
	}

	col := tbmbLerpRGB(base, honeyDark, tbmbClamp01((0.5-0.5*fiberVal)*p.fiberStrength*0.48+nodeMark*0.32))
	if fiberVal > 0.15 {
		col = tbmbAddRGB(col, (fiberVal-0.15)*0.07*p.fiberStrength)
	}

	// Weathering patina.
	weatherR := 0.0
	if p.weathering > 0 {
		m := tbmbPeriodicFBM(u, v, n, n, 3, p.seed+8209)
		spot := tbmbSmoothstep(0.20, 0.68, m) * p.weathering
		col = tbmbLerpRGB(col, [3]float64{0.62, 0.52, 0.36}, spot*0.35)
		weatherR = spot * 0.25
	}

	// Contact shadow where the strip dives under perpendicular strips + bevel edge shading.
	overlapShade := 0.62 + 0.38*archSmooth
	bevelShade := 0.80 + 0.20*bevel
	col = tbmbScaleRGB(col, overlapShade*bevelShade)
	albedo := tbmbLerpRGB(backing, col, stripMask)

	// Height: arched interlaced strips with beveled shoulders and recessed weave gaps.
	stripH := 0.24 + 0.54*archSmooth + 0.14*bevel + fiberVal*0.02 - nodeMark*0.02
	gapH := 0.06
	heightVal := tbmbClamp01(tbmbLerp(gapH, stripH, stripMask))

	// Roughness: smooth satin split bamboo, rougher in gaps, nodes, and weathered patches.
	stripR := tbmbClamp01((0.64 - 0.40*p.gloss) + 0.14*(1.0-bevel) + 0.12*nodeMark + math.Abs(fiberVal)*0.07 + weatherR)
	gapR := 0.90
	roughnessVal := tbmbClamp01(tbmbLerp(gapR, stripR, stripMask))

	// AO: bright at weave arch crest, occluded under crossovers and in strip gaps.
	stripAO := tbmbClamp01(0.45 + 0.55*archSmooth*(0.75+0.25*bevel))
	gapAO := 0.14
	aoVal := tbmbClamp01(tbmbLerp(gapAO, stripAO, stripMask))

	return tbmbSample{
		albedo:    tbmbClampRGB(albedo),
		height:    heightVal,
		roughness: roughnessVal,
		ao:        aoVal,
	}
}

// tbmbPeriodicFBM evaluates strictly periodic 2D value-noise FBM on [0, 1)^2 in [-1, 1].
func tbmbPeriodicFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	fx := max(1, freqX)
	fy := max(1, freqY)
	for i := range octaves {
		sum += amp * (2.0*tbmbPeriodicNoise(u, v, fx, fy, seed+int64(i)*65537) - 1.0)
		norm += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func tbmbPeriodicNoise(u, v float64, periodX, periodY int, seed int64) float64 {
	x := u * float64(periodX)
	y := v * float64(periodY)
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)
	ux := fx * fx * (3.0 - 2.0*fx)
	uy := fy * fy * (3.0 - 2.0*fy)

	ix0 := tbmbMod(x0, periodX)
	ix1 := tbmbMod(x0+1, periodX)
	iy0 := tbmbMod(y0, periodY)
	iy1 := tbmbMod(y0+1, periodY)

	n00 := tbmbHash2F(ix0, iy0, seed)
	n10 := tbmbHash2F(ix1, iy0, seed)
	n01 := tbmbHash2F(ix0, iy1, seed)
	n11 := tbmbHash2F(ix1, iy1, seed)

	nx0 := tbmbLerp(n00, n10, ux)
	nx1 := tbmbLerp(n01, n11, ux)
	return tbmbLerp(nx0, nx1, uy)
}

func tbmbHash2F(x, y int, seed int64) float64 {
	h := uint64(x)*0x9E3779B185EBCA87 ^ uint64(y)*0xC2B2AE3D27D4EB4F ^ uint64(seed)*0x165667B19E3779F9
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tbmbWrapSigned1(a, b float64) float64 {
	d := a - b
	d -= math.Round(d)
	return d
}

func tbmbWrapDist1(a, b float64) float64 {
	return math.Abs(tbmbWrapSigned1(a, b))
}

func tbmbMeanLuma(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return 0
	}
	sum := 0.0
	for y := range h {
		row := y * img.Stride
		for x := range w {
			o := row + x*4
			r := float64(img.Pix[o+0])
			g := float64(img.Pix[o+1])
			bl := float64(img.Pix[o+2])
			sum += (0.2126*r + 0.7152*g + 0.0722*bl) / 255.0
		}
	}
	return sum / float64(w*h)
}

func tbmbSeamMAE(img *image.NRGBA) (float64, float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}
	hSum := 0.0
	for y := range h {
		oL := y * img.Stride
		oR := y*img.Stride + (w-1)*4
		hSum += math.Abs(float64(img.Pix[oL+0])-float64(img.Pix[oR+0])) +
			math.Abs(float64(img.Pix[oL+1])-float64(img.Pix[oR+1])) +
			math.Abs(float64(img.Pix[oL+2])-float64(img.Pix[oR+2]))
	}
	vSum := 0.0
	topRow := 0
	botRow := (h - 1) * img.Stride
	for x := range w {
		oT := topRow + x*4
		oB := botRow + x*4
		vSum += math.Abs(float64(img.Pix[oT+0])-float64(img.Pix[oB+0])) +
			math.Abs(float64(img.Pix[oT+1])-float64(img.Pix[oB+1])) +
			math.Abs(float64(img.Pix[oT+2])-float64(img.Pix[oB+2]))
	}
	return hSum / (float64(h) * 3.0 * 255.0), vSum / (float64(w) * 3.0 * 255.0)
}

func tbmbSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := tbmbClamp01((x - e0) / (e1 - e0))
	return t * t * (3.0 - 2.0*t)
}

func tbmbLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tbmbLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tbmbScaleRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{c[0] * s, c[1] * s, c[2] * s}
}

func tbmbAddRGB(c [3]float64, d float64) [3]float64 {
	return [3]float64{c[0] + d, c[1] + d, c[2] + d}
}

func tbmbClampRGB(c [3]float64) [3]float64 {
	return [3]float64{tbmbClamp01(c[0]), tbmbClamp01(c[1]), tbmbClamp01(c[2])}
}

func tbmbClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tbmbClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tbmbMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tbmbQuantizeU8(v float64) uint8 {
	v = tbmbClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tbmbRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
