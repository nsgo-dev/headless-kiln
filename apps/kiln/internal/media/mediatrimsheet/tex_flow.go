package mediatrimsheet

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexFlowMode names a 2D flow-map velocity field generator mode.
type TexFlowMode string

const (
	TexFlowCurl      TexFlowMode = "curl"
	TexFlowRiver     TexFlowMode = "river"
	TexFlowVortex    TexFlowMode = "vortex"
	TexFlowRadial    TexFlowMode = "radial"
	TexFlowWaterfall TexFlowMode = "waterfall"
	// TexFlowWaves is a lattice of interfering sine currents along the axes and diagonals, with phases from the seed and -scale periods across the tile.
	TexFlowWaves TexFlowMode = "waves"
)

const (
	DefaultTexFlowMode       = TexFlowCurl
	DefaultTexFlowWidth      = 512
	DefaultTexFlowHeight     = 512
	MinTexFlowDim            = 16
	MaxTexFlowDim            = 4096
	DefaultTexFlowScale      = 4
	MinTexFlowScale          = 1
	MaxTexFlowScale          = 64
	DefaultTexFlowOctaves    = 3
	MinTexFlowOctaves        = 1
	MaxTexFlowOctaves        = 8
	DefaultTexFlowStrength   = 1.0
	MaxTexFlowStrength       = 16.0
	DefaultTexFlowTurbulence = 0.35
	MinTexFlowTurbulence     = 0.0
	MaxTexFlowTurbulence     = 8.0
	DefaultTexFlowAngle      = 0.0
	DefaultTexFlowSpiral     = 0.0
	MinTexFlowSpiral         = -1.0
	MaxTexFlowSpiral         = 1.0
	DefaultTexFlowCenterX    = 0.5
	DefaultTexFlowCenterY    = 0.5
	DefaultTexFlowBlueSpeed  = true
	DefaultTexFlowSeed       = int64(1)
)

// ListTexFlowModes returns all supported flow-map mode names in canonical order.
func ListTexFlowModes() []string {
	return []string{
		string(TexFlowCurl),
		string(TexFlowRiver),
		string(TexFlowVortex),
		string(TexFlowRadial),
		string(TexFlowWaterfall),
		string(TexFlowWaves),
	}
}

// ParseTexFlowMode validates and normalizes a flow-map mode name.
func ParseTexFlowMode(raw string) (TexFlowMode, error) {
	m := TexFlowMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexFlowCurl,
		TexFlowRiver,
		TexFlowVortex,
		TexFlowRadial,
		TexFlowWaterfall,
		TexFlowWaves:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex flow mode %q (want %s)", raw, strings.Join(ListTexFlowModes(), ", "))
	}
}

// TexFlowOptions configures GenerateTexFlow and GenerateTexFlowFile.
type TexFlowOptions struct {
	Mode       TexFlowMode
	Width      int
	Height     int
	Scale      int
	Octaves    int
	Strength   float64
	Turbulence float64
	Angle      float64
	Spiral     float64
	CenterX    float64
	CenterY    float64
	FlipY      bool
	BlueSpeed  bool
	Seed       int64
}

// DefaultTexFlowOptions returns TexFlowOptions populated with defaults.
func DefaultTexFlowOptions() TexFlowOptions {
	return TexFlowOptions{
		Mode:       DefaultTexFlowMode,
		Width:      DefaultTexFlowWidth,
		Height:     DefaultTexFlowHeight,
		Scale:      DefaultTexFlowScale,
		Octaves:    DefaultTexFlowOctaves,
		Strength:   DefaultTexFlowStrength,
		Turbulence: DefaultTexFlowTurbulence,
		Angle:      DefaultTexFlowAngle,
		Spiral:     DefaultTexFlowSpiral,
		CenterX:    DefaultTexFlowCenterX,
		CenterY:    DefaultTexFlowCenterY,
		FlipY:      false,
		BlueSpeed:  DefaultTexFlowBlueSpeed,
		Seed:       DefaultTexFlowSeed,
	}
}

