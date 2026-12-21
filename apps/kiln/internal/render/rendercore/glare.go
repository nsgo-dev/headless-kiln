package rendercore

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"
)

// Glare kinds, after Blender's compositor Glare node: fog is a soft halo (Fog Glow), streaks draws straight rays through every bright pixel, starburst rays of two lengths, and ghosts mirrored lens flare copies of the highlights about the frame centre.
const (
	GlareFog       = "fog"
	GlareStreaks   = "streaks"
	GlareStarburst = "starburst"
	GlareGhosts    = "ghosts"
)

const (
	// DefaultGlareThreshold is the scene-linear Rec. 709 luminance above which a pixel glares: 1.0 is the brightest a display shows without tone mapping, so only HDR highlights glare by default.
	DefaultGlareThreshold = 1.0
	// DefaultGlareIntensity scales the glare light added to the image.
	DefaultGlareIntensity = 0.5
	// DefaultGlareSize is the glare radius, or the length of a streak, in output pixels.
	DefaultGlareSize = 16.0
	// MaxGlareIntensity is the largest glare intensity: it keeps the glare of the brightest 16-bit float pixel finite in float32, where a huge multiplier would overflow to Inf and fill the frame with NaN.
	MaxGlareIntensity = 1000.0
	// MaxGlareSize is the largest glare size in output pixels.
	MaxGlareSize = 256.0
	// DefaultGlareStreaks is the number of rays of -glare streaks, and half the number of -glare starburst.
	DefaultGlareStreaks = 4
	// MaxGlareStreaks is the largest number of streaks.
	MaxGlareStreaks = 16
)

// Glare configures the glare a Session adds to the linear HDR frame before tone mapping.
type Glare struct {
	// Kind is GlareFog, GlareStreaks, GlareStarburst or GlareGhosts.
	Kind string
	// Threshold is the scene-linear luminance a pixel must exceed to glare; only the excess glares, so a frame with no pixel above it is unchanged.
	Threshold float64
	// Intensity scales the glare light; 0 adds none.
	Intensity float64
	// Size is the fog radius, the streak length or the ghosts' blur radius in output pixels; it scales with supersampling.
	Size float64
	// Streaks is the number of rays of GlareStreaks, and of long and of short rays each of GlareStarburst.
	Streaks int
	// Angle rotates the first ray counterclockwise from the +X image axis, in degrees.
	Angle float64
}

// DefaultGlare returns the defaults of kind.
func DefaultGlare(kind string) Glare {
	return Glare{Kind: kind, Threshold: DefaultGlareThreshold, Intensity: DefaultGlareIntensity, Size: DefaultGlareSize, Streaks: DefaultGlareStreaks}
}

// Active reports whether g is set: a session with an active glare renders through its linear HDR target whatever its format.
func (g *Glare) Active() bool { return g != nil && g.Kind != "" }

// Validate checks g's kind and ranges.
func (g Glare) Validate() error {
	switch g.Kind {
	case GlareFog, GlareStreaks, GlareStarburst, GlareGhosts:
	default:
		return fmt.Errorf("glare %q must be %s, %s, %s or %s", g.Kind, GlareFog, GlareStreaks, GlareStarburst, GlareGhosts)
	}
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	switch {
	case !finite(g.Threshold) || g.Threshold < 0:
		return fmt.Errorf("glare threshold %v must be finite and non-negative", g.Threshold)
	case !finite(g.Intensity) || g.Intensity < 0 || g.Intensity > MaxGlareIntensity:
		return fmt.Errorf("glare intensity %v must be in [0, %g]", g.Intensity, MaxGlareIntensity)
	case !finite(g.Size) || g.Size <= 0 || g.Size > MaxGlareSize:
		return fmt.Errorf("glare size %v must be in (0, %g] pixels", g.Size, MaxGlareSize)
	case g.Streaks < 1 || g.Streaks > MaxGlareStreaks:
		return fmt.Errorf("glare streaks %d must be in 1..%d", g.Streaks, MaxGlareStreaks)
	case !finite(g.Angle):
		return errors.New("glare angle must be finite")
	}
	return nil
}

