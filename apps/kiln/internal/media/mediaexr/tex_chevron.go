package mediaexr

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// TexChevronPreset names a procedural seamless chevron PBR material preset.
type TexChevronPreset string

const (
	TexChevronParquet TexChevronPreset = "parquet"
	TexChevronSafety  TexChevronPreset = "safety"
	TexChevronMarble  TexChevronPreset = "marble"
	TexChevronFabric  TexChevronPreset = "fabric"
	TexChevronSciFi   TexChevronPreset = "scifi"
)

// TexChevronMode names the primary output PBR channel rendered by texchevron.
type TexChevronMode string

const (
	TexChevronAlbedo    TexChevronMode = "albedo"
	TexChevronNormal    TexChevronMode = "normal"
	TexChevronRoughness TexChevronMode = "roughness"
	TexChevronHeight    TexChevronMode = "height"
	TexChevronAO        TexChevronMode = "ao"
)

const (
	DefaultTexChevronWidth      = 512
	DefaultTexChevronHeight     = 512
	MinTexChevronDim            = 16
	MaxTexChevronDim            = 4096
	DefaultTexChevronPreset     = TexChevronParquet
	DefaultTexChevronMode       = TexChevronAlbedo
	DefaultTexChevronCols       = 4
	MinTexChevronCols           = 1
	MaxTexChevronCols           = 32
	DefaultTexChevronRows       = 8
	MinTexChevronRows           = 1
	MaxTexChevronRows           = 64
	DefaultTexChevronAngle      = 45.0
	MinTexChevronAngle          = 15.0
	MaxTexChevronAngle          = 75.0
	DefaultTexChevronBevelWidth = 0.04
	MinTexChevronBevelWidth     = 0.0
	MaxTexChevronBevelWidth     = 0.25
	DefaultTexChevronWear       = 0.25
	MinTexChevronWear           = 0.0
	MaxTexChevronWear           = 1.0
	DefaultTexChevronSeed       = int64(1)
)

// ListTexChevronPresets returns all supported chevron presets in canonical order.
func ListTexChevronPresets() []string {
	return []string{
		string(TexChevronParquet),
		string(TexChevronSafety),
		string(TexChevronMarble),
		string(TexChevronFabric),
		string(TexChevronSciFi),
	}
}

// ParseTexChevronPreset validates and normalizes a chevron preset name.
func ParseTexChevronPreset(raw string) (TexChevronPreset, error) {
	p := TexChevronPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexChevronParquet, TexChevronSafety, TexChevronMarble, TexChevronFabric, TexChevronSciFi:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex chevron preset %q (want %s)", raw, strings.Join(ListTexChevronPresets(), ", "))
	}
}

// ListTexChevronModes returns all supported chevron PBR output modes in canonical order.
func ListTexChevronModes() []string {
	return []string{
		string(TexChevronAlbedo),
		string(TexChevronNormal),
		string(TexChevronRoughness),
		string(TexChevronHeight),
		string(TexChevronAO),
	}
}

// ParseTexChevronMode validates and normalizes a chevron output mode name.
func ParseTexChevronMode(raw string) (TexChevronMode, error) {
	m := TexChevronMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexChevronAlbedo, TexChevronNormal, TexChevronRoughness, TexChevronHeight, TexChevronAO:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex chevron mode %q (want %s)", raw, strings.Join(ListTexChevronModes(), ", "))
	}
}

// TexChevronOptions configures procedural seamless chevron PBR texture synthesis.
type TexChevronOptions struct {
	Width        int
	Height       int
	Preset       TexChevronPreset
	Mode         TexChevronMode
	Cols         int
	Rows         int
	Angle        float64
	BevelWidth   float64
	Wear         float64
	Seed         int64
	OutNormal    string
	OutRoughness string
	OutHeight    string
	OutAO        string
}

// DefaultTexChevronOptions returns TexChevronOptions populated with defaults.
func DefaultTexChevronOptions() TexChevronOptions {
	return TexChevronOptions{
		Width:      DefaultTexChevronWidth,
		Height:     DefaultTexChevronHeight,
		Preset:     DefaultTexChevronPreset,
		Mode:       DefaultTexChevronMode,
		Cols:       DefaultTexChevronCols,
		Rows:       DefaultTexChevronRows,
		Angle:      DefaultTexChevronAngle,
		BevelWidth: DefaultTexChevronBevelWidth,
		Wear:       DefaultTexChevronWear,
		Seed:       DefaultTexChevronSeed,
	}
}

// TexChevronOutputs holds all five synthesized seamless PBR maps and the selected primary map.
type TexChevronOutputs struct {
	Primary   *image.NRGBA
	Albedo    *image.NRGBA
	Normal    *image.NRGBA
	Roughness *image.NRGBA
	Height    *image.NRGBA
	AO        *image.NRGBA
}

// MapForMode returns the synthesized map corresponding to mode.
func (o TexChevronOutputs) MapForMode(mode TexChevronMode) *image.NRGBA {
	switch mode {
	case TexChevronNormal:
		return o.Normal
	case TexChevronRoughness:
		return o.Roughness
	case TexChevronHeight:
		return o.Height
	case TexChevronAO:
		return o.AO
	default:
		return o.Albedo
	}
}

// TexChevronReport summarizes a synthesized chevron PBR texture or map set.
type TexChevronReport struct {
	Output          string  `json:"output,omitempty"`
	NormalOutput    string  `json:"normalOutput,omitempty"`
	RoughnessOutput string  `json:"roughnessOutput,omitempty"`
	HeightOutput    string  `json:"heightOutput,omitempty"`
	AOOutput        string  `json:"aoOutput,omitempty"`
	Width           int     `json:"width"`
	Height          int     `json:"height"`
	Preset          string  `json:"preset"`
	Mode            string  `json:"mode"`
	Cols            int     `json:"cols"`
	Rows            int     `json:"rows"`
	Angle           float64 `json:"angle"`
	BevelWidth      float64 `json:"bevelWidth"`
	Wear            float64 `json:"wear"`
	Seed            int64   `json:"seed"`
	SeamCoverage    float64 `json:"seamCoverage"`
	MeanHeight      float64 `json:"meanHeight"`
	MeanRoughness   float64 `json:"meanRoughness"`
	MeanAO          float64 `json:"meanAO"`
	MeanLuminance   float64 `json:"meanLuminance"`
	ContrastStdDev  float64 `json:"contrastStdDev"`
}

