package mediatexspecaa

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexShinglePreset names a procedural roof shingle material and geometry preset.
type TexShinglePreset string

const (
	TexShinglePresetCedar     TexShinglePreset = "cedar"
	TexShinglePresetFishscale TexShinglePreset = "fishscale"
	TexShinglePresetAsphalt   TexShinglePreset = "asphalt"
	TexShinglePresetMossy     TexShinglePreset = "mossy"
	TexShinglePresetDiamond   TexShinglePreset = "diamond"
)

// TexShingleMode names the primary output channel synthesized by GenerateTexShingle.
type TexShingleMode string

const (
	TexShingleModeAlbedo    TexShingleMode = "albedo"
	TexShingleModeNormal    TexShingleMode = "normal"
	TexShingleModeRoughness TexShingleMode = "roughness"
	TexShingleModeHeight    TexShingleMode = "height"
	TexShingleModeAO        TexShingleMode = "ao"
)

// Parameter bounds and defaults for GenerateTexShingle and GenerateTexShingleFiles.
const (
	DefaultTexShingleWidth         = 512
	DefaultTexShingleHeight        = 512
	MinTexShingleDim               = 16
	MaxTexShingleDim               = 4096
	DefaultTexShinglePreset        = TexShinglePresetCedar
	DefaultTexShingleMode          = TexShingleModeAlbedo
	DefaultTexShingleRows          = 8
	MinTexShingleRows              = 2
	MaxTexShingleRows              = 64
	DefaultTexShingleCols          = 6
	MinTexShingleCols              = 2
	MaxTexShingleCols              = 64
	DefaultTexShingleOverlap       = 0.35
	MinTexShingleOverlap           = 0.05
	MaxTexShingleOverlap           = 0.75
	DefaultTexShingleGrainStrength = 0.65
	MinTexShingleGrainStrength     = 0.0
	MaxTexShingleGrainStrength     = 1.5
	DefaultTexShingleWeathering    = 0.35
	MinTexShingleWeathering        = 0.0
	MaxTexShingleWeathering        = 1.0
	DefaultTexShingleMossAmount    = 0.20
	MinTexShingleMossAmount        = 0.0
	MaxTexShingleMossAmount        = 1.0
	DefaultTexShingleSeed          = int64(1)
)

// ListTexShinglePresets returns all supported shingle presets in canonical order.
func ListTexShinglePresets() []string {
	return []string{
		string(TexShinglePresetCedar),
		string(TexShinglePresetFishscale),
		string(TexShinglePresetAsphalt),
		string(TexShinglePresetMossy),
		string(TexShinglePresetDiamond),
	}
}

// ParseTexShinglePreset validates and normalizes a shingle preset name.
func ParseTexShinglePreset(raw string) (TexShinglePreset, error) {
	p := TexShinglePreset(strings.ToLower(strings.TrimSpace(raw)))
	if p == "" {
		return DefaultTexShinglePreset, nil
	}
	switch p {
	case TexShinglePresetCedar,
		TexShinglePresetFishscale,
		TexShinglePresetAsphalt,
		TexShinglePresetMossy,
		TexShinglePresetDiamond:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex shingle preset %q (want %s)", raw, strings.Join(ListTexShinglePresets(), ", "))
	}
}

// ListTexShingleModes returns all supported shingle output channel modes in canonical order.
func ListTexShingleModes() []string {
	return []string{
		string(TexShingleModeAlbedo),
		string(TexShingleModeNormal),
		string(TexShingleModeRoughness),
		string(TexShingleModeHeight),
		string(TexShingleModeAO),
	}
}

// ParseTexShingleMode validates and normalizes a shingle output mode name.
func ParseTexShingleMode(raw string) (TexShingleMode, error) {
	m := TexShingleMode(strings.ToLower(strings.TrimSpace(raw)))
	if m == "" {
		return DefaultTexShingleMode, nil
	}
	switch m {
	case TexShingleModeAlbedo,
		TexShingleModeNormal,
		TexShingleModeRoughness,
		TexShingleModeHeight,
		TexShingleModeAO:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex shingle mode %q (want %s)", raw, strings.Join(ListTexShingleModes(), ", "))
	}
}

// TexShingleOptions configures seamless procedural roof shingle PBR texture synthesis.
// Zero-value fields use defaults; set *Set booleans to explicitly pass 0 for optional scalars.
type TexShingleOptions struct {
	Width            int
	Height           int
	Preset           TexShinglePreset
	Mode             TexShingleMode
	Rows             int
	Cols             int
	Overlap          float64
	GrainStrength    float64
	GrainStrengthSet bool
	Weathering       float64
	WeatheringSet    bool
	MossAmount       float64
	MossAmountSet    bool
	Seed             int64
}

// DefaultTexShingleOptions returns TexShingleOptions populated with defaults.
func DefaultTexShingleOptions() TexShingleOptions {
	return TexShingleOptions{
		Width:            DefaultTexShingleWidth,
		Height:           DefaultTexShingleHeight,
		Preset:           DefaultTexShinglePreset,
		Mode:             DefaultTexShingleMode,
		Rows:             DefaultTexShingleRows,
		Cols:             DefaultTexShingleCols,
		Overlap:          DefaultTexShingleOverlap,
		GrainStrength:    DefaultTexShingleGrainStrength,
		GrainStrengthSet: true,
		Weathering:       DefaultTexShingleWeathering,
		WeatheringSet:    true,
		MossAmount:       DefaultTexShingleMossAmount,
		MossAmountSet:    true,
		Seed:             DefaultTexShingleSeed,
	}
}

// TexShingleOutputs specifies the primary output path and optional companion PBR map paths.
type TexShingleOutputs struct {
	Primary   string
	Albedo    string
	Normal    string
	Roughness string
	Height    string
	AO        string
}

// TexShingleMaps holds the synthesized PBR images from a single evaluation pass.
type TexShingleMaps struct {
	Primary   *image.NRGBA
	Albedo    *image.NRGBA
	Normal    *image.NRGBA
	Roughness *image.NRGBA
	Height    *image.NRGBA
	AO        *image.NRGBA
}

