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

// TexFeatherPreset names a procedural plumage species and coloration preset.
type TexFeatherPreset string

const (
	TexFeatherHawk    TexFeatherPreset = "hawk"
	TexFeatherPeacock TexFeatherPreset = "peacock"
	TexFeatherSwan    TexFeatherPreset = "swan"
	TexFeatherRaven   TexFeatherPreset = "raven"
	TexFeatherParrot  TexFeatherPreset = "parrot"
)

// TexFeatherMode names the primary output PBR channel rendered by texfeather.
type TexFeatherMode string

const (
	TexFeatherModeAlbedo    TexFeatherMode = "albedo"
	TexFeatherModeNormal    TexFeatherMode = "normal"
	TexFeatherModeRoughness TexFeatherMode = "roughness"
	TexFeatherModeHeight    TexFeatherMode = "height"
	TexFeatherModeAO        TexFeatherMode = "ao"
)

const (
	DefaultTexFeatherWidth  = 512
	DefaultTexFeatherHeight = 512
	MinTexFeatherDim        = 16
	MaxTexFeatherDim        = 4096

	DefaultTexFeatherPreset = TexFeatherHawk
	DefaultTexFeatherMode   = TexFeatherModeAlbedo

	DefaultTexFeatherRows = 6
	DefaultTexFeatherCols = 4
	MinTexFeatherGrid     = 2
	MaxTexFeatherGrid     = 32

	DefaultTexFeatherBarbDensity = 0.65
	MinTexFeatherBarbDensity     = 0.0
	MaxTexFeatherBarbDensity     = 1.0

	DefaultTexFeatherOverlap = 0.55
	MinTexFeatherOverlap     = 0.0
	MaxTexFeatherOverlap     = 1.0

	DefaultTexFeatherIridescence = 0.50
	MinTexFeatherIridescence     = 0.0
	MaxTexFeatherIridescence     = 1.0

	DefaultTexFeatherSeed = int64(1)
)

// ListTexFeatherPresets returns all supported feather plumage presets in canonical order.
func ListTexFeatherPresets() []string {
	return []string{
		string(TexFeatherHawk),
		string(TexFeatherPeacock),
		string(TexFeatherSwan),
		string(TexFeatherRaven),
		string(TexFeatherParrot),
	}
}

// ParseTexFeatherPreset validates and normalizes a feather preset name.
func ParseTexFeatherPreset(raw string) (TexFeatherPreset, error) {
	p := TexFeatherPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexFeatherHawk, TexFeatherPeacock, TexFeatherSwan, TexFeatherRaven, TexFeatherParrot:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex feather preset %q (want %s)", raw, strings.Join(ListTexFeatherPresets(), ", "))
	}
}

// ListTexFeatherModes returns all supported feather output PBR channel modes in canonical order.
func ListTexFeatherModes() []string {
	return []string{
		string(TexFeatherModeAlbedo),
		string(TexFeatherModeNormal),
		string(TexFeatherModeRoughness),
		string(TexFeatherModeHeight),
		string(TexFeatherModeAO),
	}
}

// ParseTexFeatherMode validates and normalizes a feather output channel mode name.
func ParseTexFeatherMode(raw string) (TexFeatherMode, error) {
	m := TexFeatherMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexFeatherModeAlbedo, TexFeatherModeNormal, TexFeatherModeRoughness, TexFeatherModeHeight, TexFeatherModeAO:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex feather mode %q (want %s)", raw, strings.Join(ListTexFeatherModes(), ", "))
	}
}

// TexFeatherOptions configures procedural seamless overlapping feather PBR texture synthesis.
type TexFeatherOptions struct {
	Width        int
	Height       int
	Preset       TexFeatherPreset
	Mode         TexFeatherMode
	Rows         int
	Cols         int
	BarbDensity  float64
	Overlap      float64
	Iridescence  float64
	Seed         int64
	OutNormal    string
	OutRoughness string
	OutHeight    string
	OutAO        string
}

// DefaultTexFeatherOptions returns TexFeatherOptions populated with defaults.
func DefaultTexFeatherOptions() TexFeatherOptions {
	return TexFeatherOptions{
		Width:       DefaultTexFeatherWidth,
		Height:      DefaultTexFeatherHeight,
		Preset:      DefaultTexFeatherPreset,
		Mode:        DefaultTexFeatherMode,
		Rows:        DefaultTexFeatherRows,
		Cols:        DefaultTexFeatherCols,
		BarbDensity: DefaultTexFeatherBarbDensity,
		Overlap:     DefaultTexFeatherOverlap,
		Iridescence: DefaultTexFeatherIridescence,
		Seed:        DefaultTexFeatherSeed,
	}
}

// TexFeatherMaps holds the complete seamless PBR map set produced by GenerateTexFeatherSet.
type TexFeatherMaps struct {
	Primary   *image.NRGBA
	Albedo    *image.NRGBA
	Normal    *image.NRGBA
	Roughness *image.NRGBA
	Height    *image.NRGBA
	AO        *image.NRGBA
}

// MapForMode returns the PBR map corresponding to mode.
func (m TexFeatherMaps) MapForMode(mode TexFeatherMode) *image.NRGBA {
	switch mode {
	case TexFeatherModeNormal:
		return m.Normal
	case TexFeatherModeRoughness:
		return m.Roughness
	case TexFeatherModeHeight:
		return m.Height
	case TexFeatherModeAO:
		return m.AO
	default:
		return m.Albedo
	}
}

// TexFeatherReport summarizes a generated feather plumage texture or PBR map set.
type TexFeatherReport struct {
	Output          string  `json:"output,omitempty"`
	NormalOutput    string  `json:"normalOutput,omitempty"`
	RoughnessOutput string  `json:"roughnessOutput,omitempty"`
	HeightOutput    string  `json:"heightOutput,omitempty"`
	AOOutput        string  `json:"aoOutput,omitempty"`
	Width           int     `json:"width"`
	Height          int     `json:"height"`
	Preset          string  `json:"preset"`
	Mode            string  `json:"mode"`
	Rows            int     `json:"rows"`
	Cols            int     `json:"cols"`
	BarbDensity     float64 `json:"barbDensity"`
	Overlap         float64 `json:"overlap"`
	Iridescence     float64 `json:"iridescence"`
	Seed            int64   `json:"seed"`
	FeatherCoverage float64 `json:"featherCoverage"`
	MeanHeight      float64 `json:"meanHeight"`
	MeanRoughness   float64 `json:"meanRoughness"`
	MeanAO          float64 `json:"meanAO"`
	MeanLuminance   float64 `json:"meanLuminance"`
	ContrastStdDev  float64 `json:"contrastStdDev"`
}

