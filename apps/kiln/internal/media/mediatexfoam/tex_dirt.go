package mediatexfoam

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

// TexDirtStyle names a seamless procedural dirt and soil terrain style.
type TexDirtStyle string

const (
	TexDirtStyleLoam    TexDirtStyle = "loam"
	TexDirtStyleCracked TexDirtStyle = "cracked"
	TexDirtStylePlowed  TexDirtStyle = "plowed"
	TexDirtStyleTrail   TexDirtStyle = "trail"
	TexDirtStyleRedClay TexDirtStyle = "redclay"
)

// TexDirtMode names the primary output channel produced by texdirt.
type TexDirtMode string

const (
	TexDirtModeAlbedo    TexDirtMode = "albedo"
	TexDirtModeHeight    TexDirtMode = "height"
	TexDirtModeRoughness TexDirtMode = "roughness"
	TexDirtModeMask      TexDirtMode = "mask"
)

const (
	DefaultTexDirtWidth   = 512
	DefaultTexDirtHeight  = 512
	MinTexDirtDim         = 1
	MaxTexDirtDim         = 4096
	DefaultTexDirtStyle   = TexDirtStyleLoam
	DefaultTexDirtMode    = TexDirtModeAlbedo
	DefaultTexDirtScale   = 8.0
	MinTexDirtScale       = 1.0
	MaxTexDirtScale       = 64.0
	DefaultTexDirtPebbles = 0.25
	MinTexDirtPebbles     = 0.0
	MaxTexDirtPebbles     = 1.0
	DefaultTexDirtWet     = 0.0
	MinTexDirtWet         = 0.0
	MaxTexDirtWet         = 1.0
	DefaultTexDirtColor1  = "#6d4e35"
	DefaultTexDirtColor2  = "#3b281a"
	DefaultTexDirtSeed    = int64(1)
)

// ListTexDirtStyles returns all supported dirt styles in canonical order.
func ListTexDirtStyles() []string {
	return []string{
		string(TexDirtStyleLoam),
		string(TexDirtStyleCracked),
		string(TexDirtStylePlowed),
		string(TexDirtStyleTrail),
		string(TexDirtStyleRedClay),
	}
}

// ParseTexDirtStyle validates and normalizes a dirt style name.
func ParseTexDirtStyle(raw string) (TexDirtStyle, error) {
	s := TexDirtStyle(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case TexDirtStyleLoam, TexDirtStyleCracked, TexDirtStylePlowed, TexDirtStyleTrail, TexDirtStyleRedClay:
		return s, nil
	default:
		return "", fmt.Errorf("unknown gen tex dirt style %q (want %s)", raw, strings.Join(ListTexDirtStyles(), ", "))
	}
}

// ListTexDirtModes returns all supported output modes in canonical order.
func ListTexDirtModes() []string {
	return []string{
		string(TexDirtModeAlbedo),
		string(TexDirtModeHeight),
		string(TexDirtModeRoughness),
		string(TexDirtModeMask),
	}
}

// ParseTexDirtMode validates and normalizes a dirt output mode name.
func ParseTexDirtMode(raw string) (TexDirtMode, error) {
	m := TexDirtMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexDirtModeAlbedo, TexDirtModeHeight, TexDirtModeRoughness, TexDirtModeMask:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex dirt mode %q (want %s)", raw, strings.Join(ListTexDirtModes(), ", "))
	}
}

// TexDirtOptions configures GenerateTexDirt, GenerateTexDirtMaps, and GenerateTexDirtFile.
type TexDirtOptions struct {
	Width        int
	Height       int
	Style        TexDirtStyle
	Mode         TexDirtMode
	Scale        float64
	Pebbles      float64
	Wet          float64
	Color1       string
	Color2       string
	Seed         int64
	OutHeight    string
	OutRoughness string
	OutMask      string
}

// DefaultTexDirtOptions returns TexDirtOptions populated with defaults.
func DefaultTexDirtOptions() TexDirtOptions {
	return TexDirtOptions{
		Width:   DefaultTexDirtWidth,
		Height:  DefaultTexDirtHeight,
		Style:   DefaultTexDirtStyle,
		Mode:    DefaultTexDirtMode,
		Scale:   DefaultTexDirtScale,
		Pebbles: DefaultTexDirtPebbles,
		Wet:     DefaultTexDirtWet,
		Color1:  DefaultTexDirtColor1,
		Color2:  DefaultTexDirtColor2,
		Seed:    DefaultTexDirtSeed,
	}
}

// TexDirtMaps holds the primary mode image plus any requested auxiliary PBR maps.
type TexDirtMaps struct {
	Primary   *image.NRGBA
	Height    *image.NRGBA
	Roughness *image.NRGBA
	Mask      *image.NRGBA
}