type tchvParams struct {
	width      int
	height     int
	preset     TexChevronPreset
	mode       TexChevronMode
	cols       int
	rows       int
	angle      float64
	angleRad   float64
	tanAngle   float64
	cosAngle   float64
	slope      float64
	refScale   float64
	bevelWidth float64
	wear       float64
	seed       int64
}

type tchvCell struct {
	halfCol    int     // 0 .. 2*cols-1
	pairCol    int     // 0 .. cols-1
	side       int     // 0 = left half-column, 1 = right half-column
	row        int     // 0 .. rows-1
	along      float64 // 0 .. 1 along plank length between V-spines
	across     float64 // 0 .. 1 across plank width
	spineDist  float64 // normalized distance to vertical V-spine seam
	slantDist  float64 // normalized distance to slanted strip seam
	edgeDist   float64 // min(spineDist, slantDist)
	plankHash  uint64
	plankHash2 uint64
}

type tchvSample struct {
	albedo    [3]float64
	height    float64
	roughness float64
	ao        float64
	seam      float64
}

// GenerateTexChevron synthesizes a single seamless chevron texture for opts.Mode.
func GenerateTexChevron(opts TexChevronOptions) (*image.NRGBA, TexChevronReport, error) {
	out, report, err := GenerateTexChevronSet(opts)
	if err != nil {
		return nil, TexChevronReport{}, err
	}
	return out.Primary, report, nil
}

// GenerateTexChevronSet synthesizes all five seamless PBR maps (albedo, normal, roughness, height, AO)
// in one deterministic pass.
func GenerateTexChevronSet(opts TexChevronOptions) (TexChevronOutputs, TexChevronReport, error) {
	p, err := tchvResolveParams(opts)
	if err != nil {
		return TexChevronOutputs{}, TexChevronReport{}, err
	}

	rect := image.Rect(0, 0, p.width, p.height)
	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)

	total := p.width * p.height
	heightField := make([]float64, total)
	baseAOField := make([]float64, total)

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	var seamSum, heightSum, roughSum float64
	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowIdx := y * p.width
		rowOff := y * albedoImg.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := tchvEvalPixel(p, u, v)

			idx := rowIdx + x
			heightField[idx] = s.height
			baseAOField[idx] = s.ao

			seamSum += s.seam
			heightSum += s.height
			roughSum += s.roughness

			o := rowOff + x*4
			albedoImg.Pix[o+0] = tchvQuantizeU8(s.albedo[0])
			albedoImg.Pix[o+1] = tchvQuantizeU8(s.albedo[1])
			albedoImg.Pix[o+2] = tchvQuantizeU8(s.albedo[2])
			albedoImg.Pix[o+3] = 255

			hv := tchvQuantizeU8(s.height)
			heightImg.Pix[o+0] = hv
			heightImg.Pix[o+1] = hv
			heightImg.Pix[o+2] = hv
			heightImg.Pix[o+3] = 255

			rv := tchvQuantizeU8(s.roughness)
			roughImg.Pix[o+0] = rv
			roughImg.Pix[o+1] = rv
			roughImg.Pix[o+2] = rv
			roughImg.Pix[o+3] = 255
		}
	}

	// Pass 2: derive strictly periodic tangent-space normal map and cavity-enhanced AO map from heightField.
	normalStrength := tchvNormalStrength(p.preset, p.width, p.height)
	aoSum := tchvBuildNormalAndAO(p, heightField, baseAOField, normalStrength, normalImg, aoImg)

	outputs := TexChevronOutputs{
		Albedo:    albedoImg,
		Normal:    normalImg,
		Roughness: roughImg,
		Height:    heightImg,
		AO:        aoImg,
	}
	outputs.Primary = outputs.MapForMode(p.mode)

	// Measure luminance and contrast statistics on the selected primary output map.
	var lumaSum, lumaSqSum float64
	prim := outputs.Primary
	for y := range p.height {
		rowOff := y * prim.Stride
		for x := range p.width {
			o := rowOff + x*4
			luma := (0.2126*float64(prim.Pix[o+0]) + 0.7152*float64(prim.Pix[o+1]) + 0.0722*float64(prim.Pix[o+2])) / 255.0
			lumaSum += luma
			lumaSqSum += luma * luma
		}
	}

	n := float64(total)
	meanLuma := lumaSum / n
	variance := math.Max(0, lumaSqSum/n-meanLuma*meanLuma)

	report := TexChevronReport{
		Width:          p.width,
		Height:         p.height,
		Preset:         string(p.preset),
		Mode:           string(p.mode),
		Cols:           p.cols,
		Rows:           p.rows,
		Angle:          tchvRound6(p.angle),
		BevelWidth:     tchvRound6(p.bevelWidth),
		Wear:           tchvRound6(p.wear),
		Seed:           p.seed,
		SeamCoverage:   tchvRound6(seamSum / n),
		MeanHeight:     tchvRound6(heightSum / n),
		MeanRoughness:  tchvRound6(roughSum / n),
		MeanAO:         tchvRound6(aoSum / n),
		MeanLuminance:  tchvRound6(meanLuma),
		ContrastStdDev: tchvRound6(math.Sqrt(variance)),
	}
	return outputs, report, nil
}

// GenerateTexChevronFile synthesizes chevron PBR textures and writes the primary map plus any
// optional companion maps configured via opts.OutNormal, opts.OutRoughness, opts.OutHeight, opts.OutAO.
func GenerateTexChevronFile(outPath string, opts TexChevronOptions) (TexChevronReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexChevronReport{}, fmt.Errorf("media: output path is required")
	}
	outputs, report, err := GenerateTexChevronSet(opts)
	if err != nil {
		return TexChevronReport{}, err
	}
	if err := tchvWritePNGPath(outPath, outputs.Primary); err != nil {
		return TexChevronReport{}, err
	}
	report.Output = outPath

	if strings.TrimSpace(opts.OutNormal) != "" {
		if err := tchvWritePNGPath(opts.OutNormal, outputs.Normal); err != nil {
			return TexChevronReport{}, err
		}
		report.NormalOutput = opts.OutNormal
	}
	if strings.TrimSpace(opts.OutRoughness) != "" {
		if err := tchvWritePNGPath(opts.OutRoughness, outputs.Roughness); err != nil {
			return TexChevronReport{}, err
		}
		report.RoughnessOutput = opts.OutRoughness
	}
	if strings.TrimSpace(opts.OutHeight) != "" {
		if err := tchvWritePNGPath(opts.OutHeight, outputs.Height); err != nil {
			return TexChevronReport{}, err
		}
		report.HeightOutput = opts.OutHeight
	}
	if strings.TrimSpace(opts.OutAO) != "" {
		if err := tchvWritePNGPath(opts.OutAO, outputs.AO); err != nil {
			return TexChevronReport{}, err
		}
		report.AOOutput = opts.OutAO
	}
	return report, nil
}