type tfthParams struct {
	width       int
	height      int
	preset      TexFeatherPreset
	mode        TexFeatherMode
	rows        int
	cols        int
	barbDensity float64
	overlap     float64
	iridescence float64
	seed        int64
}

type tfthSample struct {
	albedo    [3]float64
	height    float64
	roughness float64
	ao        float64
	coverage  float64
}

type tfthFeatherHit struct {
	valid     bool
	layerZ    float64
	alpha     float64
	albedo    [3]float64
	height    float64
	roughness float64
	ao        float64
}

// GenerateTexFeather synthesizes a single seamless feather plumage texture for opts.Mode.
func GenerateTexFeather(opts TexFeatherOptions) (*image.NRGBA, TexFeatherReport, error) {
	maps, report, err := GenerateTexFeatherSet(opts)
	if err != nil {
		return nil, TexFeatherReport{}, err
	}
	return maps.Primary, report, nil
}

// GenerateTexFeatherSet synthesizes the full seamless PBR map set (albedo, tangent-space normal,
// roughness, height, and AO) in a deterministic CPU pass.
func GenerateTexFeatherSet(opts TexFeatherOptions) (TexFeatherMaps, TexFeatherReport, error) {
	p, err := tfthResolveParams(opts)
	if err != nil {
		return TexFeatherMaps{}, TexFeatherReport{}, err
	}

	nPix := p.width * p.height
	albedoBuf := make([][3]float64, nPix)
	heightBuf := make([]float64, nPix)
	roughBuf := make([]float64, nPix)
	aoBuf := make([]float64, nPix)

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	var covSum, heightSum, roughSum float64
	for y := 0; y < p.height; y++ {
		v := (float64(y) + 0.5) * invH
		rowIdx := y * p.width
		for x := 0; x < p.width; x++ {
			u := (float64(x) + 0.5) * invW
			s := tfthEvalPixel(p, u, v)
			idx := rowIdx + x
			albedoBuf[idx] = s.albedo
			heightBuf[idx] = s.height
			roughBuf[idx] = s.roughness
			aoBuf[idx] = s.ao
			covSum += s.coverage
			heightSum += s.height
			roughSum += s.roughness
		}
	}

	rect := image.Rect(0, 0, p.width, p.height)
	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)

	// Scale Sobel normal strength smoothly so detail reads clearly across 64..4096 resolutions.
	normalStrength := 3.6 + 1.8*p.barbDensity
	var aoSum, lumaSum, lumaSqSum float64

	for y := 0; y < p.height; y++ {
		ym1 := (y - 1 + p.height) % p.height
		yp1 := (y + 1) % p.height
		ym2 := (y - 2 + p.height) % p.height
		yp2 := (y + 2) % p.height
		rowOff := y * albedoImg.Stride

		for x := 0; x < p.width; x++ {
			xm1 := (x - 1 + p.width) % p.width
			xp1 := (x + 1) % p.width
			xm2 := (x - 2 + p.width) % p.width
			xp2 := (x + 2) % p.width

			idx := y*p.width + x
			hC := heightBuf[idx]

			// 3x3 periodic Sobel gradient on the seamless height field.
			hTL := heightBuf[ym1*p.width+xm1]
			hT := heightBuf[ym1*p.width+x]
			hTR := heightBuf[ym1*p.width+xp1]
			hL := heightBuf[y*p.width+xm1]
			hR := heightBuf[y*p.width+xp1]
			hBL := heightBuf[yp1*p.width+xm1]
			hB := heightBuf[yp1*p.width+x]
			hBR := heightBuf[yp1*p.width+xp1]

			dhdx := ((hTR + 2.0*hR + hBR) - (hTL + 2.0*hL + hBL)) * 0.125
			dhdy := ((hBL + 2.0*hB + hBR) - (hTL + 2.0*hT + hTR)) * 0.125

			// OpenGL tangent-space convention: +X right, +Y up, +Z out of surface.
			nx := -dhdx * normalStrength
			ny := dhdy * normalStrength
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			// Combine analytical feather-overlap AO with local height-cavity AO.
			avgNear := (hTL + hT + hTR + hL + hR + hBL + hB + hBR) * 0.125
			avgFar := (heightBuf[ym2*p.width+x] + heightBuf[yp2*p.width+x] +
				heightBuf[y*p.width+xm2] + heightBuf[y*p.width+xp2]) * 0.25
			cavity := math.Max(0.0, avgNear-hC)*1.15 + math.Max(0.0, avgFar-hC)*0.85
			finalAO := tfthClamp01(aoBuf[idx] * (1.0 - tfthClamp01(cavity*1.25)*0.48))
			aoSum += finalAO

			// Subtle cavity darkening into albedo without crushing sunlit feather hues.
			alb := albedoBuf[idx]
			albAO := 0.72 + 0.28*finalAO
			r8 := tfthQuantizeU8(alb[0] * albAO)
			g8 := tfthQuantizeU8(alb[1] * albAO)
			b8 := tfthQuantizeU8(alb[2] * albAO)

			o := rowOff + x*4
			albedoImg.Pix[o+0] = r8
			albedoImg.Pix[o+1] = g8
			albedoImg.Pix[o+2] = b8
			albedoImg.Pix[o+3] = 255

			normalImg.Pix[o+0] = tfthQuantizeU8(nx*0.5 + 0.5)
			normalImg.Pix[o+1] = tfthQuantizeU8(ny*0.5 + 0.5)
			normalImg.Pix[o+2] = tfthQuantizeU8(nz*0.5 + 0.5)
			normalImg.Pix[o+3] = 255

			rv := tfthQuantizeU8(roughBuf[idx])
			roughImg.Pix[o+0] = rv
			roughImg.Pix[o+1] = rv
			roughImg.Pix[o+2] = rv
			roughImg.Pix[o+3] = 255

			hv := tfthQuantizeU8(hC)
			heightImg.Pix[o+0] = hv
			heightImg.Pix[o+1] = hv
			heightImg.Pix[o+2] = hv
			heightImg.Pix[o+3] = 255

			av := tfthQuantizeU8(finalAO)
			aoImg.Pix[o+0] = av
			aoImg.Pix[o+1] = av
			aoImg.Pix[o+2] = av
			aoImg.Pix[o+3] = 255
		}
	}

	maps := TexFeatherMaps{
		Albedo:    albedoImg,
		Normal:    normalImg,
		Roughness: roughImg,
		Height:    heightImg,
		AO:        aoImg,
	}
	maps.Primary = maps.MapForMode(p.mode)

	for i := 0; i < len(maps.Primary.Pix); i += 4 {
		luma := (0.2126*float64(maps.Primary.Pix[i+0]) +
			0.7152*float64(maps.Primary.Pix[i+1]) +
			0.0722*float64(maps.Primary.Pix[i+2])) / 255.0
		lumaSum += luma
		lumaSqSum += luma * luma
	}

	n := float64(nPix)
	meanLuma := lumaSum / n
	variance := math.Max(0, lumaSqSum/n-meanLuma*meanLuma)

	report := TexFeatherReport{
		Width:           p.width,
		Height:          p.height,
		Preset:          string(p.preset),
		Mode:            string(p.mode),
		Rows:            p.rows,
		Cols:            p.cols,
		BarbDensity:     tfthRound6(p.barbDensity),
		Overlap:         tfthRound6(p.overlap),
		Iridescence:     tfthRound6(p.iridescence),
		Seed:            p.seed,
		FeatherCoverage: tfthRound6(covSum / n),
		MeanHeight:      tfthRound6(heightSum / n),
		MeanRoughness:   tfthRound6(roughSum / n),
		MeanAO:          tfthRound6(aoSum / n),
		MeanLuminance:   tfthRound6(meanLuma),
		ContrastStdDev:  tfthRound6(math.Sqrt(variance)),
	}
	return maps, report, nil
}

