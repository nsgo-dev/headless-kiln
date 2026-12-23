package mediatexwear

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

const (
	TexWearStyleChips     = "chips"
	TexWearStyleScuffs    = "scuffs"
	TexWearStyleScratches = "scratches"
	TexWearStyleRustEdge  = "rust-edge"
)

const (
	twrDefaultWidth         = 256
	twrDefaultHeight        = 256
	twrMaxDim               = 8192
	twrDefaultStyle         = TexWearStyleChips
	twrDefaultAmount        = 0.45
	twrDefaultContrast      = 0.75
	twrDefaultScale         = 6.0
	twrDefaultScratchAmount = 0.25
	twrDefaultSeed          = int64(1)
)

// TexWearOptions configures TexWear and TexWearFile.
type TexWearOptions struct {
	Width         int
	Height        int
	Style         string
	Amount        float64
	Contrast      float64
	Scale         float64
	ScratchAmount float64
	Invert        bool
	Seed          int64
}

// DefaultTexWearOptions returns TexWearOptions populated with default parameters.
func DefaultTexWearOptions() TexWearOptions {
	return TexWearOptions{
		Width:         twrDefaultWidth,
		Height:        twrDefaultHeight,
		Style:         twrDefaultStyle,
		Amount:        twrDefaultAmount,
		Contrast:      twrDefaultContrast,
		Scale:         twrDefaultScale,
		ScratchAmount: twrDefaultScratchAmount,
		Invert:        false,
		Seed:          twrDefaultSeed,
	}
}

// TexWearReport summarizes a synthesized edge-wear, paint-chipping, or scuff mask.
type TexWearReport struct {
	Input         string  `json:"input,omitempty"`
	Output        string  `json:"output,omitempty"`
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	Style         string  `json:"style"`
	Amount        float64 `json:"amount"`
	Contrast      float64 `json:"contrast"`
	Seed          int64   `json:"seed"`
	UsedInputMask bool    `json:"usedInputMask"`
	WornFraction  float64 `json:"wornFraction"`
	MeanValue     float64 `json:"meanValue"`
}

type twrResolved struct {
	width         int
	height        int
	style         string
	amount        float64
	contrast      float64
	scale         float64
	scratchAmount float64
	invert        bool
	seed          int64
}

type twrRNG struct {
	state uint64
}

func twrNewRNG(seed int64, salt uint64) *twrRNG {
	s := uint64(seed)*0x9e3779b97f4a7c15 ^ salt ^ 0x6a09e667f3bcc908
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &twrRNG{state: s}
}

func (r *twrRNG) NextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *twrRNG) NextFloat() float64 {
	return float64(r.NextU64()>>11) * (1.0 / float64(uint64(1)<<53))
}

func twrParseStyle(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return twrDefaultStyle, nil
	}
	switch s {
	case TexWearStyleChips, TexWearStyleScuffs, TexWearStyleScratches, TexWearStyleRustEdge:
		return s, nil
	default:
		return "", fmt.Errorf("media: unknown gen tex wear style %q (want chips, scuffs, scratches, or rust-edge)", raw)
	}
}

