package mediatexpixelscale

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexPaisleyPreset names a procedural paisley textile preset.
type TexPaisleyPreset string

const (
	TexPaisleyKashmir     TexPaisleyPreset = "kashmir"
	TexPaisleyBandana     TexPaisleyPreset = "bandana"
	TexPaisleyBrocade     TexPaisleyPreset = "brocade"
	TexPaisleyIndigo      TexPaisleyPreset = "indigo"
	TexPaisleyPsychedelic TexPaisleyPreset = "psychedelic"
)

// TexPaisleyMode names the primary PBR output channel rendered by texpaisley.
type TexPaisleyMode string

const (
	TexPaisleyAlbedo    TexPaisleyMode = "albedo"
	TexPaisleyNormal    TexPaisleyMode = "normal"
	TexPaisleyRoughness TexPaisleyMode = "roughness"
	TexPaisleyHeight    TexPaisleyMode = "height"
	TexPaisleyAO        TexPaisleyMode = "ao"
)

const (
	DefaultTexPaisleyWidth          = 512
	DefaultTexPaisleyHeight         = 512
	MinTexPaisleyDim                = 1
	MaxTexPaisleyDim                = 4096
	DefaultTexPaisleyPreset         = TexPaisleyKashmir
	DefaultTexPaisleyMode           = TexPaisleyAlbedo
	DefaultTexPaisleyScale          = 1.0
	MinTexPaisleyScale              = 0.25
	MaxTexPaisleyScale              = 4.0
	DefaultTexPaisleyMotifDensity   = 0.65
	MinTexPaisleyMotifDensity       = 0.0
	MaxTexPaisleyMotifDensity       = 1.0
	DefaultTexPaisleyWeaveDepth     = 0.50
	MinTexPaisleyWeaveDepth         = 0.0
	MaxTexPaisleyWeaveDepth         = 1.0
	DefaultTexPaisleyMetallicAccent = 0.35
	MinTexPaisleyMetallicAccent     = 0.0
	MaxTexPaisleyMetallicAccent     = 1.0
	DefaultTexPaisleyWear           = 0.15
	MinTexPaisleyWear               = 0.0
	MaxTexPaisleyWear               = 1.0
	DefaultTexPaisleySeed           = int64(1)
)

// ListTexPaisleyPresets returns all supported paisley presets in canonical order.
func ListTexPaisleyPresets() []string {
	return []string{
		string(TexPaisleyKashmir),
		string(TexPaisleyBandana),
		string(TexPaisleyBrocade),
		string(TexPaisleyIndigo),
		string(TexPaisleyPsychedelic),
	}
}

// ParseTexPaisleyPreset validates and normalizes a paisley preset name.
func ParseTexPaisleyPreset(raw string) (TexPaisleyPreset, error) {
	p := TexPaisleyPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexPaisleyKashmir, TexPaisleyBandana, TexPaisleyBrocade, TexPaisleyIndigo, TexPaisleyPsychedelic:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex paisley preset %q (want %s)", raw, strings.Join(ListTexPaisleyPresets(), ", "))
	}
}

// ListTexPaisleyModes returns all supported paisley output modes in canonical order.
func ListTexPaisleyModes() []string {
	return []string{
		string(TexPaisleyAlbedo),
		string(TexPaisleyNormal),
		string(TexPaisleyRoughness),
		string(TexPaisleyHeight),
		string(TexPaisleyAO),
	}
}

// ParseTexPaisleyMode validates and normalizes a paisley output mode.
func ParseTexPaisleyMode(raw string) (TexPaisleyMode, error) {
	m := TexPaisleyMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexPaisleyAlbedo, TexPaisleyNormal, TexPaisleyRoughness, TexPaisleyHeight, TexPaisleyAO:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex paisley mode %q (want %s)", raw, strings.Join(ListTexPaisleyModes(), ", "))
	}
}

// TexPaisleyOptions configures procedural seamless paisley textile PBR map synthesis.
type TexPaisleyOptions struct {
	Width          int
	Height         int
	Preset         TexPaisleyPreset
	Mode           TexPaisleyMode
	Scale          float64
	MotifDensity   float64
	WeaveDepth     float64
	MetallicAccent float64
	Wear           float64
	Seed           int64
	OutNormal      string
	OutRoughness   string
	OutHeight      string
	OutAO          string
}

// DefaultTexPaisleyOptions returns TexPaisleyOptions populated with defaults.
func DefaultTexPaisleyOptions() TexPaisleyOptions {
	return TexPaisleyOptions{
		Width:          DefaultTexPaisleyWidth,
		Height:         DefaultTexPaisleyHeight,
		Preset:         DefaultTexPaisleyPreset,
		Mode:           DefaultTexPaisleyMode,
		Scale:          DefaultTexPaisleyScale,
		MotifDensity:   DefaultTexPaisleyMotifDensity,
		WeaveDepth:     DefaultTexPaisleyWeaveDepth,
		MetallicAccent: DefaultTexPaisleyMetallicAccent,
		Wear:           DefaultTexPaisleyWear,
		Seed:           DefaultTexPaisleySeed,
	}
}

// TexPaisleyReport summarizes a generated paisley texture or PBR map set.
type TexPaisleyReport struct {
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
	MotifDensity    float64 `json:"motifDensity"`
	WeaveDepth      float64 `json:"weaveDepth"`
	MetallicAccent  float64 `json:"metallicAccent"`
	Wear            float64 `json:"wear"`
	Seed            int64   `json:"seed"`
	MotifCoverage   float64 `json:"motifCoverage"`
	MeanHeight      float64 `json:"meanHeight"`
	MeanRoughness   float64 `json:"meanRoughness"`
	MeanAO          float64 `json:"meanAO"`
	MeanLuminance   float64 `json:"meanLuminance"`
	ContrastStdDev  float64 `json:"contrastStdDev"`
}

// TexPaisleyOutputs holds the primary image and any requested companion PBR maps.
type TexPaisleyOutputs struct {
	Primary   *image.NRGBA
	Normal    *image.NRGBA
	Roughness *image.NRGBA
	Height    *image.NRGBA
	AO        *image.NRGBA
}

type tpsyParams struct {
	width          int
	height         int
	preset         TexPaisleyPreset
	mode           TexPaisleyMode
	scale          float64
	motifDensity   float64
	weaveDepth     float64
	metallicAccent float64
	wear           float64
	seed           int64
	gridN          int
	weaveFreq      int
	normalStrength float64
}

type tpsySample struct {
	albedo    [3]float64
	height    float64
	roughness float64
	motifMask float64
	crevice   float64
}

// tpsyBotehEval stores geometric evaluation of a single paisley boteh motif.
type tpsyBotehEval struct {
	inside    float64 // 0..1 soft interior mask
	rim       float64 // 0..1 scalloped outer outline border
	ring1     float64 // 0..1 outer concentric ring
	ring2     float64 // 0..1 inner concentric ring
	dots      float64 // 0..1 floral dot/pearl necklace band
	nucleus   float64 // 0..1 central floral rosette
	filigree  float64 // 0..1 radiating inner filigree veins
	edgeAO    float64 // 0..1 raised motif edge shadow
	embossH   float64 // 0..1 raised dome profile
	variantID float64 // 0..1 deterministic per-motif palette selector
}

