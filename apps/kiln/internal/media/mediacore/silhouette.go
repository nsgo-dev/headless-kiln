package mediacore

import (
	"cmp"
	"image"
	"image/color"
	"math"
	"slices"
)

// Mask is a binary image: Bits[y*W+x] reports whether pixel (x, y) is foreground.
type Mask struct {
	W, H int
	Bits []bool
}

// NewMask returns an empty w x h mask.
func NewMask(w, h int) Mask { return Mask{W: w, H: h, Bits: make([]bool, w*h)} }

// Count is the number of foreground pixels.
func (m Mask) Count() int {
	n := 0
	for _, b := range m.Bits {
		if b {
			n++
		}
	}
	return n
}

// TouchesBorder reports whether a foreground pixel lies on the mask's outermost rows or columns.
func (m Mask) TouchesBorder() bool {
	for x := range m.W {
		if m.Bits[x] || m.Bits[(m.H-1)*m.W+x] {
			return true
		}
	}
	for y := range m.H {
		if m.Bits[y*m.W] || m.Bits[y*m.W+m.W-1] {
			return true
		}
	}
	return false
}

// Downsample shrinks m by the integer factor f: each f x f block of pixels becomes one, foreground when at least half the block is, the blocks past the right and bottom edges counting their missing pixels as background. The result is ceil(W/f) x ceil(H/f); f <= 1 returns m.
func (m Mask) Downsample(f int) Mask {
	if f <= 1 {
		return m
	}
	w, h := (m.W+f-1)/f, (m.H+f-1)/f
	out := NewMask(w, h)
	for by := range h {
		for bx := range w {
			n := 0
			for y := by * f; y < min(by*f+f, m.H); y++ {
				for x := bx * f; x < min(bx*f+f, m.W); x++ {
					if m.Bits[y*m.W+x] {
						n++
					}
				}
			}
			out.Bits[by*w+bx] = 2*n >= f*f
		}
	}
	return out
}

// ReferenceBackgroundTolerance is the largest channel difference from the background colour that a reference pixel without alpha may have and still be background.
const ReferenceBackgroundTolerance = 32

// ReferenceMask is the foreground of rect, a rectangle of img, as a mask of rect's size. When any pixel of rect is not opaque the foreground is the pixels with alpha of at least 128, and alpha reports true. Otherwise the background is what a 4-connected flood fill from rect's border reaches over pixels within ReferenceBackgroundTolerance of bg on every channel (the rectangle's top-left pixel when bg is nil), and everything else is foreground, so the inside of a closed outline counts as solid.
func ReferenceMask(img image.Image, rect image.Rectangle, bg *color.RGBA) (mask Mask, alpha bool) {
	return KeyMask(img, rect, KeyAuto, bg, ReferenceBackgroundTolerance)
}

// KeyMode is how KeyMask separates a subject from its background.
type KeyMode int

const (
	// KeyAuto keys by alpha when any pixel of the rectangle is not opaque, and by colour otherwise.
	KeyAuto KeyMode = iota
	// KeyAlpha keys by alpha: the foreground is the pixels with alpha of at least 128.
	KeyAlpha
	// KeyColor keys by colour, ignoring alpha.
	KeyColor
)

