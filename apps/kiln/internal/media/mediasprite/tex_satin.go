package mediasprite

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexSatinPreset names a procedural silk satin or brocade material preset.
type TexSatinPreset string

const (
	TexSatinChampagne TexSatinPreset = "champagne"
	TexSatinCrimson   TexSatinPreset = "crimson"
	TexSatinKimono    TexSatinPreset = "kimono"
	TexSatinShotSilk  TexSatinPreset = "shotsilk"
	TexSatinQuilted   TexSatinPreset = "quilted"
)

// TexSatinMode names the primary output PBR channel rendered by texsatin.
type TexSatinMode string

const (
	TexSatinAlbedo    TexSatinMode = "albedo"
	TexSatinNormal    TexSatinMode = "normal"
	TexSatinRoughness TexSatinMode = "roughness"
	TexSatinHeight    TexSatinMode = "height"
	TexSatinAO        TexSatinMode = "ao"
)

const (
	DefaultTexSatinWidth         = 512
	DefaultTexSatinHeight        = 512
	MinTexSatinDim               = 1
	MaxTexSatinDim               = 4096
	DefaultTexSatinPreset        = TexSatinChampagne
	DefaultTexSatinMode          = TexSatinAlbedo
	DefaultTexSatinScale         = 1.0
	MinTexSatinScale             = 0.25
	MaxTexSatinScale             = 8.0
	DefaultTexSatinThreadDensity = 96
	MinTexSatinThreadDensity     = 16
	MaxTexSatinThreadDensity     = 512
	DefaultTexSatinSheen         = 0.75
	MinTexSatinSheen             = 0.0
	MaxTexSatinSheen             = 1.0
	DefaultTexSatinFoldDepth     = 0.55
	MinTexSatinFoldDepth         = 0.0
	MaxTexSatinFoldDepth         = 1.0
	DefaultTexSatinQuiltSize     = 6
	MinTexSatinQuiltSize         = 2
	MaxTexSatinQuiltSize         = 24
	DefaultTexSatinSeed          = int64(1)
)

// ListTexSatinPresets returns all supported satin presets in canonical order.
func ListTexSatinPresets() []string {
	return []string{
		string(TexSatinChampagne),
		string(TexSatinCrimson),
		string(TexSatinKimono),
		string(TexSatinShotSilk),
		string(TexSatinQuilted),
	}
}

// ParseTexSatinPreset validates and normalizes a satin preset name.
func ParseTexSatinPreset(raw string) (TexSatinPreset, error) {
	p := TexSatinPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexSatinChampagne, TexSatinCrimson, TexSatinKimono, TexSatinShotSilk, TexSatinQuilted:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex satin preset %q (want %s)", raw, strings.Join(ListTexSatinPresets(), ", "))
	}
}

// ListTexSatinModes returns all supported satin output modes in canonical order.
func ListTexSatinModes() []string {
	return []string{
		string(TexSatinAlbedo),
		string(TexSatinNormal),
		string(TexSatinRoughness),
		string(TexSatinHeight),
		string(TexSatinAO),
	}
}

// ParseTexSatinMode validates and normalizes a satin output mode name.
func ParseTexSatinMode(raw string) (TexSatinMode, error) {
	m := TexSatinMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexSatinAlbedo, TexSatinNormal, TexSatinRoughness, TexSatinHeight, TexSatinAO:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex satin mode %q (want %s)", raw, strings.Join(ListTexSatinModes(), ", "))
	}
}

// TexSatinOptions configures procedural seamless silk satin PBR texture synthesis.
type TexSatinOptions struct {
	Width         int
	Height        int
	Preset        TexSatinPreset
	Mode          TexSatinMode
	Scale         float64
	ThreadDensity int
	Sheen         float64
	FoldDepth     float64
	QuiltSize     int
	Seed          int64
	OutNormal     string
	OutRoughness  string
	OutHeight     string
	OutAO         string
}

// DefaultTexSatinOptions returns TexSatinOptions populated with defaults.
func DefaultTexSatinOptions() TexSatinOptions {
	return TexSatinOptions{
		Width:         DefaultTexSatinWidth,
		Height:        DefaultTexSatinHeight,
		Preset:        DefaultTexSatinPreset,
		Mode:          DefaultTexSatinMode,
		Scale:         DefaultTexSatinScale,
		ThreadDensity: DefaultTexSatinThreadDensity,
		Sheen:         DefaultTexSatinSheen,
		FoldDepth:     DefaultTexSatinFoldDepth,
		QuiltSize:     DefaultTexSatinQuiltSize,
		Seed:          DefaultTexSatinSeed,
	}
}

// TexSatinReport summarizes a generated satin texture or PBR map set.
type TexSatinReport struct {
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
	ThreadDensity   int     `json:"threadDensity"`
	Sheen           float64 `json:"sheen"`
	FoldDepth       float64 `json:"foldDepth"`
	QuiltSize       int     `json:"quiltSize"`
	Seed            int64   `json:"seed"`
	MeanHeight      float64 `json:"meanHeight"`
	MeanRoughness   float64 `json:"meanRoughness"`
	MeanAO          float64 `json:"meanAO"`
	MeanLuminance   float64 `json:"meanLuminance"`
	ContrastStdDev  float64 `json:"contrastStdDev"`
}