// ComputeGlare returns the glare light of the w x h scene-linear RGB image src (three float32 per pixel, row-major, top row first) as an image of the same layout, to be added to src before tone mapping. Only the luminance above g.Threshold glares, so a pixel at or below it contributes nothing, and a frame with none above it gets an all-zero glare. scale multiplies g.Size, for a frame rendered at a supersampled size. Every output pixel depends only on src, so the result is the same however many goroutines compute it.
func ComputeGlare(src []float32, w, h int, g Glare, scale float64) []float32 {
	n := w * h
	out := make([]float32, 3*n)
	if w <= 0 || h <= 0 || g.Intensity <= 0 || len(src) < 3*n {
		return out
	}
	bright := make([]float32, 3*n)
	found := false
	thr := g.Threshold
	for i := range n {
		r, gg, b := float64(src[3*i]), float64(src[3*i+1]), float64(src[3*i+2])
		lum := 0.2126*r + 0.7152*gg + 0.0722*b
		if lum <= thr || lum <= 0 {
			continue
		}
		s := (lum - thr) / lum
		bright[3*i], bright[3*i+1], bright[3*i+2] = float32(r*s), float32(gg*s), float32(b*s)
		found = true
	}
	if !found {
		return out
	}
	if scale <= 0 {
		scale = 1
	}
	size := g.Size * scale
	switch g.Kind {
	case GlareFog:
		glareGaussian(bright, out, w, h, size)
	case GlareStreaks:
		glareRays(bright, out, w, h, glareStreakRays(g.Streaks, g.Angle, size, false))
	case GlareStarburst:
		glareRays(bright, out, w, h, glareStreakRays(g.Streaks, g.Angle, size, true))
	case GlareGhosts:
		glareGhosts(bright, out, w, h, size)
	}
	k := float32(g.Intensity)
	for i := range out {
		out[i] *= k
	}
	return out
}

// glareRows runs fn over bands of the h rows on up to GOMAXPROCS goroutines.
func glareRows(h int, fn func(y0, y1 int)) {
	workers := min(runtime.GOMAXPROCS(0), h)
	if workers <= 1 || h < 32 {
		fn(0, h)
		return
	}
	band := (h + workers - 1) / workers
	var wg sync.WaitGroup
	for y0 := 0; y0 < h; y0 += band {
		wg.Add(1)
		go func(y0, y1 int) {
			defer wg.Done()
			fn(y0, y1)
		}(y0, min(y0+band, h))
	}
	wg.Wait()
}

// glareBounds returns the smallest rectangle [x0, x1] x [y0, y1] of the w x h image src holding every pixel that is not black; ok is false when every pixel is black.
func glareBounds(src []float32, w, h int) (x0, y0, x1, y1 int, ok bool) {
	x0, y0, x1, y1 = w, h, -1, -1
	for y := range h {
		row := y * w
		for x := range w {
			p := 3 * (row + x)
			if src[p] == 0 && src[p+1] == 0 && src[p+2] == 0 {
				continue
			}
			x0, x1 = min(x0, x), max(x1, x)
			y0, y1 = min(y0, y), max(y1, y)
		}
	}
	return x0, y0, x1, y1, x1 >= 0
}

