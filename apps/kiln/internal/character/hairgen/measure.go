// Package hairgen builds a character's hair from its concept's front and back views as anime hair clumps: it reads the hair's silhouette and the tips along its lower edge, lays a shell over the head template's scalp sized to that silhouette, cuts the shell into one swept, tapered clump per tip with a darker cap under them, and hangs a spring chain down each clump. It works in world space, metres with Y up and the character facing +Z, and knows nothing of scenes: the scene package hands it the scalp and the body and wires its meshes and joints into the model.
package hairgen

import (
	"errors"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"image"
	"math"
	"slices"
)

// RGB is an sRGB colour, each channel 0 to 1.
type RGB = [3]float64

// Frame maps a front view's pixels to world X and Y: X = A[0]*px + A[1]*py + A[2], Y = A[3]*px + A[4]*py + A[5].
type Frame struct{ A [6]float64 }

// World is pixel (x, y)'s world X and Y.
func (f Frame) World(x, y float64) (float64, float64) {
	return f.A[0]*x + f.A[1]*y + f.A[2], f.A[3]*x + f.A[4]*y + f.A[5]
}

// Pixel is world (X, Y)'s pixel.
func (f Frame) Pixel(X, Y float64) (float64, float64) {
	a, b, c, d := f.A[0], f.A[1], f.A[3], f.A[4]
	det := a*d - b*c
	x, y := X-f.A[2], Y-f.A[5]
	return (d*x - b*y) / det, (a*y - c*x) / det
}

// Scale is the metres a pixel spans.
func (f Frame) Scale() float64 { return math.Sqrt(math.Abs(f.A[0]*f.A[4] - f.A[1]*f.A[3])) }

// view is one concept view's pixels and what measure read off them.
type view struct {
	w, h int
	px   []RGB
	// sil is the figure, hair its hair.
	sil, hair []bool
	// top, bottom, cx are the figure's top and bottom rows and its centre column.
	top, bottom, cx float64
}

func newView(img image.Image) *view {
	b := img.Bounds()
	v := &view{w: b.Dx(), h: b.Dy(), px: make([]RGB, b.Dx()*b.Dy())}
	for y := range v.h {
		for x := range v.w {
			cr, cg, cb, ca := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			if ca == 0 {
				v.px[y*v.w+x] = RGB{1, 1, 1}
				continue
			}
			// Over white, the concept sheets' backdrop.
			a := float64(ca) / 0xffff
			f := func(c uint32) float64 { return float64(c)/0xffff + (1 - a) }
			v.px[y*v.w+x] = RGB{f(cr), f(cg), f(cb)}
		}
	}
	mask, _ := mediacore.KeyMask(img, b, mediacore.KeyAuto, nil, mediacore.ReferenceBackgroundTolerance)
	mediacore.DropSmallParts(mask, 0.05)
	v.sil = mask.Bits
	x0, x1, y0, y1 := v.w, -1, v.h, -1
	for i, on := range v.sil {
		if on {
			x, y := i%v.w, i/v.w
			x0, x1, y0, y1 = min(x0, x), max(x1, x), min(y0, y), max(y1, y)
		}
	}
	v.top, v.bottom, v.cx = float64(y0), float64(y1+1), float64(x0+x1+1)/2
	return v
}

// hsv is c's hue in degrees, saturation and value.
func hsv(c RGB) (h, s, val float64) {
	mx, mn := max(c[0], c[1], c[2]), min(c[0], c[1], c[2])
	val = mx
	if mx <= 0 {
		return 0, 0, 0
	}
	s = (mx - mn) / mx
	d := mx - mn
	if d <= 1e-9 {
		return 0, s, val
	}
	switch mx {
	case c[0]:
		h = 60 * math.Mod((c[1]-c[2])/d, 6)
	case c[1]:
		h = 60 * ((c[2]-c[0])/d + 2)
	default:
		h = 60 * ((c[0]-c[1])/d + 4)
	}
	if h < 0 {
		h += 360
	}
	return h, s, val
}

// skinLike is a warm, light colour: skin, lips, blush.
func skinLike(c RGB) bool { return c[0]-c[2] > 0.03 && c[0] > 0.6 }

// hairLike is a colour of the hair the views share with no other part near the head: a cool tone, from near white to deep blue, but not the brighter, greener teal of a collar or ribbon.
func hairLike(c RGB, collar RGB) bool {
	if skinLike(c) {
		return false
	}
	h, s, val := hsv(c)
	if s < 0.04 && val > 0.93 {
		return false // the backdrop and white cloth
	}
	if c[2] < c[0]+0.02 {
		return false
	}
	if h < 170 || h > 235 {
		return false
	}
	if collar != (RGB{}) {
		ch, cs, cv := hsv(collar)
		if math.Abs(h-ch) < 6 && math.Abs(s-cs) < 0.09 && math.Abs(val-cv) < 0.1 {
			return false
		}
	}
	return true
}

// errNoHair is measure's error for a view without a hair silhouette above its shoulders.
var errNoHair = errors.New("hairgen: no hair in the view's head band")

