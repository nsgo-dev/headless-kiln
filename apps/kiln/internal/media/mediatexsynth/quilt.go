// Package mediatexsynth grows textures from a sample for kiln texsynth: image quilting (Efros and Freeman 2001) into a tile that wraps on both axes, with companion maps cut along the same seams, and the Gaussianized texture, inverse histogram lookup table and shaders of histogram-preserving stochastic tiling (Heitz and Neyret 2018; Deliot and Heitz 2019).
package mediatexsynth

import (
	"fmt"
	"image"
	"math"
	"math/rand/v2"
	"runtime"
	"sync"
)

// Quilting limits.
const (
	QuiltMinSample   = 8
	QuiltMaxSize     = 8192
	QuiltMinPatch    = 4
	QuiltMaxPatch    = 512
	QuiltMaxSearch   = 1 << 20
	QuiltDefaultTol  = 0.1
	QuiltDefaultSeed = 1
	// QuiltDefaultSearch caps the source positions compared for each patch; more are spread over a coarser grid.
	QuiltDefaultSearch = 4096
)

// QuiltOptions configures Quilt. Zero Width, Height, Patch, Overlap and Search take their defaults: twice the sample's size, a quarter of its shorter side (8 to 64), a sixth of the patch (at least 2) and QuiltDefaultSearch.
type QuiltOptions struct {
	Width, Height int
	Patch         int
	Overlap       int
	// Tolerance picks uniformly among the source positions whose overlap error is within (1 + Tolerance) of the best one.
	Tolerance float64
	Seed      uint64
	Search    int
}

// QuiltReport describes a quilted tile. The seam errors are mean absolute RGB differences in [0, 1] between neighbouring pixels: across the tile's wrap edges, between all other neighbours, and across the sample's own wrap edges, which is how badly the sample tiles as it is.
type QuiltReport struct {
	Width               int     `json:"width"`
	Height              int     `json:"height"`
	SampleWidth         int     `json:"sampleWidth"`
	SampleHeight        int     `json:"sampleHeight"`
	Patch               int     `json:"patch"`
	Overlap             int     `json:"overlap"`
	Tolerance           float64 `json:"tolerance"`
	Seed                uint64  `json:"seed"`
	Search              int     `json:"search"`
	Columns             int     `json:"columns"`
	Rows                int     `json:"rows"`
	WrapSeamError       float64 `json:"wrapSeamError"`
	InteriorSeamError   float64 `json:"interiorSeamError"`
	SampleWrapSeamError float64 `json:"sampleWrapSeamError"`
}

// Placement is where one patch of a quilt came from: the output pixels [X, X+W) x [Y, Y+H), wrapping, start at sample pixel (SX, SY). Pixels inside the footprint but outside the patch's seams keep earlier patches.
type Placement struct {
	X, Y, W, H, SX, SY int
}

// QuiltResult is a quilted tile, its companion maps in the order given, and where its patches came from.
type QuiltResult struct {
	Image      image.Image
	Companions []image.Image
	Placements []Placement
	Report     QuiltReport
}

