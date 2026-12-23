package legacytex

// ImageBuffer is an image as Blender's image buffer holds it, rows bottom to top: Float RGBA values as stored (Blender treats float buffers as premultiplied), or straight RGBA Bytes.
type ImageBuffer struct {
	Width, Height int
	Float         []float32
	Bytes         []uint8
	AlphaIgnore   bool // the image's alpha mode is None
	// Tiles holds every tile of a tiled (UDIM) image by number, nil for one whose picture cannot be read; the buffer itself is its first tile's. Nil for an image of one picture.
	Tiles map[int]*ImageBuffer
}

// tile returns the tile of a tiled image an Image texture samples at the mapped coordinates fx, fy and the coordinates within it, as Blender 5.2's Displace modifier was observed to pick it: the tile of the square the coordinates lie in, numbered 1001 + u + 10v, with them moved into it; the first tile, unmoved, when the image has no such tile; and tile 1001 itself, which may be missing, for the unit square. A nil buffer samples as zero.
func (b *ImageBuffer) tile(fx, fy float32) (*ImageBuffer, float32, float32) {
	u, v := int(floorf(fx)), int(floorf(fy))
	if u == 0 && v == 0 {
		return b.Tiles[1001], fx, fy
	}
	if u >= 0 && u < 10 && v >= 0 {
		if t, ok := b.Tiles[1001+u+10*v]; ok {
			return t, fx - float32(u), fy - float32(v)
		}
	}
	return b, fx, fy
}

// pixel returns a pixel premultiplied, as Blender's ibuf_get_color does.
func (b *ImageBuffer) pixel(x, y int) [4]float32 {
	o := 4 * (y*b.Width + x)
	if b.Float != nil {
		return [4]float32{b.Float[o], b.Float[o+1], b.Float[o+2], b.Float[o+3]}
	}
	c := [4]float32{float32(b.Bytes[o]) * (1.0 / 255), float32(b.Bytes[o+1]) * (1.0 / 255), float32(b.Bytes[o+2]) * (1.0 / 255), float32(b.Bytes[o+3]) * (1.0 / 255)}
	c[0] *= c[3]
	c[1] *= c[3]
	c[2] *= c[3]
	return c
}

// Extension is how an Image texture extends past its image, numbered as Blender stores it (Tex.extend).
type Extension int

// The extensions.
const (
	Extend   Extension = 1
	Clip     Extension = 2
	Repeat   Extension = 3
	ClipCube Extension = 4
	Checker  Extension = 5
)

// ImageSampling are the Image texture's settings.
type ImageSampling struct {
	Interpolation   bool // use_interpolation: box-filter FilterSize pixels instead of taking the nearest
	FilterSize      float32
	Extension       Extension
	Repeat          [2]int  // repeat_x, repeat_y, with Repeat extension
	Mirror          [2]bool // use_mirror_x, use_mirror_y
	CheckerOdd      bool
	CheckerEven     bool
	CheckerDistance float32
	Crop            [4]float32 // crop_min_x, crop_min_y, crop_max_x, crop_max_y
	UseAlpha        bool
	CalcAlpha       bool // use_calculate_alpha: alpha from the brightest channel
	InvertAlpha     bool
}

