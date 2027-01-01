package mediacore

import (
	"image"
	"image/color"
	"math"
	"slices"
	"sync"
)

const (
	// ditherSide is the side of the square pattern a dithered GIF repeats, a power of two.
	ditherSide = 64
	ditherArea = ditherSide * ditherSide
	// ditherNear is how many palette colours around a pixel's own colour the two it is mixed from are chosen among.
	ditherNear = 10
	// ditherGrain is how much the grain of a mix counts against how near it comes to the colour: a mix of two far colours shows as dots, a mix of two close ones as their average. It is a share of 256.
	ditherGrain = 64
	// ditherGap is the most the two colours of a mix may differ in brightness, in levels of 255. A few pixels of a colour farther off, among many of a near one, read as white specks.
	ditherGap = 25
)

// ditherMix is a colour as palette index b in place of a wherever the pattern lies below part, of ditherArea.
type ditherMix struct {
	a, b uint8
	part int32
}

// ditherer maps RGB colours to palette colours by the blue-noise pattern, remembering the mix of each. All of its arithmetic is in whole numbers, so every machine gives the same pixels.
type ditherer struct {
	pal   []color.RGBA
	rank  []int32
	cache map[uint32]ditherMix
	near  []nearColor
}

type nearColor struct{ index, dist int }

func newDitherer(pal color.Palette) *ditherer {
	d := &ditherer{pal: make([]color.RGBA, len(pal)), rank: blueNoise(), cache: map[uint32]ditherMix{}}
	for i, c := range pal {
		d.pal[i] = c.(color.RGBA)
	}
	return d
}

// indices returns the palette index of every pixel of f in row order.
func (d *ditherer) indices(f *image.RGBA) []uint8 {
	w, h := f.Bounds().Dx(), f.Bounds().Dy()
	out := make([]uint8, w*h)
	for y := range h {
		o := f.PixOffset(f.Rect.Min.X, f.Rect.Min.Y+y)
		ranks := d.rank[(y%ditherSide)*ditherSide:][:ditherSide]
		for x := range w {
			p := f.Pix[o+4*x : o+4*x+3 : o+4*x+3]
			key := uint32(p[0])<<16 | uint32(p[1])<<8 | uint32(p[2])
			m, ok := d.cache[key]
			if !ok {
				m = d.mix(int(p[0]), int(p[1]), int(p[2]))
				d.cache[key] = m
			}
			if ranks[x%ditherSide] < m.part {
				out[y*w+x] = m.b
			} else {
				out[y*w+x] = m.a
			}
		}
	}
	return out
}

// mix finds the two palette colours, or the one, that come closest to (r, g, b) for the least grain. The brighter of the two is always b, so that along a gradient the pattern fills up evenly from one pair to the next.
func (d *ditherer) mix(r, g, b int) ditherMix {
	d.near = d.near[:0]
	for i, c := range d.pal {
		dr, dg, db := r-int(c.R), g-int(c.G), b-int(c.B)
		dist := dr*dr + dg*dg + db*db
		if len(d.near) == ditherNear && dist >= d.near[ditherNear-1].dist {
			continue
		}
		at, _ := slices.BinarySearchFunc(d.near, dist, func(n nearColor, t int) int {
			if n.dist <= t {
				return -1
			}
			return 1
		})
		if len(d.near) == ditherNear {
			d.near = d.near[:ditherNear-1]
		}
		d.near = slices.Insert(d.near, at, nearColor{i, dist})
	}
	first := d.near[0]
	best := ditherMix{a: uint8(first.index), b: uint8(first.index)}
	if first.dist == 0 {
		return best
	}
	least := first.dist * 256
	for i := range d.near {
		for _, n := range d.near[i+1:] {
			lo, hi := d.near[i].index, n.index
			p, q := d.pal[lo], d.pal[hi]
			if luma(q) < luma(p) || luma(q) == luma(p) && hi < lo {
				lo, hi, p, q = hi, lo, q, p
			}
			vr, vg, vb := int(q.R)-int(p.R), int(q.G)-int(p.G), int(q.B)-int(p.B)
			long := vr*vr + vg*vg + vb*vb
			if long == 0 || luma(q)-luma(p) > 10*ditherGap {
				continue
			}
			ur, ug, ub := r-int(p.R), g-int(p.G), b-int(p.B)
			part := (2*(ur*vr+ug*vg+ub*vb)*ditherArea + long) / (2 * long)
			if part <= 0 || part >= ditherArea {
				continue
			}
			miss := 0
			for _, e := range [3]int{ur*ditherArea - part*vr, ug*ditherArea - part*vg, ub*ditherArea - part*vb} {
				miss += e * e
			}
			// Both are the squared distance times 256.
			cost := miss/(ditherArea*ditherArea/256) + ditherGrain*(long*part/ditherArea*(ditherArea-part)/ditherArea)
			if cost < least {
				least, best = cost, ditherMix{a: uint8(lo), b: uint8(hi), part: int32(part)}
			}
		}
	}
	return best
}

// luma is the brightness of c in tenths of a level.
func luma(c color.RGBA) int { return 3*int(c.R) + 6*int(c.G) + int(c.B) }

// blueNoise is a square pattern of ditherSide pixels a side that holds each number below ditherArea once, spread so that the numbers below any limit lie evenly apart without lines or clumps, across its borders too. It is built by filling, over and over, the pixel farthest from all filled ones, which are counted by a bell curve of their distance (Ulichney's void-and-cluster method).
var blueNoise = sync.OnceValue(func() []int32 {
	const n, reach = ditherSide, 9
	var bell [reach*reach*2 + 1]int64
	for d := range bell {
		bell[d] = int64(math.Round(math.Exp(-float64(d)/(2*1.5*1.5)) * (1 << 24)))
	}
	energy := make([]int64, ditherArea)
	filled := make([]bool, ditherArea)
	add := func(at int, sign int64) {
		x, y := at%n, at/n
		for dy := -reach; dy <= reach; dy++ {
			for dx := -reach; dx <= reach; dx++ {
				energy[(y+dy+n)%n*n+(x+dx+n)%n] += sign * bell[dx*dx+dy*dy]
			}
		}
		filled[at] = sign > 0
	}
	// extreme is the filled pixel in the thickest cluster, or the empty one in the largest void.
	extreme := func(full bool) int {
		best := -1
		for i, f := range filled {
			if f == full && (best < 0 || full && energy[i] > energy[best] || !full && energy[i] < energy[best]) {
				best = i
			}
		}
		return best
	}
	const start = ditherArea / 10
	seed := uint64(0x9e3779b97f4a7c15)
	for placed := 0; placed < start; {
		seed ^= seed << 13
		seed ^= seed >> 7
		seed ^= seed << 17
		if at := int(seed % ditherArea); !filled[at] {
			add(at, 1)
			placed++
		}
	}
	// Even out the first pixels: move the tightest one to the largest void until it would come back.
	for range ditherArea {
		from := extreme(true)
		add(from, -1)
		to := extreme(false)
		add(to, 1)
		if to == from {
			break
		}
	}
	rank := make([]int32, ditherArea)
	first := slices.Clone(filled)
	kept := slices.Clone(energy)
	for i := start - 1; i >= 0; i-- {
		at := extreme(true)
		add(at, -1)
		rank[at] = int32(i)
	}
	copy(filled, first)
	copy(energy, kept)
	for i := start; i < ditherArea; i++ {
		at := extreme(false)
		add(at, 1)
		rank[at] = int32(i)
	}
	return rank
})