// TexSatinOutputs holds the primary image and any requested companion PBR maps.
type TexSatinOutputs struct {
	Primary   *image.NRGBA
	Normal    *image.NRGBA
	Roughness *image.NRGBA
	Height    *image.NRGBA
	AO        *image.NRGBA
}

type tsatParams struct {
	width         int
	height        int
	preset        TexSatinPreset
	mode          TexSatinMode
	scale         float64
	freqMul       int
	threadDensity int
	sheen         float64
	foldDepth     float64
	quiltSize     int
	seed          int64
}

type tsatSample struct {
	albedo    [3]float64
	height    float64
	roughness float64
	ao        float64
}

// GenerateSatin synthesizes a single satin PBR channel image for opts.Mode.
func GenerateSatin(opts TexSatinOptions) (*image.NRGBA, TexSatinReport, error) {
	out, rep, err := tsatGenerate(opts, false, false, false, false)
	if err != nil {
		return nil, TexSatinReport{}, err
	}
	return out.Primary, rep, nil
}

// GenerateSatinSet synthesizes the primary mode image plus any requested companion PBR maps.
func GenerateSatinSet(opts TexSatinOptions, wantNormal, wantRoughness, wantHeight, wantAO bool) (TexSatinOutputs, TexSatinReport, error) {
	return tsatGenerate(opts, wantNormal, wantRoughness, wantHeight, wantAO)
}

// GenerateSatinFile synthesizes the satin texture (and any companion maps configured via
// opts.OutNormal, opts.OutRoughness, opts.OutHeight, opts.OutAO) and writes them as PNGs.
func GenerateSatinFile(outPath string, opts TexSatinOptions) (TexSatinReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexSatinReport{}, fmt.Errorf("media: output path is required")
	}
	wantNormal := strings.TrimSpace(opts.OutNormal) != ""
	wantRoughness := strings.TrimSpace(opts.OutRoughness) != ""
	wantHeight := strings.TrimSpace(opts.OutHeight) != ""
	wantAO := strings.TrimSpace(opts.OutAO) != ""

	outputs, report, err := tsatGenerate(opts, wantNormal, wantRoughness, wantHeight, wantAO)
	if err != nil {
		return TexSatinReport{}, err
	}
	if err := tsatWritePNGPath(outPath, outputs.Primary); err != nil {
		return TexSatinReport{}, err
	}
	report.Output = outPath

	if wantNormal {
		if err := tsatWritePNGPath(opts.OutNormal, outputs.Normal); err != nil {
			return TexSatinReport{}, err
		}
		report.NormalOutput = opts.OutNormal
	}
	if wantRoughness {
		if err := tsatWritePNGPath(opts.OutRoughness, outputs.Roughness); err != nil {
			return TexSatinReport{}, err
		}
		report.RoughnessOutput = opts.OutRoughness
	}
	if wantHeight {
		if err := tsatWritePNGPath(opts.OutHeight, outputs.Height); err != nil {
			return TexSatinReport{}, err
		}
		report.HeightOutput = opts.OutHeight
	}
	if wantAO {
		if err := tsatWritePNGPath(opts.OutAO, outputs.AO); err != nil {
			return TexSatinReport{}, err
		}
		report.AOOutput = opts.OutAO
	}
	return report, nil
}

func tsatWritePNGPath(path string, img image.Image) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(path, img)
}

func tsatResolveParams(opts TexSatinOptions) (tsatParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexSatinWidth
	}
	if w < MinTexSatinDim || w > MaxTexSatinDim {
		return tsatParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexSatinDim, MaxTexSatinDim, w)
	}
	h := opts.Height
	if h == 0 {
		h = DefaultTexSatinHeight
	}
	if h < MinTexSatinDim || h > MaxTexSatinDim {
		return tsatParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexSatinDim, MaxTexSatinDim, h)
	}

	preset := opts.Preset
	if preset == "" {
		preset = DefaultTexSatinPreset
	}
	preset, err := ParseTexSatinPreset(string(preset))
	if err != nil {
		return tsatParams{}, err
	}

	mode := opts.Mode
	if mode == "" {
		mode = DefaultTexSatinMode
	}
	mode, err = ParseTexSatinMode(string(mode))
	if err != nil {
		return tsatParams{}, err
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexSatinScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < MinTexSatinScale || scale > MaxTexSatinScale {
		return tsatParams{}, fmt.Errorf("media: scale must be between %g and %g, got %v", MinTexSatinScale, MaxTexSatinScale, scale)
	}

	threadDensity := opts.ThreadDensity
	if threadDensity == 0 {
		threadDensity = DefaultTexSatinThreadDensity
	}
	if threadDensity < MinTexSatinThreadDensity || threadDensity > MaxTexSatinThreadDensity {
		return tsatParams{}, fmt.Errorf("media: threadDensity must be between %d and %d, got %d", MinTexSatinThreadDensity, MaxTexSatinThreadDensity, threadDensity)
	}

	sheen := opts.Sheen
	if math.IsNaN(sheen) || math.IsInf(sheen, 0) || sheen < MinTexSatinSheen || sheen > MaxTexSatinSheen {
		return tsatParams{}, fmt.Errorf("media: sheen must be between %g and %g, got %v", MinTexSatinSheen, MaxTexSatinSheen, sheen)
	}

	foldDepth := opts.FoldDepth
	if math.IsNaN(foldDepth) || math.IsInf(foldDepth, 0) || foldDepth < MinTexSatinFoldDepth || foldDepth > MaxTexSatinFoldDepth {
		return tsatParams{}, fmt.Errorf("media: foldDepth must be between %g and %g, got %v", MinTexSatinFoldDepth, MaxTexSatinFoldDepth, foldDepth)
	}

	quiltSize := opts.QuiltSize
	if quiltSize == 0 {
		quiltSize = DefaultTexSatinQuiltSize
	}
	if quiltSize < MinTexSatinQuiltSize || quiltSize > MaxTexSatinQuiltSize {
		return tsatParams{}, fmt.Errorf("media: quiltSize must be between %d and %d, got %d", MinTexSatinQuiltSize, MaxTexSatinQuiltSize, quiltSize)
	}

	freqMul := max(1, int(math.Round(scale)))
	return tsatParams{
		width:         w,
		height:        h,
		preset:        preset,
		mode:          mode,
		scale:         scale,
		freqMul:       freqMul,
		threadDensity: threadDensity,
		sheen:         sheen,
		foldDepth:     foldDepth,
		quiltSize:     quiltSize,
		seed:          opts.Seed,
	}, nil
}