// image samples the Image texture at p: Blender's flat 2D mapping of [-1, 1] onto the image, repeat and crop, then nearest or box-filtered sampling.
func (t *Texture) image(x, y, z float32, r *Result) {
	r.HasColor = true
	fx, fy := (x+1)/2, (y+1)/2
	if t.Extension == Repeat {
		fx = t.repeatAxis(fx, 0)
		fy = t.repeatAxis(fy, 1)
	}
	if c := t.Crop; c[0] != 0 || c[2] != 1 {
		fx = c[0] + float32(fx*(c[2]-c[0]))
	}
	if c := t.Crop; c[1] != 0 || c[3] != 1 {
		fy = c[1] + float32(fy*(c[3]-c[1]))
	}
	ib := t.Image
	if ib != nil && ib.Tiles != nil {
		ib, fx, fy = ib.tile(fx, fy)
	}
	if ib == nil || ib.Width == 0 || ib.Height == 0 {
		return
	}
	if t.FlipAxis {
		fx, fy = fy, fx
	}
	if t.Extension == Checker {
		xs, ys := int32(floorf(fx)), int32(floorf(fy))
		fx -= float32(xs)
		fy -= float32(ys)
		odd := (xs+ys)&1 != 0
		if !t.CheckerOdd && !odd || !t.CheckerEven && odd {
			return
		}
		if t.CheckerDistance < 1 {
			fx = (fx-0.5)/(1-t.CheckerDistance) + 0.5
			fy = (fy-0.5)/(1-t.CheckerDistance) + 0.5
		}
	}
	w, h := int32(ib.Width), int32(ib.Height)
	xi, yi := int32(floorf(float32(fx*float32(w)))), int32(floorf(float32(fy*float32(h))))
	px, py := xi, yi
	switch t.Extension {
	case ClipCube:
		if px < 0 || py < 0 || px >= w || py >= h || z < -1 || z > 1 {
			return
		}
	case Clip, Checker:
		if px < 0 || py < 0 || px >= w || py >= h {
			return
		}
	case Extend:
		px = min(max(px, 0), w-1)
		py = min(max(py, 0), h-1)
	default:
		if px %= w; px < 0 {
			px += w
		}
		if py %= h; py < 0 {
			py += h
		}
	}
	talpha := t.UseAlpha && !ib.AlphaIgnore && !t.CalcAlpha
	if t.Interpolation {
		filterx := float32(0.5*t.FilterSize) / float32(w)
		filtery := float32(0.5*t.FilterSize) / float32(h)
		fx -= float32(xi-px) / float32(w)
		fy -= float32(yi-py) / float32(h)
		r.RGBA = boxSample(ib, fx-filterx, fy-filtery, fx+filterx, fy+filtery, talpha, t.Extension == Repeat, t.Extension == Extend)
	} else {
		r.RGBA = ib.pixel(int(px), int(py))
	}
	switch {
	case talpha:
		r.Intensity = r.RGBA[3]
	case t.CalcAlpha:
		r.Intensity = max(r.RGBA[0], r.RGBA[1], r.RGBA[2])
		r.RGBA[3] = r.Intensity
	default:
		r.RGBA[3] = 1
	}
	if t.InvertAlpha {
		r.RGBA[3] = 1 - r.RGBA[3]
	}
	if a := r.RGBA[3]; a != 1 && a > 1e-4 && !t.CalcAlpha {
		inv := 1 / a
		r.RGBA[0] *= inv
		r.RGBA[1] *= inv
		r.RGBA[2] *= inv
	}
	t.briContRGB(r)
}

// repeatAxis scales a mapped coordinate by the axis' repeat count, wraps it into [0, 1] and mirrors odd repeats.
func (t *Texture) repeatAxis(f float32, axis int) float32 {
	n := t.Repeat[axis]
	if n <= 1 {
		return f
	}
	f = float32(f * float32(n))
	orig := f
	if f > 1 {
		f -= float32(int32(f))
	} else if f < 0 {
		f += float32(1 - int32(f))
	}
	if t.Mirror[axis] && int32(floorf(orig))&1 != 0 {
		f = 1 - f
	}
	return f
}

type rect struct{ xmin, xmax, ymin, ymax float32 }

// boxSample averages the image over a box given in [0, 1] image units, weighting edge pixels by coverage, as Blender's boxsample: clipped (fading by the clipped share), clamped with extend, or split across the border with repeat.
func boxSample(ib *ImageBuffer, minx, miny, maxx, maxy float32, talpha, repeat, extend bool) [4]float32 {
	w, h := float32(ib.Width), float32(ib.Height)
	stack := []rect{{float32(minx * w), float32(maxx * w), float32(miny * h), float32(maxy * h)}}
	alphaclip := float32(1)
	if extend {
		stack[0].xmin = clampf(stack[0].xmin, 0, w-1)
		stack[0].xmax = clampf(stack[0].xmax, 0, w-1)
	} else if repeat {
		stack = clipSwap(stack, 0, w, true)
	} else {
		alphaclip = clipAxis(&stack[0].xmin, &stack[0].xmax, 0, w)
		if alphaclip <= 0 {
			return [4]float32{}
		}
	}
	if extend {
		stack[0].ymin = clampf(stack[0].ymin, 0, h-1)
		stack[0].ymax = clampf(stack[0].ymax, 0, h-1)
	} else if repeat {
		stack = clipSwap(stack, 0, h, false)
	} else {
		alphaclip *= clipAxis(&stack[0].ymin, &stack[0].ymax, 0, h)
		if alphaclip <= 0 {
			return [4]float32{}
		}
	}
	var out [4]float32
	if len(stack) > 1 {
		tot := float32(0)
		for _, rf := range stack {
			c := boxSampleClip(ib, rf)
			opp := float32((rf.xmax - rf.xmin) * (rf.ymax - rf.ymin))
			tot += opp
			for i := range out {
				out[i] += float32(opp * c[i])
			}
		}
		if tot != 0 {
			for i := range out {
				out[i] /= tot
			}
		}
	} else {
		out = boxSampleClip(ib, stack[0])
	}
	if !talpha {
		out[3] = 1
	}
	if alphaclip != 1 {
		for i := range out {
			out[i] *= alphaclip
		}
	}
	return out
}