// GenerateTexFeatherFile synthesizes the feather plumage texture (and any optional companion PBR maps
// configured via opts.OutNormal, opts.OutRoughness, opts.OutHeight, opts.OutAO) and writes them as PNGs.
func GenerateTexFeatherFile(outPath string, opts TexFeatherOptions) (TexFeatherReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexFeatherReport{}, fmt.Errorf("media: output path is required")
	}

	maps, report, err := GenerateTexFeatherSet(opts)
	if err != nil {
		return TexFeatherReport{}, err
	}

	if err := tfthWritePNGPath(outPath, maps.Primary); err != nil {
		return TexFeatherReport{}, err
	}
	report.Output = outPath

	if strings.TrimSpace(opts.OutNormal) != "" {
		if err := tfthWritePNGPath(opts.OutNormal, maps.Normal); err != nil {
			return TexFeatherReport{}, err
		}
		report.NormalOutput = opts.OutNormal
	}
	if strings.TrimSpace(opts.OutRoughness) != "" {
		if err := tfthWritePNGPath(opts.OutRoughness, maps.Roughness); err != nil {
			return TexFeatherReport{}, err
		}
		report.RoughnessOutput = opts.OutRoughness
	}
	if strings.TrimSpace(opts.OutHeight) != "" {
		if err := tfthWritePNGPath(opts.OutHeight, maps.Height); err != nil {
			return TexFeatherReport{}, err
		}
		report.HeightOutput = opts.OutHeight
	}
	if strings.TrimSpace(opts.OutAO) != "" {
		if err := tfthWritePNGPath(opts.OutAO, maps.AO); err != nil {
			return TexFeatherReport{}, err
		}
		report.AOOutput = opts.OutAO
	}
	return report, nil
}

func tfthWritePNGPath(path string, img image.Image) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(path, img)
}

func tfthResolveParams(opts TexFeatherOptions) (tfthParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexFeatherWidth
	}
	if w < MinTexFeatherDim || w > MaxTexFeatherDim {
		return tfthParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexFeatherDim, MaxTexFeatherDim, w)
	}
	h := opts.Height
	if h == 0 {
		h = DefaultTexFeatherHeight
	}
	if h < MinTexFeatherDim || h > MaxTexFeatherDim {
		return tfthParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexFeatherDim, MaxTexFeatherDim, h)
	}

	preset := opts.Preset
	if preset == "" {
		preset = DefaultTexFeatherPreset
	}
	preset, err := ParseTexFeatherPreset(string(preset))
	if err != nil {
		return tfthParams{}, err
	}

	mode := opts.Mode
	if mode == "" {
		mode = DefaultTexFeatherMode
	}
	mode, err = ParseTexFeatherMode(string(mode))
	if err != nil {
		return tfthParams{}, err
	}

	rows := opts.Rows
	if rows == 0 {
		rows = DefaultTexFeatherRows
	}
	if rows < MinTexFeatherGrid || rows > MaxTexFeatherGrid {
		return tfthParams{}, fmt.Errorf("media: rows must be between %d and %d, got %d", MinTexFeatherGrid, MaxTexFeatherGrid, rows)
	}
	cols := opts.Cols
	if cols == 0 {
		cols = DefaultTexFeatherCols
	}
	if cols < MinTexFeatherGrid || cols > MaxTexFeatherGrid {
		return tfthParams{}, fmt.Errorf("media: cols must be between %d and %d, got %d", MinTexFeatherGrid, MaxTexFeatherGrid, cols)
	}

	if math.IsNaN(opts.BarbDensity) || math.IsInf(opts.BarbDensity, 0) ||
		opts.BarbDensity < MinTexFeatherBarbDensity || opts.BarbDensity > MaxTexFeatherBarbDensity {
		return tfthParams{}, fmt.Errorf("media: barbDensity must be between %g and %g, got %v", MinTexFeatherBarbDensity, MaxTexFeatherBarbDensity, opts.BarbDensity)
	}
	if math.IsNaN(opts.Overlap) || math.IsInf(opts.Overlap, 0) ||
		opts.Overlap < MinTexFeatherOverlap || opts.Overlap > MaxTexFeatherOverlap {
		return tfthParams{}, fmt.Errorf("media: overlap must be between %g and %g, got %v", MinTexFeatherOverlap, MaxTexFeatherOverlap, opts.Overlap)
	}
	if math.IsNaN(opts.Iridescence) || math.IsInf(opts.Iridescence, 0) ||
		opts.Iridescence < MinTexFeatherIridescence || opts.Iridescence > MaxTexFeatherIridescence {
		return tfthParams{}, fmt.Errorf("media: iridescence must be between %g and %g, got %v", MinTexFeatherIridescence, MaxTexFeatherIridescence, opts.Iridescence)
	}

	return tfthParams{
		width:       w,
		height:      h,
		preset:      preset,
		mode:        mode,
		rows:        rows,
		cols:        cols,
		barbDensity: opts.BarbDensity,
		overlap:     opts.Overlap,
		iridescence: opts.Iridescence,
		seed:        opts.Seed,
	}, nil
}