func twrResolveOptions(maskImg image.Image, opts TexWearOptions) (twrResolved, error) {
	style, err := twrParseStyle(opts.Style)
	if err != nil {
		return twrResolved{}, err
	}

	var w, h int
	if maskImg != nil {
		b := maskImg.Bounds()
		w, h = b.Dx(), b.Dy()
		if w <= 0 || h <= 0 {
			return twrResolved{}, fmt.Errorf("media: input mask image is empty")
		}
		if w > twrMaxDim || h > twrMaxDim {
			return twrResolved{}, fmt.Errorf("media: input mask dimensions %dx%d exceed maximum %d", w, h, twrMaxDim)
		}
	} else {
		w, h = opts.Width, opts.Height
		if w <= 0 || w > twrMaxDim {
			return twrResolved{}, fmt.Errorf("media: width must be in [1, %d], got %d", twrMaxDim, w)
		}
		if h <= 0 || h > twrMaxDim {
			return twrResolved{}, fmt.Errorf("media: height must be in [1, %d], got %d", twrMaxDim, h)
		}
	}

	if math.IsNaN(opts.Amount) || math.IsInf(opts.Amount, 0) || opts.Amount < 0 || opts.Amount > 1 {
		return twrResolved{}, fmt.Errorf("media: amount must be in [0, 1], got %v", opts.Amount)
	}
	if math.IsNaN(opts.Contrast) || math.IsInf(opts.Contrast, 0) || opts.Contrast < 0 || opts.Contrast > 1 {
		return twrResolved{}, fmt.Errorf("media: contrast must be in [0, 1], got %v", opts.Contrast)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return twrResolved{}, fmt.Errorf("media: scale must be > 0, got %v", opts.Scale)
	}
	if math.IsNaN(opts.ScratchAmount) || math.IsInf(opts.ScratchAmount, 0) || opts.ScratchAmount < 0 || opts.ScratchAmount > 1 {
		return twrResolved{}, fmt.Errorf("media: scratches must be in [0, 1], got %v", opts.ScratchAmount)
	}

	return twrResolved{
		width:         w,
		height:        h,
		style:         style,
		amount:        opts.Amount,
		contrast:      opts.Contrast,
		scale:         opts.Scale,
		scratchAmount: opts.ScratchAmount,
		invert:        opts.Invert,
		seed:          opts.Seed,
	}, nil
}

// TexWear synthesizes a deterministic seamless PBR edge-wear, paint-chipping,
// scuff, or scratch mask. When maskImg is non-nil, its luminance drives base
// wear probability and its edges are broken up organically with periodic noise
// and micro-scratches.
func TexWear(maskImg image.Image, opts TexWearOptions) (*image.NRGBA, TexWearReport, error) {
	cfg, err := twrResolveOptions(maskImg, opts)
	if err != nil {
		return nil, TexWearReport{}, err
	}

	w, h := cfg.width, cfg.height
	n := w * h
	usedMask := maskImg != nil

	var maskLuma []float64
	if usedMask {
		in := mediatexpack.InternalToNRGBA(maskImg)
		maskLuma = make([]float64, n)
		for y := range h {
			sRow := y * in.Stride
			row := y * w
			for x := range w {
				po := sRow + x*4
				r := float64(in.Pix[po+0]) / 255.0
				g := float64(in.Pix[po+1]) / 255.0
				b := float64(in.Pix[po+2]) / 255.0
				maskLuma[row+x] = 0.2126*r + 0.7152*g + 0.0722*b
			}
		}
	}

	// Precompute seamless micro-scratch buffer when needed.
	var scratchBuf []float64
	effectiveScratch := cfg.scratchAmount
	if cfg.style == TexWearStyleScratches {
		effectiveScratch = twrClamp01(0.35 + 0.65*cfg.scratchAmount)
	}
	if effectiveScratch > 0 && cfg.amount > 0 {
		scratchBuf = twrRenderScratches(w, h, cfg.scale, cfg.style, cfg.seed)
	}

	basePeriod := max(2, int(math.Round(cfg.scale)))
	seedU := uint64(cfg.seed)

	// Half-width of contrast smoothstep. Higher contrast yields sharper paint-chip edges.
	var halfWidth float64
	switch cfg.style {
	case TexWearStyleScuffs:
		halfWidth = 0.06 + (1.0-cfg.contrast)*0.44
	case TexWearStyleRustEdge:
		halfWidth = 0.02 + (1.0-cfg.contrast)*0.46
	default:
		halfWidth = 0.008 + (1.0-cfg.contrast)*0.492
	}
	threshold := (1.0-cfg.amount)*(1.0+2.0*halfWidth) - halfWidth
	edge0 := threshold - halfWidth
	edge1 := threshold + halfWidth
	scratchAmountScale := math.Sqrt(cfg.amount)

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	var sumVal float64
	var wornCount int

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	for y := range h {
		v := (float64(y) + 0.5) * invH
		row := y * w
		dRow := y * out.Stride
		for x := range w {
			u := (float64(x) + 0.5) * invW
			idx := row + x

			proc := twrEvalStyleField(u, v, basePeriod, cfg.style, seedU)

			var field float64
			if usedMask {
				luma := maskLuma[idx]
				// Concentrate wear on bright curvature/mask regions while breaking up edges.
				field = twrClamp01(luma * (0.35 + 0.95*proc))
			} else {
				field = proc
			}

			wear := twrSmoothstep(edge0, edge1, field)

			if scratchBuf != nil {
				sv := scratchBuf[idx]
				if sv > 0 {
					wFactor := effectiveScratch * scratchAmountScale
					if usedMask {
						wFactor *= 0.2 + 0.8*maskLuma[idx]
					}
					wear = twrClamp01(wear + sv*wFactor)
				}
			}

			u8 := twrQuantizeU8(wear)
			if cfg.invert {
				u8 = 255 - u8
			}

			po := dRow + x*4
			out.Pix[po+0] = u8
			out.Pix[po+1] = u8
			out.Pix[po+2] = u8
			out.Pix[po+3] = 255

			fv := float64(u8) / 255.0
			sumVal += fv
			if u8 >= 128 {
				wornCount++
			}
		}
	}

	report := TexWearReport{
		Width:         w,
		Height:        h,
		Style:         cfg.style,
		Amount:        cfg.amount,
		Contrast:      cfg.contrast,
		Seed:          cfg.seed,
		UsedInputMask: usedMask,
		WornFraction:  twrRound6(float64(wornCount) / float64(n)),
		MeanValue:     twrRound6(sumVal / float64(n)),
	}
	return out, report, nil
}