// KeyMask is ReferenceMask with the keying chosen by mode and the colour key's tolerance tol (0 to 255, the largest channel difference from bg a background pixel may have); alpha reports whether it keyed by alpha.
func KeyMask(img image.Image, rect image.Rectangle, mode KeyMode, bg *color.RGBA, tol int) (mask Mask, alpha bool) {
	w, h := rect.Dx(), rect.Dy()
	mask = NewMask(w, h)
	px := make([]color.NRGBA, w*h)
	for y := range h {
		for x := range w {
			c := color.NRGBAModel.Convert(img.At(rect.Min.X+x, rect.Min.Y+y)).(color.NRGBA)
			px[y*w+x] = c
			if c.A < 255 && mode == KeyAuto {
				alpha = true
			}
		}
	}
	if alpha || mode == KeyAlpha {
		for i, c := range px {
			mask.Bits[i] = c.A >= 128
		}
		return mask, true
	}
	ref := color.NRGBA{R: px[0].R, G: px[0].G, B: px[0].B, A: 255}
	if bg != nil {
		ref = color.NRGBA{R: bg.R, G: bg.G, B: bg.B, A: 255}
	}
	near := func(c color.NRGBA) bool {
		return absDiff8(c.R, ref.R) <= tol && absDiff8(c.G, ref.G) <= tol && absDiff8(c.B, ref.B) <= tol
	}
	background := make([]bool, w*h)
	var queue []int32
	push := func(i int) {
		if !background[i] && near(px[i]) {
			background[i] = true
			queue = append(queue, int32(i))
		}
	}
	for x := range w {
		push(x)
		push((h-1)*w + x)
	}
	for y := range h {
		push(y * w)
		push(y*w + w - 1)
	}
	for len(queue) > 0 {
		i := int(queue[0])
		queue = queue[1:]
		x, y := i%w, i/w
		if x > 0 {
			push(i - 1)
		}
		if x < w-1 {
			push(i + 1)
		}
		if y > 0 {
			push(i - w)
		}
		if y < h-1 {
			push(i + w)
		}
	}
	for i, b := range background {
		mask.Bits[i] = !b
	}
	return mask, false
}

// Parts labels the 8-connected parts of m: label[i] is the 1-based part of pixel i, 0 for background, and sizes[p-1] the pixel count of part p. Parts are numbered in the order of their first pixel, row by row from the top left.
func (m Mask) Parts() (label []int32, sizes []int) {
	label = make([]int32, len(m.Bits))
	var stack []int
	for start, b := range m.Bits {
		if !b || label[start] != 0 {
			continue
		}
		id := int32(len(sizes) + 1)
		n := 0
		label[start] = id
		stack = append(stack[:0], start)
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			n++
			x, y := i%m.W, i/m.W
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					nx, ny := x+dx, y+dy
					if nx < 0 || ny < 0 || nx >= m.W || ny >= m.H {
						continue
					}
					if j := ny*m.W + nx; m.Bits[j] && label[j] == 0 {
						label[j] = id
						stack = append(stack, j)
					}
				}
			}
		}
		sizes = append(sizes, n)
	}
	return label, sizes
}

// DropSmallParts clears every 8-connected part of m with fewer than frac of the largest part's pixels, such as a label's letters or specks beside a figure, and returns how many pixels it cleared.
func DropSmallParts(m Mask, frac float64) int {
	label, sizes := m.Parts()
	largest := 0
	for _, n := range sizes {
		largest = max(largest, n)
	}
	cleared := 0
	for i, l := range label {
		if l != 0 && float64(sizes[l-1]) < frac*float64(largest) {
			m.Bits[i] = false
			cleared++
		}
	}
	return cleared
}

// MaskEDT is the exact Euclidean distance, in pixels, from every pixel's centre to the centre of the nearest foreground pixel of mask (w x h): 0 on the foreground, +Inf everywhere when mask has none.
func MaskEDT(mask []bool, w, h int) []float64 {
	d2, _ := maskEDTSites(mask, w, h)
	out := make([]float64, len(d2))
	for i, v := range d2 {
		if v < 0 {
			out[i] = math.Inf(1)
		} else {
			out[i] = math.Sqrt(v)
		}
	}
	return out
}

// maskEDTSites is Felzenszwalb and Huttenlocher's exact squared Euclidean distance transform of mask, which also tracks each pixel's nearest foreground pixel: d2[i] is the squared distance (an integer, exact in float64) and site[i] the index of that pixel, both -1 when mask has no foreground. It runs one pass down every column and one along every row, each linear in its length.
func maskEDTSites(mask []bool, w, h int) (d2 []float64, site []int32) {
	n := w * h
	d2 = make([]float64, n)
	site = make([]int32, n)
	if !slices.Contains(mask, true) {
		for i := range d2 {
			d2[i], site[i] = -1, -1
		}
		return d2, site
	}
	// big is larger than any squared distance in the image, so a column without foreground never wins a row's envelope.
	big := float64((w+h)*(w+h)) + 1
	// Columns: the squared vertical distance to the nearest foreground pixel in the same column, and its row.
	col := make([]float64, n)
	colRow := make([]int32, n)
	f := make([]float64, max(w, h))
	dd := make([]float64, max(w, h))
	arg := make([]int, max(w, h))
	v := make([]int, max(w, h))
	z := make([]float64, max(w, h)+1)
	for x := range w {
		for y := range h {
			if mask[y*w+x] {
				f[y] = 0
			} else {
				f[y] = big
			}
		}
		envelope1D(f[:h], dd[:h], arg[:h], v, z)
		for y := range h {
			col[y*w+x], colRow[y*w+x] = dd[y], int32(arg[y])
		}
	}
	for y := range h {
		copy(f[:w], col[y*w:y*w+w])
		envelope1D(f[:w], dd[:w], arg[:w], v, z)
		for x := range w {
			sx := arg[x]
			d2[y*w+x] = dd[x]
			site[y*w+x] = colRow[y*w+sx]*int32(w) + int32(sx)
		}
	}
	return d2, site
}