// glareGaussian writes the separable Gaussian blur of src, radius size, into dst; pixels outside the frame are black, so light does not pile up along its edges. Both passes skip the terms that read only black pixels outside src's bright rectangle, which add nothing, so the cost follows the highlights rather than the frame.
func glareGaussian(src, dst []float32, w, h int, size float64) {
	bx0, by0, bx1, by1, ok := glareBounds(src, w, h)
	if !ok {
		clear(dst)
		return
	}
	kernel, rad := gaussianKernel1D(size)
	tmp := make([]float32, len(src))
	// The horizontal pass is non-zero only in the bright rows, within rad of the bright columns.
	cx0, cx1 := max(0, bx0-rad), min(w-1, bx1+rad)
	glareRows(h, func(y0, y1 int) {
		for y := max(y0, by0); y < min(y1, by1+1); y++ {
			row := y * w
			for x := cx0; x <= cx1; x++ {
				var r, g, b float64
				for k := max(-rad, bx0-x); k <= rad && x+k <= bx1; k++ {
					kw := kernel[k+rad]
					p := 3 * (row + x + k)
					r += float64(src[p]) * kw
					g += float64(src[p+1]) * kw
					b += float64(src[p+2]) * kw
				}
				o := 3 * (row + x)
				tmp[o], tmp[o+1], tmp[o+2] = float32(r), float32(g), float32(b)
			}
		}
	})
	clear(dst)
	glareRows(h, func(y0, y1 int) {
		for y := max(y0, by0-rad); y < min(y1, by1+rad+1); y++ {
			for x := cx0; x <= cx1; x++ {
				var r, g, b float64
				for k := max(-rad, by0-y); k <= rad && y+k <= by1; k++ {
					kw := kernel[k+rad]
					p := 3 * ((y+k)*w + x)
					r += float64(tmp[p]) * kw
					g += float64(tmp[p+1]) * kw
					b += float64(tmp[p+2]) * kw
				}
				o := 3 * (y*w + x)
				dst[o], dst[o+1], dst[o+2] = float32(r), float32(g), float32(b)
			}
		}
	})
}

// glareRay is one ray of a streak or star: unit direction (dx, dy) in image pixels (y down) and its weight at each step from 1 to len(weights).
type glareRay struct {
	dx, dy  float64
	weights []float64
}

// glareStreakRays returns count rays of length size spread evenly from angleDeg (counterclockwise from +X, y up), with exponentially falling weights; star adds count rays of half the length between them. The weights of all rays sum to 1, so a lone bright pixel spreads its excess light without adding to it.
func glareStreakRays(count int, angleDeg, size float64, star bool) []glareRay {
	total := count
	if star {
		total = 2 * count
	}
	rays := make([]glareRay, total)
	sum := 0.0
	for i := range total {
		length := size
		if star && i%2 == 1 {
			length = size / 2
		}
		steps := max(1, int(math.Ceil(length)))
		decay := max(0.5, length/3)
		theta := (angleDeg + float64(i)*360/float64(total)) * math.Pi / 180
		ws := make([]float64, steps)
		for t := range steps {
			ws[t] = math.Exp(-float64(t+1) / decay)
			sum += ws[t]
		}
		rays[i] = glareRay{dx: math.Cos(theta), dy: -math.Sin(theta), weights: ws}
	}
	for i := range rays {
		for t := range rays[i].weights {
			rays[i].weights[t] /= sum
		}
	}
	return rays
}

// glareRays writes into dst the light each ray of rays carries from src: a pixel p receives src at p - t*dir weighted by the ray's weight at step t, so every bright pixel shines along each ray's direction. Each ray only takes the steps whose sample can fall within src's bright rectangle, since the others read black and add nothing, so the cost follows the highlights rather than the frame.
func glareRays(src, dst []float32, w, h int, rays []glareRay) {
	clear(dst)
	bx0, by0, bx1, by1, ok := glareBounds(src, w, h)
	if !ok {
		return
	}
	// A bilinear sample reads a pixel up to one away; the extra pixel of margin keeps the step range conservative against rounding.
	const margin = 2
	lo := [2]float64{float64(bx0 - margin), float64(by0 - margin)}
	hi := [2]float64{float64(bx1 + margin), float64(by1 + margin)}
	maxLen := 0
	for _, ray := range rays {
		maxLen = max(maxLen, len(ray.weights))
	}
	glareRows(h, func(y0, y1 int) {
		for y := max(y0, by0-maxLen-margin); y < min(y1, by1+maxLen+margin+1); y++ {
			for x := max(0, bx0-maxLen-margin); x < min(w, bx1+maxLen+margin+1); x++ {
				var r, g, b float64
				for _, ray := range rays {
					// The sample at step d is p - d*dir; keep the d in [1, len] whose sample lies inside [lo, hi] on both axes.
					dLo, dHi := 1.0, float64(len(ray.weights))
					for axis, pd := range [2][2]float64{{float64(x), ray.dx}, {float64(y), ray.dy}} {
						p, dir := pd[0], pd[1]
						switch {
						case dir > 0:
							dLo = max(dLo, (p-hi[axis])/dir)
							dHi = min(dHi, (p-lo[axis])/dir)
						case dir < 0:
							dLo = max(dLo, (p-lo[axis])/dir)
							dHi = min(dHi, (p-hi[axis])/dir)
						case p < lo[axis] || p > hi[axis]:
							dHi = 0
						}
					}
					if dLo > dHi {
						continue
					}
					for t := int(math.Floor(dLo)) - 1; t < int(math.Ceil(dHi)) && t < len(ray.weights); t++ {
						if t < 0 {
							continue
						}
						wt := ray.weights[t]
						d := float64(t + 1)
						sr, sg, sb := glareSample(src, w, h, float64(x)-d*ray.dx, float64(y)-d*ray.dy)
						r += sr * wt
						g += sg * wt
						b += sb * wt
					}
				}
				o := 3 * (y*w + x)
				dst[o], dst[o+1], dst[o+2] = float32(r), float32(g), float32(b)
			}
		}
	})
}