// TexWearFile synthesizes a wear mask and writes it as a PNG to outPath.
// When inPath is non-empty, the image at inPath is decoded and used as the
// input curvature/AO/height mask.
func TexWearFile(inPath, outPath string, opts TexWearOptions) (TexWearReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexWearReport{}, fmt.Errorf("media: output path is required")
	}

	var maskImg image.Image
	cleanIn := strings.TrimSpace(inPath)
	if cleanIn != "" {
		f, err := os.Open(cleanIn)
		if err != nil {
			return TexWearReport{}, fmt.Errorf("media: open %s: %w", cleanIn, err)
		}
		defer f.Close()
		img, _, err := image.Decode(f)
		if err != nil {
			return TexWearReport{}, fmt.Errorf("media: decode %s: %w", cleanIn, err)
		}
		maskImg = img
	}

	img, report, err := TexWear(maskImg, opts)
	if err != nil {
		return TexWearReport{}, err
	}

	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexWearReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexWearReport{}, err
	}

	report.Input = cleanIn
	report.Output = outPath
	return report, nil
}

// twrEvalStyleField evaluates a seamless periodic wear field in [0, 1] for the given style.
func twrEvalStyleField(u, v float64, basePeriod int, style string, seed uint64) float64 {
	switch style {
	case TexWearStyleChips:
		// Domain-warped FBM combined with Voronoi flaking cells for sharp paint-chip contours.
		wx := (twrPeriodicFBM(u, v, basePeriod, 3, seed^0x1111) - 0.5) * 0.14
		wy := (twrPeriodicFBM(u, v, basePeriod, 3, seed^0x2222) - 0.5) * 0.14
		fbm := twrPeriodicFBM(u+wx, v+wy, basePeriod, 5, seed^0x3333)
		f1, f2, cellVal := twrPeriodicVoronoi(u+wx*0.6, v+wy*0.6, max(2, basePeriod), seed^0x4444)
		edge := twrClamp01(1.0 - (f2-f1)*3.2)
		flake := 0.55*fbm + 0.25*cellVal + 0.20*twrClamp01(1.0-f1*1.1+edge*0.35)
		return twrClamp01(flake)

	case TexWearStyleScuffs:
		// Anisotropic rubbed patches + broad cloudy grunge for soft metallic abrasion.
		pX := max(2, basePeriod)
		pY := max(2, basePeriod*2)
		rub := twrPeriodicFBMAniso(u, v, pX, pY, 4, seed^0x5555)
		cloud := twrPeriodicFBM(u, v, max(2, basePeriod/2), 4, seed^0x6666)
		fine := twrPeriodicFBM(u, v, basePeriod*3, 3, seed^0x7777)
		return twrClamp01(0.48*rub + 0.37*cloud + 0.15*fine)

	case TexWearStyleScratches:
		// Fine directional anisotropic streaks + light grunge base.
		pX := max(2, basePeriod)
		pY := max(4, basePeriod*4)
		streaks1 := twrPeriodicFBMAniso(u, v, pX, pY, 4, seed^0x8888)
		streaks2 := twrPeriodicFBMAniso(u, v, pY, pX, 3, seed^0x9999)
		grunge := twrPeriodicFBM(u, v, basePeriod, 4, seed^0xaaaa)
		return twrClamp01(0.45*streaks1 + 0.20*streaks2 + 0.35*grunge)

	case TexWearStyleRustEdge:
		// Crusty ridged turbulence + Voronoi pitting for oxidized edge corrosion.
		wx := (twrPeriodicFBM(u, v, basePeriod, 3, seed^0xbbbb) - 0.5) * 0.18
		wy := (twrPeriodicFBM(u, v, basePeriod, 3, seed^0xcccc) - 0.5) * 0.18
		ridged := twrPeriodicRidgedFBM(u+wx, v+wy, basePeriod, 5, seed^0xdddd)
		f1, _, cellVal := twrPeriodicVoronoi(u, v, max(3, basePeriod*2), seed^0xeeee)
		pits := twrClamp01(1.0 - f1*1.45)
		crust := twrPeriodicFBM(u, v, basePeriod*2, 4, seed^0xffff)
		return twrClamp01(0.42*ridged + 0.30*crust + 0.18*pits + 0.10*cellVal)

	default:
		return twrPeriodicFBM(u, v, basePeriod, 4, seed)
	}
}

