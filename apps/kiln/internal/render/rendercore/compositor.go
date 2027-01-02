package rendercore

import (
	"image"
	"math"
	"runtime"
	"sync"
)

const (
	// DefaultBloomThreshold is the linear luminance threshold above which pixels contribute to bloom.
	DefaultBloomThreshold = 0.8
	// DefaultBloomRadius is the default Gaussian bloom blur radius in pixels.
	DefaultBloomRadius = 12.0
)

// CompositorOptions configures the deterministic pure-Go post-processing compositor stack.
type CompositorOptions struct {
	// Look selects a Blender AgX/Filmic contrast look ("none", "punchy", "high-contrast", "medium-high", "low-contrast").
	Look string
	// Bloom controls fog-glow bloom intensity (>= 0; 0 disables).
	Bloom float64
	// BloomThreshold is the linear luminance threshold for bloom extraction (defaults to DefaultBloomThreshold when <= 0 and BloomThresholdSet is false).
	BloomThreshold    float64
	BloomThresholdSet bool
	// BloomRadius is the Gaussian blur radius in pixels (defaults to DefaultBloomRadius when <= 0).
	BloomRadius float64
	// Vignette controls smooth radial edge darkening in [0, 1] (0 disables).
	Vignette float64
	// Lift is the Blender Color Balance shadow lift RGB multiplier (neutral 1,1,1).
	Lift    [3]float64
	LiftSet bool
	// Gain is the Blender Color Balance highlight gain RGB multiplier (neutral 1,1,1).
	Gain    [3]float64
	GainSet bool
	// Saturation scales Rec.709 chroma around luminance (neutral 1.0; 0 is grayscale).
	Saturation    float64
	SaturationSet bool
	// Sharpen controls 3x3 unsharp mask strength in [0, 1] (0 disables).
	Sharpen float64
	// ChromaticAberration controls radial R/B channel shift in pixels at frame corners (0 disables).
	ChromaticAberration float64
	// LUT is an optional parsed 3D .cube LUT applied via trilinear interpolation.
	LUT *LUT3D
}

// Active reports whether any compositor stage or color management look is enabled.
func (o CompositorOptions) Active() bool {
	if o.Look != "" && o.Look != LookNone {
		return true
	}
	if o.Bloom > 0 || o.Vignette > 0 || o.Sharpen > 0 || o.ChromaticAberration > 0 || o.LUT != nil {
		return true
	}
	if o.LiftSet && (o.Lift[0] != 1 || o.Lift[1] != 1 || o.Lift[2] != 1) {
		return true
	}
	if o.GainSet && (o.Gain[0] != 1 || o.Gain[1] != 1 || o.Gain[2] != 1) {
		return true
	}
	if o.SaturationSet && o.Saturation != 1 {
		return true
	}
	return false
}