func tchvWritePNGPath(path string, img image.Image) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return WritePNG(path, img)
}

func tchvResolveParams(opts TexChevronOptions) (tchvParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexChevronWidth
	}
	if w < MinTexChevronDim || w > MaxTexChevronDim {
		return tchvParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexChevronDim, MaxTexChevronDim, w)
	}
	h := opts.Height
	if h == 0 {
		h = DefaultTexChevronHeight
	}
	if h < MinTexChevronDim || h > MaxTexChevronDim {
		return tchvParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexChevronDim, MaxTexChevronDim, h)
	}

	preset := opts.Preset
	if preset == "" {
		preset = DefaultTexChevronPreset
	}
	preset, err := ParseTexChevronPreset(string(preset))
	if err != nil {
		return tchvParams{}, err
	}

	mode := opts.Mode
	if mode == "" {
		mode = DefaultTexChevronMode
	}
	mode, err = ParseTexChevronMode(string(mode))
	if err != nil {
		return tchvParams{}, err
	}

	cols := opts.Cols
	if cols == 0 {
		cols = DefaultTexChevronCols
	}
	if cols < MinTexChevronCols || cols > MaxTexChevronCols {
		return tchvParams{}, fmt.Errorf("media: cols must be between %d and %d, got %d", MinTexChevronCols, MaxTexChevronCols, cols)
	}

	rows := opts.Rows
	if rows == 0 {
		rows = DefaultTexChevronRows
	}
	if rows < MinTexChevronRows || rows > MaxTexChevronRows {
		return tchvParams{}, fmt.Errorf("media: rows must be between %d and %d, got %d", MinTexChevronRows, MaxTexChevronRows, rows)
	}

	angle := opts.Angle
	if angle == 0 {
		angle = DefaultTexChevronAngle
	}
	if math.IsNaN(angle) || math.IsInf(angle, 0) || angle < MinTexChevronAngle || angle > MaxTexChevronAngle {
		return tchvParams{}, fmt.Errorf("media: angle must be between %g and %g, got %v", MinTexChevronAngle, MaxTexChevronAngle, angle)
	}

	bevelWidth := opts.BevelWidth
	if math.IsNaN(bevelWidth) || math.IsInf(bevelWidth, 0) || bevelWidth < MinTexChevronBevelWidth || bevelWidth > MaxTexChevronBevelWidth {
		return tchvParams{}, fmt.Errorf("media: bevelWidth must be between %g and %g, got %v", MinTexChevronBevelWidth, MaxTexChevronBevelWidth, bevelWidth)
	}

	wear := opts.Wear
	if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < MinTexChevronWear || wear > MaxTexChevronWear {
		return tchvParams{}, fmt.Errorf("media: wear must be between %g and %g, got %v", MinTexChevronWear, MaxTexChevronWear, wear)
	}

	angleRad := angle * math.Pi / 180.0
	tanAngle := math.Tan(angleRad)
	cosAngle := math.Cos(angleRad)
	halfColWidth := 1.0 / float64(2*cols)
	stripThickness := cosAngle / float64(rows)
	refScale := math.Min(halfColWidth, stripThickness)
	if refScale < 1e-6 {
		refScale = 1e-6
	}
	slope := float64(rows) * tanAngle * halfColWidth

	return tchvParams{
		width:      w,
		height:     h,
		preset:     preset,
		mode:       mode,
		cols:       cols,
		rows:       rows,
		angle:      angle,
		angleRad:   angleRad,
		tanAngle:   tanAngle,
		cosAngle:   cosAngle,
		slope:      slope,
		refScale:   refScale,
		bevelWidth: bevelWidth,
		wear:       wear,
		seed:       opts.Seed,
	}, nil
}

// tchvEvalCell maps periodic UV coordinates in [0,1)^2 into a strictly seamless chevron plank cell.
func tchvEvalCell(p tchvParams, u, v float64) tchvCell {
	// Offset by a quarter pair so u=0/u=1 cuts through plank interiors rather than a vertical V-spine seam.
	xc := u*float64(p.cols) + 0.25
	pairIdxF := math.Floor(xc)
	fx := xc - pairIdxF
	pairCol := tchvMod(int(pairIdxF), p.cols)

	var side int
	var halfCol int
	var s float64
	if fx < 0.5 {
		side = 0
		halfCol = pairCol * 2
		s = fx * 2.0
	} else {
		side = 1
		halfCol = pairCol*2 + 1
		s = (1.0 - fx) * 2.0
	}

	// Triangle wave s(u) is strictly periodic in U with s(0) = s(1) = 0, so
	// ys(u, v) = v*rows + s(u)*slope wraps seamlessly in both U and V for any angle, cols, rows.
	ys := v*float64(p.rows) + s*p.slope
	rowIdxF := math.Floor(ys)
	fy := ys - rowIdxF
	row := tchvMod(int(rowIdxF), p.rows)

	// Convert distances to both seam families into normalized strip-reference units.
	duSpine := math.Min(s, 1.0-s) / float64(2*p.cols)
	dvSlant := math.Min(fy, 1.0-fy) * p.cosAngle / float64(p.rows)
	spineDist := duSpine / p.refScale
	slantDist := dvSlant / p.refScale
	edgeDist := math.Min(spineDist, slantDist)

	return tchvCell{
		halfCol:    halfCol,
		pairCol:    pairCol,
		side:       side,
		row:        row,
		along:      s,
		across:     fy,
		spineDist:  spineDist,
		slantDist:  slantDist,
		edgeDist:   edgeDist,
		plankHash:  tchvHash2D(halfCol, row, p.seed+17),
		plankHash2: tchvHash2D(halfCol+1031, row+2053, p.seed+73),
	}
}

