package mediatexpixelscale

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

const (
	// DefaultTexPerlinWidth is the default output width in pixels.
	DefaultTexPerlinWidth = 256
	// DefaultTexPerlinHeight is the default output height in pixels.
	DefaultTexPerlinHeight = 256
	// MinTexPerlinDim is the minimum allowed width or height in pixels.
	MinTexPerlinDim = 16
	// MaxTexPerlinDim is the maximum allowed width or height in pixels.
	MaxTexPerlinDim = 4096

	// DefaultTexPerlinMode is the default procedural noise mode.
	DefaultTexPerlinMode = tprlModeFBM

	// DefaultTexPerlinScale is the default base integer tiling period.
	DefaultTexPerlinScale = 4
	// MinTexPerlinScale is the minimum allowed base tiling period.
	MinTexPerlinScale = 1
	// MaxTexPerlinScale is the maximum allowed base tiling period.
	MaxTexPerlinScale = 128

	// DefaultTexPerlinOctaves is the default number of FBM octaves.
	DefaultTexPerlinOctaves = 4
	// MinTexPerlinOctaves is the minimum allowed octave count.
	MinTexPerlinOctaves = 1
	// MaxTexPerlinOctaves is the maximum allowed octave count.
	MaxTexPerlinOctaves = 8

	// DefaultTexPerlinPersistence is the default amplitude gain per octave.
	DefaultTexPerlinPersistence = 0.5
	// MaxTexPerlinPersistence is the maximum allowed persistence.
	MaxTexPerlinPersistence = 1.0

	// DefaultTexPerlinLacunarity is the default integer frequency multiplier per octave.
	DefaultTexPerlinLacunarity = 2
	// MinTexPerlinLacunarity is the minimum allowed integer lacunarity.
	MinTexPerlinLacunarity = 2
	// MaxTexPerlinLacunarity is the maximum allowed integer lacunarity.
	MaxTexPerlinLacunarity = 4

	// DefaultTexPerlinWarp is the default domain warp amplitude.
	DefaultTexPerlinWarp = 0.35
	// MinTexPerlinWarp is the minimum allowed domain warp amplitude.
	MinTexPerlinWarp = 0.0
	// MaxTexPerlinWarp is the maximum allowed domain warp amplitude.
	MaxTexPerlinWarp = 4.0

	// DefaultTexPerlinNormalize is the default output range normalization setting.
	DefaultTexPerlinNormalize = true
	// DefaultTexPerlinInvert is the default output inversion setting.
	DefaultTexPerlinInvert = false
	// DefaultTexPerlinSeed is the default deterministic seed.
	DefaultTexPerlinSeed = int64(1)
)

const (
	tprlModeFBM    = "perlin-fbm"
	tprlModeRidged = "perlin-ridged"
	tprlModeBillow = "billow"
	tprlModeWarped = "warped"
	tprlModeRGB    = "rgb"
)

// ListTexPerlinModes returns all supported periodic Perlin noise mode names in canonical order.
func ListTexPerlinModes() []string {
	return []string{
		tprlModeFBM,
		tprlModeRidged,
		tprlModeBillow,
		tprlModeWarped,
		tprlModeRGB,
	}
}

// ParseTexPerlinMode validates and normalizes a Perlin noise mode name.
func ParseTexPerlinMode(raw string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(raw))
	switch m {
	case tprlModeFBM, tprlModeRidged, tprlModeBillow, tprlModeWarped, tprlModeRGB:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex noise mode %q (want %s)", raw, strings.Join(ListTexPerlinModes(), ", "))
	}
}

// TexPerlinOptions configures seamless periodic Perlin noise texture synthesis.
type TexPerlinOptions struct {
	Width       int
	Height      int
	Mode        string
	Scale       int
	Octaves     int
	Persistence float64
	Lacunarity  int
	Warp        float64
	Normalize   bool
	Invert      bool
	Seed        int64
}

// DefaultTexPerlinOptions returns TexPerlinOptions populated with defaults.
func DefaultTexPerlinOptions() TexPerlinOptions {
	return TexPerlinOptions{
		Width:       DefaultTexPerlinWidth,
		Height:      DefaultTexPerlinHeight,
		Mode:        DefaultTexPerlinMode,
		Scale:       DefaultTexPerlinScale,
		Octaves:     DefaultTexPerlinOctaves,
		Persistence: DefaultTexPerlinPersistence,
		Lacunarity:  DefaultTexPerlinLacunarity,
		Warp:        DefaultTexPerlinWarp,
		Normalize:   DefaultTexPerlinNormalize,
		Invert:      DefaultTexPerlinInvert,
		Seed:        DefaultTexPerlinSeed,
	}
}