// ResolveQuiltOptions fills o's defaults for a sample of sw x sh pixels and checks the result.
func ResolveQuiltOptions(o QuiltOptions, sw, sh int) (QuiltOptions, error) {
	if sw < QuiltMinSample || sh < QuiltMinSample {
		return o, fmt.Errorf("media: texsynth sample must be at least %dx%d, got %dx%d", QuiltMinSample, QuiltMinSample, sw, sh)
	}
	if o.Width == 0 {
		o.Width = min(2*sw, QuiltMaxSize)
	}
	if o.Height == 0 {
		o.Height = min(2*sh, QuiltMaxSize)
	}
	if o.Patch == 0 {
		o.Patch = min(max(min(sw, sh)/4, 8), 64)
	}
	if o.Overlap == 0 {
		o.Overlap = max(o.Patch/6, 2)
	}
	if o.Search == 0 {
		o.Search = QuiltDefaultSearch
	}
	switch {
	case o.Width < 1 || o.Width > QuiltMaxSize || o.Height < 1 || o.Height > QuiltMaxSize:
		return o, fmt.Errorf("media: texsynth output must be 1 to %d pixels on each side, got %dx%d", QuiltMaxSize, o.Width, o.Height)
	case o.Patch < QuiltMinPatch || o.Patch > QuiltMaxPatch:
		return o, fmt.Errorf("media: texsynth patch must be %d to %d pixels, got %d", QuiltMinPatch, QuiltMaxPatch, o.Patch)
	case o.Patch > min(sw, sh):
		return o, fmt.Errorf("media: texsynth patch %d is larger than the %dx%d sample", o.Patch, sw, sh)
	case o.Overlap < 1 || 3*o.Overlap > o.Patch:
		return o, fmt.Errorf("media: texsynth overlap must be 1 to a third of the patch (%d), got %d", o.Patch/3, o.Overlap)
	case math.IsNaN(o.Tolerance) || math.IsInf(o.Tolerance, 0) || o.Tolerance < 0:
		return o, fmt.Errorf("media: texsynth tolerance must be at least 0, got %v", o.Tolerance)
	case o.Search < 1 || o.Search > QuiltMaxSearch:
		return o, fmt.Errorf("media: texsynth search must be 1 to %d, got %d", QuiltMaxSearch, o.Search)
	}
	for _, n := range []int{o.Width, o.Height} {
		if cells := quiltCells(n, o.Patch, o.Overlap); n/cells <= o.Overlap {
			return o, fmt.Errorf("media: texsynth output side %d is too small for patch %d and overlap %d: each of its %d patches must step more than the overlap", n, o.Patch, o.Overlap, cells)
		}
	}
	return o, nil
}

// quiltCells is the number of patches along an output side of n pixels: enough that none is wider than patch, and at least two so the wrap seam joins two different patches.
func quiltCells(n, patch, overlap int) int {
	step := patch - overlap
	return max((n+step-1)/step, 2)
}

// quiltSplits returns the starts of cells patches spread over n pixels, and n.
func quiltSplits(n, cells int) []int {
	s := make([]int, cells+1)
	for i := range s {
		s[i] = i * n / cells
	}
	return s
}

// Quilt synthesizes a Width x Height tile from sample that wraps on both axes. Patches are placed in rows, each one chosen among the sample's positions by its squared error over the pixels already placed under it, including those across the tile's right and bottom edges for the last column and row, and cut into them along minimum-error seams. Every companion, which must be the sample's size, gets the same patches and seams.
func Quilt(sample image.Image, companions []image.Image, o QuiltOptions) (QuiltResult, error) {
	src := toPixels(sample)
	o, err := ResolveQuiltOptions(o, src.w, src.h)
	if err != nil {
		return QuiltResult{}, err
	}
	comps := make([]pixels, len(companions))
	for k, c := range companions {
		comps[k] = toPixels(c)
		if comps[k].w != src.w || comps[k].h != src.h {
			return QuiltResult{}, fmt.Errorf("media: texsynth companion %d is %dx%d, not the sample's %dx%d", k+1, comps[k].w, comps[k].h, src.w, src.h)
		}
	}

	q := quilter{src: src, o: o, rng: rand.New(rand.NewPCG(o.Seed, 0x9e3779b97f4a7c15))}
	q.rgb = make([]int32, src.w*src.h*3)
	for i := range src.w * src.h {
		q.rgb[3*i], q.rgb[3*i+1], q.rgb[3*i+2] = int32(src.pix[4*i]), int32(src.pix[4*i+1]), int32(src.pix[4*i+2])
	}
	q.out = newPixels(o.Width, o.Height, src.deep)
	q.comps = make([]pixels, len(comps))
	for k, c := range comps {
		q.comps[k] = newPixels(o.Width, o.Height, c.deep)
	}
	q.compSrc = comps
	q.filled = make([]bool, o.Width*o.Height)

	xs := quiltSplits(o.Width, quiltCells(o.Width, o.Patch, o.Overlap))
	ys := quiltSplits(o.Height, quiltCells(o.Height, o.Patch, o.Overlap))
	nx, ny := len(xs)-1, len(ys)-1
	var placements []Placement
	for j := range ny {
		for i := range nx {
			b := Placement{X: xs[i], Y: ys[j], W: xs[i+1] - xs[i] + o.Overlap, H: ys[j+1] - ys[j] + o.Overlap}
			b.SX, b.SY = q.place(b, i > 0, i == nx-1, j > 0, j == ny-1)
			placements = append(placements, b)
		}
	}

	res := QuiltResult{Image: q.out.image(), Placements: placements}
	for _, c := range q.comps {
		res.Companions = append(res.Companions, c.image())
	}
	wrap, interior := seamErrors(q.out)
	sampleWrap, _ := seamErrors(src)
	res.Report = QuiltReport{
		Width: o.Width, Height: o.Height, SampleWidth: src.w, SampleHeight: src.h,
		Patch: o.Patch, Overlap: o.Overlap, Tolerance: o.Tolerance, Seed: o.Seed, Search: o.Search,
		Columns: nx, Rows: ny,
		WrapSeamError: round6(wrap), InteriorSeamError: round6(interior), SampleWrapSeamError: round6(sampleWrap),
	}
	return res, nil
}