func tchvEvalPixel(p tchvParams, u, v float64) tchvSample {
	cell := tchvEvalCell(p, u, v)
	switch p.preset {
	case TexChevronSafety:
		return tchvEvalSafety(p, u, v, cell)
	case TexChevronMarble:
		return tchvEvalMarble(p, u, v, cell)
	case TexChevronFabric:
		return tchvEvalFabric(p, u, v, cell)
	case TexChevronSciFi:
		return tchvEvalSciFi(p, u, v, cell)
	default:
		return tchvEvalParquet(p, u, v, cell)
	}
}

// tchvEvalParquet synthesizes mitered French chevron warm oak wood planks with per-plank aligned grain.
func tchvEvalParquet(p tchvParams, u, v float64, c tchvCell) tchvSample {
	grooveHalf := 0.22 * p.bevelWidth
	bevelEnd := math.Max(grooveHalf+0.008, p.bevelWidth*2.1)
	bevelProfile := tchvSmoothstep(grooveHalf, bevelEnd, c.edgeDist)
	seamMask := 1.0 - tchvSmoothstep(grooveHalf, grooveHalf+math.Max(0.012, p.bevelWidth*0.65), c.edgeDist)

	// Per-plank deterministic offsets for grain direction, tone, and subtle installation lippage.
	toneRand := tchvHashFloat(c.plankHash)
	grainShiftU := tchvHashFloat(c.plankHash2) * 37.0
	grainShiftV := tchvHashFloat(tchvSplitMix64(c.plankHash^0x9e3779b9)) * 29.0
	lippage := (tchvHashFloat(tchvSplitMix64(c.plankHash2^0x517cc1b7)) - 0.5) * 0.065

	// Wood grain coordinates aligned cleanly along each plank's length (c.along) and width (c.across).
	gu := c.along*2.6 + grainShiftU
	gv := c.across*8.5 + grainShiftV
	warp := tchvValueFBM(gu*0.65, gv*0.35, 3, p.seed+101) - 0.5
	ringCoord := gv*1.15 + warp*2.8 + 0.42*math.Sin(gu*1.7+toneRand*6.28)
	ringWave := 0.5 + 0.5*math.Sin(ringCoord*math.Pi*2.0)
	ringSharp := math.Pow(ringWave, 0.72)

	// Fine oak pores & fibrous streaks stretched along the plank axis.
	fibers := tchvValueFBM(gu*1.8, gv*9.0, 3, p.seed+131)
	pores := tchvValueNoise(gu*6.0, gv*26.0, p.seed+157)
	medullary := math.Pow(tchvClamp01(tchvValueNoise(gu*18.0, gv*2.2, p.seed+179)), 3.0)

	// Subtle global periodic wear & traffic scuffs across the floor.
	wearPatch := tchvPeriodicFBM(u, v, 4, 4, 3, p.seed+193)
	scuff := tchvSmoothstep(0.54, 0.86, wearPatch) * p.wear
	edgeWear := (1.0 - bevelProfile) * (1.0 - seamMask) * p.wear * 0.75

	// Parisian warm oak palette: honey oak, amber oak, and toasted oak per-plank variation.
	honeyOak := [3]float64{0.78, 0.59, 0.36}
	amberOak := [3]float64{0.62, 0.43, 0.23}
	darkOak := [3]float64{0.44, 0.28, 0.14}
	plankBase := tchvMixRGB(amberOak, honeyOak, toneRand)
	if toneRand < 0.25 {
		plankBase = tchvMixRGB(darkOak, plankBase, toneRand/0.25)
	}

	// Modulate plank base with growth rings, fibers, pores, and warm medullary sheen.
	woodCol := tchvMixRGB(tchvScaleScalarRGB(plankBase, 0.76), tchvScaleScalarRGB(plankBase, 1.12), ringSharp)
	woodCol = tchvScaleScalarRGB(woodCol, 0.92+0.14*fibers-0.08*(1.0-pores))
	woodCol = tchvMixRGB(woodCol, [3]float64{0.86, 0.73, 0.52}, medullary*0.14)

	// Apply lightened scuff wear and worn bevel edges.
	wornOak := [3]float64{0.79, 0.67, 0.49}
	woodCol = tchvMixRGB(woodCol, wornOak, tchvClamp01(scuff*0.32+edgeWear*0.38))

	// Deep miter V-groove shadow color.
	seamCol := [3]float64{0.13, 0.08, 0.045}
	albedo := tchvMixRGB(seamCol, woodCol, 1.0-seamMask)
	albedo = tchvScaleScalarRGB(albedo, 0.84+0.16*bevelProfile)

	// Height: elevated beveled plank with subtle lippage and fine pore relief, dropping into crisp V-seam.
	plankH := 0.74 + lippage + 0.035*(ringSharp-0.5) + 0.025*(fibers-0.5) - 0.03*(1.0-pores)
	grooveH := 0.12 + 0.03*fibers
	height := tchvClamp01(tchvMix(grooveH, plankH, bevelProfile))

	// Satin varnish roughness (~0.32-0.44 on face, rougher in pores, scuffs, and deep seams).
	faceRough := 0.31 + 0.07*(1.0-toneRand) + 0.08*(1.0-pores) + 0.18*scuff + 0.14*edgeWear
	roughness := tchvClamp01(tchvMix(0.86, faceRough, bevelProfile))

	// Local AO darkens the V-seam and miter bevel transition.
	ao := tchvClamp01(0.32 + 0.68*bevelProfile - 0.08*(1.0-pores)*bevelProfile)

	return tchvSample{
		albedo:    tchvClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
		seam:      seamMask,
	}
}