// GenerateTexPaisley synthesizes a single seamless paisley texture for opts.Mode.
func GenerateTexPaisley(opts TexPaisleyOptions) (*image.NRGBA, TexPaisleyReport, error) {
	out, rep, err := tpsyGenerate(opts, false, false, false, false)
	if err != nil {
		return nil, TexPaisleyReport{}, err
	}
	return out.Primary, rep, nil
}

// GenerateTexPaisleySet synthesizes the primary mode image plus any requested companion PBR maps.
func GenerateTexPaisleySet(opts TexPaisleyOptions, wantNormal, wantRoughness, wantHeight, wantAO bool) (TexPaisleyOutputs, TexPaisleyReport, error) {
	return tpsyGenerate(opts, wantNormal, wantRoughness, wantHeight, wantAO)
}

// GenerateTexPaisleyFile synthesizes the paisley texture (and any companion maps configured via
// opts.OutNormal, opts.OutRoughness, opts.OutHeight, opts.OutAO) and writes them as PNGs.
func GenerateTexPaisleyFile(outPath string, opts TexPaisleyOptions) (TexPaisleyReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexPaisleyReport{}, fmt.Errorf("media: output path is required")
	}
	wantNormal := strings.TrimSpace(opts.OutNormal) != ""
	wantRoughness := strings.TrimSpace(opts.OutRoughness) != ""
	wantHeight := strings.TrimSpace(opts.OutHeight) != ""
	wantAO := strings.TrimSpace(opts.OutAO) != ""

	outputs, report, err := tpsyGenerate(opts, wantNormal, wantRoughness, wantHeight, wantAO)
	if err != nil {
		return TexPaisleyReport{}, err
	}
	if err := tpsyWritePNGPath(outPath, outputs.Primary); err != nil {
		return TexPaisleyReport{}, err
	}
	report.Output = outPath

	if wantNormal {
		if err := tpsyWritePNGPath(opts.OutNormal, outputs.Normal); err != nil {
			return TexPaisleyReport{}, err
		}
		report.NormalOutput = opts.OutNormal
	}
	if wantRoughness {
		if err := tpsyWritePNGPath(opts.OutRoughness, outputs.Roughness); err != nil {
			return TexPaisleyReport{}, err
		}
		report.RoughnessOutput = opts.OutRoughness
	}
	if wantHeight {
		if err := tpsyWritePNGPath(opts.OutHeight, outputs.Height); err != nil {
			return TexPaisleyReport{}, err
		}
		report.HeightOutput = opts.OutHeight
	}
	if wantAO {
		if err := tpsyWritePNGPath(opts.OutAO, outputs.AO); err != nil {
			return TexPaisleyReport{}, err
		}
		report.AOOutput = opts.OutAO
	}
	return report, nil
}

func tpsyWritePNGPath(path string, img image.Image) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(path, img)
}

func tpsyResolveParams(opts TexPaisleyOptions) (tpsyParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexPaisleyWidth
	}
	if w < MinTexPaisleyDim || w > MaxTexPaisleyDim {
		return tpsyParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexPaisleyDim, MaxTexPaisleyDim, w)
	}
	h := opts.Height
	if h == 0 {
		h = DefaultTexPaisleyHeight
	}
	if h < MinTexPaisleyDim || h > MaxTexPaisleyDim {
		return tpsyParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexPaisleyDim, MaxTexPaisleyDim, h)
	}

	preset := opts.Preset
	if preset == "" {
		preset = DefaultTexPaisleyPreset
	}
	preset, err := ParseTexPaisleyPreset(string(preset))
	if err != nil {
		return tpsyParams{}, err
	}

	mode := opts.Mode
	if mode == "" {
		mode = DefaultTexPaisleyMode
	}
	mode, err = ParseTexPaisleyMode(string(mode))
	if err != nil {
		return tpsyParams{}, err
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexPaisleyScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < MinTexPaisleyScale || scale > MaxTexPaisleyScale {
		return tpsyParams{}, fmt.Errorf("media: scale must be between %g and %g, got %v", MinTexPaisleyScale, MaxTexPaisleyScale, scale)
	}

	motifDensity := opts.MotifDensity
	if math.IsNaN(motifDensity) || math.IsInf(motifDensity, 0) || motifDensity < MinTexPaisleyMotifDensity || motifDensity > MaxTexPaisleyMotifDensity {
		return tpsyParams{}, fmt.Errorf("media: motifDensity must be between %g and %g, got %v", MinTexPaisleyMotifDensity, MaxTexPaisleyMotifDensity, motifDensity)
	}

	weaveDepth := opts.WeaveDepth
	if math.IsNaN(weaveDepth) || math.IsInf(weaveDepth, 0) || weaveDepth < MinTexPaisleyWeaveDepth || weaveDepth > MaxTexPaisleyWeaveDepth {
		return tpsyParams{}, fmt.Errorf("media: weaveDepth must be between %g and %g, got %v", MinTexPaisleyWeaveDepth, MaxTexPaisleyWeaveDepth, weaveDepth)
	}

	metallicAccent := opts.MetallicAccent
	if math.IsNaN(metallicAccent) || math.IsInf(metallicAccent, 0) || metallicAccent < MinTexPaisleyMetallicAccent || metallicAccent > MaxTexPaisleyMetallicAccent {
		return tpsyParams{}, fmt.Errorf("media: metallicAccent must be between %g and %g, got %v", MinTexPaisleyMetallicAccent, MaxTexPaisleyMetallicAccent, metallicAccent)
	}

	wear := opts.Wear
	if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < MinTexPaisleyWear || wear > MaxTexPaisleyWear {
		return tpsyParams{}, fmt.Errorf("media: wear must be between %g and %g, got %v", MinTexPaisleyWear, MaxTexPaisleyWear, wear)
	}

	baseGrid := 3.0
	baseWeave := 64.0
	normStr := 2.4
	switch preset {
	case TexPaisleyKashmir:
		baseGrid = 3.0
		baseWeave = 72.0
		normStr = 2.4
	case TexPaisleyBandana:
		baseGrid = 4.0
		baseWeave = 64.0
		normStr = 2.0
	case TexPaisleyBrocade:
		baseGrid = 3.0
		baseWeave = 56.0
		normStr = 3.6
	case TexPaisleyIndigo:
		baseGrid = 3.0
		baseWeave = 40.0
		normStr = 2.8
	case TexPaisleyPsychedelic:
		baseGrid = 2.0
		baseWeave = 48.0
		normStr = 2.2
	}

	gridN := max(2, int(math.Round(baseGrid*scale)))
	weaveFreq := max(8, int(math.Round(baseWeave*math.Sqrt(scale))))

	return tpsyParams{
		width:          w,
		height:         h,
		preset:         preset,
		mode:           mode,
		scale:          scale,
		motifDensity:   motifDensity,
		weaveDepth:     weaveDepth,
		metallicAccent: metallicAccent,
		wear:           wear,
		seed:           opts.Seed,
		gridN:          gridN,
		weaveFreq:      weaveFreq,
		normalStrength: normStr,
	}, nil
}