// tfthEvalPixel evaluates the overlapping imbricated feather stack at periodic UV (u, v) in [0, 1).
// Layer ordering uses local base-to-tip displacement dv so overlapping rows wrap seamlessly across v = 0/1.
func tfthEvalPixel(p tfthParams, u, v float64) tfthSample {
	uGrid := u * float64(p.cols)
	vGrid := v * float64(p.rows)

	baseCol := int(math.Floor(uGrid))
	baseRow := int(math.Floor(vGrid))

	// Soft downy under-plumage fallback visible in small gaps between feathers.
	under := tfthUnderDown(p, u, v)

	var top, second tfthFeatherHit
	top.layerZ = -1e9
	second.layerZ = -1e9

	// Neighbor search covers full feather length even at maximum overlap.
	for dr := -2; dr <= 2; dr++ {
		r := baseRow + dr
		wr := tfthMod(r, p.rows)
		// Stagger alternating rows; for odd row counts, distribute stagger smoothly via periodic hash.
		rowShift := 0.5 * float64(wr%2)
		if p.rows%2 == 1 {
			rowShift = math.Mod(float64(wr)*0.38196601125, 1.0)
		}

		for dc := -2; dc <= 2; dc++ {
			c := baseCol + dc
			wc := tfthMod(c, p.cols)

			hit := tfthEvalFeather(p, uGrid, vGrid, r, c, wr, wc, rowShift)
			if !hit.valid {
				continue
			}

			if hit.layerZ > top.layerZ {
				second = top
				top = hit
			} else if hit.layerZ > second.layerZ {
				second = hit
			}
		}
	}

	if !top.valid {
		return under
	}

	// Determine underlying layer for soft anti-aliased feather edge blending and cast shadow.
	bgAlbedo := under.albedo
	bgHeight := under.height
	bgRough := under.roughness
	bgAO := under.ao
	bgCov := 0.0
	if second.valid {
		bgAlbedo = second.albedo
		bgHeight = second.height * 0.86
		bgRough = second.roughness
		// Cast soft occlusion shadow onto the feather tucked underneath.
		shadow := 0.62 + 0.38*(1.0-top.alpha)
		bgAO = second.ao * shadow
		bgAlbedo = tfthScaleScalarRGB(bgAlbedo, 0.78+0.22*(1.0-top.alpha))
		bgCov = second.alpha
	}

	a := top.alpha
	// Lift topmost feather slightly above the tucked feather beneath it for crisp imbrication relief.
	topH := tfthClamp01(0.24 + 0.74*top.height)
	outH := tfthMix(bgHeight, topH, a)
	outAlb := tfthMixRGB(bgAlbedo, top.albedo, a)
	outRough := tfthMix(bgRough, top.roughness, a)
	outAO := tfthMix(bgAO, top.ao, a)
	outCov := tfthClamp01(tfthMix(bgCov, 1.0, a))

	return tfthSample{
		albedo:    tfthClampRGB(outAlb),
		height:    tfthClamp01(outH),
		roughness: tfthClamp01(outRough),
		ao:        tfthClamp01(outAO),
		coverage:  outCov,
	}
}