// envelope1D is the one-dimensional squared distance transform of f: d[q] = min over p of (q-p)² + f[p], with arg[q] the p that attains it, by the lower envelope of the parabolas rooted at each p. v and z are scratch of at least len(f) and len(f)+1.
func envelope1D(f, d []float64, arg []int, v []int, z []float64) {
	n := len(f)
	k := 0
	v[0] = 0
	z[0], z[1] = math.Inf(-1), math.Inf(1)
	for q := 1; q < n; q++ {
		// z[0] is -Inf, so the search stops at k = 0 at the latest.
		s := envelopeCross(f, q, v[k])
		for s <= z[k] {
			k--
			s = envelopeCross(f, q, v[k])
		}
		k++
		v[k] = q
		z[k], z[k+1] = s, math.Inf(1)
	}
	k = 0
	for q := range n {
		for z[k+1] < float64(q) {
			k++
		}
		p := v[k]
		d[q] = float64((q-p)*(q-p)) + f[p]
		arg[q] = p
	}
}

// envelopeCross is the position where the parabolas rooted at q and at p, an earlier root, intersect.
func envelopeCross(f []float64, q, p int) float64 {
	return ((f[q] + float64(q*q)) - (f[p] + float64(p*p))) / float64(2*q-2*p)
}

// RegionMinDepth is the depth, in pixels, below which an over or under region is edge noise and is not listed; it still counts in the IoU and the areas.
const RegionMinDepth = 2

// Region kinds.
const (
	RegionOver  = "over"  // model where the reference has none
	RegionUnder = "under" // reference where the model has none
)

// MaskBox is the pixel-edge bounding box of a mask's foreground: columns [MinX, MaxX) and rows [MinY, MaxY).
type MaskBox struct {
	MinX, MinY, MaxX, MaxY int
}

// MaskRegion is one 8-connected region where the model and the reference disagree.
type MaskRegion struct {
	Kind   string
	Pixels int
	// Depth is the largest distance, in pixels, from a pixel of the region to the other mask: to the reference for an over region, to the model for an under one.
	Depth float64
	// Centroid is the mean of the region's pixel centres.
	Centroid [2]float64
	// Deepest is the pixel at Depth (the first in raster order on a tie), and Site the nearest pixel of the other mask to it.
	Deepest, Site image.Point
	// Attribution is the model pixel the region is attributed to: Deepest for an over region, Site (the nearest model pixel) for an under one.
	Attribution image.Point
	// Box is the region's bounding box, which orders regions of equal area.
	Box MaskBox
}

// MaskComparison is how a model mask matches a reference mask of the same size, in pixels.
type MaskComparison struct {
	W, H int
	// Model, Reference, Intersection and Union count pixels.
	Model, Reference, Intersection, Union int
	// IoU is Intersection/Union, 1 when both masks are empty.
	IoU float64
	// ModelBox and ReferenceBox are nil for an empty mask.
	ModelBox, ReferenceBox *MaskBox
	// ModelCentroid and ReferenceCentroid are the means of the pixel centres, zero for an empty mask.
	ModelCentroid, ReferenceCentroid [2]float64
	// Regions are the over and under regions at least RegionMinDepth deep; when either mask is empty there is no edge to measure depth from and none are listed. They are ordered largest first, then by their top row and left column, at most the limit CompareMasks was given; Omitted counts the rest.
	Regions []MaskRegion
	Omitted int
}