func tpsyGenerate(opts TexPaisleyOptions, wantNormal, wantRoughness, wantHeight, wantAO bool) (TexPaisleyOutputs, TexPaisleyReport, error) {
	p, err := tpsyResolveParams(opts)
	if err != nil {
		return TexPaisleyOutputs{}, TexPaisleyReport{}, err
	}

	w, h := p.width, p.height
	total := w * h
	albedoBuf := make([][3]float64, total)
	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	creviceBuf := make([]float64, total)

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	var motifSum, heightSum, roughSum float64
	for y := range h {
		v := (float64(y) + 0.5) * invH
		rowIdx := y * w
		for x := range w {
			u := (float64(x) + 0.5) * invW
			s := tpsyEvalPixel(p, u, v)
			idx := rowIdx + x
			albedoBuf[idx] = s.albedo
			heightBuf[idx] = s.height
			roughBuf[idx] = s.roughness
			creviceBuf[idx] = s.crevice
			motifSum += s.motifMask
			heightSum += s.height
			roughSum += s.roughness
		}
	}

	// Derive seamless toroidal AO from local height cavity and motif/weave crevices.
	aoBuf := make([]float64, total)
	var aoSum float64
	for y := range h {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		ym2 := (y - 2 + h) % h
		yp2 := (y + 2) % h
		rowIdx := y * w
		for x := range w {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			xm2 := (x - 2 + w) % w
			xp2 := (x + 2) % w

			hc := heightBuf[rowIdx+x]
			// Multi-ring toroidal neighborhood average for soft cavity AO.
			avg1 := 0.25 * (heightBuf[rowIdx+xm] + heightBuf[rowIdx+xp] + heightBuf[ym*w+x] + heightBuf[yp*w+x])
			avg2 := 0.25 * (heightBuf[rowIdx+xm2] + heightBuf[rowIdx+xp2] + heightBuf[ym2*w+x] + heightBuf[yp2*w+x])
			cavity := math.Max(0, (0.6*avg1+0.4*avg2)-hc)
			ao := tpsyClamp01(1.0 - cavity*2.4 - creviceBuf[rowIdx+x]*0.42)
			aoBuf[rowIdx+x] = ao
			aoSum += ao
		}
	}

	// Derive seamless toroidal tangent-space normals from heightBuf via 3x3 Sobel filter.
	needNormal := wantNormal || p.mode == TexPaisleyNormal
	var normalBuf [][3]float64
	if needNormal {
		normalBuf = make([][3]float64, total)
		// Scale Sobel gradient proportionally so visual relief stays consistent across resolutions.
		str := p.normalStrength * (0.45 + 0.95*p.weaveDepth) * (float64(min(w, h)) / 256.0)
		str = tpsyClamp(str, 0.8, 12.0)
		for y := range h {
			ym := (y - 1 + h) % h
			yp := (y + 1) % h
			for x := range w {
				xm := (x - 1 + w) % w
				xp := (x + 1) % w

				tl := heightBuf[ym*w+xm]
				tc := heightBuf[ym*w+x]
				tr := heightBuf[ym*w+xp]
				ml := heightBuf[y*w+xm]
				mr := heightBuf[y*w+xp]
				bl := heightBuf[yp*w+xm]
				bc := heightBuf[yp*w+x]
				br := heightBuf[yp*w+xp]

				dx := (tr + 2.0*mr + br) - (tl + 2.0*ml + bl)
				dy := (bl + 2.0*bc + br) - (tl + 2.0*tc + tr)

				nx := -dx * str
				ny := -dy * str
				nz := 1.0
				invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
				normalBuf[y*w+x] = [3]float64{
					nx*invLen*0.5 + 0.5,
					ny*invLen*0.5 + 0.5,
					nz*invLen*0.5 + 0.5,
				}
			}
		}
	}

	rect := image.Rect(0, 0, w, h)
	primary := image.NewNRGBA(rect)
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

	var lumaSum, lumaSqSum float64
	for y := range h {
		rowOff := y * primary.Stride
		rowIdx := y * w
		for x := range w {
			idx := rowIdx + x
			o := rowOff + x*4

			var r8, g8, b8 uint8
			switch p.mode {
			case TexPaisleyNormal:
				nrm := normalBuf[idx]
				r8, g8, b8 = tpsyQuantizeU8(nrm[0]), tpsyQuantizeU8(nrm[1]), tpsyQuantizeU8(nrm[2])
			case TexPaisleyRoughness:
				v := tpsyQuantizeU8(roughBuf[idx])
				r8, g8, b8 = v, v, v
			case TexPaisleyHeight:
				v := tpsyQuantizeU8(heightBuf[idx])
				r8, g8, b8 = v, v, v
			case TexPaisleyAO:
				v := tpsyQuantizeU8(aoBuf[idx])
				r8, g8, b8 = v, v, v
			default:
				c := albedoBuf[idx]
				r8, g8, b8 = tpsyQuantizeU8(c[0]), tpsyQuantizeU8(c[1]), tpsyQuantizeU8(c[2])
			}

			primary.Pix[o+0] = r8
			primary.Pix[o+1] = g8
			primary.Pix[o+2] = b8
			primary.Pix[o+3] = 255

			luma := (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
			lumaSum += luma
			lumaSqSum += luma * luma

			if normalImg != nil {
				nrm := normalBuf[idx]
				normalImg.Pix[o+0] = tpsyQuantizeU8(nrm[0])
				normalImg.Pix[o+1] = tpsyQuantizeU8(nrm[1])
				normalImg.Pix[o+2] = tpsyQuantizeU8(nrm[2])
				normalImg.Pix[o+3] = 255
			}
			if roughImg != nil {
				v := tpsyQuantizeU8(roughBuf[idx])
				roughImg.Pix[o+0] = v
				roughImg.Pix[o+1] = v
				roughImg.Pix[o+2] = v
				roughImg.Pix[o+3] = 255
			}
			if heightImg != nil {
				v := tpsyQuantizeU8(heightBuf[idx])
				heightImg.Pix[o+0] = v
				heightImg.Pix[o+1] = v
				heightImg.Pix[o+2] = v
				heightImg.Pix[o+3] = 255
			}
			if aoImg != nil {
				v := tpsyQuantizeU8(aoBuf[idx])
				aoImg.Pix[o+0] = v
				aoImg.Pix[o+1] = v
				aoImg.Pix[o+2] = v
				aoImg.Pix[o+3] = 255
			}
		}
	}

	nf := float64(total)
	meanLuma := lumaSum / nf
	variance := math.Max(0, lumaSqSum/nf-meanLuma*meanLuma)

	report := TexPaisleyReport{
		Width:          w,
		Height:         h,
		Preset:         string(p.preset),
		Mode:           string(p.mode),
		Scale:          tpsyRound6(p.scale),
		MotifDensity:   tpsyRound6(p.motifDensity),
		WeaveDepth:     tpsyRound6(p.weaveDepth),
		MetallicAccent: tpsyRound6(p.metallicAccent),
		Wear:           tpsyRound6(p.wear),
		Seed:           p.seed,
		MotifCoverage:  tpsyRound6(motifSum / nf),
		MeanHeight:     tpsyRound6(heightSum / nf),
		MeanRoughness:  tpsyRound6(roughSum / nf),
		MeanAO:         tpsyRound6(aoSum / nf),
		MeanLuminance:  tpsyRound6(meanLuma),
		ContrastStdDev: tpsyRound6(math.Sqrt(variance)),
	}
	return TexPaisleyOutputs{
		Primary:   primary,
		Normal:    normalImg,
		Roughness: roughImg,
		Height:    heightImg,
		AO:        aoImg,
	}, report, nil
}

// tpsyEvalPixel evaluates the complete seamless paisley textile at toroidal UV (u, v).
func tpsyEvalPixel(p tpsyParams, u, v float64) tpsySample {
	// Optional preset-specific domain warp (e.g. psychedelic swirl or indigo dye bleed).
	su, sv := u, v
	switch p.preset {
	case TexPaisleyPsychedelic:
		wx := (tpsyPeriodicFBM(u, v, 2, 2, 3, p.seed+701) - 0.5) * 0.095
		wy := (tpsyPeriodicFBM(u, v, 2, 2, 3, p.seed+719) - 0.5) * 0.095
		su = tpsyWrap01(u + wx)
		sv = tpsyWrap01(v + wy)
	case TexPaisleyIndigo:
		// Slight irregular woodblock stamp wobble and linen dye bleed.
		bleed := 0.0085 + 0.006*p.wear
		wx := (tpsyPeriodicFBM(u, v, 16, 16, 2, p.seed+733) - 0.5) * bleed
		wy := (tpsyPeriodicFBM(u, v, 16, 16, 2, p.seed+743) - 0.5) * bleed
		su = tpsyWrap01(u + wx)
		sv = tpsyWrap01(v + wy)
	}

	boteh, bud, vine, microDot := tpsySamplePaisleyField(p, su, sv)

	switch p.preset {
	case TexPaisleyBandana:
		return tpsyShadeBandana(p, u, v, boteh, bud, vine, microDot)
	case TexPaisleyBrocade:
		return tpsyShadeBrocade(p, u, v, boteh, bud, vine, microDot)
	case TexPaisleyIndigo:
		return tpsyShadeIndigo(p, u, v, boteh, bud, vine, microDot)
	case TexPaisleyPsychedelic:
		return tpsyShadePsychedelic(p, u, v, boteh, bud, vine, microDot)
	default:
		return tpsyShadeKashmir(p, u, v, boteh, bud, vine, microDot)
	}
}

// tpsySamplePaisleyField evaluates periodic primary boteh teardrops, companion buds/rosettes,
// scrolling vines, and filler micro-dots across a 3x3 toroidal cell neighborhood.
func tpsySamplePaisleyField(p tpsyParams, u, v float64) (tpsyBotehEval, float64, float64, float64) {
	gn := p.gridN
	gnF := float64(gn)
	gx := u * gnF
	gy := v * gnF
	cx0 := int(math.Floor(gx))
	cy0 := int(math.Floor(gy))

	var best tpsyBotehEval
	var budMask float64

	// Density scales motif radius and companion bud frequency.
	sizeScale := 0.62 + 0.48*p.motifDensity
	if p.preset == TexPaisleyPsychedelic {
		sizeScale *= 1.18
	}

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cellX := tpsyMod(cx0+dx, gn)
			cellY := tpsyMod(cy0+dy, gn)

			h0 := tpsyHash2D(cellX, cellY, p.seed+17)
			h1 := tpsyHash2D(cellX, cellY, p.seed+53)
			h2 := tpsyHash2D(cellX, cellY, p.seed+97)
			h3 := tpsyHash2D(cellX, cellY, p.seed+139)
			h4 := tpsyHash2D(cellX, cellY, p.seed+193)

			// Jittered cell center in grid coordinates.
			ox := float64(cx0+dx) + 0.5 + (tpsyHashFloat(h0)-0.5)*0.30
			oy := float64(cy0+dy) + 0.5 + (tpsyHashFloat(h1)-0.5)*0.30

			// Alternating orientation per checkerboard parity creates a rhythmic interlocking flow.
			parity := (cellX + cellY) % 2
			baseAngle := 0.42
			if parity == 1 {
				baseAngle = math.Pi + 0.42
			}
			angle := baseAngle + (tpsyHashFloat(h2)-0.5)*0.68
			flip := 1.0
			if parity == 1 {
				flip = -1.0
			}
			radius := (0.34 + 0.11*tpsyHashFloat(h3)) * sizeScale

			lx := (gx - ox) / radius
			ly := (gy - oy) / radius
			ca, sa := math.Cos(-angle), math.Sin(-angle)
			rx := (lx*ca - ly*sa) * flip
			ry := lx*sa + ly*ca

			// Quick bounding-circle rejection before evaluating boteh geometry.
			if rx*rx+ry*ry < 2.25 {
				ev := tpsyEvalBoteh(rx, ry, p.preset, tpsyHashFloat(h4))
				if ev.inside > best.inside || (ev.inside == best.inside && ev.rim > best.rim) {
					best = ev
				}
			}

			// Companion interstitial teardrop buds / 5-petal rosettes driven by motifDensity.
			if p.motifDensity > 0.15 {
				bx := float64(cx0+dx) + tpsyHashFloat(tpsyHash2D(cellX, cellY, p.seed+251))
				by := float64(cy0+dy) + tpsyHashFloat(tpsyHash2D(cellX, cellY, p.seed+283))
				budR := (0.10 + 0.08*p.motifDensity) * (0.75 + 0.45*tpsyHashFloat(tpsyHash2D(cellX, cellY, p.seed+311)))
				dlx := (gx - bx) / budR
				dly := (gy - by) / budR
				d2 := dlx*dlx + dly*dly
				if d2 < 2.0 {
					r := math.Sqrt(d2)
					ang := math.Atan2(dly, dlx)
					petal := 1.0 + 0.24*math.Cos(5.0*ang+tpsyHashFloat(h2)*6.2831853)
					m := 1.0 - tpsySmoothstep(0.72*petal, 0.96*petal, r)
					// Small central eye inside the rosette.
					eye := 1.0 - tpsySmoothstep(0.18, 0.30, r)
					m = math.Max(0, m-0.45*eye)
					if m > budMask {
						budMask = m
					}
				}
			}
		}
	}

	// Periodic scrolling S-curve tendrils connecting paisley motifs across the torus.
	vineFreq := float64(gn)
	swirl := 0.28 * math.Sin(2.0*math.Pi*u*vineFreq+float64(p.seed%13))
	vineWave1 := math.Abs(math.Sin(math.Pi * (v*vineFreq + swirl)))
	vineWave2 := math.Abs(math.Sin(math.Pi * (u*vineFreq - 0.26*math.Sin(2.0*math.Pi*v*vineFreq))))
	vineDist := math.Min(vineWave1, vineWave2)
	vineWidth := 0.032 + 0.025*p.motifDensity
	vine := (1.0 - tpsySmoothstep(0.0, vineWidth, vineDist)) * (0.35 + 0.65*p.motifDensity)
	// Suppress vines directly under primary boteh interior.
	vine *= (1.0 - best.inside)

	// Scattered background seed-pearl micro-dots on a higher-frequency periodic grid.
	dotN := gn * 4
	dotGx := u * float64(dotN)
	dotGy := v * float64(dotN)
	dcx := int(math.Floor(dotGx))
	dcy := int(math.Floor(dotGy))
	dfx := dotGx - float64(dcx) - 0.5
	dfy := dotGy - float64(dcy) - 0.5
	dh := tpsyHash2D(tpsyMod(dcx, dotN), tpsyMod(dcy, dotN), p.seed+401)
	var microDot float64
	if tpsyHashFloat(dh) < 0.18+0.55*p.motifDensity {
		jx := (tpsyHashFloat(tpsyHash2D(tpsyMod(dcx, dotN), tpsyMod(dcy, dotN), p.seed+419)) - 0.5) * 0.40
		jy := (tpsyHashFloat(tpsyHash2D(tpsyMod(dcx, dotN), tpsyMod(dcy, dotN), p.seed+433)) - 0.5) * 0.40
		dr := math.Hypot(dfx-jx, dfy-jy)
		microDot = (1.0 - tpsySmoothstep(0.09, 0.17, dr)) * (1.0 - best.inside) * (1.0 - budMask*0.7)
	}

	return best, budMask * (1.0 - best.inside), vine, microDot
}

