// Package parallax builds 2D parallax background layer sets for side-scrollers: depth bands, perspective-correct scroll factors, atmospheric haze, horizontally wrapping layers, slicing a painted backdrop by a depth image, the scrolling preview strip and the manifest and engine setup files. It imports only the standard library; kiln parallax renders the scene bands itself and hands the images here.
//
// Images are premultiplied *image.RGBA throughout, so crossfades, haze and compositing are plain linear blends of the stored values.
package parallax

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
)

// Band spacing modes.
const (
	// SpacingInverse spaces band edges evenly in inverse depth, so neighbouring layers differ by equal steps of scroll factor.
	SpacingInverse = "inverse"
	// SpacingLinear spaces band edges evenly in depth.
	SpacingLinear = "linear"
)

// Band is a range of camera distances [Near, Far).
type Band struct {
	Near, Far float64
}

// Bands splits [near, far] into n bands, nearest first. Inverse spacing needs near > 0.
func Bands(near, far float64, n int, spacing string) ([]Band, error) {
	if n < 1 {
		return nil, fmt.Errorf("parallax: need at least one band, got %d", n)
	}
	if !(far > near) || math.IsInf(far, 0) || math.IsNaN(near) {
		return nil, fmt.Errorf("parallax: depth range [%g, %g] is empty", near, far)
	}
	edges := make([]float64, n+1)
	switch spacing {
	case SpacingLinear:
		for i := range edges {
			edges[i] = near + (far-near)*float64(i)/float64(n)
		}
	case SpacingInverse:
		if near <= 0 {
			return nil, fmt.Errorf("parallax: inverse spacing needs a near depth above 0, got %g", near)
		}
		in, ifar := 1/near, 1/far
		for i := range edges {
			edges[i] = 1 / (in + (ifar-in)*float64(i)/float64(n))
		}
	default:
		return nil, fmt.Errorf("parallax: unknown spacing %q (want inverse or linear)", spacing)
	}
	edges[0], edges[n] = near, far
	return BandsFromEdges(edges)
}

// BandsFromEdges turns strictly increasing edges into len(edges)-1 bands.
func BandsFromEdges(edges []float64) ([]Band, error) {
	if len(edges) < 2 {
		return nil, fmt.Errorf("parallax: need at least two band edges, got %d", len(edges))
	}
	out := make([]Band, len(edges)-1)
	for i := range out {
		if !(edges[i+1] > edges[i]) {
			return nil, fmt.Errorf("parallax: band edges must increase, got %g then %g", edges[i], edges[i+1])
		}
		out[i] = Band{Near: edges[i], Far: edges[i+1]}
	}
	return out, nil
}

// BandIndex returns the band d falls in, clamping depths outside the bands to the first or last.
func BandIndex(bands []Band, d float64) int {
	for i, b := range bands {
		if d < b.Far {
			return i
		}
	}
	return len(bands) - 1
}

// HarmonicMean is the depth whose scroll factor is the band's average when its content is spread evenly in depth: (far-near)/ln(far/near). Scroll speed goes as 1/depth, so averaging 1/depth, not depth, keeps the layer moving with its content.
func (b Band) HarmonicMean() float64 {
	if b.Near <= 0 || b.Far <= b.Near {
		return (b.Near + b.Far) / 2
	}
	return (b.Far - b.Near) / math.Log(b.Far/b.Near)
}

// ScrollFactor is how far a layer at depth moves on screen for a pinhole camera panning parallel to it, relative to the gameplay plane at planeDepth: planeDepth/depth. 1 moves with the plane, 0 stays put, above 1 is foreground.
func ScrollFactor(planeDepth, depth float64) float64 {
	if depth <= 0 {
		return 0
	}
	return planeDepth / depth
}

// HazeAmount is the atmospheric tint at normalized depth t in [0, 1]: Beer-Lambert extinction 1-(1-max)^t, scaled so the nearest layer (t=0) gets none and the farthest (t=1) gets max.
func HazeAmount(max, t float64) float64 {
	if max <= 0 || t <= 0 {
		return 0
	}
	if max >= 1 {
		return 1
	}
	return 1 - math.Pow(1-max, min(t, 1))
}

// ApplyHaze blends every covered pixel of img toward col by amount, keeping its alpha.
func ApplyHaze(img *image.RGBA, col color.RGBA, amount float64) {
	if amount <= 0 {
		return
	}
	amount = min(amount, 1)
	keep := 1 - amount
	for i := 0; i+3 < len(img.Pix); i += 4 {
		a := float64(img.Pix[i+3])
		if a == 0 {
			continue
		}
		for c, v := range [3]uint8{col.R, col.G, col.B} {
			img.Pix[i+c] = clampByte(float64(img.Pix[i+c])*keep + float64(v)*a/255*amount)
		}
	}
}