// TexShingleReport summarizes a generated procedural roof shingle PBR texture set.
type TexShingleReport struct {
	Output           string  `json:"output,omitempty"`
	OutAlbedo        string  `json:"outAlbedo,omitempty"`
	OutNormal        string  `json:"outNormal,omitempty"`
	OutRoughness     string  `json:"outRoughness,omitempty"`
	OutHeight        string  `json:"outHeight,omitempty"`
	OutAO            string  `json:"outAO,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Preset           string  `json:"preset"`
	Mode             string  `json:"mode"`
	Rows             int     `json:"rows"`
	Cols             int     `json:"cols"`
	Overlap          float64 `json:"overlap"`
	GrainStrength    float64 `json:"grainStrength"`
	Weathering       float64 `json:"weathering"`
	MossAmount       float64 `json:"mossAmount"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	MossCoverage     float64 `json:"mossCoverage"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tshgRGB struct {
	r, g, b float64
}

type tshgParams struct {
	width         int
	height        int
	preset        TexShinglePreset
	mode          TexShingleMode
	rows          int
	effRows       int
	cols          int
	overlap       float64
	grainStrength float64
	weathering    float64
	mossAmount    float64
	seed          int64
	aa            float64
	rowBounds     [][]float64 // per-row normalized cumulative shingle X boundaries for varied-width wood shakes
	rowPhases     []float64   // per-row horizontal stagger phase
}

type tshgSample struct {
	albedo    tshgRGB
	height    float64
	roughness float64
	structAO  float64
	mossMask  float64
}

// GenerateTexShingle synthesizes a single seamless procedural roof shingle map
// according to opts.Mode.
func GenerateTexShingle(opts TexShingleOptions) (*image.NRGBA, TexShingleReport, error) {
	p, err := tshgResolveParams(opts)
	if err != nil {
		return nil, TexShingleReport{}, err
	}
	maps, report := tshgRender(
		p,
		p.mode == TexShingleModeAlbedo,
		p.mode == TexShingleModeNormal,
		p.mode == TexShingleModeRoughness,
		p.mode == TexShingleModeHeight,
		p.mode == TexShingleModeAO,
	)
	return maps.Primary, report, nil
}

// GenerateTexShingleSet synthesizes all five seamless PBR maps (albedo, normal,
// roughness, height, and AO) in a single evaluation pass.
func GenerateTexShingleSet(opts TexShingleOptions) (TexShingleMaps, TexShingleReport, error) {
	p, err := tshgResolveParams(opts)
	if err != nil {
		return TexShingleMaps{}, TexShingleReport{}, err
	}
	maps, report := tshgRender(p, true, true, true, true, true)
	return maps, report, nil
}

// GenerateTexShingleFiles generates seamless procedural roof shingle textures and writes
// the primary PNG plus any requested companion PBR maps.
func GenerateTexShingleFiles(out TexShingleOutputs, opts TexShingleOptions) (TexShingleReport, error) {
	if strings.TrimSpace(out.Primary) == "" {
		return TexShingleReport{}, fmt.Errorf("media: primary output path is required")
	}
	p, err := tshgResolveParams(opts)
	if err != nil {
		return TexShingleReport{}, err
	}

	wantAlbedo := p.mode == TexShingleModeAlbedo || strings.TrimSpace(out.Albedo) != ""
	wantNormal := p.mode == TexShingleModeNormal || strings.TrimSpace(out.Normal) != ""
	wantRoughness := p.mode == TexShingleModeRoughness || strings.TrimSpace(out.Roughness) != ""
	wantHeight := p.mode == TexShingleModeHeight || strings.TrimSpace(out.Height) != ""
	wantAO := p.mode == TexShingleModeAO || strings.TrimSpace(out.AO) != ""

	maps, report := tshgRender(p, wantAlbedo, wantNormal, wantRoughness, wantHeight, wantAO)

	if err := tshgWritePNGFile(out.Primary, maps.Primary); err != nil {
		return TexShingleReport{}, err
	}
	report.Output = out.Primary

	if strings.TrimSpace(out.Albedo) != "" {
		if err := tshgWritePNGFile(out.Albedo, maps.Albedo); err != nil {
			return TexShingleReport{}, err
		}
		report.OutAlbedo = out.Albedo
	}
	if strings.TrimSpace(out.Normal) != "" {
		if err := tshgWritePNGFile(out.Normal, maps.Normal); err != nil {
			return TexShingleReport{}, err
		}
		report.OutNormal = out.Normal
	}
	if strings.TrimSpace(out.Roughness) != "" {
		if err := tshgWritePNGFile(out.Roughness, maps.Roughness); err != nil {
			return TexShingleReport{}, err
		}
		report.OutRoughness = out.Roughness
	}
	if strings.TrimSpace(out.Height) != "" {
		if err := tshgWritePNGFile(out.Height, maps.Height); err != nil {
			return TexShingleReport{}, err
		}
		report.OutHeight = out.Height
	}
	if strings.TrimSpace(out.AO) != "" {
		if err := tshgWritePNGFile(out.AO, maps.AO); err != nil {
			return TexShingleReport{}, err
		}
		report.OutAO = out.AO
	}
	return report, nil
}

func tshgWritePNGFile(path string, img *image.NRGBA) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(path, img)
}

func tshgResolveParams(opts TexShingleOptions) (tshgParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexShingleWidth
	}
	if w < MinTexShingleDim || w > MaxTexShingleDim {
		return tshgParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexShingleDim, MaxTexShingleDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexShingleHeight
	}
	if h < MinTexShingleDim || h > MaxTexShingleDim {
		return tshgParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexShingleDim, MaxTexShingleDim, h)
	}

	preset, err := ParseTexShinglePreset(string(opts.Preset))
	if err != nil {
		return tshgParams{}, fmt.Errorf("media: %w", err)
	}

	mode, err := ParseTexShingleMode(string(opts.Mode))
	if err != nil {
		return tshgParams{}, fmt.Errorf("media: %w", err)
	}

	rows := opts.Rows
	if rows == 0 {
		rows = DefaultTexShingleRows
	}
	if rows < MinTexShingleRows || rows > MaxTexShingleRows {
		return tshgParams{}, fmt.Errorf("media: rows must be between %d and %d, got %d", MinTexShingleRows, MaxTexShingleRows, rows)
	}

	cols := opts.Cols
	if cols == 0 {
		cols = DefaultTexShingleCols
	}
	if cols < MinTexShingleCols || cols > MaxTexShingleCols {
		return tshgParams{}, fmt.Errorf("media: cols must be between %d and %d, got %d", MinTexShingleCols, MaxTexShingleCols, cols)
	}

	overlap := opts.Overlap
	if overlap == 0 {
		overlap = DefaultTexShingleOverlap
	}
	if math.IsNaN(overlap) || math.IsInf(overlap, 0) || overlap < MinTexShingleOverlap || overlap > MaxTexShingleOverlap {
		return tshgParams{}, fmt.Errorf("media: overlap must be between %g and %g, got %v", MinTexShingleOverlap, MaxTexShingleOverlap, overlap)
	}

	grain := opts.GrainStrength
	if !opts.GrainStrengthSet && grain == 0 {
		grain = DefaultTexShingleGrainStrength
	}
	if math.IsNaN(grain) || math.IsInf(grain, 0) || grain < MinTexShingleGrainStrength || grain > MaxTexShingleGrainStrength {
		return tshgParams{}, fmt.Errorf("media: grain-strength must be between %g and %g, got %v", MinTexShingleGrainStrength, MaxTexShingleGrainStrength, grain)
	}

	weathering := opts.Weathering
	if !opts.WeatheringSet && weathering == 0 {
		weathering = DefaultTexShingleWeathering
	}
	if math.IsNaN(weathering) || math.IsInf(weathering, 0) || weathering < MinTexShingleWeathering || weathering > MaxTexShingleWeathering {
		return tshgParams{}, fmt.Errorf("media: weathering must be between %g and %g, got %v", MinTexShingleWeathering, MaxTexShingleWeathering, weathering)
	}

	moss := opts.MossAmount
	if !opts.MossAmountSet && moss == 0 {
		moss = DefaultTexShingleMossAmount
	}
	if math.IsNaN(moss) || math.IsInf(moss, 0) || moss < MinTexShingleMossAmount || moss > MaxTexShingleMossAmount {
		return tshgParams{}, fmt.Errorf("media: moss-amount must be between %g and %g, got %v", MinTexShingleMossAmount, MaxTexShingleMossAmount, moss)
	}

	// Ensure even effective course count so staggered courses tile strictly vertically.
	effRows := rows
	if effRows%2 != 0 {
		effRows++
	}

	// Precompute varied-width board boundaries per row (normalized to sum to 1.0)
	// for authentic hand-split cedar and mossy cabin shakes.
	rowBounds := make([][]float64, effRows)
	rowPhases := make([]float64, effRows)
	for r := range effRows {
		weights := make([]float64, cols)
		sum := 0.0
		for c := range cols {
			// Board widths vary between 0.65x and 1.45x of average width.
			wRand := tshgHash2F(c, r, opts.Seed+1013)
			wt := 0.65 + 0.80*wRand
			weights[c] = wt
			sum += wt
		}
		bounds := make([]float64, cols+1)
		acc := 0.0
		for c := range cols {
			bounds[c] = acc / sum
			acc += weights[c]
		}
		bounds[cols] = 1.0
		rowBounds[r] = bounds
		// Deterministic row stagger offset in [0, 1).
		baseStagger := 0.5 * float64(r%2)
		jitter := (tshgHash2F(r, 7, opts.Seed+2027) - 0.5) * 0.28
		phase := baseStagger + jitter
		phase -= math.Floor(phase)
		rowPhases[r] = phase
	}

	pxCellX := float64(cols) / float64(w)
	pxCellY := float64(effRows) / float64(h)
	aa := math.Max(pxCellX, pxCellY) * 0.75

	return tshgParams{
		width:         w,
		height:        h,
		preset:        preset,
		mode:          mode,
		rows:          rows,
		effRows:       effRows,
		cols:          cols,
		overlap:       overlap,
		grainStrength: grain,
		weathering:    weathering,
		mossAmount:    moss,
		seed:          opts.Seed,
		aa:            aa,
		rowBounds:     rowBounds,
		rowPhases:     rowPhases,
	}, nil
}

func tshgRender(p tshgParams, wantAlbedo, wantNormal, wantRoughness, wantHeight, wantAO bool) (TexShingleMaps, TexShingleReport) {
	rect := image.Rect(0, 0, p.width, p.height)
	var maps TexShingleMaps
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

	total := p.width * p.height
	heightBuf := make([]float64, total)
	structAOBuf := make([]float64, total)

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	roughSum := 0.0
	mossSum := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * p.width
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := tshgEvalSample(p, u, v)

			idx := rowOff + x
			heightBuf[idx] = s.height
			structAOBuf[idx] = s.structAO
			roughSum += s.roughness
			mossSum += s.mossMask

			if maps.Albedo != nil {
				o := y*maps.Albedo.Stride + x*4
				maps.Albedo.Pix[o+0] = tshgQuantizeU8(s.albedo.r)
				maps.Albedo.Pix[o+1] = tshgQuantizeU8(s.albedo.g)
				maps.Albedo.Pix[o+2] = tshgQuantizeU8(s.albedo.b)
				maps.Albedo.Pix[o+3] = 255
			}
			if maps.Roughness != nil {
				g := tshgQuantizeU8(s.roughness)
				o := y*maps.Roughness.Stride + x*4
				maps.Roughness.Pix[o+0] = g
				maps.Roughness.Pix[o+1] = g
				maps.Roughness.Pix[o+2] = g
				maps.Roughness.Pix[o+3] = 255
			}
			if maps.Height != nil {
				g := tshgQuantizeU8(s.height)
				o := y*maps.Height.Stride + x*4
				maps.Height.Pix[o+0] = g
				maps.Height.Pix[o+1] = g
				maps.Height.Pix[o+2] = g
				maps.Height.Pix[o+3] = 255
			}
		}
	}

	// Derive seamless tangent-space normal map from periodic Sobel gradients of heightBuf.
	if maps.Normal != nil {
		// Scale normal strength relative to resolution so features keep consistent slope across sizes.
		resScale := math.Sqrt(float64(p.width*p.height)) / 256.0
		strength := tshgPresetNormalStrength(p.preset) * (0.75 + 0.25*resScale)
		for y := range p.height {
			ym := (y - 1 + p.height) % p.height
			yp := (y + 1) % p.height
			for x := range p.width {
				xm := (x - 1 + p.width) % p.width
				xp := (x + 1) % p.width

				tl := heightBuf[ym*p.width+xm]
				tc := heightBuf[ym*p.width+x]
				tr := heightBuf[ym*p.width+xp]
				ml := heightBuf[y*p.width+xm]
				mr := heightBuf[y*p.width+xp]
				bl := heightBuf[yp*p.width+xm]
				bc := heightBuf[yp*p.width+x]
				br := heightBuf[yp*p.width+xp]

				dx := ((tr + 2.0*mr + br) - (tl + 2.0*ml + bl)) * 0.125
				dy := ((bl + 2.0*bc + br) - (tl + 2.0*tc + tr)) * 0.125

				nx := -dx * strength
				ny := -dy * strength
				nz := 1.0
				invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
				nx *= invLen
				ny *= invLen
				nz *= invLen

				o := y*maps.Normal.Stride + x*4
				maps.Normal.Pix[o+0] = tshgQuantizeU8(nx*0.5 + 0.5)
				maps.Normal.Pix[o+1] = tshgQuantizeU8(ny*0.5 + 0.5)
				maps.Normal.Pix[o+2] = tshgQuantizeU8(nz*0.5 + 0.5)
				maps.Normal.Pix[o+3] = 255
			}
		}
	}

	// Derive seamless ambient occlusion combining analytical structural occlusion and periodic height cavity.
	aoSum := 0.0
	radLarge := tshgClampInt(p.width/128, 2, 6)
	for y := range p.height {
		ym1 := (y - 1 + p.height) % p.height
		yp1 := (y + 1) % p.height
		ym2 := (y - radLarge + p.height) % p.height
		yp2 := (y + radLarge) % p.height
		for x := range p.width {
			xm1 := (x - 1 + p.width) % p.width
			xp1 := (x + 1) % p.width
			xm2 := (x - radLarge + p.width) % p.width
			xp2 := (x + radLarge) % p.width

			hc := heightBuf[y*p.width+x]
			// 8-tap periodic neighborhood average (4 tight + 4 wider).
			nNear := 0.25 * (heightBuf[ym1*p.width+x] + heightBuf[yp1*p.width+x] + heightBuf[y*p.width+xm1] + heightBuf[y*p.width+xp1])
			nFar := 0.25 * (heightBuf[ym2*p.width+x] + heightBuf[yp2*p.width+x] + heightBuf[y*p.width+xm2] + heightBuf[y*p.width+xp2])
			occNear := math.Max(0.0, nNear-hc)
			occFar := math.Max(0.0, nFar-hc)
			cavityAO := tshgClamp01(1.0 - occNear*1.35 - occFar*0.95)

			ao := tshgClamp01(structAOBuf[y*p.width+x] * (0.35 + 0.65*cavityAO))
			aoSum += ao

			if maps.AO != nil {
				g := tshgQuantizeU8(ao)
				o := y*maps.AO.Stride + x*4
				maps.AO.Pix[o+0] = g
				maps.AO.Pix[o+1] = g
				maps.AO.Pix[o+2] = g
				maps.AO.Pix[o+3] = 255
			}
		}
	}

	switch p.mode {
	case TexShingleModeNormal:
		maps.Primary = maps.Normal
	case TexShingleModeRoughness:
		maps.Primary = maps.Roughness
	case TexShingleModeHeight:
		maps.Primary = maps.Height
	case TexShingleModeAO:
		maps.Primary = maps.AO
	default:
		maps.Primary = maps.Albedo
	}

	totalPx := float64(total)
	meanLuma := tshgMeanLuma(maps.Primary)
	hSeam, vSeam := tshgSeamMAE(maps.Primary)

	report := TexShingleReport{
		Width:            p.width,
		Height:           p.height,
		Preset:           string(p.preset),
		Mode:             string(p.mode),
		Rows:             p.rows,
		Cols:             p.cols,
		Overlap:          p.overlap,
		GrainStrength:    p.grainStrength,
		Weathering:       p.weathering,
		MossAmount:       p.mossAmount,
		Seed:             p.seed,
		MeanLuminance:    tshgRound6(meanLuma),
		MeanRoughness:    tshgRound6(roughSum / totalPx),
		MeanAO:           tshgRound6(aoSum / totalPx),
		MossCoverage:     tshgRound6(mossSum / totalPx),
		SeamlessEdgeDiff: tshgRound6(0.5 * (hSeam + vSeam)),
	}
	return maps, report
}

func tshgPresetNormalStrength(preset TexShinglePreset) float64 {
	switch preset {
	case TexShinglePresetAsphalt:
		return 3.8
	case TexShinglePresetFishscale:
		return 5.4
	case TexShinglePresetDiamond:
		return 5.2
	case TexShinglePresetMossy:
		return 6.2
	default: // cedar
		return 5.8
	}
}

func tshgEvalSample(p tshgParams, u, v float64) tshgSample {
	u -= math.Floor(u)
	v -= math.Floor(v)

	switch p.preset {
	case TexShinglePresetFishscale:
		return tshgEvalFishscale(p, u, v)
	case TexShinglePresetAsphalt:
		return tshgEvalAsphalt(p, u, v)
	case TexShinglePresetMossy:
		return tshgEvalWoodShake(p, u, v, true)
	case TexShinglePresetDiamond:
		return tshgEvalDiamond(p, u, v)
	default: // cedar
		return tshgEvalWoodShake(p, u, v, false)
	}
}

// tshgEvalWoodShake evaluates both cedar red-cedar wood shakes and mossy cabin shakes.
func tshgEvalWoodShake(p tshgParams, u, v float64, mossyPreset bool) tshgSample {
	fy := v*float64(p.effRows) + 0.5
	rowRaw := int(math.Floor(fy))
	row := tshgMod(rowRaw, p.effRows)
	ly := fy - float64(rowRaw) // 0 at top of course, 1 at bottom butt edge

	// Subtle per-board butt-edge irregularity (stronger on rustic mossy cabin shakes).
	col, lx, widthNorm := tshgLookupRowBoard(p, row, u)
	boardSalt := p.seed + int64(row)*7919 + int64(col)*104729

	// Slight random vertical butt overhang variation per shake so courses look hand-split.
	buttJitter := (tshgHash2F(col, row, p.seed+311) - 0.5) * (0.06 + 0.04*p.overlap)
	if mossyPreset {
		buttJitter *= 1.45
	}
	// Check if upper course's slightly longer shake protrudes into the top of this course.
	upperRow := tshgMod(row-1, p.effRows)
	uCol, uLX, uWidthNorm := tshgLookupRowBoard(p, upperRow, u)
	uButtJitter := (tshgHash2F(uCol, upperRow, p.seed+311) - 0.5) * (0.06 + 0.04*p.overlap)
	if mossyPreset {
		uButtJitter *= 1.45
	}
	// Add organic split-edge nibble along the butt edge.
	nibbleScale := 0.015 + 0.025*p.weathering
	if mossyPreset {
		nibbleScale *= 1.4
	}
	uNibble := (tshgPeriodicFBM(u, 0.25*float64(upperRow+1), p.cols*12, 4, 2, p.seed+919) - 0.5) * nibbleScale
	overhangDepth := math.Max(0.0, uButtJitter+uNibble)

	if ly < overhangDepth {
		// Covered by upper course's protruding butt lip.
		row = upperRow
		col = uCol
		lx = uLX
		widthNorm = uWidthNorm
		ly = 1.0 - (overhangDepth - ly)
		boardSalt = p.seed + int64(row)*7919 + int64(col)*104729
	}

	// Vertical gap between adjacent shakes (slightly wider when weathered/split).
	gapHalf := (0.018 + 0.014*p.weathering) / math.Max(0.55, widthNorm)
	if mossyPreset {
		gapHalf *= 1.25
	}
	sideDist := math.Min(lx, 1.0-lx)
	gapMask := 1.0 - tshgSmoothstep(gapHalf*0.55, gapHalf*1.45, sideDist)
	bevelSide := tshgSmoothstep(gapHalf, gapHalf+0.075, sideDist)

	// Course lap shadow immediately beneath the upper course overhang.
	lapSpan := 0.14 + 0.36*p.overlap
	lapShadow := 1.0 - tshgSmoothstep(0.0, lapSpan, ly)
	buttBevel := tshgSmoothstep(0.0, 0.055, 1.0-ly)

	// Per-shake wood grain (strictly local to each board, periodic across wrap because row/col wrap).
	gx := lx * (6.0 + 5.0*widthNorm)
	gy := ly * 1.4
	grainOffX := tshgHash2F(col, row, boardSalt+17) * 53.0
	grainOffY := tshgHash2F(col, row, boardSalt+43) * 53.0

	warp := tshgFBM(gx*0.7+grainOffX, gy*1.6+grainOffY, 3, boardSalt+101)
	fibers := math.Sin((gx*4.2+warp*3.2)*math.Pi)*0.5 + 0.5
	fineGrain := tshgFBM(gx*5.5+grainOffX, gy*1.2+grainOffY, 3, boardSalt+211)
	splitGroove := math.Pow(tshgClamp01(1.0-math.Abs(tshgFBM(gx*2.8+grainOffX, gy*0.6+grainOffY, 2, boardSalt+307)*2.0-1.0)), 3.2)

	grainVal := (0.52*fibers + 0.32*fineGrain + 0.16*splitGroove) - 0.5
	grainEffect := grainVal * p.grainStrength

	// Shingle elevation: tilts outward from tucked top to exposed bottom butt edge.
	tiltH := 0.30 + 0.52*math.Pow(tshgClamp01(ly), 0.85)
	boardElev := (tshgHash2F(col, row, boardSalt+503) - 0.5) * (0.06 + 0.04*p.weathering)
	cupH := (1.0 - 4.0*(lx-0.5)*(lx-0.5)) * 0.025
	grainH := grainEffect * 0.065
	woodH := tshgClamp01(tiltH + boardElev + cupH + grainH - 0.05*(1.0-bevelSide) - 0.06*(1.0-buttBevel))
	seamH := tshgClamp01(0.10 + 0.05*tshgPeriodicFBM(u, v, p.cols*10, p.effRows*10, 2, p.seed+409))
	heightVal := tshgLerp(woodH, seamH, gapMask)

	// Base wood palette.
	toneR := tshgHash2F(col, row, boardSalt+601)
	warmR := tshgHash2F(col, row, boardSalt+709)
	var baseCol tshgRGB
	if mossyPreset {
		// Aged silvered driftwood & damp dark cabin cedar.
		silver := tshgRGB{0.44, 0.43, 0.40}
		dampWood := tshgRGB{0.31, 0.25, 0.20}
		warmHint := tshgRGB{0.42, 0.31, 0.22}
		baseCol = tshgLerpRGB(dampWood, silver, 0.35+0.55*toneR)
		baseCol = tshgLerpRGB(baseCol, warmHint, warmR*0.28*(1.0-0.5*p.weathering))
	} else {
		// Warm split red-cedar palette (cinnamon, amber, heartwood sienna).
		heartwood := tshgRGB{0.49, 0.24, 0.14}
		cinnamon := tshgRGB{0.64, 0.37, 0.22}
		honey := tshgRGB{0.71, 0.47, 0.29}
		baseCol = tshgLerpRGB(heartwood, cinnamon, toneR)
		baseCol = tshgLerpRGB(baseCol, honey, warmR*0.42)
	}

	// Apply grain contrast and dark split grooves.
	grainShade := 1.0 + grainEffect*0.26 - splitGroove*0.14*p.grainStrength
	woodCol := tshgRGB{
		tshgClamp01(baseCol.r * grainShade),
		tshgClamp01(baseCol.g * grainShade),
		tshgClamp01(baseCol.b * grainShade),
	}

	// Weathering: UV silvering near exposed butt edge + dark rainwater streaks.
	streakNoise := tshgPeriodicFBM(u, v, p.cols*8, p.effRows*2, 3, p.seed+811)
	buttExposure := tshgSmoothstep(0.45, 0.98, ly)
	silverFactor := p.weathering * (0.28 + 0.45*buttExposure) * (0.55 + 0.45*streakNoise)
	if mossyPreset {
		silverFactor = tshgClamp01(silverFactor + 0.25)
	}
	silverCol := tshgRGB{0.50, 0.49, 0.46}
	woodCol = tshgLerpRGB(woodCol, silverCol, tshgClamp01(silverFactor*0.65))

	// Dark rainwater stain near top overhang and butt tips.
	stain := p.weathering * (0.35*lapShadow + 0.22*buttExposure*streakNoise)
	woodCol = tshgScaleRGB(woodCol, 1.0-0.38*stain)

	// Recessed joint color and lap shadow darkening.
	seamCol := tshgRGB{0.09, 0.07, 0.05}
	albedo := tshgLerpRGB(woodCol, seamCol, gapMask)
	albedo = tshgScaleRGB(albedo, 1.0-0.36*lapShadow*(1.0-0.5*gapMask))

	// Roughness: fibrous matte wood, rougher in joints and weathered grain.
	woodRough := tshgClamp01(0.72 + 0.10*p.weathering - 0.06*grainEffect + 0.08*splitGroove)
	if mossyPreset {
		woodRough = tshgClamp01(woodRough + 0.05)
	}
	roughness := tshgLerp(woodRough, 0.94, gapMask)

	// Structural ambient occlusion: deepest in vertical gaps and immediately under course overhang.
	structAO := tshgClamp01(1.0 - 0.52*lapShadow - 0.58*gapMask)

	// Apply damp moss & lichen creeping under course overhangs and vertical seams.
	albedo, heightVal, roughness, structAO, mossMask := tshgApplyMoss(
		p, u, v, ly, lapShadow, gapMask, albedo, heightVal, roughness, structAO, mossyPreset,
	)

	return tshgSample{
		albedo:    albedo,
		height:    heightVal,
		roughness: roughness,
		structAO:  structAO,
		mossMask:  mossMask,
	}
}

func tshgLookupRowBoard(p tshgParams, row int, u float64) (col int, localX float64, widthNorm float64) {
	uShift := u + p.rowPhases[row]
	uShift -= math.Floor(uShift)
	bounds := p.rowBounds[row]
	for c := range p.cols {
		if uShift < bounds[c+1] || c == p.cols-1 {
			bw := bounds[c+1] - bounds[c]
			lx := (uShift - bounds[c]) / math.Max(1e-6, bw)
			return c, tshgClamp01(lx), bw * float64(p.cols)
		}
	}
	return 0, 0, 1.0
}

// tshgEvalFishscale evaluates Victorian scalloped half-round shingles with painted
// slate/sage/burgundy heritage color variation and crisp overlapping lap shadows.
func tshgEvalFishscale(p tshgParams, u, v float64) tshgSample {
	fy := v*float64(p.effRows) + 0.5
	baseRow := int(math.Floor(fy))
	baseLY := fy - float64(baseRow)

	// Scallop lobe protrudes downward by up to (0.30 + 0.45*overlap) of a course height.
	lobeAmp := 0.30 + 0.45*p.overlap

	// Test upper course first (since upper course overlaps lower course).
	hitRow := tshgMod(baseRow, p.effRows)
	hitCol := 0
	hitLX := 0.0
	hitLY := baseLY
	edgeDist := 1.0
	lapShadow := 0.0

	checkCourse := func(candRowRaw int) (inside bool, col int, lx, ly, dEdge, dCurve float64) {
		rWrap := tshgMod(candRowRaw, p.effRows)
		stagger := 0.5*float64(rWrap%2) + 0.25
		fx := u*float64(p.cols) + stagger
		cRaw := int(math.Floor(fx))
		col = tshgMod(cRaw, p.cols)
		lx = fx - float64(cRaw)
		ly = fy - float64(candRowRaw) // can exceed 1.0 into lower course

		// Bottom boundary is a smooth half-round semicircle lobe.
		dx := (lx - 0.5) * 2.0 // -1..1
		arc := math.Sqrt(math.Max(0.0, 1.0-dx*dx))
		bottomY := 1.0 - 0.12 + lobeAmp*arc
		dCurve = bottomY - ly
		if ly >= 0 && dCurve >= 0 {
			dSide := math.Min(lx, 1.0-lx)
			// Approximate perpendicular distance to curved bottom rim.
			dPerp := dCurve / math.Sqrt(1.0+(lobeAmp*2.0*dx/math.Max(0.18, arc))*(lobeAmp*2.0*dx/math.Max(0.18, arc)))
			return true, col, lx, ly / math.Max(0.25, bottomY), math.Min(dSide, dPerp), dCurve
		}
		return false, col, lx, ly, 0, dCurve
	}

	if ok, c, lx, ly, dEdge, _ := checkCourse(baseRow - 1); ok {
		hitRow = tshgMod(baseRow-1, p.effRows)
		hitCol = c
		hitLX = lx
		hitLY = ly
		edgeDist = dEdge
		lapShadow = 0.0
	} else {
		_, c, lx, ly, dEdge, _ := checkCourse(baseRow)
		hitRow = tshgMod(baseRow, p.effRows)
		hitCol = c
		hitLX = lx
		hitLY = ly
		edgeDist = dEdge

		// Compute crisp curved lap shadow cast by the upper course's scallop rim.
		_, _, _, _, _, upperDCurve := checkCourse(baseRow - 1)
		// upperDCurve < 0 here; its magnitude is vertical distance below upper scallop rim.
		shadowSpan := 0.16 + 0.30*p.overlap
		lapShadow = 1.0 - tshgSmoothstep(0.0, shadowSpan, -upperDCurve)
	}

	salt := p.seed + int64(hitRow)*6151 + int64(hitCol)*98317

	// Subtle vertical seam between neighboring shingles + crisp chamfer around scallop arc.
	seamGap := 0.014
	gapMask := 1.0 - tshgSmoothstep(seamGap*0.5, seamGap*1.5, math.Min(hitLX, 1.0-hitLX))
	bevel := tshgSmoothstep(0.0, 0.065, edgeDist)

	// Fine painted-wood brush grain.
	grain := tshgFBM(hitLX*14.0+tshgHash2F(hitCol, hitRow, salt+11)*40.0, hitLY*3.0+tshgHash2F(hitCol, hitRow, salt+23)*40.0, 3, salt+37) - 0.5
	grainEffect := grain * p.grainStrength

	// Elevation: curved scallop rises toward exposed bottom rim, crisp drop at arc edge.
	tiltH := 0.34 + 0.50*tshgClamp01(hitLY)
	tileBias := (tshgHash2F(hitCol, hitRow, salt+59) - 0.5) * 0.04
	shingleH := tshgClamp01(tiltH + tileBias + grainEffect*0.035 - 0.10*(1.0-bevel))
	heightVal := tshgLerp(shingleH, 0.12, gapMask)

	// Victorian heritage painted palette: slate blue-grey, sage green, deep burgundy.
	// Organize subtly by alternating bands or per-shingle variation so patterns feel architectural.
	slateCol := tshgRGB{0.31, 0.37, 0.42}
	sageCol := tshgRGB{0.34, 0.44, 0.37}
	burgundyCol := tshgRGB{0.44, 0.22, 0.24}

	bandSel := (hitRow + int(tshgHash2F(hitCol, hitRow, salt+83)*2.2)) % 3
	var paintCol tshgRGB
	switch bandSel {
	case 0:
		paintCol = slateCol
	case 1:
		paintCol = sageCol
	default:
		paintCol = burgundyCol
	}
	// Subtle per-shingle lightness/chroma variance.
	vShift := (tshgHash2F(hitCol, hitRow, salt+107) - 0.5) * 0.14
	paintCol = tshgRGB{
		tshgClamp01(paintCol.r * (1.0 + vShift + grainEffect*0.14)),
		tshgClamp01(paintCol.g * (1.0 + vShift + grainEffect*0.14)),
		tshgClamp01(paintCol.b * (1.0 + vShift + grainEffect*0.14)),
	}

	// Weathering: paint flaking at curved rim revealing warm aged wood undertone + chalky fade.
	peelNoise := tshgPeriodicFBM(u, v, p.cols*10, p.effRows*10, 3, p.seed+701)
	rimWear := (1.0 - bevel) * p.weathering * (0.45 + 0.75*peelNoise)
	underWood := tshgRGB{0.46, 0.36, 0.26}
	paintCol = tshgLerpRGB(paintCol, underWood, tshgClamp01(rimWear*0.75))
	// Sun chalking.
	paintCol = tshgLerpRGB(paintCol, tshgRGB{0.58, 0.58, 0.56}, p.weathering*0.18*peelNoise)

	albedo := tshgLerpRGB(paintCol, tshgRGB{0.10, 0.09, 0.09}, gapMask)
	albedo = tshgScaleRGB(albedo, 1.0-0.42*lapShadow)

	// Satin-matte painted wood roughness, rougher where peeled or inside joints.
	paintRough := tshgClamp01(0.48 + 0.18*p.weathering + 0.20*rimWear - 0.04*grainEffect)
	roughness := tshgLerp(paintRough, 0.92, gapMask)
	structAO := tshgClamp01(1.0 - 0.58*lapShadow - 0.50*gapMask)

	albedo, heightVal, roughness, structAO, mossMask := tshgApplyMoss(
		p, u, v, hitLY, lapShadow, gapMask, albedo, heightVal, roughness, structAO, false,
	)

	return tshgSample{
		albedo:    albedo,
		height:    heightVal,
		roughness: roughness,
		structAO:  structAO,
		mossMask:  mossMask,
	}
}

// tshgEvalAsphalt evaluates modern three-tab charcoal architectural roof shingles with
// fine mineral granule grit, dark top shadow strips, and crisp vertical tab cutouts.
func tshgEvalAsphalt(p tshgParams, u, v float64) tshgSample {
	fy := v*float64(p.effRows) + 0.5
	rowRaw := int(math.Floor(fy))
	row := tshgMod(rowRaw, p.effRows)
	ly := fy - float64(rowRaw) // 0 at top of course, 1 at bottom of course

	// Staggered half-tab offset per course.
	stagger := 0.5*float64(row%2) + 0.25
	fx := u*float64(p.cols) + stagger
	colRaw := int(math.Floor(fx))
	col := tshgMod(colRaw, p.cols)
	lx := fx - float64(colRaw)

	salt := p.seed + int64(row)*4999 + int64(col)*65537

	// Three-tab vertical keyway slot: narrow cutout between adjacent tabs.
	slotHalf := 0.022
	sideDist := math.Min(lx, 1.0-lx)
	// Slot extends across most of the exposed tab height.
	slotMask := 1.0 - tshgSmoothstep(slotHalf*0.45, slotHalf*1.45, sideDist)
	bevelSide := tshgSmoothstep(slotHalf, slotHalf+0.045, sideDist)

	// Horizontal course bottom lip & dark architectural shadow strip along upper portion of each tab.
	buttDist := 1.0 - ly
	buttBevel := tshgSmoothstep(0.0, 0.045, buttDist)
	lapSpan := 0.10 + 0.28*p.overlap
	lapShadow := 1.0 - tshgSmoothstep(0.0, lapSpan, ly)

	// Architectural lamination: some tabs are slightly thicker/raised double-laminated tabs.
	isLaminated := tshgHash2F(col, row, salt+19) > 0.42
	lamBoost := 0.0
	if isLaminated {
		lamBoost = 0.11
	}

	// Fine high-frequency periodic mineral granule grit.
	gritFreqX := tshgClampInt(p.cols*42, 48, 256)
	gritFreqY := tshgClampInt(p.effRows*42, 48, 256)
	granuleA := tshgPeriodicValueNoise(u, v, gritFreqX, gritFreqY, p.seed+1301)
	granuleB := tshgPeriodicValueNoise(u, v, gritFreqX/2, gritFreqY/2, p.seed+1709)
	granuleC := tshgPeriodicValueNoise(u, v, gritFreqX, gritFreqY, p.seed+2111)
	grit := (0.55*granuleA + 0.30*granuleB + 0.15*granuleC) - 0.5
	gritEffect := grit * p.grainStrength

	// Elevation: relatively thin flat shingles with crisp tab slots and fine granule micro-relief.
	baseH := 0.46 + 0.24*ly + lamBoost + gritEffect*0.075 - 0.07*(1.0-bevelSide) - 0.08*(1.0-buttBevel)
	slotH := 0.14 + 0.03*granuleB
	heightVal := tshgClamp01(tshgLerp(baseH, slotH, slotMask))

	// Charcoal architectural palette with subtle warm-grey / cool-slate granule specks.
	tabTone := (tshgHash2F(col, row, salt+41) - 0.5) * 0.08
	charcoal := tshgRGB{0.18 + tabTone*0.5, 0.19 + tabTone*0.5, 0.21 + tabTone*0.55}
	if isLaminated {
		charcoal = tshgScaleRGB(charcoal, 1.12)
	}

	// Architectural shadow strip: darker mineral granules across top ~35% of each tab.
	shadowStrip := 1.0 - tshgSmoothstep(0.18, 0.46, ly)
	tabCol := tshgScaleRGB(charcoal, 1.0-0.28*shadowStrip)

	// Multi-tone mineral granule color speckle (dark carbon, mid grey, occasional pale quartz speck).
	speckCol := tabCol
	if granuleA > 0.78 {
		// Pale quartz/mica granule.
		speckCol = tshgLerpRGB(tabCol, tshgRGB{0.46, 0.47, 0.49}, (granuleA-0.78)*2.4*p.grainStrength)
	} else if granuleA < 0.24 {
		// Deep carbon granule.
		speckCol = tshgScaleRGB(tabCol, 1.0-(0.24-granuleA)*1.6*p.grainStrength)
	}

	// Weathering: sun-faded dusty grey patches & slight granule loss near bottom edge.
	fadeNoise := tshgPeriodicFBM(u, v, p.cols*4, p.effRows*4, 3, p.seed+2609)
	fade := p.weathering * (0.25 + 0.45*fadeNoise) * (0.6 + 0.4*ly)
	speckCol = tshgLerpRGB(speckCol, tshgRGB{0.34, 0.34, 0.35}, tshgClamp01(fade*0.55))

	slotCol := tshgRGB{0.06, 0.06, 0.07}
	albedo := tshgLerpRGB(speckCol, slotCol, slotMask)
	albedo = tshgScaleRGB(albedo, 1.0-0.35*lapShadow)

	// Roughness: gritty high roughness with subtle mica micro-glints.
	micaGlint := 0.0
	if granuleC > 0.86 {
		micaGlint = (granuleC - 0.86) * 1.6 * p.grainStrength
	}
	tabRough := tshgClamp01(0.84 + 0.07*gritEffect - micaGlint + 0.05*p.weathering)
	roughness := tshgLerp(tabRough, 0.96, slotMask)
	structAO := tshgClamp01(1.0 - 0.44*lapShadow - 0.62*slotMask)

	albedo, heightVal, roughness, structAO, mossMask := tshgApplyMoss(
		p, u, v, ly, lapShadow, slotMask, albedo, heightVal, roughness, structAO, false,
	)

	return tshgSample{
		albedo:    albedo,
		height:    heightVal,
		roughness: roughness,
		structAO:  structAO,
		mossMask:  mossMask,
	}
}

// tshgEvalDiamond evaluates interlocking diagonal diamond slate shingles with crisp
// chamfered edges, V-shaped overlapping course shadows, and subtle mineral sheen.
func tshgEvalDiamond(p tshgParams, u, v float64) tshgSample {
	// Diamond lattice in (cols x effRows) space.
	// Each diamond has center at (c + 0.5*(r%2), r*0.5) in course coordinates,
	// with half-width 0.5 and half-height 0.5 (covering the plane in two staggered passes).
	// To give authentic overlapping slate courses (upper diamond overlaps lower-left & lower-right),
	// we iterate candidate diamond centers sorted by row ascending (upper rows first? No: in roof
	// shingles, upper courses overlap lower courses along their bottom V-edges!).
	// Wait: as v increases downward, smaller row index = higher on roof = overlaps lower row!
	fx := u * float64(p.cols)
	fy := v*float64(p.effRows) + 0.25

	// Lattice has 2*effRows half-row layers so vertical period is strictly effRows.
	totalLayers := p.effRows * 2
	baseLayer := int(math.Floor(fy * 2.0))

	// Slight downward V-tip extension driven by overlap for authentic slate overhang lip.
	tipExt := 0.04 + 0.14*p.overlap

	bestFound := false
	bestLayer := 0
	bestCol := 0
	bestDX := 0.0
	bestDY := 0.0
	bestEdgeDist := 0.0
	upperShadow := 0.0

	// Check layers from upper (baseLayer-2) to lower (baseLayer+1); first hit is the topmost overlapping slate.
	for dL := -2; dL <= 1; dL++ {
		layerRaw := baseLayer + dL
		layerWrap := tshgMod(layerRaw, totalLayers)
		stagger := 0.5 * float64(layerWrap%2)
		centerY := float64(layerRaw) * 0.5

		// Find nearest column center in this layer.
		cNear := int(math.Round(fx - stagger))
		layerShadow := 0.0
		for dc := -1; dc <= 1; dc++ {
			cRaw := cNear + dc
			centerX := float64(cRaw) + stagger
			dx := fx - centerX
			dy := fy - centerY

			// Asymmetric diamond: top half has half-height 0.5, bottom exposed V-tip extends by tipExt.
			halfH := 0.5
			if dy > 0 {
				halfH = 0.5 + tipExt
			}
			manhattan := math.Abs(dx)/0.5 + math.Abs(dy)/halfH
			if manhattan <= 1.0 {
				// Perpendicular distance to diamond boundary.
				edgeD := (1.0 - manhattan) * 0.3535533905932738 // 1/(2*sqrt(2))
				if !bestFound {
					bestFound = true
					bestLayer = layerWrap
					bestCol = tshgMod(cRaw, p.cols)
					bestDX = dx
					bestDY = dy
					bestEdgeDist = edgeD
				}
			} else if dy > 0 {
				// Track distance outside an upper diamond's lower V-edge for crisp lap shadow.
				outside := (manhattan - 1.0) * 0.3535533905932738
				shadowSpan := math.Max(0.08+0.14*p.overlap, p.aa*2.0)
				sh := 1.0 - tshgSmoothstep(0.0, shadowSpan, outside)
				if sh > layerShadow {
					layerShadow = sh
				}
			}
		}
		if bestFound {
			break
		}
		if layerShadow > upperShadow {
			upperShadow = layerShadow
		}
	}

	salt := p.seed + int64(bestLayer)*5381 + int64(bestCol)*78901

	// Crisp chamfered diagonal edges and narrow inter-slate seam (pixel anti-aliased).
	seamW := 0.012
	aaEdge := math.Max(seamW*0.5, p.aa*0.65)
	gapMask := 1.0 - tshgSmoothstep(seamW-aaEdge, seamW+aaEdge, bestEdgeDist)
	bevel := tshgSmoothstep(seamW, seamW+math.Max(0.055, p.aa*1.2), bestEdgeDist)

	// Slate cleavage micro-layers (angled subtle laminar strata per tile).
	tileAngle := (tshgHash2F(bestCol, bestLayer, salt+13) - 0.5) * 0.65
	cosA, sinA := math.Cos(tileAngle), math.Sin(tileAngle)
	rx := bestDX*cosA - bestDY*sinA
	ry := bestDX*sinA + bestDY*cosA
	offX := tshgHash2F(bestCol, bestLayer, salt+29) * 41.0
	offY := tshgHash2F(bestCol, bestLayer, salt+47) * 41.0

	cleave1 := tshgFBM(rx*3.5+offX, ry*9.0+offY, 3, salt+71)
	cleave2 := tshgFBM(rx*12.0+offX, ry*18.0+offY, 2, salt+113)
	// Stepped mineral cleavage ledges.
	stepCleave := math.Floor(cleave1*4.5)/4.5 + 0.35*(cleave2-0.5)
	grainEffect := (stepCleave - 0.5) * p.grainStrength

	// Normalized vertical position within diamond (0 top tip, 1 bottom exposed V-tip).
	ly := tshgClamp01(bestDY + 0.5)

	// Elevation: flat cleaved slate face tilting slightly outward toward lower V-tip.
	tileBias := (tshgHash2F(bestCol, bestLayer, salt+137) - 0.5) * 0.045
	slateH := tshgClamp01(0.40 + 0.42*ly + tileBias + grainEffect*0.05 - 0.14*(1.0-bevel))
	heightVal := tshgLerp(slateH, 0.10, gapMask)

	// Natural Welsh/Cornish diamond slate palette: cool blue-grey, charcoal-slate, subtle plum-slate.
	blueSlate := tshgRGB{0.25, 0.29, 0.34}
	darkSlate := tshgRGB{0.19, 0.21, 0.24}
	plumSlate := tshgRGB{0.29, 0.26, 0.30}
	t1 := tshgHash2F(bestCol, bestLayer, salt+173)
	t2 := tshgHash2F(bestCol, bestLayer, salt+199)
	slateCol := tshgLerpRGB(darkSlate, blueSlate, t1)
	slateCol = tshgLerpRGB(slateCol, plumSlate, t2*0.35)

	// Cleavage tonal modulation + crisp pale chamfer edge highlight (typical of dressed slate).
	slateCol = tshgScaleRGB(slateCol, 1.0+grainEffect*0.18)
	chamferHi := (1.0 - bevel) * (1.0 - gapMask) * (0.14 + 0.14*p.weathering)
	slateCol = tshgLerpRGB(slateCol, tshgRGB{0.54, 0.56, 0.59}, chamferHi)

	// Weathering: pale mineral efflorescence and faint iron-oxide flecks.
	wNoise := tshgPeriodicFBM(u, v, p.cols*6, p.effRows*6, 3, p.seed+3109)
	efflor := p.weathering * tshgSmoothstep(0.55, 0.88, wNoise) * 0.35
	slateCol = tshgLerpRGB(slateCol, tshgRGB{0.56, 0.58, 0.57}, efflor)

	seamCol := tshgRGB{0.07, 0.07, 0.08}
	albedo := tshgLerpRGB(slateCol, seamCol, gapMask)
	albedo = tshgScaleRGB(albedo, 1.0-0.44*upperShadow)

	// Roughness: natural cleaved slate with subtle mineral sheen (0.40..0.60), rougher on chamfered edges.
	sheenVar := (cleave2 - 0.5) * 0.12 * p.grainStrength
	slateRough := tshgClamp01(0.46 + 0.12*p.weathering + 0.18*(1.0-bevel) - sheenVar)
	roughness := tshgLerp(slateRough, 0.93, gapMask)
	structAO := tshgClamp01(1.0 - 0.38*upperShadow - 0.42*gapMask)

	albedo, heightVal, roughness, structAO, mossMask := tshgApplyMoss(
		p, u, v, ly, upperShadow, gapMask, albedo, heightVal, roughness, structAO, false,
	)

	return tshgSample{
		albedo:    albedo,
		height:    heightVal,
		roughness: roughness,
		structAO:  structAO,
		mossMask:  mossMask,
	}
}

// tshgApplyMoss layers seamless damp green moss and pale lichen creeping out from
// course overhang shadows and vertical joints.
func tshgApplyMoss(
	p tshgParams,
	u, v, ly, lapShadow, gapMask float64,
	albedo tshgRGB,
	heightVal, roughness, structAO float64,
	mossyPreset bool,
) (tshgRGB, float64, float64, float64, float64) {
	if p.mossAmount <= 0 {
		return albedo, heightVal, roughness, structAO, 0
	}

	effMoss := p.mossAmount
	if mossyPreset {
		effMoss = tshgClamp01(0.42 + 0.68*p.mossAmount)
	} else {
		switch p.preset {
		case TexShinglePresetAsphalt:
			effMoss *= 0.45
		case TexShinglePresetFishscale, TexShinglePresetDiamond:
			effMoss *= 0.60
		default: // cedar
			effMoss *= 0.72
		}
	}

	// Strictly periodic multi-scale organic moss patch field.
	freqX := tshgClampInt(p.cols*3, 6, 48)
	freqY := tshgClampInt(p.effRows*3, 6, 48)
	macro := tshgPeriodicFBM(u, v, freqX, freqY, 3, p.seed+4409)
	detail := tshgPeriodicFBM(u, v, freqX*4, freqY*4, 2, p.seed+5503)

	// Moss preferentially colonizes damp overhang shadow zones and vertical shingle joints.
	niche := tshgClamp01(0.75*lapShadow + 0.65*gapMask + 0.20*(1.0-ly))
	growthSignal := macro*0.62 + detail*0.23 + niche*0.58 + effMoss*0.55 - 0.92
	mossMask := tshgSmoothstep(0.0, 0.24, growthSignal) * tshgClamp01(effMoss*1.35)
	if mossMask <= 1e-4 {
		return albedo, heightVal, roughness, structAO, 0
	}

	// Rich multi-tone moss & occasional pale yellow-green lichen flecks.
	deepMoss := tshgRGB{0.14, 0.24, 0.11}
	brightMoss := tshgRGB{0.26, 0.38, 0.16}
	lichen := tshgRGB{0.52, 0.56, 0.34}
	mossCol := tshgLerpRGB(deepMoss, brightMoss, detail)
	lichenMask := tshgSmoothstep(0.70, 0.88, macro*0.5+detail*0.5) * (1.0 - lapShadow*0.5)
	mossCol = tshgLerpRGB(mossCol, lichen, lichenMask*0.65)
	// Slightly darken moss deep in shadow crevices.
	mossCol = tshgScaleRGB(mossCol, 1.0-0.25*lapShadow)

	outAlbedo := tshgLerpRGB(albedo, mossCol, mossMask)
	// Velvety raised micro-clump height where moss grows.
	outHeight := tshgClamp01(heightVal + mossMask*(0.045+0.055*detail))
	// Damp moss has soft matte-velvet roughness (~0.74..0.86).
	mossRough := 0.74 + 0.12*(1.0-detail)
	outRough := tshgLerp(roughness, mossRough, mossMask)
	// Moss slightly softens hard crevice AO but stays shaded in overhang pockets.
	outAO := tshgLerp(structAO, tshgClamp01(structAO*0.92+0.05), mossMask*0.4)

	return outAlbedo, outHeight, outRough, outAO, mossMask
}

// --- Deterministic periodic & local noise helpers ---

func tshgHash2U64(x, y int, seed int64) uint64 {
	ux := uint64(int64(x)) * 0x9e3779b97f4a7c15
	uy := uint64(int64(y)) * 0xbf58476d1ce4e5b9
	us := uint64(seed) * 0x94d049bb133111eb
	h := ux ^ (uy + 0x517cc1b727220a95) ^ (us + 0x2545f4914f6cdd1d)
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}

func tshgHash2F(x, y int, seed int64) float64 {
	// Top 53 bits mapped cleanly to [0, 1).
	return float64(tshgHash2U64(x, y, seed)>>11) * (1.0 / (1 << 53))
}

func tshgValueNoise(x, y float64, seed int64) float64 {
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)
	ux := fx * fx * (3.0 - 2.0*fx)
	uy := fy * fy * (3.0 - 2.0*fy)

	n00 := tshgHash2F(ix, iy, seed)
	n10 := tshgHash2F(ix+1, iy, seed)
	n01 := tshgHash2F(ix, iy+1, seed)
	n11 := tshgHash2F(ix+1, iy+1, seed)

	nx0 := n00 + (n10-n00)*ux
	nx1 := n01 + (n11-n01)*ux
	return nx0 + (nx1-nx0)*uy
}

func tshgFBM(x, y float64, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	freq := 1.0
	for i := range octaves {
		sum += amp * tshgValueNoise(x*freq, y*freq, seed+int64(i)*131)
		norm += amp
		amp *= 0.5
		freq *= 2.0
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tshgPeriodicValueNoise(u, v float64, freqX, freqY int, seed int64) float64 {
	if freqX < 1 {
		freqX = 1
	}
	if freqY < 1 {
		freqY = 1
	}
	x := u * float64(freqX)
	y := v * float64(freqY)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)
	ux := fx * fx * (3.0 - 2.0*fx)
	uy := fy * fy * (3.0 - 2.0*fy)

	x0 := tshgMod(ix, freqX)
	x1 := tshgMod(ix+1, freqX)
	y0 := tshgMod(iy, freqY)
	y1 := tshgMod(iy+1, freqY)

	n00 := tshgHash2F(x0, y0, seed)
	n10 := tshgHash2F(x1, y0, seed)
	n01 := tshgHash2F(x0, y1, seed)
	n11 := tshgHash2F(x1, y1, seed)

	nx0 := n00 + (n10-n00)*ux
	nx1 := n01 + (n11-n01)*ux
	return nx0 + (nx1-nx0)*uy
}

func tshgPeriodicFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	fx := freqX
	fy := freqY
	for i := range octaves {
		sum += amp * tshgPeriodicValueNoise(u, v, fx, fy, seed+int64(i)*193)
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

// --- Math, color, and metric helpers ---

func tshgMod(a, m int) int {
	if m <= 0 {
		return 0
	}
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tshgClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tshgClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tshgLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tshgLerpRGB(a, b tshgRGB, t float64) tshgRGB {
	return tshgRGB{
		r: tshgClamp01(a.r + (b.r-a.r)*t),
		g: tshgClamp01(a.g + (b.g-a.g)*t),
		b: tshgClamp01(a.b + (b.b-a.b)*t),
	}
}

func tshgScaleRGB(c tshgRGB, s float64) tshgRGB {
	return tshgRGB{
		r: tshgClamp01(c.r * s),
		g: tshgClamp01(c.g * s),
		b: tshgClamp01(c.b * s),
	}
}

func tshgSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tshgClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tshgQuantizeU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(math.Round(v * 255.0))
}

func tshgRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

func tshgMeanLuma(img *image.NRGBA) float64 {
	if img == nil {
		return 0
	}
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	if w == 0 || h == 0 {
		return 0
	}
	sum := 0.0
	for y := range h {
		for x := range w {
			o := y*img.Stride + x*4
			r := float64(img.Pix[o+0]) / 255.0
			g := float64(img.Pix[o+1]) / 255.0
			b := float64(img.Pix[o+2]) / 255.0
			sum += 0.2126*r + 0.7152*g + 0.0722*b
		}
	}
	return sum / float64(w*h)
}

// tshgSeamMAE measures normalized mean absolute RGB difference across opposite tile borders.
func tshgSeamMAE(img *image.NRGBA) (hSeam, vSeam float64) {
	if img == nil {
		return 0, 0
	}
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}
	hDiff := 0.0
	for y := range h {
		oL := y * img.Stride
		oR := y*img.Stride + (w-1)*4
		for c := range 3 {
			hDiff += math.Abs(float64(img.Pix[oL+c])-float64(img.Pix[oR+c])) / 255.0
		}
	}
	hSeam = hDiff / float64(h*3)

	vDiff := 0.0
	for x := range w {
		oT := x * 4
		oB := (h-1)*img.Stride + x*4
		for c := range 3 {
			vDiff += math.Abs(float64(img.Pix[oT+c])-float64(img.Pix[oB+c])) / 255.0
		}
	}
	vSeam = vDiff / float64(w*3)
	return hSeam, vSeam
}
