package mediatexheight2normal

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

// TexGravelStyle names a seamless procedural gravel, pebble, or scree style.
type TexGravelStyle string

const (
	TexGravelCrushed TexGravelStyle = "crushed"
	TexGravelRiver   TexGravelStyle = "river"
	TexGravelBallast TexGravelStyle = "ballast"
	TexGravelScree   TexGravelStyle = "scree"
	TexGravelShingle TexGravelStyle = "shingle"
)

// TexGravelMode names the primary output channel produced by texgravel.
type TexGravelMode string

const (
	TexGravelModeAlbedo    TexGravelMode = "albedo"
	TexGravelModeHeight    TexGravelMode = "height"
	TexGravelModeRoughness TexGravelMode = "roughness"
	TexGravelModeMask      TexGravelMode = "mask"
)

const (
	DefaultTexGravelWidth  = 512
	DefaultTexGravelHeight = 512
	MinTexGravelDim        = 1
	MaxTexGravelDim        = 4096
	DefaultTexGravelStyle  = TexGravelCrushed
	DefaultTexGravelMode   = TexGravelModeAlbedo
	DefaultTexGravelScale  = 12
	MinTexGravelScale      = 2
	MaxTexGravelScale      = 64
	DefaultTexGravelWet    = 0.0
	MinTexGravelWet        = 0.0
	MaxTexGravelWet        = 1.0
	DefaultTexGravelSeed   = int64(1)
)

// ListTexGravelStyles returns all supported gravel styles in canonical order.
func ListTexGravelStyles() []string {
	return []string{
		string(TexGravelCrushed),
		string(TexGravelRiver),
		string(TexGravelBallast),
		string(TexGravelScree),
		string(TexGravelShingle),
	}
}

// ParseTexGravelStyle validates and normalizes a gravel style name.
func ParseTexGravelStyle(raw string) (TexGravelStyle, error) {
	s := TexGravelStyle(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case TexGravelCrushed, TexGravelRiver, TexGravelBallast, TexGravelScree, TexGravelShingle:
		return s, nil
	default:
		return "", fmt.Errorf("unknown gen tex gravel style %q (want %s)", raw, strings.Join(ListTexGravelStyles(), ", "))
	}
}

// ListTexGravelModes returns all supported output modes in canonical order.
func ListTexGravelModes() []string {
	return []string{
		string(TexGravelModeAlbedo),
		string(TexGravelModeHeight),
		string(TexGravelModeRoughness),
		string(TexGravelModeMask),
	}
}

// ParseTexGravelMode validates and normalizes a gravel output mode name.
func ParseTexGravelMode(raw string) (TexGravelMode, error) {
	m := TexGravelMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexGravelModeAlbedo, TexGravelModeHeight, TexGravelModeRoughness, TexGravelModeMask:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex gravel mode %q (want %s)", raw, strings.Join(ListTexGravelModes(), ", "))
	}
}

// TexGravelOptions configures GenerateTexGravel, GenerateTexGravelMaps,
// and GenerateTexGravelFile.
type TexGravelOptions struct {
	Width        int
	Height       int
	Style        TexGravelStyle
	Mode         TexGravelMode
	Scale        int
	Wet          float64
	Color1       string
	Color2       string
	SoilColor    string
	Seed         int64
	OutHeight    string
	OutRoughness string
	OutMask      string
}

// DefaultTexGravelOptions returns TexGravelOptions populated with defaults.
func DefaultTexGravelOptions() TexGravelOptions {
	return TexGravelOptions{
		Width:  DefaultTexGravelWidth,
		Height: DefaultTexGravelHeight,
		Style:  DefaultTexGravelStyle,
		Mode:   DefaultTexGravelMode,
		Scale:  DefaultTexGravelScale,
		Wet:    DefaultTexGravelWet,
		Seed:   DefaultTexGravelSeed,
	}
}

// TexGravelMaps holds the primary mode image plus any requested auxiliary PBR maps.
type TexGravelMaps struct {
	Primary   *image.NRGBA
	Height    *image.NRGBA
	Roughness *image.NRGBA
	Mask      *image.NRGBA
}