func srgbToLinearF64(c float64) float64 {
	c = Clamp01f64(c)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func linearToSRGBF64(c float64) float64 {
	if c <= 0 || math.IsNaN(c) {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

// ApplyCompositor runs the enabled deterministic pure-Go post-processing stages in place on an *image.RGBA or *image.RGBA64 image.
// Stage order: Bloom -> Chromatic Aberration -> Look -> Color Balance (Lift/Gain/Saturation) -> 3D LUT -> Vignette -> Sharpen.
// When !opts.Active(), img is left completely untouched.
func ApplyCompositor(img image.Image, opts CompositorOptions) {
	if img == nil || !opts.Active() {
		return
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return
	}

	buf := make([][3]float64, w*h)
	switch im := img.(type) {
	case *image.RGBA:
		for y := range h {
			row := (b.Min.Y + y - im.Rect.Min.Y) * im.Stride
			for x := range w {
				off := row + (b.Min.X+x-im.Rect.Min.X)*4
				buf[y*w+x] = [3]float64{
					float64(im.Pix[off]) / 255.0,
					float64(im.Pix[off+1]) / 255.0,
					float64(im.Pix[off+2]) / 255.0,
				}
			}
		}
	case *image.RGBA64:
		for y := range h {
			row := (b.Min.Y + y - im.Rect.Min.Y) * im.Stride
			for x := range w {
				off := row + (b.Min.X+x-im.Rect.Min.X)*8
				buf[y*w+x] = [3]float64{
					float64(uint16(im.Pix[off])<<8|uint16(im.Pix[off+1])) / 65535.0,
					float64(uint16(im.Pix[off+2])<<8|uint16(im.Pix[off+3])) / 65535.0,
					float64(uint16(im.Pix[off+4])<<8|uint16(im.Pix[off+5])) / 65535.0,
				}
			}
		}
	default:
		return
	}

	if opts.Bloom > 0 {
		thresh := DefaultBloomThreshold
		if opts.BloomThresholdSet {
			thresh = opts.BloomThreshold
		}
		radius := opts.BloomRadius
		if radius <= 0 {
			radius = DefaultBloomRadius
		}
		applyBloom(buf, w, h, opts.Bloom, thresh, radius)
	}
	if opts.ChromaticAberration > 0 {
		applyChromaticAberration(buf, w, h, opts.ChromaticAberration)
	}
	if opts.Look != "" && opts.Look != LookNone {
		for i := range buf {
			r, g, bl := ApplyLookRGB(buf[i][0], buf[i][1], buf[i][2], opts.Look)
			buf[i] = [3]float64{r, g, bl}
		}
	}
	if opts.LiftSet || opts.GainSet || opts.SaturationSet {
		lift := [3]float64{1, 1, 1}
		if opts.LiftSet {
			lift = opts.Lift
		}
		gain := [3]float64{1, 1, 1}
		if opts.GainSet {
			gain = opts.Gain
		}
		sat := 1.0
		if opts.SaturationSet {
			sat = opts.Saturation
		}
		applyColorBalance(buf, lift, gain, sat)
	}
	if opts.LUT != nil {
		for i := range buf {
			r, g, bl := opts.LUT.Apply(buf[i][0], buf[i][1], buf[i][2])
			buf[i] = [3]float64{r, g, bl}
		}
	}
	if opts.Vignette > 0 {
		applyVignette(buf, w, h, opts.Vignette)
	}
	if opts.Sharpen > 0 {
		applySharpen(buf, w, h, opts.Sharpen)
	}

	switch im := img.(type) {
	case *image.RGBA:
		for y := range h {
			row := (b.Min.Y + y - im.Rect.Min.Y) * im.Stride
			for x := range w {
				off := row + (b.Min.X+x-im.Rect.Min.X)*4
				c := buf[y*w+x]
				im.Pix[off] = uint8(math.Round(Clamp01f64(c[0]) * 255.0))
				im.Pix[off+1] = uint8(math.Round(Clamp01f64(c[1]) * 255.0))
				im.Pix[off+2] = uint8(math.Round(Clamp01f64(c[2]) * 255.0))
			}
		}
	case *image.RGBA64:
		for y := range h {
			row := (b.Min.Y + y - im.Rect.Min.Y) * im.Stride
			for x := range w {
				off := row + (b.Min.X+x-im.Rect.Min.X)*8
				c := buf[y*w+x]
				rv := uint16(math.Round(Clamp01f64(c[0]) * 65535.0))
				gv := uint16(math.Round(Clamp01f64(c[1]) * 65535.0))
				bv := uint16(math.Round(Clamp01f64(c[2]) * 65535.0))
				im.Pix[off], im.Pix[off+1] = uint8(rv>>8), uint8(rv)
				im.Pix[off+2], im.Pix[off+3] = uint8(gv>>8), uint8(gv)
				im.Pix[off+4], im.Pix[off+5] = uint8(bv>>8), uint8(bv)
			}
		}
	}
}

func gaussianKernel1D(radius float64) ([]float64, int) {
	r := max(1, int(math.Ceil(radius)))
	sigma := max(0.75, radius/2.5)
	twoSigmaSq := 2.0 * sigma * sigma
	k := make([]float64, 2*r+1)
	sum := 0.0
	for i := -r; i <= r; i++ {
		w := math.Exp(-float64(i*i) / twoSigmaSq)
		k[i+r] = w
		sum += w
	}
	for i := range k {
		k[i] /= sum
	}
	return k, r
}

// applyBloom extracts bright highlights in linear light, blurs them with a separable Gaussian kernel, and adds intensity*glow back.
func applyBloom(buf [][3]float64, w, h int, intensity, threshold, radius float64) {
	lin := make([][3]float64, w*h)
	bright := make([][3]float64, w*h)
	knee := threshold * 0.15
	parallelRows(h, func(y0, y1 int) {
		for i := y0 * w; i < y1*w; i++ {
			c := buf[i]
			lr, lg, lb := srgbToLinearF64(c[0]), srgbToLinearF64(c[1]), srgbToLinearF64(c[2])
			lin[i] = [3]float64{lr, lg, lb}
			luma := 0.2126*lr + 0.7152*lg + 0.0722*lb
			var contrib float64
			if knee > 0 {
				soft := luma - threshold + knee
				soft = math.Max(0, math.Min(2*knee, soft))
				soft = (soft * soft) / (4 * knee)
				contrib = math.Max(soft, luma-threshold)
			} else {
				contrib = math.Max(0, luma-threshold)
			}
			if contrib > 0 && luma > 1e-6 {
				s := contrib / luma
				bright[i] = [3]float64{lr * s, lg * s, lb * s}
			}
		}
	})

	kernel, rad := gaussianKernel1D(radius)
	tmp := make([][3]float64, w*h)
	// Horizontal pass.
	parallelRows(h, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			rowOff := y * w
			for x := range w {
				var sr, sg, sb float64
				for k := -rad; k <= rad; k++ {
					sx := min(max(x+k, 0), w-1)
					kw := kernel[k+rad]
					p := bright[rowOff+sx]
					sr += p[0] * kw
					sg += p[1] * kw
					sb += p[2] * kw
				}
				tmp[rowOff+x] = [3]float64{sr, sg, sb}
			}
		}
	})
	// Vertical pass + composite back into linear then sRGB.
	parallelRows(h, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			for x := range w {
				var sr, sg, sb float64
				for k := -rad; k <= rad; k++ {
					sy := min(max(y+k, 0), h-1)
					kw := kernel[k+rad]
					p := tmp[sy*w+x]
					sr += p[0] * kw
					sg += p[1] * kw
					sb += p[2] * kw
				}
				idx := y*w + x
				buf[idx] = [3]float64{
					linearToSRGBF64(lin[idx][0] + sr*intensity),
					linearToSRGBF64(lin[idx][1] + sg*intensity),
					linearToSRGBF64(lin[idx][2] + sb*intensity),
				}
			}
		}
	})
}