func tfthEvalFeather(p tfthParams, uGrid, vGrid float64, r, c, wr, wc int, rowShift float64) tfthFeatherHit {
	h0 := tfthHash2D(wc, wr, p.seed+17)
	h1 := tfthHash2D(wc, wr, p.seed+53)
	h2 := tfthHash2D(wc, wr, p.seed+97)
	h3 := tfthHash2D(wc, wr, p.seed+149)
	h4 := tfthHash2D(wc, wr, p.seed+211)
	h5 := tfthHash2D(wc, wr, p.seed+281)

	jitterU := (tfthHashFloat(h0) - 0.5) * 0.20
	jitterV := (tfthHashFloat(h1) - 0.5) * 0.16
	cx := float64(c) + 0.5 + rowShift + jitterU
	cy := float64(r) + 0.5 + jitterV

	// Feather dimensions scale with overlap so higher overlap produces denser layered plumage.
	lenScale := 1.08 + 0.96*p.overlap
	widScale := 0.94 + 0.34*p.overlap
	switch p.preset {
	case TexFeatherPeacock:
		lenScale *= 1.06
		widScale *= 1.06
	case TexFeatherRaven:
		lenScale *= 1.08
		widScale *= 0.90
	case TexFeatherSwan:
		lenScale *= 0.98
		widScale *= 1.08
	case TexFeatherParrot:
		lenScale *= 1.02
		widScale *= 1.00
	}

	du := uGrid - cx
	dv := vGrid - cy

	// Quick bounding box rejection before expensive silhouette and barb math.
	halfLen := lenScale * 0.52
	halfWid := widScale * 0.56
	if math.Abs(dv) > halfLen*1.08 || math.Abs(du) > halfWid*1.15 {
		return tfthFeatherHit{}
	}

	// Normalized local coordinates: lv in [-1 (base/quill), +1 (tip)], lu in [-1, +1] across width.
	lv := dv / halfLen
	lu := du / halfWid

	// Subtle per-feather organic lean and curvature.
	tilt := (tfthHashFloat(h2) - 0.5) * 0.16
	curve := (tfthHashFloat(h3) - 0.5) * 0.12
	lu -= tilt*lv + curve*lv*lv

	if lv < -1.0 || lv > 1.02 {
		return tfthFeatherHit{}
	}

	// Silhouette half-width profile along the feather length.
	hw := tfthSilhouetteWidth(p.preset, lv)
	if hw <= 0.002 {
		return tfthFeatherHit{}
	}

	absU := math.Abs(lu)
	side := 1.0
	if lu < 0 {
		side = -1.0
	}

	// Natural barb-split notches along the outer vane margin.
	barbFreq := 18.0 + 54.0*p.barbDensity
	// Barbs sweep outward and downward from the central rachis.
	barbSweep := 0.58 + 0.24*absU
	barbPhase := (lv - barbSweep*absU) * barbFreq
	barbSeedOff := tfthHashFloat(h4) * 19.0

	notchWave := tfthValueNoise1D(barbPhase*0.22+barbSeedOff+side*7.3, p.seed+313)
	notchMask := tfthSmoothstep(0.55, 0.98, absU/math.Max(hw, 0.05))
	notchDepth := (0.04 + 0.11*p.barbDensity) * tfthSmoothstep(0.68, 0.96, notchWave)
	if p.preset == TexFeatherPeacock {
		// Peacock plumes have airy fringed outer barbs around the eye-spot.
		notchDepth *= 1.35
	} else if p.preset == TexFeatherSwan {
		// Swan plumage has softer, fuller vane margins.
		notchDepth *= 0.65
	}
	effHW := math.Max(0.01, hw-notchDepth*notchMask)

	edgeDist := effHW - absU
	edgeFeather := 0.045
	if edgeDist < -edgeFeather {
		return tfthFeatherHit{}
	}
	alpha := tfthSmoothstep(-edgeFeather, edgeFeather, edgeDist)
	if alpha <= 0.001 {
		return tfthFeatherHit{}
	}

	// Normalized radial coordinate across vane [0 at rachis, 1 at outer margin].
	uNorm := tfthClamp01(absU / effHW)
	// Base-to-tip normalized coordinate [0 at quill base, 1 at tip].
	vNorm := tfthClamp01((lv + 1.0) * 0.5)

	// Central rachis (quill shaft): thickest near base, tapering smoothly toward tip.
	rachisHalfW := (0.052*(1.0-0.78*vNorm) + 0.009) / math.Max(effHW, 0.25)
	rachisMask := 1.0 - tfthSmoothstep(rachisHalfW*0.55, rachisHalfW*1.35, uNorm)
	rachisProfile := math.Sqrt(math.Max(0.0, 1.0-tfthClamp01(absU/math.Max(rachisHalfW*effHW, 0.004))*tfthClamp01(absU/math.Max(rachisHalfW*effHW, 0.004))))

	// Fine angled barb striations + secondary barbule micro-texture.
	barbWave := 0.5 + 0.5*math.Sin(2.0*math.Pi*(barbPhase+0.15*math.Sin(2.0*math.Pi*uNorm+barbSeedOff)))
	barbFine := 0.5 + 0.5*math.Sin(2.0*math.Pi*(barbPhase*2.0+barbSeedOff*1.7))
	barbVar := tfthValueNoise1D(math.Floor(barbPhase)+barbSeedOff+side*13.0, p.seed+401)
	// Suppress barb ridges right on the smooth rachis shaft.
	barbRelief := (0.62*barbWave + 0.26*barbFine + 0.12*barbVar) * (1.0 - rachisMask*0.92)
	barbStrength := 0.35 + 0.65*p.barbDensity

	// 3D convex feather arch (transverse dome + longitudinal arch + raised rachis + barb ridges).
	transDome := math.Sqrt(math.Max(0.0, 1.0-uNorm*uNorm*0.88))
	longArch := 0.55 + 0.45*math.Sin(math.Pi*tfthClamp01(vNorm*0.92+0.04))
	baseHeight := 0.18 + 0.50*transDome*longArch + 0.16*vNorm
	baseHeight += 0.14 * rachisProfile * rachisMask * (1.0 - 0.35*vNorm)
	baseHeight += 0.12 * barbStrength * (barbRelief - 0.5) * (0.45 + 0.55*transDome)
	// Slight chamfer right at the feather rim.
	baseHeight *= 0.84 + 0.16*tfthSmoothstep(0.0, 0.18, edgeDist)
	height := tfthClamp01(baseHeight)

	// Analytical AO: brighter on exposed tip and crown, darker near tucked base and between barbs.
	baseTuckAO := 0.52 + 0.48*tfthSmoothstep(0.0, 0.42, vNorm)
	barbGrooveAO := 1.0 - 0.16*barbStrength*(1.0-barbRelief)*(1.0-rachisMask)
	edgeAO := 0.88 + 0.12*transDome
	ao := tfthClamp01(baseTuckAO * barbGrooveAO * edgeAO)

	// Per-feather variation seeds.
	fTone := tfthHashFloat(h4)
	fHue := tfthHashFloat(h5)

	albedo, roughness := tfthShadePreset(p, uNorm, vNorm, lu, lv, side, rachisMask, barbRelief, barbVar, fTone, fHue, wr, wc)

	// Seamless z-order: tip (larger dv) lies above base (smaller dv) of the next row.
	// Small per-feather jitter resolves horizontal overlap cleanly without periodic seam artifacts.
	zJitter := (tfthHashFloat(tfthHash2D(wc, wr, p.seed+521)) - 0.5) * 0.08
	layerZ := dv + zJitter

	return tfthFeatherHit{
		valid:     true,
		layerZ:    layerZ,
		alpha:     alpha,
		albedo:    tfthClampRGB(albedo),
		height:    height,
		roughness: tfthClamp01(roughness),
		ao:        ao,
	}
}