// readHair fills v.hair with the hair over the head band, rows top to bottom: the hair-coloured pixels joined to the crown, holes in them closed, and the band below the head cut where the hair meets cloth of a near colour, which collar is.
func (v *view) readHair(bottom float64, collar RGB) error {
	w, h := v.w, v.h
	cand := make([]bool, w*h)
	yb := min(int(bottom), h)
	for y := int(v.top); y < yb; y++ {
		for x := range w {
			i := y*w + x
			cand[i] = v.sil[i] && hairLike(v.px[i], collar)
		}
	}
	// The hair is the parts reaching the top of the figure, where nothing but hair is.
	reach := int(v.top) + int(0.04*(v.bottom-v.top))
	lab, sizes := label(w, h, cand)
	keep := make([]bool, len(sizes))
	for y := int(v.top); y <= reach && y < h; y++ {
		for x := range w {
			if l := lab[y*w+x]; l > 0 {
				keep[l] = true
			}
		}
	}
	any := false
	for i, l := range lab {
		cand[i] = l > 0 && keep[l]
		any = any || cand[i]
	}
	if !any {
		return errNoHair
	}
	// Close the holes the hair's lights and the eyes' lashes leave in it: every background part it encloses smaller than a lock.
	inv := make([]bool, w*h)
	for i := range inv {
		inv[i] = !cand[i]
	}
	lab, sizes = label(w, h, inv)
	border := make([]bool, len(sizes))
	for x := range w {
		border[lab[x]], border[lab[(h-1)*w+x]] = true, true
	}
	for y := range h {
		border[lab[y*w]], border[lab[y*w+w-1]] = true, true
	}
	maxHole := int(math.Pow(0.03*(v.bottom-v.top), 2))
	for i, l := range lab {
		if l > 0 && !border[l] && sizes[l] < maxHole && v.sil[i] && !skinLike(v.px[i]) {
			cand[i] = true
		}
	}
	v.hair = cand
	return nil
}

// label numbers the 4-connected parts of set from 1, returning each pixel's part, 0 off it, and each part's size by its number.
func label(w, h int, set []bool) ([]int32, []int) {
	lab := make([]int32, w*h)
	sizes := []int{0}
	var stack []int
	for start, on := range set {
		if !on || lab[start] != 0 {
			continue
		}
		n := int32(len(sizes))
		sizes = append(sizes, 0)
		lab[start] = n
		stack = append(stack[:0], start)
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			sizes[n]++
			x, y := i%w, i/w
			for _, j := range [4]int{i - 1, i + 1, i - w, i + w} {
				switch {
				case j == i-1 && x == 0, j == i+1 && x == w-1, j < 0, j >= w*h:
					continue
				}
				_ = y
				if set[j] && lab[j] == 0 {
					lab[j] = n
					stack = append(stack, j)
				}
			}
		}
	}
	return lab, sizes
}

// collarColor is the commonest saturated colour across the back view's shoulders, from rows y0 to y1, the cloth the hair falls on, such as a collar, or zero when there is none: hair of its hue and saturation is that cloth.
func (v *view) collarColor(y0, y1 float64) RGB {
	var hist [360]int
	var all []RGB
	for y := max(int(y0), 0); y < min(int(y1), v.h); y++ {
		for x := range v.w {
			i := y*v.w + x
			c := v.px[i]
			if h, s, _ := hsv(c); v.sil[i] && s > 0.3 && !skinLike(c) {
				hist[int(h)%360]++
				all = append(all, c)
			}
		}
	}
	best, bn := 0, 0
	for h := range 360 {
		n := 0
		for d := -3; d <= 3; d++ {
			n += hist[(h+d+360)%360]
		}
		if n > bn {
			best, bn = h, n
		}
	}
	var cs []RGB
	for _, c := range all {
		if h, _, _ := hsv(c); math.Abs(math.Mod(h-float64(best)+540, 360)-180) <= 3 {
			cs = append(cs, c)
		}
	}
	if len(cs) < 200 {
		return RGB{}
	}
	return medianRGB(cs)
}

func medianRGB(cs []RGB) RGB {
	var out RGB
	ch := make([]float64, len(cs))
	for k := range 3 {
		for i, c := range cs {
			ch[i] = c[k]
		}
		slices.Sort(ch)
		out[k] = ch[len(ch)/2]
	}
	return out
}

// hairMid is the median, over rows y0 to y1, of the middle of the hair's extent across each row.
func (v *view) hairMid(y0, y1 float64) (float64, bool) {
	var mids []float64
	for j := max(int(y0), 0); j < min(int(y1), v.h); j++ {
		lo, hi := -1, -1
		for i := range v.w {
			if v.hair[j*v.w+i] {
				if lo < 0 {
					lo = i
				}
				hi = i
			}
		}
		if lo >= 0 {
			mids = append(mids, float64(lo+hi+1)/2)
		}
	}
	if len(mids) == 0 {
		return 0, false
	}
	slices.Sort(mids)
	return mids[len(mids)/2], true
}
