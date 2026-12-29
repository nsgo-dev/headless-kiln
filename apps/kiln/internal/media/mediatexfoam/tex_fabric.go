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

// TexFabricWeave names a procedural weave or armor pattern for GenerateTexFabric.
type TexFabricWeave string

const (
	TexFabricPlain     TexFabricWeave = "plain"
	TexFabricTwill     TexFabricWeave = "twill"
	TexFabricTartan    TexFabricWeave = "tartan"
	TexFabricQuilted   TexFabricWeave = "quilted"
	TexFabricChainmail TexFabricWeave = "chainmail"
)

// TexFabricPreset names a built-in fabric or armor color palette preset.
type TexFabricPreset string

const (
	TexFabricPresetLinen         TexFabricPreset = "linen"
	TexFabricPresetDenim         TexFabricPreset = "denim"
	TexFabricPresetBurlap        TexFabricPreset = "burlap"
	TexFabricPresetCrimsonTartan TexFabricPreset = "crimson-tartan"
	TexFabricPresetGambeson      TexFabricPreset = "gambeson"
	TexFabricPresetSteelMail     TexFabricPreset = "steel-mail"
)

const (
	DefaultTexFabricWidth     = 512
	DefaultTexFabricHeight    = 512
	MinTexFabricDim           = 16
	MaxTexFabricDim           = 4096
	DefaultTexFabricWeave     = TexFabricPlain
	DefaultTexFabricPreset    = TexFabricPresetLinen
	DefaultTexFabricThreads   = 32
	MinTexFabricThreads       = 4
	MaxTexFabricThreads       = 256
	DefaultTexFabricRoughness = 0.15
	MinTexFabricRoughness     = 0.0
	MaxTexFabricRoughness     = 1.0
	DefaultTexFabricSeed      = int64(1)
)

// ListTexFabricWeaves returns all supported fabric weave patterns in canonical order.
func ListTexFabricWeaves() []string {
	return []string{
		string(TexFabricPlain),
		string(TexFabricTwill),
		string(TexFabricTartan),
		string(TexFabricQuilted),
		string(TexFabricChainmail),
	}
}

// ParseTexFabricWeave validates and normalizes a fabric weave name.
func ParseTexFabricWeave(raw string) (TexFabricWeave, error) {
	w := TexFabricWeave(strings.ToLower(strings.TrimSpace(raw)))
	switch w {
	case TexFabricPlain, TexFabricTwill, TexFabricTartan, TexFabricQuilted, TexFabricChainmail:
		return w, nil
	default:
		return "", fmt.Errorf("unknown gen tex fabric weave %q (want %s)", raw, strings.Join(ListTexFabricWeaves(), ", "))
	}
}

// ListTexFabricPresets returns all supported fabric color presets in canonical order.
func ListTexFabricPresets() []string {
	return []string{
		string(TexFabricPresetLinen),
		string(TexFabricPresetDenim),
		string(TexFabricPresetBurlap),
		string(TexFabricPresetCrimsonTartan),
		string(TexFabricPresetGambeson),
		string(TexFabricPresetSteelMail),
	}
}

// ParseTexFabricPreset validates and normalizes a fabric preset name.
func ParseTexFabricPreset(raw string) (TexFabricPreset, error) {
	p := TexFabricPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexFabricPresetLinen, TexFabricPresetDenim, TexFabricPresetBurlap,
		TexFabricPresetCrimsonTartan, TexFabricPresetGambeson, TexFabricPresetSteelMail:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex fabric preset %q (want %s)", raw, strings.Join(ListTexFabricPresets(), ", "))
	}
}

// TexFabricOptions configures GenerateTexFabric and GenerateTexFabricFile.
type TexFabricOptions struct {
	Width     int
	Height    int
	Weave     TexFabricWeave
	Preset    TexFabricPreset
	Threads   int
	Roughness float64
	WarpColor string
	WeftColor string
	HeightMap bool
	Seed      int64
}