// tchvEvalSafety synthesizes scuffed industrial yellow-and-black painted steel chevron warning striping.
func tchvEvalSafety(p tchvParams, u, v float64, c tchvCell) tchvSample {
	// Alternating yellow and black chevron bands across rows.
	isYellow := (c.row % 2) == 0

	// Subtle recessed panel joint along the V-spine and crisp painted stripe boundary along slanted seams.
	panelGroove := 0.25 * p.bevelWidth
	panelBevelEnd := math.Max(panelGroove+0.008, p.bevelWidth*1.6)
	panelBevel := tchvSmoothstep(panelGroove, panelBevelEnd, c.spineDist)
	seamMask := 1.0 - tchvSmoothstep(panelGroove, panelGroove+math.Max(0.010, p.bevelWidth*0.6), c.spineDist)

	// Subtle paint ridge across the stripe transition.
	stripeBlend := tchvSmoothstep(0.0, math.Max(0.006, p.bevelWidth*0.35), c.slantDist)

	// Periodic steel surface texture, paint chips, scratches, and industrial grime.
	chipField := tchvPeriodicFBM(u, v, 8, 8, 4, p.seed+211)
	fineChip := tchvPeriodicFBM(u, v, 24, 24, 3, p.seed+223)
	scratches := tchvPeriodicRidgedFBM(u*1.0+0.15*v, v, 14, 14, 3, p.seed+239)
	grimeField := tchvPeriodicFBM(u, v, 5, 5, 3, p.seed+251)
	steelGrain := tchvPeriodicFBM(u, v, 32, 32, 3, p.seed+263)

	// Paint chipping concentrates at panel seams and high-wear zones.
	edgeBias := (1.0 - panelBevel) * 0.35
	chipSignal := chipField*0.62 + fineChip*0.38 + edgeBias
	chipThresh := 1.0 - 0.52*p.wear
	chipMask := tchvSmoothstep(chipThresh-0.06, chipThresh+0.04, chipSignal) * tchvSmoothstep(0.0, 0.12, p.wear)
	scratchMask := tchvSmoothstep(0.80-0.28*p.wear, 0.94-0.18*p.wear, scratches) * p.wear
	bareMetal := tchvClamp01(math.Max(chipMask, scratchMask*0.85))

	grime := tchvSmoothstep(0.45, 0.85, grimeField) * (0.18 + 0.62*p.wear)

	// Safety yellow vs matte industrial black paint.
	safetyYellow := [3]float64{0.91, 0.70, 0.08}
	safetyBlack := [3]float64{0.11, 0.12, 0.135}
	paintCol := safetyBlack
	if isYellow {
		paintCol = safetyYellow
	}
	// Soft anti-aliased edge at stripe boundary.
	otherCol := safetyYellow
	if isYellow {
		otherCol = safetyBlack
	}
	paintCol = tchvMixRGB(tchvMixRGB(paintCol, otherCol, 0.5), paintCol, stripeBlend)
	paintCol = tchvScaleScalarRGB(paintCol, 0.93+0.10*steelGrain)

	// Exposed bare cold-rolled steel & rust-tinted chip halo.
	bareSteel := [3]float64{0.46 + 0.14*steelGrain, 0.48 + 0.14*steelGrain, 0.51 + 0.14*steelGrain}
	rustHalo := [3]float64{0.42, 0.24, 0.14}
	haloMask := tchvClamp01(tchvSmoothstep(chipThresh-0.12, chipThresh-0.02, chipSignal)*(1.0-chipMask)) * p.wear * 0.65

	albedo := tchvMixRGB(paintCol, rustHalo, haloMask)
	albedo = tchvMixRGB(albedo, bareSteel, bareMetal)

	// Oil and industrial soot grime.
	grimeCol := [3]float64{0.14, 0.12, 0.10}
	albedo = tchvMixRGB(albedo, grimeCol, grime*0.48)
	albedo = tchvScaleScalarRGB(albedo, 0.35+0.65*panelBevel)

	// Height: painted steel plate with paint-film step at chip boundaries and recessed V-spine panel seam.
	paintThickness := 0.075 * (1.0 - bareMetal)
	plateH := 0.68 + paintThickness + 0.04*(steelGrain-0.5) - 0.03*scratchMask
	grooveH := 0.16 + 0.04*steelGrain
	height := tchvClamp01(tchvMix(grooveH, plateH, panelBevel))

	// Roughness: semi-gloss enamel paint, smoother bare steel scratches, rough matte grime/rust.
	paintRough := 0.42
	if !isYellow {
		paintRough = 0.50
	}
	rough := tchvMix(paintRough, 0.30+0.08*steelGrain, bareMetal)
	rough = tchvMix(rough, 0.85, tchvClamp01(grime*0.75+haloMask*0.6))
	rough = tchvMix(0.88, rough, panelBevel)
	roughness := tchvClamp01(rough)

	ao := tchvClamp01(0.38 + 0.62*panelBevel - 0.14*grime - 0.10*bareMetal*(1.0-chipMask))

	return tchvSample{
		albedo:    tchvClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
		seam:      seamMask,
	}
}