// parallelRows splits the rows 0 to h among the processors, calls fn for each share and returns when all are done.
func parallelRows(h int, fn func(y0, y1 int)) {
	n := min(h, runtime.GOMAXPROCS(0))
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { fn(i*h/n, (i+1)*h/n) })
	}
	wg.Wait()
}

func sampleBilinearChannel(src [][3]float64, w, h int, fx, fy float64, ch int) float64 {
	fx = math.Max(0, math.Min(float64(w-1), fx))
	fy = math.Max(0, math.Min(float64(h-1), fy))
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	x1 := min(x0+1, w-1)
	y1 := min(y0+1, h-1)
	dx := fx - float64(x0)
	dy := fy - float64(y0)

	v00 := src[y0*w+x0][ch]
	v10 := src[y0*w+x1][ch]
	v01 := src[y1*w+x0][ch]
	v11 := src[y1*w+x1][ch]
	top := v00*(1-dx) + v10*dx
	bot := v01*(1-dx) + v11*dx
	return top*(1-dy) + bot*dy
}

// applyChromaticAberration shifts R outward and B inward radially up to amountPx at the corners.
func applyChromaticAberration(buf [][3]float64, w, h int, amountPx float64) {
	if w < 2 || h < 2 {
		return
	}
	src := make([][3]float64, len(buf))
	copy(src, buf)
	cx := float64(w-1) * 0.5
	cy := float64(h-1) * 0.5
	halfDiag := math.Hypot(cx, cy)
	if halfDiag <= 1e-6 {
		return
	}
	for y := range h {
		for x := range w {
			dx := (float64(x) - cx) / halfDiag * amountPx
			dy := (float64(y) - cy) / halfDiag * amountPx
			idx := y*w + x
			buf[idx][0] = sampleBilinearChannel(src, w, h, float64(x)+dx, float64(y)+dy, 0)
			buf[idx][1] = src[idx][1]
			buf[idx][2] = sampleBilinearChannel(src, w, h, float64(x)-dx, float64(y)-dy, 2)
		}
	}
}