// TexDirtReport summarizes a generated procedural dirt texture set.
type TexDirtReport struct {
	Output         string  `json:"output,omitempty"`
	OutHeight      string  `json:"outHeight,omitempty"`
	OutRoughness   string  `json:"outRoughness,omitempty"`
	OutMask        string  `json:"outMask,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Style          string  `json:"style"`
	Mode           string  `json:"mode"`
	Scale          float64 `json:"scale"`
	Pebbles        float64 `json:"pebbles"`
	Wet            float64 `json:"wet"`
	Seed           int64   `json:"seed"`
	MeanLuminance  float64 `json:"meanLuminance"`
	MeanRoughness  float64 `json:"meanRoughness"`
	ContrastStdDev float64 `json:"contrastStdDev"`
	HorizSeamMAE   float64 `json:"horizSeamMAE"`
	VertSeamMAE    float64 `json:"vertSeamMAE"`
}

type tdrtParams struct {
	width         int
	height        int
	style         TexDirtStyle
	mode          TexDirtMode
	scale         float64
	basePeriod    int
	pebbles       float64
	wet           float64
	color1        [3]float64
	color2        [3]float64
	seed          int64
	wantHeight    bool
	wantRoughness bool
	wantMask      bool
}

type tdrtSample struct {
	albedo    [3]float64
	height    float64
	roughness float64
	mask      float64
}

type tdrtVoronoi struct {
	f1        float64
	f2        float64
	edgeDist  float64
	cellHash  float64
	cellHash2 float64
	cellHash3 float64
	dx        float64
	dy        float64
}

// GenerateTexDirt synthesizes a single primary dirt texture matching opts.Mode.
func GenerateTexDirt(opts TexDirtOptions) (*image.NRGBA, TexDirtReport, error) {
	maps, report, err := GenerateTexDirtMaps(opts)
	if err != nil {
		return nil, TexDirtReport{}, err
	}
	return maps.Primary, report, nil
}

// GenerateTexDirtMaps synthesizes the primary mode image and any auxiliary maps
// requested via OutHeight, OutRoughness, or OutMask in a single deterministic pass.
func GenerateTexDirtMaps(opts TexDirtOptions) (TexDirtMaps, TexDirtReport, error) {
	p, err := tdrtResolveParams(opts)
	if err != nil {
		return TexDirtMaps{}, TexDirtReport{}, err
	}

	primary := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	var heightImg, roughImg, maskImg *image.NRGBA
	if p.wantHeight {
		heightImg = image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	}
	if p.wantRoughness {
		roughImg = image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	}
	if p.wantMask {
		maskImg = image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	}

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	lumaSum := 0.0
	lumaSqSum := 0.0
	roughSum := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * primary.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := tdrtEval(p, u, v)

			roughSum += s.roughness

			var r8, g8, b8 uint8
			switch p.mode {
			case TexDirtModeHeight:
				q := tdrtQuantizeU8(s.height)
				r8, g8, b8 = q, q, q
			case TexDirtModeRoughness:
				q := tdrtQuantizeU8(s.roughness)
				r8, g8, b8 = q, q, q
			case TexDirtModeMask:
				q := tdrtQuantizeU8(s.mask)
				r8, g8, b8 = q, q, q
			default: // TexDirtModeAlbedo
				r8 = tdrtQuantizeU8(s.albedo[0])
				g8 = tdrtQuantizeU8(s.albedo[1])
				b8 = tdrtQuantizeU8(s.albedo[2])
			}

			o := rowOff + x*4
			primary.Pix[o+0] = r8
			primary.Pix[o+1] = g8
			primary.Pix[o+2] = b8
			primary.Pix[o+3] = 255

			if heightImg != nil {
				q := tdrtQuantizeU8(s.height)
				heightImg.Pix[o+0] = q
				heightImg.Pix[o+1] = q
				heightImg.Pix[o+2] = q
				heightImg.Pix[o+3] = 255
			}
			if roughImg != nil {
				q := tdrtQuantizeU8(s.roughness)
				roughImg.Pix[o+0] = q
				roughImg.Pix[o+1] = q
				roughImg.Pix[o+2] = q
				roughImg.Pix[o+3] = 255
			}
			if maskImg != nil {
				q := tdrtQuantizeU8(s.mask)
				maskImg.Pix[o+0] = q
				maskImg.Pix[o+1] = q
				maskImg.Pix[o+2] = q
				maskImg.Pix[o+3] = 255
			}

			luma := (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
			lumaSum += luma
			lumaSqSum += luma * luma
		}
	}

	totalPx := float64(p.width * p.height)
	meanLuma := lumaSum / totalPx
	variance := lumaSqSum/totalPx - meanLuma*meanLuma
	if variance < 0 {
		variance = 0
	}

	hSeam, vSeam := tdrtSeamMAE(primary)

	report := TexDirtReport{
		Width:          p.width,
		Height:         p.height,
		Style:          string(p.style),
		Mode:           string(p.mode),
		Scale:          tdrtRound6(p.scale),
		Pebbles:        tdrtRound6(p.pebbles),
		Wet:            tdrtRound6(p.wet),
		Seed:           p.seed,
		MeanLuminance:  tdrtRound6(meanLuma),
		MeanRoughness:  tdrtRound6(roughSum / totalPx),
		ContrastStdDev: tdrtRound6(math.Sqrt(variance)),
		HorizSeamMAE:   tdrtRound6(hSeam),
		VertSeamMAE:    tdrtRound6(vSeam),
	}
	return TexDirtMaps{
		Primary:   primary,
		Height:    heightImg,
		Roughness: roughImg,
		Mask:      maskImg,
	}, report, nil
}

// GenerateTexDirtFile synthesizes dirt texture(s) and writes PNG output(s).
func GenerateTexDirtFile(outPath string, opts TexDirtOptions) (TexDirtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexDirtReport{}, fmt.Errorf("media: output path is required")
	}
	maps, report, err := GenerateTexDirtMaps(opts)
	if err != nil {
		return TexDirtReport{}, err
	}
	if err := tdrtWritePNGFile(outPath, maps.Primary); err != nil {
		return TexDirtReport{}, err
	}
	report.Output = outPath

	if p := strings.TrimSpace(opts.OutHeight); p != "" && maps.Height != nil {
		if err := tdrtWritePNGFile(p, maps.Height); err != nil {
			return TexDirtReport{}, err
		}
		report.OutHeight = p
	}
	if p := strings.TrimSpace(opts.OutRoughness); p != "" && maps.Roughness != nil {
		if err := tdrtWritePNGFile(p, maps.Roughness); err != nil {
			return TexDirtReport{}, err
		}
		report.OutRoughness = p
	}
	if p := strings.TrimSpace(opts.OutMask); p != "" && maps.Mask != nil {
		if err := tdrtWritePNGFile(p, maps.Mask); err != nil {
			return TexDirtReport{}, err
		}
		report.OutMask = p
	}

	return report, nil
}

func tdrtWritePNGFile(outPath string, img *image.NRGBA) error {
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(outPath, img)
}

func tdrtResolveParams(opts TexDirtOptions) (tdrtParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexDirtWidth
	}
	if w < MinTexDirtDim || w > MaxTexDirtDim {
		return tdrtParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexDirtDim, MaxTexDirtDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexDirtHeight
	}
	if h < MinTexDirtDim || h > MaxTexDirtDim {
		return tdrtParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexDirtDim, MaxTexDirtDim, h)
	}

	style := opts.Style
	if strings.TrimSpace(string(style)) == "" {
		style = DefaultTexDirtStyle
	}
	style, err := ParseTexDirtStyle(string(style))
	if err != nil {
		return tdrtParams{}, fmt.Errorf("media: %w", err)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexDirtMode
	}
	mode, err = ParseTexDirtMode(string(mode))
	if err != nil {
		return tdrtParams{}, fmt.Errorf("media: %w", err)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexDirtScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < MinTexDirtScale || scale > MaxTexDirtScale {
		return tdrtParams{}, fmt.Errorf("media: scale must be between %g and %g, got %v", MinTexDirtScale, MaxTexDirtScale, scale)
	}

	pebbles := opts.Pebbles
	if math.IsNaN(pebbles) || math.IsInf(pebbles, 0) || pebbles < MinTexDirtPebbles || pebbles > MaxTexDirtPebbles {
		return tdrtParams{}, fmt.Errorf("media: pebbles must be between %g and %g, got %v", MinTexDirtPebbles, MaxTexDirtPebbles, pebbles)
	}

	wet := opts.Wet
	if math.IsNaN(wet) || math.IsInf(wet, 0) || wet < MinTexDirtWet || wet > MaxTexDirtWet {
		return tdrtParams{}, fmt.Errorf("media: wet must be between %g and %g, got %v", MinTexDirtWet, MaxTexDirtWet, wet)
	}

	c1Str := opts.Color1
	if strings.TrimSpace(c1Str) == "" {
		c1Str = DefaultTexDirtColor1
	}
	c1, err := tdrtParseHexRGB(c1Str)
	if err != nil {
		return tdrtParams{}, diag.Usagef("-color1: %v", err)
	}

	c2Str := opts.Color2
	if strings.TrimSpace(c2Str) == "" {
		c2Str = DefaultTexDirtColor2
	}
	c2, err := tdrtParseHexRGB(c2Str)
	if err != nil {
		return tdrtParams{}, diag.Usagef("-color2: %v", err)
	}

	baseP := max(1, int(math.Round(scale)))

	return tdrtParams{
		width:         w,
		height:        h,
		style:         style,
		mode:          mode,
		scale:         scale,
		basePeriod:    baseP,
		pebbles:       pebbles,
		wet:           wet,
		color1:        c1,
		color2:        c2,
		seed:          opts.Seed,
		wantHeight:    strings.TrimSpace(opts.OutHeight) != "",
		wantRoughness: strings.TrimSpace(opts.OutRoughness) != "",
		wantMask:      strings.TrimSpace(opts.OutMask) != "",
	}, nil
}

// tdrtEval evaluates a single seamless terrain dirt sample at periodic UV (u, v) in [0, 1)^2.
func tdrtEval(p tdrtParams, u, v float64) tdrtSample {
	u = tdrtWrap01(u)
	v = tdrtWrap01(v)

	var s tdrtSample
	switch p.style {
	case TexDirtStyleCracked:
		s = tdrtEvalCracked(p, u, v)
	case TexDirtStylePlowed:
		s = tdrtEvalPlowed(p, u, v)
	case TexDirtStyleTrail:
		s = tdrtEvalTrail(p, u, v)
	case TexDirtStyleRedClay:
		s = tdrtEvalRedClay(p, u, v)
	default: // TexDirtStyleLoam
		s = tdrtEvalLoam(p, u, v)
	}

	if p.wet > 0 {
		s = tdrtApplyWetness(p, u, v, s)
	}

	s.albedo[0] = tdrtClamp01(s.albedo[0])
	s.albedo[1] = tdrtClamp01(s.albedo[1])
	s.albedo[2] = tdrtClamp01(s.albedo[2])
	s.height = tdrtClamp01(s.height)
	s.roughness = tdrtClamp01(s.roughness)
	s.mask = tdrtClamp01(s.mask)
	return s
}

// tdrtEvalLoam synthesizes rich woodland loam with crumbly clods, embedded pebbles, and organic leaf-litter flecks.
func tdrtEvalLoam(p tdrtParams, u, v float64) tdrtSample {
	bp := p.basePeriod
	s0 := uint64(p.seed)

	// Multi-scale soil FBM for macro undulations and micro crumb texture.
	macro := tdrtPeriodicFBM(u, v, bp, bp, 4, 0.55, s0^0x11a5)
	crumb := tdrtPeriodicFBM(u, v, bp*3, bp*3, 4, 0.58, s0^0x29c3)
	grit := tdrtPeriodicFBM(u, v, bp*7, bp*7, 2, 0.50, s0^0x44f1)

	// Organic soil clods via domain-warped periodic Voronoi.
	wu := tdrtWrap01(u + (macro-0.5)*0.035)
	wv := tdrtWrap01(v + (crumb-0.5)*0.035)
	clod := tdrtPeriodicVoronoi(wu, wv, bp*2, bp*2, 0.85, s0^0x61b7)
	clodDome := tdrtSmoothstep(0.68, 0.08, clod.f1)
	clodCrevice := tdrtSmoothstep(0.0, 0.16, clod.edgeDist)

	// Base soil height combining macro mounds, rounded clods, and fine crumbs.
	height := 0.24 + 0.28*macro + 0.24*clodDome*clodCrevice + 0.14*crumb + 0.06*grit

	// Soil color blend between color2 (deep humus) and color1 (rich brown loam).
	tone := tdrtClamp01(0.20 + 0.45*macro + 0.25*clod.cellHash + 0.20*crumb - 0.15)
	col := tdrtLerpRGB(p.color2, p.color1, tone)

	// Crevice AO darkening between soil clods.
	ao := 0.68 + 0.32*clodCrevice
	col = tdrtScaleRGB(col, ao)

	// Fine organic leaf-litter and twig flecks scattered in humus pockets.
	fleckV := tdrtPeriodicVoronoi(u, v, bp*6, bp*6, 0.92, s0^0x883d)
	fleckMask := 0.0
	if fleckV.cellHash > 0.72 {
		// Elongated organic fleck orientation per cell.
		ang := fleckV.cellHash2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := fleckV.dx*ca - fleckV.dy*sa
		ry := fleckV.dx*sa + fleckV.dy*ca
		ell := math.Hypot(rx*1.4, ry*3.2)
		fleckMask = tdrtSmoothstep(0.36, 0.16, ell)
	}
	if fleckMask > 0 {
		litterCol := [3]float64{
			tdrtClamp01(p.color1[0]*1.18 + 0.08),
			tdrtClamp01(p.color1[1]*1.04 + 0.05),
			tdrtClamp01(p.color1[2]*0.78 + 0.01),
		}
		col = tdrtLerpRGB(col, litterCol, fleckMask*0.65)
		height = tdrtClamp01(height + fleckMask*0.03)
	}

	rough := 0.88 + 0.07*(1.0-clodCrevice) + 0.04*(grit-0.5)
	mask := tdrtClamp01(clodDome*clodCrevice*0.75 + fleckMask*0.25)

	// Embedded pebbles.
	pebH, pebMask, pebCol, pebRough := tdrtEvalPebbles(u, v, bp, p.pebbles, p.color1, p.color2, s0^0x9f11)
	if pebMask > 0 {
		col = tdrtLerpRGB(col, pebCol, pebMask)
		height = math.Max(height, 0.42+pebH*0.52)
		rough = tdrtLerp(rough, pebRough, pebMask)
		mask = math.Max(mask, pebMask)
	}

	return tdrtSample{
		albedo:    col,
		height:    height,
		roughness: tdrtClamp01(rough),
		mask:      mask,
	}
}

// tdrtEvalCracked synthesizes sun-baked arid polygonal cracked clay plates with curled edges and deep fissures.
func tdrtEvalCracked(p tdrtParams, u, v float64) tdrtSample {
	bp := p.basePeriod
	s0 := uint64(p.seed)

	// Domain warp so polygonal crack lines meander organically like dried mud.
	wx := tdrtPeriodicFBM(u, v, bp*2, bp*2, 3, 0.55, s0^0x3109) - 0.5
	wy := tdrtPeriodicFBM(u, v, bp*2, bp*2, 3, 0.55, s0^0x77b1) - 0.5
	warpAmp := 0.18 / float64(bp)
	wu := tdrtWrap01(u + wx*warpAmp)
	wv := tdrtWrap01(v + wy*warpAmp)

	// Primary clay plates (Voronoi distance-to-edge).
	plate := tdrtPeriodicVoronoi(wu, wv, bp, bp, 0.88, s0^0x1337)
	// Secondary hairline sub-cracks inside larger plates.
	sub := tdrtPeriodicVoronoi(wu, wv, bp*2, bp*2, 0.90, s0^0x517c)

	// Crack width varies slightly with low-frequency noise for natural breakage.
	widthMod := 0.8 + 0.4*tdrtPeriodicFBM(u, v, bp, bp, 2, 0.5, s0^0x4a2e)
	crackW := 0.055 * widthMod
	mainPlate := tdrtSmoothstep(crackW*0.45, crackW*1.65, plate.edgeDist)
	subPlate := tdrtSmoothstep(crackW*0.25, crackW*0.95, sub.edgeDist)
	// Sub-cracks are shallower than primary fissures.
	plateMask := mainPlate * (0.38 + 0.62*subPlate)

	// Curled dried edges: plates lift slightly near the fissure rim and cup gently in the center.
	edgeRim := tdrtSmoothstep(crackW*1.1, crackW*2.6, plate.edgeDist) *
		tdrtSmoothstep(0.45, crackW*2.2, plate.edgeDist)
	cupping := 0.09 * tdrtClamp01(1.0-plate.f1*1.15)
	crust := tdrtPeriodicFBM(u, v, bp*4, bp*4, 4, 0.55, s0^0x88ef)
	silt := tdrtPeriodicFBM(u, v, bp*8, bp*8, 2, 0.5, s0^0xaa13)

	// Height: deep 0.04..0.14 fissures, high 0.62..0.90 curled plates.
	plateHeight := 0.66 - cupping + 0.16*edgeRim + 0.08*(plate.cellHash-0.5) + 0.09*(crust-0.5) + 0.03*(silt-0.5)
	fissureHeight := 0.06 + 0.08*crust
	height := tdrtLerp(fissureHeight, plateHeight, plateMask)

	// Color: sun-baked dusty light clay on curled rims, base color1/color2 on plates, deep shadowed fissures.
	dustyTop := [3]float64{
		tdrtClamp01(p.color1[0]*1.22 + 0.09),
		tdrtClamp01(p.color1[1]*1.18 + 0.07),
		tdrtClamp01(p.color1[2]*1.12 + 0.05),
	}
	plateTone := tdrtClamp01(0.35 + 0.35*plate.cellHash + 0.25*crust + 0.20*edgeRim)
	plateCol := tdrtLerpRGB(p.color2, dustyTop, plateTone)
	fissureCol := tdrtScaleRGB(p.color2, 0.32)
	col := tdrtLerpRGB(fissureCol, plateCol, plateMask)

	// Ultra-matte baked clay (~0.90-0.96), slightly rougher inside dusty fissures.
	rough := tdrtLerp(0.96, 0.89+0.05*crust+0.03*edgeRim, plateMask)
	mask := plateMask

	// Sparse embedded pebbles / dry grit chunks (scaled down slightly on cracked clay).
	pebH, pebMask, pebCol, pebRough := tdrtEvalPebbles(u, v, bp, p.pebbles*0.65, p.color1, p.color2, s0^0xc0d5)
	if pebMask > 0 {
		col = tdrtLerpRGB(col, pebCol, pebMask)
		height = math.Max(height, 0.48+pebH*0.44)
		rough = tdrtLerp(rough, pebRough, pebMask)
		mask = math.Max(mask, pebMask)
	}

	return tdrtSample{
		albedo:    col,
		height:    height,
		roughness: tdrtClamp01(rough),
		mask:      mask,
	}
}

// tdrtEvalPlowed synthesizes agricultural farmland tilled soil furrows with raised ridges and cloddy troughs.
func tdrtEvalPlowed(p tdrtParams, u, v float64) tdrtSample {
	bp := p.basePeriod
	s0 := uint64(p.seed)

	// Gentle periodic wander along furrow length (u) so tilled rows feel natural.
	wander := (tdrtPeriodicFBM(u, v, max(1, bp/2), bp, 3, 0.5, s0^0x2345) - 0.5) * (0.28 / float64(bp))
	rowPhase := tdrtWrap01((v+wander)*float64(bp)) * 2.0 * math.Pi

	// Asymmetric ridge profile: rounded earthen crown with narrower trough.
	wave := 0.5 + 0.5*math.Cos(rowPhase)
	ridge := math.Pow(wave, 0.72)

	// Longitudinal harrow drag streaks along u, finer across v.
	harrow := tdrtPeriodicFBM(u, v, bp, bp*4, 3, 0.55, s0^0x6789)
	// Cloddy soil breakup from periodic Voronoi.
	clod := tdrtPeriodicVoronoi(u, v, bp*2, bp*3, 0.86, s0^0x9abc)
	clodDome := tdrtSmoothstep(0.66, 0.12, clod.f1)
	clodEdge := tdrtSmoothstep(0.0, 0.18, clod.edgeDist)
	fineSoil := tdrtPeriodicFBM(u, v, bp*5, bp*5, 3, 0.55, s0^0xdef0)

	// Height: strong furrow ridge + clods on crests + harrow striations.
	height := 0.10 + 0.56*ridge + 0.18*clodDome*clodEdge + 0.10*harrow + 0.06*fineSoil

	// Color: sun-dried lighter earth on ridge crests, darker shaded soil in furrow troughs.
	tone := tdrtClamp01(0.15 + 0.58*ridge + 0.18*(clod.cellHash-0.5) + 0.16*harrow + 0.10*(fineSoil-0.5))
	col := tdrtLerpRGB(p.color2, p.color1, tone)

	// Ambient occlusion in furrow troughs and clod crevices.
	troughAO := 0.62 + 0.38*tdrtSmoothstep(0.05, 0.55, ridge)
	clodAO := 0.82 + 0.18*clodEdge
	col = tdrtScaleRGB(col, troughAO*clodAO)

	rough := 0.89 + 0.06*(1.0-ridge) + 0.04*(fineSoil-0.5)
	mask := tdrtClamp01(ridge*0.72 + clodDome*clodEdge*0.28)

	// Scattered field stones & clod pebbles.
	pebH, pebMask, pebCol, pebRough := tdrtEvalPebbles(u, v, bp, p.pebbles, p.color1, p.color2, s0^0x55aa)
	if pebMask > 0 {
		col = tdrtLerpRGB(col, pebCol, pebMask)
		height = math.Max(height, 0.35+pebH*0.52)
		rough = tdrtLerp(rough, pebRough, pebMask)
		mask = math.Max(mask, pebMask)
	}

	return tdrtSample{
		albedo:    col,
		height:    height,
		roughness: tdrtClamp01(rough),
		mask:      mask,
	}
}

// tdrtEvalTrail synthesizes a packed dusty footpath / wagon-track with compacted ruts and gravelly shoulders.
func tdrtEvalTrail(p tdrtParams, u, v float64) tdrtSample {
	bp := p.basePeriod
	s0 := uint64(p.seed)

	// Periodic meander along the trail (v axis) so the road tiles seamlessly vertically and horizontally.
	meander := 0.045*math.Sin(2.0*math.Pi*v+0.7) +
		0.025*math.Cos(4.0*math.Pi*v+1.9) +
		0.03*(tdrtPeriodicFBM(0.25, v, 1, max(1, bp/2), 3, 0.5, s0^0x1928)-0.5)
	du := tdrtWrap01(u+meander) - 0.5 // [-0.5, 0.5) across road width

	// Dual compacted wheel-ruts around |du| ≈ 0.19, raised center crown at du ≈ 0, loose shoulders for |du| > 0.32.
	rutLeft := math.Exp(-math.Pow((du+0.19)/0.085, 2.0))
	rutRight := math.Exp(-math.Pow((du-0.19)/0.085, 2.0))
	rutMask := tdrtClamp01(rutLeft + rutRight)

	shoulderMask := tdrtSmoothstep(0.25, 0.44, math.Abs(du))
	centerCrown := math.Exp(-math.Pow(du/0.09, 2.0))

	// Longitudinal wheel drag streaks inside ruts vs bumpy soil on shoulders.
	drag := tdrtPeriodicFBM(u, v, bp*3, max(1, bp/2), 3, 0.55, s0^0x3b4c)
	dust := tdrtPeriodicFBM(u, v, bp*2, bp*2, 4, 0.55, s0^0x5d6e)
	grit := tdrtPeriodicFBM(u, v, bp*6, bp*6, 3, 0.55, s0^0x7f80)

	// Height: depressed compacted ruts, slightly elevated center crown and rough outer shoulders.
	height := 0.52 - 0.30*rutMask + 0.10*centerCrown + 0.14*shoulderMask*dust + 0.07*drag*(0.3+0.7*rutMask) + 0.06*grit

	// Color: dusty light packed earth along trail, slightly darker compacted rut floor, warmer earth on shoulders.
	dustyTrail := [3]float64{
		tdrtClamp01(p.color1[0]*1.18 + 0.08),
		tdrtClamp01(p.color1[1]*1.15 + 0.07),
		tdrtClamp01(p.color1[2]*1.08 + 0.05),
	}
	tone := tdrtClamp01(0.42 + 0.25*dust + 0.18*drag - 0.22*rutMask - 0.15*shoulderMask)
	col := tdrtLerpRGB(p.color2, dustyTrail, tone)

	// Subtle wheel-rut shadow darkening.
	col = tdrtScaleRGB(col, 1.0-0.14*rutMask)

	// Roughness: compacted ruts are smoother than dusty loose shoulders.
	rough := 0.90 - 0.12*rutMask + 0.05*shoulderMask + 0.04*(grit-0.5)
	mask := tdrtClamp01(0.20 + 0.55*(1.0-rutMask) + 0.25*shoulderMask)

	// Gravel & pebbles concentrate more heavily on the loose shoulders and center crown than in smooth ruts.
	pebbleDensity := tdrtClamp01(p.pebbles * (0.45 + 1.15*shoulderMask + 0.35*centerCrown))
	pebH, pebMask, pebCol, pebRough := tdrtEvalPebbles(u, v, bp, pebbleDensity, p.color1, p.color2, s0^0x91a2)
	if pebMask > 0 {
		col = tdrtLerpRGB(col, pebCol, pebMask)
		height = math.Max(height, 0.36+pebH*0.54)
		rough = tdrtLerp(rough, pebRough, pebMask)
		mask = math.Max(mask, pebMask)
	}

	return tdrtSample{
		albedo:    col,
		height:    height,
		roughness: tdrtClamp01(rough),
		mask:      mask,
	}
}

// tdrtEvalRedClay synthesizes warm iron-rich terracotta/canyon red earth with striated mineral bands and scattered stones.
func tdrtEvalRedClay(p tdrtParams, u, v float64) tdrtSample {
	bp := p.basePeriod
	s0 := uint64(p.seed)

	// Geological mineral strata warp: periodic FBM displacing horizontal sedimentary bands.
	warp := tdrtPeriodicFBM(u, v, bp, bp, 4, 0.55, s0^0x4123)
	strataFreq := float64(max(2, bp))
	bandPhase := (v*strataFreq + (warp-0.5)*1.8) * 2.0 * math.Pi
	strata := 0.5 + 0.5*math.Sin(bandPhase)
	strataFine := 0.5 + 0.5*math.Sin(bandPhase*2.0+1.1+warp*2.5)

	// Wind-scoured anisotropic surface grit.
	scour := tdrtPeriodicFBM(u, v, bp*2, bp*5, 4, 0.58, s0^0x6345)
	micro := tdrtPeriodicFBM(u, v, bp*6, bp*6, 2, 0.50, s0^0x8567)

	// Hardened clay ledges via Voronoi fracture.
	ledge := tdrtPeriodicVoronoi(u, v, bp*2, bp*2, 0.80, s0^0xa789)
	ledgeRim := tdrtSmoothstep(0.02, 0.22, ledge.edgeDist)

	height := 0.22 + 0.30*strata + 0.14*strataFine + 0.18*scour + 0.10*ledgeRim + 0.06*micro

	// Warm iron-oxide terracotta modulation blended with user color1/color2.
	terraHi := [3]float64{
		tdrtClamp01(p.color1[0]*1.16 + 0.16),
		tdrtClamp01(p.color1[1]*0.92 + 0.04),
		tdrtClamp01(p.color1[2] * 0.74),
	}
	terraLo := [3]float64{
		tdrtClamp01(p.color2[0]*1.14 + 0.08),
		tdrtClamp01(p.color2[1] * 0.82),
		tdrtClamp01(p.color2[2] * 0.68),
	}
	ochreBand := [3]float64{
		tdrtClamp01(terraHi[0]*1.08 + 0.05),
		tdrtClamp01(terraHi[1]*1.18 + 0.06),
		tdrtClamp01(terraHi[2]*0.95 + 0.02),
	}

	tone := tdrtClamp01(0.20 + 0.45*strata + 0.20*scour + 0.15*ledgeRim)
	col := tdrtLerpRGB(terraLo, terraHi, tone)
	// Dusty pale-ochre mineral striations along raised bands.
	col = tdrtLerpRGB(col, ochreBand, tdrtSmoothstep(0.55, 0.92, strataFine)*0.38)
	col = tdrtScaleRGB(col, 0.78+0.22*ledgeRim)

	rough := 0.87 + 0.07*(1.0-strata) + 0.05*(micro-0.5)
	mask := tdrtClamp01(0.45*strata + 0.35*ledgeRim + 0.20*strataFine)

	// Scattered canyon stones / pebbles.
	pebH, pebMask, pebCol, pebRough := tdrtEvalPebbles(u, v, bp, p.pebbles, terraHi, terraLo, s0^0xc9ab)
	if pebMask > 0 {
		col = tdrtLerpRGB(col, pebCol, pebMask)
		height = math.Max(height, 0.40+pebH*0.52)
		rough = tdrtLerp(rough, pebRough, pebMask)
		mask = math.Max(mask, pebMask)
	}

	return tdrtSample{
		albedo:    col,
		height:    height,
		roughness: tdrtClamp01(rough),
		mask:      mask,
	}
}

// tdrtEvalPebbles evaluates two periodic scales of embedded small pebbles/gravel.
func tdrtEvalPebbles(u, v float64, baseP int, density float64, c1, c2 [3]float64, seed uint64) (height, mask float64, col [3]float64, rough float64) {
	if density <= 0 {
		return 0, 0, [3]float64{}, 0.8
	}

	// Layer 1: medium rounded pebbles; Layer 2: smaller gravel grit.
	h1, m1, col1, r1 := tdrtEvalPebbleLayer(u, v, baseP*3, density, c1, c2, seed^0x1010)
	h2, m2, col2, r2 := tdrtEvalPebbleLayer(u, v, baseP*5, density*0.85, c1, c2, seed^0x2020)

	if m2 > m1 {
		return h2, m2, col2, r2
	}
	return h1, m1, col1, r1
}

func tdrtEvalPebbleLayer(u, v float64, period int, density float64, c1, c2 [3]float64, seed uint64) (height, mask float64, col [3]float64, rough float64) {
	vor := tdrtPeriodicVoronoi(u, v, period, period, 0.88, seed)
	// Only a fraction of cells spawn a pebble, proportional to density.
	if vor.cellHash >= density*0.72 {
		return 0, 0, [3]float64{}, 0.8
	}

	// Elliptical pebble shape with per-stone rotation and aspect ratio.
	ang := vor.cellHash2 * math.Pi
	ca, sa := math.Cos(ang), math.Sin(ang)
	rx := vor.dx*ca - vor.dy*sa
	ry := vor.dx*sa + vor.dy*ca
	aspect := 1.0 + 0.65*vor.cellHash3
	radius := 0.22 + 0.16*vor.cellHash2
	dist := math.Hypot(rx, ry*aspect) / radius
	if dist >= 1.0 {
		return 0, 0, [3]float64{}, 0.8
	}

	mask = tdrtSmoothstep(1.0, 0.72, dist)
	// Smooth hemispherical stone dome profile.
	dome := math.Sqrt(math.Max(0.0, 1.0-dist*dist))
	height = dome

	// Neutral/mineral stone tint slightly desaturated and lighter/cooler than raw dirt.
	lumaBase := 0.2126*c1[0] + 0.7152*c1[1] + 0.0722*c1[2]
	stoneVal := tdrtClamp01(0.32 + 0.36*vor.cellHash2 + 0.20*lumaBase)
	mineral := [3]float64{
		tdrtClamp01(stoneVal*0.98 + c1[0]*0.12),
		tdrtClamp01(stoneVal*0.95 + c1[1]*0.10),
		tdrtClamp01(stoneVal*0.90 + c2[2]*0.12),
	}
	// Subtle dome shading so pebbles read as 3D rounded stones.
	col = tdrtScaleRGB(mineral, 0.78+0.28*dome)
	rough = 0.56 + 0.18*vor.cellHash3
	return height, mask, col, rough
}

// tdrtApplyWetness darkens soil albedo and lowers roughness with water pooling in low crevices/fissures/ruts.
func tdrtApplyWetness(p tdrtParams, u, v float64, s tdrtSample) tdrtSample {
	w := p.wet
	// Low-frequency moisture patchiness so wet soil looks natural rather than uniform.
	patch := tdrtPeriodicFBM(u, v, max(1, p.basePeriod/2), max(1, p.basePeriod/2), 3, 0.5, uint64(p.seed)^0xd00d)
	// Water pools first in low-height crevices, troughs, fissures, and wheel ruts.
	waterLevel := w*0.78 + (patch-0.5)*0.16*w
	puddle := tdrtSmoothstep(waterLevel+0.12, waterLevel-0.10, s.height) * tdrtSmoothstep(0.05, 0.45, w)

	// Overall dampness affects all soil, stronger in low areas.
	damp := tdrtClamp01(w*(0.65+0.35*(1.0-s.height)) + puddle*0.35)

	// Wet soil absorbs more light (albedo darkens and becomes slightly richer).
	darken := 1.0 - 0.52*damp
	s.albedo[0] = tdrtClamp01(s.albedo[0] * darken)
	s.albedo[1] = tdrtClamp01(s.albedo[1] * darken * (1.0 - 0.04*damp))
	s.albedo[2] = tdrtClamp01(s.albedo[2] * darken * (1.0 - 0.08*damp))

	// Standing mud/puddle flattens micro-height slightly.
	if puddle > 0 {
		s.height = tdrtLerp(s.height, math.Max(s.height, waterLevel*0.85), puddle*0.45)
	}

	// Roughness drops sharply from matte dry dust (~0.90) to damp earth (~0.45) and glossy puddles (~0.10).
	dampRough := tdrtLerp(s.roughness, 0.34+0.12*(1.0-w), damp)
	s.roughness = tdrtLerp(dampRough, 0.09+0.05*(1.0-w), puddle)
	return s
}

// --- Periodic Tileable Noise & Voronoi Primitives ---

func tdrtPeriodicFBM(u, v float64, basePx, basePy, octaves int, persistence float64, seed uint64) float64 {
	sum := 0.0
	amp := 1.0
	norm := 0.0
	px := max(1, basePx)
	py := max(1, basePy)
	for oct := range octaves {
		sum += amp * tdrtPeriodicValueNoise(u, v, px, py, seed+uint64(oct)*0x9e3779b97f4a7c15)
		norm += amp
		amp *= persistence
		px *= 2
		py *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tdrtPeriodicValueNoise(u, v float64, px, py int, seed uint64) float64 {
	x := tdrtWrap01(u) * float64(px)
	y := tdrtWrap01(v) * float64(py)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	// Quintic smoothstep interpolation for C2 continuity.
	ux := fx * fx * fx * (fx*(fx*6.0-15.0) + 10.0)
	uy := fy * fy * fy * (fy*(fy*6.0-15.0) + 10.0)

	x0 := tdrtMod(ix, px)
	x1 := tdrtMod(ix+1, px)
	y0 := tdrtMod(iy, py)
	y1 := tdrtMod(iy+1, py)

	n00 := tdrtHash01(x0, y0, seed)
	n10 := tdrtHash01(x1, y0, seed)
	n01 := tdrtHash01(x0, y1, seed)
	n11 := tdrtHash01(x1, y1, seed)

	nx0 := n00 + (n10-n00)*ux
	nx1 := n01 + (n11-n01)*ux
	return nx0 + (nx1-nx0)*uy
}

// tdrtPeriodicVoronoi computes seamless 2D Voronoi with true Distance-to-Edge (Blender-compatible).
func tdrtPeriodicVoronoi(u, v float64, px, py int, jitter float64, seed uint64) tdrtVoronoi {
	px = max(1, px)
	py = max(1, py)
	x := tdrtWrap01(u) * float64(px)
	y := tdrtWrap01(v) * float64(py)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	minDistSq := 1e9
	secondDistSq := 1e9
	var bestRX, bestRY float64
	var bestCX, bestCY int

	// Pass 1: find closest and second-closest feature points.
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := tdrtMod(ix+dx, px)
			cy := tdrtMod(iy+dy, py)
			ox := 0.5 + (tdrtHash01(cx, cy, seed^0x1234)-0.5)*jitter
			oy := 0.5 + (tdrtHash01(cx, cy, seed^0x5678)-0.5)*jitter
			rx := float64(dx) + ox - fx
			ry := float64(dy) + oy - fy
			d2 := rx*rx + ry*ry
			if d2 < minDistSq {
				secondDistSq = minDistSq
				minDistSq = d2
				bestRX = rx
				bestRY = ry
				bestCX = cx
				bestCY = cy
			} else if d2 < secondDistSq {
				secondDistSq = d2
			}
		}
	}

	// Pass 2: true Euclidean distance to closest Voronoi cell border.
	minEdge := 1e9
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := tdrtMod(ix+dx, px)
			cy := tdrtMod(iy+dy, py)
			ox := 0.5 + (tdrtHash01(cx, cy, seed^0x1234)-0.5)*jitter
			oy := 0.5 + (tdrtHash01(cx, cy, seed^0x5678)-0.5)*jitter
			rx := float64(dx) + ox - fx
			ry := float64(dy) + oy - fy
			diffX := rx - bestRX
			diffY := ry - bestRY
			diffLen := math.Hypot(diffX, diffY)
			if diffLen > 1e-6 {
				midX := 0.5 * (bestRX + rx)
				midY := 0.5 * (bestRY + ry)
				edge := (midX*diffX + midY*diffY) / diffLen
				if edge < minEdge {
					minEdge = edge
				}
			}
		}
	}
	if minEdge > 1e8 {
		minEdge = 0
	}

	return tdrtVoronoi{
		f1:        math.Sqrt(minDistSq),
		f2:        math.Sqrt(secondDistSq),
		edgeDist:  math.Max(0, minEdge),
		cellHash:  tdrtHash01(bestCX, bestCY, seed^0x9abc),
		cellHash2: tdrtHash01(bestCX, bestCY, seed^0xdef0),
		cellHash3: tdrtHash01(bestCX, bestCY, seed^0x3377),
		dx:        -bestRX,
		dy:        -bestRY,
	}
}

func tdrtHash01(x, y int, seed uint64) float64 {
	h := seed ^ (uint64(uint32(x)) * 0x9e3779b185ebca87) ^ (uint64(uint32(y)) * 0xc2b2ae3d27d4eb4f)
	h ^= h >> 33
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	h *= 0xc4ceb9fe1a85ec53
	h ^= h >> 33
	return float64(h>>11) * (1.0 / (1 << 53))
}

// --- Utility Helpers ---

func tdrtParseHexRGB(raw string) ([3]float64, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("want #RRGGBB hex color, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	return [3]float64{
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}, nil
}

func tdrtSeamMAE(img *image.NRGBA) (horiz, vert float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}
	hSum := 0.0
	for y := range h {
		oL := y * img.Stride
		oR := y*img.Stride + (w-1)*4
		hSum += math.Abs(float64(img.Pix[oL+0]) - float64(img.Pix[oR+0]))
		hSum += math.Abs(float64(img.Pix[oL+1]) - float64(img.Pix[oR+1]))
		hSum += math.Abs(float64(img.Pix[oL+2]) - float64(img.Pix[oR+2]))
	}
	vSum := 0.0
	topRow := 0
	botRow := (h - 1) * img.Stride
	for x := range w {
		oT := topRow + x*4
		oB := botRow + x*4
		vSum += math.Abs(float64(img.Pix[oT+0]) - float64(img.Pix[oB+0]))
		vSum += math.Abs(float64(img.Pix[oT+1]) - float64(img.Pix[oB+1]))
		vSum += math.Abs(float64(img.Pix[oT+2]) - float64(img.Pix[oB+2]))
	}
	return hSum / (float64(h) * 3.0 * 255.0), vSum / (float64(w) * 3.0 * 255.0)
}

func tdrtWrap01(v float64) float64 {
	v = math.Mod(v, 1.0)
	if v < 0 {
		v += 1.0
	}
	return v
}

func tdrtMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tdrtClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tdrtLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tdrtLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tdrtScaleRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{c[0] * s, c[1] * s, c[2] * s}
}

func tdrtSmoothstep(e0, e1, x float64) float64 {
	if e0 == e1 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := tdrtClamp01((x - e0) / (e1 - e0))
	return t * t * (3.0 - 2.0*t)
}

func tdrtQuantizeU8(v float64) uint8 {
	v = tdrtClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tdrtRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