func tsatGenerate(opts TexSatinOptions, wantNormal, wantRoughness, wantHeight, wantAO bool) (TexSatinOutputs, TexSatinReport, error) {
	p, err := tsatResolveParams(opts)
	if err != nil {
		return TexSatinOutputs{}, TexSatinReport{}, err
	}

	total := p.width * p.height
	albedoBuf := make([][3]float64, total)
	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	aoBuf := make([]float64, total)

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowIdx := y * p.width
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := tsatEvalPixel(p, u, v)
			idx := rowIdx + x
			albedoBuf[idx] = s.albedo
			heightBuf[idx] = s.height
			roughBuf[idx] = s.roughness
			aoBuf[idx] = s.ao
		}
	}

	rect := image.Rect(0, 0, p.width, p.height)
	primary := image.NewNRGBA(rect)
	var normalImg, roughnessImg, heightImg, aoImg *image.NRGBA
	if wantNormal {
		normalImg = image.NewNRGBA(rect)
	}
	if wantRoughness {
		roughnessImg = image.NewNRGBA(rect)
	}
	if wantHeight {
		heightImg = image.NewNRGBA(rect)
	}
	if wantAO {
		aoImg = image.NewNRGBA(rect)
	}

	needNormal := wantNormal || p.mode == TexSatinNormal
	normalStrength := tsatNormalStrength(p)

	var heightSum, roughSum, aoSum, lumaSum, lumaSqSum float64
	for y := range p.height {
		ym := (y - 1 + p.height) % p.height
		yp := (y + 1) % p.height
		rowIdx := y * p.width
		rowOff := y * primary.Stride
		for x := range p.width {
			xm := (x - 1 + p.width) % p.width
			xp := (x + 1) % p.width
			idx := rowIdx + x

			hC := heightBuf[idx]
			rC := roughBuf[idx]

			// Periodic 3x3 local cavity AO blended with analytical fold/seam AO.
			hMean := (heightBuf[ym*p.width+xm] + heightBuf[ym*p.width+x] + heightBuf[ym*p.width+xp] +
				heightBuf[rowIdx+xm] + heightBuf[rowIdx+xp] +
				heightBuf[yp*p.width+xm] + heightBuf[yp*p.width+x] + heightBuf[yp*p.width+xp]) * 0.125
			cavity := tsatClamp01(1.0 - math.Max(0, hMean-hC)*2.8)
			aoC := tsatClamp01(aoBuf[idx] * (0.72 + 0.28*cavity))

			var nr8, ng8, nb8 uint8
			if needNormal {
				// Periodic Sobel gradient for seamless tangent-space normal map.
				tl := heightBuf[ym*p.width+xm]
				tc := heightBuf[ym*p.width+x]
				tr := heightBuf[ym*p.width+xp]
				ml := heightBuf[rowIdx+xm]
				mr := heightBuf[rowIdx+xp]
				bl := heightBuf[yp*p.width+xm]
				bc := heightBuf[yp*p.width+x]
				br := heightBuf[yp*p.width+xp]

				dx := ((tr + 2.0*mr + br) - (tl + 2.0*ml + bl)) * 0.125 * normalStrength
				dy := ((bl + 2.0*bc + br) - (tl + 2.0*tc + tr)) * 0.125 * normalStrength
				nx := -dx
				ny := -dy
				nz := 1.0
				invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
				nx *= invLen
				ny *= invLen
				nz *= invLen
				nr8 = tsatQuantizeU8(nx*0.5 + 0.5)
				ng8 = tsatQuantizeU8(ny*0.5 + 0.5)
				nb8 = tsatQuantizeU8(nz*0.5 + 0.5)
			}

			heightSum += hC
			roughSum += rC
			aoSum += aoC

			var pr, pg, pb uint8
			switch p.mode {
			case TexSatinNormal:
				pr, pg, pb = nr8, ng8, nb8
			case TexSatinRoughness:
				v8 := tsatQuantizeU8(rC)
				pr, pg, pb = v8, v8, v8
			case TexSatinHeight:
				v8 := tsatQuantizeU8(hC)
				pr, pg, pb = v8, v8, v8
			case TexSatinAO:
				v8 := tsatQuantizeU8(aoC)
				pr, pg, pb = v8, v8, v8
			default:
				col := albedoBuf[idx]
				pr = tsatQuantizeU8(col[0])
				pg = tsatQuantizeU8(col[1])
				pb = tsatQuantizeU8(col[2])
			}

			o := rowOff + x*4
			primary.Pix[o+0] = pr
			primary.Pix[o+1] = pg
			primary.Pix[o+2] = pb
			primary.Pix[o+3] = 255

			luma := (0.2126*float64(pr) + 0.7152*float64(pg) + 0.0722*float64(pb)) / 255.0
			lumaSum += luma
			lumaSqSum += luma * luma

			if normalImg != nil {
				normalImg.Pix[o+0] = nr8
				normalImg.Pix[o+1] = ng8
				normalImg.Pix[o+2] = nb8
				normalImg.Pix[o+3] = 255
			}
			if roughnessImg != nil {
				rv := tsatQuantizeU8(rC)
				roughnessImg.Pix[o+0] = rv
				roughnessImg.Pix[o+1] = rv
				roughnessImg.Pix[o+2] = rv
				roughnessImg.Pix[o+3] = 255
			}
			if heightImg != nil {
				hv := tsatQuantizeU8(hC)
				heightImg.Pix[o+0] = hv
				heightImg.Pix[o+1] = hv
				heightImg.Pix[o+2] = hv
				heightImg.Pix[o+3] = 255
			}
			if aoImg != nil {
				av := tsatQuantizeU8(aoC)
				aoImg.Pix[o+0] = av
				aoImg.Pix[o+1] = av
				aoImg.Pix[o+2] = av
				aoImg.Pix[o+3] = 255
			}
		}
	}

	n := float64(total)
	meanLuma := lumaSum / n
	variance := math.Max(0, lumaSqSum/n-meanLuma*meanLuma)

	report := TexSatinReport{
		Width:          p.width,
		Height:         p.height,
		Preset:         string(p.preset),
		Mode:           string(p.mode),
		Scale:          tsatRound6(p.scale),
		ThreadDensity:  p.threadDensity,
		Sheen:          tsatRound6(p.sheen),
		FoldDepth:      tsatRound6(p.foldDepth),
		QuiltSize:      p.quiltSize,
		Seed:           p.seed,
		MeanHeight:     tsatRound6(heightSum / n),
		MeanRoughness:  tsatRound6(roughSum / n),
		MeanAO:         tsatRound6(aoSum / n),
		MeanLuminance:  tsatRound6(meanLuma),
		ContrastStdDev: tsatRound6(math.Sqrt(variance)),
	}
	return TexSatinOutputs{
		Primary:   primary,
		Normal:    normalImg,
		Roughness: roughnessImg,
		Height:    heightImg,
		AO:        aoImg,
	}, report, nil
}

