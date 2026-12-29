package mediaexr

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// TexCarbonStyle names a procedural seamless carbon-fiber or composite weave style.
type TexCarbonStyle string

const (
	TexCarbonTwill   TexCarbonStyle = "silver-twill"
	TexCarbonPlain   TexCarbonStyle = "silver-plain"
	TexCarbonKevlar  TexCarbonStyle = "silver-kevlar"
	TexCarbonForged  TexCarbonStyle = "silver-forged"
	TexCarbonHexmesh TexCarbonStyle = "hexmesh"
)

// TexCarbonMode names an output PBR channel or map mode.
type TexCarbonMode string

const (
	TexCarbonAlbedo     TexCarbonMode = "albedo"
	TexCarbonHeight     TexCarbonMode = "height"
	TexCarbonRoughness  TexCarbonMode = "roughness"
	TexCarbonAnisotropy TexCarbonMode = "anisotropy"
)

const (
	DefaultTexCarbonWidth       = 512
	DefaultTexCarbonHeight      = 512
	MinTexCarbonDim             = 16
	MaxTexCarbonDim             = 4096
	DefaultTexCarbonStyle       = TexCarbonTwill
	DefaultTexCarbonMode        = TexCarbonAlbedo
	DefaultTexCarbonScale       = 16
	MinTexCarbonScale           = 1
	MaxTexCarbonScale           = 128
	DefaultTexCarbonClearcoat   = 0.8
	MinTexCarbonClearcoat       = 0.0
	MaxTexCarbonClearcoat       = 1.0
	DefaultTexCarbonColor1      = "#1A1D22"
	DefaultTexCarbonColor2      = "#464E59"
	DefaultTexCarbonKevlarColor = "#D4A438"
	DefaultTexCarbonSeed        = int64(1)
)

// ListTexCarbonStyles returns all supported carbon composite styles in canonical order.
func ListTexCarbonStyles() []string {
	return []string{
		string(TexCarbonTwill),
		string(TexCarbonPlain),
		string(TexCarbonKevlar),
		string(TexCarbonForged),
		string(TexCarbonHexmesh),
	}
}

// ParseTexCarbonStyle validates and normalizes a carbon style name.
func ParseTexCarbonStyle(raw string) (TexCarbonStyle, error) {
	s := TexCarbonStyle(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case TexCarbonTwill, TexCarbonPlain, TexCarbonKevlar, TexCarbonForged, TexCarbonHexmesh:
		return s, nil
	default:
		return "", fmt.Errorf("unknown gen tex carbonfiber style %q (want %s)", raw, strings.Join(ListTexCarbonStyles(), ", "))
	}
}

// ListTexCarbonModes returns all supported output map modes in canonical order.
func ListTexCarbonModes() []string {
	return []string{
		string(TexCarbonAlbedo),
		string(TexCarbonHeight),
		string(TexCarbonRoughness),
		string(TexCarbonAnisotropy),
	}
}

// ParseTexCarbonMode validates and normalizes a carbon output mode name.
func ParseTexCarbonMode(raw string) (TexCarbonMode, error) {
	m := TexCarbonMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexCarbonAlbedo, TexCarbonHeight, TexCarbonRoughness, TexCarbonAnisotropy:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex carbonfiber mode %q (want %s)", raw, strings.Join(ListTexCarbonModes(), ", "))
	}
}

// TexCarbonOptions configures GenerateTexCarbon and its file writers.
type TexCarbonOptions struct {
	Width     int
	Height    int
	Style     TexCarbonStyle
	Mode      TexCarbonMode
	Scale     int
	Clearcoat float64
	Color1    string
	Color2    string
	Seed      int64
}

// TexCarbonOutputPaths specifies the primary output PNG and optional auxiliary PBR map paths.
type TexCarbonOutputPaths struct {
	Primary    string
	Height     string
	Roughness  string
	Anisotropy string
}

// TexCarbonMaps holds the full synthesized carbon composite PBR texture set.
type TexCarbonMaps struct {
	Albedo     *image.NRGBA
	Height     *image.NRGBA
	Roughness  *image.NRGBA
	Anisotropy *image.NRGBA
}

