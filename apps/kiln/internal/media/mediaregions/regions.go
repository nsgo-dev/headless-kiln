// Package mediaregions compares two pictures of one subject, a concept and a flat-lit model, by their regions of colour: which are missing, which are extra, which have the wrong colour and which end in the wrong place.
package mediaregions

import (
	"cmp"
	"math"
	"slices"
)

// Image is a picture with sRGB colours in rows from the top, of which only the pixels in Mask belong to the subject.
type Image struct {
	W, H int
	RGB  [][3]uint8
	Mask []bool
}

// Kinds of finding.
const (
	// Missing is a region of the reference that the model does not have, and Extra one of the model that the reference does not have.
	Missing = "missing"
	Extra   = "extra"
	// Color is a region both have in another colour.
	Color = "color"
	// Edge is a region both have that ends elsewhere, and Moved one that lies elsewhere as a whole.
	Edge  = "edge"
	Moved = "moved"
	// Shape is a region that fills the same bounds in another form.
	Shape = "shape"
)

// Box bounds a region in pixel edges, leaving out the outermost hundredth on every side.
type Box struct{ X0, Y0, X1, Y1 float64 }

// Finding is one region that differs.
type Finding struct {
	Kind string
	// Ref and Model are the mean colours of the region in the reference and in the model; of a missing or extra one, what the other picture shows there.
	Ref, Model [3]uint8
	// RefBox bounds it in the reference and ModelBox in the model; of a missing or extra one both are where it is.
	RefBox, ModelBox Box
	// Pixels is how many pixels show another colour because of it, and Places how many regions share the finding.
	Pixels, Places int
	// X and Y are a pixel well inside what differs, where the model has a surface, and ModelX and ModelY one inside the model's own region, or the same pixel for a missing or extra one.
	X, Y, ModelX, ModelY int
}

// Result is a comparison.
type Result struct {
	// Colored is false for a reference without colours of its own, a silhouette or a line drawing, about which nothing else is said.
	Colored bool
	// Agree is the share of the pixels both subjects cover whose colours agree.
	Agree    float64
	Findings []Finding
	// Differs marks the pixels that show another colour.
	Differs []bool
}

const (
	// lightness is how much a difference in lightness counts beside one in hue and chroma: concepts are shaded and the model is not.
	lightness = 0.35
	// apart is the distance, in OKLab with lightness scaled, from which two colours are different regions.
	apart = 0.06
	// maxColors caps the palette.
	maxColors = 20
	// smallest is the least share of the subject a finding covers.
	smallest = 0.004
	// slack is how far, as a share of the subject's longer side, an edge may lie off before it is reported.
	slack = 0.015
)

type lab [3]float64

func (a lab) dist(b lab) float64 {
	return math.Sqrt((a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2]))
}

var linear = func() (t [256]float64) {
	for i := range t {
		c := float64(i) / 255
		if c <= 0.04045 {
			t[i] = c / 12.92
		} else {
			t[i] = math.Pow((c+0.055)/1.055, 2.4)
		}
	}
	return t
}()

// oklab is the OKLab colour of an sRGB one.
func oklab(c [3]uint8) lab {
	r, g, b := linear[c[0]], linear[c[1]], linear[c[2]]
	l := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	s := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	return lab{
		0.2104542553*l + 0.7936177850*m - 0.0040720468*s,
		1.9779984951*l - 2.4285922050*m + 0.4505937099*s,
		0.0259040371*l + 0.7827717662*m - 0.8086757660*s,
	}
}

// weigh turns an OKLab colour into one that shade hardly changes: less light on a surface scales all three components alike, so hue and chroma count as shares of the lightness.
func weigh(c lab) lab {
	l := max(c[0], 0.3)
	return lab{c[0] * lightness, 0.7 * c[1] / l, 0.7 * c[2] / l}
}