func tsatNormalStrength(p tsatParams) float64 {
	resScale := float64(max(p.width, p.height)) / 256.0
	if resScale < 0.5 {
		resScale = 0.5
	}
	base := 3.2 * (0.45 + 0.85*p.foldDepth)
	if p.preset == TexSatinQuilted {
		base = 4.6 * (0.55 + 0.75*p.foldDepth)
	}
	return base * math.Sqrt(resScale)
}

func tsatEvalPixel(p tsatParams, u, v float64) tsatSample {
	switch p.preset {
	case TexSatinCrimson:
		return tsatEvalCrimson(p, u, v)
	case TexSatinKimono:
		return tsatEvalKimono(p, u, v)
	case TexSatinShotSilk:
		return tsatEvalShotSilk(p, u, v)
	case TexSatinQuilted:
		return tsatEvalQuilted(p, u, v)
	default:
		return tsatEvalChampagne(p, u, v)
	}
}

// tsatSatinWeave evaluates a fine periodic 5-harness satin micro-weave signal.
// Returns (weaveHeight 0..1, warpLuster 0..1, weftBias 0..1).
func tsatSatinWeave(u, v float64, density int, seed int64) (float64, float64, float64) {
	f := float64(density)
	// Fine warp-dominant ribs (long satin floats along V, narrow columns along U).
	warpRib := 0.5 + 0.5*math.Cos(2.0*math.Pi*u*f)
	weftRib := 0.5 + 0.5*math.Cos(2.0*math.Pi*v*f)

	// 5-harness satin staggered tie-down dimples (strictly periodic modulo density).
	ix := tsatMod(int(math.Floor(u*f)), density)
	iy := tsatMod(int(math.Floor(v*f)), density)
	fx := u*f - math.Floor(u*f)
	fy := v*f - math.Floor(v*f)
	tie := 0.0
	if tsatMod(ix+2*iy, 5) == 0 {
		dx := fx - 0.5
		dy := fy - 0.5
		tie = math.Exp(-(dx*dx + dy*dy) * 14.0)
	}

	// Subtle organic silk fiber variation along the warp direction.
	fiber := tsatPeriodicNoise(u, v, density, max(4, density/4), seed+13)
	weaveH := tsatClamp01(0.62*warpRib + 0.18*weftRib - 0.22*tie + 0.14*(fiber-0.5) + 0.12)
	warpLuster := tsatClamp01(0.75*warpRib + 0.25*fiber - 0.30*tie)
	weftBias := tsatClamp01(0.55*weftRib + 0.45*tie)
	return weaveH, warpLuster, weftBias
}