// applyColorBalance implements Blender's Compositor Color Balance (Lift/Gain) and Rec.709 saturation.
// Neutral lift and gain are (1,1,1); neutral saturation is 1.0.
func applyColorBalance(buf [][3]float64, lift, gain [3]float64, sat float64) {
	for i, c := range buf {
		r := (((c[0] - 1.0) * (2.0 - lift[0])) + 1.0) * gain[0]
		g := (((c[1] - 1.0) * (2.0 - lift[1])) + 1.0) * gain[1]
		b := (((c[2] - 1.0) * (2.0 - lift[2])) + 1.0) * gain[2]
		r, g, b = Clamp01f64(r), Clamp01f64(g), Clamp01f64(b)
		if sat != 1.0 {
			r, g, b = applySaturationRGB(r, g, b, sat)
		}
		buf[i] = [3]float64{r, g, b}
	}
}

// applyVignette smoothly darkens pixels toward the frame edges and corners.
func applyVignette(buf [][3]float64, w, h int, amount float64) {
	cx := float64(w-1) * 0.5
	cy := float64(h-1) * 0.5
	rx := math.Max(1.0, cx)
	ry := math.Max(1.0, cy)
	for y := range h {
		ny := (float64(y) - cy) / ry
		for x := range w {
			nx := (float64(x) - cx) / rx
			dist := math.Sqrt(nx*nx + ny*ny)
			t := Clamp01f64((dist - 0.45) / (math.Sqrt2 - 0.45))
			smooth := t * t * (3.0 - 2.0*t)
			factor := 1.0 - amount*smooth
			idx := y*w + x
			buf[idx][0] *= factor
			buf[idx][1] *= factor
			buf[idx][2] *= factor
		}
	}
}

// applySharpen applies a 3x3 Gaussian unsharp mask to buf.
func applySharpen(buf [][3]float64, w, h int, amount float64) {
	if w < 2 || h < 2 {
		return
	}
	src := make([][3]float64, len(buf))
	copy(src, buf)
	for y := range h {
		y0 := max(y-1, 0)
		y2 := min(y+1, h-1)
		for x := range w {
			x0 := max(x-1, 0)
			x2 := min(x+1, w-1)
			idx := y*w + x
			orig := src[idx]
			for ch := range 3 {
				blur := (src[y0*w+x0][ch] + 2*src[y0*w+x][ch] + src[y0*w+x2][ch] +
					2*src[y*w+x0][ch] + 4*orig[ch] + 2*src[y*w+x2][ch] +
					src[y2*w+x0][ch] + 2*src[y2*w+x][ch] + src[y2*w+x2][ch]) / 16.0
				buf[idx][ch] = Clamp01f64(orig[ch] + amount*(orig[ch]-blur))
			}
		}
	}
}
