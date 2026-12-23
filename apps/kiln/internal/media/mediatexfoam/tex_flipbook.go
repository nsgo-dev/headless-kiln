package mediatexfoam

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

// TexFlipbook effect preset names.
const (
	TexFlipbookEffectExplosion = "explosion"
	TexFlipbookEffectSmoke     = "smoke"
	TexFlipbookEffectSpark     = "spark"
	TexFlipbookEffectShockwave = "shockwave"
	TexFlipbookEffectPortal    = "portal"
	TexFlipbookEffectFlame     = "flame"
)

// TexFlipbook defaults and validation bounds.
const (
	DefaultTexFlipbookEffect   = TexFlipbookEffectExplosion
	DefaultTexFlipbookCols     = 4
	DefaultTexFlipbookRows     = 4
	MinTexFlipbookGrid         = 1
	MaxTexFlipbookGrid         = 16
	DefaultTexFlipbookCellSize = 64
	MinTexFlipbookCellSize     = 16
	MaxTexFlipbookCellSize     = 512
	DefaultTexFlipbookSeed     = int64(1)
)

const tfbkTwoPi = 2.0 * math.Pi

// TexFlipbookOptions configures procedural VFX particle flipbook sprite-sheet synthesis.
type TexFlipbookOptions struct {
	Effect   string
	Cols     int
	Rows     int
	CellSize int
	Color    string
	Seed     int64
}

// DefaultTexFlipbookOptions returns TexFlipbookOptions populated with defaults.
func DefaultTexFlipbookOptions() TexFlipbookOptions {
	return TexFlipbookOptions{
		Effect:   DefaultTexFlipbookEffect,
		Cols:     DefaultTexFlipbookCols,
		Rows:     DefaultTexFlipbookRows,
		CellSize: DefaultTexFlipbookCellSize,
		Seed:     DefaultTexFlipbookSeed,
	}
}

// TexFlipbookReport summarizes a synthesized VFX particle flipbook sprite sheet
// and provides grid metadata for Unity, Unreal, and Godot particle systems.
type TexFlipbookReport struct {
	Output         string `json:"output,omitempty"`
	Effect         string `json:"effect"`
	Cols           int    `json:"cols"`
	Rows           int    `json:"rows"`
	FrameCount     int    `json:"frameCount"`
	CellSize       int    `json:"cellSize"`
	Width          int    `json:"width"`
	Height         int    `json:"height"`
	Looping        bool   `json:"looping"`
	Seed           int64  `json:"seed"`
	NonEmptyFrames int    `json:"nonEmptyFrames"`
}

type tfbkParams struct {
	effect   string
	cols     int
	rows     int
	cellSize int
	looping  bool
	hasColor bool
	tint     [3]float64
	seed     int64
}

type tfbkPalette struct {
	core [3]float64
	mid  [3]float64
	deep [3]float64
}

type tfbkSpark struct {
	angle     float64
	speed     float64
	length    float64
	thickness float64
	gravity   float64
	bright    float64
}