// MapForMode returns the image corresponding to mode.
func (m TexCarbonMaps) MapForMode(mode TexCarbonMode) *image.NRGBA {
	switch mode {
	case TexCarbonHeight:
		return m.Height
	case TexCarbonRoughness:
		return m.Roughness
	case TexCarbonAnisotropy:
		return m.Anisotropy
	default:
		return m.Albedo
	}
}

// TexCarbonReport summarizes a generated carbon composite PBR texture or texture set.
type TexCarbonReport struct {
	Output         string  `json:"output,omitempty"`
	OutHeight      string  `json:"out_height,omitempty"`
	OutRoughness   string  `json:"out_roughness,omitempty"`
	OutAnisotropy  string  `json:"out_anisotropy,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Style          string  `json:"style"`
	Mode           string  `json:"mode"`
	Scale          int     `json:"scale"`
	Clearcoat      float64 `json:"clearcoat"`
	Seed           int64   `json:"seed"`
	MeanLuminance  float64 `json:"mean_luminance"`
	MeanRoughness  float64 `json:"mean_roughness"`
	ContrastStdDev float64 `json:"contrast_stddev"`
}

type tcrbParams struct {
	width     int
	height    int
	style     TexCarbonStyle
	mode      TexCarbonMode
	scale     int
	clearcoat float64
	color1RGB [3]float64
	color2RGB [3]float64
	seed      int64
}

type tcrbSample struct {
	albedo    [3]float64 // 0..1 RGB
	height    float64    // 0..1 surface height
	roughness float64    // 0..1 PBR roughness
	aniso     float64    // 0..1 encoded tangent angle in [0, pi)
}

// GenerateTexCarbon synthesizes a single procedural seamless carbon composite texture for opts.Mode.
func GenerateTexCarbon(opts TexCarbonOptions) (*image.NRGBA, TexCarbonReport, error) {
	maps, report, err := GenerateTexCarbonSet(opts)
	if err != nil {
		return nil, TexCarbonReport{}, err
	}
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexCarbonMode
	}
	return maps.MapForMode(mode), report, nil
}

// GenerateTexCarbonSet synthesizes all four PBR maps (albedo, height, roughness, anisotropy) in one deterministic pass.
func GenerateTexCarbonSet(opts TexCarbonOptions) (TexCarbonMaps, TexCarbonReport, error) {
	p, err := tcrbResolveParams(opts)
	if err != nil {
		return TexCarbonMaps{}, TexCarbonReport{}, err
	}

	rect := image.Rect(0, 0, p.width, p.height)
	maps := TexCarbonMaps{
		Albedo:     image.NewNRGBA(rect),
		Height:     image.NewNRGBA(rect),
		Roughness:  image.NewNRGBA(rect),
		Anisotropy: image.NewNRGBA(rect),
	}

	var (
		lumaSum   float64
		lumaSqSum float64
		roughSum  float64
	)

	for y := 0; y < p.height; y++ {
		v := (float64(y) + 0.5) / float64(p.height)
		for x := 0; x < p.width; x++ {
			u := (float64(x) + 0.5) / float64(p.width)

			var s tcrbSample
			switch p.style {
			case TexCarbonTwill:
				s = tcrbSampleTwill(u, v, p, false)
			case TexCarbonPlain:
				s = tcrbSamplePlain(u, v, p)
			case TexCarbonKevlar:
				s = tcrbSampleTwill(u, v, p, true)
			case TexCarbonForged:
				s = tcrbSampleForged(u, v, p)
			case TexCarbonHexmesh:
				s = tcrbSampleHexmesh(u, v, p)
			}

			off := maps.Albedo.PixOffset(x, y)
			r8 := tcrbToByte(s.albedo[0])
			g8 := tcrbToByte(s.albedo[1])
			b8 := tcrbToByte(s.albedo[2])
			maps.Albedo.Pix[off+0] = r8
			maps.Albedo.Pix[off+1] = g8
			maps.Albedo.Pix[off+2] = b8
			maps.Albedo.Pix[off+3] = 255

			h8 := tcrbToByte(s.height)
			maps.Height.Pix[off+0] = h8
			maps.Height.Pix[off+1] = h8
			maps.Height.Pix[off+2] = h8
			maps.Height.Pix[off+3] = 255

			rgh8 := tcrbToByte(s.roughness)
			maps.Roughness.Pix[off+0] = rgh8
			maps.Roughness.Pix[off+1] = rgh8
			maps.Roughness.Pix[off+2] = rgh8
			maps.Roughness.Pix[off+3] = 255

			ani8 := tcrbToByte(s.aniso)
			maps.Anisotropy.Pix[off+0] = ani8
			maps.Anisotropy.Pix[off+1] = ani8
			maps.Anisotropy.Pix[off+2] = ani8
			maps.Anisotropy.Pix[off+3] = 255

			roughSum += float64(rgh8) / 255.0

			var luma float64
			switch p.mode {
			case TexCarbonHeight:
				luma = float64(h8) / 255.0
			case TexCarbonRoughness:
				luma = float64(rgh8) / 255.0
			case TexCarbonAnisotropy:
				luma = float64(ani8) / 255.0
			default:
				luma = (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
			}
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

	report := TexCarbonReport{
		Width:          p.width,
		Height:         p.height,
		Style:          string(p.style),
		Mode:           string(p.mode),
		Scale:          p.scale,
		Clearcoat:      tcrbRound6(p.clearcoat),
		Seed:           p.seed,
		MeanLuminance:  tcrbRound6(meanLuma),
		MeanRoughness:  tcrbRound6(roughSum / totalPx),
		ContrastStdDev: tcrbRound6(math.Sqrt(variance)),
	}
	return maps, report, nil
}

// GenerateTexCarbonFile generates a procedural carbon composite texture and writes it atomically as PNG.
func GenerateTexCarbonFile(outPath string, opts TexCarbonOptions) (TexCarbonReport, error) {
	return GenerateTexCarbonFiles(TexCarbonOutputPaths{Primary: outPath}, opts)
}

// GenerateTexCarbonFiles generates a procedural carbon composite texture set and writes the primary PNG plus any requested auxiliary PBR maps.
func GenerateTexCarbonFiles(paths TexCarbonOutputPaths, opts TexCarbonOptions) (TexCarbonReport, error) {
	if strings.TrimSpace(paths.Primary) == "" {
		return TexCarbonReport{}, fmt.Errorf("media: output path is required")
	}
	maps, report, err := GenerateTexCarbonSet(opts)
	if err != nil {
		return TexCarbonReport{}, err
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexCarbonMode
	}

	if err := tcrbWritePNG(paths.Primary, maps.MapForMode(mode)); err != nil {
		return TexCarbonReport{}, err
	}
	report.Output = paths.Primary

	if p := strings.TrimSpace(paths.Height); p != "" {
		if err := tcrbWritePNG(p, maps.Height); err != nil {
			return TexCarbonReport{}, err
		}
		report.OutHeight = p
	}
	if p := strings.TrimSpace(paths.Roughness); p != "" {
		if err := tcrbWritePNG(p, maps.Roughness); err != nil {
			return TexCarbonReport{}, err
		}
		report.OutRoughness = p
	}
	if p := strings.TrimSpace(paths.Anisotropy); p != "" {
		if err := tcrbWritePNG(p, maps.Anisotropy); err != nil {
			return TexCarbonReport{}, err
		}
		report.OutAnisotropy = p
	}

	return report, nil
}

func tcrbWritePNG(outPath string, img image.Image) error {
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return WritePNG(outPath, img)
}

func tcrbResolveParams(opts TexCarbonOptions) (tcrbParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexCarbonWidth
	}
	if w < MinTexCarbonDim || w > MaxTexCarbonDim {
		return tcrbParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexCarbonDim, MaxTexCarbonDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexCarbonHeight
	}
	if h < MinTexCarbonDim || h > MaxTexCarbonDim {
		return tcrbParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexCarbonDim, MaxTexCarbonDim, h)
	}

	style := opts.Style
	if strings.TrimSpace(string(style)) == "" {
		style = DefaultTexCarbonStyle
	}
	style, err := ParseTexCarbonStyle(string(style))
	if err != nil {
		return tcrbParams{}, fmt.Errorf("media: %w", err)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexCarbonMode
	}
	mode, err = ParseTexCarbonMode(string(mode))
	if err != nil {
		return tcrbParams{}, fmt.Errorf("media: %w", err)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexCarbonScale
	}
	if scale < MinTexCarbonScale || scale > MaxTexCarbonScale {
		return tcrbParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexCarbonScale, MaxTexCarbonScale, scale)
	}

	clearcoat := opts.Clearcoat
	if math.IsNaN(clearcoat) || math.IsInf(clearcoat, 0) || clearcoat < MinTexCarbonClearcoat || clearcoat > MaxTexCarbonClearcoat {
		return tcrbParams{}, fmt.Errorf("media: clearcoat must be between %g and %g, got %v", MinTexCarbonClearcoat, MaxTexCarbonClearcoat, clearcoat)
	}

	c1Hex := strings.TrimSpace(opts.Color1)
	if c1Hex == "" {
		c1Hex = DefaultTexCarbonColor1
	}
	c1RGB, err := tcrbParseHexRGB(c1Hex)
	if err != nil {
		return tcrbParams{}, diag.Usagef("-color1: %v", err)
	}

	c2Hex := strings.TrimSpace(opts.Color2)
	if c2Hex == "" {
		if style == TexCarbonKevlar {
			c2Hex = DefaultTexCarbonKevlarColor
		} else {
			c2Hex = DefaultTexCarbonColor2
		}
	}
	c2RGB, err := tcrbParseHexRGB(c2Hex)
	if err != nil {
		return tcrbParams{}, diag.Usagef("-color2: %v", err)
	}

	return tcrbParams{
		width:     w,
		height:    h,
		style:     style,
		mode:      mode,
		scale:     scale,
		clearcoat: clearcoat,
		color1RGB: c1RGB,
		color2RGB: c2RGB,
		seed:      opts.Seed,
	}, nil
}

// tcrbSampleTwill evaluates 2x2 diagonal carbon twill weave (or hybrid carbon + Kevlar aramid weave).
func tcrbSampleTwill(u, v float64, p tcrbParams, kevlar bool) tcrbSample {
	tows := tcrbSnapMultiple(p.scale, 4)
	gx := u * float64(tows)
	gy := v * float64(tows)

	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)

	wi := tcrbMod(ix, tows)
	wj := tcrbMod(iy, tows)
	phase := (wi + wj) & 3

	isHoriz := phase < 2
	var across, spanT float64
	var towID int
	if isHoriz {
		across = fy
		if phase == 0 {
			spanT = fx * 0.5
		} else {
			spanT = 0.5 + fx*0.5
		}
		towID = wj
	} else {
		across = fx
		if phase == 2 {
			spanT = fy * 0.5
		} else {
			spanT = 0.5 + fy*0.5
		}
		towID = wi + tows
	}

	return tcrbShadeWovenTow(u, v, tows, across, spanT, isHoriz, kevlar, towID, p)
}

// tcrbSamplePlain evaluates tight 1x1 checkerboard automotive/aerospace plain-weave carbon fiber.
func tcrbSamplePlain(u, v float64, p tcrbParams) tcrbSample {
	tows := tcrbSnapMultiple(p.scale, 2)
	gx := u * float64(tows)
	gy := v * float64(tows)

	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)

	wi := tcrbMod(ix, tows)
	wj := tcrbMod(iy, tows)
	isHoriz := ((wi + wj) & 1) == 0

	var across, spanT float64
	var towID int
	if isHoriz {
		across = fy
		spanT = fx
		towID = wj
	} else {
		across = fx
		spanT = fy
		towID = wi + tows
	}

	return tcrbShadeWovenTow(u, v, tows, across, spanT, isHoriz, false, towID, p)
}

func tcrbShadeWovenTow(u, v float64, tows int, across, spanT float64, isHoriz, kevlar bool, towID int, p tcrbParams) tcrbSample {
	acrossDist := math.Abs(across-0.5) * 2.0 // 0 at tow crown, 1 at side seam
	dome := math.Sqrt(math.Max(0.0, 1.0-0.84*acrossDist*acrossDist))
	arch := math.Sin(tcrbClamp01(spanT) * math.Pi)

	edgeGap := tcrbSmoothstep(0.82, 1.0, acrossDist)
	underGap := 1.0 - tcrbSmoothstep(0.0, 0.18, arch)
	crevice := tcrbClamp01(math.Max(edgeGap*0.90, underGap*0.80))

	// Micro-filament striations running parallel to the tow axis.
	towHash := tcrbHash2D(towID, 13, p.seed+101)
	var noiseU, noiseV float64
	var pX, pY int
	if isHoriz {
		pX = tows * 2
		pY = tows * 10
		noiseU = u * float64(pX)
		noiseV = v * float64(pY)
	} else {
		pX = tows * 10
		pY = tows * 2
		noiseU = u * float64(pX)
		noiseV = v * float64(pY)
	}
	microNoise := tcrbPeriodicValueNoise(noiseU, noiseV, pX, pY, p.seed+307)
	filament := 0.5 + 0.35*math.Sin(across*2.0*math.Pi*7.0+towHash*6.2831853) + 0.30*(microNoise-0.5)
	filament = tcrbClamp01(filament)

	ao := 1.0 - 0.62*crevice
	height := tcrbClamp01(0.12 + 0.44*dome + 0.38*arch - 0.14*crevice + 0.03*(filament-0.5)*(1.0-crevice))

	// Compute anisotropic albedo shading with distinct horizontal vs vertical tow sheen contrast.
	var alb [3]float64
	coatSpec := math.Pow(tcrbClamp01(dome*arch), 3.0) * p.clearcoat * (1.0 - crevice)
	towVar := 0.94 + 0.12*towHash

	if kevlar && !isHoriz {
		// Golden-yellow aramid Kevlar weft tow with warm woven sheen.
		sheen := (0.48 + 0.52*arch) * (0.68 + 0.32*dome) * (0.88 + 0.24*filament) * ao * towVar
		for c := 0; c < 3; c++ {
			alb[c] = tcrbClamp01(p.color2RGB[c]*sheen + 0.14*coatSpec)
		}
	} else {
		// Carbon fiber tow: horizontal and vertical tows reflect light at different intensities.
		var baseMix float64
		if isHoriz {
			// Horizontal warp tows catch stronger grazing specular sheen.
			baseMix = tcrbClamp01((0.42 + 0.58*arch) * (0.52 + 0.48*dome) * (0.82 + 0.30*filament))
		} else {
			// Vertical weft tows present deeper charcoal tone with subtle highlight near crest.
			baseMix = tcrbClamp01((0.10 + 0.32*arch) * (0.42 + 0.42*dome) * (0.85 + 0.25*filament))
		}
		if kevlar {
			// In Kevlar mode, color2 is the gold aramid, so synthesize silver-graphite sheen from color1.
			for c := 0; c < 3; c++ {
				sheenColor := tcrbClamp01(p.color1RGB[c]*2.35 + 0.09)
				v := tcrbLerp(p.color1RGB[c]*0.55, sheenColor, baseMix) * ao * towVar
				alb[c] = tcrbClamp01(v + 0.16*coatSpec)
			}
		} else {
			for c := 0; c < 3; c++ {
				v := tcrbLerp(p.color1RGB[c]*0.65, p.color2RGB[c]*1.25, baseMix) * ao * towVar
				alb[c] = tcrbClamp01(v + 0.18*coatSpec)
			}
		}
	}

	// Roughness: glossy clearcoat resin (~0.12 at clearcoat=1) vs satin raw fiber (~0.36 at clearcoat=0).
	rawFiberRough := 0.32 + 0.10*(1.0-dome*arch) + 0.16*crevice + 0.06*(microNoise-0.5)
	if kevlar && !isHoriz {
		rawFiberRough += 0.08
	}
	coatRough := 0.10 + 0.06*(1.0-dome*arch) + 0.12*crevice + 0.03*(microNoise-0.5)
	roughness := tcrbClamp01(tcrbLerp(rawFiberRough, coatRough, p.clearcoat))

	// Anisotropy tangent angle map: horizontal (~0.08) vs vertical (~0.58), blending in crevices.
	baseAniso := 0.08
	if !isHoriz {
		baseAniso = 0.58
	}
	aniso := tcrbLerp(baseAniso+0.03*(filament-0.5), 0.33, crevice*0.75)

	return tcrbSample{
		albedo:    alb,
		height:    height,
		roughness: roughness,
		aniso:     tcrbClamp01(aniso),
	}
}

// tcrbSampleForged evaluates modern supercar forged chopped-tow marbled carbon composite.
// Uses periodic jittered Voronoi flakes with random per-flake orientation, internal fiber streaks,
// angular facet bevels, and marbled anisotropic sheen.
func tcrbSampleForged(u, v float64, p tcrbParams) tcrbSample {
	grid := p.scale
	if grid < 4 {
		grid = 4
	}
	gx := u*float64(grid) + 0.37
	gy := v*float64(grid) + 0.29

	baseX := int(math.Floor(gx))
	baseY := int(math.Floor(gy))

	d1 := 1e9
	d2 := 1e9
	bestI := 0
	bestJ := 0
	bestDX := 0.0
	bestDY := 0.0

	for dj := -2; dj <= 2; dj++ {
		rj := baseY + dj
		wj := tcrbMod(rj, grid)
		for di := -2; di <= 2; di++ {
			ci := baseX + di
			wi := tcrbMod(ci, grid)

			jx := 0.06 + 0.88*tcrbHash2D(wi, wj, p.seed+11)
			jy := 0.06 + 0.88*tcrbHash2D(wi, wj, p.seed+29)
			dx := gx - (float64(ci) + jx)
			dy := gy - (float64(rj) + jy)

			// Slight per-cell directional stretch produces angular chopped-tow chips rather than round cells.
			ang := tcrbHash2D(wi, wj, p.seed+53) * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := dx*ca + dy*sa
			ry := -dx*sa + dy*ca
			dist := math.Hypot(rx*0.82, ry*1.22)

			if dist < d1 {
				d2 = d1
				d1 = dist
				bestI = wi
				bestJ = wj
				bestDX = dx
				bestDY = dy
			} else if dist < d2 {
				d2 = dist
			}
		}
	}

	edgeDist := d2 - d1
	bevel := tcrbSmoothstep(0.0, 0.22, edgeDist)
	seam := 1.0 - bevel

	// Per-flake orientation angle in [0, pi) drives both anisotropy and marbled specular sheen.
	theta := tcrbHash2D(bestI, bestJ, p.seed+71) * math.Pi
	flakeZ := 0.42 + 0.48*tcrbHash2D(bestI, bestJ, p.seed+97)
	flakePhase := tcrbHash2D(bestI, bestJ, p.seed+131) * 6.2831853

	ca, sa := math.Cos(theta), math.Sin(theta)
	locAlong := bestDX*ca + bestDY*sa
	locAcross := -bestDX*sa + bestDY*ca

	// Unidirectional chopped-tow micro-fibers along the flake's orientation axis.
	fineNoise := tcrbPeriodicFBM(u*float64(grid*4), v*float64(grid*4), grid*4, grid*4, p.seed+173, 2)
	striation := 0.5 + 0.34*math.Sin(locAcross*24.0+flakePhase+0.6*math.Sin(locAlong*6.0)) + 0.24*(fineNoise-0.5)
	striation = tcrbClamp01(striation)

	// Marbled reflection: flakes oriented near the key reflection axis flash bright graphite-silver.
	reflectAlign := 0.5 + 0.5*math.Cos(2.0*(theta-0.62))
	sheen := tcrbClamp01(math.Pow(reflectAlign, 1.35)*(0.75+0.35*striation)*bevel + 0.08*striation)
	coatSpec := math.Pow(reflectAlign, 4.0) * bevel * p.clearcoat * 0.24

	ao := 0.52 + 0.48*bevel
	var alb [3]float64
	for c := 0; c < 3; c++ {
		base := tcrbLerp(p.color1RGB[c]*0.52, p.color2RGB[c]*1.45, sheen) * ao
		alb[c] = tcrbClamp01(base + coatSpec)
	}

	height := tcrbClamp01(0.12 + flakeZ*0.80*bevel + 0.05*(striation-0.5)*bevel)

	rawRough := 0.30 + 0.14*(1.0-reflectAlign) + 0.18*seam + 0.06*(fineNoise-0.5)
	coatRough := 0.09 + 0.06*(1.0-reflectAlign) + 0.14*seam + 0.03*(fineNoise-0.5)
	roughness := tcrbClamp01(tcrbLerp(rawRough, coatRough, p.clearcoat))

	aniso := tcrbClamp01(theta / math.Pi)

	return tcrbSample{
		albedo:    alb,
		height:    height,
		roughness: roughness,
		aniso:     aniso,
	}
}

// tcrbSampleHexmesh evaluates a sci-fi tactical hexagonal carbon-honeycomb armor weave.
// Uses an even-row offset hexagonal lattice so the pattern wraps seamlessly across [0,1)x[0,1).
func tcrbSampleHexmesh(u, v float64, p tcrbParams) tcrbSample {
	cols := p.scale
	if cols < 2 {
		cols = 2
	}
	halfRows := int(math.Round(float64(cols) / math.Sqrt(3.0)))
	if halfRows < 1 {
		halfRows = 1
	}
	rows := halfRows * 2
	aspect := float64(cols) / float64(rows)

	gx := u * float64(cols)
	gy := v * float64(rows)
	baseX := int(math.Floor(gx))
	baseY := int(math.Floor(gy))

	d1 := 1e9
	d2 := 1e9
	bestI := 0
	bestJ := 0
	bestDX := 0.0
	bestDY := 0.0

	for dj := -1; dj <= 1; dj++ {
		rj := baseY + dj
		wj := tcrbMod(rj, rows)
		offset := 0.0
		if (wj & 1) == 1 {
			offset = 0.5
		}
		for di := -1; di <= 1; di++ {
			ci := baseX + di
			wi := tcrbMod(ci, cols)
			cx := float64(ci) + 0.5 + offset
			cy := float64(rj) + 0.5
			dx := gx - cx
			dy := (gy - cy) * aspect
			dist := math.Hypot(dx, dy)
			if dist < d1 {
				d2 = d1
				d1 = dist
				bestI = wi
				bestJ = wj
				bestDX = dx
				bestDY = dy
			} else if dist < d2 {
				d2 = dist
			}
		}
	}

	edgeDist := (d2 - d1) * 0.5
	aa := math.Max(0.01, math.Min(0.04, float64(cols)/float64(p.width)*0.75))
	grooveW := 0.075
	hexMask := tcrbSmoothstep(grooveW-aa, grooveW+aa, edgeDist)
	bevel := tcrbSmoothstep(grooveW, grooveW+0.13, edgeDist)

	// Tri-directional carbon fiber orientation per hex armor pad (0, 60, 120 degrees).
	orientIdx := tcrbMod(bestI+bestJ, 3)
	theta := float64(orientIdx) * (math.Pi / 3.0)
	ca, sa := math.Cos(theta), math.Sin(theta)
	locAcross := -bestDX*sa + bestDY*ca

	cellHash := tcrbHash2D(bestI, bestJ, p.seed+211)
	fineNoise := tcrbPeriodicValueNoise(u*float64(cols*6), v*float64(rows*6), cols*6, rows*6, p.seed+263)
	striation := tcrbClamp01(0.5 + 0.35*math.Sin(locAcross*34.0+cellHash*6.283) + 0.20*(fineNoise-0.5))

	dome := tcrbClamp01(1.0 - 0.36*math.Pow(tcrbClamp01(d1/0.54), 2.0))
	reflectAlign := 0.5 + 0.5*math.Cos(2.0*(theta-0.35))
	padSheen := tcrbClamp01((0.30 + 0.55*reflectAlign) * (0.68 + 0.32*dome) * (0.85 + 0.28*striation))
	coatSpec := math.Pow(dome*bevel, 2.5) * reflectAlign * p.clearcoat * 0.22

	// Recessed honeycomb tech channel between hex carbon pads.
	var alb [3]float64
	for c := 0; c < 3; c++ {
		padCol := tcrbLerp(p.color1RGB[c]*0.62, p.color2RGB[c]*1.32, padSheen) * (0.72 + 0.28*bevel) * (0.94 + 0.12*cellHash)
		padCol = tcrbClamp01(padCol + coatSpec)
		grooveCol := tcrbClamp01(p.color1RGB[c]*0.34 + 0.03*fineNoise)
		alb[c] = tcrbLerp(grooveCol, padCol, hexMask)
	}

	padHeight := 0.42 + 0.42*bevel + 0.14*dome + 0.02*(striation-0.5)
	grooveHeight := 0.08 + 0.04*fineNoise
	height := tcrbClamp01(tcrbLerp(grooveHeight, padHeight, hexMask))

	rawPadRough := 0.30 + 0.10*(1.0-dome) + 0.06*(fineNoise-0.5)
	coatPadRough := 0.10 + 0.06*(1.0-dome) + 0.03*(fineNoise-0.5)
	padRough := tcrbLerp(rawPadRough, coatPadRough, p.clearcoat)
	grooveRough := tcrbLerp(0.58, 0.28, p.clearcoat) + 0.05*(fineNoise-0.5)
	roughness := tcrbClamp01(tcrbLerp(grooveRough, padRough, hexMask))

	padAniso := (theta/math.Pi)*0.85 + 0.075
	grooveAniso := 0.50
	aniso := tcrbClamp01(tcrbLerp(grooveAniso, padAniso, hexMask))

	return tcrbSample{
		albedo:    alb,
		height:    height,
		roughness: roughness,
		aniso:     aniso,
	}
}

func tcrbSnapMultiple(scale, mult int) int {
	if mult <= 1 {
		if scale < 1 {
			return 1
		}
		return scale
	}
	n := ((scale + mult/2) / mult) * mult
	if n < mult {
		n = mult
	}
	return n
}

func tcrbPeriodicFBM(x, y float64, periodX, periodY int, seed int64, octaves int) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	freq := 1
	for o := 0; o < octaves; o++ {
		px := periodX * freq
		py := periodY * freq
		sum += amp * tcrbPeriodicValueNoise(x*float64(freq), y*float64(freq), px, py, seed+int64(o)*997)
		norm += amp
		amp *= 0.5
		freq *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tcrbPeriodicValueNoise(x, y float64, periodX, periodY int, seed int64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	x0 := tcrbMod(ix, periodX)
	x1 := tcrbMod(ix+1, periodX)
	y0 := tcrbMod(iy, periodY)
	y1 := tcrbMod(iy+1, periodY)

	v00 := tcrbHash2D(x0, y0, seed)
	v10 := tcrbHash2D(x1, y0, seed)
	v01 := tcrbHash2D(x0, y1, seed)
	v11 := tcrbHash2D(x1, y1, seed)

	top := tcrbLerp(v00, v10, sx)
	bot := tcrbLerp(v01, v11, sx)
	return tcrbLerp(top, bot, sy)
}

func tcrbHash2D(x, y int, seed int64) float64 {
	h := uint64(x)*0x9E3779B185EBCA87 ^ uint64(y)*0xC2B2AE3D27D4EB4F ^ uint64(seed)*0x165667B19E3779F9
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return float64(h>>11) / float64(uint64(1)<<53)
}

func tcrbParseHexRGB(s string) ([3]float64, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return [3]float64{
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}, nil
}

func tcrbMod(a, n int) int {
	r := a % n
	if r < 0 {
		r += n
	}
	return r
}

func tcrbSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tcrbClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tcrbLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcrbClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tcrbToByte(v float64) uint8 {
	c := tcrbClamp01(v)
	return uint8(math.Round(c * 255.0))
}

func tcrbRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
