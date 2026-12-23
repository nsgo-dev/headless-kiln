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

// TexFoamPreset names a procedural foam surface material preset.
type TexFoamPreset string

const (
	TexFoamAcoustic  TexFoamPreset = "acoustic"
	TexFoamSeafoam   TexFoamPreset = "seafoam"
	TexFoamStyrofoam TexFoamPreset = "styrofoam"
	TexFoamSponge    TexFoamPreset = "sponge"
	TexFoamEVA       TexFoamPreset = "eva"
)

// TexFoamMode names the primary output PBR channel rendered by texfoam.
type TexFoamMode string

const (
	TexFoamAlbedo    TexFoamMode = "albedo"
	TexFoamNormal    TexFoamMode = "normal"
	TexFoamRoughness TexFoamMode = "roughness"
	TexFoamHeight    TexFoamMode = "height"
	TexFoamAO        TexFoamMode = "ao"
)

const (
	DefaultTexFoamWidth       = 512
	DefaultTexFoamHeight      = 512
	MinTexFoamDim             = 1
	MaxTexFoamDim             = 4096
	DefaultTexFoamPreset      = TexFoamAcoustic
	DefaultTexFoamMode        = TexFoamAlbedo
	DefaultTexFoamScale       = 1.0
	MinTexFoamScale           = 0.25
	MaxTexFoamScale           = 8.0
	DefaultTexFoamCellDensity = 1.0
	MinTexFoamCellDensity     = 0.25
	MaxTexFoamCellDensity     = 4.0
	DefaultTexFoamRidgeCount  = 4
	MinTexFoamRidgeCount      = 1
	MaxTexFoamRidgeCount      = 16
	DefaultTexFoamPoreDepth   = 0.5
	MinTexFoamPoreDepth       = 0.0
	MaxTexFoamPoreDepth       = 1.0
	DefaultTexFoamWear        = 0.15
	MinTexFoamWear            = 0.0
	MaxTexFoamWear            = 1.0
	DefaultTexFoamSeed        = int64(1)
)

// ListTexFoamPresets returns all supported foam presets in canonical order.
func ListTexFoamPresets() []string {
	return []string{
		string(TexFoamAcoustic),
		string(TexFoamSeafoam),
		string(TexFoamStyrofoam),
		string(TexFoamSponge),
		string(TexFoamEVA),
	}
}

// ParseTexFoamPreset validates and normalizes a foam preset name.
func ParseTexFoamPreset(raw string) (TexFoamPreset, error) {
	p := TexFoamPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexFoamAcoustic, TexFoamSeafoam, TexFoamStyrofoam, TexFoamSponge, TexFoamEVA:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex foam preset %q (want %s)", raw, strings.Join(ListTexFoamPresets(), ", "))
	}
}

// ListTexFoamModes returns all supported foam output PBR channel modes in canonical order.
func ListTexFoamModes() []string {
	return []string{
		string(TexFoamAlbedo),
		string(TexFoamNormal),
		string(TexFoamRoughness),
		string(TexFoamHeight),
		string(TexFoamAO),
	}
}

// ParseTexFoamMode validates and normalizes a foam output PBR channel mode.
func ParseTexFoamMode(raw string) (TexFoamMode, error) {
	m := TexFoamMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexFoamAlbedo, TexFoamNormal, TexFoamRoughness, TexFoamHeight, TexFoamAO:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex foam mode %q (want %s)", raw, strings.Join(ListTexFoamModes(), ", "))
	}
}

// TexFoamOptions configures procedural seamless foam PBR texture generation.
type TexFoamOptions struct {
	Width        int
	Height       int
	Preset       TexFoamPreset
	Mode         TexFoamMode
	Scale        float64
	CellDensity  float64
	RidgeCount   int
	PoreDepth    float64
	Wear         float64
	Seed         int64
	OutNormal    string
	OutRoughness string
	OutHeight    string
	OutAO        string
}

// DefaultTexFoamOptions returns TexFoamOptions populated with defaults.
func DefaultTexFoamOptions() TexFoamOptions {
	return TexFoamOptions{
		Width:       DefaultTexFoamWidth,
		Height:      DefaultTexFoamHeight,
		Preset:      DefaultTexFoamPreset,
		Mode:        DefaultTexFoamMode,
		Scale:       DefaultTexFoamScale,
		CellDensity: DefaultTexFoamCellDensity,
		RidgeCount:  DefaultTexFoamRidgeCount,
		PoreDepth:   DefaultTexFoamPoreDepth,
		Wear:        DefaultTexFoamWear,
		Seed:        DefaultTexFoamSeed,
	}
}

// TexFoamReport summarizes a generated foam texture or PBR map set.
type TexFoamReport struct {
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
	CellDensity     float64 `json:"cellDensity"`
	RidgeCount      int     `json:"ridgeCount"`
	PoreDepth       float64 `json:"poreDepth"`
	Wear            float64 `json:"wear"`
	Seed            int64   `json:"seed"`
	MeanHeight      float64 `json:"meanHeight"`
	MeanRoughness   float64 `json:"meanRoughness"`
	MeanAO          float64 `json:"meanAO"`
	MeanLuminance   float64 `json:"meanLuminance"`
	ContrastStdDev  float64 `json:"contrastStdDev"`
}

// TexFoamOutputs holds the primary image and any requested companion PBR maps.
type TexFoamOutputs struct {
	Primary   *image.NRGBA
	Albedo    *image.NRGBA
	Normal    *image.NRGBA
	Roughness *image.NRGBA
	Height    *image.NRGBA
	AO        *image.NRGBA
}

type tfomParams struct {
	width       int
	height      int
	preset      TexFoamPreset
	mode        TexFoamMode
	scale       float64
	cellDensity float64
	ridgeCount  int
	poreDepth   float64
	wear        float64
	seed        int64
}

type tfomShaded struct {
	albedo    [3]float64
	height    float64
	roughness float64
	ao        float64
}

