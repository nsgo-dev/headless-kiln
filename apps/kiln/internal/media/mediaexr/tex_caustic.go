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

// TexCausticMode names a procedural water or glass caustics synthesis mode.
type TexCausticMode string

const (
	TexCausticWater   TexCausticMode = "water"
	TexCausticPrism   TexCausticMode = "prism"
	TexCausticRipples TexCausticMode = "ripples"
)

const (
	DefaultTexCausticMode       = TexCausticWater
	DefaultTexCausticWidth      = 512
	DefaultTexCausticHeight     = 512
	MinTexCausticDim            = 16
	MaxTexCausticDim            = 4096
	DefaultTexCausticCells      = 8
	MinTexCausticCells          = 2
	MaxTexCausticCells          = 64
	DefaultTexCausticPhase      = 0.0
	DefaultTexCausticSharpness  = 3.5
	MinTexCausticSharpness      = 0.5
	MaxTexCausticSharpness      = 16.0
	DefaultTexCausticDispersion = 0.015
	MinTexCausticDispersion     = 0.0
	MaxTexCausticDispersion     = 0.1
	DefaultTexCausticBrightness = 1.0
	MinTexCausticBrightness     = 0.1
	MaxTexCausticBrightness     = 4.0
	DefaultTexCausticColor      = "#B8F2FF"
	DefaultTexCausticBgColor    = "#000000"
	DefaultTexCausticSeed       = int64(1)
)

const tcstTwoPi = 2.0 * math.Pi

// ListTexCausticModes returns all supported texcaustic mode names in canonical order.
func ListTexCausticModes() []string {
	return []string{
		string(TexCausticWater),
		string(TexCausticPrism),
		string(TexCausticRipples),
	}
}

// ParseTexCausticMode validates and normalizes a texcaustic mode name.
func ParseTexCausticMode(raw string) (TexCausticMode, error) {
	m := TexCausticMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexCausticWater, TexCausticPrism, TexCausticRipples:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex caustic mode %q (want %s)", raw, strings.Join(ListTexCausticModes(), ", "))
	}
}

// TexCausticOptions configures GenerateTexCaustic and GenerateTexCausticFile.
// Zero-value fields use defaults; set DispersionSet to explicitly pass Dispersion=0.
type TexCausticOptions struct {
	Width         int
	Height        int
	Mode          TexCausticMode
	Cells         int
	Phase         float64
	Sharpness     float64
	Dispersion    float64
	DispersionSet bool
	Brightness    float64
	Color         string
	BgColor       string
	Seed          int64
}

// DefaultTexCausticOptions returns TexCausticOptions populated with defaults.
func DefaultTexCausticOptions() TexCausticOptions {
	return TexCausticOptions{
		Width:         DefaultTexCausticWidth,
		Height:        DefaultTexCausticHeight,
		Mode:          DefaultTexCausticMode,
		Cells:         DefaultTexCausticCells,
		Phase:         DefaultTexCausticPhase,
		Sharpness:     DefaultTexCausticSharpness,
		Dispersion:    DefaultTexCausticDispersion,
		DispersionSet: true,
		Brightness:    DefaultTexCausticBrightness,
		Color:         DefaultTexCausticColor,
		BgColor:       DefaultTexCausticBgColor,
		Seed:          DefaultTexCausticSeed,
	}
}

