package mediatexheight2normal

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

const (
	tgrmDefaultWidth        = 256
	tgrmDefaultHeight       = 256
	tgrmMinDim              = 1
	tgrmMaxDim              = 4096
	tgrmDefaultStyle        = "streaks"
	tgrmDefaultAmount       = 0.5
	tgrmDefaultScale        = 6.0
	tgrmDefaultStreakLength = 0.7
	tgrmDefaultColor        = "#3a3228"
	tgrmDefaultSeed         = int64(1)
)

// TexGrimeOptions configures procedural dirt, drip streak, ground splash,
// splatter, and soot synthesis or compositing.
type TexGrimeOptions struct {
	Width        int
	Height       int
	Style        string
	Amount       float64
	Scale        float64
	StreakLength float64
	Color        string
	MaskOnly     bool
	Seed         int64
}

// DefaultTexGrimeOptions returns TexGrimeOptions populated with defaults.
func DefaultTexGrimeOptions() TexGrimeOptions {
	return TexGrimeOptions{
		Width:        tgrmDefaultWidth,
		Height:       tgrmDefaultHeight,
		Style:        tgrmDefaultStyle,
		Amount:       tgrmDefaultAmount,
		Scale:        tgrmDefaultScale,
		StreakLength: tgrmDefaultStreakLength,
		Color:        tgrmDefaultColor,
		MaskOnly:     false,
		Seed:         tgrmDefaultSeed,
	}
}

// TexGrimeReport summarizes a completed procedural grime synthesis or composite pass.
type TexGrimeReport struct {
	Input         string  `json:"input,omitempty"`
	Output        string  `json:"output,omitempty"`
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	Style         string  `json:"style"`
	Amount        float64 `json:"amount"`
	Seed          int64   `json:"seed"`
	Composited    bool    `json:"composited"`
	GrimeFraction float64 `json:"grimeFraction"`
	MeanMask      float64 `json:"meanMask"`
}

type tgrmResolved struct {
	width        int
	height       int
	style        string
	amount       float64
	scale        float64
	streakLength float64
	colorRGB     [3]float64
	maskOnly     bool
	seed         int64
	seedU        uint64
}

// TexGrime synthesizes a procedural grime mask (when baseImg is nil or
// opts.MaskOnly is true) or composites tinted grime onto baseImg.
func TexGrime(baseImg image.Image, opts TexGrimeOptions) (*image.NRGBA, TexGrimeReport, error) {
	var base *image.NRGBA
	if baseImg != nil {
		base = mediatexpack.InternalToNRGBA(baseImg)
		if base.Bounds().Dx() <= 0 || base.Bounds().Dy() <= 0 {
			return nil, TexGrimeReport{}, fmt.Errorf("media: input image is empty")
		}
	}

	cfg, err := tgrmResolveOptions(base, opts)
	if err != nil {
		return nil, TexGrimeReport{}, err
	}

	w, h := cfg.width, cfg.height
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	composited := base != nil && !cfg.maskOnly

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	var maskSum float64
	var grimeCount int

	for y := range h {
		v := (float64(y) + 0.5) * invH
		dRow := y * out.Stride
		var sRow int
		if base != nil {
			sRow = y * base.Stride
		}

		for x := range w {
			u := (float64(x) + 0.5) * invW
			m := tgrmEvalMask(u, v, cfg)

			maskSum += m
			if m >= 0.5 {
				grimeCount++
			}

			dOff := dRow + x*4
			if !composited {
				g := tgrmToU8(m)
				out.Pix[dOff+0] = g
				out.Pix[dOff+1] = g
				out.Pix[dOff+2] = g
				out.Pix[dOff+3] = 255
				continue
			}

			sOff := sRow + x*4
			a := base.Pix[sOff+3]
			if a == 0 {
				out.Pix[dOff+0] = base.Pix[sOff+0]
				out.Pix[dOff+1] = base.Pix[sOff+1]
				out.Pix[dOff+2] = base.Pix[sOff+2]
				out.Pix[dOff+3] = 0
				continue
			}

			br := float64(base.Pix[sOff+0]) / 255.0
			bg := float64(base.Pix[sOff+1]) / 255.0
			bb := float64(base.Pix[sOff+2]) / 255.0

			tr := 0.5*br*cfg.colorRGB[0] + 0.5*cfg.colorRGB[0]
			tg := 0.5*bg*cfg.colorRGB[1] + 0.5*cfg.colorRGB[1]
			tb := 0.5*bb*cfg.colorRGB[2] + 0.5*cfg.colorRGB[2]

			nr := br*(1.0-m) + tr*m
			ng := bg*(1.0-m) + tg*m
			nb := bb*(1.0-m) + tb*m

			out.Pix[dOff+0] = tgrmToU8(nr)
			out.Pix[dOff+1] = tgrmToU8(ng)
			out.Pix[dOff+2] = tgrmToU8(nb)
			out.Pix[dOff+3] = a
		}
	}

	total := float64(w * h)
	report := TexGrimeReport{
		Width:         w,
		Height:        h,
		Style:         cfg.style,
		Amount:        cfg.amount,
		Seed:          cfg.seed,
		Composited:    composited,
		GrimeFraction: tgrmRound6(float64(grimeCount) / total),
		MeanMask:      tgrmRound6(maskSum / total),
	}
	return out, report, nil
}