// GenerateTexFoam synthesizes a single seamless foam texture for opts.Mode.
func GenerateTexFoam(opts TexFoamOptions) (*image.NRGBA, TexFoamReport, error) {
	out, report, err := tfomGenerate(opts, false, false, false, false)
	if err != nil {
		return nil, TexFoamReport{}, err
	}
	return out.Primary, report, nil
}

// GenerateTexFoamSet synthesizes the primary mode image plus any requested companion PBR maps.
func GenerateTexFoamSet(opts TexFoamOptions, wantNormal, wantRoughness, wantHeight, wantAO bool) (TexFoamOutputs, TexFoamReport, error) {
	return tfomGenerate(opts, wantNormal, wantRoughness, wantHeight, wantAO)
}

// GenerateTexFoamFile synthesizes the foam texture (and any optional companion PBR maps
// configured via opts.OutNormal, opts.OutRoughness, opts.OutHeight, opts.OutAO) and writes them as PNGs.
func GenerateTexFoamFile(outPath string, opts TexFoamOptions) (TexFoamReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexFoamReport{}, fmt.Errorf("media: output path is required")
	}
	wantNormal := strings.TrimSpace(opts.OutNormal) != ""
	wantRoughness := strings.TrimSpace(opts.OutRoughness) != ""
	wantHeight := strings.TrimSpace(opts.OutHeight) != ""
	wantAO := strings.TrimSpace(opts.OutAO) != ""

	outputs, report, err := tfomGenerate(opts, wantNormal, wantRoughness, wantHeight, wantAO)
	if err != nil {
		return TexFoamReport{}, err
	}
	if err := tfomWritePNGPath(outPath, outputs.Primary); err != nil {
		return TexFoamReport{}, err
	}
	report.Output = outPath

	if wantNormal {
		if err := tfomWritePNGPath(opts.OutNormal, outputs.Normal); err != nil {
			return TexFoamReport{}, err
		}
		report.NormalOutput = opts.OutNormal
	}
	if wantRoughness {
		if err := tfomWritePNGPath(opts.OutRoughness, outputs.Roughness); err != nil {
			return TexFoamReport{}, err
		}
		report.RoughnessOutput = opts.OutRoughness
	}
	if wantHeight {
		if err := tfomWritePNGPath(opts.OutHeight, outputs.Height); err != nil {
			return TexFoamReport{}, err
		}
		report.HeightOutput = opts.OutHeight
	}
	if wantAO {
		if err := tfomWritePNGPath(opts.OutAO, outputs.AO); err != nil {
			return TexFoamReport{}, err
		}
		report.AOOutput = opts.OutAO
	}
	return report, nil
}

func tfomWritePNGPath(path string, img image.Image) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(path, img)
}

func tfomResolveParams(opts TexFoamOptions) (tfomParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexFoamWidth
	}
	if w < MinTexFoamDim || w > MaxTexFoamDim {
		return tfomParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexFoamDim, MaxTexFoamDim, w)
	}
	h := opts.Height
	if h == 0 {
		h = DefaultTexFoamHeight
	}
	if h < MinTexFoamDim || h > MaxTexFoamDim {
		return tfomParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexFoamDim, MaxTexFoamDim, h)
	}

	preset := opts.Preset
	if preset == "" {
		preset = DefaultTexFoamPreset
	}
	preset, err := ParseTexFoamPreset(string(preset))
	if err != nil {
		return tfomParams{}, err
	}

	mode := opts.Mode
	if mode == "" {
		mode = DefaultTexFoamMode
	}
	mode, err = ParseTexFoamMode(string(mode))
	if err != nil {
		return tfomParams{}, err
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexFoamScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < MinTexFoamScale || scale > MaxTexFoamScale {
		return tfomParams{}, fmt.Errorf("media: scale must be between %g and %g, got %v", MinTexFoamScale, MaxTexFoamScale, scale)
	}

	cellDensity := opts.CellDensity
	if cellDensity == 0 {
		cellDensity = DefaultTexFoamCellDensity
	}
	if math.IsNaN(cellDensity) || math.IsInf(cellDensity, 0) || cellDensity < MinTexFoamCellDensity || cellDensity > MaxTexFoamCellDensity {
		return tfomParams{}, fmt.Errorf("media: cell-density must be between %g and %g, got %v", MinTexFoamCellDensity, MaxTexFoamCellDensity, cellDensity)
	}

	ridgeCount := opts.RidgeCount
	if ridgeCount == 0 {
		ridgeCount = DefaultTexFoamRidgeCount
	}
	if ridgeCount < MinTexFoamRidgeCount || ridgeCount > MaxTexFoamRidgeCount {
		return tfomParams{}, fmt.Errorf("media: ridge-count must be between %d and %d, got %d", MinTexFoamRidgeCount, MaxTexFoamRidgeCount, ridgeCount)
	}

	poreDepth := opts.PoreDepth
	if math.IsNaN(poreDepth) || math.IsInf(poreDepth, 0) || poreDepth < MinTexFoamPoreDepth || poreDepth > MaxTexFoamPoreDepth {
		return tfomParams{}, fmt.Errorf("media: pore-depth must be between %g and %g, got %v", MinTexFoamPoreDepth, MaxTexFoamPoreDepth, poreDepth)
	}

	wear := opts.Wear
	if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < MinTexFoamWear || wear > MaxTexFoamWear {
		return tfomParams{}, fmt.Errorf("media: wear must be between %g and %g, got %v", MinTexFoamWear, MaxTexFoamWear, wear)
	}

	return tfomParams{
		width:       w,
		height:      h,
		preset:      preset,
		mode:        mode,
		scale:       scale,
		cellDensity: cellDensity,
		ridgeCount:  ridgeCount,
		poreDepth:   poreDepth,
		wear:        wear,
		seed:        opts.Seed,
	}, nil
}