func clampf(v, lo, hi float32) float32 { return min(max(v, lo), hi) }

// clipAxis clips [lo, hi] of a box to [a, b] and returns the share of its size kept.
func clipAxis(lo, hi *float32, a, b float32) float32 {
	size := *hi - *lo
	*lo = max(*lo, a)
	*hi = min(*hi, b)
	if *lo > *hi {
		*lo = *hi
		return 0
	}
	if size != 0 {
		return (*hi - *lo) / size
	}
	return 1
}

// clipSwap wraps boxes overlapping [a, b] on one axis into it, splitting a box that crosses an edge in two.
func clipSwap(stack []rect, a, b float32, xAxis bool) []rect {
	n := len(stack)
	for i := 0; i < n; i++ {
		rf := &stack[i]
		lo, hi := &rf.ymin, &rf.ymax
		if xAxis {
			lo, hi = &rf.xmin, &rf.xmax
		}
		var nr rect
		split := false
		if *lo < a {
			if *hi < a {
				*lo += b - a
				*hi += b - a
			} else {
				if *hi > b {
					*hi = b
				}
				nr, split = *rf, true
				nlo, nhi := *lo+(b-a), b
				setAxis(&nr, xAxis, nlo, nhi)
				*lo = a
			}
		} else if *hi > b {
			if *lo > b {
				*lo -= b - a
				*hi -= b - a
			} else {
				if *lo < a {
					*lo = a
				}
				nr, split = *rf, true
				nlo, nhi := a, *hi-(b-a)
				setAxis(&nr, xAxis, nlo, nhi)
				*hi = b
			}
		}
		if split {
			if lo, hi := axis(nr, xAxis); lo != hi {
				stack = append(stack, nr)
			}
		}
	}
	return stack
}

func setAxis(r *rect, xAxis bool, lo, hi float32) {
	if xAxis {
		r.xmin, r.xmax = lo, hi
	} else {
		r.ymin, r.ymax = lo, hi
	}
}

func axis(r rect, xAxis bool) (float32, float32) {
	if xAxis {
		return r.xmin, r.xmax
	}
	return r.ymin, r.ymax
}

// boxSampleClip averages the pixels a clipped box in pixel units covers, weighting partly covered edge pixels.
func boxSampleClip(ib *ImageBuffer, rf rect) [4]float32 {
	startx, endx := int(floorf(rf.xmin)), int(floorf(rf.xmax))
	starty, endy := int(floorf(rf.ymin)), int(floorf(rf.ymax))
	startx, starty = max(startx, 0), max(starty, 0)
	endx, endy = min(endx, ib.Width-1), min(endy, ib.Height-1)
	if starty == endy && startx == endx {
		return ib.pixel(startx, starty)
	}
	var out [4]float32
	div := float32(0)
	for y := starty; y <= endy; y++ {
		muly := float32(1)
		if starty != endy {
			if y == starty {
				muly = 1 - (rf.ymin - float32(y))
			}
			if y == endy {
				muly = rf.ymax - float32(y)
			}
		}
		for x := startx; x <= endx; x++ {
			mulx := muly
			if startx != endx {
				if x == startx {
					mulx *= 1 - (rf.xmin - float32(x))
				}
				if x == endx {
					mulx *= rf.xmax - float32(x)
				}
			}
			c := ib.pixel(x, y)
			for i := range out {
				out[i] += float32(c[i] * mulx)
			}
			div += mulx
		}
	}
	if div != 0 {
		div = 1 / div
		for i := range out {
			out[i] *= div
		}
	} else {
		out = [4]float32{}
	}
	return out
}