// TexPerlinReport summarizes a synthesized periodic Perlin noise texture.
type TexPerlinReport struct {
	Output    string  `json:"output,omitempty"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	Mode      string  `json:"mode"`
	Scale     int     `json:"scale"`
	Octaves   int     `json:"octaves"`
	Seed      int64   `json:"seed"`
	MinLuma   float64 `json:"minLuma"`
	MaxLuma   float64 `json:"maxLuma"`
	MeanLuma  float64 `json:"meanLuma"`
	SeamError float64 `json:"seamError"`
}

// tprlGradTable holds 16 isotropic unit-length 2D gradient vectors indexed by hash bits.
var tprlGradTable = [16][2]float64{
	{1.0, 0.0},
	{0.9238795325112867, 0.3826834323650898},
	{0.7071067811865476, 0.7071067811865475},
	{0.38268343236508984, 0.9238795325112867},
	{0.0, 1.0},
	{-0.3826834323650897, 0.9238795325112867},
	{-0.7071067811865475, 0.7071067811865476},
	{-0.9238795325112867, 0.3826834323650899},
	{-1.0, 0.0},
	{-0.9238795325112868, -0.38268343236508967},
	{-0.7071067811865477, -0.7071067811865475},
	{-0.38268343236509034, -0.9238795325112865},
	{0.0, -1.0},
	{0.38268343236509, -0.9238795325112866},
	{0.7071067811865474, -0.7071067811865477},
	{0.9238795325112865, -0.3826834323650904},
}

// TexPerlin synthesizes an opaque, strictly 2D-periodic tileable Perlin noise texture.
func TexPerlin(opts TexPerlinOptions) (*image.NRGBA, TexPerlinReport, error) {
	if opts.Width < MinTexPerlinDim || opts.Width > MaxTexPerlinDim {
		return nil, TexPerlinReport{}, fmt.Errorf("gen tex noise: width must be between %d and %d, got %d", MinTexPerlinDim, MaxTexPerlinDim, opts.Width)
	}
	if opts.Height < MinTexPerlinDim || opts.Height > MaxTexPerlinDim {
		return nil, TexPerlinReport{}, fmt.Errorf("gen tex noise: height must be between %d and %d, got %d", MinTexPerlinDim, MaxTexPerlinDim, opts.Height)
	}
	modeStr := opts.Mode
	if strings.TrimSpace(modeStr) == "" {
		modeStr = DefaultTexPerlinMode
	}
	mode, err := ParseTexPerlinMode(modeStr)
	if err != nil {
		return nil, TexPerlinReport{}, fmt.Errorf("gen tex noise: %w", err)
	}
	if opts.Scale < MinTexPerlinScale || opts.Scale > MaxTexPerlinScale {
		return nil, TexPerlinReport{}, fmt.Errorf("gen tex noise: scale must be between %d and %d, got %d", MinTexPerlinScale, MaxTexPerlinScale, opts.Scale)
	}
	if opts.Octaves < MinTexPerlinOctaves || opts.Octaves > MaxTexPerlinOctaves {
		return nil, TexPerlinReport{}, fmt.Errorf("gen tex noise: octaves must be between %d and %d, got %d", MinTexPerlinOctaves, MaxTexPerlinOctaves, opts.Octaves)
	}
	if math.IsNaN(opts.Persistence) || math.IsInf(opts.Persistence, 0) || opts.Persistence <= 0 || opts.Persistence > MaxTexPerlinPersistence {
		return nil, TexPerlinReport{}, fmt.Errorf("gen tex noise: persistence must be in (0, %g], got %v", MaxTexPerlinPersistence, opts.Persistence)
	}
	if opts.Lacunarity < MinTexPerlinLacunarity || opts.Lacunarity > MaxTexPerlinLacunarity {
		return nil, TexPerlinReport{}, fmt.Errorf("gen tex noise: lacunarity must be between %d and %d, got %d", MinTexPerlinLacunarity, MaxTexPerlinLacunarity, opts.Lacunarity)
	}
	if math.IsNaN(opts.Warp) || math.IsInf(opts.Warp, 0) || opts.Warp < MinTexPerlinWarp || opts.Warp > MaxTexPerlinWarp {
		return nil, TexPerlinReport{}, fmt.Errorf("gen tex noise: warp must be between %g and %g, got %v", MinTexPerlinWarp, MaxTexPerlinWarp, opts.Warp)
	}

	w, h := opts.Width, opts.Height
	total := w * h
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	img := image.NewNRGBA(image.Rect(0, 0, w, h))

	if mode == tprlModeRGB {
		chR := make([]float64, total)
		chG := make([]float64, total)
		chB := make([]float64, total)

		for y := range h {
			v := (float64(y) + 0.5) * invH
			rowBase := y * w
			for x := range w {
				u := (float64(x) + 0.5) * invW
				idx := rowBase + x
				chR[idx] = tprlEvalChannelFBM(u, v, opts.Scale, opts.Octaves, opts.Persistence, opts.Lacunarity, opts.Warp, opts.Seed)
				chG[idx] = tprlEvalChannelFBM(u, v, opts.Scale, opts.Octaves, opts.Persistence, opts.Lacunarity, opts.Warp, opts.Seed+104729)
				chB[idx] = tprlEvalChannelFBM(u, v, opts.Scale, opts.Octaves, opts.Persistence, opts.Lacunarity, opts.Warp, opts.Seed+224737)
			}
		}

		if opts.Normalize {
			tprlNormalizeSlice(chR)
			tprlNormalizeSlice(chG)
			tprlNormalizeSlice(chB)
		}

		for y := range h {
			rowBase := y * w
			rowOff := y * img.Stride
			for x := range w {
				idx := rowBase + x
				r := tprlClamp01(chR[idx])
				g := tprlClamp01(chG[idx])
				b := tprlClamp01(chB[idx])
				if opts.Invert {
					r = 1.0 - r
					g = 1.0 - g
					b = 1.0 - b
				}
				o := rowOff + x*4
				img.Pix[o+0] = tprlQuantizeU8(r)
				img.Pix[o+1] = tprlQuantizeU8(g)
				img.Pix[o+2] = tprlQuantizeU8(b)
				img.Pix[o+3] = 255
			}
		}
	} else {
		buf := make([]float64, total)
		for y := range h {
			v := (float64(y) + 0.5) * invH
			rowBase := y * w
			for x := range w {
				u := (float64(x) + 0.5) * invW
				buf[rowBase+x] = tprlEvalScalar(mode, u, v, opts.Scale, opts.Octaves, opts.Persistence, opts.Lacunarity, opts.Warp, opts.Seed)
			}
		}

		if opts.Normalize {
			tprlNormalizeSlice(buf)
		}

		for y := range h {
			rowBase := y * w
			rowOff := y * img.Stride
			for x := range w {
				val := tprlClamp01(buf[rowBase+x])
				if opts.Invert {
					val = 1.0 - val
				}
				q := tprlQuantizeU8(val)
				o := rowOff + x*4
				img.Pix[o+0] = q
				img.Pix[o+1] = q
				img.Pix[o+2] = q
				img.Pix[o+3] = 255
			}
		}
	}

	minLuma, maxLuma, meanLuma := tprlLumaStats(img)
	seamErr := tprlSeamError(img)

	report := TexPerlinReport{
		Width:     w,
		Height:    h,
		Mode:      mode,
		Scale:     opts.Scale,
		Octaves:   opts.Octaves,
		Seed:      opts.Seed,
		MinLuma:   minLuma,
		MaxLuma:   maxLuma,
		MeanLuma:  meanLuma,
		SeamError: seamErr,
	}
	return img, report, nil
}

// TexPerlinFile synthesizes a seamless periodic Perlin noise texture and writes it atomically as PNG.
func TexPerlinFile(outPath string, opts TexPerlinOptions) (TexPerlinReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexPerlinReport{}, fmt.Errorf("gen tex noise: output path is required")
	}
	img, report, err := TexPerlin(opts)
	if err != nil {
		return TexPerlinReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexPerlinReport{}, fmt.Errorf("gen tex noise: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexPerlinReport{}, err
	}
	report.Output = outPath
	return report, nil
}

// tprlEvalChannelFBM evaluates periodic FBM for one RGB channel with optional 1-level periodic domain warp.
func tprlEvalChannelFBM(u, v float64, scale, octaves int, persistence float64, lacunarity int, warp float64, seed int64) float64 {
	if warp > 0 {
		u, v = tprlApplyWarp1(u, v, scale, octaves, persistence, lacunarity, warp, seed)
	}
	return tprlFBM01(u, v, scale, octaves, persistence, lacunarity, seed)
}

// tprlEvalScalar evaluates a single-channel noise value in [0, 1] for fbm, ridged, billow, or warped mode.
func tprlEvalScalar(mode string, u, v float64, scale, octaves int, persistence float64, lacunarity int, warp float64, seed int64) float64 {
	if mode == tprlModeWarped {
		if warp > 0 {
			u, v = tprlApplyWarp2(u, v, scale, octaves, persistence, lacunarity, warp, seed)
		}
		return tprlFBM01(u, v, scale, octaves, persistence, lacunarity, seed)
	}

	if warp > 0 {
		u, v = tprlApplyWarp1(u, v, scale, octaves, persistence, lacunarity, warp, seed)
	}

	switch mode {
	case tprlModeRidged:
		return tprlRidged01(u, v, scale, octaves, persistence, lacunarity, seed)
	case tprlModeBillow:
		return tprlBillow01(u, v, scale, octaves, persistence, lacunarity, seed)
	default:
		return tprlFBM01(u, v, scale, octaves, persistence, lacunarity, seed)
	}
}

// tprlApplyWarp1 applies a 1-level periodic domain warp to normalized UV coordinates.
func tprlApplyWarp1(u, v float64, scale, octaves int, persistence float64, lacunarity int, warp float64, seed int64) (float64, float64) {
	warpOct := min(octaves, 3)
	amp := 0.5 * warp / float64(scale)
	qx := tprlFBMSigned(u, v, scale, warpOct, persistence, lacunarity, seed+1013)
	qy := tprlFBMSigned(u, v, scale, warpOct, persistence, lacunarity, seed+2027)
	return u + amp*qx, v + amp*qy
}

// tprlApplyWarp2 applies a 2-level periodic domain warp (q -> r -> final) to normalized UV coordinates.
func tprlApplyWarp2(u, v float64, scale, octaves int, persistence float64, lacunarity int, warp float64, seed int64) (float64, float64) {
	warpOct := min(octaves, 4)
	amp := warp / float64(scale)
	qx := tprlFBMSigned(u, v, scale, warpOct, persistence, lacunarity, seed+1013)
	qy := tprlFBMSigned(u, v, scale, warpOct, persistence, lacunarity, seed+2027)
	u1 := u + amp*qx
	v1 := v + amp*qy
	rx := tprlFBMSigned(u1, v1, scale, warpOct, persistence, lacunarity, seed+3041)
	ry := tprlFBMSigned(u1, v1, scale, warpOct, persistence, lacunarity, seed+4057)
	return u + amp*rx, v + amp*ry
}

// tprlFBMSigned evaluates multi-octave periodic gradient Perlin FBM in [-1, 1].
func tprlFBMSigned(u, v float64, scale, octaves int, persistence float64, lacunarity int, seed int64) float64 {
	sum := 0.0
	norm := 0.0
	amp := 1.0
	freq := scale
	for o := range octaves {
		n := tprlGradientNoise2D(u, v, freq, freq, seed+int64(o)*0x9e3779b9)
		sum += n * amp
		norm += amp
		amp *= persistence
		freq *= lacunarity
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

// tprlFBM01 evaluates multi-octave periodic gradient Perlin FBM mapped into [0, 1].
func tprlFBM01(u, v float64, scale, octaves int, persistence float64, lacunarity int, seed int64) float64 {
	return 0.5 + 0.5*tprlFBMSigned(u, v, scale, octaves, persistence, lacunarity, seed)
}

// tprlRidged01 evaluates multi-octave periodic ridged multifractal noise (1 - |n|)^2 in [0, 1].
func tprlRidged01(u, v float64, scale, octaves int, persistence float64, lacunarity int, seed int64) float64 {
	sum := 0.0
	norm := 0.0
	amp := 1.0
	freq := scale
	for o := range octaves {
		n := tprlGradientNoise2D(u, v, freq, freq, seed+int64(o)*0x9e3779b9)
		r := 1.0 - math.Abs(n)
		r *= r
		sum += r * amp
		norm += amp
		amp *= persistence
		freq *= lacunarity
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

// tprlBillow01 evaluates multi-octave periodic billow turbulence |n| in [0, 1].
func tprlBillow01(u, v float64, scale, octaves int, persistence float64, lacunarity int, seed int64) float64 {
	sum := 0.0
	norm := 0.0
	amp := 1.0
	freq := scale
	for o := range octaves {
		n := tprlGradientNoise2D(u, v, freq, freq, seed+int64(o)*0x9e3779b9)
		b := math.Abs(n)
		sum += b * amp
		norm += amp
		amp *= persistence
		freq *= lacunarity
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

// tprlGradientNoise2D evaluates strictly 2D-periodic gradient Perlin noise in [-1, 1]
// using quintic fade 6t^5 - 15t^4 + 10t^3 and integer lattice wrapping mod (periodX, periodY).
func tprlGradientNoise2D(u, v float64, periodX, periodY int, seed int64) float64 {
	fx := u * float64(periodX)
	fy := v * float64(periodY)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	tx := fx - float64(ix)
	ty := fy - float64(iy)

	x0 := tprlMod(ix, periodX)
	x1 := tprlMod(ix+1, periodX)
	y0 := tprlMod(iy, periodY)
	y1 := tprlMod(iy+1, periodY)

	sx := tprlFade(tx)
	sy := tprlFade(ty)

	n00 := tprlGradDot(x0, y0, tx, ty, seed)
	n10 := tprlGradDot(x1, y0, tx-1.0, ty, seed)
	n01 := tprlGradDot(x0, y1, tx, ty-1.0, seed)
	n11 := tprlGradDot(x1, y1, tx-1.0, ty-1.0, seed)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	val := (nx0 + (nx1-nx0)*sy) * math.Sqrt2
	if val < -1.0 {
		return -1.0
	}
	if val > 1.0 {
		return 1.0
	}
	return val
}

func tprlGradDot(gx, gy int, dx, dy float64, seed int64) float64 {
	g := tprlGradTable[tprlHash2U(gx, gy, seed)&15]
	return g[0]*dx + g[1]*dy
}

func tprlHash2U(x, y int, seed int64) uint64 {
	h := uint64(0x243f6a8885a308d3) ^
		uint64(seed)*0x9e3779b97f4a7c15 ^
		uint64(int64(x))*0xbf58476d1ce4e5b9 ^
		uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}

func tprlFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tprlMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tprlNormalizeSlice(vals []float64) {
	if len(vals) == 0 {
		return
	}
	lo, hi := vals[0], vals[0]
	for _, v := range vals[1:] {
		if v < lo {
			lo = v
		}
		if v > hi {
			hi = v
		}
	}
	span := hi - lo
	if span <= 1e-12 {
		return
	}
	inv := 1.0 / span
	for i, v := range vals {
		vals[i] = (v - lo) * inv
	}
}

func tprlLumaStats(img *image.NRGBA) (minLuma, maxLuma, meanLuma float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return 0, 0, 0
	}
	minLuma = 1.0
	maxLuma = 0.0
	sum := 0.0
	for y := range h {
		rowOff := y * img.Stride
		for x := range w {
			o := rowOff + x*4
			luma := (0.2126*float64(img.Pix[o+0]) + 0.7152*float64(img.Pix[o+1]) + 0.0722*float64(img.Pix[o+2])) / 255.0
			if luma < minLuma {
				minLuma = luma
			}
			if luma > maxLuma {
				maxLuma = luma
			}
			sum += luma
		}
	}
	return minLuma, maxLuma, sum / float64(w*h)
}

// tprlSeamError measures normalized RGB mean absolute error across horizontal and vertical tile wrap borders.
func tprlSeamError(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}

	hSum := 0.0
	for y := range h {
		oL := y * img.Stride
		oR := y*img.Stride + (w-1)*4
		hSum += math.Abs(float64(img.Pix[oL+0]) - float64(img.Pix[oR+0]))
		hSum += math.Abs(float64(img.Pix[oL+1]) - float64(img.Pix[oR+1]))
		hSum += math.Abs(float64(img.Pix[oL+2]) - float64(img.Pix[oR+2]))
	}
	horizMAE := hSum / (3.0 * 255.0 * float64(h))

	vSum := 0.0
	botRow := (h - 1) * img.Stride
	for x := range w {
		oT := x * 4
		oB := botRow + x*4
		vSum += math.Abs(float64(img.Pix[oT+0]) - float64(img.Pix[oB+0]))
		vSum += math.Abs(float64(img.Pix[oT+1]) - float64(img.Pix[oB+1]))
		vSum += math.Abs(float64(img.Pix[oT+2]) - float64(img.Pix[oB+2]))
	}
	vertMAE := vSum / (3.0 * 255.0 * float64(w))
	return 0.5 * (horizMAE + vertMAE)
}

func tprlClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tprlQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tprlClamp01(v) * 255.0))
}