// tsatDrapeField evaluates smooth periodic organic silk drape folds.
// Returns (foldHeight 0..1, slopeSheen 0..1, valleyDepth 0..1).
func tsatDrapeField(u, v float64, freqMul int, foldDepth float64, seed int64) (float64, float64, float64) {
	fBase := max(1, 2*freqMul)
	// Domain warp for fluid, non-mechanical drapery waves.
	wx := 0.11 * (tsatPeriodicFBM(u, v, fBase, fBase, 3, seed+101) - 0.5)
	wy := 0.11 * (tsatPeriodicFBM(u, v, fBase, fBase, 3, seed+211) - 0.5)
	wu := u + wx
	wv := v + wy

	// Primary diagonal drapery waves (strictly integer frequencies for seamless wrap).
	phase1 := 2.0 * math.Pi * (float64(fBase)*wu + float64(max(1, freqMul))*wv)
	phase2 := 2.0 * math.Pi * (float64(max(1, freqMul))*wu - float64(fBase)*wv)
	w1 := 0.5 + 0.5*math.Sin(phase1)
	w2 := 0.5 + 0.5*math.Sin(phase2+1.2)
	fNoise := tsatPeriodicFBM(wu, wv, max(2, 3*freqMul), max(2, 2*freqMul), 3, seed+307)

	rawFold := 0.52*w1 + 0.24*w2 + 0.24*fNoise
	// Softly accentuate silk fold crests and rounded valleys.
	shaped := tsatSmoothstep(0.08, 0.92, rawFold)
	foldH := tsatMix(0.5, shaped, 0.20+0.80*foldDepth)

	// Grazing silk sheen peaks on curved fold shoulders where the derivative aligns with the light.
	gradApprox := math.Cos(phase1)*0.65 + math.Cos(phase2+1.2)*0.35
	slopeSheen := tsatClamp01(math.Pow(0.5+0.5*gradApprox, 2.2) * (0.45 + 0.55*shaped))
	valley := tsatClamp01(math.Pow(1.0-shaped, 1.6) * foldDepth)
	return tsatClamp01(foldH), slopeSheen, valley
}

// tsatEvalChampagne synthesizes smooth ivory-gold bridal silk satin with ultra-fine directional
// warp sheen, soft organic drape ripples, and low specular roughness.
func tsatEvalChampagne(p tsatParams, u, v float64) tsatSample {
	weaveH, warpLuster, _ := tsatSatinWeave(u, v, p.threadDensity, p.seed+19)
	foldH, slopeSheen, valley := tsatDrapeField(u, v, p.freqMul, p.foldDepth, p.seed+37)
	microSheen := tsatPeriodicFBM(u, v, max(4, 6*p.freqMul), max(2, 2*p.freqMul), 2, p.seed+59)

	height := tsatClamp01(0.84*foldH + 0.12*weaveH + 0.04*(microSheen-0.5))

	// Bridal champagne ivory-gold palette.
	valleyCol := [3]float64{0.73, 0.62, 0.47}
	baseCol := [3]float64{0.93, 0.87, 0.76}
	sheenCol := [3]float64{1.00, 0.98, 0.92}

	col := tsatMixRGB(valleyCol, baseCol, tsatClamp01(0.25+0.75*foldH))
	anisoBand := tsatClamp01((0.68*slopeSheen + 0.32*warpLuster) * p.sheen)
	col = tsatMixRGB(col, sheenCol, anisoBand*0.72)
	col = tsatScaleRGB(col, 0.96+0.07*warpLuster)

	// Very low specular roughness on smooth silk crests, slightly softer in valleys.
	roughness := tsatClamp01(0.16 + 0.14*(1.0-p.sheen) + 0.11*valley + 0.05*(1.0-warpLuster))
	ao := tsatClamp01(1.0 - 0.30*valley - 0.05*(1.0-weaveH))

	return tsatSample{
		albedo:    tsatClampRGB(col),
		height:    height,
		roughness: roughness,
		ao:        ao,
	}
}