func tfomGenerate(opts TexFoamOptions, wantNormal, wantRoughness, wantHeight, wantAO bool) (TexFoamOutputs, TexFoamReport, error) {
	p, err := tfomResolveParams(opts)
	if err != nil {
		return TexFoamOutputs{}, TexFoamReport{}, err
	}

	nPix := p.width * p.height
	heightBuf := make([]float64, nPix)
	roughBuf := make([]float64, nPix)
	aoBuf := make([]float64, nPix)
	albedoBuf := make([][3]float64, nPix)

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	var heightSum, roughSum float64
	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowIdx := y * p.width
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			shaded := tfomEvalPixel(p, u, v)
			idx := rowIdx + x
			albedoBuf[idx] = shaded.albedo
			heightBuf[idx] = shaded.height
			roughBuf[idx] = shaded.roughness
			aoBuf[idx] = shaded.ao
			heightSum += shaded.height
			roughSum += shaded.roughness
		}
	}

	// Refine AO with a wrapped multi-tap heightfield cavity term for seamless contact darkening.
	var aoSum float64
	for y := range p.height {
		ym := tfomMod(y-1, p.height)
		yp := tfomMod(y+1, p.height)
		rowIdx := y * p.width
		for x := range p.width {
			xm := tfomMod(x-1, p.width)
			xp := tfomMod(x+1, p.width)
			idx := rowIdx + x
			hc := heightBuf[idx]
			avgN := 0.25 * (heightBuf[rowIdx+xm] + heightBuf[rowIdx+xp] + heightBuf[ym*p.width+x] + heightBuf[yp*p.width+x])
			cavity := math.Max(0, avgN-hc)
			refinedAO := tfomClamp01(aoBuf[idx] * (1.0 - math.Min(0.45, cavity*2.4)))
			aoBuf[idx] = refinedAO
			aoSum += refinedAO
		}
	}

	rect := image.Rect(0, 0, p.width, p.height)
	needAlbedo := p.mode == TexFoamAlbedo
	needNormal := wantNormal || p.mode == TexFoamNormal
	needRough := wantRoughness || p.mode == TexFoamRoughness
	needHeight := wantHeight || p.mode == TexFoamHeight
	needAO := wantAO || p.mode == TexFoamAO

	var albedoImg, normalImg, roughImg, heightImg, aoImg *image.NRGBA
	if needAlbedo {
		albedoImg = image.NewNRGBA(rect)
	}
	if needNormal {
		normalImg = image.NewNRGBA(rect)
	}
	if needRough {
		roughImg = image.NewNRGBA(rect)
	}
	if needHeight {
		heightImg = image.NewNRGBA(rect)
	}
	if needAO {
		aoImg = image.NewNRGBA(rect)
	}

	normalStrength := tfomNormalStrength(p)
	for y := range p.height {
		ym := tfomMod(y-1, p.height)
		yp := tfomMod(y+1, p.height)
		rowIdx := y * p.width
		rowOff := y * p.width * 4
		for x := range p.width {
			idx := rowIdx + x
			o := rowOff + x*4

			if albedoImg != nil {
				c := albedoBuf[idx]
				albedoImg.Pix[o+0] = tfomQuantizeU8(c[0])
				albedoImg.Pix[o+1] = tfomQuantizeU8(c[1])
				albedoImg.Pix[o+2] = tfomQuantizeU8(c[2])
				albedoImg.Pix[o+3] = 255
			}
			if heightImg != nil {
				hv := tfomQuantizeU8(heightBuf[idx])
				heightImg.Pix[o+0] = hv
				heightImg.Pix[o+1] = hv
				heightImg.Pix[o+2] = hv
				heightImg.Pix[o+3] = 255
			}
			if roughImg != nil {
				rv := tfomQuantizeU8(roughBuf[idx])
				roughImg.Pix[o+0] = rv
				roughImg.Pix[o+1] = rv
				roughImg.Pix[o+2] = rv
				roughImg.Pix[o+3] = 255
			}
			if aoImg != nil {
				av := tfomQuantizeU8(aoBuf[idx])
				aoImg.Pix[o+0] = av
				aoImg.Pix[o+1] = av
				aoImg.Pix[o+2] = av
				aoImg.Pix[o+3] = 255
			}
			if normalImg != nil {
				xm := tfomMod(x-1, p.width)
				xp := tfomMod(x+1, p.width)

				hTL := heightBuf[ym*p.width+xm]
				hTC := heightBuf[ym*p.width+x]
				hTR := heightBuf[ym*p.width+xp]
				hML := heightBuf[rowIdx+xm]
				hMR := heightBuf[rowIdx+xp]
				hBL := heightBuf[yp*p.width+xm]
				hBC := heightBuf[yp*p.width+x]
				hBR := heightBuf[yp*p.width+xp]

				// Wrapped 3x3 Sobel gradient for strictly seamless tangent-space normals.
				dhdx := (hTR + 2.0*hMR + hBR) - (hTL + 2.0*hML + hBL)
				dhdy := (hBL + 2.0*hBC + hBR) - (hTL + 2.0*hTC + hTR)

				nx := -dhdx * normalStrength
				ny := -dhdy * normalStrength
				nz := 1.0
				invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
				nx *= invLen
				ny *= invLen
				nz *= invLen

				normalImg.Pix[o+0] = tfomQuantizeU8(nx*0.5 + 0.5)
				normalImg.Pix[o+1] = tfomQuantizeU8(ny*0.5 + 0.5)
				normalImg.Pix[o+2] = tfomQuantizeU8(nz*0.5 + 0.5)
				normalImg.Pix[o+3] = 255
			}
		}
	}

	var primary *image.NRGBA
	switch p.mode {
	case TexFoamNormal:
		primary = normalImg
	case TexFoamRoughness:
		primary = roughImg
	case TexFoamHeight:
		primary = heightImg
	case TexFoamAO:
		primary = aoImg
	default:
		primary = albedoImg
	}

	var lumaSum, lumaSqSum float64
	for i := 0; i < len(primary.Pix); i += 4 {
		luma := (0.2126*float64(primary.Pix[i]) + 0.7152*float64(primary.Pix[i+1]) + 0.0722*float64(primary.Pix[i+2])) / 255.0
		lumaSum += luma
		lumaSqSum += luma * luma
	}

	n := float64(nPix)
	meanLuma := lumaSum / n
	variance := math.Max(0, lumaSqSum/n-meanLuma*meanLuma)

	report := TexFoamReport{
		Width:          p.width,
		Height:         p.height,
		Preset:         string(p.preset),
		Mode:           string(p.mode),
		Scale:          tfomRound6(p.scale),
		CellDensity:    tfomRound6(p.cellDensity),
		RidgeCount:     p.ridgeCount,
		PoreDepth:      tfomRound6(p.poreDepth),
		Wear:           tfomRound6(p.wear),
		Seed:           p.seed,
		MeanHeight:     tfomRound6(heightSum / n),
		MeanRoughness:  tfomRound6(roughSum / n),
		MeanAO:         tfomRound6(aoSum / n),
		MeanLuminance:  tfomRound6(meanLuma),
		ContrastStdDev: tfomRound6(math.Sqrt(variance)),
	}

	outputs := TexFoamOutputs{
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

func tfomNormalStrength(p tfomParams) float64 {
	// Resolution-aware scaling so 64x64 and 512x512 share consistent surface slope intensity.
	resScale := math.Sqrt(float64(min(p.width, p.height)) / 256.0)
	if resScale < 0.45 {
		resScale = 0.45
	}
	switch p.preset {
	case TexFoamAcoustic:
		return 1.35 * resScale
	case TexFoamSeafoam:
		return 0.95 * resScale
	case TexFoamStyrofoam:
		return 1.20 * resScale
	case TexFoamSponge:
		return 1.30 * resScale
	case TexFoamEVA:
		return 1.45 * resScale
	default:
		return 1.20 * resScale
	}
}

func tfomEvalPixel(p tfomParams, u, v float64) tfomShaded {
	switch p.preset {
	case TexFoamSeafoam:
		return tfomEvalSeafoam(p, u, v)
	case TexFoamStyrofoam:
		return tfomEvalStyrofoam(p, u, v)
	case TexFoamSponge:
		return tfomEvalSponge(p, u, v)
	case TexFoamEVA:
		return tfomEvalEVA(p, u, v)
	default:
		return tfomEvalAcoustic(p, u, v)
	}
}

// tfomEvalAcoustic synthesizes charcoal-grey recording studio acoustic soundproofing foam panels
// arranged in alternating horizontal and vertical wedge ridges with porous open-cell micro-grain.
func tfomEvalAcoustic(p tfomParams, u, v float64) tfomShaded {
	// Always use an even tile grid (2, 4, 6, ...) so the alternating H/V checkerboard wraps seamlessly.
	tilePairs := tfomIntFreq(1.0, p.scale, 1, 8)
	tileGrid := tilePairs * 2

	txF := u*float64(tileGrid) + 0.5
	tyF := v*float64(tileGrid) + 0.5
	tx := tfomMod(int(math.Floor(txF)), tileGrid)
	ty := tfomMod(int(math.Floor(tyF)), tileGrid)
	lu := txF - math.Floor(txF)
	lv := tyF - math.Floor(tyF)

	// Panel border seam between square studio foam tiles.
	borderDist := math.Min(math.Min(lu, 1.0-lu), math.Min(lv, 1.0-lv))
	seam := 1.0 - tfomSmoothstep(0.0, 0.032, borderDist)

	// Alternating horizontal / vertical triangular acoustic wedges per tile.
	axisCoord := lu
	alongCoord := lv
	if (tx+ty)%2 == 1 {
		axisCoord = lv
		alongCoord = lu
	}
	ridgePhase := axisCoord * float64(p.ridgeCount)
	ridgeFrac := ridgePhase - math.Floor(ridgePhase)
	// Crisp triangular wedge with slightly rounded apex and narrow valley floor.
	tri := 1.0 - math.Abs(2.0*ridgeFrac-1.0)
	wedge := math.Pow(tfomClamp01(tri), 0.92)
	// Subtle acoustic chamfer along the tile edge perpendicular to the ridges.
	endChamfer := tfomSmoothstep(0.0, 0.055, math.Min(alongCoord, 1.0-alongCoord))
	wedgeProfile := wedge * (0.25 + 0.75*endChamfer)

	// Open-cell polyurethane micro-grain & pinholes.
	poreFreq := tfomIntFreq(32.0, p.scale*p.cellDensity, 12, 160)
	d1, _, _, cellID := tfomPeriodicVoronoi(u, v, poreFreq, poreFreq, 0.85, p.seed+101)
	poreRadius := 0.22 + 0.14*tfomHashFloat(cellID)
	porePit := (1.0 - tfomSmoothstep(poreRadius*0.35, poreRadius, d1)) * (0.35 + 0.65*p.poreDepth)
	grainFreq := tfomIntFreq(48.0, p.scale*p.cellDensity, 16, 192)
	microGrain := tfomPeriodicFBM(u, v, grainFreq, grainFreq, 2, p.seed+137)
	speckle := tfomPeriodicNoise(u, v, tfomIntFreq(96.0, p.scale, 32, 256), tfomIntFreq(96.0, p.scale, 32, 256), p.seed+151)

	// Wear: compressed/scuffed dusty ridge tips and subtle edge fraying.
	wearNoise := tfomPeriodicFBM(u, v, tfomIntFreq(6.0, p.scale, 2, 32), tfomIntFreq(6.0, p.scale, 2, 32), 3, p.seed+173)
	peakMask := tfomSmoothstep(0.68, 0.96, wedgeProfile)
	scuff := p.wear * peakMask * tfomSmoothstep(0.32, 0.78, wearNoise)
	// Slight flattening of compressed worn ridge peaks.
	wedgeCompressed := wedgeProfile - 0.14*scuff

	height := tfomClamp01(0.14 + 0.78*wedgeCompressed - 0.18*seam - 0.14*porePit + 0.04*(microGrain-0.5))

	// Charcoal-grey polyurethane palette with subtle per-tile dye variation.
	tileShift := (tfomHashFloat(tfomHash2D(tx, ty, p.seed+191)) - 0.5) * 0.025
	valleyCol := [3]float64{0.105, 0.112, 0.125}
	bodyCol := [3]float64{0.175 + tileShift, 0.184 + tileShift, 0.200 + tileShift}
	tipDustCol := [3]float64{0.31, 0.32, 0.34}

	albedo := tfomMixRGB(valleyCol, bodyCol, 0.30+0.70*wedgeCompressed)
	albedo = tfomMixRGB(albedo, tipDustCol, scuff*0.55)
	albedo = tfomScaleScalarRGB(albedo, 0.90+0.14*microGrain+0.06*(speckle-0.5))
	albedo = tfomScaleScalarRGB(albedo, 1.0-0.28*porePit-0.24*seam)

	// Acoustic foam is deeply matte (~0.84..0.96), slightly compressed/burnished on worn peaks.
	roughness := tfomClamp01(0.86 + 0.08*(1.0-wedgeCompressed) + 0.05*porePit - 0.12*scuff + 0.04*(microGrain-0.5))

	// Strong AO inside deep acoustic wedge troughs, panel seams, and micro-pores.
	ao := tfomClamp01(0.32 + 0.68*math.Pow(wedgeProfile, 0.75) - 0.26*seam - 0.20*porePit)

	return tfomShaded{
		albedo:    tfomClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
	}
}

// tfomEvalSeafoam synthesizes lacy aerated ocean wave-crest sea-foam over translucent deep teal water
// with clustered multi-scale cellular bubbles.
func tfomEvalSeafoam(p tfomParams, u, v float64) tfomShaded {
	macroFreq := tfomIntFreq(3.0, p.scale, 1, 24)
	warpU := 0.09 * (tfomPeriodicFBM(u, v, macroFreq, macroFreq, 3, p.seed+211) - 0.5)
	warpV := 0.09 * (tfomPeriodicFBM(u, v, macroFreq, macroFreq, 3, p.seed+229) - 0.5)
	wu := u + warpU
	wv := v + warpV

	// Wave-crest swell bands driven by ridgeCount.
	waveBands := max(1, (p.ridgeCount+1)/2)
	waveSwell := 0.5 + 0.5*math.Sin(2.0*math.Pi*(wv*float64(waveBands)+0.35*tfomPeriodicFBM(wu, wv, macroFreq, macroFreq, 2, p.seed+241)))
	driftField := tfomPeriodicFBM(wu, wv, macroFreq*2, macroFreq*2, 4, p.seed+257)

	// Macro foam coverage: lacy ribbons concentrated along wave crests, dissipated slightly by wear.
	foamDensityField := 0.62*driftField + 0.38*waveSwell - 0.18*p.wear
	foamPatch := tfomSmoothstep(0.34, 0.68, foamDensityField)

	// Two cellular bubble layers (coarse lacy bubbles + fine aerated froth).
	coarseCells := tfomIntFreq(10.0, p.scale*p.cellDensity, 4, 64)
	fineCells := tfomIntFreq(26.0, p.scale*p.cellDensity, 8, 128)
	d1C, _, edgeC, idC := tfomPeriodicVoronoi(wu, wv, coarseCells, coarseCells, 0.90, p.seed+271)
	d1F, _, edgeF, _ := tfomPeriodicVoronoi(wu, wv, fineCells, fineCells, 0.88, p.seed+283)

	// Thin crisp lacy bubble walls (high near Voronoi edges, hollow inside large bubbles).
	wallWidthC := 0.06 + 0.14*(1.0-0.55*p.poreDepth) + 0.12*foamPatch
	coarseWeb := 1.0 - tfomSmoothstep(0.015, wallWidthC, edgeC)
	fineWeb := 1.0 - tfomSmoothstep(0.01, 0.09+0.10*(1.0-0.5*p.poreDepth), edgeF)

	// Popped open water windows inside larger cells when foamPatch is moderate.
	bubbleHole := tfomSmoothstep(0.18, 0.45, d1C) * (1.0 - 0.55*foamPatch) * (0.45 + 0.55*p.poreDepth)
	// Dense froth clusters at peak wave crests.
	denseFroth := tfomSmoothstep(0.62, 0.88, foamDensityField) * (0.65 + 0.35*fineWeb)
	foamWeb := tfomClamp01(math.Max(denseFroth, foamPatch*(0.78*coarseWeb+0.42*fineWeb)*(1.0-0.65*bubbleHole)))

	// Subtle water surface ripples in open water windows.
	waterRipple := tfomPeriodicFBM(u, v, tfomIntFreq(12.0, p.scale, 4, 64), tfomIntFreq(8.0, p.scale, 4, 48), 3, p.seed+307)
	bubbleRimBump := (1.0 - tfomSmoothstep(0.0, 0.16, d1F)) * 0.12 * foamWeb
	cellTint := (tfomHashFloat(idC) - 0.5) * 0.04

	// Height: low rippled water (~0.18..0.34), buoyant foam web & raised bubble walls (~0.52..0.95).
	waterH := 0.20 + 0.12*waveSwell + 0.06*(waterRipple-0.5)
	foamH := 0.52 + 0.36*foamWeb + 0.08*coarseWeb*foamPatch + bubbleRimBump
	height := tfomClamp01(tfomMix(waterH, foamH, foamWeb))

	// Albedo: deep translucent teal ocean water -> aerated cyan-turquoise subsurface -> crisp white foam.
	deepTeal := [3]float64{0.035, 0.185, 0.235}
	midTeal := [3]float64{0.075, 0.335, 0.385}
	subSurface := [3]float64{0.34, 0.65, 0.69}
	foamWhite := [3]float64{0.93 + cellTint, 0.96 + cellTint, 0.97}
	if p.wear > 0 {
		// Slight salt-spray / coastal olive-cream tint on aged dispersed foam.
		agedTint := [3]float64{0.84, 0.89, 0.86}
		foamWhite = tfomMixRGB(foamWhite, agedTint, p.wear*0.28)
	}

	waterCol := tfomMixRGB(deepTeal, midTeal, tfomClamp01(0.35*waveSwell+0.45*waterRipple+0.25*foamPatch))
	foamCol := tfomMixRGB(subSurface, foamWhite, tfomSmoothstep(0.15, 0.78, foamWeb))
	albedo := tfomMixRGB(waterCol, foamCol, foamWeb)

	// Roughness: glossy wet water (~0.12..0.22) vs aerated frothy bubbles (~0.36..0.58).
	roughness := tfomClamp01(tfomMix(0.14+0.07*waterRipple, 0.38+0.18*foamWeb+0.06*(1.0-coarseWeb), foamWeb))

	// AO: water is open (~0.92), bubble interiors and foam-edge undersides have soft shading.
	ao := tfomClamp01(0.95 - 0.32*foamWeb*(1.0-coarseWeb)*(0.4+0.6*p.poreDepth) - 0.14*foamPatch*(1.0-foamWeb))

	return tfomShaded{
		albedo:    tfomClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
	}
}

// tfomEvalStyrofoam synthesizes white expanded polystyrene (EPS) packing foam composed of tightly
// fused polygonal Voronoi beads with crisp micro-seams and subtle triple-junction gaps.
func tfomEvalStyrofoam(p tfomParams, u, v float64) tfomShaded {
	// Subtle organic warp so fused EPS pellets deform naturally against neighbors.
	warpFreq := tfomIntFreq(8.0, p.scale, 2, 48)
	wu := u + 0.008*(tfomPeriodicFBM(u, v, warpFreq, warpFreq, 2, p.seed+331)-0.5)
	wv := v + 0.008*(tfomPeriodicFBM(u, v, warpFreq, warpFreq, 2, p.seed+347)-0.5)

	beadFreq := tfomIntFreq(12.0, p.scale*p.cellDensity, 4, 80)
	d1, d2, edgeDist, cellID := tfomPeriodicVoronoi(wu, wv, beadFreq, beadFreq, 0.82, p.seed+359)

	// Secondary micro-grain on the molded polystyrene skin.
	skinFreq := tfomIntFreq(48.0, p.scale*p.cellDensity, 16, 192)
	skinNoise := tfomPeriodicFBM(u, v, skinFreq, skinFreq, 2, p.seed+373)

	// Crisp fused micro-seam between adjacent polygonal beads.
	seamWidth := 0.032 + 0.068*p.poreDepth
	seamMask := 1.0 - tfomSmoothstep(0.0, seamWidth, edgeDist)
	// Tiny dark void pits where 3 beads meet (high d1 and tiny edgeDist).
	tripleGap := seamMask * tfomSmoothstep(0.42, 0.72, d1) * (0.40 + 0.60*p.poreDepth)

	// Smooth pillowed dome profile across each fused EPS bead.
	beadDome := 1.0 - tfomSmoothstep(0.0, 0.65, d1)*0.22
	beadBevel := tfomSmoothstep(0.0, seamWidth*2.4, edgeDist)
	beadHeightShift := (tfomHashFloat(cellID) - 0.5) * 0.08
	beadTone := tfomHashFloat(tfomHashU64(cellID ^ 0x517cc1b727220a95))

	// Wear: crushed/dented beads, chipped edges, and dusty seam grime.
	dentNoise := tfomPeriodicFBM(u, v, tfomIntFreq(5.0, p.scale, 2, 24), tfomIntFreq(5.0, p.scale, 2, 24), 3, p.seed+389)
	dent := p.wear * tfomSmoothstep(0.55, 0.85, dentNoise)
	scuff := p.wear * (0.45 + 0.55*tfomPeriodicFBM(u, v, tfomIntFreq(16.0, p.scale, 4, 64), tfomIntFreq(16.0, p.scale, 4, 64), 2, p.seed+401))

	// Height: domed white beads (~0.70..0.96) dropping sharply into fused seams (~0.14..0.38).
	faceH := (0.76 + 0.16*beadDome + beadHeightShift + 0.03*(skinNoise-0.5)) * (1.0 - 0.22*dent)
	seamH := 0.24 - 0.12*p.poreDepth - 0.10*tripleGap
	height := tfomClamp01(tfomMix(seamH, faceH, beadBevel) - 0.14*tripleGap)

	// Albedo: bright cool-pearl white EPS with crisp cool-grey seam shadowing and optional wear grime.
	pearlA := [3]float64{0.915, 0.928, 0.942}
	pearlB := [3]float64{0.968, 0.974, 0.982}
	beadCol := tfomMixRGB(pearlA, pearlB, beadTone)
	beadCol = tfomScaleScalarRGB(beadCol, 0.96+0.05*skinNoise-0.05*dent)

	seamCol := [3]float64{0.66, 0.69, 0.73}
	grimeCol := [3]float64{0.56, 0.54, 0.49}
	seamCol = tfomMixRGB(seamCol, grimeCol, scuff*0.60)

	albedo := tfomMixRGB(beadCol, seamCol, seamMask*(0.45+0.40*p.poreDepth))
	albedo = tfomMixRGB(albedo, grimeCol, dent*0.18)
	albedo = tfomScaleScalarRGB(albedo, 1.0-0.38*tripleGap)

	// Roughness: satiny semi-matte molded bead faces (~0.48..0.60) vs rougher seams & scuffed areas (~0.76..0.88).
	_ = d2
	roughness := tfomClamp01(0.50 + 0.08*beadTone + 0.26*seamMask + 0.14*scuff + 0.05*(skinNoise-0.5))

	// AO: crisp dark occlusion in micro-seams and triple-junction pits, clean bright bead domes.
	ao := tfomClamp01(0.98 - 0.42*seamMask*(0.4+0.6*p.poreDepth) - 0.34*tripleGap - 0.08*dent)

	return tfomShaded{
		albedo:    tfomClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
	}
}

// tfomEvalSponge synthesizes porous golden-yellow open-cell kitchen/upholstery sponge foam
// with varied multi-scale round air cavities and soft matte roughness.
func tfomEvalSponge(p tfomParams, u, v float64) tfomShaded {
	// Organic domain warp so air cavities have natural rounded variation.
	warpFreq := tfomIntFreq(8.0, p.scale, 2, 40)
	wu := u + 0.022*(tfomPeriodicFBM(u, v, warpFreq, warpFreq, 2, p.seed+419)-0.5)
	wv := v + 0.022*(tfomPeriodicFBM(u, v, warpFreq, warpFreq, 2, p.seed+431)-0.5)

	// Three scales of round open-cell air cavities.
	fLarge := tfomIntFreq(7.0, p.scale*p.cellDensity, 3, 48)
	fMed := tfomIntFreq(16.0, p.scale*p.cellDensity, 6, 96)
	fSmall := tfomIntFreq(34.0, p.scale*p.cellDensity, 12, 160)

	d1L, _, _, idL := tfomPeriodicVoronoi(wu, wv, fLarge, fLarge, 0.88, p.seed+443)
	d1M, _, _, idM := tfomPeriodicVoronoi(wu, wv, fMed, fMed, 0.90, p.seed+457)
	d1S, _, _, idS := tfomPeriodicVoronoi(u, v, fSmall, fSmall, 0.86, p.seed+467)

	// Per-cell varied cavity presence and radii so pores are irregularly distributed and round.
	rL := 0.16 + 0.24*tfomHashFloat(idL)
	presentL := tfomSmoothstep(0.25, 0.40, tfomHashFloat(tfomHashU64(idL^0x9e3779b97f4a7c15)))
	cavL := (1.0 - tfomSmoothstep(rL*0.35, rL, d1L)) * presentL

	rM := 0.18 + 0.22*tfomHashFloat(idM)
	presentM := tfomSmoothstep(0.15, 0.30, tfomHashFloat(tfomHashU64(idM^0xbf58476d1ce4e5b9)))
	cavM := (1.0 - tfomSmoothstep(rM*0.35, rM, d1M)) * presentM

	rS := 0.20 + 0.18*tfomHashFloat(idS)
	cavS := 1.0 - tfomSmoothstep(rS*0.40, rS, d1S)

	// Combined cavity depth (large deepest, medium moderate, small shallow micro-cells).
	depthScale := 0.30 + 0.70*p.poreDepth
	cavity := tfomClamp01(math.Max(cavL, math.Max(0.75*cavM, 0.45*cavS)) * depthScale)

	// Fibrous open-cell foam matrix texture.
	fiber := tfomPeriodicFBM(u, v, tfomIntFreq(24.0, p.scale, 8, 128), tfomIntFreq(24.0, p.scale, 8, 128), 3, p.seed+479)
	wearPatch := tfomPeriodicFBM(u, v, tfomIntFreq(4.0, p.scale, 2, 24), tfomIntFreq(4.0, p.scale, 2, 24), 3, p.seed+491)
	stain := p.wear * tfomSmoothstep(0.35, 0.80, wearPatch)

	// Height: continuous golden sponge web (~0.78..0.92) punctured by deep concave air cavities.
	height := tfomClamp01(0.86 - 0.72*cavity + 0.06*(fiber-0.5) - 0.08*stain)

	// Albedo: warm golden-yellow sponge web with deep warm amber-ochre pore interiors.
	webLight := [3]float64{0.945, 0.795, 0.310}
	webMid := [3]float64{0.875, 0.695, 0.195}
	poreDeep := [3]float64{0.440, 0.275, 0.055}
	wornStain := [3]float64{0.560, 0.455, 0.240}

	albedo := tfomMixRGB(webMid, webLight, 0.35+0.65*fiber)
	albedo = tfomMixRGB(albedo, poreDeep, math.Pow(cavity, 0.82))
	albedo = tfomMixRGB(albedo, wornStain, stain*0.48)

	// Roughness: very soft matte open-cell sponge (~0.82..0.96).
	roughness := tfomClamp01(0.84 + 0.10*cavity + 0.05*(fiber-0.5) - 0.04*stain)

	// AO: deep cavity occlusion inside air pores, open bright web surface.
	ao := tfomClamp01(0.96 - 0.74*math.Pow(cavity, 0.85) - 0.08*stain)

	return tfomShaded{
		albedo:    tfomClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
	}
}

// tfomEvalEVA synthesizes matte dark tactical EVA foam / gym-mat diamond-textured shock-absorbing padding.
func tfomEvalEVA(p tfomParams, u, v float64) tfomShaded {
	// Even integer grid of alternating 90-degree diamond tread lozenges (strictly seamless).
	gridPairs := tfomIntFreq(float64(p.ridgeCount), p.scale, 1, 24)
	gridN := gridPairs * 2

	gxF := u * float64(gridN)
	gyF := v * float64(gridN)
	gx := tfomMod(int(math.Floor(gxF)), gridN)
	gy := tfomMod(int(math.Floor(gyF)), gridN)
	lx := gxF - math.Floor(gxF) - 0.5
	ly := gyF - math.Floor(gyF) - 0.5

	// Rotate local cell coordinates by +45 or -45 degrees in a checkerboard pattern for classic
	// tactical EVA / interlocking gym-mat diamond-bar tread.
	const invSqrt2 = 0.7071067811865476
	var rx, ry float64
	if (gx+gy)%2 == 0 {
		rx = (lx + ly) * invSqrt2
		ry = (-lx + ly) * invSqrt2
	} else {
		rx = (lx - ly) * invSqrt2
		ry = (lx + ly) * invSqrt2
	}

	// Elongated diamond-lozenge SDF (smoothly beveled raised tread pad).
	// Normalized L1-like diamond with stretched major axis along rx.
	dDiamond := math.Abs(rx)/0.44 + math.Abs(ry)/0.17
	// Also add a subtle secondary parallel rib in each cell for dense tactical grip.
	treadMask := 1.0 - tfomSmoothstep(0.76, 1.04, dDiamond)
	treadTop := 1.0 - tfomSmoothstep(0.50, 0.80, dDiamond)
	treadBaseHalo := (1.0 - tfomSmoothstep(0.92, 1.32, dDiamond)) * (1.0 - treadMask)

	// Fine closed-cell EVA rubbery micro-pebble stipple.
	pebbleFreq := tfomIntFreq(44.0, p.scale*p.cellDensity, 16, 192)
	d1Peb, _, _, _ := tfomPeriodicVoronoi(u, v, pebbleFreq, pebbleFreq, 0.85, p.seed+521)
	pebble := 1.0 - tfomSmoothstep(0.0, 0.55, d1Peb)
	microNoise := tfomPeriodicFBM(u, v, tfomIntFreq(32.0, p.scale, 8, 128), tfomIntFreq(32.0, p.scale, 8, 128), 2, p.seed+541)

	// Wear: abraded scuffs and subtle burnishing on raised diamond tread peaks + fine scratches.
	wearField := tfomPeriodicFBM(u, v, tfomIntFreq(5.0, p.scale, 2, 24), tfomIntFreq(5.0, p.scale, 2, 24), 3, p.seed+557)
	scratchNoise := tfomPeriodicRidgedFBM(u, v, tfomIntFreq(14.0, p.scale, 4, 64), tfomIntFreq(4.0, p.scale, 2, 24), 2, p.seed+571)
	scuff := p.wear * (0.65*treadTop*tfomSmoothstep(0.32, 0.78, wearField) + 0.35*tfomSmoothstep(0.78, 0.96, scratchNoise))
	scuff = tfomClamp01(scuff)

	// Height: flat recessed channel (~0.22..0.32) with crisp raised beveled diamond treads (~0.72..0.94).
	relief := 0.35 + 0.65*p.poreDepth
	baseH := 0.24 + 0.04*pebble + 0.03*(microNoise-0.5)
	treadH := 0.24 + 0.62*relief + 0.03*pebble - 0.06*scuff
	height := tfomClamp01(tfomMix(baseH, treadH, treadMask))

	// Albedo: tactical dark charcoal-slate EVA with slightly lighter abraded scuffs on tread peaks.
	channelCol := [3]float64{0.115, 0.125, 0.145}
	treadCol := [3]float64{0.158, 0.172, 0.198}
	scuffCol := [3]float64{0.285, 0.300, 0.330}

	albedo := tfomMixRGB(channelCol, treadCol, treadMask)
	albedo = tfomMixRGB(albedo, scuffCol, scuff*0.62)
	albedo = tfomScaleScalarRGB(albedo, 0.94+0.08*pebble+0.05*(microNoise-0.5))

	// Roughness: matte closed-cell EVA (~0.68..0.84), slightly smoother/burnished on worn tread tops.
	roughness := tfomClamp01(tfomMix(0.82, 0.68, treadMask) - 0.15*scuff + 0.05*(1.0-pebble))

	// AO: crisp contact occlusion hugging the base of each raised diamond tread.
	ao := tfomClamp01(0.84 + 0.14*treadMask - 0.34*treadBaseHalo*relief - 0.06*(1.0-pebble))

	return tfomShaded{
		albedo:    tfomClampRGB(albedo),
		height:    height,
		roughness: roughness,
		ao:        ao,
	}
}

// --- Strictly periodic seamless noise & Voronoi primitives ---

func tfomIntFreq(base, mult float64, minVal, maxVal int) int {
	v := int(math.Round(base * mult))
	if v < minVal {
		return minVal
	}
	if v > maxVal {
		return maxVal
	}
	return v
}

func tfomPeriodicNoise(u, v float64, freqX, freqY int, seed int64) float64 {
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

	x0 := tfomMod(ix, freqX)
	x1 := tfomMod(ix+1, freqX)
	y0 := tfomMod(iy, freqY)
	y1 := tfomMod(iy+1, freqY)

	n00 := tfomHashFloat(tfomHash2D(x0, y0, seed))
	n10 := tfomHashFloat(tfomHash2D(x1, y0, seed))
	n01 := tfomHashFloat(tfomHash2D(x0, y1, seed))
	n11 := tfomHashFloat(tfomHash2D(x1, y1, seed))

	nx0 := n00 + (n10-n00)*ux
	nx1 := n01 + (n11-n01)*ux
	return nx0 + (nx1-nx0)*uy
}

func tfomPeriodicFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := freqX, freqY
	for i := range octaves {
		sum += amp * tfomPeriodicNoise(u, v, fx, fy, seed+int64(i)*97)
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

func tfomPeriodicRidgedFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := freqX, freqY
	for i := range octaves {
		n := tfomPeriodicNoise(u, v, fx, fy, seed+int64(i)*131)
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

func tfomPeriodicVoronoi(u, v float64, cellsX, cellsY int, jitter float64, seed int64) (d1, d2, edgeDist float64, cellID uint64) {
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
			nx := tfomMod(cx+dx, cellsX)
			ny := tfomMod(cy+dy, cellsY)
			h1 := tfomHash2D(nx, ny, seed)
			h2 := tfomHash2D(nx, ny, seed+199)
			ox := 0.5 + (tfomHashFloat(h1)-0.5)*jitter
			oy := 0.5 + (tfomHashFloat(h2)-0.5)*jitter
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

func tfomHash2D(x, y int, seed int64) uint64 {
	h := uint64(seed) ^ 0x243f6a8885a308d3
	h ^= uint64(int64(x)) * 0x9e3779b97f4a7c15
	h = tfomHashU64(h)
	h ^= uint64(int64(y)) * 0xbf58476d1ce4e5b9
	return tfomHashU64(h)
}

func tfomHashU64(x uint64) uint64 {
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	return x
}

func tfomHashFloat(h uint64) float64 {
	return float64(h&0xffffff) / float64(0x1000000)
}

func tfomMod(a, n int) int {
	m := a % n
	if m < 0 {
		m += n
	}
	return m
}

func tfomSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := tfomClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tfomMix(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tfomMixRGB(a, b [3]float64, t float64) [3]float64 {
	t = tfomClamp01(t)
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tfomScaleScalarRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{c[0] * s, c[1] * s, c[2] * s}
}

func tfomClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tfomClampRGB(c [3]float64) [3]float64 {
	return [3]float64{tfomClamp01(c[0]), tfomClamp01(c[1]), tfomClamp01(c[2])}
}

func tfomQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tfomClamp01(v) * 255.0))
}

func tfomRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