// tfthSilhouetteWidth returns the normalized feather half-width in [0, 1] for lv in [-1, 1].
func tfthSilhouetteWidth(preset TexFeatherPreset, lv float64) float64 {
	t := tfthClamp01((lv + 1.0) * 0.5) // 0 at base, 1 at tip
	switch preset {
	case TexFeatherPeacock:
		// Narrower stalk expanding into a broad spatulate paddle around the ocellus eye-spot.
		body := math.Pow(math.Sin(math.Pi*math.Pow(t, 0.78)), 0.62)
		paddle := 0.18 * math.Exp(-math.Pow((t-0.70)/0.22, 2.0))
		return tfthClamp01((body*0.86 + paddle) * tfthSmoothstep(0.0, 0.12, t) * tfthSmoothstep(1.0, 0.90, t))
	case TexFeatherSwan:
		// Full, rounded, plush contour feather.
		body := math.Pow(math.Sin(math.Pi*math.Pow(t, 0.88)), 0.52)
		return tfthClamp01(body * 0.98)
	case TexFeatherRaven:
		// Sleek, slightly pointed lanceolate corvid feather.
		body := math.Pow(math.Sin(math.Pi*math.Pow(t, 0.95)), 0.78)
		return tfthClamp01(body * 0.90)
	case TexFeatherParrot:
		// Bold oval macaw contour feather with rounded tip.
		body := math.Pow(math.Sin(math.Pi*math.Pow(t, 0.86)), 0.58)
		return tfthClamp01(body * 0.95)
	default: // TexFeatherHawk
		// Classic raptor contour feather: broad mid-vane tapering gently to a rounded tip.
		body := math.Pow(math.Sin(math.Pi*math.Pow(t, 0.90)), 0.64)
		return tfthClamp01(body * 0.94)
	}
}

func tfthShadePreset(
	p tfthParams,
	uNorm, vNorm, lu, lv, side, rachisMask, barbRelief, barbVar, fTone, fHue float64,
	wr, wc int,
) ([3]float64, float64) {
	// Anisotropic barb sheen angle proxy for iridescent color shifting.
	aniso := tfthClamp01(0.5 + 0.5*math.Sin(math.Pi*(uNorm*1.25+vNorm*0.85+0.15*side)))

	switch p.preset {
	case TexFeatherPeacock:
		return tfthShadePeacock(p, uNorm, vNorm, lu, lv, rachisMask, barbRelief, barbVar, fTone, aniso)
	case TexFeatherSwan:
		return tfthShadeSwan(p, uNorm, vNorm, rachisMask, barbRelief, barbVar, fTone, aniso)
	case TexFeatherRaven:
		return tfthShadeRaven(p, uNorm, vNorm, rachisMask, barbRelief, barbVar, fTone, aniso)
	case TexFeatherParrot:
		return tfthShadeParrot(p, uNorm, vNorm, rachisMask, barbRelief, barbVar, fTone, fHue, aniso, wr, wc)
	default:
		return tfthShadeHawk(p, uNorm, vNorm, rachisMask, barbRelief, barbVar, fTone, aniso)
	}
}

// tfthShadeHawk produces warm brown-and-cream barred raptor feathers with pale rachis shaft.
func tfthShadeHawk(p tfthParams, uNorm, vNorm, rachisMask, barbRelief, barbVar, fTone, aniso float64) ([3]float64, float64) {
	darkUmber := [3]float64{0.21, 0.13, 0.08}
	chestnut := [3]float64{0.44, 0.27, 0.15}
	tawny := [3]float64{0.58, 0.39, 0.22}
	creamBar := [3]float64{0.84, 0.75, 0.60}
	rachisCol := [3]float64{0.76, 0.67, 0.54}

	// Base warm raptor brown with per-feather tonal variation.
	base := tfthMixRGB(chestnut, tawny, 0.30+0.45*fTone)
	base = tfthMixRGB(darkUmber, base, 0.38+0.62*tfthSmoothstep(0.05, 0.55, vNorm))

	// Characteristic horizontal cream-and-umber barring across the vane.
	barWave := 0.5 + 0.5*math.Sin(2.0*math.Pi*(vNorm*3.5+0.25*uNorm+fTone*0.4))
	barMask := tfthSmoothstep(0.56, 0.84, barWave) * tfthSmoothstep(0.18, 0.45, vNorm) * (1.0 - tfthSmoothstep(0.84, 0.96, vNorm))
	col := tfthMixRGB(base, creamBar, barMask*0.62)

	// Darker sepia terminal band near the feather tip and subtle pale buff rim.
	tipBand := tfthSmoothstep(0.74, 0.90, vNorm) * (1.0 - tfthSmoothstep(0.92, 1.0, vNorm))
	col = tfthMixRGB(col, darkUmber, tipBand*0.58)
	rimBuff := tfthSmoothstep(0.90, 0.99, vNorm)
	col = tfthMixRGB(col, creamBar, rimBuff*0.34)

	// Angled barb micro-shading and subtle warm bronze sheen when iridescence > 0.
	col = tfthScaleScalarRGB(col, 0.86+0.24*barbRelief+0.06*(barbVar-0.5))
	if p.iridescence > 0 {
		bronzeSheen := [3]float64{0.72, 0.52, 0.28}
		sheenAmt := p.iridescence * 0.14 * math.Pow(aniso, 2.0) * barbRelief
		col = tfthMixRGB(col, bronzeSheen, sheenAmt)
	}

	// Distinct pale central rachis shaft.
	col = tfthMixRGB(col, rachisCol, rachisMask*0.86)

	rough := 0.62 + 0.14*(1.0-barbRelief) - 0.10*p.iridescence*aniso - 0.14*rachisMask
	return col, tfthClamp01(rough)
}