// tchvEvalMarble synthesizes luxury Carrara white and charcoal veined marble chevron wall tiles.
func tchvEvalMarble(p tchvParams, u, v float64, c tchvCell) tchvSample {
	groutHalf := 0.28 * p.bevelWidth
	bevelEnd := math.Max(groutHalf+0.010, p.bevelWidth*2.0)
	tileBevel := tchvSmoothstep(groutHalf, bevelEnd, c.edgeDist)
	seamMask := 1.0 - tchvSmoothstep(groutHalf, groutHalf+math.Max(0.012, p.bevelWidth*0.70), c.edgeDist)

	// Alternate Carrara white and charcoal marble tiles in a refined luxury pattern (mostly Carrara with charcoal accents).
	isCharcoal := ((c.row + c.side) % 3) == 0

	// Per-tile deterministic vein domain offset so mineral veins break naturally at grout lines.
	offU := tchvHashFloat(c.plankHash) * 43.0
	offV := tchvHashFloat(c.plankHash2) * 37.0
	toneVar := (tchvHashFloat(tchvSplitMix64(c.plankHash^0xa5a5a5a5)) - 0.5) * 0.05
	lippage := (tchvHashFloat(tchvSplitMix64(c.plankHash2^0x3c6ef372)) - 0.5) * 0.03

	mu := c.along*2.2 + offU
	mv := c.across*2.2 + offV
	q1 := tchvValueFBM(mu*1.4, mv*1.4, 4, p.seed+307)
	q2 := tchvValueFBM(mu*2.8+q1*2.4, mv*2.8-q1*1.9, 3, p.seed+317)

	// Primary dramatic calcite/mineral veins via ridged sine turbulence.
	veinCoord := (mu*1.1 + mv*0.75) + 2.6*(q1-0.5) + 1.1*(q2-0.5)
	primaryVein := 1.0 - math.Abs(math.Sin(veinCoord*math.Pi))
	primaryVein = math.Pow(tchvClamp01(primaryVein), 7.5)

	// Secondary delicate wispy veins.
	secCoord := (mu*2.3 - mv*1.8) + 3.2*(q2-0.5)
	secVein := math.Pow(tchvClamp01(1.0-math.Abs(math.Sin(secCoord*math.Pi))), 11.0)

	// Subtle crystalline mineral micro-grain & wear etching.
	microGrain := tchvPeriodicFBM(u, v, 28, 28, 3, p.seed+331)
	patina := tchvPeriodicFBM(u, v, 6, 6, 3, p.seed+347) * p.wear

	var tileCol [3]float64
	if isCharcoal {
		// Nero Marquina / deep charcoal marble with crisp warm-white calcite veins.
		base := [3]float64{0.18 + toneVar, 0.195 + toneVar, 0.215 + toneVar}
		smoke := [3]float64{0.27, 0.29, 0.31}
		calcite := [3]float64{0.84, 0.81, 0.76}
		tileCol = tchvMixRGB(base, smoke, q1*0.45)
		tileCol = tchvMixRGB(tileCol, calcite, tchvClamp01(primaryVein*0.72+secVein*0.45))
	} else {
		// Carrara white marble with cool smoky-gray veining.
		base := [3]float64{0.92 + toneVar, 0.91 + toneVar, 0.89 + toneVar}
		cloud := [3]float64{0.82, 0.83, 0.85}
		veinCol := [3]float64{0.44, 0.46, 0.50}
		tileCol = tchvMixRGB(base, cloud, q1*0.42)
		tileCol = tchvMixRGB(tileCol, veinCol, tchvClamp01(primaryVein*0.62+secVein*0.36))
	}
	tileCol = tchvScaleScalarRGB(tileCol, 0.97+0.05*microGrain-0.05*patina)

	// Fine mortar grout lines.
	groutCol := [3]float64{0.58 - 0.18*p.wear, 0.57 - 0.18*p.wear, 0.54 - 0.17*p.wear}
	groutCol = tchvScaleScalarRGB(groutCol, 0.88+0.20*microGrain)

	albedo := tchvMixRGB(groutCol, tileCol, 1.0-seamMask)
	albedo = tchvScaleScalarRGB(albedo, 0.90+0.10*tileBevel)

	// Height: smooth polished tile face with tiny vein relief, beveled down to recessed mortar grout.
	tileH := 0.80 + lippage - 0.025*primaryVein + 0.015*(microGrain-0.5)
	groutH := 0.18 + 0.04*(microGrain-0.5)
	height := tchvClamp01(tchvMix(groutH, tileH, tileBevel))

	// Roughness: polished marble (~0.15-0.25, softened by wear), rough sandy mortar grout (~0.88).
	tileRough := 0.15 + 0.07*primaryVein + 0.16*patina + 0.05*(1.0-microGrain)*p.wear
	roughness := tchvClamp01(tchvMix(0.88, tileRough, tileBevel))

	ao := tchvClamp01(0.45 + 0.55*tileBevel)

	return tchvSample{
		albedo:    tchvClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
		seam:      seamMask,
	}
}

// tchvEvalFabric synthesizes woven multicolored Missoni-style zigzag upholstery chevron textile.
func tchvEvalFabric(p tchvParams, u, v float64, c tchvCell) tchvSample {
	// Stitched/knitted chevron band tuck between adjacent zigzag stripes.
	tuckHalf := 0.18 * p.bevelWidth
	tuckEnd := math.Max(tuckHalf+0.015, p.bevelWidth*1.8)
	bandTuck := tchvSmoothstep(tuckHalf, tuckEnd, c.edgeDist)
	seamMask := 1.0 - tchvSmoothstep(tuckHalf, tuckHalf+math.Max(0.014, p.bevelWidth*0.65), c.edgeDist)

	// Periodic cross-hatch woven warp and weft threads.
	// Use integer thread frequencies proportional to cols/rows so the weave wraps seamlessly.
	warpFreq := float64(max(24, p.cols*12))
	weftFreq := float64(max(24, p.rows*6))

	wu := u * warpFreq
	wv := v * weftFreq
	iu := int(math.Floor(wu))
	iv := int(math.Floor(wv))
	fu := wu - math.Floor(wu)
	fv := wv - math.Floor(wv)

	// 2x2 twill / plain over-under weave parity.
	overWarp := ((iu + iv) % 2) == 0
	warpProfile := math.Sin(fu * math.Pi)
	weftProfile := math.Sin(fv * math.Pi)

	var weaveH float64
	var threadShade float64
	if overWarp {
		weaveH = 0.35 + 0.65*warpProfile*(0.65+0.35*weftProfile)
		threadShade = 0.88 + 0.18*warpProfile
	} else {
		weaveH = 0.30 + 0.62*weftProfile*(0.65+0.35*warpProfile)
		threadShade = 0.80 + 0.18*weftProfile
	}

	// Fine yarn twist and fuzzy pilling fiber noise.
	fiberNoise := tchvPeriodicFBM(u, v, 36, 36, 3, p.seed+409)
	pilling := tchvSmoothstep(0.60, 0.90, tchvPeriodicFBM(u, v, 10, 10, 3, p.seed+421)) * p.wear

	// Rich multicolored Missoni-inspired upholstery chevron palette cycling across rows.
	palette := [5][3]float64{
		{0.72, 0.29, 0.22}, // terracotta
		{0.85, 0.62, 0.23}, // warm ochre gold
		{0.18, 0.44, 0.46}, // muted teal
		{0.89, 0.84, 0.75}, // cream linen
		{0.16, 0.22, 0.32}, // midnight navy
	}
	bandIdx := tchvMod(c.row, len(palette))
	bandCol := palette[bandIdx]
	// Subtle alternate yarn melange between warp and weft threads.
	nextCol := palette[(bandIdx+1)%len(palette)]
	if !overWarp {
		bandCol = tchvMixRGB(bandCol, nextCol, 0.14)
	}

	// Apply yarn shading, fuzzy fiber variation, and soft wear fading.
	yarnCol := tchvScaleScalarRGB(bandCol, threadShade*(0.92+0.14*fiberNoise))
	fadeCol := [3]float64{0.74, 0.71, 0.67}
	yarnCol = tchvMixRGB(yarnCol, fadeCol, pilling*0.30)

	// Slight darkening inside band tuck seams.
	albedo := tchvScaleScalarRGB(yarnCol, 0.72+0.28*bandTuck)

	// Height: woven cross-hatch thread relief modulated by chevron band tuck.
	height := tchvClamp01(0.22 + 0.56*weaveH*(0.68+0.32*bandTuck) + 0.08*(fiberNoise-0.5) + 0.05*pilling)

	// Matte woven upholstery roughness (~0.78-0.94).
	roughness := tchvClamp01(0.78 + 0.12*(1.0-weaveH) + 0.06*(1.0-bandTuck) + 0.06*pilling)

	// AO darkens yarn interstitial troughs and band seams.
	ao := tchvClamp01(0.42 + 0.58*(weaveH*0.72+bandTuck*0.28))

	return tchvSample{
		albedo:    tchvClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
		seam:      seamMask,
	}
}