// TexGravelReport summarizes a generated procedural gravel texture set.
type TexGravelReport struct {
	Output         string  `json:"output,omitempty"`
	OutHeight      string  `json:"outHeight,omitempty"`
	OutRoughness   string  `json:"outRoughness,omitempty"`
	OutMask        string  `json:"outMask,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Style          string  `json:"style"`
	Mode           string  `json:"mode"`
	Scale          int     `json:"scale"`
	Wet            float64 `json:"wet"`
	Seed           int64   `json:"seed"`
	StoneFraction  float64 `json:"stoneFraction"`
	MeanLuminance  float64 `json:"meanLuminance"`
	ContrastStdDev float64 `json:"contrastStdDev"`
	HorizSeamMAE   float64 `json:"horizSeamMAE"`
	VertSeamMAE    float64 `json:"vertSeamMAE"`
}

type tgrvStyleSpec struct {
	defaultColor1    [3]float64
	defaultColor2    [3]float64
	defaultSoilColor [3]float64
	accentColor      [3]float64
	accentStrength   float64
	angular          bool
	facetCount       int
	minAspect        float64
	maxAspect        float64
	domeExp          float64
	baseRoughStone   float64
	roughVar         float64
	baseRoughSoil    float64
	soilBaseHeight   float64
	soilHeightAmp    float64
	creviceAO        float64
	dustFill         float64
	densityScale     float64
	layerScales      [3]float64
	layerWeights     [3]float64
	layerBaseZ       [3]float64
}

type tgrvParams struct {
	width         int
	height        int
	style         TexGravelStyle
	spec          tgrvStyleSpec
	mode          TexGravelMode
	scale         int
	periods       [3]int
	wet           float64
	color1        [3]float64
	color2        [3]float64
	soilColor     [3]float64
	seed          uint64
	rawSeed       int64
	wantHeight    bool
	wantRoughness bool
	wantMask      bool
}

type tgrvSample struct {
	albedo    [3]float64
	height    float64
	roughness float64
	mask      float64
}

type tgrvStoneHit struct {
	height     float64
	edgeDist   float64 // 0 at rim, 1 at stone center/apex
	colorT     float64
	accentT    float64
	roughOff   float64
	facetShade float64
	microVar   float64
}

// GenerateTexGravel synthesizes a single primary gravel texture matching opts.Mode.
func GenerateTexGravel(opts TexGravelOptions) (*image.NRGBA, TexGravelReport, error) {
	maps, report, err := GenerateTexGravelMaps(opts)
	if err != nil {
		return nil, TexGravelReport{}, err
	}
	return maps.Primary, report, nil
}

// GenerateTexGravelMaps synthesizes the primary mode image and any auxiliary maps
// requested via OutHeight, OutRoughness, or OutMask in a single deterministic pass.
func GenerateTexGravelMaps(opts TexGravelOptions) (TexGravelMaps, TexGravelReport, error) {
	p, err := tgrvResolveParams(opts)
	if err != nil {
		return TexGravelMaps{}, TexGravelReport{}, err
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
	stoneCount := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * primary.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := tgrvEval(p, u, v)

			if s.mask >= 0.5 {
				stoneCount += 1.0
			}

			var r8, g8, b8 uint8
			switch p.mode {
			case TexGravelModeHeight:
				q := tgrvQuantizeU8(s.height)
				r8, g8, b8 = q, q, q
			case TexGravelModeRoughness:
				q := tgrvQuantizeU8(s.roughness)
				r8, g8, b8 = q, q, q
			case TexGravelModeMask:
				q := tgrvQuantizeU8(s.mask)
				r8, g8, b8 = q, q, q
			default: // TexGravelModeAlbedo
				r8 = tgrvQuantizeU8(s.albedo[0])
				g8 = tgrvQuantizeU8(s.albedo[1])
				b8 = tgrvQuantizeU8(s.albedo[2])
			}

			o := rowOff + x*4
			primary.Pix[o+0] = r8
			primary.Pix[o+1] = g8
			primary.Pix[o+2] = b8
			primary.Pix[o+3] = 255

			if heightImg != nil {
				q := tgrvQuantizeU8(s.height)
				heightImg.Pix[o+0] = q
				heightImg.Pix[o+1] = q
				heightImg.Pix[o+2] = q
				heightImg.Pix[o+3] = 255
			}
			if roughImg != nil {
				q := tgrvQuantizeU8(s.roughness)
				roughImg.Pix[o+0] = q
				roughImg.Pix[o+1] = q
				roughImg.Pix[o+2] = q
				roughImg.Pix[o+3] = 255
			}
			if maskImg != nil {
				q := tgrvQuantizeU8(s.mask)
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

	hSeam, vSeam := tgrvSeamMAE(primary)

	report := TexGravelReport{
		Width:          p.width,
		Height:         p.height,
		Style:          string(p.style),
		Mode:           string(p.mode),
		Scale:          p.scale,
		Wet:            tgrvRound6(p.wet),
		Seed:           p.rawSeed,
		StoneFraction:  tgrvRound6(stoneCount / totalPx),
		MeanLuminance:  tgrvRound6(meanLuma),
		ContrastStdDev: tgrvRound6(math.Sqrt(variance)),
		HorizSeamMAE:   tgrvRound6(hSeam),
		VertSeamMAE:    tgrvRound6(vSeam),
	}
	return TexGravelMaps{
		Primary:   primary,
		Height:    heightImg,
		Roughness: roughImg,
		Mask:      maskImg,
	}, report, nil
}

// GenerateTexGravelFile synthesizes gravel texture(s) and writes PNG output(s).
func GenerateTexGravelFile(outPath string, opts TexGravelOptions) (TexGravelReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexGravelReport{}, fmt.Errorf("media: output path is required")
	}
	maps, report, err := GenerateTexGravelMaps(opts)
	if err != nil {
		return TexGravelReport{}, err
	}
	if err := tgrvWritePNGFile(outPath, maps.Primary); err != nil {
		return TexGravelReport{}, err
	}
	report.Output = outPath

	if p := strings.TrimSpace(opts.OutHeight); p != "" && maps.Height != nil {
		if err := tgrvWritePNGFile(p, maps.Height); err != nil {
			return TexGravelReport{}, err
		}
		report.OutHeight = p
	}
	if p := strings.TrimSpace(opts.OutRoughness); p != "" && maps.Roughness != nil {
		if err := tgrvWritePNGFile(p, maps.Roughness); err != nil {
			return TexGravelReport{}, err
		}
		report.OutRoughness = p
	}
	if p := strings.TrimSpace(opts.OutMask); p != "" && maps.Mask != nil {
		if err := tgrvWritePNGFile(p, maps.Mask); err != nil {
			return TexGravelReport{}, err
		}
		report.OutMask = p
	}

	return report, nil
}

func tgrvWritePNGFile(outPath string, img *image.NRGBA) error {
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(outPath, img)
}

func tgrvStyleConfig(style TexGravelStyle) tgrvStyleSpec {
	switch style {
	case TexGravelRiver:
		return tgrvStyleSpec{
			defaultColor1:    [3]float64{0.62, 0.57, 0.50}, // warm river sandstone/quartz
			defaultColor2:    [3]float64{0.31, 0.35, 0.38}, // cool river slate
			defaultSoilColor: [3]float64{0.22, 0.19, 0.16}, // fine dark river sand
			accentColor:      [3]float64{0.58, 0.43, 0.34}, // ochre pebble tone
			accentStrength:   0.38,
			angular:          false,
			facetCount:       0,
			minAspect:        1.10,
			maxAspect:        1.60,
			domeExp:          0.55,
			baseRoughStone:   0.50,
			roughVar:         0.10,
			baseRoughSoil:    0.86,
			soilBaseHeight:   0.18,
			soilHeightAmp:    0.07,
			creviceAO:        0.55,
			dustFill:         0.08,
			densityScale:     0.58,
			layerScales:      [3]float64{1.00, 0.88, 0.78},
			layerWeights:     [3]float64{0.58, 0.44, 0.30},
			layerBaseZ:       [3]float64{0.32, 0.24, 0.18},
		}
	case TexGravelBallast:
		return tgrvStyleSpec{
			defaultColor1:    [3]float64{0.59, 0.57, 0.55}, // crushed pale granite
			defaultColor2:    [3]float64{0.34, 0.33, 0.35}, // dark granite / basalt
			defaultSoilColor: [3]float64{0.13, 0.12, 0.12}, // deep shadowed trackbed void
			accentColor:      [3]float64{0.48, 0.42, 0.38}, // rust-stained ballast
			accentStrength:   0.25,
			angular:          true,
			facetCount:       6,
			minAspect:        1.05,
			maxAspect:        1.55,
			domeExp:          0.85,
			baseRoughStone:   0.86,
			roughVar:         0.08,
			baseRoughSoil:    0.96,
			soilBaseHeight:   0.08,
			soilHeightAmp:    0.05,
			creviceAO:        0.82,
			dustFill:         0.05,
			densityScale:     0.64,
			layerScales:      [3]float64{1.05, 0.94, 0.82},
			layerWeights:     [3]float64{0.66, 0.50, 0.34},
			layerBaseZ:       [3]float64{0.30, 0.20, 0.12},
		}
	case TexGravelScree:
		return tgrvStyleSpec{
			defaultColor1:    [3]float64{0.34, 0.33, 0.35}, // weathered basalt
			defaultColor2:    [3]float64{0.18, 0.17, 0.19}, // dark volcanic talus
			defaultSoilColor: [3]float64{0.25, 0.23, 0.21}, // dusty volcanic grit
			accentColor:      [3]float64{0.40, 0.31, 0.25}, // oxidized iron scoria
			accentStrength:   0.22,
			angular:          true,
			facetCount:       5,
			minAspect:        1.15,
			maxAspect:        1.85,
			domeExp:          0.95,
			baseRoughStone:   0.90,
			roughVar:         0.07,
			baseRoughSoil:    0.94,
			soilBaseHeight:   0.22,
			soilHeightAmp:    0.10,
			creviceAO:        0.68,
			dustFill:         0.28,
			densityScale:     0.54,
			layerScales:      [3]float64{0.96, 0.85, 0.78},
			layerWeights:     [3]float64{0.60, 0.44, 0.28},
			layerBaseZ:       [3]float64{0.30, 0.23, 0.17},
		}
	case TexGravelShingle:
		return tgrvStyleSpec{
			defaultColor1:    [3]float64{0.78, 0.74, 0.65}, // bleached coastal cream
			defaultColor2:    [3]float64{0.37, 0.42, 0.46}, // sea-worn blue slate
			defaultSoilColor: [3]float64{0.58, 0.52, 0.42}, // coarse beach sand
			accentColor:      [3]float64{0.72, 0.56, 0.36}, // warm ochre flint
			accentStrength:   0.48,
			angular:          false,
			facetCount:       0,
			minAspect:        1.45,
			maxAspect:        2.20,
			domeExp:          0.34,
			baseRoughStone:   0.60,
			roughVar:         0.10,
			baseRoughSoil:    0.84,
			soilBaseHeight:   0.20,
			soilHeightAmp:    0.06,
			creviceAO:        0.48,
			dustFill:         0.10,
			densityScale:     0.59,
			layerScales:      [3]float64{1.00, 0.90, 0.80},
			layerWeights:     [3]float64{0.52, 0.40, 0.28},
			layerBaseZ:       [3]float64{0.34, 0.26, 0.19},
		}
	default: // TexGravelCrushed
		return tgrvStyleSpec{
			defaultColor1:    [3]float64{0.67, 0.64, 0.59}, // quarry limestone gray-tan
			defaultColor2:    [3]float64{0.44, 0.42, 0.39}, // darker fractured dolomite
			defaultSoilColor: [3]float64{0.37, 0.34, 0.30}, // dusty road fines
			accentColor:      [3]float64{0.62, 0.54, 0.43}, // tan limestone chip
			accentStrength:   0.28,
			angular:          true,
			facetCount:       6,
			minAspect:        1.10,
			maxAspect:        1.65,
			domeExp:          0.80,
			baseRoughStone:   0.86,
			roughVar:         0.08,
			baseRoughSoil:    0.94,
			soilBaseHeight:   0.21,
			soilHeightAmp:    0.08,
			creviceAO:        0.64,
			dustFill:         0.24,
			densityScale:     0.59,
			layerScales:      [3]float64{1.00, 0.90, 0.80},
			layerWeights:     [3]float64{0.58, 0.44, 0.30},
			layerBaseZ:       [3]float64{0.31, 0.24, 0.18},
		}
	}
}

func tgrvResolveParams(opts TexGravelOptions) (tgrvParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexGravelWidth
	}
	if w < MinTexGravelDim || w > MaxTexGravelDim {
		return tgrvParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexGravelDim, MaxTexGravelDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexGravelHeight
	}
	if h < MinTexGravelDim || h > MaxTexGravelDim {
		return tgrvParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexGravelDim, MaxTexGravelDim, h)
	}

	style := opts.Style
	if strings.TrimSpace(string(style)) == "" {
		style = DefaultTexGravelStyle
	}
	style, err := ParseTexGravelStyle(string(style))
	if err != nil {
		return tgrvParams{}, fmt.Errorf("media: %w", err)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexGravelMode
	}
	mode, err = ParseTexGravelMode(string(mode))
	if err != nil {
		return tgrvParams{}, fmt.Errorf("media: %w", err)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexGravelScale
	}
	if scale < MinTexGravelScale || scale > MaxTexGravelScale {
		return tgrvParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexGravelScale, MaxTexGravelScale, scale)
	}

	if math.IsNaN(opts.Wet) || math.IsInf(opts.Wet, 0) || opts.Wet < MinTexGravelWet || opts.Wet > MaxTexGravelWet {
		return tgrvParams{}, fmt.Errorf("media: wet must be between %g and %g, got %v", MinTexGravelWet, MaxTexGravelWet, opts.Wet)
	}

	spec := tgrvStyleConfig(style)

	color1 := spec.defaultColor1
	if strings.TrimSpace(opts.Color1) != "" {
		color1, err = tgrvParseHexRGB(opts.Color1)
		if err != nil {
			return tgrvParams{}, diag.Usagef("-color1: %v", err)
		}
	}

	color2 := spec.defaultColor2
	if strings.TrimSpace(opts.Color2) != "" {
		color2, err = tgrvParseHexRGB(opts.Color2)
		if err != nil {
			return tgrvParams{}, diag.Usagef("-color2: %v", err)
		}
	}

	soilColor := spec.defaultSoilColor
	if strings.TrimSpace(opts.SoilColor) != "" {
		soilColor, err = tgrvParseHexRGB(opts.SoilColor)
		if err != nil {
			return tgrvParams{}, diag.Usagef("-soil-color: %v", err)
		}
	}

	// Non-harmonic integer periods ensure exact toroidal tiling on [0, 1)^2
	// while avoiding grid alignment between overlapping stone layers.
	p0 := scale
	p1 := scale + max(2, scale/2)
	if p1 == p0 {
		p1 = p0 + 1
	}
	p2 := scale*2 + max(3, scale/2)

	return tgrvParams{
		width:         w,
		height:        h,
		style:         style,
		spec:          spec,
		mode:          mode,
		scale:         scale,
		periods:       [3]int{p0, p1, p2},
		wet:           opts.Wet,
		color1:        color1,
		color2:        color2,
		soilColor:     soilColor,
		seed:          tgrvSplitMix64(uint64(opts.Seed) ^ 0x517cc1b727220a95),
		rawSeed:       opts.Seed,
		wantHeight:    strings.TrimSpace(opts.OutHeight) != "",
		wantRoughness: strings.TrimSpace(opts.OutRoughness) != "",
		wantMask:      strings.TrimSpace(opts.OutMask) != "",
	}, nil
}

// tgrvEval evaluates the seamless procedural gravel shader at periodic UV (u, v) in [0, 1)^2.
func tgrvEval(p tgrvParams, u, v float64) tgrvSample {
	u = u - math.Floor(u)
	v = v - math.Floor(v)

	spec := p.spec

	// Fine soil / sand / grit substrate bed.
	soilMacro := tgrvPeriodicFBM(u, v, p.scale*2, 3, p.seed^0x1111)
	soilGrit := tgrvPeriodicValue(u, v, p.scale*6, p.seed^0x2222)
	soilMicro := tgrvPeriodicValue(u, v, p.scale*12, p.seed^0x3333)
	soilHeight := spec.soilBaseHeight + spec.soilHeightAmp*(soilMacro*0.55+soilGrit*0.30+soilMicro*0.15-0.5)
	soilHeight = tgrvClamp(soilHeight, 0.02, 0.38)

	// Soil color modulated by fine sand/grit variation.
	soilTone := 0.84 + 0.32*(soilMacro*0.5+soilGrit*0.35+soilMicro*0.15)
	soilCol := [3]float64{
		tgrvClamp(p.soilColor[0]*soilTone, 0, 1),
		tgrvClamp(p.soilColor[1]*soilTone, 0, 1),
		tgrvClamp(p.soilColor[2]*soilTone, 0, 1),
	}

	// Evaluate 3 overlapping Voronoi stone layers and track highest + runner-up heights
	// for physically plausible Z-stacking and contact crevice AO.
	bestH := soilHeight
	secondH := soilHeight * 0.7
	var bestHit tgrvStoneHit
	hasStone := false

	for layer := range 3 {
		hit, ok := tgrvEvalStoneLayer(p, layer, u, v, soilGrit)
		if !ok {
			continue
		}
		if hit.height > bestH {
			secondH = bestH
			bestH = hit.height
			bestHit = hit
			hasStone = true
		} else if hit.height > secondH {
			secondH = hit.height
		}
	}

	// Micro-grain surface detail on top of stones.
	stoneMicro := tgrvPeriodicFBM(u, v, p.scale*4, 2, p.seed^0x4444)
	stoneFine := tgrvPeriodicValue(u, v, p.scale*10, p.seed^0x5555)

	var albedo [3]float64
	var roughness float64
	var mask float64
	finalHeight := bestH

	if !hasStone {
		albedo = soilCol
		roughness = spec.baseRoughSoil + 0.06*(soilGrit-0.5)
		mask = 0.0
	} else {
		// Soft anti-aliased edge blend where stone emerges from soil bed.
		heightAboveSoil := bestH - soilHeight
		mask = tgrvSmoothstep(0.0, 0.045, heightAboveSoil)

		// Base stone albedo interpolated between color1 and color2, with optional style accent.
		stoneCol := tgrvLerp3(p.color2, p.color1, bestHit.colorT)
		if spec.accentStrength > 0 {
			stoneCol = tgrvLerp3(stoneCol, spec.accentColor, bestHit.accentT*spec.accentStrength)
		}

		// Mineral speckle & surface facet shading.
		speckle := 0.90 + 0.20*(stoneMicro*0.65+stoneFine*0.35)
		facetMul := 1.0 + bestHit.facetShade
		for c := range 3 {
			stoneCol[c] = tgrvClamp(stoneCol[c]*speckle*facetMul, 0, 1)
		}

		// Crevice ambient occlusion from proximity to neighboring/underlying stones and rim.
		gap := bestH - secondH
		contactAO := 1.0 - spec.creviceAO*(1.0-tgrvSmoothstep(0.0, 0.14, gap))
		rimAO := 1.0 - (spec.creviceAO*0.45)*(1.0-tgrvSmoothstep(0.0, 0.28, bestHit.edgeDist))
		ao := tgrvClamp(contactAO*rimAO, 0.22, 1.0)

		for c := range 3 {
			stoneCol[c] *= ao
		}

		// Dusty fines settle in lower crevices for crushed gravel and scree.
		if spec.dustFill > 0 {
			dust := spec.dustFill * (1.0 - tgrvSmoothstep(0.02, 0.24, heightAboveSoil)) * (0.6 + 0.4*stoneMicro)
			stoneCol = tgrvLerp3(stoneCol, soilCol, tgrvClamp(dust, 0, 0.65))
		}

		albedo = tgrvLerp3(soilCol, stoneCol, mask)

		// Height adds subtle mineral micro-relief on the stone face.
		microAmp := 0.028
		if !spec.angular {
			microAmp = 0.012
		}
		finalHeight = bestH + microAmp*(stoneMicro-0.5)*mask

		// Roughness varies per stone and gets rougher in dusty crevices.
		stoneRough := spec.baseRoughStone + bestHit.roughOff + 0.08*(stoneMicro-0.5)
		if spec.dustFill > 0 {
			stoneRough += spec.dustFill * 0.15 * (1.0 - tgrvSmoothstep(0.02, 0.22, heightAboveSoil))
		}
		soilRough := spec.baseRoughSoil + 0.06*(soilGrit-0.5)
		roughness = tgrvLerp(soilRough, stoneRough, mask)
	}

	// Apply wetness: darkens porous stone/soil albedo and drops roughness toward glossy wet sheen,
	// with stronger water pooling in low crevices.
	if p.wet > 0 {
		poolBoost := 1.0 - tgrvSmoothstep(soilHeight, soilHeight+0.28, finalHeight)
		wetEff := tgrvClamp(p.wet*(0.82+0.28*poolBoost), 0, 1)

		// Albedo darkening (wet stone & sand absorb more light).
		darkMul := tgrvLerp(1.0, 0.46, wetEff)
		for c := range 3 {
			// Slight saturation boost when wet by darkening slightly more linearly.
			albedo[c] = tgrvClamp(albedo[c]*darkMul, 0, 1)
		}

		// Glossy wet roughness target: river/shingle pebbles get extra slick.
		wetRoughTarget := 0.14
		if !spec.angular {
			wetRoughTarget = 0.08
		}
		roughness = tgrvLerp(roughness, wetRoughTarget, wetEff*0.88)
	}

	return tgrvSample{
		albedo: [3]float64{
			tgrvClamp(albedo[0], 0, 1),
			tgrvClamp(albedo[1], 0, 1),
			tgrvClamp(albedo[2], 0, 1),
		},
		height:    tgrvClamp(finalHeight, 0, 1),
		roughness: tgrvClamp(roughness, 0.04, 1.0),
		mask:      tgrvClamp(mask, 0, 1),
	}
}

func tgrvEvalStoneLayer(p tgrvParams, layer int, u, v, soilGrit float64) (tgrvStoneHit, bool) {
	period := p.periods[layer]
	pf := float64(period)
	gx := u * pf
	gy := v * pf
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))

	spec := p.spec
	layerSeed := p.seed ^ uint64(layer+1)*0x9e3779b97f4a7c15
	maxRadius := spec.densityScale * spec.layerScales[layer]
	layerWeight := spec.layerWeights[layer]
	layerBaseZ := spec.layerBaseZ[layer]

	bestH := -1.0
	var best tgrvStoneHit

	for dy := -1; dy <= 1; dy++ {
		ny := iy + dy
		wy := tgrvMod(ny, period)
		for dx := -1; dx <= 1; dx++ {
			nx := ix + dx
			wx := tgrvMod(nx, period)

			h0 := tgrvHash2D(wx, wy, layerSeed)
			h1 := tgrvSplitMix64(h0 ^ 0x2545f4914f6cdd1d)
			h2 := tgrvSplitMix64(h1 ^ 0x94d049bb133111eb)
			h3 := tgrvSplitMix64(h2 ^ 0xbf58476d1ce4e5b9)

			// Jittered stone center inside cell [0.16, 0.84]^2.
			cx := float64(nx) + 0.16 + 0.68*tgrvHashFloat(h0)
			cy := float64(ny) + 0.16 + 0.68*tgrvHashFloat(h0>>16)

			rx := gx - cx
			ry := gy - cy

			// Quick bounding-circle reject before trig/facets.
			distSq := rx*rx + ry*ry
			bound := maxRadius * 1.15
			if distSq > bound*bound {
				continue
			}

			// Per-stone orientation, aspect ratio, and size.
			angle := tgrvHashFloat(h1) * 2.0 * math.Pi
			cosA := math.Cos(angle)
			sinA := math.Sin(angle)
			lx := rx*cosA + ry*sinA
			ly := -rx*sinA + ry*cosA

			aspect := tgrvLerp(spec.minAspect, spec.maxAspect, tgrvHashFloat(h1>>16))
			sizeVar := 0.72 + 0.42*tgrvHashFloat(h1>>32)
			rad := maxRadius * sizeVar
			radX := rad * math.Sqrt(aspect)
			radY := rad / math.Sqrt(aspect)

			// Normalized local coordinates.
			nxL := lx / radX
			nyL := ly / radY

			var normDist float64
			var facetShade float64

			if spec.angular {
				// Fractured polygon distance using randomized half-planes.
				normDist, facetShade = tgrvAngularStoneDist(nxL, nyL, spec.facetCount, h2, h3)
				// Subtle edge chipping from fine grit.
				normDist += 0.045 * (soilGrit - 0.5)
			} else {
				// Smooth water-worn oval pebble with gentle organic harmonic asymmetry.
				r := math.Hypot(nxL, nyL)
				phi := math.Atan2(nyL, nxL)
				p2 := tgrvHashFloat(h2) * 2.0 * math.Pi
				p3 := tgrvHashFloat(h2>>16) * 2.0 * math.Pi
				wobble := 1.0 + 0.07*math.Cos(2.0*phi+p2) + 0.04*math.Cos(3.0*phi+p3)
				normDist = r / wobble
				// Subtle smooth directional tilt shading.
				tiltX := (tgrvHashFloat(h3) - 0.5) * 0.10
				tiltY := (tgrvHashFloat(h3>>16) - 0.5) * 0.10
				facetShade = nxL*tiltX + nyL*tiltY
			}

			if normDist >= 1.0 {
				continue
			}

			edgeDist := 1.0 - normDist
			var profile float64
			if spec.angular {
				// Chiseled faceted plateau/ridge profile.
				profile = math.Pow(edgeDist, spec.domeExp)
				// Flatten top slightly on some fractured stones for realistic quarry faces.
				flatCap := 0.72 + 0.28*tgrvHashFloat(h3>>32)
				if profile > flatCap {
					profile = flatCap + (profile-flatCap)*0.25
				}
			} else {
				// Ellipsoidal dome for river pebbles and flattened beach shingle.
				dome := math.Max(0, 1.0-normDist*normDist)
				profile = math.Pow(dome, spec.domeExp)
			}

			zLift := tgrvHashFloat(h2>>32) * 0.16
			stoneH := layerBaseZ + zLift + layerWeight*profile

			if stoneH > bestH {
				bestH = stoneH
				best = tgrvStoneHit{
					height:     stoneH,
					edgeDist:   edgeDist,
					colorT:     tgrvHashFloat(h0 >> 32),
					accentT:    tgrvHashFloat(h3 >> 40),
					roughOff:   (tgrvHashFloat(h2>>40) - 0.5) * 2.0 * spec.roughVar,
					facetShade: facetShade,
					microVar:   tgrvHashFloat(h1 >> 40),
				}
			}
		}
	}

	if bestH < 0 {
		return tgrvStoneHit{}, false
	}
	return best, true
}

// tgrvAngularStoneDist evaluates a convex fractured polygon distance in normalized local
// coordinates and returns both the normalized radius (< 1 inside stone) and a subtle
// per-facet shading offset representing fractured plane tilt.
func tgrvAngularStoneDist(nx, ny float64, facets int, h2, h3 uint64) (float64, float64) {
	if facets < 4 {
		facets = 5
	}
	maxProj := 0.0
	winFacet := 0
	step := 2.0 * math.Pi / float64(facets)
	baseAng := tgrvHashFloat(h2) * step

	for k := range facets {
		hk := tgrvSplitMix64(h2 ^ uint64(k+1)*0x9e3779b97f4a7c15)
		jitter := (tgrvHashFloat(hk) - 0.5) * step * 0.42
		ang := baseAng + float64(k)*step + jitter
		planeDist := 0.76 + 0.30*tgrvHashFloat(hk>>16)
		proj := (nx*math.Cos(ang) + ny*math.Sin(ang)) / planeDist
		if proj > maxProj {
			maxProj = proj
			winFacet = k
		}
	}

	// Blend slightly with Euclidean radius to prevent extreme thin spikes.
	euclid := math.Hypot(nx, ny)
	d := maxProj*0.86 + euclid*0.14

	// Deterministic facet lighting bias so adjacent cleaved faces catch light differently.
	fh := tgrvSplitMix64(h3 ^ uint64(winFacet+1)*0xbf58476d1ce4e5b9)
	facetShade := (tgrvHashFloat(fh) - 0.5) * 0.18
	return d, facetShade
}

func tgrvPeriodicFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	period := basePeriod
	for o := range octaves {
		sum += amp * tgrvPeriodicValue(u, v, period, seed^uint64(o+1)*0x9e3779b97f4a7c15)
		norm += amp
		amp *= 0.5
		period *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tgrvPeriodicValue(u, v float64, period int, seed uint64) float64 {
	if period < 1 {
		period = 1
	}
	pf := float64(period)
	x := u * pf
	y := v * pf
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)

	// Quintic smoothstep for C2 continuity across cell boundaries.
	sx := fx * fx * fx * (fx*(fx*6-15) + 10)
	sy := fy * fy * fy * (fy*(fy*6-15) + 10)

	ix0 := tgrvMod(x0, period)
	iy0 := tgrvMod(y0, period)
	ix1 := tgrvMod(x0+1, period)
	iy1 := tgrvMod(y0+1, period)

	v00 := tgrvHashFloat(tgrvHash2D(ix0, iy0, seed))
	v10 := tgrvHashFloat(tgrvHash2D(ix1, iy0, seed))
	v01 := tgrvHashFloat(tgrvHash2D(ix0, iy1, seed))
	v11 := tgrvHashFloat(tgrvHash2D(ix1, iy1, seed))

	a := tgrvLerp(v00, v10, sx)
	b := tgrvLerp(v01, v11, sx)
	return tgrvLerp(a, b, sy)
}

func tgrvHash2D(x, y int, seed uint64) uint64 {
	h := seed
	h ^= uint64(int64(x)) * 0x9e3779b185ebca87
	h = tgrvSplitMix64(h)
	h ^= uint64(int64(y)) * 0xc2b2ae3d27d4eb4f
	return tgrvSplitMix64(h)
}

func tgrvSplitMix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func tgrvHashFloat(h uint64) float64 {
	return float64(h&0xffffff) / float64(0x1000000)
}

func tgrvParseHexRGB(raw string) ([3]float64, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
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

func tgrvSeamMAE(img *image.NRGBA) (horiz, vert float64) {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}

	var hSum float64
	for y := range h {
		oL := y * img.Stride
		oR := oL + (w-1)*4
		hSum += math.Abs(float64(img.Pix[oL+0])-float64(img.Pix[oR+0])) +
			math.Abs(float64(img.Pix[oL+1])-float64(img.Pix[oR+1])) +
			math.Abs(float64(img.Pix[oL+2])-float64(img.Pix[oR+2]))
	}
	horiz = hSum / (float64(h) * 3.0 * 255.0)

	var vSum float64
	lastRow := (h - 1) * img.Stride
	for x := range w {
		oT := x * 4
		oB := lastRow + x*4
		vSum += math.Abs(float64(img.Pix[oT+0])-float64(img.Pix[oB+0])) +
			math.Abs(float64(img.Pix[oT+1])-float64(img.Pix[oB+1])) +
			math.Abs(float64(img.Pix[oT+2])-float64(img.Pix[oB+2]))
	}
	vert = vSum / (float64(w) * 3.0 * 255.0)
	return horiz, vert
}

func tgrvMod(a, n int) int {
	r := a % n
	if r < 0 {
		r += n
	}
	return r
}

func tgrvClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tgrvLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tgrvLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tgrvSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tgrvClamp((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3 - 2*t)
}

func tgrvQuantizeU8(v float64) uint8 {
	v = tgrvClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}

func tgrvRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
