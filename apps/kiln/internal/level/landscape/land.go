// Package landscape makes the ground, the distance, the sky and the plants of the places kiln gen kit biome, kiln gen kit island and kiln ecosystem build: painted ground that follows slope and height, hills beyond the edge of the level, rocks set into the ground, dressed trees, grass in drifts and a sky with clouds.
package landscape

import (
	"math"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// Land is the shape of the ground of a level and of everything around it.
type Land struct {
	// Size is the side of the square level, whose middle is at the origin.
	Size float64
	Seed uint64
	// Height is the ground's height in metres at any point, inside the level or far outside.
	Height func(x, z float64) float64
	// Water is the height of the water where HasWater is set.
	Water    float64
	HasWater bool
	// Reach is how many times the half size of the level what lies around it goes on for, 14 when it is 0.
	Reach float64
	// Aspect is the share of Size that the level really has along X and Z, all of it when both are 0.
	Aspect [2]float64
	// Tuck is how far the land around the level reaches in under its edge, as a share of its half size.
	Tuck float64
	// Surface is the height of the ground of the level as its triangles have it, where that is known, and NaN where it has none.
	Surface func(x, z float64) float64
	// Paint is the ground's colour at a point.
	Paint func(p *Spot) Vec
	// drop is how far Level moved the ground down and scale the size of the land's features against those of a level of 64 m.
	drop, scale float64
	// marks are what stands on the ground and changes it.
	marks *marks
}

// Level moves the ground so that the lowest point of the level, measured n times along each side, is at 0, and returns the highest.
func (l *Land) Level(n int) (top float64) {
	low, high := make([]float64, n), make([]float64, n)
	rows(n, func(j int) {
		low[j], high[j] = math.Inf(1), math.Inf(-1)
		for i := range n {
			y := l.Height(l.at(i, n), l.at(j, n))
			low[j], high[j] = min(low[j], y), max(high[j], y)
		}
	})
	lo, hi := math.Inf(1), math.Inf(-1)
	for j := range n {
		lo, hi = min(lo, low[j]), max(hi, high[j])
	}
	raw := l.Height
	l.Height = func(x, z float64) float64 { return raw(x, z) - lo }
	l.drop += lo
	l.Water -= lo
	return hi - lo
}

// inside reports whether a point lies on the level itself.
func (l *Land) inside(x, z float64) bool {
	h, d := l.Size/2, l.Size/2
	if l.Aspect[0] > 0 && l.Aspect[1] > 0 {
		h, d = h*l.Aspect[0], d*l.Aspect[1]
	}
	return math.Abs(x) <= h && math.Abs(z) <= d
}

// at is the coordinate of the i-th of n points along a side of the level.
func (l *Land) at(i, n int) float64 { return (float64(i)/float64(n-1) - 0.5) * l.Size }

// Spot is a point of the ground to paint.
type Spot struct {
	X, Y, Z float64
	N       Vec
	// Slope is its steepness in degrees and Hollow how much lower it lies than what is around it, from -1 on a crest to 1.
	Slope, Hollow float64
	// Alt is its height before Level moved the ground, as in a level of 64 m.
	Alt float64
	// Dry is how high it lies above the water in metres, large without any.
	Dry float64
	// Litter is how much it lies under trees and Foot how close it is to the foot of a rock, from 0 to 1.
	Litter, Foot float64
	// Texel is the size in metres of what the colour is stored in.
	Texel float64
	Seed  uint64
}

// see is how much of a feature of a size in metres the texels can hold.
func (p *Spot) see(size float64) float64 { return Clamp(size/p.Texel-0.8, 0, 1) }

// noise is fractal noise of a size in metres at the spot, without what is finer than its texels.
func (p *Spot) noise(size float64, octaves int, salt uint64) float64 {
	sum, amp, all := 0.0, 1.0, 0.0
	x, z := p.X/size, p.Z/size
	for o := range octaves {
		all += amp
		if k := p.see(size); k > 0 {
			sum += amp * k * noise2(x, z, p.Seed+salt+uint64(o)*7919)
			x, z = 1.63*x+float64(1.18*z)+3.1, -1.18*x+float64(1.63*z)-7.7
		}
		size, amp = size/2, amp/2
	}
	return sum / all
}

// marks holds the trees and rocks of a level as two coarse images of what they do to the ground.
type marks struct {
	n            int
	size         float64
	litter, foot []float64
}

const markCell = 0.25 // metres, at most

func newMarks(size float64) *marks {
	n := min(int(math.Ceil(size/markCell))+1, 1025)
	return &marks{n: n, size: size, litter: make([]float64, n*n), foot: make([]float64, n*n)}
}

// stamp darkens a round patch of to, full within half its radius.
func (m *marks) stamp(to []float64, x, z, r, amount float64) {
	cell := m.size / float64(m.n-1)
	gx, gz := (x+m.size/2)/cell, (z+m.size/2)/cell
	reach := r / cell
	for j := max(0, int(gz-reach)); j <= min(m.n-1, int(gz+reach)+1); j++ {
		for i := max(0, int(gx-reach)); i <= min(m.n-1, int(gx+reach)+1); i++ {
			d := math.Hypot(float64(i)-gx, float64(j)-gz) / reach
			k := &to[j*m.n+i]
			*k = max(*k, amount*Smooth(1, 0.35, d))
		}
	}
}

func (m *marks) at(of []float64, x, z float64) float64 {
	cell := m.size / float64(m.n-1)
	gx, gz := (x+m.size/2)/cell, (z+m.size/2)/cell
	if gx < 0 || gz < 0 || gx > float64(m.n-1) || gz > float64(m.n-1) {
		return 0
	}
	i, j := min(int(gx), m.n-2), min(int(gz), m.n-2)
	u, v := gx-float64(i), gz-float64(j)
	k := j*m.n + i
	return Mix(Mix(of[k], of[k+1], u), Mix(of[k+m.n], of[k+m.n+1], u), v)
}

// Shade marks the ground under a tree whose crown has a radius.
func (l *Land) Shade(x, z, r float64) {
	if l.marks == nil {
		l.marks = newMarks(l.Size)
	}
	l.marks.stamp(l.marks.litter, x, z, r, 1)
}

// Set marks the ground around a rock of a radius.
func (l *Land) Set(x, z, r float64) {
	if l.marks == nil {
		l.marks = newMarks(l.Size)
	}
	l.marks.stamp(l.marks.foot, x, z, r*1.7+0.15, 1)
}

// spot fills in what the ground is like at a point with a given normal.
func (l *Land) spot(x, y, z float64, n Vec, hollow, texel float64) Spot {
	p := Spot{X: x, Y: y, Z: z, N: n, Hollow: hollow, Texel: texel, Seed: l.Seed, Dry: 1e6}
	p.Slope = math.Acos(Clamp(n[1], -1, 1)) * 180 / math.Pi
	p.Alt = (y + l.drop) / l.scale
	if l.HasWater {
		p.Dry = y - l.Water
	}
	if l.marks != nil {
		p.Litter, p.Foot = l.marks.at(l.marks.litter, x, z), l.marks.at(l.marks.foot, x, z)
	}
	return p
}

// Look is the ground at a point: its spot as painted, for what grows there.
func (l *Land) Look(x, z float64) Spot {
	const e = 0.4
	y := l.Height(x, z)
	xa, xb, za, zb := l.Height(x-e, z), l.Height(x+e, z), l.Height(x, z-e), l.Height(x, z+e)
	return l.spot(x, y, z, Unit(Vec{xa - xb, 2 * e, za - zb}), Clamp((xa+xb+za+zb-4*y)*1.2, -1, 1), 0.3)
}