// TexFlipbook synthesizes a Cols x Rows animated VFX particle flipbook sprite sheet.
func TexFlipbook(opts TexFlipbookOptions) (*image.NRGBA, TexFlipbookReport, error) {
	p, err := tfbkResolve(opts)
	if err != nil {
		return nil, TexFlipbookReport{}, err
	}

	frameCount := p.cols * p.rows
	outW := p.cols * p.cellSize
	outH := p.rows * p.cellSize
	img := image.NewNRGBA(image.Rect(0, 0, outW, outH))

	pal := tfbkEffectPalette(p.effect, p.hasColor, p.tint)

	var sparks []tfbkSpark
	if p.effect == TexFlipbookEffectSpark {
		sparks = tfbkBuildSparks(p.seed)
	}

	invCell := 1.0 / float64(p.cellSize)
	nonEmptyFrames := 0

	for frameIdx := range frameCount {
		col := frameIdx % p.cols
		row := frameIdx / p.cols
		ox := col * p.cellSize
		oy := row * p.cellSize

		var t float64
		if p.looping {
			t = float64(frameIdx) / float64(frameCount)
		} else {
			t = (float64(frameIdx) + 0.5) / float64(frameCount)
		}

		frameNonEmpty := false

		for ly := range p.cellSize {
			ny := (float64(ly)+0.5)*invCell*2.0 - 1.0
			rowOff := (oy + ly) * img.Stride
			for lx := range p.cellSize {
				nx := (float64(lx)+0.5)*invCell*2.0 - 1.0
				r := math.Hypot(nx, ny)

				// Strict radial edge attenuation ensures alpha == 0 along all cell borders
				// for every valid cell size [16, 512] (border r >= 1 - 1/16 = 0.9375 > 0.92).
				if r >= 0.92 {
					continue
				}
				edgeMask := tfbkSmoothstep(0.92, 0.72, r)

				var rgb [3]float64
				var alpha float64

				switch p.effect {
				case TexFlipbookEffectExplosion:
					rgb, alpha = tfbkEvalExplosion(nx, ny, r, t, pal, p.seed)
				case TexFlipbookEffectSmoke:
					rgb, alpha = tfbkEvalSmoke(nx, ny, r, t, pal, p.seed)
				case TexFlipbookEffectSpark:
					rgb, alpha = tfbkEvalSpark(nx, ny, r, t, sparks, pal)
				case TexFlipbookEffectShockwave:
					rgb, alpha = tfbkEvalShockwave(nx, ny, r, t, pal, p.seed)
				case TexFlipbookEffectPortal:
					rgb, alpha = tfbkEvalPortal(nx, ny, r, t, pal, p.seed)
				case TexFlipbookEffectFlame:
					rgb, alpha = tfbkEvalFlame(nx, ny, r, t, pal, p.seed)
				}

				a8 := tfbkQuantizeU8(alpha * edgeMask)
				if a8 == 0 {
					continue
				}
				frameNonEmpty = true

				o := rowOff + (ox+lx)*4
				img.Pix[o+0] = tfbkQuantizeU8(rgb[0])
				img.Pix[o+1] = tfbkQuantizeU8(rgb[1])
				img.Pix[o+2] = tfbkQuantizeU8(rgb[2])
				img.Pix[o+3] = a8
			}
		}

		if frameNonEmpty {
			nonEmptyFrames++
		}
	}

	report := TexFlipbookReport{
		Effect:         p.effect,
		Cols:           p.cols,
		Rows:           p.rows,
		FrameCount:     frameCount,
		CellSize:       p.cellSize,
		Width:          outW,
		Height:         outH,
		Looping:        p.looping,
		Seed:           p.seed,
		NonEmptyFrames: nonEmptyFrames,
	}
	return img, report, nil
}