// Colored reports whether img has colours of its own. A silhouette has one colour, whichever it is, and a line drawing no hue and at most ink and paper.
func Colored(img Image) bool {
	area, chroma := 0, 0.0
	px := make([]lab, len(img.Mask))
	for i := range px {
		if img.Mask[i] {
			px[i] = weigh(oklab(img.RGB[i]))
			area++
			chroma += math.Hypot(px[i][1], px[i][2])
		}
	}
	if area == 0 {
		return false
	}
	palette := paletteOf(px, img.Mask, nil, nil)
	used := make([]int, len(palette))
	for _, l := range labels(px, img.Mask, img.W, palette) {
		if l >= 0 {
			used[l]++
		}
	}
	shades := 0
	for _, n := range used {
		if n > area/50 {
			shades++
		}
	}
	return shades > 2 || shades > 1 && chroma/float64(area) > 0.012
}

// Compare finds the regions of colour in which model differs from ref. The two have one size and show the subject at one scale and place.
func Compare(ref, model Image) Result {
	n := ref.W * ref.H
	res := Result{Differs: make([]bool, n)}
	if !Colored(ref) {
		return res
	}
	res.Colored = true
	area, box := 0, Box{X0: math.Inf(1), Y0: math.Inf(1), X1: math.Inf(-1), Y1: math.Inf(-1)}
	a, b := make([]lab, n), make([]lab, n)
	for i := range n {
		if ref.Mask[i] {
			a[i] = weigh(oklab(ref.RGB[i]))
			area++
			x, y := float64(i%ref.W), float64(i/ref.W)
			box = Box{min(box.X0, x), min(box.Y0, y), max(box.X1, x+1), max(box.Y1, y+1)}
		}
		if model.Mask[i] {
			b[i] = weigh(oklab(model.RGB[i]))
		}
	}
	// Overall brighter or darker painting is no difference of the model's.
	var off []float64
	for i := range n {
		if ref.Mask[i] && model.Mask[i] {
			off = append(off, a[i][0]-b[i][0])
		}
	}
	if len(off) == 0 {
		return res
	}
	slices.Sort(off)
	shift := max(-0.12*lightness, min(0.12*lightness, off[len(off)/2]))
	for i := range n {
		b[i][0] += shift
	}
	palette := paletteOf(a, ref.Mask, b, model.Mask)
	la, lb := labels(a, ref.Mask, ref.W, palette), labels(b, model.Mask, ref.W, palette)
	size := max(box.X1-box.X0, box.Y1-box.Y0)
	c := &comparison{w: ref.W, h: ref.H, a: a, b: b, ref: ref, model: model, least: max(12, int(smallest*float64(area))), slack: max(2, slack*size), reach: 0.3 * size, differs: res.Differs, told: make([]bool, n)}
	inner := erode(ref.Mask, model.Mask, ref.W, max(1, int(size/200)))
	both, agree := 0, 0
	for i := range n {
		if !ref.Mask[i] || !model.Mask[i] {
			continue
		}
		both++
		if la[i] == lb[i] || a[i].dist(b[i]) < apart {
			agree++
		} else {
			res.Differs[i] = inner[i]
		}
	}
	res.Agree = float64(agree) / float64(both)
	c.match(la, lb)
	slices.SortStableFunc(c.found, func(x, y Finding) int {
		return cmp.Or(cmp.Compare(y.Pixels, x.Pixels), cmp.Compare(x.RefBox.Y0, y.RefBox.Y0), cmp.Compare(x.RefBox.X0, y.RefBox.X0))
	})
	res.Findings = c.found
	return res
}

