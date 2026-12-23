package mediasprite

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexNoiseType names a strictly 2D-periodic procedural noise pattern.
type TexNoiseType string

const (
	TexNoisePerlin       TexNoiseType = "perlin"
	TexNoiseFBM          TexNoiseType = "fbm"
	TexNoiseRidged       TexNoiseType = "ridged"
	TexNoiseVoronoiF1    TexNoiseType = "voronoi-f1"
	TexNoiseVoronoiEdge  TexNoiseType = "voronoi-edge"
	TexNoiseVoronoiColor TexNoiseType = "voronoi-color"
	TexNoiseMarble       TexNoiseType = "marble"
	TexNoiseWoodRings    TexNoiseType = "wood-rings"
)

const (
	DefaultTexNoiseType       = TexNoiseFBM
	DefaultTexNoiseWidth      = 256
	DefaultTexNoiseHeight     = 256
	MinTexNoiseDim            = 16
	MaxTexNoiseDim            = 2048
	DefaultTexNoiseScale      = 4
	MinTexNoiseScale          = 1
	MaxTexNoiseScale          = 64
	DefaultTexNoiseOctaves    = 4
	MinTexNoiseOctaves        = 1
	MaxTexNoiseOctaves        = 8
	DefaultTexNoiseLacunarity = 2
	MinTexNoiseLacunarity     = 2
	MaxTexNoiseLacunarity     = 4
	DefaultTexNoiseGain       = 0.5
	MinTexNoiseGain           = 0.1
	MaxTexNoiseGain           = 0.9
	DefaultTexNoiseContrast   = 1.0
	MinTexNoiseContrast       = 0.1
	MaxTexNoiseContrast       = 4.0
	DefaultTexNoiseSeed       = int64(1)
	DefaultTexNoiseColorA     = "#000000"
	DefaultTexNoiseColorB     = "#ffffff"
)

// ListTexNoiseTypes returns all 8 supported 2D-periodic noise type names in canonical order.
func ListTexNoiseTypes() []string {
	return []string{
		string(TexNoisePerlin),
		string(TexNoiseFBM),
		string(TexNoiseRidged),
		string(TexNoiseVoronoiF1),
		string(TexNoiseVoronoiEdge),
		string(TexNoiseVoronoiColor),
		string(TexNoiseMarble),
		string(TexNoiseWoodRings),
	}
}

// ParseTexNoiseType validates and normalizes a procedural texture noise type name.
func ParseTexNoiseType(raw string) (TexNoiseType, error) {
	t := TexNoiseType(strings.ToLower(strings.TrimSpace(raw)))
	switch t {
	case TexNoisePerlin,
		TexNoiseFBM,
		TexNoiseRidged,
		TexNoiseVoronoiF1,
		TexNoiseVoronoiEdge,
		TexNoiseVoronoiColor,
		TexNoiseMarble,
		TexNoiseWoodRings:
		return t, nil
	default:
		return "", fmt.Errorf("unknown gen tex noise type %q (want %s)", raw, strings.Join(ListTexNoiseTypes(), ", "))
	}
}

// TexNoiseOptions configures GenerateTexNoise and GenerateTexNoiseFile.
type TexNoiseOptions struct {
	Type       TexNoiseType
	Width      int
	Height     int
	Scale      int
	Octaves    int
	Lacunarity int
	Gain       float64
	Contrast   float64
	Invert     bool
	ColorA     string
	ColorB     string
	Seed       int64
}

// DefaultTexNoiseOptions returns TexNoiseOptions populated with defaults.
func DefaultTexNoiseOptions() TexNoiseOptions {
	return TexNoiseOptions{
		Type:       DefaultTexNoiseType,
		Width:      DefaultTexNoiseWidth,
		Height:     DefaultTexNoiseHeight,
		Scale:      DefaultTexNoiseScale,
		Octaves:    DefaultTexNoiseOctaves,
		Lacunarity: DefaultTexNoiseLacunarity,
		Gain:       DefaultTexNoiseGain,
		Contrast:   DefaultTexNoiseContrast,
		Invert:     false,
		ColorA:     DefaultTexNoiseColorA,
		ColorB:     DefaultTexNoiseColorB,
		Seed:       DefaultTexNoiseSeed,
	}
}

// TexNoiseReport summarizes a generated 2D-periodic procedural noise texture.
type TexNoiseReport struct {
	Output       string  `json:"output,omitempty"`
	Type         string  `json:"type"`
	Width        int     `json:"width"`
	Height       int     `json:"height"`
	Scale        int     `json:"scale"`
	Octaves      int     `json:"octaves"`
	Seed         int64   `json:"seed"`
	MeanLuma     float64 `json:"meanLuma"`
	HorizSeamMAE float64 `json:"horizSeamMAE"`
	VertSeamMAE  float64 `json:"vertSeamMAE"`
}