// TexCausticReport summarizes a generated seamless tileable caustics texture.
type TexCausticReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Mode             string  `json:"mode"`
	Cells            int     `json:"cells"`
	Phase            float64 `json:"phase"`
	MeanIntensity    float64 `json:"meanIntensity"`
	PeakIntensity    float64 `json:"peakIntensity"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tcstParams struct {
	width      int
	height     int
	mode       TexCausticMode
	cells      int
	phase      float64
	sharpness  float64
	dispersion float64
	brightness float64
	color      [3]float64
	bgColor    [3]float64
	seed       int64
}

type tcstWave struct {
	kx    float64
	ky    float64
	omega float64
	phi   float64
	amp   float64
}

// GenerateTexCaustic synthesizes a strictly 2D-periodic, phase-looping underwater or glass caustics texture.
func GenerateTexCaustic(opts TexCausticOptions) (*image.NRGBA, TexCausticReport, error) {
	p, err := tcstResolve(opts)
	if err != nil {
		return nil, TexCausticReport{}, err
	}

	var rippleGroupA, rippleGroupB []tcstWave
	if p.mode == TexCausticRipples {
		rippleGroupA, rippleGroupB = tcstBuildRippleWaves(p.cells, p.seed)
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	intensitySum := 0.0
	peakIntensity := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW

			var rgb [3]float64
			switch p.mode {
			case TexCausticPrism:
				dispU := p.dispersion * 0.85
				dispV := p.dispersion * 0.55
				dispP := p.dispersion * 0.50

				rVal := tcstClamp01(tcstEvalWater(u+dispU, v+dispV, tcstWrapPhase(p.phase+dispP), p.cells, p.sharpness, p.seed) * p.brightness)
				gVal := tcstClamp01(tcstEvalWater(u, v, p.phase, p.cells, p.sharpness, p.seed) * p.brightness)
				bVal := tcstClamp01(tcstEvalWater(u-dispU, v-dispV, tcstWrapPhase(p.phase-dispP), p.cells, p.sharpness, p.seed) * p.brightness)

				rgb[0] = tcstLerp(p.bgColor[0], p.color[0], rVal)
				rgb[1] = tcstLerp(p.bgColor[1], p.color[1], gVal)
				rgb[2] = tcstLerp(p.bgColor[2], p.color[2], bVal)
			case TexCausticRipples:
				val := tcstClamp01(tcstEvalRipples(u, v, p.phase, p.sharpness, rippleGroupA, rippleGroupB) * p.brightness)
				rgb[0] = tcstLerp(p.bgColor[0], p.color[0], val)
				rgb[1] = tcstLerp(p.bgColor[1], p.color[1], val)
				rgb[2] = tcstLerp(p.bgColor[2], p.color[2], val)
			default: // TexCausticWater
				val := tcstClamp01(tcstEvalWater(u, v, p.phase, p.cells, p.sharpness, p.seed) * p.brightness)
				rgb[0] = tcstLerp(p.bgColor[0], p.color[0], val)
				rgb[1] = tcstLerp(p.bgColor[1], p.color[1], val)
				rgb[2] = tcstLerp(p.bgColor[2], p.color[2], val)
			}

			r8 := tcstQuantizeU8(rgb[0])
			g8 := tcstQuantizeU8(rgb[1])
			b8 := tcstQuantizeU8(rgb[2])

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = 255

			luma := (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
			intensitySum += luma
			if luma > peakIntensity {
				peakIntensity = luma
			}
		}
	}

	hDiff, vDiff := tcstSeamMAE(img)
	report := TexCausticReport{
		Width:            p.width,
		Height:           p.height,
		Mode:             string(p.mode),
		Cells:            p.cells,
		Phase:            tcstRound6(p.phase),
		MeanIntensity:    tcstRound6(intensitySum / float64(p.width*p.height)),
		PeakIntensity:    tcstRound6(peakIntensity),
		SeamlessEdgeDiff: tcstRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexCausticFile generates a seamless caustics texture and writes it atomically as PNG.
func GenerateTexCausticFile(outPath string, opts TexCausticOptions) (TexCausticReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexCausticReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexCaustic(opts)
	if err != nil {
		return TexCausticReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexCausticReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := WritePNG(outPath, img); err != nil {
		return TexCausticReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tcstResolve(opts TexCausticOptions) (tcstParams, error) {
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexCausticMode
	}
	mode, err := ParseTexCausticMode(string(mode))
	if err != nil {
		return tcstParams{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexCausticWidth
	}
	if w < MinTexCausticDim || w > MaxTexCausticDim {
		return tcstParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexCausticDim, MaxTexCausticDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexCausticHeight
	}
	if h < MinTexCausticDim || h > MaxTexCausticDim {
		return tcstParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexCausticDim, MaxTexCausticDim, h)
	}

	cells := opts.Cells
	if cells == 0 {
		cells = DefaultTexCausticCells
	}
	if cells < MinTexCausticCells || cells > MaxTexCausticCells {
		return tcstParams{}, fmt.Errorf("media: cells must be between %d and %d, got %d", MinTexCausticCells, MaxTexCausticCells, cells)
	}

	if math.IsNaN(opts.Phase) || math.IsInf(opts.Phase, 0) {
		return tcstParams{}, fmt.Errorf("media: phase must be finite, got %v", opts.Phase)
	}
	phase := tcstWrapPhase(opts.Phase)

	sharpness := opts.Sharpness
	if sharpness == 0 {
		sharpness = DefaultTexCausticSharpness
	}
	if math.IsNaN(sharpness) || math.IsInf(sharpness, 0) || sharpness < MinTexCausticSharpness || sharpness > MaxTexCausticSharpness {
		return tcstParams{}, fmt.Errorf("media: sharpness must be between %g and %g, got %v", MinTexCausticSharpness, MaxTexCausticSharpness, sharpness)
	}

	dispersion := opts.Dispersion
	if !opts.DispersionSet && dispersion == 0 {
		dispersion = DefaultTexCausticDispersion
	}
	if math.IsNaN(dispersion) || math.IsInf(dispersion, 0) || dispersion < MinTexCausticDispersion || dispersion > MaxTexCausticDispersion {
		return tcstParams{}, fmt.Errorf("media: dispersion must be between %g and %g, got %v", MinTexCausticDispersion, MaxTexCausticDispersion, dispersion)
	}

	brightness := opts.Brightness
	if brightness == 0 {
		brightness = DefaultTexCausticBrightness
	}
	if math.IsNaN(brightness) || math.IsInf(brightness, 0) || brightness < MinTexCausticBrightness || brightness > MaxTexCausticBrightness {
		return tcstParams{}, fmt.Errorf("media: brightness must be between %g and %g, got %v", MinTexCausticBrightness, MaxTexCausticBrightness, brightness)
	}

	colStr := strings.TrimSpace(opts.Color)
	if colStr == "" {
		colStr = DefaultTexCausticColor
	}
	col, err := tcstParseHexRGB(colStr)
	if err != nil {
		return tcstParams{}, diag.Usagef("-color: %v", err)
	}

	bgStr := strings.TrimSpace(opts.BgColor)
	if bgStr == "" {
		bgStr = DefaultTexCausticBgColor
	}
	bg, err := tcstParseHexRGB(bgStr)
	if err != nil {
		return tcstParams{}, diag.Usagef("-bg-color: %v", err)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexCausticSeed
	}

	return tcstParams{
		width:      w,
		height:     h,
		mode:       mode,
		cells:      cells,
		phase:      phase,
		sharpness:  sharpness,
		dispersion: dispersion,
		brightness: brightness,
		color:      col,
		bgColor:    bg,
		seed:       seed,
	}, nil
}

// tcstEvalWater evaluates dual-layer periodic Voronoi ridge interference (F2 - F1 inverted power web)
// with subtle periodic wave refraction warp so filaments curve organically and tile seamlessly.
func tcstEvalWater(u, v, phase float64, cells int, sharpness float64, seed int64) float64 {
	warpFreq := float64(max(1, cells/2))
	warpAmp := 0.14 / float64(cells)

	wu1 := u + warpAmp*math.Sin(tcstTwoPi*(warpFreq*v+phase))
	wv1 := v + warpAmp*math.Cos(tcstTwoPi*(warpFreq*u-phase))

	wu2 := u + 0.5/float64(cells) + warpAmp*math.Cos(tcstTwoPi*(warpFreq*v-phase))
	wv2 := v + 0.5/float64(cells) - warpAmp*math.Sin(tcstTwoPi*(warpFreq*u+phase))

	edge1 := tcstVoronoiRidge(wu1, wv1, phase, cells, seed)
	edge2 := tcstVoronoiRidge(wu2, wv2, tcstWrapPhase(-phase+0.37), cells, seed+104729)

	c1 := math.Pow(tcstClamp01(1.0-edge1*1.15), sharpness)
	c2 := math.Pow(tcstClamp01(1.0-edge2*1.15), sharpness)

	// Interference between two refracted wave fronts accentuates filament crossings.
	return tcstClamp01(0.55*c1 + 0.45*c2 + 0.60*c1*c2)
}

// tcstVoronoiRidge computes F2 - F1 over the 3x3 periodic Voronoi neighborhood with phase-orbiting points.
func tcstVoronoiRidge(u, v, phase float64, cells int, seed int64) float64 {
	fx := u * float64(cells)
	fy := v * float64(cells)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	lx := fx - float64(ix)
	ly := fy - float64(iy)

	d1 := math.Inf(1)
	d2 := math.Inf(1)

	for dy := -1; dy <= 1; dy++ {
		cy := tcstMod(iy+dy, cells)
		for dx := -1; dx <= 1; dx++ {
			cx := tcstMod(ix+dx, cells)
			ox, oy := tcstOrbitFeaturePoint(cx, cy, phase, seed)
			rx := float64(dx) + ox - lx
			ry := float64(dy) + oy - ly
			dist := math.Hypot(rx, ry)
			if dist < d1 {
				d2 = d1
				d1 = dist
			} else if dist < d2 {
				d2 = dist
			}
		}
	}
	return d2 - d1
}

// tcstOrbitFeaturePoint returns a smoothly phase-looping feature point inside [0.08, 0.92]^2 for cell (cx, cy).
func tcstOrbitFeaturePoint(cx, cy int, phase float64, seed int64) (float64, float64) {
	bx := tcstHash2F(cx, cy, seed+37)
	by := tcstHash2F(cx, cy, seed+7919)
	theta0 := tcstHash2F(cx, cy, seed+15485863) * tcstTwoPi
	orbitR := 0.14 + 0.14*tcstHash2F(cx, cy, seed+32452843)
	dir := 1.0
	if tcstHash2F(cx, cy, seed+49979687) < 0.5 {
		dir = -1.0
	}
	angle := theta0 + tcstTwoPi*dir*phase
	ox := 0.5 + (bx-0.5)*0.28 + orbitR*math.Cos(angle)
	oy := 0.5 + (by-0.5)*0.28 + orbitR*math.Sin(angle)
	return ox, oy
}

// tcstBuildRippleWaves constructs two deterministic periodic wave groups with integer wavevectors
// scaled by cells so all interference patterns tile seamlessly on [0, 1)^2 and loop over phase in [0, 1).
func tcstBuildRippleWaves(cells int, seed int64) (groupA, groupB []tcstWave) {
	c := float64(cells)
	h := float64(max(1, cells/2))
	q := float64(max(1, cells-max(1, cells/2)))
	// Base integer direction pairs (scaled by cells) covering diverse non-aligned angles.
	baseA := [][2]float64{
		{c, 0},
		{0, c},
		{h, c},
		{c, -h},
		{h, -q},
		{-q, h},
	}
	baseB := [][2]float64{
		{c, h},
		{-h, c},
		{q, -c},
		{-c, -q},
		{h, h},
		{h, -h},
	}

	groupA = tcstMakeWaveGroup(baseA, seed+101)
	groupB = tcstMakeWaveGroup(baseB, seed+9973)
	return groupA, groupB
}

func tcstMakeWaveGroup(dirs [][2]float64, seed int64) []tcstWave {
	waves := make([]tcstWave, len(dirs))
	ampSum := 0.0
	for i, d := range dirs {
		phi := tcstHash2F(i, 1, seed) * tcstTwoPi
		amp := 0.65 + 0.70*tcstHash2F(i, 2, seed)
		// Integer temporal frequency in {-2, -1, 1, 2} guarantees exact period 1 in phase.
		omegaChoices := []float64{-2, -1, 1, 2}
		omegaIdx := int(tcstHash2F(i, 3, seed) * float64(len(omegaChoices)))
		if omegaIdx >= len(omegaChoices) {
			omegaIdx = len(omegaChoices) - 1
		}
		waves[i] = tcstWave{
			kx:    d[0],
			ky:    d[1],
			omega: omegaChoices[omegaIdx],
			phi:   phi,
			amp:   amp,
		}
		ampSum += amp
	}
	if ampSum > 0 {
		for i := range waves {
			waves[i].amp /= ampSum
		}
	}
	return waves
}

// tcstEvalRipples evaluates smooth periodic multi-wave interference focusing ridges.
func tcstEvalRipples(u, v, phase, sharpness float64, groupA, groupB []tcstWave) float64 {
	sA := tcstSumWaves(u, v, phase, groupA)
	sB := tcstSumWaves(u, v, phase, groupB)

	dA := math.Hypot(sA, 0.06) - 0.06
	dB := math.Hypot(sB, 0.06) - 0.06

	rA := math.Pow(tcstClamp01(1.0-dA), sharpness)
	rB := math.Pow(tcstClamp01(1.0-dB), sharpness)

	return tcstClamp01(0.55*rA + 0.45*rB + 0.50*rA*rB)
}

func tcstSumWaves(u, v, phase float64, waves []tcstWave) float64 {
	sum := 0.0
	for _, w := range waves {
		arg := tcstTwoPi*(w.kx*u+w.ky*v+w.omega*phase) + w.phi
		sum += w.amp * math.Sin(arg)
	}
	return sum
}

// tcstSeamMAE measures normalized RGB mean absolute error across the horizontal (x=0 vs x=W-1)
// and vertical (y=0 vs y=H-1) tile wrap borders.
func tcstSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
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
	horizMAE = hSum / (3.0 * 255.0 * float64(h))

	vSum := 0.0
	botRow := (h - 1) * img.Stride
	for x := range w {
		oT := x * 4
		oB := botRow + x*4
		vSum += math.Abs(float64(img.Pix[oT+0]) - float64(img.Pix[oB+0]))
		vSum += math.Abs(float64(img.Pix[oT+1]) - float64(img.Pix[oB+1]))
		vSum += math.Abs(float64(img.Pix[oT+2]) - float64(img.Pix[oB+2]))
	}
	vertMAE = vSum / (3.0 * 255.0 * float64(w))
	return horizMAE, vertMAE
}

// tcstParseHexRGB parses #RRGGBB (or RRGGBB / #RGB) into normalized [0, 1] RGB channels.
func tcstParseHexRGB(s string) ([3]float64, error) {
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

// tcstHash2F returns a deterministic pseudo-random float64 in [0, 1) from (x, y, seed).
func tcstHash2F(x, y int, seed int64) float64 {
	h := uint64(0x243f6a8885a308d3) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tcstWrapPhase(p float64) float64 {
	w := p - math.Floor(p)
	if w >= 1.0 || w < 0.0 {
		return 0.0
	}
	return w
}

func tcstMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tcstClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tcstLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcstQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tcstClamp01(v) * 255.0))
}

func tcstRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