// CompareMasks compares model with ref, two masks of the same size, and lists at most maxRegions regions (all of them when maxRegions <= 0). Over regions are 8-connected components of model and not ref, under regions of ref and not model, each with its depth from an exact distance transform.
func CompareMasks(model, ref Mask, maxRegions int) *MaskComparison {
	w, h := model.W, model.H
	c := &MaskComparison{W: w, H: h}
	var msx, msy, rsx, rsy float64
	for y := range h {
		for x := range w {
			i := y*w + x
			m, r := model.Bits[i], ref.Bits[i]
			if m {
				c.Model++
				msx, msy = msx+float64(x)+0.5, msy+float64(y)+0.5
				c.ModelBox = growBox(c.ModelBox, x, y)
			}
			if r {
				c.Reference++
				rsx, rsy = rsx+float64(x)+0.5, rsy+float64(y)+0.5
				c.ReferenceBox = growBox(c.ReferenceBox, x, y)
			}
			if m && r {
				c.Intersection++
			}
			if m || r {
				c.Union++
			}
		}
	}
	c.IoU = 1
	if c.Union > 0 {
		c.IoU = float64(c.Intersection) / float64(c.Union)
	}
	if c.Model > 0 {
		c.ModelCentroid = [2]float64{msx / float64(c.Model), msy / float64(c.Model)}
	}
	if c.Reference > 0 {
		c.ReferenceCentroid = [2]float64{rsx / float64(c.Reference), rsy / float64(c.Reference)}
	}
	toRef, refSite := maskEDTSites(ref.Bits, w, h)
	toModel, modelSite := maskEDTSites(model.Bits, w, h)
	var regions []MaskRegion
	regions = appendRegions(regions, RegionOver, w, h, func(i int) bool { return model.Bits[i] && !ref.Bits[i] }, toRef, refSite)
	regions = appendRegions(regions, RegionUnder, w, h, func(i int) bool { return ref.Bits[i] && !model.Bits[i] }, toModel, modelSite)
	slices.SortStableFunc(regions, func(a, b MaskRegion) int {
		return cmp.Or(cmp.Compare(b.Pixels, a.Pixels), cmp.Compare(a.Box.MinY, b.Box.MinY), cmp.Compare(a.Box.MinX, b.Box.MinX), cmp.Compare(a.Kind, b.Kind))
	})
	if maxRegions > 0 && len(regions) > maxRegions {
		c.Omitted = len(regions) - maxRegions
		regions = regions[:maxRegions]
	}
	c.Regions = regions
	return c
}

func growBox(b *MaskBox, x, y int) *MaskBox {
	if b == nil {
		return &MaskBox{MinX: x, MinY: y, MaxX: x + 1, MaxY: y + 1}
	}
	b.MinX, b.MinY, b.MaxX, b.MaxY = min(b.MinX, x), min(b.MinY, y), max(b.MaxX, x+1), max(b.MaxY, y+1)
	return b
}