// tchvEvalSciFi synthesizes beveled brushed titanium and dark carbon-steel armored chevron deck plating.
func tchvEvalSciFi(p tchvParams, u, v float64, c tchvCell) tchvSample {
	grooveHalf := 0.26 * p.bevelWidth
	chamferEnd := math.Max(grooveHalf+0.014, p.bevelWidth*2.4)
	chamfer := tchvSmoothstep(grooveHalf, chamferEnd, c.edgeDist)
	seamMask := 1.0 - tchvSmoothstep(grooveHalf, grooveHalf+math.Max(0.012, p.bevelWidth*0.65), c.edgeDist)

	// Chamfer edge band highlights worn machined bevels.
	chamferBand := tchvSmoothstep(grooveHalf, grooveHalf+0.015, c.edgeDist) * (1.0 - tchvSmoothstep(chamferEnd*0.7, chamferEnd*1.25, c.edgeDist))

	// Alternating brushed titanium and dark anodized carbon-steel chevron armor strips.
	isTitanium := ((c.row + c.side) % 2) == 0
	plateVar := (tchvHashFloat(c.plankHash) - 0.5) * 0.06

	// Directional brushed-metal streaks aligned along each chevron plate.
	brushOff := tchvHashFloat(c.plankHash2) * 31.0
	brush := tchvValueFBM(c.along*3.5+brushOff, c.across*42.0+brushOff, 3, p.seed+503)
	microScratch := tchvPeriodicRidgedFBM(u, v, 18, 18, 3, p.seed+521)
	scratchMask := tchvSmoothstep(0.84-0.24*p.wear, 0.96-0.16*p.wear, microScratch) * p.wear
	grime := tchvSmoothstep(0.50, 0.88, tchvPeriodicFBM(u, v, 6, 6, 3, p.seed+541)) * p.wear

	// Subtle recessed hex/circular fastener dimples near plate ends.
	da1 := c.along - 0.14
	da2 := c.along - 0.86
	dc := c.across - 0.50
	// Scale distance so dimples stay compact inside each plate.
	d1 := math.Hypot(da1*1.4, dc*0.9)
	d2 := math.Hypot(da2*1.4, dc*0.9)
	boltDist := math.Min(d1, d2)
	boltRecess := 1.0 - tchvSmoothstep(0.055, 0.095, boltDist)

	// Plate base albedo.
	titaniumCol := [3]float64{0.56 + plateVar, 0.60 + plateVar, 0.65 + plateVar}
	carbonSteelCol := [3]float64{0.18 + plateVar*0.5, 0.20 + plateVar*0.5, 0.23 + plateVar*0.5}
	plateCol := carbonSteelCol
	if isTitanium {
		plateCol = titaniumCol
	}
	plateCol = tchvScaleScalarRGB(plateCol, 0.91+0.18*brush)

	// Bright machined edge-wear on bevels and scratches.
	brightEdge := [3]float64{0.76, 0.80, 0.85}
	plateCol = tchvMixRGB(plateCol, brightEdge, tchvClamp01(chamferBand*(0.18+0.48*p.wear)+scratchMask*0.55))

	// Darken recessed bolt sockets and sub-deck channel seams.
	plateCol = tchvScaleScalarRGB(plateCol, 1.0-0.38*boltRecess)
	subDeckCol := [3]float64{0.06, 0.07, 0.085}
	albedo := tchvMixRGB(subDeckCol, plateCol, 1.0-seamMask)
	albedo = tchvMixRGB(albedo, [3]float64{0.11, 0.10, 0.09}, grime*0.32*(1.0-chamferBand))
	albedo = tchvScaleScalarRGB(albedo, 0.55+0.45*chamfer)

	// Height: crisp high beveled armor plate with brushed grooves and fastener recesses, deep sub-deck seam.
	plateH := 0.82 + 0.025*(brush-0.5) - 0.22*boltRecess - 0.04*scratchMask
	seamH := 0.09 + 0.02*brush
	height := tchvClamp01(tchvMix(seamH, plateH, chamfer))

	// Roughness: brushed titanium (~0.26), dark carbon-steel (~0.38), polished worn chamfers (~0.18), matte seams (~0.84).
	baseRough := 0.38
	if isTitanium {
		baseRough = 0.26
	}
	plateRough := baseRough + 0.08*(1.0-brush) + 0.14*grime - 0.10*chamferBand*p.wear - 0.08*scratchMask + 0.25*boltRecess
	roughness := tchvClamp01(tchvMix(0.84, plateRough, chamfer))

	// Strong cavity AO inside sub-deck seams and bolt recesses.
	ao := tchvClamp01((0.25 + 0.75*chamfer) * (1.0 - 0.42*boltRecess) * (1.0 - 0.12*grime))

	return tchvSample{
		albedo:    tchvClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
		seam:      seamMask,
	}
}

func tchvNormalStrength(preset TexChevronPreset, w, h int) float64 {
	// Scale gradient strength with resolution so normals remain consistent across 64px..4096px.
	dimScale := float64(min(w, h)) / 256.0
	if dimScale < 0.5 {
		dimScale = 0.5
	}
	if dimScale > 4.0 {
		dimScale = 4.0
	}
	var base float64
	switch preset {
	case TexChevronSafety:
		base = 2.6
	case TexChevronMarble:
		base = 3.2
	case TexChevronFabric:
		base = 4.2
	case TexChevronSciFi:
		base = 4.8
	default: // parquet
		base = 3.4
	}
	return base * dimScale
}