// tsatEvalCrimson synthesizes rich theatrical ruby-red flowing satin with deep luminous
// fold valleys and high-contrast specular sheen.
func tsatEvalCrimson(p tsatParams, u, v float64) tsatSample {
	weaveH, warpLuster, _ := tsatSatinWeave(u, v, p.threadDensity, p.seed+73)
	foldH, slopeSheen, valley := tsatDrapeField(u, v, p.freqMul, p.foldDepth, p.seed+89)

	// Add sharper ridged gown creases for theatrical drapery depth.
	ridge := tsatPeriodicRidgedFBM(u, v, max(2, 3*p.freqMul), max(1, 2*p.freqMul), 3, p.seed+113)
	drape := tsatClamp01(0.68*foldH + 0.32*ridge)
	height := tsatClamp01(tsatMix(0.5, drape, 0.25+0.75*p.foldDepth)*0.86 + 0.14*weaveH)

	// Deep theatrical ruby-crimson palette with luminous rose-scarlet grazing sheen.
	deepValley := [3]float64{0.22, 0.02, 0.05}
	rubyBase := [3]float64{0.62, 0.06, 0.14}
	scarletCrest := [3]float64{0.84, 0.16, 0.25}
	luminousSheen := [3]float64{0.98, 0.44, 0.50}

	col := tsatMixRGB(deepValley, rubyBase, tsatSmoothstep(0.05, 0.55, drape))
	col = tsatMixRGB(col, scarletCrest, tsatSmoothstep(0.45, 0.92, drape)*0.75)

	specBand := tsatClamp01(math.Pow(slopeSheen, 1.35) * (0.55 + 0.45*warpLuster) * p.sheen)
	col = tsatMixRGB(col, luminousSheen, specBand*0.82)

	deepAO := tsatClamp01(1.0 - 0.50*valley - 0.18*(1.0-drape)*p.foldDepth - 0.05*(1.0-weaveH))
	roughness := tsatClamp01(0.14 + 0.16*(1.0-p.sheen) + 0.18*valley + 0.06*(1.0-warpLuster))

	return tsatSample{
		albedo:    tsatClampRGB(col),
		height:    height,
		roughness: roughness,
		ao:        deepAO,
	}
}

// tsatSeigaiha evaluates a seamless periodic Japanese seigaiha (overlapping wave fan) motif.
// Returns (goldMask 0..1, brocadeRelief 0..1, ringAccent 0..1).
func tsatSeigaiha(u, v float64, cells int) (float64, float64, float64) {
	// Even cell counts guarantee exact 2-row staggered wrap.
	cols := max(2, cells)
	rows := cols * 2
	gx := u * float64(cols)
	gy := v * float64(rows)

	baseRow := int(math.Floor(gy))
	baseCol := int(math.Floor(gx))

	// Check overlapping wave fans from front (higher row) to back (lower row).
	// Each fan has radius R in normalized cell coordinates where horizontal spacing is 1.0
	// and vertical row spacing is 0.5 (since rows = 2*cols).
	const radius = 0.52
	for dr := 1; dr >= -1; dr-- {
		r := baseRow + dr
		stagger := 0.0
		if tsatMod(r, 2) != 0 {
			stagger = 0.5
		}
		for dc := -1; dc <= 1; dc++ {
			c := baseCol + dc
			cx := float64(c) + stagger + 0.5
			cy := float64(r) + 0.5
			dx := gx - cx
			dy := (gy - cy) * 0.5 // scale Y to match circular aspect ratio
			dist := math.Sqrt(dx*dx + dy*dy)
			if dist <= radius {
				// Concentric wave rings inside the fan (4 gold arcs).
				ringCoord := (dist / radius) * 4.0
				ringFrac := ringCoord - math.Floor(ringCoord)
				// Smooth gold arc band with crisp jacquard edge.
				arc := tsatSmoothstep(0.18, 0.34, ringFrac) * (1.0 - tsatSmoothstep(0.68, 0.84, ringFrac))
				// Outer rim highlight on each overlapping fan crest.
				rim := tsatSmoothstep(0.84, 0.96, dist/radius)
				gold := tsatClamp01(math.Max(arc*0.92, rim*0.98))
				relief := tsatClamp01(0.35 + 0.55*gold + 0.10*(1.0-dist/radius))
				return gold, relief, rim
			}
		}
	}
	return 0.0, 0.25, 0.0
}

// tsatEvalKimono synthesizes ornate Japanese royal gold-and-indigo jacquard satin brocade
// with seamless geometric seigaiha wave luster motifs.
func tsatEvalKimono(p tsatParams, u, v float64) tsatSample {
	weaveH, warpLuster, weftBias := tsatSatinWeave(u, v, p.threadDensity, p.seed+131)
	foldH, slopeSheen, valley := tsatDrapeField(u, v, p.freqMul, p.foldDepth*0.75, p.seed+149)

	motifCells := max(2, p.quiltSize*p.freqMul)
	goldMask, brocadeRelief, rim := tsatSeigaiha(u, v, motifCells)

	// Jacquard brocade threads stand slightly proud of the indigo satin ground.
	height := tsatClamp01(0.56*foldH + 0.30*brocadeRelief + 0.14*weaveH)

	// Royal indigo satin ground vs woven metallic-gold brocade threads.
	indigoDeep := [3]float64{0.06, 0.10, 0.22}
	indigoBase := [3]float64{0.11, 0.18, 0.36}
	indigoSheen := [3]float64{0.24, 0.36, 0.62}

	goldDeep := [3]float64{0.62, 0.44, 0.14}
	goldBase := [3]float64{0.84, 0.65, 0.26}
	goldBright := [3]float64{0.99, 0.89, 0.54}

	groundCol := tsatMixRGB(indigoDeep, indigoBase, tsatClamp01(0.25+0.75*foldH))
	groundCol = tsatMixRGB(groundCol, indigoSheen, tsatClamp01(slopeSheen*p.sheen*0.70))

	brocadeCol := tsatMixRGB(goldDeep, goldBase, tsatClamp01(0.30+0.55*foldH+0.15*weftBias))
	goldSpec := tsatClamp01((0.55*slopeSheen + 0.45*warpLuster + 0.20*rim) * p.sheen)
	brocadeCol = tsatMixRGB(brocadeCol, goldBright, goldSpec*0.78)

	col := tsatMixRGB(groundCol, brocadeCol, goldMask)
	col = tsatScaleRGB(col, 0.94+0.10*weaveH)

	// Gold brocade threads have crisp metallic-like luster; indigo satin ground is silky smooth.
	baseRough := tsatMix(0.26, 0.18, goldMask)
	roughness := tsatClamp01(baseRough + 0.14*(1.0-p.sheen) + 0.10*valley + 0.05*(1.0-warpLuster))
	ao := tsatClamp01(1.0 - 0.28*valley - 0.14*(1.0-brocadeRelief)*0.5 - 0.06*(1.0-weaveH))

	return tsatSample{
		albedo:    tsatClampRGB(col),
		height:    height,
		roughness: roughness,
		ao:        ao,
	}
}