type quilter struct {
	src     pixels
	rgb     []int32 // the sample's RGB, three per pixel
	compSrc []pixels
	o       QuiltOptions
	rng     *rand.Rand
	out     pixels
	comps   []pixels
	filled  []bool
}

// place chooses the source of patch b, cuts it along the sides that overlap patches already placed (left, right across the wrap, top, bottom across the wrap) and writes it; it returns the source position.
func (q *quilter) place(b Placement, left, right, top, bottom bool) (int, int) {
	W, H := q.o.Width, q.o.Height
	n := b.W * b.H
	old := make([]int32, n*3)
	had := make([]bool, n)
	var known []int32 // footprint indices that are already filled
	for v := range b.H {
		oy := (b.Y + v) % H
		for u := range b.W {
			o := oy*W + (b.X+u)%W
			if !q.filled[o] {
				continue
			}
			k := v*b.W + u
			had[k] = true
			known = append(known, int32(k))
			old[3*k], old[3*k+1], old[3*k+2] = int32(q.out.pix[4*o]), int32(q.out.pix[4*o+1]), int32(q.out.pix[4*o+2])
		}
	}

	sx, sy := q.choose(b, old, known)

	// errAt is the squared colour difference between the candidate and what is already there.
	errAt := func(u, v int) int64 {
		k := v*b.W + u
		if !had[k] {
			return 0
		}
		s := ((sy+v)*q.src.w + sx + u) * 3
		var e int64
		for c := range 3 {
			d := int64(q.rgb[s+c] - old[3*k+c])
			e += d * d
		}
		return e
	}
	keep := make([]bool, n) // pixels on the old side of a seam
	ov := q.o.Overlap
	if left {
		path := verticalSeam(errAt, 0, ov, b.H)
		for v, p := range path {
			for u := 0; u < p; u++ {
				keep[v*b.W+u] = true
			}
		}
	}
	if right {
		path := verticalSeam(errAt, b.W-ov, ov, b.H)
		for v, p := range path {
			for u := p + 1; u < b.W; u++ {
				keep[v*b.W+u] = true
			}
		}
	}
	if top {
		path := horizontalSeam(errAt, 0, ov, b.W)
		for u, p := range path {
			for v := 0; v < p; v++ {
				keep[v*b.W+u] = true
			}
		}
	}
	if bottom {
		path := horizontalSeam(errAt, b.H-ov, ov, b.W)
		for u, p := range path {
			for v := p + 1; v < b.H; v++ {
				keep[v*b.W+u] = true
			}
		}
	}

	for v := range b.H {
		oy := (b.Y + v) % H
		for u := range b.W {
			k := v*b.W + u
			if had[k] && keep[k] {
				continue
			}
			o := oy*W + (b.X+u)%W
			s := (sy+v)*q.src.w + sx + u
			copy(q.out.pix[4*o:4*o+4], q.src.pix[4*s:4*s+4])
			for c := range q.comps {
				copy(q.comps[c].pix[4*o:4*o+4], q.compSrc[c].pix[4*s:4*s+4])
			}
			q.filled[o] = true
		}
	}
	return sx, sy
}