// tfthShadePeacock produces iridescent emerald/teal/sapphire feathers with concentric bronze-and-cobalt ocellus eye-spots.
func tfthShadePeacock(p tfthParams, uNorm, vNorm, lu, lv, rachisMask, barbRelief, barbVar, fTone, aniso float64) ([3]float64, float64) {
	emerald := [3]float64{0.08, 0.52, 0.34}
	teal := [3]float64{0.05, 0.46, 0.56}
	sapphire := [3]float64{0.09, 0.24, 0.68}
	goldGreen := [3]float64{0.46, 0.64, 0.18}
	bronze := [3]float64{0.74, 0.46, 0.15}
	turquoise := [3]float64{0.10, 0.76, 0.74}
	cobaltPupil := [3]float64{0.07, 0.11, 0.36}
	rachisCol := [3]float64{0.20, 0.34, 0.24}

	// Iridescent emerald-teal-gold base vane.
	iriShift := tfthClamp01(aniso*0.65 + 0.35*fTone)
	col := tfthMixRGB(emerald, teal, iriShift)
	col = tfthMixRGB(col, goldGreen, tfthSmoothstep(0.55, 0.98, uNorm)*0.55)
	if p.iridescence > 0 {
		col = tfthMixRGB(col, sapphire, p.iridescence*0.32*math.Pow(aniso, 1.8)*(1.0-uNorm*0.5))
	}

	// Concentric ocellus eye-spot centered on the broad upper-tip paddle.
	ocU := lu / 0.52
	ocV := (lv - 0.34) / 0.44
	// Subtle heart/kidney indentation at the bottom of the inner pupil.
	pupilIndent := 0.14 * math.Exp(-ocU*ocU*10.0) * tfthSmoothstep(0.15, -0.35, ocV)
	rEye := math.Sqrt(ocU*ocU + (ocV-pupilIndent)*(ocV-pupilIndent))

	ocellusMask := 0.0
	if rEye < 1.05 {
		ocellusMask = 1.0 - tfthSmoothstep(0.86, 1.05, rEye)
		var eyeCol [3]float64
		switch {
		case rEye < 0.34:
			// Deep indigo-cobalt pupil core.
			t := tfthSmoothstep(0.10, 0.34, rEye)
			eyeCol = tfthMixRGB(cobaltPupil, sapphire, t*0.55)
		case rEye < 0.56:
			// Luminous turquoise inner ring.
			t := tfthSmoothstep(0.34, 0.44, rEye)
			eyeCol = tfthMixRGB(sapphire, turquoise, t)
		case rEye < 0.80:
			// Burnished copper-bronze middle ring.
			t := tfthSmoothstep(0.54, 0.66, rEye)
			eyeCol = tfthMixRGB(turquoise, bronze, t)
		default:
			// Iridescent gold-emerald outer halo.
			t := tfthSmoothstep(0.76, 0.92, rEye)
			eyeCol = tfthMixRGB(bronze, goldGreen, t)
		}
		col = tfthMixRGB(col, eyeCol, ocellusMask)
	}

	// Strong iridescent barb shimmer.
	col = tfthScaleScalarRGB(col, 0.84+0.28*barbRelief+0.07*(barbVar-0.5))
	if p.iridescence > 0 {
		shimmer := tfthMixRGB(turquoise, goldGreen, aniso)
		col = tfthMixRGB(col, shimmer, p.iridescence*0.26*math.Pow(barbRelief, 1.5))
	}

	// Rachis is subtly visible below the ocellus and subdued inside the eye-spot.
	col = tfthMixRGB(col, rachisCol, rachisMask*(0.70-0.45*ocellusMask))

	// Low-roughness metallic/iridescent satin sheen, especially glossy in the ocellus.
	rough := 0.44 - 0.16*p.iridescence - 0.10*ocellusMask + 0.12*(1.0-barbRelief) - 0.06*rachisMask
	return col, tfthClamp01(math.Max(0.18, rough))
}

// tfthShadeSwan produces pristine creamy-white soft down and flight feathers with delicate micro-relief.
func tfthShadeSwan(p tfthParams, uNorm, vNorm, rachisMask, barbRelief, barbVar, fTone, aniso float64) ([3]float64, float64) {
	pureWhite := [3]float64{0.97, 0.96, 0.94}
	warmIvory := [3]float64{0.91, 0.88, 0.83}
	coolPearl := [3]float64{0.86, 0.89, 0.93}
	rachisCol := [3]float64{0.99, 0.98, 0.95}

	// Soft warm ivory near the tucked base transitioning to pristine snowy white at the tip.
	col := tfthMixRGB(warmIvory, pureWhite, 0.25+0.75*tfthSmoothstep(0.05, 0.62, vNorm))
	col = tfthScaleScalarRGB(col, 0.96+0.04*fTone)

	// Delicate barb micro-contrast so white plumage keeps crisp readable texture.
	col = tfthScaleScalarRGB(col, 0.92+0.11*barbRelief+0.03*(barbVar-0.5))

	// Subtle pearlescent/angelic opal tint driven by iridescence.
	if p.iridescence > 0 {
		opal := tfthMixRGB(coolPearl, [3]float64{0.98, 0.94, 0.96}, aniso)
		col = tfthMixRGB(col, opal, p.iridescence*0.20*aniso)
	}

	col = tfthMixRGB(col, rachisCol, rachisMask*0.75)

	rough := 0.62 + 0.12*(1.0-barbRelief) - 0.08*p.iridescence*aniso - 0.12*rachisMask
	return col, tfthClamp01(rough)
}

// tfthShadeRaven produces sleek glossy jet-black plumage with violet/blue iridescent highlights and crisp rachis ridges.
func tfthShadeRaven(p tfthParams, uNorm, vNorm, rachisMask, barbRelief, barbVar, fTone, aniso float64) ([3]float64, float64) {
	jetBlack := [3]float64{0.05, 0.055, 0.07}
	charcoal := [3]float64{0.11, 0.12, 0.15}
	violetSheen := [3]float64{0.26, 0.16, 0.46}
	cobaltSheen := [3]float64{0.10, 0.26, 0.48}
	rachisCol := [3]float64{0.18, 0.19, 0.24}

	col := tfthMixRGB(jetBlack, charcoal, 0.25+0.45*vNorm+0.20*fTone)
	col = tfthScaleScalarRGB(col, 0.80+0.32*barbRelief+0.06*(barbVar-0.5))

	// Corvid violet-to-indigo iridescent sheen along aligned barb crowns.
	sheenColor := tfthMixRGB(violetSheen, cobaltSheen, tfthClamp01(uNorm*0.7+fTone*0.3))
	sheenBand := math.Pow(aniso, 2.2) * (0.45 + 0.55*barbRelief) * tfthSmoothstep(0.15, 0.70, vNorm)
	col = tfthMixRGB(col, sheenColor, (0.12+0.42*p.iridescence)*sheenBand)

	// Crisp glossy central rachis ridge.
	col = tfthMixRGB(col, rachisCol, rachisMask*0.80)

	// Sleek low-to-medium glossy roughness.
	rough := 0.36 - 0.10*p.iridescence*sheenBand + 0.12*(1.0-barbRelief) - 0.10*rachisMask
	return col, tfthClamp01(math.Max(0.20, rough))
}