// tpsyEvalBoteh evaluates a curved Persian boteh teardrop in normalized local space (rx, ry).
func tpsyEvalBoteh(rx, ry float64, preset TexPaisleyPreset, variantID float64) tpsyBotehEval {
	// Smoothly curl the upper tail into the iconic hooked paisley tip.
	curlAmp := 0.58
	if preset == TexPaisleyPsychedelic {
		curlAmp = 0.74
	} else if preset == TexPaisleyBandana {
		curlAmp = 0.52
	}

	tipT := tpsyClamp01((ry + 0.35) / 1.35)
	hookX := curlAmp * tipT * tipT * math.Sin(tipT*math.Pi*0.78+0.25)
	qx := rx - hookX
	qy := ry

	// Normalized teardrop coordinates: bulbous round base tapering to pointed tip.
	cy := -0.22
	ryScale := 0.80
	ny := (qy - cy) / ryScale
	if ny < -1.18 || ny > 1.18 {
		return tpsyBotehEval{}
	}

	rxScale := 0.58
	if ny > 0 {
		rxScale = 0.58 * math.Pow(math.Max(0.015, 1.0-0.88*tpsyClamp01(ny)), 0.80)
	}
	nx := qx / rxScale
	rho := math.Hypot(nx, ny)
	if rho > 1.24 {
		return tpsyBotehEval{}
	}

	theta := math.Atan2(ny, nx)
	// Scalloped petal edge modulation around the teardrop perimeter.
	scallopCount := 14.0
	scallopAmp := 0.045
	switch preset {
	case TexPaisleyBandana:
		scallopCount = 18.0
		scallopAmp = 0.032
	case TexPaisleyBrocade:
		scallopCount = 12.0
		scallopAmp = 0.055
	case TexPaisleyIndigo:
		scallopCount = 10.0
		scallopAmp = 0.048
	case TexPaisleyPsychedelic:
		scallopCount = 16.0
		scallopAmp = 0.062
	}
	rhoScallop := rho - scallopAmp*(0.5+0.5*math.Cos(theta*scallopCount))

	aa := 0.035
	inside := 1.0 - tpsySmoothstep(1.0-aa, 1.0+aa, rhoScallop)
	if inside <= 0.001 && rhoScallop > 1.15 {
		return tpsyBotehEval{}
	}

	// Outer scalloped border rim.
	rim := inside * tpsySmoothstep(0.82, 0.88, rhoScallop)

	// Concentric inner rings.
	ring1 := inside * (1.0 - tpsySmoothstep(0.0, 0.048, math.Abs(rho-0.72)))
	ring2 := inside * (1.0 - tpsySmoothstep(0.0, 0.042, math.Abs(rho-0.46)))

	// Ring of miniature floral dots / pearls along rho ~ 0.59.
	dotBand := 1.0 - tpsySmoothstep(0.0, 0.065, math.Abs(rho-0.59))
	dotPhase := math.Mod(theta*10.0/(2.0*math.Pi)+10.0, 1.0) - 0.5
	dotCircle := 1.0 - tpsySmoothstep(0.16, 0.30, math.Abs(dotPhase))
	dots := inside * dotBand * dotCircle

	// Central rosette / floral nucleus.
	rosetteR := 0.28 + 0.065*math.Cos(theta*6.0)
	nucleus := inside * (1.0 - tpsySmoothstep(rosetteR-0.035, rosetteR+0.035, rho))

	// Delicate radiating filigree veins in the middle ornamental band.
	filigreeMask := inside * tpsySmoothstep(0.28, 0.36, rho) * (1.0 - tpsySmoothstep(0.74, 0.84, rho))
	filigree := filigreeMask * math.Pow(0.5+0.5*math.Cos(theta*12.0+rho*5.0), 6.0)

	// Raised motif edge shadow just outside the teardrop boundary.
	edgeAO := tpsySmoothstep(0.96, 1.02, rhoScallop) * (1.0 - tpsySmoothstep(1.02, 1.14, rhoScallop))

	// Embossed dome profile for height / normal maps.
	embossH := inside * (0.55 + 0.45*math.Sqrt(math.Max(0, 1.0-tpsyClamp01(rho*0.92)*tpsyClamp01(rho*0.92))))

	return tpsyBotehEval{
		inside:    inside,
		rim:       rim,
		ring1:     ring1,
		ring2:     ring2,
		dots:      dots,
		nucleus:   nucleus,
		filigree:  filigree,
		edgeAO:    edgeAO,
		embossH:   embossH,
		variantID: variantID,
	}
}