// TexFlipbookFile synthesizes a VFX flipbook sprite sheet and writes it as a PNG file.
func TexFlipbookFile(outPath string, opts TexFlipbookOptions) (TexFlipbookReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexFlipbookReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := TexFlipbook(opts)
	if err != nil {
		return TexFlipbookReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexFlipbookReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexFlipbookReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tfbkResolve(opts TexFlipbookOptions) (tfbkParams, error) {
	eff := strings.ToLower(strings.TrimSpace(opts.Effect))
	if eff == "" {
		eff = DefaultTexFlipbookEffect
	}
	looping := false
	switch eff {
	case TexFlipbookEffectExplosion, TexFlipbookEffectSmoke, TexFlipbookEffectSpark, TexFlipbookEffectShockwave:
	case TexFlipbookEffectPortal, TexFlipbookEffectFlame:
		looping = true
	default:
		return tfbkParams{}, fmt.Errorf("media: unknown gen tex flipbook effect %q (want explosion, smoke, spark, shockwave, portal, flame)", opts.Effect)
	}

	cols := opts.Cols
	if cols == 0 {
		cols = DefaultTexFlipbookCols
	}
	if cols < MinTexFlipbookGrid || cols > MaxTexFlipbookGrid {
		return tfbkParams{}, fmt.Errorf("media: cols must be between %d and %d, got %d", MinTexFlipbookGrid, MaxTexFlipbookGrid, cols)
	}

	rows := opts.Rows
	if rows == 0 {
		rows = DefaultTexFlipbookRows
	}
	if rows < MinTexFlipbookGrid || rows > MaxTexFlipbookGrid {
		return tfbkParams{}, fmt.Errorf("media: rows must be between %d and %d, got %d", MinTexFlipbookGrid, MaxTexFlipbookGrid, rows)
	}

	cellSize := opts.CellSize
	if cellSize == 0 {
		cellSize = DefaultTexFlipbookCellSize
	}
	if cellSize < MinTexFlipbookCellSize || cellSize > MaxTexFlipbookCellSize {
		return tfbkParams{}, fmt.Errorf("media: cell-size must be between %d and %d, got %d", MinTexFlipbookCellSize, MaxTexFlipbookCellSize, cellSize)
	}

	var tint [3]float64
	hasColor := false
	if colStr := strings.TrimSpace(opts.Color); colStr != "" {
		parsed, err := tfbkParseHexRGB(colStr)
		if err != nil {
			return tfbkParams{}, fmt.Errorf("media: color: %w", err)
		}
		tint = parsed
		hasColor = true
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexFlipbookSeed
	}

	return tfbkParams{
		effect:   eff,
		cols:     cols,
		rows:     rows,
		cellSize: cellSize,
		looping:  looping,
		hasColor: hasColor,
		tint:     tint,
		seed:     seed,
	}, nil
}

func tfbkEffectPalette(effect string, hasColor bool, tint [3]float64) tfbkPalette {
	if hasColor {
		return tfbkPalette{
			core: tfbkLerpRGB(tint, [3]float64{1.0, 1.0, 1.0}, 0.68),
			mid:  tint,
			deep: [3]float64{tint[0] * 0.30, tint[1] * 0.30, tint[2] * 0.30},
		}
	}
	switch effect {
	case TexFlipbookEffectSmoke:
		return tfbkPalette{
			core: [3]float64{0.90, 0.92, 0.94},
			mid:  [3]float64{0.62, 0.65, 0.69},
			deep: [3]float64{0.28, 0.31, 0.35},
		}
	case TexFlipbookEffectSpark:
		return tfbkPalette{
			core: [3]float64{1.00, 0.99, 0.88},
			mid:  [3]float64{1.00, 0.72, 0.20},
			deep: [3]float64{0.88, 0.30, 0.08},
		}
	case TexFlipbookEffectShockwave:
		return tfbkPalette{
			core: [3]float64{0.92, 1.00, 1.00},
			mid:  [3]float64{0.20, 0.84, 1.00},
			deep: [3]float64{0.08, 0.35, 0.85},
		}
	case TexFlipbookEffectPortal:
		return tfbkPalette{
			core: [3]float64{0.96, 0.90, 1.00},
			mid:  [3]float64{0.65, 0.22, 1.00},
			deep: [3]float64{0.22, 0.08, 0.58},
		}
	case TexFlipbookEffectFlame:
		return tfbkPalette{
			core: [3]float64{1.00, 0.98, 0.82},
			mid:  [3]float64{1.00, 0.52, 0.10},
			deep: [3]float64{0.78, 0.14, 0.04},
		}
	default: // explosion
		return tfbkPalette{
			core: [3]float64{1.00, 0.98, 0.84},
			mid:  [3]float64{0.96, 0.42, 0.10},
			deep: [3]float64{0.22, 0.18, 0.17},
		}
	}
}

// tfbkEvalExplosion synthesizes an expanding fireball with hot core -> orange-red blast -> cooling smoke.
func tfbkEvalExplosion(nx, ny, r, t float64, pal tfbkPalette, seed int64) ([3]float64, float64) {
	expand := 0.24 + 0.62*math.Pow(t, 0.55)
	scale := 3.2 / (0.65 + 0.55*t)
	n1 := tfbkFBM3(nx*scale, ny*scale, t*2.4, 4, seed)
	n2 := tfbkFBM3(nx*scale*1.7+3.1, ny*scale*1.7-2.4, t*3.0+1.7, 3, seed+997)

	billowR := expand * (0.72 + 0.44*n1)
	body := tfbkSmoothstep(billowR+0.14, billowR-0.22, r)

	fadeIn := tfbkSmoothstep(0.0, 0.06, t)
	fadeOut := tfbkSmoothstep(1.0, 0.70, t)
	alpha := body * fadeIn * (0.12 + 0.88*fadeOut)
	if alpha <= 0 {
		return [3]float64{}, 0
	}

	heat := tfbkClamp01((1.0-t*0.92)*1.28 - r*0.58 + (n2-0.45)*0.48)
	var rgb [3]float64
	if heat > 0.55 {
		k := (heat - 0.55) / 0.45
		rgb = tfbkLerpRGB(pal.mid, pal.core, k)
	} else {
		k := heat / 0.55
		rgb = tfbkLerpRGB(pal.deep, pal.mid, k)
	}
	return rgb, tfbkClamp01(alpha)
}

// tfbkEvalSmoke synthesizes a softly expanding turbulent billowing smoke puff.
func tfbkEvalSmoke(nx, ny, r, t float64, pal tfbkPalette, seed int64) ([3]float64, float64) {
	sy := ny + 0.16*(t-0.5)
	rs := math.Hypot(nx, sy)
	expand := 0.30 + 0.52*math.Pow(t, 0.65)

	wx := tfbkFBM3(nx*2.4+1.3, sy*2.4-0.7, t*1.8, 3, seed+31)
	wy := tfbkFBM3(nx*2.4-2.1, sy*2.4+1.9, t*1.8+4.1, 3, seed+73)
	n := tfbkFBM3(nx*3.0+(wx-0.5)*0.9, sy*3.0+(wy-0.5)*0.9, t*2.0, 4, seed+151)

	puff := tfbkSmoothstep(expand+0.12, expand*0.18, rs)
	density := puff * (0.42 + 0.82*n)

	fadeIn := tfbkSmoothstep(0.0, 0.14, t)
	fadeOut := tfbkSmoothstep(1.0, 0.62, t)
	alpha := density * fadeIn * (0.10 + 0.90*fadeOut) * 0.88
	if alpha <= 0 {
		return [3]float64{}, 0
	}

	shade := tfbkClamp01(0.54 - 0.32*nx - 0.42*sy + 0.34*(n-0.5))
	var rgb [3]float64
	if shade > 0.5 {
		rgb = tfbkLerpRGB(pal.mid, pal.core, (shade-0.5)*2.0)
	} else {
		rgb = tfbkLerpRGB(pal.deep, pal.mid, shade*2.0)
	}
	return rgb, tfbkClamp01(alpha)
}

func tfbkBuildSparks(seed int64) []tfbkSpark {
	const count = 20
	sparks := make([]tfbkSpark, count)
	for i := range count {
		baseAng := float64(i) * tfbkTwoPi / float64(count)
		jitter := (tfbkHash2(i, 1, seed) - 0.5) * (tfbkTwoPi / float64(count) * 0.72)
		sparks[i] = tfbkSpark{
			angle:     baseAng + jitter,
			speed:     0.52 + 0.44*tfbkHash2(i, 2, seed),
			length:    0.16 + 0.18*tfbkHash2(i, 3, seed),
			thickness: 0.018 + 0.016*tfbkHash2(i, 4, seed),
			gravity:   0.08 + 0.14*tfbkHash2(i, 5, seed),
			bright:    0.75 + 0.35*tfbkHash2(i, 6, seed),
		}
	}
	return sparks
}

// tfbkEvalSpark synthesizes a radial burst of glowing hit-impact sparks and streaks.
func tfbkEvalSpark(nx, ny, r, t float64, sparks []tfbkSpark, pal tfbkPalette) ([3]float64, float64) {
	intensity := 0.0

	// Brief hot flash at the impact center during early frames.
	if t < 0.40 {
		flashEnv := tfbkSmoothstep(0.40, 0.0, t)
		flashR := 0.16 + 0.14*t
		intensity += flashEnv * math.Exp(-(r*r)/(2.0*flashR*flashR*0.30))
	}

	fadeOut := 0.14 + 0.86*tfbkSmoothstep(1.0, 0.50, t)
	for _, s := range sparks {
		dx := math.Cos(s.angle)
		dy := math.Sin(s.angle)

		headDist := s.speed * math.Pow(t, 0.68) * 0.82
		tailDist := math.Max(0.0, headDist-s.length*(0.35+0.65*(1.0-t)))

		gHead := s.gravity * t * t
		gTail := s.gravity * math.Max(0.0, t-0.15) * math.Max(0.0, t-0.15)

		hx := dx * headDist
		hy := dy*headDist + gHead
		tx := dx * tailDist
		ty := dy*tailDist + gTail

		dist, along := tfbkDistToSegment(nx, ny, tx, ty, hx, hy)
		// Taper streak brighter toward the leading head.
		headWeight := 0.35 + 0.65*along
		core := math.Exp(-(dist * dist) / (2.0 * s.thickness * s.thickness))
		halo := 0.35 * math.Exp(-(dist*dist)/(2.0*s.thickness*s.thickness*6.0))
		intensity += s.bright * headWeight * (core + halo) * fadeOut
	}

	alpha := tfbkClamp01(intensity)
	if alpha <= 0 {
		return [3]float64{}, 0
	}

	var rgb [3]float64
	if intensity > 0.65 {
		k := tfbkClamp01((intensity - 0.65) / 0.55)
		rgb = tfbkLerpRGB(pal.mid, pal.core, k)
	} else {
		k := intensity / 0.65
		rgb = tfbkLerpRGB(pal.deep, pal.mid, k)
	}
	return rgb, alpha
}

// tfbkEvalShockwave synthesizes an expanding glowing energy ring with radial distortion ripple.
func tfbkEvalShockwave(nx, ny, r, t float64, pal tfbkPalette, seed int64) ([3]float64, float64) {
	theta := math.Atan2(ny, nx)
	angU := (theta/tfbkTwoPi + 0.5) * 10.0

	ripple := (tfbkPeriodicFBM2(angU, t*3.0, 10, 16, 3, seed) - 0.5) * 0.08 * (0.35 + 0.65*t)
	ringR := 0.10 + 0.72*math.Pow(t, 0.70)
	ringW := 0.10*(1.0-0.35*t) + 0.04

	d1 := math.Abs(r - (ringR + ripple))
	ring1 := math.Exp(-(d1 * d1) / (2.0 * ringW * ringW * 0.24))

	d2 := math.Abs(r - (ringR*0.74 + ripple*0.7))
	ring2 := 0.42 * math.Exp(-(d2*d2)/(2.0*ringW*ringW*0.32))

	filaments := 0.72 + 0.42*tfbkPeriodicFBM2(angU*2.0, r*4.0-t*2.0, 20, 16, 2, seed+409)
	energy := (ring1 + ring2) * filaments

	fadeIn := tfbkSmoothstep(0.0, 0.08, t)
	fadeOut := 0.12 + 0.88*tfbkSmoothstep(1.0, 0.66, t)
	alpha := tfbkClamp01(energy * fadeIn * fadeOut)
	if alpha <= 0 {
		return [3]float64{}, 0
	}

	var rgb [3]float64
	if energy > 0.62 {
		k := tfbkClamp01((energy - 0.62) / 0.45)
		rgb = tfbkLerpRGB(pal.mid, pal.core, k)
	} else {
		k := energy / 0.62
		rgb = tfbkLerpRGB(pal.deep, pal.mid, k)
	}
	return rgb, alpha
}

// tfbkEvalPortal synthesizes a seamlessly looping swirling magic vortex / arcane ring.
// All time dependencies are strictly periodic with period 1 in t.
func tfbkEvalPortal(nx, ny, r, t float64, pal tfbkPalette, seed int64) ([3]float64, float64) {
	theta := math.Atan2(ny, nx)
	const periodA = 10
	const periodR = 6

	angU := (theta/tfbkTwoPi + 0.5) * float64(periodA)
	radV := r * float64(periodR)

	swirl := tfbkPeriodicFBM2(angU-t*float64(periodA), radV+t*float64(periodR), periodA, periodR, 3, seed)
	fine := tfbkPeriodicFBM2(angU*2.0+t*float64(periodA*2), radV*2.0-t*float64(periodR*2), periodA*2, periodR*2, 2, seed+613)

	// 5-arm logarithmic-style spiral that wraps seamlessly in both theta and t.
	spiral := 0.5 + 0.5*math.Sin(5.0*theta+6.0*r-tfbkTwoPi*t+2.2*(swirl-0.5))

	pulse := 0.88 + 0.12*math.Sin(tfbkTwoPi*t)
	ringBand := math.Exp(-((r - 0.54) * (r - 0.54)) / (2.0 * 0.17 * 0.17))
	vortexFill := tfbkSmoothstep(0.84, 0.08, r) * (0.35 + 0.65*spiral)
	coreGlow := 0.45 * math.Exp(-(r*r)/(2.0*0.18*0.18)) * pulse

	energy := (0.65*ringBand*(0.65+0.55*spiral) + 0.50*vortexFill*swirl + coreGlow) * (0.78 + 0.36*fine)
	alpha := tfbkClamp01(energy)
	if alpha <= 0 {
		return [3]float64{}, 0
	}

	var rgb [3]float64
	if energy > 0.68 {
		k := tfbkClamp01((energy - 0.68) / 0.42)
		rgb = tfbkLerpRGB(pal.mid, pal.core, k)
	} else {
		k := energy / 0.68
		rgb = tfbkLerpRGB(pal.deep, pal.mid, k)
	}
	return rgb, alpha
}

// tfbkEvalFlame synthesizes a seamlessly looping rising turbulent fire tongue.
// Vertical turbulence scrolls upward modulo periodY so t=0 wraps identically into t=1.
func tfbkEvalFlame(nx, ny, r, t float64, pal tfbkPalette, seed int64) ([3]float64, float64) {
	// h runs from 0 at the bottom base (ny=0.72) to 1 at the upper tip (ny=-0.76).
	h := tfbkClamp01((0.72 - ny) / 1.48)
	if ny > 0.82 || ny < -0.84 {
		return [3]float64{}, 0
	}

	const periodY = 6
	const periodX = 12
	turb1 := tfbkPeriodicFBM2(nx*3.2+6.0, ny*3.2+t*float64(periodY), periodX, periodY, 3, seed)
	turb2 := tfbkPeriodicFBM2(nx*6.4+6.0, ny*6.4+t*float64(periodY*2), periodX*2, periodY*2, 2, seed+821)

	sway := (turb1-0.5)*(0.16+0.44*h) + 0.07*h*math.Sin(tfbkTwoPi*t+h*4.5)
	halfW := 0.44 * math.Pow(1.0-h*0.92, 0.62) * (0.76 + 0.46*turb2)

	baseMask := tfbkSmoothstep(0.80, 0.46, ny)
	tipMask := tfbkSmoothstep(-0.82, -0.45, ny)
	vertMask := baseMask * tipMask

	dx := math.Abs(nx-sway) / math.Max(halfW, 0.05)
	shape := tfbkClamp01(1.0 - dx*dx)
	heat := tfbkClamp01(shape*(1.05-0.38*h) + 0.28*(turb2-0.42)*shape)

	alpha := tfbkSmoothstep(0.06, 0.52, heat) * vertMask
	if alpha <= 0 {
		return [3]float64{}, 0
	}

	// Keep the base hotter and the rising tips deeper.
	temp := tfbkClamp01(heat*(1.12-0.36*h) + 0.14*(1.0-h)*shape)
	var rgb [3]float64
	if temp > 0.62 {
		k := tfbkClamp01((temp - 0.62) / 0.38)
		rgb = tfbkLerpRGB(pal.mid, pal.core, k)
	} else {
		k := temp / 0.62
		rgb = tfbkLerpRGB(pal.deep, pal.mid, k)
	}
	return rgb, tfbkClamp01(alpha)
}

// tfbkDistToSegment returns the Euclidean distance from (px, py) to segment (ax, ay)-(bx, by)
// and the clamped projection parameter along [0, 1].
func tfbkDistToSegment(px, py, ax, ay, bx, by float64) (dist, along float64) {
	vx := bx - ax
	vy := by - ay
	wx := px - ax
	wy := py - ay
	len2 := vx*vx + vy*vy
	if len2 <= 1e-12 {
		return math.Hypot(wx, wy), 1.0
	}
	along = tfbkClamp01((wx*vx + wy*vy) / len2)
	cx := ax + along*vx
	cy := ay + along*vy
	return math.Hypot(px-cx, py-cy), along
}

// tfbkFBM3 evaluates smooth 3D value noise FBM in [0, 1].
func tfbkFBM3(x, y, z float64, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	freq := 1.0
	for o := range octaves {
		sum += amp * tfbkValueNoise3(x*freq, y*freq, z*freq, seed+int64(o)*7919)
		norm += amp
		amp *= 0.5
		freq *= 2.0
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func tfbkValueNoise3(x, y, z float64, seed int64) float64 {
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	iz := int(math.Floor(z))
	fx := tfbkFade(x - float64(ix))
	fy := tfbkFade(y - float64(iy))
	fz := tfbkFade(z - float64(iz))

	c000 := tfbkHash3(ix, iy, iz, seed)
	c100 := tfbkHash3(ix+1, iy, iz, seed)
	c010 := tfbkHash3(ix, iy+1, iz, seed)
	c110 := tfbkHash3(ix+1, iy+1, iz, seed)
	c001 := tfbkHash3(ix, iy, iz+1, seed)
	c101 := tfbkHash3(ix+1, iy, iz+1, seed)
	c011 := tfbkHash3(ix, iy+1, iz+1, seed)
	c111 := tfbkHash3(ix+1, iy+1, iz+1, seed)

	x00 := tfbkLerp(c000, c100, fx)
	x10 := tfbkLerp(c010, c110, fx)
	x01 := tfbkLerp(c001, c101, fx)
	x11 := tfbkLerp(c011, c111, fx)

	y0 := tfbkLerp(x00, x10, fy)
	y1 := tfbkLerp(x01, x11, fy)
	return tfbkLerp(y0, y1, fz)
}

// tfbkPeriodicFBM2 evaluates strictly periodic 2D value-noise FBM with integer periods (px, py).
func tfbkPeriodicFBM2(x, y float64, px, py, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	mul := 1
	for o := range octaves {
		f := float64(mul)
		sum += amp * tfbkPeriodicNoise2(x*f, y*f, px*mul, py*mul, seed+int64(o)*104729)
		norm += amp
		amp *= 0.5
		mul *= 2
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func tfbkPeriodicNoise2(x, y float64, px, py int, seed int64) float64 {
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := tfbkFade(x - float64(ix))
	fy := tfbkFade(y - float64(iy))

	x0 := tfbkMod(ix, px)
	x1 := tfbkMod(ix+1, px)
	y0 := tfbkMod(iy, py)
	y1 := tfbkMod(iy+1, py)

	c00 := tfbkHash2(x0, y0, seed)
	c10 := tfbkHash2(x1, y0, seed)
	c01 := tfbkHash2(x0, y1, seed)
	c11 := tfbkHash2(x1, y1, seed)

	a := tfbkLerp(c00, c10, fx)
	b := tfbkLerp(c01, c11, fx)
	return tfbkLerp(a, b, fy)
}

func tfbkHash2(x, y int, seed int64) float64 {
	h := uint64(0x243f6a8885a308d3) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tfbkHash3(x, y, z int, seed int64) float64 {
	h := uint64(0x6a09e667f3bcc908) ^ uint64(seed)*0x9e3779b97f4a7c15 ^
		uint64(int64(x))*0xbf58476d1ce4e5b9 ^
		uint64(int64(y))*0x94d049bb133111eb ^
		uint64(int64(z))*0xd6e8feb86659fd93
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tfbkParseHexRGB(s string) ([3]float64, error) {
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

func tfbkFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tfbkSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tfbkClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tfbkMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tfbkClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tfbkLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tfbkLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tfbkQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tfbkClamp01(v) * 255.0))
}