// tchvBuildNormalAndAO computes a strictly periodic tangent-space normal map (OpenGL +Y up)
// and height-derived cavity AO map from heightField.
func tchvBuildNormalAndAO(p tchvParams, heightField, baseAOField []float64, strength float64, normalImg, aoImg *image.NRGBA) float64 {
	w, h := p.width, p.height
	sampleH := func(x, y int) float64 {
		wx := tchvMod(x, w)
		wy := tchvMod(y, h)
		return heightField[wy*w+wx]
	}

	r1 := max(1, min(w, h)/64)
	r2 := max(2, min(w, h)/24)

	var aoSum float64
	for y := range h {
		rowIdx := y * w
		rowOff := y * normalImg.Stride
		for x := range w {
			// 3x3 Sobel filter with periodic wrap.
			tl := sampleH(x-1, y-1)
			tc := sampleH(x, y-1)
			tr := sampleH(x+1, y-1)
			ml := sampleH(x-1, y)
			mc := heightField[rowIdx+x]
			mr := sampleH(x+1, y)
			bl := sampleH(x-1, y+1)
			bc := sampleH(x, y+1)
			br := sampleH(x+1, y+1)

			dhx := ((tr + 2.0*mr + br) - (tl + 2.0*ml + bl)) * 0.125
			dhy := ((bl + 2.0*bc + br) - (tl + 2.0*tc + tr)) * 0.125

			nx := -dhx * strength
			ny := dhy * strength
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			o := rowOff + x*4
			normalImg.Pix[o+0] = tchvQuantizeU8(nx*0.5 + 0.5)
			normalImg.Pix[o+1] = tchvQuantizeU8(ny*0.5 + 0.5)
			normalImg.Pix[o+2] = tchvQuantizeU8(nz*0.5 + 0.5)
			normalImg.Pix[o+3] = 255

			// Periodic 8-tap cavity occlusion at two radii.
			avg1 := (sampleH(x-r1, y) + sampleH(x+r1, y) + sampleH(x, y-r1) + sampleH(x, y+r1) +
				sampleH(x-r1, y-r1) + sampleH(x+r1, y-r1) + sampleH(x-r1, y+r1) + sampleH(x+r1, y+r1)) * 0.125
			avg2 := (sampleH(x-r2, y) + sampleH(x+r2, y) + sampleH(x, y-r2) + sampleH(x, y+r2)) * 0.25

			occ := math.Max(0, avg1-mc)*1.15 + math.Max(0, avg2-mc)*0.85
			cavityAO := tchvClamp01(1.0 - occ)
			ao := tchvClamp01(baseAOField[rowIdx+x]*0.65 + cavityAO*0.35)
			aoSum += ao

			aov := tchvQuantizeU8(ao)
			aoImg.Pix[o+0] = aov
			aoImg.Pix[o+1] = aov
			aoImg.Pix[o+2] = aov
			aoImg.Pix[o+3] = 255
		}
	}
	return aoSum
}

// Deterministic noise, hashing, and math helpers (all prefixed with tchv).

func tchvMod(a, n int) int {
	m := a % n
	if m < 0 {
		m += n
	}
	return m
}

func tchvClamp01(v float64) float64 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

func tchvClampRGB(c [3]float64) [3]float64 {
	return [3]float64{tchvClamp01(c[0]), tchvClamp01(c[1]), tchvClamp01(c[2])}
}

func tchvMix(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tchvMixRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tchvScaleScalarRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{c[0] * s, c[1] * s, c[2] * s}
}

func tchvSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tchvClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tchvQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tchvClamp01(v) * 255.0))
}

func tchvRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

func tchvSplitMix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func tchvHash2D(ix, iy int, seed int64) uint64 {
	h := uint64(seed) ^ (uint64(int64(ix)) * 0x9e3779b185ebca87) ^ (uint64(int64(iy)) * 0xc2b2ae3d27d4eb4f)
	return tchvSplitMix64(h)
}

func tchvHashFloat(h uint64) float64 {
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tchvFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tchvValueNoise(x, y float64, seed int64) float64 {
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := tchvFade(x - float64(ix))
	fy := tchvFade(y - float64(iy))

	n00 := tchvHashFloat(tchvHash2D(ix, iy, seed))
	n10 := tchvHashFloat(tchvHash2D(ix+1, iy, seed))
	n01 := tchvHashFloat(tchvHash2D(ix, iy+1, seed))
	n11 := tchvHashFloat(tchvHash2D(ix+1, iy+1, seed))

	nx0 := tchvMix(n00, n10, fx)
	nx1 := tchvMix(n01, n11, fx)
	return tchvMix(nx0, nx1, fy)
}

func tchvValueFBM(x, y float64, octaves int, seed int64) float64 {
	var sum, norm float64
	amp := 1.0
	freq := 1.0
	for i := range octaves {
		sum += amp * tchvValueNoise(x*freq, y*freq, seed+int64(i)*131)
		norm += amp
		amp *= 0.5
		freq *= 2.0
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tchvPeriodicNoise(u, v float64, px, py int, seed int64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := u * float64(px)
	y := v * float64(py)
	ix0 := int(math.Floor(x))
	iy0 := int(math.Floor(y))
	fx := tchvFade(x - float64(ix0))
	fy := tchvFade(y - float64(iy0))

	x0 := tchvMod(ix0, px)
	x1 := tchvMod(ix0+1, px)
	y0 := tchvMod(iy0, py)
	y1 := tchvMod(iy0+1, py)

	n00 := tchvHashFloat(tchvHash2D(x0, y0, seed))
	n10 := tchvHashFloat(tchvHash2D(x1, y0, seed))
	n01 := tchvHashFloat(tchvHash2D(x0, y1, seed))
	n11 := tchvHashFloat(tchvHash2D(x1, y1, seed))

	nx0 := tchvMix(n00, n10, fx)
	nx1 := tchvMix(n01, n11, fx)
	return tchvMix(nx0, nx1, fy)
}

func tchvPeriodicFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	var sum, norm float64
	amp := 1.0
	cx, cy := px, py
	for i := range octaves {
		sum += amp * tchvPeriodicNoise(u, v, cx, cy, seed+int64(i)*97)
		norm += amp
		amp *= 0.5
		cx *= 2
		cy *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tchvPeriodicRidgedFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	var sum, norm float64
	amp := 1.0
	cx, cy := px, py
	for i := range octaves {
		n := tchvPeriodicNoise(u, v, cx, cy, seed+int64(i)*137)
		r := 1.0 - math.Abs(2.0*n-1.0)
		sum += amp * r * r
		norm += amp
		amp *= 0.5
		cx *= 2
		cy *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}