// tpsyWeaveTwill returns a seamless 2/2 diagonal silk/brocade twill weave height (0..1) and crevice (0..1).
func tpsyWeaveTwill(u, v float64, freq int) (float64, float64) {
	f := float64(freq)
	fu := u * f
	fv := v * f
	// 2/2 twill shift every thread step.
	iu := math.Floor(fu)
	iv := math.Floor(fv)
	du := fu - iu
	dv := fv - iv
	phase := tpsyMod(int(iu)+int(iv), 4)
	warpUp := phase < 2

	warpProfile := math.Sin(math.Pi * du)
	weftProfile := math.Sin(math.Pi * dv)
	var h float64
	if warpUp {
		h = 0.35 + 0.65*warpProfile*(0.80+0.20*weftProfile)
	} else {
		h = 0.25 + 0.65*weftProfile*(0.80+0.20*warpProfile)
	}
	crevice := 1.0 - tpsyClamp01(math.Min(warpProfile, weftProfile)*1.6)
	return tpsyClamp01(h), crevice
}

// tpsyWeavePlain returns a seamless 1/1 plain weave (cotton bandana / linen) height (0..1) and crevice (0..1).
func tpsyWeavePlain(u, v float64, freq int, slubAmp float64, seed int64) (float64, float64) {
	f := float64(freq)
	fu := u * f
	fv := v * f
	iu := math.Floor(fu)
	iv := math.Floor(fv)
	du := fu - iu
	dv := fv - iv
	warpUp := tpsyMod(int(iu)+int(iv), 2) == 0

	slub := 1.0
	if slubAmp > 0 {
		su := tpsyHashFloat(tpsyHash2D(tpsyMod(int(iu), freq), 13, seed))
		sv := tpsyHashFloat(tpsyHash2D(tpsyMod(int(iv), freq), 37, seed))
		slub = 1.0 + slubAmp*((su+sv)-1.0)
	}

	warpP := math.Sin(math.Pi * du)
	weftP := math.Sin(math.Pi * dv)
	var h float64
	if warpUp {
		h = (0.30 + 0.70*warpP*(0.75+0.25*weftP)) * slub
	} else {
		h = (0.26 + 0.68*weftP*(0.75+0.25*warpP)) * slub
	}
	crevice := 1.0 - tpsyClamp01(math.Min(warpP, weftP)*1.5)
	return tpsyClamp01(h), crevice
}