// tfthShadeParrot produces vibrant tropical scarlet, cobalt, and gold layered macaw plumage.
func tfthShadeParrot(p tfthParams, uNorm, vNorm, rachisMask, barbRelief, barbVar, fTone, fHue, aniso float64, wr, wc int) ([3]float64, float64) {
	scarlet := [3]float64{0.84, 0.13, 0.10}
	crimson := [3]float64{0.62, 0.07, 0.09}
	gold := [3]float64{0.96, 0.74, 0.10}
	cobalt := [3]float64{0.09, 0.34, 0.82}
	cyanTip := [3]float64{0.10, 0.62, 0.86}
	rachisCol := [3]float64{0.92, 0.78, 0.56}

	// Arrange bold macaw plumage zones periodically by row while keeping smooth per-feather diversity.
	bandPhase := float64(wr) / float64(p.rows)
	var col [3]float64
	switch {
	case bandPhase < 0.42:
		// Rich scarlet-crimson upper mantle with warm golden edge glow.
		col = tfthMixRGB(crimson, scarlet, 0.35+0.65*vNorm)
		col = tfthMixRGB(col, gold, tfthSmoothstep(0.72, 0.98, vNorm)*0.32*(0.4+0.6*fHue))
	case bandPhase < 0.70:
		// Vibrant golden-yellow covert band transitioning from scarlet base to cobalt-green tips.
		col = tfthMixRGB(scarlet, gold, tfthSmoothstep(0.12, 0.48, vNorm))
		col = tfthMixRGB(col, cobalt, tfthSmoothstep(0.72, 0.96, vNorm)*0.55)
	default:
		// Electric cobalt-blue flight/tail plumage with turquoise sheen and gold shaft accents.
		col = tfthMixRGB(cobalt, cyanTip, 0.20+0.45*vNorm+0.25*fTone)
		col = tfthMixRGB(col, gold, (1.0-tfthSmoothstep(0.10, 0.38, vNorm))*0.30)
	}

	// Per-feather richness and barb micro-shading.
	col = tfthScaleScalarRGB(col, 0.86+0.24*barbRelief+0.06*(barbVar-0.5))
	if p.iridescence > 0 {
		tropicalSheen := tfthMixRGB(gold, cyanTip, aniso)
		col = tfthMixRGB(col, tropicalSheen, p.iridescence*0.18*math.Pow(aniso, 2.0)*barbRelief)
	}

	col = tfthMixRGB(col, rachisCol, rachisMask*0.72)

	rough := 0.48 + 0.14*(1.0-barbRelief) - 0.10*p.iridescence*aniso - 0.10*rachisMask
	return col, tfthClamp01(rough)
}

func tfthUnderDown(p tfthParams, u, v float64) tfthSample {
	n := tfthPeriodicFBM(u, v, p.cols*4, p.rows*4, 3, p.seed+911)
	var base [3]float64
	switch p.preset {
	case TexFeatherPeacock:
		base = [3]float64{0.05, 0.14, 0.11}
	case TexFeatherSwan:
		base = [3]float64{0.68, 0.67, 0.65}
	case TexFeatherRaven:
		base = [3]float64{0.03, 0.035, 0.045}
	case TexFeatherParrot:
		base = [3]float64{0.22, 0.08, 0.07}
	default:
		base = [3]float64{0.15, 0.11, 0.08}
	}
	return tfthSample{
		albedo:    tfthScaleScalarRGB(base, 0.82+0.36*n),
		height:    0.08 + 0.08*n,
		roughness: 0.86 + 0.08*(1.0-n),
		ao:        0.28 + 0.12*n,
		coverage:  0.0,
	}
}

// --- Deterministic periodic noise, hashing, and math helpers ---

func tfthPeriodicFBM(u, v float64, periodX, periodY, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	px, py := periodX, periodY
	for o := 0; o < octaves; o++ {
		sum += amp * tfthPeriodicNoise(u, v, px, py, seed+int64(o)*131)
		ampSum += amp
		amp *= 0.5
		px *= 2
		py *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tfthPeriodicNoise(u, v float64, periodX, periodY int, seed int64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	x := u * float64(periodX)
	y := v * float64(periodY)
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)

	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	ix0 := tfthMod(x0, periodX)
	ix1 := tfthMod(x0+1, periodX)
	iy0 := tfthMod(y0, periodY)
	iy1 := tfthMod(y0+1, periodY)

	v00 := tfthHashFloat(tfthHash2D(ix0, iy0, seed))
	v10 := tfthHashFloat(tfthHash2D(ix1, iy0, seed))
	v01 := tfthHashFloat(tfthHash2D(ix0, iy1, seed))
	v11 := tfthHashFloat(tfthHash2D(ix1, iy1, seed))

	nx0 := tfthMix(v00, v10, sx)
	nx1 := tfthMix(v01, v11, sx)
	return tfthMix(nx0, nx1, sy)
}

func tfthValueNoise1D(x float64, seed int64) float64 {
	i := int(math.Floor(x))
	f := x - float64(i)
	s := f * f * (3.0 - 2.0*f)
	v0 := tfthHashFloat(tfthHash2D(i, 0, seed))
	v1 := tfthHashFloat(tfthHash2D(i+1, 0, seed))
	return tfthMix(v0, v1, s)
}

func tfthHash2D(x, y int, seed int64) uint64 {
	h := uint64(seed) ^ 0x9e3779b97f4a7c15
	h ^= uint64(int64(x)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h ^= uint64(int64(y)) * 0x94d049bb133111eb
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	return h ^ (h >> 31)
}

func tfthHashFloat(h uint64) float64 {
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tfthMod(a, m int) int {
	if m <= 0 {
		return 0
	}
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tfthClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tfthMix(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tfthSmoothstep(e0, e1, x float64) float64 {
	if e0 == e1 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := tfthClamp01((x - e0) / (e1 - e0))
	return t * t * (3.0 - 2.0*t)
}

func tfthMixRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tfthScaleScalarRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{c[0] * s, c[1] * s, c[2] * s}
}

func tfthClampRGB(c [3]float64) [3]float64 {
	return [3]float64{tfthClamp01(c[0]), tfthClamp01(c[1]), tfthClamp01(c[2])}
}

func tfthQuantizeU8(v float64) uint8 {
	v = tfthClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tfthRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