// DefaultTexFabricOptions returns TexFabricOptions populated with defaults.
func DefaultTexFabricOptions() TexFabricOptions {
	return TexFabricOptions{
		Width:     DefaultTexFabricWidth,
		Height:    DefaultTexFabricHeight,
		Weave:     DefaultTexFabricWeave,
		Preset:    DefaultTexFabricPreset,
		Threads:   DefaultTexFabricThreads,
		Roughness: DefaultTexFabricRoughness,
		Seed:      DefaultTexFabricSeed,
	}
}

// TexFabricReport summarizes a generated seamless procedural fabric texture.
type TexFabricReport struct {
	Output         string  `json:"output,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Weave          string  `json:"weave"`
	Preset         string  `json:"preset"`
	Threads        int     `json:"threads"`
	HeightMap      bool    `json:"heightMap"`
	MeanLuminance  float64 `json:"meanLuminance"`
	ContrastStdDev float64 `json:"contrastStdDev"`
}

type tfbrPalette struct {
	warp   [3]float64
	weft   [3]float64
	accent [3]float64
	gap    [3]float64
}

type tfbrParams struct {
	weave     TexFabricWeave
	threads   int
	roughness float64
	palette   tfbrPalette
	heightMap bool
	seed      int64
}

type tfbrSample struct {
	rgb    [3]float64
	height float64
}

// GenerateTexFabric synthesizes a strictly 2D-periodic seamless woven fabric albedo
// or grayscale height/bump map for game PBR workflows.
func GenerateTexFabric(opts TexFabricOptions) (*image.NRGBA, TexFabricReport, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexFabricWidth
	}
	if w < MinTexFabricDim || w > MaxTexFabricDim {
		return nil, TexFabricReport{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexFabricDim, MaxTexFabricDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexFabricHeight
	}
	if h < MinTexFabricDim || h > MaxTexFabricDim {
		return nil, TexFabricReport{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexFabricDim, MaxTexFabricDim, h)
	}

	weave := opts.Weave
	if strings.TrimSpace(string(weave)) == "" {
		weave = DefaultTexFabricWeave
	}
	weave, err := ParseTexFabricWeave(string(weave))
	if err != nil {
		return nil, TexFabricReport{}, fmt.Errorf("media: %w", err)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexFabricPreset
	}
	preset, err = ParseTexFabricPreset(string(preset))
	if err != nil {
		return nil, TexFabricReport{}, fmt.Errorf("media: %w", err)
	}

	threads := opts.Threads
	if threads == 0 {
		threads = DefaultTexFabricThreads
	}
	if threads < MinTexFabricThreads || threads > MaxTexFabricThreads {
		return nil, TexFabricReport{}, fmt.Errorf("media: threads must be between %d and %d, got %d", MinTexFabricThreads, MaxTexFabricThreads, threads)
	}

	roughness := opts.Roughness
	if math.IsNaN(roughness) || math.IsInf(roughness, 0) || roughness < MinTexFabricRoughness || roughness > MaxTexFabricRoughness {
		return nil, TexFabricReport{}, fmt.Errorf("media: roughness must be between %g and %g, got %v", MinTexFabricRoughness, MaxTexFabricRoughness, roughness)
	}

	pal := tfbrPresetPalette(preset)
	if s := strings.TrimSpace(opts.WarpColor); s != "" {
		c, err := tfbrParseHexRGB(s)
		if err != nil {
			return nil, TexFabricReport{}, diag.Usagef("-warp: %v", err)
		}
		pal.warp = c
	}
	if s := strings.TrimSpace(opts.WeftColor); s != "" {
		c, err := tfbrParseHexRGB(s)
		if err != nil {
			return nil, TexFabricReport{}, diag.Usagef("-weft: %v", err)
		}
		pal.weft = c
	}

	params := tfbrParams{
		weave:     weave,
		threads:   threads,
		roughness: roughness,
		palette:   pal,
		heightMap: opts.HeightMap,
		seed:      opts.Seed,
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	lumaSum := 0.0
	lumaSqSum := 0.0
	for y := range h {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		for x := range w {
			u := (float64(x) + 0.5) * invW
			s := tfbrEval(params, u, v)

			var r8, g8, b8 uint8
			if params.heightMap {
				v8 := tfbrQuantizeU8(s.height)
				r8, g8, b8 = v8, v8, v8
			} else {
				r8 = tfbrQuantizeU8(s.rgb[0])
				g8 = tfbrQuantizeU8(s.rgb[1])
				b8 = tfbrQuantizeU8(s.rgb[2])
			}

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = 255

			luma := (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
			lumaSum += luma
			lumaSqSum += luma * luma
		}
	}

	totalPx := float64(w * h)
	meanLuma := lumaSum / totalPx
	variance := lumaSqSum/totalPx - meanLuma*meanLuma
	if variance < 0 {
		variance = 0
	}

	report := TexFabricReport{
		Width:          w,
		Height:         h,
		Weave:          string(weave),
		Preset:         string(preset),
		Threads:        threads,
		HeightMap:      opts.HeightMap,
		MeanLuminance:  meanLuma,
		ContrastStdDev: math.Sqrt(variance),
	}
	return img, report, nil
}

// GenerateTexFabricFile synthesizes a seamless fabric texture and writes it atomically as PNG.
func GenerateTexFabricFile(outPath string, opts TexFabricOptions) (TexFabricReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexFabricReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexFabric(opts)
	if err != nil {
		return TexFabricReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexFabricReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexFabricReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tfbrPresetPalette(preset TexFabricPreset) tfbrPalette {
	switch preset {
	case TexFabricPresetDenim:
		return tfbrPalette{
			warp:   tfbrMustHex("#2c4a70"),
			weft:   tfbrMustHex("#b8c2cc"),
			accent: tfbrMustHex("#1d3352"),
			gap:    tfbrMustHex("#162336"),
		}
	case TexFabricPresetBurlap:
		return tfbrPalette{
			warp:   tfbrMustHex("#a88454"),
			weft:   tfbrMustHex("#8f6c40"),
			accent: tfbrMustHex("#6e502c"),
			gap:    tfbrMustHex("#42301a"),
		}
	case TexFabricPresetCrimsonTartan:
		return tfbrPalette{
			warp:   tfbrMustHex("#9e1f24"),
			weft:   tfbrMustHex("#1c4a32"),
			accent: tfbrMustHex("#d4a838"),
			gap:    tfbrMustHex("#1a1414"),
		}
	case TexFabricPresetGambeson:
		return tfbrPalette{
			warp:   tfbrMustHex("#7a5b3e"),
			weft:   tfbrMustHex("#61452d"),
			accent: tfbrMustHex("#c7b28e"),
			gap:    tfbrMustHex("#2e1f14"),
		}
	case TexFabricPresetSteelMail:
		return tfbrPalette{
			warp:   tfbrMustHex("#9aa3ad"),
			weft:   tfbrMustHex("#6d7680"),
			accent: tfbrMustHex("#d6dde5"),
			gap:    tfbrMustHex("#1a1e24"),
		}
	default: // TexFabricPresetLinen
		return tfbrPalette{
			warp:   tfbrMustHex("#d9ccb4"),
			weft:   tfbrMustHex("#c9b99c"),
			accent: tfbrMustHex("#b09d7d"),
			gap:    tfbrMustHex("#6e6250"),
		}
	}
}

func tfbrEval(p tfbrParams, u, v float64) tfbrSample {
	u = u - math.Floor(u)
	v = v - math.Floor(v)

	switch p.weave {
	case TexFabricTwill:
		return tfbrEvalTwill(p, u, v, false)
	case TexFabricTartan:
		return tfbrEvalTwill(p, u, v, true)
	case TexFabricQuilted:
		return tfbrEvalQuilted(p, u, v)
	case TexFabricChainmail:
		return tfbrEvalChainmail(p, u, v)
	default:
		return tfbrEvalPlain(p, u, v)
	}
}

// tfbrEvalPlain synthesizes a 1x1 over-under woven linen / burlap / canvas pattern.
func tfbrEvalPlain(p tfbrParams, u, v float64) tfbrSample {
	t := p.threads
	fx := u * float64(t)
	fy := v * float64(t)
	ix := tfbrMod(int(math.Floor(fx)), t)
	iy := tfbrMod(int(math.Floor(fy)), t)
	lx := fx - math.Floor(fx)
	ly := fy - math.Floor(fy)

	// Rounded thread cross-section profiles across each cell.
	wxProfile := tfbrThreadProfile(lx, 0.43)
	wyProfile := tfbrThreadProfile(ly, 0.43)

	// 1x1 over-under undulation; boundaries lx=0,1 and ly=0,1 sit at 0.5 for seamless wrap.
	warpOver := (ix+iy)&1 == 0
	var warpArch, weftArch float64
	if warpOver {
		warpArch = 0.5 + 0.5*math.Sin(math.Pi*ly)
		weftArch = 0.5 - 0.5*math.Sin(math.Pi*lx)
	} else {
		warpArch = 0.5 - 0.5*math.Sin(math.Pi*ly)
		weftArch = 0.5 + 0.5*math.Sin(math.Pi*lx)
	}

	hWarp := 0.0
	if wxProfile > 0 {
		hWarp = (0.30 + 0.70*wxProfile) * (0.45 + 0.55*warpArch)
	}
	hWeft := 0.0
	if wyProfile > 0 {
		hWeft = (0.30 + 0.70*wyProfile) * (0.45 + 0.55*weftArch)
	}

	return tfbrShadeWoven(p, u, v, ix, iy, lx, ly, wxProfile, wyProfile, hWarp, hWeft, p.palette.warp, p.palette.weft)
}

// tfbrEvalTwill synthesizes a diagonal 2x2 twill weave (and Scottish tartan plaid when tartan=true).
func tfbrEvalTwill(p tfbrParams, u, v float64, tartan bool) tfbrSample {
	t := p.threads
	fx := u * float64(t)
	fy := v * float64(t)
	ix := tfbrMod(int(math.Floor(fx)), t)
	iy := tfbrMod(int(math.Floor(fy)), t)
	lx := fx - math.Floor(fx)
	ly := fy - math.Floor(fy)

	wxProfile := tfbrThreadProfile(lx, 0.45)
	wyProfile := tfbrThreadProfile(ly, 0.45)

	// Integer diagonal cycle count guarantees strict 2D periodicity for every Threads value.
	diagCycles := (t + 2) / 4
	if diagCycles < 1 {
		diagCycles = 1
	}
	phase := 2.0 * math.Pi * float64(diagCycles) * (u + v)
	wave := math.Sin(phase)
	// Sharpen the sine slightly for crisp 2/2 twill ribs.
	sharpWave := math.Tanh(1.6 * wave)
	warpArch := 0.5 + 0.5*sharpWave
	weftArch := 0.5 - 0.5*sharpWave

	hWarp := 0.0
	if wxProfile > 0 {
		hWarp = (0.32 + 0.68*wxProfile) * (0.40 + 0.60*warpArch)
	}
	hWeft := 0.0
	if wyProfile > 0 {
		hWeft = (0.32 + 0.68*wyProfile) * (0.40 + 0.60*weftArch)
	}

	warpCol := p.palette.warp
	weftCol := p.palette.weft
	if tartan {
		settRepeats := t / 16
		if settRepeats < 1 {
			settRepeats = 1
		}
		warpCol = tfbrTartanSettColor(u*float64(settRepeats), p.palette)
		weftCol = tfbrTartanSettColor(v*float64(settRepeats), p.palette)
	}

	return tfbrShadeWoven(p, u, v, ix, iy, lx, ly, wxProfile, wyProfile, hWarp, hWeft, warpCol, weftCol)
}

// tfbrTartanSettColor returns a symmetric Scottish tartan band color along a periodic sett coordinate.
func tfbrTartanSettColor(pos float64, pal tfbrPalette) [3]float64 {
	f := pos - math.Floor(pos)
	// Mirror around 0.5 for a classic symmetric tartan sett.
	d := math.Abs(f - 0.5) // [0, 0.5]
	dark := tfbrScaleRGB(pal.gap, 0.85)
	switch {
	case d < 0.025:
		return pal.accent
	case d < 0.14:
		return pal.warp
	case d < 0.175:
		return dark
	case d < 0.21:
		return pal.weft
	case d < 0.24:
		return dark
	case d < 0.38:
		return pal.weft
	case d < 0.415:
		return dark
	case d < 0.44:
		return pal.accent
	default:
		return pal.warp
	}
}

// tfbrShadeWoven composites warp, weft, recessed gap, per-thread dye variation, and periodic fiber fuzz.
func tfbrShadeWoven(p tfbrParams, u, v float64, ix, iy int, lx, ly, wxProfile, wyProfile, hWarp, hWeft float64, warpCol, weftCol [3]float64) tfbrSample {
	fuzz := 0.0
	if p.roughness > 0 {
		freq := tfbrClampInt(p.threads*4, 16, 256)
		n1 := tfbrPeriodicNoise(u, v, freq, freq, p.seed+911)
		n2 := tfbrPeriodicNoise(u, v, tfbrClampInt(freq*2, 32, 512), tfbrClampInt(freq*2, 32, 512), p.seed+2089)
		fuzz = (0.65*n1 + 0.35*n2 - 0.5) * p.roughness
	}

	if hWarp <= 0 && hWeft <= 0 {
		h := tfbrClamp01(0.08 + fuzz*0.08)
		rgb := tfbrAddRGB(p.palette.gap, fuzz*0.12)
		return tfbrSample{rgb: rgb, height: h}
	}

	if hWarp >= hWeft {
		// Warp thread runs vertically along Y; add subtle longitudinal fiber streaks and yarn tint.
		yarnVar := (tfbrHash2F(ix, 0, p.seed+31) - 0.5) * (0.04 + 0.14*p.roughness)
		fiberStreak := math.Sin(2.0*math.Pi*lx*3.0+tfbrHash2F(ix, 1, p.seed+67)*6.28) * 0.03 * (0.3 + p.roughness)
		shade := 0.68 + 0.34*hWarp + fiberStreak
		h := tfbrClamp01(hWarp + fuzz*0.14 + fiberStreak*0.5)
		rgb := tfbrAddRGB(tfbrScaleRGB(warpCol, shade), yarnVar+fuzz*0.22)
		return tfbrSample{rgb: rgb, height: h}
	}

	// Weft thread runs horizontally along X.
	yarnVar := (tfbrHash2F(0, iy, p.seed+47) - 0.5) * (0.04 + 0.14*p.roughness)
	fiberStreak := math.Sin(2.0*math.Pi*ly*3.0+tfbrHash2F(1, iy, p.seed+83)*6.28) * 0.03 * (0.3 + p.roughness)
	shade := 0.68 + 0.34*hWeft + fiberStreak
	h := tfbrClamp01(hWeft + fuzz*0.14 + fiberStreak*0.5)
	rgb := tfbrAddRGB(tfbrScaleRGB(weftCol, shade), yarnVar+fuzz*0.22)
	return tfbrSample{rgb: rgb, height: h}
}

// tfbrEvalQuilted synthesizes diamond-stitched padded gambeson / upholstered leather quilting.
func tfbrEvalQuilted(p tfbrParams, u, v float64) tfbrSample {
	// Integer diamond repeat count ensures strict periodicity on (u+v)*N and (u-v)*N.
	n := p.threads / 4
	if n < 2 {
		n = 2
	}
	du := (u + v) * float64(n)
	dv := (u - v) * float64(n)
	lx := du - math.Floor(du)
	ly := dv - math.Floor(dv)

	// Pillowy diamond cushion profile with recessed stitch borders and corner dimples.
	px := math.Sin(math.Pi * lx)
	py := math.Sin(math.Pi * ly)
	pillow := math.Pow(tfbrClamp01(px*py), 0.55)

	dEdgeX := math.Min(lx, 1.0-lx)
	dEdgeY := math.Min(ly, 1.0-ly)
	dEdge := math.Min(dEdgeX, dEdgeY)

	// Recessed stitch channel along diamond borders.
	seamWidth := 0.075
	seamMask := 1.0 - tfbrSmoothstep(0.0, seamWidth, dEdge)

	// Dashed stitch thread running along the center of the seam channel.
	var along float64
	if dEdgeX < dEdgeY {
		along = ly
	} else {
		along = lx
	}
	stitchDash := tfbrSmoothstep(0.15, 0.45, math.Sin(2.0*math.Pi*along*6.0))
	stitchCore := 1.0 - tfbrSmoothstep(0.0, 0.024, dEdge)
	stitchFac := stitchCore * stitchDash

	// Fine woven backing / leather grain micro-noise.
	grain := 0.0
	if p.roughness > 0 {
		freq := tfbrClampInt(n*16, 16, 256)
		g1 := tfbrPeriodicNoise(u, v, freq, freq, p.seed+1201)
		g2 := tfbrPeriodicNoise(u, v, tfbrClampInt(freq*2, 32, 512), tfbrClampInt(freq*2, 32, 512), p.seed+2417)
		grain = (0.6*g1 + 0.4*g2 - 0.5) * p.roughness
	}

	// Subtle underlying cloth weave texture inside the padded diamonds.
	microWeave := 0.03 * math.Sin(2.0*math.Pi*u*float64(p.threads*2)) * math.Sin(2.0*math.Pi*v*float64(p.threads*2))

	h := 0.14 + 0.80*pillow
	h = tfbrLerp(h, 0.08, seamMask)
	h = tfbrLerp(h, 0.46, stitchFac*0.75)
	h = tfbrClamp01(h + grain*0.14 + microWeave)

	baseCol := tfbrLerpRGB(p.palette.weft, p.palette.warp, pillow)
	shaded := tfbrScaleRGB(baseCol, 0.58+0.48*pillow)
	shaded = tfbrLerpRGB(shaded, p.palette.gap, seamMask*0.72)
	shaded = tfbrLerpRGB(shaded, p.palette.accent, stitchFac*0.88)
	shaded = tfbrAddRGB(shaded, grain*0.20+microWeave)

	return tfbrSample{rgb: shaded, height: h}
}

// tfbrEvalChainmail synthesizes interlocking circular metallic armor rings.
func tfbrEvalChainmail(p tfbrParams, u, v float64) tfbrSample {
	cols := p.threads / 2
	if cols < 2 {
		cols = 2
	}
	// Keep row count even so alternating half-cell staggered rows wrap seamlessly at v=0/1.
	rows := (cols / 2) * 2
	if rows < 2 {
		rows = 2
	}

	gx := u * float64(cols)
	gy := v * float64(rows)
	baseIx := int(math.Floor(gx))
	baseIy := int(math.Floor(gy))

	const (
		rOut = 0.62
		rIn  = 0.38
		rMid = 0.5 * (rOut + rIn)
		half = 0.5 * (rOut - rIn)
	)

	bestH := 0.0
	bestSpec := 0.0
	bestRingID := 0
	hit := false

	for dy := -1; dy <= 1; dy++ {
		ry := baseIy + dy
		rowWrap := tfbrMod(ry, rows)
		rowShift := 0.0
		if rowWrap&1 == 1 {
			rowShift = 0.5
		}
		for dx := -1; dx <= 1; dx++ {
			rx := baseIx + dx
			cx := float64(rx) + 0.5 + rowShift
			cy := float64(ry) + 0.5
			px := gx - cx
			py := gy - cy

			dist := math.Hypot(px, py)
			if dist < rIn || dist > rOut {
				continue
			}

			normT := (dist - rMid) / half
			tubeSq := 1.0 - normT*normT
			if tubeSq <= 0 {
				continue
			}
			tube := math.Sqrt(tubeSq)

			// Tilt each ring slightly based on row parity so neighbors interlock cleanly.
			tiltSign := 1.0
			if rowWrap&1 == 1 {
				tiltSign = -1.0
			}
			interlock := 0.5 + 0.22*(py/rOut) + 0.14*tiltSign*(px/rOut)
			h := tfbrClamp01(0.28 + 0.58*tube*tfbrClamp01(interlock+0.35))

			if !hit || h > bestH {
				hit = true
				bestH = h
				// Directional metallic highlight along upper-left rim of torus cross-section.
				angle := math.Atan2(py, px)
				rimLight := 0.5 + 0.5*math.Cos(angle+2.35)
				bestSpec = math.Pow(tube, 1.8) * (0.35 + 0.65*rimLight)
				colWrap := tfbrMod(rx, cols)
				bestRingID = rowWrap*cols + colWrap
			}
		}
	}

	grain := 0.0
	if p.roughness > 0 {
		freq := tfbrClampInt(cols*8, 16, 256)
		n := tfbrPeriodicNoise(u, v, freq, freq, p.seed+3109)
		grain = (n - 0.5) * p.roughness
	}

	if !hit {
		h := tfbrClamp01(0.05 + grain*0.05)
		rgb := tfbrAddRGB(p.palette.gap, grain*0.08)
		return tfbrSample{rgb: rgb, height: h}
	}

	ringVar := (tfbrHash2F(bestRingID, 7, p.seed+521) - 0.5) * (0.06 + 0.14*p.roughness)
	metalCol := tfbrLerpRGB(p.palette.weft, p.palette.warp, bestH)
	metalCol = tfbrLerpRGB(metalCol, p.palette.accent, bestSpec*0.62)
	metalCol = tfbrAddRGB(metalCol, ringVar+grain*0.18)

	h := tfbrClamp01(bestH + grain*0.10)
	return tfbrSample{rgb: metalCol, height: h}
}

// tfbrThreadProfile returns a smooth rounded cross-section in [0, 1] for a thread centered at 0.5.
func tfbrThreadProfile(localPos, halfWidth float64) float64 {
	d := math.Abs(localPos - 0.5)
	if d >= halfWidth {
		return 0
	}
	t := d / halfWidth
	return math.Sqrt(1.0 - t*t)
}

func tfbrPeriodicNoise(u, v float64, freqX, freqY int, seed int64) float64 {
	x := u * float64(freqX)
	y := v * float64(freqY)
	ix0 := int(math.Floor(x))
	iy0 := int(math.Floor(y))
	tx := x - float64(ix0)
	ty := y - float64(iy0)

	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	x0 := tfbrMod(ix0, freqX)
	x1 := tfbrMod(ix0+1, freqX)
	y0 := tfbrMod(iy0, freqY)
	y1 := tfbrMod(iy0+1, freqY)

	v00 := tfbrHash2F(x0, y0, seed)
	v10 := tfbrHash2F(x1, y0, seed)
	v01 := tfbrHash2F(x0, y1, seed)
	v11 := tfbrHash2F(x1, y1, seed)

	nx0 := tfbrLerp(v00, v10, sx)
	nx1 := tfbrLerp(v01, v11, sx)
	return tfbrLerp(nx0, nx1, sy)
}

func tfbrHash2F(x, y int, seed int64) float64 {
	h := uint64(0x243f6a8885a308d3) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tfbrParseHexRGB(s string) ([3]float64, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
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

func tfbrMustHex(s string) [3]float64 {
	c, err := tfbrParseHexRGB(s)
	if err != nil {
		panic(err)
	}
	return c
}

func tfbrSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tfbrClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tfbrMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tfbrClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tfbrClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tfbrLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tfbrLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		tfbrLerp(a[0], b[0], t),
		tfbrLerp(a[1], b[1], t),
		tfbrLerp(a[2], b[2], t),
	}
}

func tfbrScaleRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{
		tfbrClamp01(c[0] * s),
		tfbrClamp01(c[1] * s),
		tfbrClamp01(c[2] * s),
	}
}

func tfbrAddRGB(c [3]float64, delta float64) [3]float64 {
	return [3]float64{
		tfbrClamp01(c[0] + delta),
		tfbrClamp01(c[1] + delta),
		tfbrClamp01(c[2] + delta),
	}
}

func tfbrQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tfbrClamp01(v) * 255.0))
}