// GenerateTexNoise synthesizes a strictly 2D-periodic tileable procedural noise texture.
func GenerateTexNoise(opts TexNoiseOptions) (*image.NRGBA, TexNoiseReport, error) {
	noiseType := opts.Type
	if strings.TrimSpace(string(noiseType)) == "" {
		noiseType = DefaultTexNoiseType
	}
	noiseType, err := ParseTexNoiseType(string(noiseType))
	if err != nil {
		return nil, TexNoiseReport{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexNoiseWidth
	}
	if w < MinTexNoiseDim || w > MaxTexNoiseDim {
		return nil, TexNoiseReport{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexNoiseDim, MaxTexNoiseDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexNoiseHeight
	}
	if h < MinTexNoiseDim || h > MaxTexNoiseDim {
		return nil, TexNoiseReport{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexNoiseDim, MaxTexNoiseDim, h)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexNoiseScale
	}
	if scale < MinTexNoiseScale || scale > MaxTexNoiseScale {
		return nil, TexNoiseReport{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexNoiseScale, MaxTexNoiseScale, scale)
	}

	octaves := opts.Octaves
	if octaves == 0 {
		octaves = DefaultTexNoiseOctaves
	}
	if octaves < MinTexNoiseOctaves || octaves > MaxTexNoiseOctaves {
		return nil, TexNoiseReport{}, fmt.Errorf("media: octaves must be between %d and %d, got %d", MinTexNoiseOctaves, MaxTexNoiseOctaves, octaves)
	}

	lacunarity := opts.Lacunarity
	if lacunarity == 0 {
		lacunarity = DefaultTexNoiseLacunarity
	}
	if lacunarity < MinTexNoiseLacunarity || lacunarity > MaxTexNoiseLacunarity {
		return nil, TexNoiseReport{}, fmt.Errorf("media: lacunarity must be between %d and %d, got %d", MinTexNoiseLacunarity, MaxTexNoiseLacunarity, lacunarity)
	}

	gain := opts.Gain
	if gain == 0 {
		gain = DefaultTexNoiseGain
	}
	if math.IsNaN(gain) || math.IsInf(gain, 0) || gain < MinTexNoiseGain || gain > MaxTexNoiseGain {
		return nil, TexNoiseReport{}, fmt.Errorf("media: gain must be between %g and %g, got %v", MinTexNoiseGain, MaxTexNoiseGain, gain)
	}

	contrast := opts.Contrast
	if contrast == 0 {
		contrast = DefaultTexNoiseContrast
	}
	if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast < MinTexNoiseContrast || contrast > MaxTexNoiseContrast {
		return nil, TexNoiseReport{}, fmt.Errorf("media: contrast must be between %g and %g, got %v", MinTexNoiseContrast, MaxTexNoiseContrast, contrast)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexNoiseSeed
	}

	colAStr := strings.TrimSpace(opts.ColorA)
	if colAStr == "" {
		colAStr = DefaultTexNoiseColorA
	}
	colA, err := tnoiParseHexRGB(colAStr)
	if err != nil {
		return nil, TexNoiseReport{}, fmt.Errorf("media: color-a: %w", err)
	}

	colBStr := strings.TrimSpace(opts.ColorB)
	if colBStr == "" {
		colBStr = DefaultTexNoiseColorB
	}
	colB, err := tnoiParseHexRGB(colBStr)
	if err != nil {
		return nil, TexNoiseReport{}, fmt.Errorf("media: color-b: %w", err)
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	lumaSum := 0.0
	for y := range h {
		v := float64(y) * invH
		rowOff := y * img.Stride
		for x := range w {
			u := float64(x) * invW
			var rgb [3]float64
			if noiseType == TexNoiseVoronoiColor {
				vr := tnoiVoronoi2D(u, v, scale, scale, seed)
				c := tnoiCellColor(vr.cx, vr.cy, seed)
				for i := range 3 {
					ch := tnoiApplyContrast(c[i], contrast)
					if opts.Invert {
						ch = 1.0 - ch
					}
					rgb[i] = tnoiLerp(colA[i], colB[i], ch)
				}
			} else {
				val := tnoiEvalScalar(noiseType, u, v, scale, octaves, lacunarity, gain, seed)
				val = tnoiApplyContrast(val, contrast)
				if opts.Invert {
					val = 1.0 - val
				}
				rgb[0] = tnoiLerp(colA[0], colB[0], val)
				rgb[1] = tnoiLerp(colA[1], colB[1], val)
				rgb[2] = tnoiLerp(colA[2], colB[2], val)
			}

			r8 := tnoiQuantizeU8(rgb[0])
			g8 := tnoiQuantizeU8(rgb[1])
			b8 := tnoiQuantizeU8(rgb[2])

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = 255

			lumaSum += (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
		}
	}

	hSeam, vSeam := tnoiSeamMAE(img)
	report := TexNoiseReport{
		Type:         string(noiseType),
		Width:        w,
		Height:       h,
		Scale:        scale,
		Octaves:      octaves,
		Seed:         seed,
		MeanLuma:     lumaSum / float64(w*h),
		HorizSeamMAE: hSeam,
		VertSeamMAE:  vSeam,
	}
	return img, report, nil
}

// GenerateTexNoiseFile generates a 2D-periodic procedural noise texture and writes it atomically as PNG.
func GenerateTexNoiseFile(outPath string, opts TexNoiseOptions) (TexNoiseReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexNoiseReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexNoise(opts)
	if err != nil {
		return TexNoiseReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexNoiseReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexNoiseReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tnoiEvalScalar(t TexNoiseType, u, v float64, scale, octaves, lacunarity int, gain float64, seed int64) float64 {
	switch t {
	case TexNoisePerlin:
		return tnoiPerlin2D(u, v, scale, scale, seed)
	case TexNoiseFBM:
		return tnoiFBM2D(u, v, scale, octaves, lacunarity, gain, seed)
	case TexNoiseRidged:
		return tnoiRidged2D(u, v, scale, octaves, lacunarity, gain, seed)
	case TexNoiseVoronoiF1:
		vr := tnoiVoronoi2D(u, v, scale, scale, seed)
		return tnoiClamp01(vr.f1 * 1.15)
	case TexNoiseVoronoiEdge:
		vr := tnoiVoronoi2D(u, v, scale, scale, seed)
		return tnoiClamp01(vr.edgeDist * 1.6)
	case TexNoiseMarble:
		turb := tnoiFBM2D(u, v, scale, octaves, lacunarity, gain, seed)
		phase := (u*float64(scale) + v*float64(scale) + 1.2*(turb-0.5)) * 2.0 * math.Pi
		return 0.5 + 0.5*math.Sin(phase)
	case TexNoiseWoodRings:
		turb := tnoiFBM2D(u, v, scale, octaves, lacunarity, gain, seed)
		// C-infinity periodic radial distance on the [0,1)^2 torus.
		cx := 0.5 * (1.0 - math.Cos(2.0*math.Pi*u))
		cy := 0.5 * (1.0 - math.Cos(2.0*math.Pi*v))
		r := math.Sqrt(cx + cy)
		ring := (r*float64(scale) + 0.65*(turb-0.5)) * 2.0 * math.Pi
		return 0.5 + 0.5*math.Sin(ring)
	default:
		return tnoiFBM2D(u, v, scale, octaves, lacunarity, gain, seed)
	}
}

// tnoiPerlin2D evaluates strictly 2D-periodic gradient Perlin noise with integer periods (px, py).
func tnoiPerlin2D(u, v float64, px, py int, seed int64) float64 {
	fx := u * float64(px)
	fy := v * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	tx := fx - float64(ix)
	ty := fy - float64(iy)

	sx := tx * tx * tx * (tx*(tx*6.0-15.0) + 10.0)
	sy := ty * ty * ty * (ty*(ty*6.0-15.0) + 10.0)

	x0 := tnoiMod(ix, px)
	x1 := tnoiMod(ix+1, px)
	y0 := tnoiMod(iy, py)
	y1 := tnoiMod(iy+1, py)

	n00 := tnoiGradDot(x0, y0, tx, ty, seed)
	n10 := tnoiGradDot(x1, y0, tx-1.0, ty, seed)
	n01 := tnoiGradDot(x0, y1, tx, ty-1.0, seed)
	n11 := tnoiGradDot(x1, y1, tx-1.0, ty-1.0, seed)

	top := n00 + (n10-n00)*sx
	bot := n01 + (n11-n01)*sx
	val := top + (bot-top)*sy
	return tnoiClamp01(0.5 + val*0.7071067811865476)
}

func tnoiGradDot(cx, cy int, dx, dy float64, seed int64) float64 {
	angle := tnoiHash2F(cx, cy, seed) * 2.0 * math.Pi
	return math.Cos(angle)*dx + math.Sin(angle)*dy
}

// tnoiFBM2D computes strictly 2D-periodic fractional Brownian motion using integer lacunarity.
func tnoiFBM2D(u, v float64, scale, octaves, lacunarity int, gain float64, seed int64) float64 {
	sum := 0.0
	amp := 1.0
	norm := 0.0
	freq := scale
	for o := range octaves {
		sum += amp * tnoiPerlin2D(u, v, freq, freq, seed+int64(o)*1009)
		norm += amp
		freq *= lacunarity
		amp *= gain
	}
	if norm == 0 {
		return 0.5
	}
	return tnoiClamp01(sum / norm)
}

// tnoiRidged2D computes strictly 2D-periodic ridged multifractal noise.
func tnoiRidged2D(u, v float64, scale, octaves, lacunarity int, gain float64, seed int64) float64 {
	sum := 0.0
	amp := 1.0
	norm := 0.0
	freq := scale
	for o := range octaves {
		n := tnoiPerlin2D(u, v, freq, freq, seed+int64(o)*1009)
		ridge := 1.0 - math.Abs(n*2.0-1.0)
		ridge *= ridge
		sum += amp * ridge
		norm += amp
		freq *= lacunarity
		amp *= gain
	}
	if norm == 0 {
		return 0.5
	}
	return tnoiClamp01(sum / norm)
}

type tnoiVoronoiResult struct {
	f1       float64
	edgeDist float64
	cx, cy   int
}

// tnoiVoronoi2D computes strictly 2D-periodic Voronoi F1 distance, exact distance-to-edge, and wrapped cell ID.
func tnoiVoronoi2D(u, v float64, px, py int, seed int64) tnoiVoronoiResult {
	fx := u * float64(px)
	fy := v * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))

	bestD2 := 1e9
	bestRx, bestRy := 0.0, 0.0
	bestCx, bestCy := 0, 0

	var pts [9][2]float64
	idx := 0
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := tnoiMod(ix+dx, px)
			cy := tnoiMod(iy+dy, py)
			ox := 0.1 + 0.8*tnoiHash2F(cx, cy, seed+37)
			oy := 0.1 + 0.8*tnoiHash2F(cx, cy, seed+7919)
			rx := float64(ix+dx) + ox - fx
			ry := float64(iy+dy) + oy - fy
			pts[idx] = [2]float64{rx, ry}
			idx++
			d2 := rx*rx + ry*ry
			if d2 < bestD2 {
				bestD2 = d2
				bestRx, bestRy = rx, ry
				bestCx, bestCy = cx, cy
			}
		}
	}

	edgeDist := 1e9
	for _, p := range pts {
		ddx := p[0] - bestRx
		ddy := p[1] - bestRy
		l2 := ddx*ddx + ddy*ddy
		if l2 < 1e-12 {
			continue
		}
		mx := 0.5 * (bestRx + p[0])
		my := 0.5 * (bestRy + p[1])
		invL := 1.0 / math.Sqrt(l2)
		d := mx*ddx*invL + my*ddy*invL
		if d < edgeDist {
			edgeDist = d
		}
	}
	if edgeDist < 0 {
		edgeDist = 0
	}

	return tnoiVoronoiResult{
		f1:       math.Sqrt(bestD2),
		edgeDist: edgeDist,
		cx:       bestCx,
		cy:       bestCy,
	}
}

func tnoiCellColor(cx, cy int, seed int64) [3]float64 {
	return [3]float64{
		tnoiHash2F(cx, cy, seed+101),
		tnoiHash2F(cx, cy, seed+211),
		tnoiHash2F(cx, cy, seed+307),
	}
}

// tnoiSeamMAE measures normalized RGB mean absolute error across the horizontal (x=0 vs x=W-1)
// and vertical (y=0 vs y=H-1) tile wrap borders.
func tnoiSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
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

// tnoiParseHexRGB parses #RRGGBB (or RRGGBB / #RGB) into normalized [0, 1] RGB channels.
func tnoiParseHexRGB(s string) ([3]float64, error) {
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

// tnoiHash2F returns a deterministic pseudo-random float64 in [0, 1) from (x, y, seed).
func tnoiHash2F(x, y int, seed int64) float64 {
	h := uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tnoiApplyContrast(v, contrast float64) float64 {
	return tnoiClamp01((v-0.5)*contrast + 0.5)
}

func tnoiMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tnoiClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tnoiLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tnoiQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tnoiClamp01(v) * 255.0))
}