// glareGhostTable lists each lens ghost's scale about the frame centre (negative mirrors it through the centre) and its tint.
var glareGhostTable = [...]struct {
	scale float64
	tint  [3]float64
}{
	{-1.0, [3]float64{1.0, 0.75, 0.5}},
	{-0.5, [3]float64{0.55, 0.8, 1.0}},
	{0.45, [3]float64{0.8, 1.0, 0.65}},
	{-1.6, [3]float64{1.0, 0.55, 0.85}},
	{0.8, [3]float64{0.65, 0.7, 1.0}},
}

// glareGhosts writes into dst blurred, tinted copies of src scaled about the frame centre by each entry of glareGhostTable, a quarter of size as their blur radius.
func glareGhosts(src, dst []float32, w, h int, size float64) {
	blurred := make([]float32, len(src))
	glareGaussian(src, blurred, w, h, max(1, size/4))
	cx, cy := float64(w-1)/2, float64(h-1)/2
	weight := 1.0 / float64(len(glareGhostTable))
	glareRows(h, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			for x := range w {
				var r, g, b float64
				for _, gh := range glareGhostTable {
					sx := cx + (float64(x)-cx)/gh.scale
					sy := cy + (float64(y)-cy)/gh.scale
					sr, sg, sb := glareSample(blurred, w, h, sx, sy)
					r += sr * gh.tint[0] * weight
					g += sg * gh.tint[1] * weight
					b += sb * gh.tint[2] * weight
				}
				o := 3 * (y*w + x)
				dst[o], dst[o+1], dst[o+2] = float32(r), float32(g), float32(b)
			}
		}
	})
}

// glareSample reads src bilinearly at (fx, fy), black outside the frame.
func glareSample(src []float32, w, h int, fx, fy float64) (float64, float64, float64) {
	if fx <= -1 || fy <= -1 || fx >= float64(w) || fy >= float64(h) {
		return 0, 0, 0
	}
	x0, y0 := int(math.Floor(fx)), int(math.Floor(fy))
	tx, ty := fx-float64(x0), fy-float64(y0)
	var r, g, b float64
	for _, c := range [4]struct {
		x, y int
		w    float64
	}{{x0, y0, (1 - tx) * (1 - ty)}, {x0 + 1, y0, tx * (1 - ty)}, {x0, y0 + 1, (1 - tx) * ty}, {x0 + 1, y0 + 1, tx * ty}} {
		if c.w == 0 || c.x < 0 || c.y < 0 || c.x >= w || c.y >= h {
			continue
		}
		p := 3 * (c.y*w + c.x)
		r += float64(src[p]) * c.w
		g += float64(src[p+1]) * c.w
		b += float64(src[p+2]) * c.w
	}
	return r, g, b
}