// choose returns a source position for patch b: the first patch anywhere, later ones among the positions whose summed squared error over the known pixels is within the tolerance of the best.
func (q *quilter) choose(b Placement, old []int32, known []int32) (int, int) {
	maxX, maxY := q.src.w-b.W, q.src.h-b.H
	stride := 1
	for (maxX/stride+1)*(maxY/stride+1) > q.o.Search {
		stride++
	}
	cols := maxX/stride + 1
	count := cols * (maxY/stride + 1)
	at := func(c int) (int, int) { return (c % cols) * stride, (c / cols) * stride }
	if len(known) == 0 {
		return at(q.rng.IntN(count))
	}

	// Each known pixel's offset in the sample relative to the patch's corner.
	offs := make([]int32, len(known))
	for i, k := range known {
		u, v := int(k)%b.W, int(k)/b.W
		offs[i] = int32((v*q.src.w + u) * 3)
	}
	errs := make([]int64, count)
	workers := min(runtime.GOMAXPROCS(0), count)
	var wg sync.WaitGroup
	for w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for c := w; c < count; c += workers {
				sx, sy := at(c)
				base := int32((sy*q.src.w + sx) * 3)
				var e int64
				for i, k := range known {
					s := base + offs[i]
					for ch := range int32(3) {
						d := int64(q.rgb[s+ch] - old[3*k+ch])
						e += d * d
					}
				}
				errs[c] = e
			}
		}()
	}
	wg.Wait()

	best := errs[0]
	for _, e := range errs[1:] {
		best = min(best, e)
	}
	limit := float64(best) * (1 + q.o.Tolerance)
	var picks []int
	for c, e := range errs {
		if float64(e) <= limit {
			picks = append(picks, c)
		}
	}
	return at(picks[q.rng.IntN(len(picks))])
}

// verticalSeam returns, for each of the h rows, the column in [u0, u0+width) of the top-to-bottom path through the strip with the least summed errAt, moving at most one column per row.
func verticalSeam(errAt func(u, v int) int64, u0, width, h int) []int {
	return seamPath(func(along, across int) int64 { return errAt(u0+across, along) }, width, h, u0)
}

// horizontalSeam is verticalSeam for a strip of rows [v0, v0+height) crossed left to right over w columns.
func horizontalSeam(errAt func(u, v int) int64, v0, height, w int) []int {
	return seamPath(func(along, across int) int64 { return errAt(along, v0+across) }, height, w, v0)
}

// seamPath runs the minimum-error boundary cut's dynamic programme over a strip width wide and length long, returning the offset+across position of the path at each step along it; ties go to the lower position, and on the way back to staying put.
func seamPath(cost func(along, across int) int64, width, length, offset int) []int {
	acc := make([]int64, width*length)
	for a := range width {
		acc[a] = cost(0, a)
	}
	for l := 1; l < length; l++ {
		prev := acc[(l-1)*width : l*width]
		for a := range width {
			m := prev[a]
			if a > 0 {
				m = min(m, prev[a-1])
			}
			if a+1 < width {
				m = min(m, prev[a+1])
			}
			acc[l*width+a] = cost(l, a) + m
		}
	}
	path := make([]int, length)
	last := acc[(length-1)*width:]
	at := 0
	for a := 1; a < width; a++ {
		if last[a] < last[at] {
			at = a
		}
	}
	path[length-1] = offset + at
	for l := length - 2; l >= 0; l-- {
		row := acc[l*width : (l+1)*width]
		next := at
		for _, a := range []int{at - 1, at + 1} {
			if a >= 0 && a < width && row[a] < row[next] {
				next = a
			}
		}
		at = next
		path[l] = offset + at
	}
	return path
}

// seamErrors returns p's mean absolute RGB difference in [0, 1] between neighbours across its wrap edges (last column to first, last row to first) and between every other pair of horizontal and vertical neighbours.
func seamErrors(p pixels) (wrap, interior float64) {
	diff := func(x0, y0, x1, y1 int) float64 {
		a, b := p.rgb(x0, y0), p.rgb(x1, y1)
		return (math.Abs(a[0]-b[0]) + math.Abs(a[1]-b[1]) + math.Abs(a[2]-b[2])) / 3
	}
	var ws, is float64
	var wn, in int
	for y := range p.h {
		for x := range p.w {
			nx, ny := (x+1)%p.w, (y+1)%p.h
			if d := diff(x, y, nx, y); nx == 0 {
				ws, wn = ws+d, wn+1
			} else {
				is, in = is+d, in+1
			}
			if d := diff(x, y, x, ny); ny == 0 {
				ws, wn = ws+d, wn+1
			} else {
				is, in = is+d, in+1
			}
		}
	}
	if wn > 0 {
		wrap = ws / float64(wn)
	}
	if in > 0 {
		interior = is / float64(in)
	}
	return wrap, interior
}

func round6(v float64) float64 { return math.Round(v*1e6) / 1e6 }