// CrossfadeWrap makes img wrap horizontally by folding its last overlap columns onto its first: the result is overlap columns narrower, and its column x < overlap fades from source column x+width (at x=0) to source column x (at x=overlap). Column 0 is then source column width and the last column is source column width-1, neighbours in the source, so the tile continues across the seam. The fade is a raised cosine on premultiplied pixels, so coverage fades with colour. The image must be wider than 2*overlap.
func CrossfadeWrap(img *image.RGBA, overlap int) (*image.RGBA, error) {
	b := img.Bounds()
	srcW, h := b.Dx(), b.Dy()
	if overlap < 1 {
		return nil, fmt.Errorf("parallax: wrap overlap must be at least 1 pixel, got %d", overlap)
	}
	if srcW <= 2*overlap {
		return nil, fmt.Errorf("parallax: image %d wide is too narrow for a %d pixel wrap overlap", srcW, overlap)
	}
	w := srcW - overlap
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		srow := img.Pix[(y)*img.Stride:]
		drow := out.Pix[y*out.Stride:]
		copy(drow[:w*4], srow[:w*4])
		for x := range overlap {
			t := 0.5 - 0.5*math.Cos(math.Pi*(float64(x)+0.5)/float64(overlap))
			if x == 0 {
				t = 0
			}
			for c := range 4 {
				head := float64(srow[x*4+c])
				tail := float64(srow[(x+w)*4+c])
				drow[x*4+c] = clampByte(tail*(1-t) + head*t)
			}
		}
	}
	return out, nil
}

// SeamError is the mean absolute difference, in [0, 1], between the premultiplied first and last columns: what a wrapped tile shows across its seam.
func SeamError(img *image.RGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 1 {
		return 0
	}
	sum := 0.0
	for y := range h {
		row := img.Pix[y*img.Stride:]
		for c := range 4 {
			sum += math.Abs(float64(row[c]) - float64(row[(w-1)*4+c]))
		}
	}
	return sum / float64(h*4*255)
}

// Coverage is the mean alpha of img in [0, 1].
func Coverage(img *image.RGBA) float64 {
	n := len(img.Pix) / 4
	if n == 0 {
		return 0
	}
	sum := 0
	for i := 3; i < len(img.Pix); i += 4 {
		sum += int(img.Pix[i])
	}
	return float64(sum) / float64(n*255)
}

// DepthImage is a per-pixel camera distance, +Inf where nothing is.
type DepthImage struct {
	W, H  int
	Depth []float64
}

// SliceResult is one layer cut from a backdrop.
type SliceResult struct {
	Image *image.RGBA
	// MeanDepth is the coverage-weighted harmonic mean of the depths of the pixels the band owns, or the band's HarmonicMean when it owns none.
	MeanDepth float64
	// Owned is how many pixels the band owns before bleeding.
	Owned int
}

// Slice cuts src into one layer per band by depth. Each layer keeps the pixels whose depth falls in its band; every layer but the nearest then bleeds its colours up to bleed pixels into the pixels nearer layers own, so the gaps a nearer layer uncovers while scrolling show plausible colour instead of a hole. The farthest layer bleeds without limit and ends opaque wherever the backdrop was. depth must be src's size.
func Slice(src *image.RGBA, depth DepthImage, bands []Band, bleed int) ([]SliceResult, error) {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if depth.W != w || depth.H != h || len(depth.Depth) != w*h {
		return nil, fmt.Errorf("parallax: depth image is %dx%d, backdrop %dx%d", depth.W, depth.H, w, h)
	}
	owner := make([]int, w*h)
	for i, d := range depth.Depth {
		if src.Pix[(i/w)*src.Stride+(i%w)*4+3] == 0 || math.IsInf(d, 1) || math.IsNaN(d) {
			owner[i] = -1
			continue
		}
		owner[i] = BandIndex(bands, d)
	}
	out := make([]SliceResult, len(bands))
	for k := range bands {
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		filled := make([]bool, w*h)
		inv, wsum := 0.0, 0.0
		for i, o := range owner {
			if o != k {
				continue
			}
			so := (i/w)*src.Stride + (i%w)*4
			copy(img.Pix[i*4:i*4+4], src.Pix[so:so+4])
			filled[i] = true
			out[k].Owned++
			a := float64(src.Pix[so+3]) / 255
			inv += a / depth.Depth[i]
			wsum += a
		}
		if wsum > 0 {
			out[k].MeanDepth = wsum / inv
		} else {
			out[k].MeanDepth = bands[k].HarmonicMean()
		}
		if k > 0 && out[k].Owned > 0 {
			limit := bleed
			if k == len(bands)-1 {
				limit = w + h
			}
			bleedInto(img, filled, owner, k, limit)
		}
		out[k].Image = img
	}
	return out, nil
}