// tsatEvalShotSilk synthesizes iridescent duotone violet-and-teal shot-silk taffeta
// shifting hue across warp/weft highlights and organic ripples.
func tsatEvalShotSilk(p tsatParams, u, v float64) tsatSample {
	weaveH, warpLuster, weftBias := tsatSatinWeave(u, v, p.threadDensity, p.seed+173)
	foldH, slopeSheen, valley := tsatDrapeField(u, v, p.freqMul, p.foldDepth, p.seed+191)

	// Fine taffeta horizontal slub streaks (periodic anisotropic noise).
	slub := tsatPeriodicNoise(u, v, max(4, 6*p.freqMul), max(16, p.threadDensity/2), p.seed+223)
	height := tsatClamp01(0.76*foldH + 0.16*weaveH + 0.08*slub)

	// Shot-silk duotone palette: royal violet warp interwoven with iridescent peacock teal weft.
	violetShadow := [3]float64{0.18, 0.08, 0.30}
	violetMid := [3]float64{0.42, 0.18, 0.62}
	tealMid := [3]float64{0.08, 0.50, 0.56}
	tealHighlight := [3]float64{0.28, 0.86, 0.84}
	orchidHighlight := [3]float64{0.82, 0.52, 0.96}

	// Iridescent hue shift driven by fold slope, warp/weft interplay, and grazing sheen.
	iridShift := tsatClamp01(0.55*slopeSheen + 0.25*weftBias + 0.20*foldH)
	warpCol := tsatMixRGB(violetShadow, violetMid, tsatClamp01(0.25+0.75*foldH))
	weftCol := tsatMixRGB(tealMid, tealHighlight, tsatClamp01(0.20+0.80*slopeSheen))

	col := tsatMixRGB(warpCol, weftCol, tsatSmoothstep(0.22, 0.82, iridShift)*(0.50+0.50*p.sheen))
	// Pearlescent orchid-violet rim on high-luster warp crests.
	pearlBand := tsatClamp01(math.Pow(slopeSheen*warpLuster, 1.2) * p.sheen)
	col = tsatMixRGB(col, orchidHighlight, pearlBand*0.42)
	col = tsatScaleRGB(col, 0.93+0.12*slub)

	roughness := tsatClamp01(0.18 + 0.14*(1.0-p.sheen) + 0.10*valley + 0.08*(1.0-slub))
	ao := tsatClamp01(1.0 - 0.32*valley - 0.06*(1.0-weaveH))

	return tsatSample{
		albedo:    tsatClampRGB(col),
		height:    height,
		roughness: roughness,
		ao:        ao,
	}
}