// TexFlowReport summarizes a generated 2D-seamless flow-map texture.
type TexFlowReport struct {
	Output         string  `json:"output,omitempty"`
	Mode           string  `json:"mode"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Scale          int     `json:"scale"`
	Octaves        int     `json:"octaves"`
	Strength       float64 `json:"strength"`
	Turbulence     float64 `json:"turbulence"`
	Angle          float64 `json:"angle"`
	Spiral         float64 `json:"spiral"`
	CenterX        float64 `json:"centerX"`
	CenterY        float64 `json:"centerY"`
	FlipY          bool    `json:"flipY"`
	BlueSpeed      bool    `json:"blueSpeed"`
	Seed           int64   `json:"seed"`
	MeanSpeed      float64 `json:"meanSpeed"`
	MaxSpeed       float64 `json:"maxSpeed"`
	MeanDivergence float64 `json:"meanDivergence"`
	HorizSeamMAE   float64 `json:"horizSeamMAE"`
	VertSeamMAE    float64 `json:"vertSeamMAE"`
	SeamMAE        float64 `json:"seamMAE"`
}

type tflwVec2 struct {
	x float64
	y float64
}

// GenerateTexFlow synthesizes a 2D-seamless game flow-map texture encoding
// velocity vectors (vx, vy) in [-1, 1]^2 into R and G, and flow speed (or 128) into B.
func GenerateTexFlow(opts TexFlowOptions) (*image.NRGBA, TexFlowReport, error) {
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexFlowMode
	}
	mode, err := ParseTexFlowMode(string(mode))
	if err != nil {
		return nil, TexFlowReport{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexFlowWidth
	}
	if w < MinTexFlowDim || w > MaxTexFlowDim {
		return nil, TexFlowReport{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexFlowDim, MaxTexFlowDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexFlowHeight
	}
	if h < MinTexFlowDim || h > MaxTexFlowDim {
		return nil, TexFlowReport{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexFlowDim, MaxTexFlowDim, h)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexFlowScale
	}
	if scale < MinTexFlowScale || scale > MaxTexFlowScale {
		return nil, TexFlowReport{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexFlowScale, MaxTexFlowScale, scale)
	}

	octaves := opts.Octaves
	if octaves == 0 {
		octaves = DefaultTexFlowOctaves
	}
	if octaves < MinTexFlowOctaves || octaves > MaxTexFlowOctaves {
		return nil, TexFlowReport{}, fmt.Errorf("media: octaves must be between %d and %d, got %d", MinTexFlowOctaves, MaxTexFlowOctaves, octaves)
	}

	strength := opts.Strength
	if strength == 0 {
		strength = DefaultTexFlowStrength
	}
	if math.IsNaN(strength) || math.IsInf(strength, 0) || math.Abs(strength) > MaxTexFlowStrength {
		return nil, TexFlowReport{}, fmt.Errorf("media: strength must be non-zero and within [-%g, %g], got %v", MaxTexFlowStrength, MaxTexFlowStrength, strength)
	}

	turbulence := opts.Turbulence
	if math.IsNaN(turbulence) || math.IsInf(turbulence, 0) || turbulence < MinTexFlowTurbulence || turbulence > MaxTexFlowTurbulence {
		return nil, TexFlowReport{}, fmt.Errorf("media: turbulence must be between %g and %g, got %v", MinTexFlowTurbulence, MaxTexFlowTurbulence, turbulence)
	}

	angle := opts.Angle
	if math.IsNaN(angle) || math.IsInf(angle, 0) {
		return nil, TexFlowReport{}, fmt.Errorf("media: angle must be finite, got %v", angle)
	}

	spiral := opts.Spiral
	if math.IsNaN(spiral) || math.IsInf(spiral, 0) || spiral < MinTexFlowSpiral || spiral > MaxTexFlowSpiral {
		return nil, TexFlowReport{}, fmt.Errorf("media: spiral must be between %g and %g, got %v", MinTexFlowSpiral, MaxTexFlowSpiral, spiral)
	}

	centerX := opts.CenterX
	if math.IsNaN(centerX) || math.IsInf(centerX, 0) || centerX < 0 || centerX > 1 {
		return nil, TexFlowReport{}, fmt.Errorf("media: center-x must be between 0 and 1, got %v", centerX)
	}

	centerY := opts.CenterY
	if math.IsNaN(centerY) || math.IsInf(centerY, 0) || centerY < 0 || centerY > 1 {
		return nil, TexFlowReport{}, fmt.Errorf("media: center-y must be between 0 and 1, got %v", centerY)
	}

	resolved := TexFlowOptions{
		Mode:       mode,
		Width:      w,
		Height:     h,
		Scale:      scale,
		Octaves:    octaves,
		Strength:   strength,
		Turbulence: turbulence,
		Angle:      angle,
		Spiral:     spiral,
		CenterX:    centerX,
		CenterY:    centerY,
		FlipY:      opts.FlipY,
		BlueSpeed:  opts.BlueSpeed,
		Seed:       opts.Seed,
	}

	field := make([]tflwVec2, w*h)
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	speedSum := 0.0
	maxSpeed := 0.0

	for y := range h {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		rowIdx := y * w
		for x := range w {
			u := (float64(x) + 0.5) * invW
			vx, vy := tflwEval(resolved, u, v)

			speed := math.Hypot(vx, vy)
			if speed > 1.0 {
				inv := 1.0 / speed
				vx *= inv
				vy *= inv
				speed = 1.0
			}

			field[rowIdx+x] = tflwVec2{x: vx, y: vy}
			speedSum += speed
			if speed > maxSpeed {
				maxSpeed = speed
			}

			encY := vy
			if opts.FlipY {
				encY = -vy
			}

			r8 := tflwQuantizeU8(vx*0.5 + 0.5)
			g8 := tflwQuantizeU8(encY*0.5 + 0.5)
			b8 := uint8(128)
			if opts.BlueSpeed {
				b8 = tflwQuantizeU8(speed)
			}

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = 255
		}
	}

	meanDiv := tflwMeanDivergence(field, w, h)
	hSeam, vSeam := tflwSeamMAE(img)

	report := TexFlowReport{
		Mode:           string(mode),
		Width:          w,
		Height:         h,
		Scale:          scale,
		Octaves:        octaves,
		Strength:       strength,
		Turbulence:     turbulence,
		Angle:          angle,
		Spiral:         spiral,
		CenterX:        centerX,
		CenterY:        centerY,
		FlipY:          opts.FlipY,
		BlueSpeed:      opts.BlueSpeed,
		Seed:           opts.Seed,
		MeanSpeed:      speedSum / float64(w*h),
		MaxSpeed:       maxSpeed,
		MeanDivergence: meanDiv,
		HorizSeamMAE:   hSeam,
		VertSeamMAE:    vSeam,
		SeamMAE:        0.5 * (hSeam + vSeam),
	}
	return img, report, nil
}

// GenerateTexFlowFile generates a 2D-seamless flow-map texture and writes it atomically as PNG.
func GenerateTexFlowFile(outPath string, opts TexFlowOptions) (TexFlowReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexFlowReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexFlow(opts)
	if err != nil {
		return TexFlowReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexFlowReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexFlowReport{}, err
	}
	report.Output = outPath
	return report, nil
}

// tflwEval evaluates the 2D-periodic flow velocity vector (vx, vy) at normalized torus coordinates (u, v).
func tflwEval(opts TexFlowOptions, u, v float64) (float64, float64) {
	switch opts.Mode {
	case TexFlowRiver:
		rad := opts.Angle * (math.Pi / 180.0)
		bx := math.Cos(rad)
		by := math.Sin(rad)
		var cx, cy float64
		if opts.Turbulence > 0 {
			cx, cy = tflwCurl2D(u, v, opts.Scale, opts.Octaves, opts.Seed)
		}
		norm := 1.0 / (1.0 + 0.5*opts.Turbulence)
		vx := (bx + opts.Turbulence*cx) * norm * opts.Strength
		vy := (by + opts.Turbulence*cy) * norm * opts.Strength
		return vx, vy

	case TexFlowVortex:
		dx := tflwWrapDelta(u - opts.CenterX)
		dy := tflwWrapDelta(v - opts.CenterY)
		r := math.Hypot(dx, dy)
		var sx, sy float64
		if r > 1e-9 {
			rx := dx / r
			ry := dy / r
			tx := -ry
			ty := rx
			invS := 1.0 / math.Hypot(1.0, opts.Spiral)
			core := r / math.Hypot(r, 0.04)
			env := tflwTorusEnvelope(dx, dy)
			w := core * env * invS
			sx = (tx - opts.Spiral*rx) * w
			sy = (ty - opts.Spiral*ry) * w
		}
		if opts.Turbulence > 0 {
			cx, cy := tflwCurl2D(u, v, opts.Scale, opts.Octaves, opts.Seed)
			sx += 0.35 * opts.Turbulence * cx
			sy += 0.35 * opts.Turbulence * cy
		}
		return sx * opts.Strength, sy * opts.Strength

	case TexFlowRadial:
		dx := tflwWrapDelta(u - opts.CenterX)
		dy := tflwWrapDelta(v - opts.CenterY)
		r := math.Hypot(dx, dy)
		var sx, sy float64
		if r > 1e-9 {
			rx := dx / r
			ry := dy / r
			rad := opts.Angle * (math.Pi / 180.0)
			ca, sa := math.Cos(rad), math.Sin(rad)
			dirX := rx*ca - ry*sa
			dirY := rx*sa + ry*ca
			core := r / math.Hypot(r, 0.04)
			env := tflwTorusEnvelope(dx, dy)
			w := core * env
			sx = dirX * w
			sy = dirY * w
		}
		if opts.Turbulence > 0 {
			cx, cy := tflwCurl2D(u, v, opts.Scale, opts.Octaves, opts.Seed)
			sx += 0.35 * opts.Turbulence * cx
			sy += 0.35 * opts.Turbulence * cy
		}
		return sx * opts.Strength, sy * opts.Strength

	case TexFlowWaves:
		twoPi := 2 * math.Pi
		freq := twoPi * float64(opts.Scale)
		ph1 := tflwHash2F(11, 0, opts.Seed) * twoPi
		ph2 := tflwHash2F(23, 0, opts.Seed) * twoPi
		ph3 := tflwHash2F(37, 0, opts.Seed) * twoPi
		ph4 := tflwHash2F(53, 0, opts.Seed) * twoPi
		a1 := freq*u + ph1
		a2 := freq*v + ph2
		a3 := freq*(u+v) + ph3
		a4 := freq*(u-v) + ph4
		vx := 0.55*math.Sin(a2) + 0.30*math.Cos(a3) + 0.20*math.Sin(a4)
		vy := 0.55*math.Cos(a1) - 0.30*math.Cos(a3) + 0.20*math.Sin(a4)
		return vx * opts.Strength, vy * opts.Strength
	case TexFlowWaterfall:
		// Elongated periodic vertical streaks combined with downward flow and splash curl.
		streakFreqX := opts.Scale * 2
		streakFreqY := max(opts.Scale/2, 1)
		streakVal, _, _ := tflwPerlin2DGrad(u, v, streakFreqX, streakFreqY, opts.Seed+7919)
		streak := 0.72 + 0.28*math.Tanh(streakVal*2.0)
		var cx, cy float64
		if opts.Turbulence > 0 {
			cx, cy = tflwCurl2D(u, v, opts.Scale, opts.Octaves, opts.Seed)
		}
		norm := 1.0 / (1.0 + 0.5*opts.Turbulence)
		vx := (0.85 * opts.Turbulence * cx) * norm * opts.Strength
		vy := (streak + 0.5*opts.Turbulence*cy) * norm * opts.Strength
		return vx, vy

	default: // TexFlowCurl
		cx, cy := tflwCurl2D(u, v, opts.Scale, opts.Octaves, opts.Seed)
		return cx * opts.Strength, cy * opts.Strength
	}
}

// tflwCurl2D computes a strictly 2D-periodic, analytically divergence-free curl velocity
// field (dPsi/dv, -dPsi/du) from a multi-octave periodic gradient Perlin stream function Psi.
func tflwCurl2D(u, v float64, baseScale, octaves int, seed int64) (float64, float64) {
	dPsiDu := 0.0
	dPsiDv := 0.0
	amp := 1.0
	norm := 0.0
	freq := baseScale

	for o := range octaves {
		_, gx, gy := tflwPerlin2DGrad(u, v, freq, freq, seed+int64(o)*1009)
		// Weight stream function Psi_o by amp / freq so velocity curl has 1/f octave falloff.
		w := amp / float64(freq)
		dPsiDu += w * gx
		dPsiDv += w * gy
		norm += amp
		amp *= 0.5
		freq *= 2
	}
	if norm == 0 {
		return 0, 0
	}
	// Calibrate RMS magnitude so strength=1 fills [-1, 1] smoothly without excessive clipping.
	const gain = 0.65
	scale := gain / norm
	return dPsiDv * scale, -dPsiDu * scale
}

// tflwPerlin2DGrad evaluates strictly 2D-periodic gradient Perlin noise with integer periods (px, py)
// and returns (value, dValue/du, dValue/dv) using C2-continuous quintic interpolation.
func tflwPerlin2DGrad(u, v float64, px, py int, seed int64) (val, du, dv float64) {
	fx := u * float64(px)
	fy := v * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	tx := fx - float64(ix)
	ty := fy - float64(iy)

	sx := tx * tx * tx * (tx*(tx*6.0-15.0) + 10.0)
	sy := ty * ty * ty * (ty*(ty*6.0-15.0) + 10.0)
	dsx := 30.0 * tx * tx * (tx - 1.0) * (tx - 1.0)
	dsy := 30.0 * ty * ty * (ty - 1.0) * (ty - 1.0)

	x0 := tflwMod(ix, px)
	x1 := tflwMod(ix+1, px)
	y0 := tflwMod(iy, py)
	y1 := tflwMod(iy+1, py)

	g00x, g00y := tflwGrad2(x0, y0, seed)
	g10x, g10y := tflwGrad2(x1, y0, seed)
	g01x, g01y := tflwGrad2(x0, y1, seed)
	g11x, g11y := tflwGrad2(x1, y1, seed)

	n00 := g00x*tx + g00y*ty
	n10 := g10x*(tx-1.0) + g10y*ty
	n01 := g01x*tx + g01y*(ty-1.0)
	n11 := g11x*(tx-1.0) + g11y*(ty-1.0)

	top := n00 + (n10-n00)*sx
	bot := n01 + (n11-n01)*sx
	val = top + (bot-top)*sy

	dTopDx := g00x + (g10x-g00x)*sx + (n10-n00)*dsx
	dBotDx := g01x + (g11x-g01x)*sx + (n11-n01)*dsx
	dValDtx := dTopDx + (dBotDx-dTopDx)*sy

	dTopDy := g00y + (g10y-g00y)*sx
	dBotDy := g01y + (g11y-g01y)*sx
	dValDty := dTopDy + (dBotDy-dTopDy)*sy + (bot-top)*dsy

	du = dValDtx * float64(px)
	dv = dValDty * float64(py)
	return val, du, dv
}

func tflwGrad2(cx, cy int, seed int64) (float64, float64) {
	angle := tflwHash2F(cx, cy, seed) * 2.0 * math.Pi
	return math.Cos(angle), math.Sin(angle)
}

// tflwWrapDelta wraps a coordinate difference into [-0.5, 0.5) on the unit torus.
func tflwWrapDelta(d float64) float64 {
	d = d - math.Floor(d+0.5)
	return d
}

// tflwTorusEnvelope is a C-infinity periodic window equal to 1 at (0, 0) and 0 at |dx|=0.5 or |dy|=0.5.
func tflwTorusEnvelope(dx, dy float64) float64 {
	wx := 0.5 * (1.0 + math.Cos(2.0*math.Pi*dx))
	wy := 0.5 * (1.0 + math.Cos(2.0*math.Pi*dy))
	return wx * wy
}

// tflwMeanDivergence computes the mean absolute discrete divergence |dvx/du + dvy/dv|
// across the periodic pixel grid using central differences.
func tflwMeanDivergence(field []tflwVec2, w, h int) float64 {
	if w < 2 || h < 2 {
		return 0
	}
	halfW := 0.5 * float64(w)
	halfH := 0.5 * float64(h)
	sum := 0.0
	for y := range h {
		yPrev := (y - 1 + h) % h
		yNext := (y + 1) % h
		rowOff := y * w
		prevOff := yPrev * w
		nextOff := yNext * w
		for x := range w {
			xPrev := (x - 1 + w) % w
			xNext := (x + 1) % w
			dvxDu := (field[rowOff+xNext].x - field[rowOff+xPrev].x) * halfW
			dvyDv := (field[nextOff+x].y - field[prevOff+x].y) * halfH
			sum += math.Abs(dvxDu + dvyDv)
		}
	}
	return sum / float64(w*h)
}

// tflwSeamMAE measures normalized RGB mean absolute error across the horizontal (x=0 vs x=W-1)
// and vertical (y=0 vs y=H-1) tile wrap borders.
func tflwSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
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

// tflwHash2F returns a deterministic pseudo-random float64 in [0, 1) from (x, y, seed).
func tflwHash2F(x, y int, seed int64) float64 {
	h := uint64(0x6a09e667f3bcc908) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tflwMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tflwClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tflwQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tflwClamp01(v) * 255.0))
}

// CurlNoise3D is the 3D counterpart of the texflow curl mode, for volumes: the curl of a vector potential whose three components are independent multi-octave gradient Perlin noises, so the velocity is divergence-free analytically. (x, y, z) are in noise cells, octaves halve the cell and the amplitude, and the result is scaled as tflwCurl2D's is, so most speeds stay within 1.
func CurlNoise3D(x, y, z float64, octaves int, seed int64) (vx, vy, vz float64) {
	return curlNoise3D(x, y, z, [3]int{}, octaves, seed)
}

// curlNoise3D is CurlNoise3D on a lattice that repeats after period cells of the first octave on each axis, or never on an axis whose period is zero; octave o repeats after period<<o of its own cells, which is the same distance, so the sum tiles with the first octave.
func curlNoise3D(x, y, z float64, period [3]int, octaves int, seed int64) (vx, vy, vz float64) {
	var grad [3][3]float64 // grad[c] is the gradient of potential component c
	amp, freq, norm := 1.0, 1.0, 0.0
	for o := range octaves {
		p := [3]int{period[0] << o, period[1] << o, period[2] << o}
		for c := range 3 {
			_, g := tflwPerlin3D(x*freq, y*freq, z*freq, p, seed+int64(o)*1009+int64(c)*7919)
			// d/dx of noise(freq·x) is freq·g; weighting each octave's potential by amp/freq leaves its velocity amp.
			for a := range 3 {
				grad[c][a] += amp * g[a]
			}
		}
		norm += amp
		amp *= 0.5
		freq *= 2
	}
	if norm == 0 {
		return 0, 0, 0
	}
	const gain = 0.65
	s := gain / norm
	return (grad[2][1] - grad[1][2]) * s, (grad[0][2] - grad[2][0]) * s, (grad[1][0] - grad[0][1]) * s
}

// tflwPerlin3D is 3D gradient Perlin noise with quintic fades over Perlin's twelve cube-edge gradients and its analytic gradient. The lattice wraps after period cells on each axis whose period is positive, so the noise tiles there, and is unbounded on the others.
func tflwPerlin3D(x, y, z float64, period [3]int, seed int64) (val float64, grad [3]float64) {
	cell := [3]float64{math.Floor(x), math.Floor(y), math.Floor(z)}
	t := [3]float64{x - cell[0], y - cell[1], z - cell[2]}
	var w, dw [3][2]float64
	var corner [3][2]int
	for a := range 3 {
		s := t[a] * t[a] * t[a] * (t[a]*(t[a]*6-15) + 10)
		ds := 30 * t[a] * t[a] * (t[a] - 1) * (t[a] - 1)
		w[a] = [2]float64{1 - s, s}
		dw[a] = [2]float64{-ds, ds}
		corner[a] = [2]int{int(cell[a]), int(cell[a]) + 1}
		if period[a] > 0 {
			corner[a] = [2]int{tflwMod(corner[a][0], period[a]), tflwMod(corner[a][1], period[a])}
		}
	}
	for c := range 8 {
		i, j, k := c&1, c>>1&1, c>>2&1
		g := tflwGrad3(corner[0][i], corner[1][j], corner[2][k], seed)
		d := [3]float64{t[0] - float64(i), t[1] - float64(j), t[2] - float64(k)}
		n := g[0]*d[0] + g[1]*d[1] + g[2]*d[2]
		wx, wy, wz := w[0][i], w[1][j], w[2][k]
		val += wx * wy * wz * n
		grad[0] += dw[0][i]*wy*wz*n + wx*wy*wz*g[0]
		grad[1] += wx*dw[1][j]*wz*n + wx*wy*wz*g[1]
		grad[2] += wx*wy*dw[2][k]*n + wx*wy*wz*g[2]
	}
	return val, grad
}

// tflwEdgeGrads are the twelve cube-edge midpoints of Perlin's improved noise.
var tflwEdgeGrads = [12][3]float64{{1, 1, 0}, {-1, 1, 0}, {1, -1, 0}, {-1, -1, 0}, {1, 0, 1}, {-1, 0, 1}, {1, 0, -1}, {-1, 0, -1}, {0, 1, 1}, {0, -1, 1}, {0, 1, -1}, {0, -1, -1}}

func tflwGrad3(x, y, z int, seed int64) [3]float64 {
	h := tflwHash2F(x, y^z*0x632be5ab, seed^int64(z)*0x5851f42d)
	return tflwEdgeGrads[int(h*12)%12]
}