// bleedInto grows img's filled pixels one ring at a time, limit rings, into pixels a nearer band owns, each new pixel the average of its filled 4-neighbours from earlier rings.
func bleedInto(img *image.RGBA, filled []bool, owner []int, k, limit int) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	var front []int
	for i, f := range filled {
		if !f && owner[i] >= 0 && owner[i] < k && hasFilledNeighbour(filled, w, h, i) {
			front = append(front, i)
		}
	}
	for ring := 0; ring < limit && len(front) > 0; ring++ {
		vals := make([][4]uint8, len(front))
		for j, i := range front {
			var sum [4]int
			n := 0
			x, y := i%w, i/w
			for _, nb := range [4][2]int{{x - 1, y}, {x + 1, y}, {x, y - 1}, {x, y + 1}} {
				if nb[0] < 0 || nb[0] >= w || nb[1] < 0 || nb[1] >= h || !filled[nb[1]*w+nb[0]] {
					continue
				}
				p := img.Pix[(nb[1]*w+nb[0])*4:]
				for c := range 4 {
					sum[c] += int(p[c])
				}
				n++
			}
			for c := range 4 {
				vals[j][c] = uint8((sum[c] + n/2) / n)
			}
		}
		for j, i := range front {
			copy(img.Pix[i*4:i*4+4], vals[j][:])
			filled[i] = true
		}
		var next []int
		for _, i := range front {
			x, y := i%w, i/w
			for _, nb := range [4][2]int{{x - 1, y}, {x + 1, y}, {x, y - 1}, {x, y + 1}} {
				if nb[0] < 0 || nb[0] >= w || nb[1] < 0 || nb[1] >= h {
					continue
				}
				ni := nb[1]*w + nb[0]
				if !filled[ni] && owner[ni] >= 0 && owner[ni] < k {
					next = append(next, ni)
				}
			}
		}
		slices.Sort(next)
		front = slices.Compact(next)
	}
}

func hasFilledNeighbour(filled []bool, w, h, i int) bool {
	x, y := i%w, i/w
	return (x > 0 && filled[i-1]) || (x+1 < w && filled[i+1]) || (y > 0 && filled[i-w]) || (y+1 < h && filled[i+w])
}

// PreviewOptions shapes the scrolling preview strip.
type PreviewOptions struct {
	// Steps is how many camera positions are stacked top to bottom.
	Steps int
	// Travel is how far, in pixels of the gameplay plane, the camera pans from the first frame to the last.
	Travel int
	// Background fills each frame behind the farthest layer.
	Background color.RGBA
	// Marker, when its alpha is not 0, draws a 1-pixel vertical line fixed to the gameplay plane, so the strip shows which layers move slower or faster than it.
	Marker color.RGBA
	// Gap is the number of background rows between frames.
	Gap int
}

// Preview composites layers (nearest first, all the same size) far to near at each camera position, shifting layer i by -camX*factors[i] and wrapping it when tiled, and stacks the frames into one image.
func Preview(layers []*image.RGBA, factors []float64, tiled bool, opts PreviewOptions) (*image.RGBA, error) {
	if len(layers) == 0 || len(layers) != len(factors) {
		return nil, fmt.Errorf("parallax: preview needs one factor per layer, got %d layers and %d factors", len(layers), len(factors))
	}
	steps := max(opts.Steps, 1)
	w, h := layers[0].Rect.Dx(), layers[0].Rect.Dy()
	for _, l := range layers {
		if l.Rect.Dx() != w || l.Rect.Dy() != h {
			return nil, fmt.Errorf("parallax: preview layers differ in size")
		}
	}
	gap := max(opts.Gap, 0)
	out := image.NewRGBA(image.Rect(0, 0, w, steps*h+(steps-1)*gap))
	bg := opts.Background
	for i := 0; i < len(out.Pix); i += 4 {
		out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = bg.R, bg.G, bg.B, bg.A
	}
	for s := range steps {
		camX := 0.0
		if steps > 1 {
			camX = float64(opts.Travel) * float64(s) / float64(steps-1)
		}
		y0 := s * (h + gap)
		for li := len(layers) - 1; li >= 0; li-- {
			shift := int(math.Round(camX * factors[li]))
			compositeShifted(out, y0, layers[li], shift, tiled)
		}
		if opts.Marker.A != 0 {
			mx := int(math.Round(float64(w)/2 - camX))
			if tiled || (mx >= 0 && mx < w) {
				mx = ((mx % w) + w) % w
				for y := range h {
					o := (y0+y)*out.Stride + mx*4
					out.Pix[o], out.Pix[o+1], out.Pix[o+2], out.Pix[o+3] = opts.Marker.R, opts.Marker.G, opts.Marker.B, 255
				}
			}
		}
	}
	return out, nil
}

// compositeShifted draws layer over dst's rows from y0 with every layer pixel moved shift pixels left.
func compositeShifted(dst *image.RGBA, y0 int, layer *image.RGBA, shift int, wrap bool) {
	w, h := layer.Rect.Dx(), layer.Rect.Dy()
	for y := range h {
		drow := dst.Pix[(y0+y)*dst.Stride:]
		srow := layer.Pix[y*layer.Stride:]
		for x := range w {
			sx := x + shift
			if wrap {
				sx = ((sx % w) + w) % w
			} else if sx < 0 || sx >= w {
				continue
			}
			s := srow[sx*4 : sx*4+4]
			if s[3] == 0 {
				continue
			}
			d := drow[x*4 : x*4+4]
			inv := 255 - int(s[3])
			for c := range 4 {
				d[c] = uint8(int(s[c]) + (int(d[c])*inv+127)/255)
			}
		}
	}
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}