// tpsyShadeKashmir synthesizes opulent Persian Kashmiri silk-shawl paisley.
func tpsyShadeKashmir(p tpsyParams, u, v float64, b tpsyBotehEval, bud, vine, microDot float64) tpsySample {
	weaveH, weaveCrev := tpsyWeaveTwill(u, v, p.weaveFreq)
	silkSheen := 0.5 + 0.5*math.Sin(2.0*math.Pi*(u*3.0-v*2.0)+tpsyPeriodicFBM(u, v, 4, 4, 2, p.seed+809)*2.0)

	// Rich Persian palette: deep teal ground, saffron gold, ruby crimson, emerald teal, ivory pearl.
	ground := [3]float64{0.06, 0.21, 0.25}
	saffron := [3]float64{0.88, 0.62, 0.14}
	ruby := [3]float64{0.66, 0.11, 0.18}
	teal := [3]float64{0.12, 0.49, 0.47}
	ivory := [3]float64{0.95, 0.90, 0.79}
	goldThread := [3]float64{0.92, 0.76, 0.34}

	col := tpsyScaleScalarRGB(ground, 0.92+0.16*weaveH+0.06*silkSheen)

	// Scrolling gold/saffron vines and ivory micro-dots on ground.
	col = tpsyMixRGB(col, tpsyMixRGB(saffron, goldThread, p.metallicAccent*0.5), vine*0.78)
	col = tpsyMixRGB(col, ivory, microDot*0.85)

	// Companion buds in ruby and saffron.
	col = tpsyMixRGB(col, tpsyMixRGB(ruby, saffron, 0.35), bud*0.90)

	// Primary boteh interior layers.
	if b.inside > 0.001 {
		body := ruby
		if b.variantID > 0.5 {
			body = tpsyMixRGB(saffron, ruby, 0.32)
		}
		inner := tpsyMixRGB(body, teal, b.ring1*0.85)
		inner = tpsyMixRGB(inner, saffron, b.ring2*0.88)
		inner = tpsyMixRGB(inner, tpsyMixRGB(saffron, goldThread, p.metallicAccent*0.7), b.filigree*0.72)
		inner = tpsyMixRGB(inner, ivory, b.dots*0.92)
		inner = tpsyMixRGB(inner, tpsyMixRGB(saffron, ivory, 0.35), b.nucleus*0.90)
		rimCol := tpsyMixRGB(saffron, goldThread, p.metallicAccent*0.85)
		inner = tpsyMixRGB(inner, rimCol, b.rim*0.95)
		col = tpsyMixRGB(col, inner, b.inside)
	}

	motifMask := tpsyClamp01(math.Max(b.inside, math.Max(bud, math.Max(vine*0.8, microDot))))
	goldMask := tpsyClamp01(b.rim + b.filigree*0.6 + vine*0.5)

	// Height: fine silk twill micro-relief + gently embroidered paisley elevation.
	h := 0.38 + 0.16*(weaveH-0.5)*p.weaveDepth + 0.28*b.embossH + 0.12*b.rim + 0.10*b.dots + 0.12*bud + 0.08*vine + 0.06*microDot

	// Roughness: lustrous silk shawl (0.36-0.52), lower on metallic gold threads.
	rough := 0.48 - 0.08*silkSheen - 0.06*b.inside - 0.24*goldMask*p.metallicAccent + 0.08*(1.0-weaveH)*p.weaveDepth

	crevice := tpsyClamp01(weaveCrev*0.45*p.weaveDepth + b.edgeAO*0.55)
	return tpsyApplyWear(p, u, v, col, h, rough, motifMask, crevice)
}

// tpsyShadeBandana synthesizes crisp Western red/navy cotton bandana paisley.
func tpsyShadeBandana(p tpsyParams, u, v float64, b tpsyBotehEval, bud, vine, microDot float64) tpsySample {
	weaveH, weaveCrev := tpsyWeavePlain(u, v, p.weaveFreq, 0.08, p.seed+823)

	// Classic Western crimson-and-white (odd seed) or navy-and-white (even seed).
	ground := [3]float64{0.66, 0.10, 0.13}
	inkDark := [3]float64{0.10, 0.08, 0.12}
	if p.seed%2 == 0 {
		ground = [3]float64{0.09, 0.17, 0.33}
		inkDark = [3]float64{0.05, 0.07, 0.14}
	}
	whiteInk := [3]float64{0.94, 0.93, 0.89}
	silverInk := [3]float64{0.82, 0.83, 0.84}

	col := tpsyScaleScalarRGB(ground, 0.92+0.14*weaveH)
	col = tpsyMixRGB(col, whiteInk, vine*0.85)
	col = tpsyMixRGB(col, whiteInk, microDot*0.92)
	col = tpsyMixRGB(col, whiteInk, bud*0.88)

	if b.inside > 0.001 {
		// Crisp high-contrast bandana block-print: white fill with dark ink etching and ground cutouts.
		inner := whiteInk
		inner = tpsyMixRGB(inner, inkDark, b.ring1*0.88)
		inner = tpsyMixRGB(inner, ground, b.ring2*0.85)
		inner = tpsyMixRGB(inner, inkDark, b.filigree*0.75)
		inner = tpsyMixRGB(inner, whiteInk, b.dots*0.95)
		inner = tpsyMixRGB(inner, ground, b.nucleus*0.78)
		inner = tpsyMixRGB(inner, inkDark, b.rim*0.85)
		if p.metallicAccent > 0.01 {
			inner = tpsyMixRGB(inner, silverInk, b.rim*p.metallicAccent*0.35)
		}
		col = tpsyMixRGB(col, inner, b.inside)
	}

	motifMask := tpsyClamp01(math.Max(b.inside, math.Max(bud, math.Max(vine*0.8, microDot))))
	// Flat printed cotton: weave dominates height with very subtle pigment ink lift.
	h := 0.44 + 0.24*(weaveH-0.5)*p.weaveDepth + 0.08*b.inside + 0.05*b.rim + 0.04*bud + 0.03*microDot
	// Matte cotton fabric (0.76-0.90), slightly smoother where white screen-print ink sits.
	rough := 0.86 - 0.09*motifMask - 0.10*b.rim*p.metallicAccent + 0.07*(1.0-weaveH)*p.weaveDepth
	crevice := tpsyClamp01(weaveCrev*0.58*p.weaveDepth + b.edgeAO*0.25)
	return tpsyApplyWear(p, u, v, col, h, rough, motifMask, crevice)
}