// tsatEvalQuilted synthesizes puffy diamond-stitched padded satin jacket lining
// with recessed stitch seams and plush rounded pillows.
func tsatEvalQuilted(p tsatParams, u, v float64) tsatSample {
	weaveH, warpLuster, _ := tsatSatinWeave(u, v, p.threadDensity, p.seed+251)

	// Strictly periodic 45-degree diamond lattice: for integer N, (u+v)*N and (u-v)*N
	// shift by integers when u or v wraps by 1.0.
	n := float64(max(2, p.quiltSize*p.freqMul))
	a := u*n + v*n
	b := u*n - v*n
	fa := a - math.Floor(a)
	fb := b - math.Floor(b)

	// Distance to nearest diamond stitch seam (0 at seam, 0.5 at pillow center).
	da := math.Min(fa, 1.0-fa)
	db := math.Min(fb, 1.0-fb)
	seamDist := math.Min(da, db)

	// Plush rounded pillow dome profile.
	sa := math.Sin(math.Pi * fa)
	sb := math.Sin(math.Pi * fb)
	pillowRaw := math.Pow(tsatClamp01(sa*sb), 0.52)

	// Subtle tension pucker creases radiating gently from stitch intersections.
	cornerDist := math.Sqrt(da*da + db*db)
	pucker := 0.5 + 0.5*math.Sin(2.0*math.Pi*(a*2.0-b*2.0))
	tensionCrease := (1.0 - tsatSmoothstep(0.0, 0.24, cornerDist)) * pucker * 0.08 * p.foldDepth

	// Dashed running-stitch thread bumps along the recessed diamond seams.
	seamMask := 1.0 - tsatSmoothstep(0.015, 0.055, seamDist)
	alongCoord := fb
	if db < da {
		alongCoord = fa
	}
	stitchDash := tsatSmoothstep(0.25, 0.45, 0.5+0.5*math.Sin(2.0*math.Pi*alongCoord*6.0))
	stitchBump := seamMask * stitchDash * 0.09

	// Subtle organic puff variation per pillow tile (periodic modulo integer grid).
	organic := tsatPeriodicFBM(u, v, max(2, p.quiltSize), max(2, p.quiltSize), 2, p.seed+277)

	pillowH := tsatMix(0.35, pillowRaw, 0.35+0.65*p.foldDepth)
	height := tsatClamp01(0.08 + 0.80*pillowH - tensionCrease + stitchBump + 0.06*(weaveH-0.5) + 0.04*(organic-0.5))

	// Warm pearl-champagne quilted satin lining palette.
	seamCol := [3]float64{0.44, 0.36, 0.28}
	stitchCol := [3]float64{0.68, 0.59, 0.48}
	satinBase := [3]float64{0.78, 0.70, 0.58}
	pillowSheen := [3]float64{0.96, 0.91, 0.82}

	col := tsatMixRGB(seamCol, satinBase, tsatSmoothstep(0.02, 0.22, seamDist))
	crownSheen := tsatClamp01(math.Pow(pillowH, 1.35) * (0.55 + 0.45*warpLuster) * p.sheen)
	col = tsatMixRGB(col, pillowSheen, crownSheen*0.72)
	col = tsatMixRGB(col, stitchCol, seamMask*stitchDash*0.65)
	col = tsatScaleRGB(col, (0.95+0.08*weaveH)*(1.0-tensionCrease*1.4))

	// Smooth satin on puffed pillow crowns, matte recessed stitch grooves.
	roughness := tsatClamp01(tsatMix(0.54, 0.19+0.12*(1.0-p.sheen), tsatSmoothstep(0.02, 0.16, seamDist)) + 0.04*(1.0-warpLuster))
	ao := tsatClamp01(tsatMix(0.32, 1.0, tsatSmoothstep(0.0, 0.18, seamDist)) - 0.08*tensionCrease*4.0)

	return tsatSample{
		albedo:    tsatClampRGB(col),
		height:    height,
		roughness: roughness,
		ao:        ao,
	}
}

// --- Periodic math & deterministic hashing helpers (tsat* prefix) ---

func tsatMod(a, m int) int {
	if m <= 0 {
		return 0
	}
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tsatHash2D(x, y int, seed int64) uint64 {
	h := uint64(x)*0x9E3779B185EBCA87 ^ uint64(y)*0xC2B2AE3D27D4EB4F ^ uint64(seed)*0x165667B19E3779F9
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return h
}

func tsatHashFloat(h uint64) float64 {
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tsatFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tsatPeriodicNoise(u, v float64, freqX, freqY int, seed int64) float64 {
	if freqX < 1 {
		freqX = 1
	}
	if freqY < 1 {
		freqY = 1
	}
	fx := u * float64(freqX)
	fy := v * float64(freqY)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := tsatFade(fx - float64(x0))
	ty := tsatFade(fy - float64(y0))

	ix0 := tsatMod(x0, freqX)
	ix1 := tsatMod(x0+1, freqX)
	iy0 := tsatMod(y0, freqY)
	iy1 := tsatMod(y0+1, freqY)

	v00 := tsatHashFloat(tsatHash2D(ix0, iy0, seed))
	v10 := tsatHashFloat(tsatHash2D(ix1, iy0, seed))
	v01 := tsatHashFloat(tsatHash2D(ix0, iy1, seed))
	v11 := tsatHashFloat(tsatHash2D(ix1, iy1, seed))

	nx0 := tsatMix(v00, v10, tx)
	nx1 := tsatMix(v01, v11, tx)
	return tsatMix(nx0, nx1, ty)
}

func tsatPeriodicFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	var sum, norm float64
	amp := 1.0
	fx := max(1, freqX)
	fy := max(1, freqY)
	for i := range octaves {
		sum += amp * tsatPeriodicNoise(u, v, fx, fy, seed+int64(i)*97)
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

func tsatPeriodicRidgedFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	var sum, norm float64
	amp := 1.0
	fx := max(1, freqX)
	fy := max(1, freqY)
	for i := range octaves {
		n := tsatPeriodicNoise(u, v, fx, fy, seed+int64(i)*131)
		ridge := 1.0 - math.Abs(2.0*n-1.0)
		sum += amp * ridge * ridge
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

func tsatMix(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tsatSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tsatClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tsatClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tsatClampRGB(c [3]float64) [3]float64 {
	return [3]float64{tsatClamp01(c[0]), tsatClamp01(c[1]), tsatClamp01(c[2])}
}

func tsatMixRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		tsatMix(a[0], b[0], t),
		tsatMix(a[1], b[1], t),
		tsatMix(a[2], b[2], t),
	}
}

func tsatScaleRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{c[0] * s, c[1] * s, c[2] * s}
}

func tsatQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tsatClamp01(v) * 255.0))
}

func tsatRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