// twrRenderScratches rasterizes deterministic seamless micro-scratches into a w*h buffer in [0, 1].
func twrRenderScratches(w, h int, scale float64, style string, seed int64) []float64 {
	buf := make([]float64, w*h)
	rng := twrNewRNG(seed, 0x5c2a7c4)

	baseCount := int(math.Round(24.0 * math.Sqrt(scale)))
	if style == TexWearStyleScratches {
		baseCount = int(math.Round(64.0 * math.Sqrt(scale)))
	}
	count := max(12, min(baseCount, 400))

	diag := math.Hypot(float64(w), float64(h))
	minLen := 0.03 * diag
	maxLen := 0.16 * diag
	if style == TexWearStyleScratches {
		maxLen = 0.26 * diag
	}
	baseAngle := rng.NextFloat() * 2.0 * math.Pi

	for range count {
		x0 := rng.NextFloat() * float64(w)
		y0 := rng.NextFloat() * float64(h)

		var angle float64
		if style == TexWearStyleScratches && rng.NextFloat() < 0.7 {
			// Dominant brushed/anisotropic direction with slight spread.
			angle = baseAngle + (rng.NextFloat()-0.5)*0.45
		} else {
			angle = rng.NextFloat() * 2.0 * math.Pi
		}

		length := minLen + rng.NextFloat()*(maxLen-minLen)
		steps := max(4, int(math.Ceil(length*1.5)))
		dx := math.Cos(angle) * length / float64(steps)
		dy := math.Sin(angle) * length / float64(steps)
		curve := (rng.NextFloat() - 0.5) * 0.03
		intensity := 0.45 + rng.NextFloat()*0.55

		cx, cy := x0, y0
		curAngle := angle
		for s := range steps {
			t := float64(s) / float64(steps-1)
			// Taper scratch intensity at both ends.
			taper := math.Sin(t * math.Pi)
			val := intensity * taper

			ix := twrMod(int(math.Floor(cx)), w)
			iy := twrMod(int(math.Floor(cy)), h)
			idx := iy*w + ix
			if val > buf[idx] {
				buf[idx] = val
			}

			// Soft 1px neighbor anti-aliasing for natural subpixel width.
			nx := twrMod(ix+1, w)
			ny := twrMod(iy+1, h)
			subVal := val * 0.35
			if subVal > buf[iy*w+nx] {
				buf[iy*w+nx] = subVal
			}
			if subVal > buf[ny*w+ix] {
				buf[ny*w+ix] = subVal
			}

			curAngle += curve / float64(steps)
			dx = math.Cos(curAngle) * length / float64(steps)
			dy = math.Sin(curAngle) * length / float64(steps)
			cx += dx
			cy += dy
		}
	}

	return buf
}