// TexGrimeFile optionally reads a base image from inPath, runs TexGrime,
// and atomically writes the resulting PNG to outPath.
func TexGrimeFile(inPath, outPath string, opts TexGrimeOptions) (TexGrimeReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexGrimeReport{}, fmt.Errorf("media: output path is empty")
	}

	var baseImg image.Image
	if strings.TrimSpace(inPath) != "" {
		f, err := os.Open(inPath)
		if err != nil {
			return TexGrimeReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
		}
		defer f.Close()

		src, _, err := image.Decode(f)
		if err != nil {
			return TexGrimeReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
		}
		baseImg = src
	}

	out, report, err := TexGrime(baseImg, opts)
	if err != nil {
		return TexGrimeReport{}, err
	}

	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexGrimeReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, out); err != nil {
		return TexGrimeReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tgrmResolveOptions(base *image.NRGBA, opts TexGrimeOptions) (tgrmResolved, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = tgrmDefaultStyle
	}
	switch style {
	case "streaks", "ground", "splatter", "soot":
	default:
		return tgrmResolved{}, fmt.Errorf("media: unknown gen tex grime style %q (want streaks, ground, splatter or soot)", opts.Style)
	}

	var w, h int
	if base != nil {
		w, h = base.Bounds().Dx(), base.Bounds().Dy()
	} else {
		w, h = opts.Width, opts.Height
		if w < tgrmMinDim || w > tgrmMaxDim {
			return tgrmResolved{}, fmt.Errorf("media: width must be between %d and %d, got %d", tgrmMinDim, tgrmMaxDim, w)
		}
		if h < tgrmMinDim || h > tgrmMaxDim {
			return tgrmResolved{}, fmt.Errorf("media: height must be between %d and %d, got %d", tgrmMinDim, tgrmMaxDim, h)
		}
	}

	if math.IsNaN(opts.Amount) || math.IsInf(opts.Amount, 0) || opts.Amount < 0.0 || opts.Amount > 1.0 {
		return tgrmResolved{}, fmt.Errorf("media: amount must be between 0 and 1, got %v", opts.Amount)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0.0 {
		return tgrmResolved{}, fmt.Errorf("media: scale must be greater than 0, got %v", opts.Scale)
	}
	if math.IsNaN(opts.StreakLength) || math.IsInf(opts.StreakLength, 0) || opts.StreakLength < 0.0 || opts.StreakLength > 1.0 {
		return tgrmResolved{}, fmt.Errorf("media: streak-length must be between 0 and 1, got %v", opts.StreakLength)
	}

	colorStr := strings.TrimSpace(opts.Color)
	if colorStr == "" {
		colorStr = tgrmDefaultColor
	}
	rgb, err := tgrmParseHexColor(colorStr)
	if err != nil {
		return tgrmResolved{}, fmt.Errorf("media: %w", err)
	}

	return tgrmResolved{
		width:        w,
		height:       h,
		style:        style,
		amount:       opts.Amount,
		scale:        opts.Scale,
		streakLength: opts.StreakLength,
		colorRGB:     rgb,
		maskOnly:     opts.MaskOnly,
		seed:         opts.Seed,
		seedU:        uint64(opts.Seed) ^ 0x9e3779b97f4a7c15,
	}, nil
}

func tgrmParseHexColor(s string) ([3]float64, error) {
	if len(s) != 7 || s[0] != '#' {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
	}
	r, err := strconv.ParseUint(s[1:3], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
	}
	g, err := strconv.ParseUint(s[3:5], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
	}
	b, err := strconv.ParseUint(s[5:7], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
	}
	return [3]float64{float64(r) / 255.0, float64(g) / 255.0, float64(b) / 255.0}, nil
}

func tgrmEvalMask(u, v float64, cfg tgrmResolved) float64 {
	if cfg.amount <= 0.0 {
		return 0.0
	}

	var raw float64
	switch cfg.style {
	case "streaks":
		raw = tgrmStyleStreaks(u, v, cfg)
	case "ground":
		raw = tgrmStyleGround(u, v, cfg)
	case "splatter":
		raw = tgrmStyleSplatter(u, v, cfg)
	case "soot":
		raw = tgrmStyleSoot(u, v, cfg)
	}

	lo := 0.78 * (1.0 - cfg.amount)
	hi := 1.0 - 0.14*cfg.amount
	shaped := tgrmSmoothstep(lo, hi, raw)
	gain := math.Pow(cfg.amount, 0.35)
	return tgrmClamp01(shaped * gain)
}

func tgrmStyleStreaks(u, v float64, cfg tgrmResolved) float64 {
	fx := math.Max(2.0, cfg.scale*2.5)
	aniso := 1.0 + cfg.streakLength*7.0
	fy := math.Max(1.0, fx/aniso)

	warpFreq := math.Max(1.0, cfg.scale*0.6)
	wx := (tgrmPeriodicFBM(u, v, warpFreq, warpFreq, 3, 2.0, 0.5, cfg.seedU+101) - 0.5) * 0.055
	wy := (tgrmPeriodicFBM(u, v, cfg.scale, math.Max(1.0, cfg.scale*0.5), 3, 2.0, 0.5, cfg.seedU+202) - 0.5) * 0.12

	n1 := tgrmPeriodicFBM(u+wx, v+wy, fx, fy, 4, 2.0, 0.52, cfg.seedU+303)
	n2 := tgrmPeriodicFBM(u+wx*0.5, v, fx*2.0, math.Max(1.0, fy*1.5), 3, 2.0, 0.5, cfg.seedU+404)
	mod := 0.72 + 0.28*tgrmPeriodicFBM(u, v, math.Max(1.0, cfg.scale*0.75), math.Max(1.0, cfg.scale*0.35), 2, 2.0, 0.5, cfg.seedU+505)

	return tgrmClamp01((0.68*n1 + 0.32*n2) * mod * 1.18)
}

func tgrmStyleGround(u, v float64, cfg tgrmResolved) float64 {
	grad := math.Pow(v, 1.35)
	warp := (tgrmPeriodicFBM(u, v, cfg.scale, cfg.scale, 4, 2.0, 0.55, cfg.seedU+601) - 0.5) * 0.45
	detail := tgrmPeriodicFBM(u, v, cfg.scale*2.5, cfg.scale*2.5, 4, 2.0, 0.5, cfg.seedU+702)
	splash := tgrmPeriodicFBM(u, v, cfg.scale*3.0, math.Max(1.0, cfg.scale*0.8), 3, 2.0, 0.5, cfg.seedU+803)

	base := tgrmClamp01(grad + warp*(0.25+0.75*v))
	return tgrmClamp01(base*(0.55+0.65*detail) + 0.22*v*v*splash)
}

func tgrmStyleSplatter(u, v float64, cfg tgrmResolved) float64 {
	warpFreq := math.Max(1.0, cfg.scale*1.2)
	wx := (tgrmPeriodicFBM(u, v, warpFreq, warpFreq, 3, 2.0, 0.5, cfg.seedU+901) - 0.5) * 0.08
	wy := (tgrmPeriodicFBM(u, v, warpFreq, warpFreq, 3, 2.0, 0.5, cfg.seedU+902) - 0.5) * 0.08

	c1 := tgrmMaxInt(2, int(math.Round(cfg.scale)))
	f1a, h1 := tgrmPeriodicVoronoi(u+wx, v+wy, c1, c1, cfg.seedU+1001)
	r1 := 0.22 + 0.26*h1
	blotch1 := tgrmSmoothstep(r1, r1*0.35, f1a) * tgrmSmoothstep(0.28, 0.55, h1)

	c2 := tgrmMaxInt(4, int(math.Round(cfg.scale*2.5)))
	f1b, h2 := tgrmPeriodicVoronoi(u+wx*0.4, v+wy*0.4, c2, c2, cfg.seedU+1102)
	r2 := 0.16 + 0.20*h2
	blotch2 := tgrmSmoothstep(r2, r2*0.30, f1b) * tgrmSmoothstep(0.38, 0.65, h2)

	c3 := tgrmMaxInt(8, int(math.Round(cfg.scale*5.0)))
	f1c, h3 := tgrmPeriodicVoronoi(u, v, c3, c3, cfg.seedU+1203)
	specks := tgrmSmoothstep(0.24, 0.08, f1c) * tgrmSmoothstep(0.55, 0.80, h3)

	haze := tgrmPeriodicFBM(u, v, cfg.scale*1.5, cfg.scale*1.5, 3, 2.0, 0.5, cfg.seedU+1304) * 0.52

	best := math.Max(blotch1, blotch2*0.92)
	best = math.Max(best, specks*0.85)
	best = math.Max(best, haze)
	return tgrmClamp01(best)
}

func tgrmStyleSoot(u, v float64, cfg tgrmResolved) float64 {
	top := 1.0 - v
	topGrad := math.Pow(top, 1.35)

	wx := (tgrmPeriodicFBM(u, v, cfg.scale, cfg.scale, 4, 2.0, 0.55, cfg.seedU+1401) - 0.5) * 0.16
	wy := (tgrmPeriodicFBM(u, v, cfg.scale, math.Max(1.0, cfg.scale*0.7), 4, 2.0, 0.55, cfg.seedU+1502) - 0.5) * 0.16

	smoke1 := tgrmPeriodicFBM(u+wx, v+wy, cfg.scale*1.2, math.Max(1.0, cfg.scale*0.9), 5, 2.0, 0.55, cfg.seedU+1603)
	smoke2 := tgrmPeriodicFBM(u-wx*0.5, v+wy*0.5, cfg.scale*2.4, math.Max(1.0, cfg.scale*1.8), 4, 2.0, 0.5, cfg.seedU+1704)

	plume := tgrmClamp01(topGrad + (smoke1-0.5)*0.45*(0.25+0.75*top))
	return tgrmClamp01(plume*(0.55+0.65*smoke2) + 0.20*top*top*smoke1)
}

func tgrmPeriodicFBM(u, v, freqX, freqY float64, octaves int, lacunarity, gain float64, seed uint64) float64 {
	var sum, ampSum float64
	amp := 1.0
	fx := freqX
	fy := freqY
	for i := range octaves {
		px := tgrmMaxInt(1, int(math.Round(fx)))
		py := tgrmMaxInt(1, int(math.Round(fy)))
		n := tgrmPeriodicValueNoise(u*float64(px), v*float64(py), px, py, seed+uint64(i)*0x9e3779b9)
		sum += n * amp
		ampSum += amp
		fx *= lacunarity
		fy *= lacunarity
		amp *= gain
	}
	if ampSum == 0 {
		return 0
	}
	return sum / ampSum
}

func tgrmPeriodicValueNoise(x, y float64, px, py int, seed uint64) float64 {
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	tx := x - float64(x0)
	ty := y - float64(y0)

	ux := tgrmFade(tx)
	uy := tgrmFade(ty)

	ix0 := tgrmWrapInt(x0, px)
	ix1 := tgrmWrapInt(x0+1, px)
	iy0 := tgrmWrapInt(y0, py)
	iy1 := tgrmWrapInt(y0+1, py)

	c00 := tgrmHashFloat(ix0, iy0, seed)
	c10 := tgrmHashFloat(ix1, iy0, seed)
	c01 := tgrmHashFloat(ix0, iy1, seed)
	c11 := tgrmHashFloat(ix1, iy1, seed)

	nx0 := c00 + (c10-c00)*ux
	nx1 := c01 + (c11-c01)*ux
	return nx0 + (nx1-nx0)*uy
}

func tgrmPeriodicVoronoi(u, v float64, cellsX, cellsY int, seed uint64) (float64, float64) {
	gx := u * float64(cellsX)
	gy := v * float64(cellsY)
	cx := int(math.Floor(gx))
	cy := int(math.Floor(gy))

	minDistSq := math.MaxFloat64
	bestHash := 0.0

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			nx := cx + dx
			ny := cy + dy
			wx := tgrmWrapInt(nx, cellsX)
			wy := tgrmWrapInt(ny, cellsY)

			ox := tgrmHashFloat(wx, wy, seed)
			oy := tgrmHashFloat(wx, wy, seed^0x517cc1b727220a95)

			px := float64(nx) + ox
			py := float64(ny) + oy
			ddx := gx - px
			ddy := gy - py
			d2 := ddx*ddx + ddy*ddy
			if d2 < minDistSq {
				minDistSq = d2
				bestHash = tgrmHashFloat(wx, wy, seed^0x2545f4914f6cdd1d)
			}
		}
	}
	return math.Sqrt(minDistSq), bestHash
}

func tgrmHash(ix, iy int, seed uint64) uint64 {
	h := uint64(uint32(ix))*0x9e3779b185ebca87 ^ uint64(uint32(iy))*0xc2b2ae3d27d4eb4f ^ seed
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}

func tgrmHashFloat(ix, iy int, seed uint64) float64 {
	return float64(tgrmHash(ix, iy, seed)>>11) * (1.0 / (1 << 53))
}

func tgrmFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tgrmSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tgrmClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tgrmWrapInt(v, period int) int {
	r := v % period
	if r < 0 {
		r += period
	}
	return r
}

func tgrmMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tgrmClamp01(v float64) float64 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

func tgrmToU8(v float64) uint8 {
	return uint8(math.Round(tgrmClamp01(v) * 255.0))
}

func tgrmRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