// appendRegions labels the 8-connected components of the pixels in reports, in raster order of their first pixel, and appends those at least RegionMinDepth deep, measured by d2 and site, the squared distance transform of the other mask. When the other mask is empty (site is -1 everywhere) no region has a depth and none is appended.
func appendRegions(out []MaskRegion, kind string, w, h int, in func(int) bool, d2 []float64, site []int32) []MaskRegion {
	if len(site) == 0 || site[0] < 0 {
		return out
	}
	seen := make([]bool, w*h)
	var stack []int32
	minD2 := float64(RegionMinDepth * RegionMinDepth)
	for start := range w * h {
		if seen[start] || !in(start) {
			continue
		}
		seen[start] = true
		stack = append(stack[:0], int32(start))
		r := MaskRegion{Kind: kind, Box: MaskBox{MinX: start % w, MinY: start / w, MaxX: start%w + 1, MaxY: start/w + 1}}
		deepest, deepD2 := start, -1.0
		var sx, sy float64
		for len(stack) > 0 {
			i := int(stack[len(stack)-1])
			stack = stack[:len(stack)-1]
			x, y := i%w, i/w
			r.Pixels++
			sx, sy = sx+float64(x)+0.5, sy+float64(y)+0.5
			r.Box = MaskBox{MinX: min(r.Box.MinX, x), MinY: min(r.Box.MinY, y), MaxX: max(r.Box.MaxX, x+1), MaxY: max(r.Box.MaxY, y+1)}
			if d := d2[i]; d > deepD2 || (d == deepD2 && i < deepest) {
				deepest, deepD2 = i, d
			}
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					nx, ny := x+dx, y+dy
					if nx < 0 || ny < 0 || nx >= w || ny >= h {
						continue
					}
					if j := ny*w + nx; !seen[j] && in(j) {
						seen[j] = true
						stack = append(stack, int32(j))
					}
				}
			}
		}
		r.Centroid = [2]float64{sx / float64(r.Pixels), sy / float64(r.Pixels)}
		if deepD2 < minD2 {
			continue
		}
		s := int(site[deepest])
		r.Depth = math.Sqrt(deepD2)
		r.Deepest, r.Site = image.Pt(deepest%w, deepest/w), image.Pt(s%w, s/w)
		r.Attribution = r.Deepest
		if kind == RegionUnder {
			r.Attribution = r.Site
		}
		out = append(out, r)
	}
	return out
}

// Overlay colours of DrawSilhouetteOverlay.
var (
	SilhouetteBoth    = color.RGBA{R: 0x8a, G: 0x8f, B: 0x98, A: 255}
	SilhouetteOver    = color.RGBA{R: 0xe5, G: 0x48, B: 0x4d, A: 255}
	SilhouetteUnder   = color.RGBA{R: 0x3e, G: 0x8e, B: 0xd0, A: 255}
	silhouetteOutline = color.RGBA{R: 0x1c, G: 0x20, B: 0x24, A: 255}
)

// DrawSilhouetteOverlay draws one comparison tile at rect's size: rect of the reference image in grey at 35% over white, the pixels in both masks grey, the model's overshoot red and its shortfall blue, a 1 px outline around the model, and each listed region's number (its index in c.Regions plus one) at its deepest pixel.
func DrawSilhouetteOverlay(ref image.Image, rect image.Rectangle, model, refMask Mask, c *MaskComparison) *image.RGBA {
	w, h := rect.Dx(), rect.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			n := color.NRGBAModel.Convert(ref.At(rect.Min.X+x, rect.Min.Y+y)).(color.NRGBA)
			grey := (299*int(n.R) + 587*int(n.G) + 114*int(n.B) + 500) / 1000
			// Composite over white by alpha, then show at 35% over white.
			grey = (grey*int(n.A) + 255*(255-int(n.A)) + 127) / 255
			v := uint8((35*grey + 65*255 + 50) / 100)
			i := y*w + x
			col := color.RGBA{R: v, G: v, B: v, A: 255}
			switch m, r := model.Bits[i], refMask.Bits[i]; {
			case m && r:
				col = SilhouetteBoth
			case m:
				col = SilhouetteOver
			case r:
				col = SilhouetteUnder
			}
			dst.SetRGBA(x, y, col)
		}
	}
	for y := range h {
		for x := range w {
			if !model.Bits[y*w+x] {
				continue
			}
			edge := x == 0 || y == 0 || x == w-1 || y == h-1 || !model.Bits[y*w+x-1] || !model.Bits[y*w+x+1] || !model.Bits[(y-1)*w+x] || !model.Bits[(y+1)*w+x]
			if edge {
				dst.SetRGBA(x, y, silhouetteOutline)
			}
		}
	}
	scale := 1
	if min(w, h) >= 240 {
		scale = 2
	}
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	for k, r := range c.Regions {
		sz := numberSize(k+1, scale)
		at := image.Pt(r.Deepest.X-sz.X/2, r.Deepest.Y-sz.Y/2)
		at.X = min(max(at.X, scale), w-sz.X-scale)
		at.Y = min(max(at.Y, scale), h-sz.Y-scale)
		fill(dst, image.Rect(at.X-scale, at.Y-scale, at.X+sz.X+scale, at.Y+sz.Y+scale), silhouetteOutline)
		drawNumber(dst, at, k+1, scale, white)
	}
	return dst
}