// paletteOf picks the colours that tell regions apart: the commonest first, each at least apart from those before it, then moved to the middle of the pixels nearest to them.
func paletteOf(a []lab, ma []bool, b []lab, mb []bool) []lab {
	const step = 0.015
	type bin struct {
		key [3]int
		sum lab
		n   float64
	}
	bins := map[[3]int]*bin{}
	count := func(px []lab, mask []bool) {
		total := 0
		for _, m := range mask {
			if m {
				total++
			}
		}
		for i, p := range px {
			if !mask[i] {
				continue
			}
			k := [3]int{int(math.Floor(p[0] / step)), int(math.Floor(p[1] / step)), int(math.Floor(p[2] / step))}
			e := bins[k]
			if e == nil {
				e = &bin{key: k}
				bins[k] = e
			}
			w := 1 / float64(total)
			for j := range 3 {
				e.sum[j] += p[j] * w
			}
			e.n += w
		}
	}
	count(a, ma)
	count(b, mb)
	order := make([]*bin, 0, len(bins))
	for _, e := range bins {
		order = append(order, e)
	}
	slices.SortFunc(order, func(x, y *bin) int {
		return cmp.Or(cmp.Compare(y.n, x.n), slices.Compare(x.key[:], y.key[:]))
	})
	mean := func(e *bin) lab { return lab{e.sum[0] / e.n, e.sum[1] / e.n, e.sum[2] / e.n} }
	var out []lab
	for _, e := range order {
		if len(out) == maxColors || e.n < 5e-4 {
			break
		}
		c := mean(e)
		if !slices.ContainsFunc(out, func(o lab) bool { return o.dist(c) < apart }) {
			out = append(out, c)
		}
	}
	for range 4 {
		sum, n := make([]lab, len(out)), make([]float64, len(out))
		for _, e := range order {
			k := nearest(out, mean(e))
			for j := range 3 {
				sum[k][j] += e.sum[j]
			}
			n[k] += e.n
		}
		for k := range out {
			if n[k] > 0 {
				out[k] = lab{sum[k][0] / n[k], sum[k][1] / n[k], sum[k][2] / n[k]}
			}
		}
	}
	// Moving can bring two together, such as the lit and the shaded side of one cloth.
	for i := 0; i < len(out); i++ {
		for j := len(out) - 1; j > i; j-- {
			if out[i].dist(out[j]) < apart*0.8 {
				out = slices.Delete(out, j, j+1)
			}
		}
	}
	return out
}

func nearest(palette []lab, c lab) int {
	best, d := 0, math.Inf(1)
	for k, p := range palette {
		if e := p.dist(c); e < d {
			best, d = k, e
		}
	}
	return best
}

// labels gives every pixel of the subject its palette colour, then twice the commonest one around it, which wipes out lines and specks. A pixel outside is -1.
func labels(px []lab, mask []bool, w int, palette []lab) []int {
	out := make([]int, len(px))
	for i := range px {
		out[i] = -1
		if mask[i] {
			out[i] = nearest(palette, px[i])
		}
	}
	h := len(px) / w
	votes := make([]int, len(palette))
	for range 2 {
		from := slices.Clone(out)
		for y := range h {
			for x := range w {
				i := y*w + x
				if from[i] < 0 {
					continue
				}
				clear(votes)
				for dy := max(0, y-2); dy <= min(h-1, y+2); dy++ {
					for dx := max(0, x-2); dx <= min(w-1, x+2); dx++ {
						if l := from[dy*w+dx]; l >= 0 {
							votes[l]++
						}
					}
				}
				best := from[i]
				for l, v := range votes {
					if v > votes[best] {
						best = l
					}
				}
				out[i] = best
			}
		}
	}
	return out
}

// erode marks the pixels at least r inside both masks.
func erode(a, b []bool, w, r int) []bool {
	h := len(a) / w
	out := make([]bool, len(a))
	for i := range a {
		out[i] = a[i] && b[i]
	}
	for range r {
		from := slices.Clone(out)
		for y := range h {
			for x := range w {
				i := y*w + x
				out[i] = from[i] && x > 0 && x < w-1 && y > 0 && y < h-1 && from[i-1] && from[i+1] && from[i-w] && from[i+w]
			}
		}
	}
	return out
}