// tpsyShadeBrocade synthesizes royal Victorian metallic-gold embossed paisley over burgundy damask.
func tpsyShadeBrocade(p tpsyParams, u, v float64, b tpsyBotehEval, bud, vine, microDot float64) tpsySample {
	weaveH, weaveCrev := tpsyWeaveTwill(u, v, p.weaveFreq)
	// Subtle tonal damask diamond jacquard under-pattern in the burgundy ground.
	damask := 0.5 + 0.5*math.Cos(2.0*math.Pi*u*float64(p.gridN*2))*math.Cos(2.0*math.Pi*v*float64(p.gridN*2))

	burgundy := [3]float64{0.28, 0.06, 0.11}
	burgundyLite := [3]float64{0.40, 0.10, 0.16}
	gold := [3]float64{0.81, 0.64, 0.25}
	champagne := [3]float64{0.93, 0.82, 0.50}
	bronze := [3]float64{0.58, 0.42, 0.15}

	groundCol := tpsyMixRGB(burgundy, burgundyLite, damask*0.45)
	col := tpsyScaleScalarRGB(groundCol, 0.90+0.18*weaveH)

	// Metallic gold threads woven for vines, buds, and embossed paisley.
	metalBoost := 0.45 + 0.55*p.metallicAccent
	goldTone := tpsyMixRGB(bronze, gold, metalBoost)
	col = tpsyMixRGB(col, goldTone, vine*0.85)
	col = tpsyMixRGB(col, champagne, microDot*0.90)
	col = tpsyMixRGB(col, goldTone, bud*0.92)

	var metalMask float64
	metalMask = math.Max(vine*0.85, math.Max(microDot*0.9, bud*0.9))

	if b.inside > 0.001 {
		inner := tpsyMixRGB(bronze, gold, 0.55+0.45*b.embossH)
		inner = tpsyMixRGB(inner, burgundyLite, b.ring1*0.65)
		inner = tpsyMixRGB(inner, champagne, b.ring2*0.85)
		inner = tpsyMixRGB(inner, champagne, b.filigree*0.85)
		inner = tpsyMixRGB(inner, champagne, b.dots*0.92)
		inner = tpsyMixRGB(inner, tpsyMixRGB(burgundy, gold, 0.50), b.nucleus*0.80)
		inner = tpsyMixRGB(inner, champagne, b.rim*0.92)
		col = tpsyMixRGB(col, inner, b.inside)
		metalMask = math.Max(metalMask, b.inside*(0.70+0.30*b.rim+0.25*b.dots))
	}

	motifMask := tpsyClamp01(math.Max(b.inside, math.Max(bud, math.Max(vine*0.8, microDot))))
	// Strong jacquard embossed relief for brocade tapestry.
	h := 0.28 + 0.18*(weaveH-0.5)*p.weaveDepth + 0.06*damask + 0.44*b.embossH + 0.14*b.rim + 0.10*b.dots + 0.22*bud + 0.14*vine + 0.10*microDot

	// Dramatic metallic thread roughness contrast: low roughness on gold threads vs matte burgundy ground.
	metalRough := 0.42 - 0.24*p.metallicAccent
	groundRough := 0.78 - 0.08*damask + 0.08*(1.0-weaveH)*p.weaveDepth
	rough := tpsyMix(groundRough, metalRough, tpsyClamp01(metalMask))

	crevice := tpsyClamp01(weaveCrev*0.50*p.weaveDepth + b.edgeAO*0.78)
	return tpsyApplyWear(p, u, v, col, h, rough, motifMask, crevice)
}

// tpsyShadeIndigo synthesizes hand-stamped bohemian indigo-and-cream block-print linen paisley.
func tpsyShadeIndigo(p tpsyParams, u, v float64, b tpsyBotehEval, bud, vine, microDot float64) tpsySample {
	// Coarse slubbed linen weave.
	weaveH, weaveCrev := tpsyWeavePlain(u, v, p.weaveFreq, 0.26, p.seed+857)
	// Vat-dyed indigo mottling.
	mottle := tpsyPeriodicFBM(u, v, 4, 4, 3, p.seed+863)

	indigoDark := [3]float64{0.09, 0.16, 0.30}
	indigoMid := [3]float64{0.16, 0.26, 0.45}
	slateBlue := [3]float64{0.31, 0.43, 0.60}
	cream := [3]float64{0.91, 0.87, 0.77}
	ochreTint := [3]float64{0.82, 0.74, 0.56}

	ground := tpsyMixRGB(indigoDark, indigoMid, mottle)
	col := tpsyScaleScalarRGB(ground, 0.90+0.18*weaveH)

	// Hand-stamped resist cream block print with subtle dye bleed imperfection.
	stampBreak := 0.84 + 0.16*tpsyPeriodicFBM(u, v, 20, 20, 2, p.seed+877)
	col = tpsyMixRGB(col, cream, vine*0.78*stampBreak)
	col = tpsyMixRGB(col, cream, microDot*0.86*stampBreak)
	col = tpsyMixRGB(col, tpsyMixRGB(cream, slateBlue, 0.25), bud*0.85*stampBreak)

	if b.inside > 0.001 {
		inner := tpsyMixRGB(cream, slateBlue, 0.20)
		inner = tpsyMixRGB(inner, indigoMid, b.ring1*0.82)
		inner = tpsyMixRGB(inner, cream, b.ring2*0.90)
		inner = tpsyMixRGB(inner, slateBlue, b.filigree*0.70)
		inner = tpsyMixRGB(inner, cream, b.dots*0.92)
		inner = tpsyMixRGB(inner, indigoDark, b.nucleus*0.76)
		inner = tpsyMixRGB(inner, tpsyMixRGB(cream, ochreTint, p.metallicAccent*0.45), b.rim*0.90)
		col = tpsyMixRGB(col, inner, b.inside*stampBreak)
	}

	motifMask := tpsyClamp01(math.Max(b.inside, math.Max(bud, math.Max(vine*0.8, microDot))))
	// Prominent coarse linen threads dominate height.
	h := 0.42 + 0.32*(weaveH-0.5)*p.weaveDepth + 0.07*b.embossH + 0.04*b.rim
	// Earthy matte linen roughness (0.78-0.94).
	rough := 0.88 - 0.06*motifMask - 0.08*b.rim*p.metallicAccent + 0.08*(1.0-weaveH)*p.weaveDepth
	crevice := tpsyClamp01(weaveCrev*0.68*p.weaveDepth + b.edgeAO*0.22)
	return tpsyApplyWear(p, u, v, col, h, rough, motifMask, crevice)
}