func twrHash2D(ix, iy int, seed uint64) uint64 {
	h := uint64(uint32(ix))*0x9e3779b185ebca87 ^ uint64(uint32(iy))*0xc2b2ae3d27d4eb4f ^ seed*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	return h ^ (h >> 31)
}

func twrHashFloat(ix, iy int, seed uint64) float64 {
	return float64(twrHash2D(ix, iy, seed)>>11) * (1.0 / float64(uint64(1)<<53))
}

func twrPeriodicValueNoise(u, v float64, px, py int, seed uint64) float64 {
	fu := u * float64(px)
	fv := v * float64(py)
	x0 := int(math.Floor(fu))
	y0 := int(math.Floor(fv))
	tx := fu - float64(x0)
	ty := fv - float64(y0)

	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	ix0 := twrMod(x0, px)
	iy0 := twrMod(y0, py)
	ix1 := twrMod(x0+1, px)
	iy1 := twrMod(y0+1, py)

	v00 := twrHashFloat(ix0, iy0, seed)
	v10 := twrHashFloat(ix1, iy0, seed)
	v01 := twrHashFloat(ix0, iy1, seed)
	v11 := twrHashFloat(ix1, iy1, seed)

	a := v00 + sx*(v10-v00)
	b := v01 + sx*(v11-v01)
	return a + sy*(b-a)
}

func twrPeriodicFBM(u, v float64, period, octaves int, seed uint64) float64 {
	return twrPeriodicFBMAniso(u, v, period, period, octaves, seed)
}

func twrPeriodicFBMAniso(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 0.5
	curPX := max(1, px)
	curPY := max(1, py)
	for o := range octaves {
		sum += amp * twrPeriodicValueNoise(u, v, curPX, curPY, seed+uint64(o)*0x9e3779b9)
		norm += amp
		amp *= 0.5
		curPX *= 2
		curPY *= 2
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func twrPeriodicRidgedFBM(u, v float64, period, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 0.5
	curP := max(1, period)
	for o := range octaves {
		n := twrPeriodicValueNoise(u, v, curP, curP, seed+uint64(o)*0x517cc1b7)
		ridge := 1.0 - math.Abs(2.0*n-1.0)
		sum += amp * ridge * ridge
		norm += amp
		amp *= 0.5
		curP *= 2
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func twrPeriodicVoronoi(u, v float64, cells int, seed uint64) (f1, f2, cellVal float64) {
	fu := u * float64(cells)
	fv := v * float64(cells)
	cx := int(math.Floor(fu))
	cy := int(math.Floor(fv))

	f1 = 1e9
	f2 = 1e9
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			nx := cx + dx
			ny := cy + dy
			wx := twrMod(nx, cells)
			wy := twrMod(ny, cells)

			px := float64(nx) + 0.15 + 0.70*twrHashFloat(wx, wy, seed^0x13579bdf)
			py := float64(ny) + 0.15 + 0.70*twrHashFloat(wx, wy, seed^0x2468ace0)

			ddx := fu - px
			ddy := fv - py
			dist := math.Hypot(ddx, ddy)
			if dist < f1 {
				f2 = f1
				f1 = dist
				cellVal = twrHashFloat(wx, wy, seed^0xdeadbeef)
			} else if dist < f2 {
				f2 = dist
			}
		}
	}
	return f1, f2, cellVal
}

func twrSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := twrClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func twrMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func twrClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func twrQuantizeU8(v float64) uint8 {
	return uint8(math.Round(twrClamp01(v) * 255.0))
}

func twrRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