// tpsyShadePsychedelic synthesizes vivid 1970s jewel-tone swirling oversized paisley over plush velvet nap.
func tpsyShadePsychedelic(p tpsyParams, u, v float64, b tpsyBotehEval, bud, vine, microDot float64) tpsySample {
	// Plush velvet nap micro-pile texture.
	napFine := tpsyPeriodicFBM(u, v, p.weaveFreq, p.weaveFreq, 2, p.seed+907)
	napDir := 0.5 + 0.5*math.Sin(2.0*math.Pi*(u*2.0+v*3.0)+tpsyPeriodicFBM(u, v, 3, 3, 2, p.seed+919)*3.0)
	velvetH := 0.65*napFine + 0.35*napDir

	plumGround := [3]float64{0.16, 0.05, 0.24}
	magenta := [3]float64{0.85, 0.12, 0.48}
	emerald := [3]float64{0.07, 0.62, 0.40}
	gold := [3]float64{0.94, 0.71, 0.14}
	tangerine := [3]float64{0.91, 0.36, 0.11}

	col := tpsyScaleScalarRGB(plumGround, 0.85+0.26*velvetH)
	col = tpsyMixRGB(col, emerald, vine*0.86)
	col = tpsyMixRGB(col, gold, microDot*0.92)
	col = tpsyMixRGB(col, tpsyMixRGB(tangerine, gold, 0.45), bud*0.92)

	if b.inside > 0.001 {
		baseTone := magenta
		if b.variantID > 0.5 {
			baseTone = emerald
		}
		inner := tpsyMixRGB(baseTone, tangerine, b.ring1*0.88)
		inner = tpsyMixRGB(inner, gold, b.ring2*0.90)
		inner = tpsyMixRGB(inner, emerald, b.filigree*0.78)
		inner = tpsyMixRGB(inner, gold, b.dots*0.94)
		inner = tpsyMixRGB(inner, tpsyMixRGB(magenta, gold, 0.50), b.nucleus*0.92)
		inner = tpsyMixRGB(inner, gold, b.rim*0.92)
		col = tpsyMixRGB(col, inner, b.inside)
	}

	motifMask := tpsyClamp01(math.Max(b.inside, math.Max(bud, math.Max(vine*0.8, microDot))))
	h := 0.36 + 0.20*(velvetH-0.5)*p.weaveDepth + 0.28*b.embossH + 0.10*b.rim + 0.08*bud + 0.06*vine
	// Plush velvet roughness modulated by directional nap sheen and metallic gold rims.
	rough := 0.72 - 0.14*napDir - 0.22*b.rim*p.metallicAccent + 0.08*(1.0-napFine)*p.weaveDepth
	crevice := tpsyClamp01((1.0-napFine)*0.38*p.weaveDepth + b.edgeAO*0.48)
	return tpsyApplyWear(p, u, v, col, h, rough, motifMask, crevice)
}

// tpsyApplyWear applies periodic fading, fiber rub-off, and roughness aging controlled by p.wear.
func tpsyApplyWear(p tpsyParams, u, v float64, col [3]float64, h, rough, motifMask, crevice float64) tpsySample {
	if p.wear > 0.001 {
		fadePatch := tpsyPeriodicFBM(u, v, 3, 3, 3, p.seed+941)
		scuff := tpsyPeriodicFBM(u, v, 14, 14, 2, p.seed+953)
		wMask := tpsySmoothstep(0.32, 0.88, fadePatch*0.65+scuff*0.35) * p.wear

		// Desaturate and slightly wash out worn textile fibers.
		luma := 0.2126*col[0] + 0.7152*col[1] + 0.0722*col[2]
		washed := [3]float64{
			tpsyMix(col[0], luma*0.85+0.14, wMask*0.58),
			tpsyMix(col[1], luma*0.85+0.13, wMask*0.58),
			tpsyMix(col[2], luma*0.85+0.12, wMask*0.58),
		}
		col = washed
		// Worn fibers flatten slightly and become rougher/fuzzier.
		h = tpsyMix(h, 0.45, wMask*0.28)
		rough = tpsyClamp01(rough + wMask*0.18)
	}

	return tpsySample{
		albedo:    tpsyClampRGB(col),
		height:    tpsyClamp01(h),
		roughness: tpsyClamp01(rough),
		motifMask: tpsyClamp01(motifMask),
		crevice:   tpsyClamp01(crevice),
	}
}

// --- Deterministic periodic noise and math utilities (tpsy-prefixed) ---

func tpsyPeriodicFBM(u, v float64, fx, fy, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 1.0
	curX, curY := fx, fy
	for i := range octaves {
		sum += amp * tpsyPeriodicValueNoise(u, v, curX, curY, seed+int64(i)*131)
		ampSum += amp
		amp *= 0.5
		curX *= 2
		curY *= 2
	}
	return sum / ampSum
}

func tpsyPeriodicValueNoise(u, v float64, fx, fy int, seed int64) float64 {
	x := u * float64(fx)
	y := v * float64(fy)
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	tx := x - float64(x0)
	ty := y - float64(y0)
	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	ix0 := tpsyMod(x0, fx)
	ix1 := tpsyMod(x0+1, fx)
	iy0 := tpsyMod(y0, fy)
	iy1 := tpsyMod(y0+1, fy)

	n00 := tpsyHashFloat(tpsyHash2D(ix0, iy0, seed))
	n10 := tpsyHashFloat(tpsyHash2D(ix1, iy0, seed))
	n01 := tpsyHashFloat(tpsyHash2D(ix0, iy1, seed))
	n11 := tpsyHashFloat(tpsyHash2D(ix1, iy1, seed))

	nx0 := tpsyMix(n00, n10, sx)
	nx1 := tpsyMix(n01, n11, sx)
	return tpsyMix(nx0, nx1, sy)
}

func tpsyHash2D(x, y int, seed int64) uint64 {
	h := uint64(x)*0x9e3779b185ebca87 ^ uint64(y)*0xc2b2ae3d27d4eb4f ^ uint64(seed)*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}

func tpsyHashFloat(h uint64) float64 {
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tpsyMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tpsyWrap01(v float64) float64 {
	v = v - math.Floor(v)
	if v < 0 {
		v += 1.0
	}
	return v
}

func tpsyClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tpsyClamp01(v float64) float64 {
	return tpsyClamp(v, 0, 1)
}

func tpsyClampRGB(c [3]float64) [3]float64 {
	return [3]float64{tpsyClamp01(c[0]), tpsyClamp01(c[1]), tpsyClamp01(c[2])}
}

func tpsyMix(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tpsyMixRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tpsyScaleScalarRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{c[0] * s, c[1] * s, c[2] * s}
}

func tpsySmoothstep(e0, e1, x float64) float64 {
	if e1 == e0 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := tpsyClamp01((x - e0) / (e1 - e0))
	return t * t * (3.0 - 2.0*t)
}

func tpsyQuantizeU8(v float64) uint8 {
	v = tpsyClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tpsyRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
