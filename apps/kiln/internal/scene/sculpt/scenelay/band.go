package scenelay

import "math"

// Band is a belt, strap or cuff: everything within Thickness over a solid and within half Width of the plane through Pos square to the second column of Rot. It fills the solid inside, which hides that, so it is closed whatever the solid's section. Around keeps the part of it between two angles about Pos, from the third column of Rot towards the first, and Roll rolls its two edges into beads.
type Band struct {
	skin
	Pos       Vec
	Rot       [3][3]float64
	Width     float64
	thickness float64
	roll      float64
	around    *[2]float64
	lo, hi    Vec
	// cum is the length of the band's outer face from angle 0 to each of bandSteps equal angles, and first and last the samples the band starts and ends at.
	cum []float64
	// On is what the solid's distance is folded from, for a caller that measures the band elsewhere (PackGPU); nil when it is not known.
	On any
}

const bandSteps = 256

// NewBand lays a band over solid, which fills the box from lo to hi.
func NewBand(solid Solid, lo, hi, pos Vec, rot [3][3]float64, width, thickness, roll float64, around *[2]float64) (*Band, error) {
	b := &Band{skin: skin{solid: solid, reach: thickness}, Pos: pos, Rot: rot, Width: width, thickness: thickness, roll: roll, around: around, lo: lo, hi: hi}
	switch {
	case !(width > 0) || math.IsInf(width, 0):
		return nil, &Error{Key: "width", Index: -1, Msg: "a band needs a width", Fix: "set width, how wide the band is in metres, such as 0.04"}
	case !(thickness > 0) || math.IsInf(thickness, 0):
		return nil, &Error{Key: "thickness", Index: -1, Msg: "a band needs a positive thickness", Fix: "set thickness, how far the band stands off the body in metres, such as 0.01"}
	case !(roll >= 0) || roll > width/2:
		return nil, &Error{Key: "roll", Index: -1, Msg: "a band's roll is the radius of the bead along each edge, from 0 to half its width", Fix: "drop roll, or give about a tenth of the width"}
	}
	if around != nil {
		a := *around
		if !(a[1] > a[0]) || a[1]-a[0] > 2*math.Pi+1e-3 {
			return nil, &Error{Key: "around", Index: -1, Msg: "a band runs from a first angle to a larger one, at most a turn apart", Fix: "give [from, to] in radians, from +Z towards +X"}
		}
		if a[1]-a[0] > 2*math.Pi-1e-3 {
			b.around = nil
		}
	}
	grow := thickness + roll
	for k := range 3 {
		b.lo[k] -= grow
		b.hi[k] += grow
	}
	b.clip(width / 2)
	if !b.measure(norm(sub(hi, lo)) + norm(sub(pos, mul(add(lo, hi), .5)))) {
		err := &Error{Key: "pos", Index: -1, Msg: "the band's plane does not pass through the body", Fix: "move pos inside the body at the band's height, and turn the band's Y axis along the body there with rot"}
		if p, ok := b.inside(lo, hi); ok {
			err.Near = &p
		}
		return nil, err
	}
	return b, nil
}

func (b *Band) axis(k int) Vec { return Vec{b.Rot[0][k], b.Rot[1][k], b.Rot[2][k]} }

// clip shrinks the band's box to what lies within h of its plane.
func (b *Band) clip(h float64) {
	n := b.axis(1)
	lo, hi := b.lo, b.hi
	for c := range 3 {
		if math.Abs(n[c]) < 1e-6 {
			continue
		}
		// n·(x - pos) lies in [-h, h], and the other two coordinates in the box.
		from, to := -h, h
		for j := range 3 {
			if j == c {
				continue
			}
			p, q := n[j]*(lo[j]-b.Pos[j]), n[j]*(hi[j]-b.Pos[j])
			from -= max(p, q)
			to -= min(p, q)
		}
		from, to = from/n[c], to/n[c]
		if from > to {
			from, to = to, from
		}
		b.lo[c], b.hi[c] = max(b.lo[c], b.Pos[c]+from), min(b.hi[c], b.Pos[c]+to)
	}
}

// ray is the direction at angle a about the band's axis.
func (b *Band) ray(a float64) Vec {
	return add(mul(b.axis(2), math.Cos(a)), mul(b.axis(0), math.Sin(a)))
}

// measure reads the outer face off rays towards Pos and adds up its length, and reports whether any met it.
func (b *Band) measure(far float64) bool {
	pts := make([]Vec, bandSteps+1)
	hit := make([]bool, bandSteps+1)
	met := false
	for k := range bandSteps {
		a := 2 * math.Pi * float64(k) / bandSteps
		if b.around != nil && !b.covers(a) {
			continue
		}
		d := b.ray(a)
		t := far
		for range 400 {
			h := b.solid(add(b.Pos, mul(d, t))) - b.thickness
			if h <= 0 || t <= 0 {
				break
			}
			t -= max(.9*h, 1e-4)
		}
		if t > 0 {
			pts[k], hit[k], met = add(b.Pos, mul(d, t)), true, true
		}
	}
	pts[bandSteps], hit[bandSteps] = pts[0], hit[0]
	b.cum = make([]float64, bandSteps+1)
	for k := 1; k <= bandSteps; k++ {
		b.cum[k] = b.cum[k-1]
		if hit[k] && hit[k-1] {
			b.cum[k] += norm(sub(pts[k], pts[k-1]))
		}
	}
	return met
}

// covers reports whether angle a lies in the band's stretch.
func (b *Band) covers(a float64) bool {
	a -= b.around[0]
	a -= 2 * math.Pi * math.Floor(a/(2*math.Pi))
	return a <= b.around[1]-b.around[0]
}

// outline is how far p lies outside the band's two planes and its open ends, negative between them.
func (b *Band) outline(p Vec) float64 {
	q := sub(p, b.Pos)
	side := math.Abs(dot(q, b.axis(1))) - b.Width/2
	if b.around == nil {
		return side
	}
	return smax(side, b.ends(dot(q, b.axis(0)), dot(q, b.axis(2))), b.thickness)
}

// ends is how far (x, z) lies outside the wedge between the band's two angles.
func (b *Band) ends(x, z float64) float64 {
	from, to := b.around[0], b.around[1]
	half := (to - from) / 2
	mid := from + half
	s, c := math.Sincos(mid)
	// u runs along the middle of the wedge and v across it, folded onto one side.
	u, v := float64(z*c)+float64(x*s), math.Abs(float64(x*c)-float64(z*s))
	hs, hc := math.Sincos(half)
	out := float64(v*hc) - float64(u*hs)
	along := float64(u*hc) + float64(v*hs)
	if along < 0 {
		// Nearest to the axis itself.
		return math.Copysign(math.Hypot(u, v), out)
	}
	return out
}

func (b *Band) Dist(p Vec) float64 { return b.Under(p, math.Inf(1)) }

func (b *Band) Under(p Vec, lose float64) float64 {
	o := b.outline(p)
	// The band lies between its planes and in its box, but for what joining the bead rounds out.
	if far := beyond(o-b.roll/4, p, b.lo, b.hi); far > lose {
		return far
	}
	return beyond(b.raw(p, o), p, b.lo, b.hi)
}

// raw is the distance at p, which lies o outside the band's planes and ends, before the box cuts off what joining the bead rounds out past it.
func (b *Band) raw(p Vec, o float64) float64 {
	n := b.height(p)
	d := smax(n-b.thickness, o, b.thickness)
	if b.roll > 0 {
		// The bead's centre line runs roll inside the edge, half its height up the outer face.
		e := math.Hypot(o+b.roll, n-b.thickness+b.roll/2) - b.roll
		d = -smax(-d, -e, b.roll)
	}
	return d
}

// Reach is how far over the solid the band measures heights.
func (b *Band) Reach() float64 { return b.reach }

// PackGPU appends the band's record to recs, whose length is a multiple of 4, and returns the vec4 it starts at: Pos and half the width; the axis across its planes and the thickness; the axis an angle grows towards and the roll; the axis angles start at, and 1 when the band has ends; its box, each corner with an unused number; and the sine and cosine of the middle of its stretch and of half of it.
func (b *Band) PackGPU(recs []uint32) ([]uint32, uint32) {
	at := uint32(len(recs) / 4)
	f := func(v ...float64) {
		for _, v := range v {
			recs = append(recs, math.Float32bits(float32(v)))
		}
	}
	ends, half, mid := 0.0, 0.0, 0.0
	if b.around != nil {
		ends, half = 1, (b.around[1]-b.around[0])/2
		mid = b.around[0] + half
	}
	n, x, z := b.axis(1), b.axis(0), b.axis(2)
	f(b.Pos[0], b.Pos[1], b.Pos[2], b.Width/2, n[0], n[1], n[2], b.thickness, x[0], x[1], x[2], b.roll, z[0], z[1], z[2], ends, b.lo[0], b.lo[1], b.lo[2], 0, b.hi[0], b.hi[1], b.hi[2], 0)
	f(math.Sin(mid), math.Cos(mid), math.Sin(half), math.Cos(half))
	return recs, at
}

func (b *Band) Interval(p Vec, r float64) (lo, hi float64) {
	o := b.outline(p)
	box := boxDist(p, b.lo, b.hi)
	if o > r+4*b.thickness+b.roll {
		// Far from both planes the band lies somewhere in its box.
		mid := mul(add(b.lo, b.hi), .5)
		return max(o-r-b.roll, box-r), norm(sub(p, mid)) + norm(sub(b.hi, b.lo)) + norm(sub(mid, b.Pos)) + r
	}
	var d span
	if b.Creased {
		d = b.rawSpan(b.heights(p, r), span{o - r, o + r})
	} else {
		at := b.raw(p, o)
		d = span{at - slack*r, at + slack*r}
	}
	return least(max(d.lo, o-r-b.roll), box, r), most(d.hi, p, b.lo, b.hi, r)
}

// rawSpan is the span of raw over heights n and distances o from the band's planes and ends.
func (b *Band) rawSpan(n, o span) span {
	up := n.minus(span{b.thickness, b.thickness})
	d := up.joined(o, b.thickness)
	if b.roll > 0 {
		x, y := o.plus(span{b.roll, b.roll}).size(), up.plus(span{b.roll / 2, b.roll / 2}).size()
		e := span{math.Hypot(x.lo, y.lo) - b.roll, math.Hypot(x.hi, y.hi) - b.roll}
		d = span{-smax(-d.lo, -e.lo, b.roll), -smax(-d.hi, -e.hi, b.roll)}
	}
	return d
}

func (b *Band) Bounds() (lo, hi Vec) { return b.lo, b.hi }

func (b *Band) Thickness() float64 { return min(b.Width, 2*b.thickness) }

func (b *Band) Thickened(least float64) Layer {
	if b.thickness >= least && b.Width >= 2*least {
		return b
	}
	c := *b
	c.thickness = max(c.thickness, least)
	c.reach, c.Width = c.thickness, max(c.Width, 2*least)
	for k := range 3 {
		c.lo[k] -= 2 * least
		c.hi[k] += 2 * least
	}
	return &c
}

func (b *Band) Over(s Solid) Layer {
	c := *b
	c.solid = s
	return &c
}

func (b *Band) Ground(p Vec) Vec {
	_, q := b.over(p)
	return q
}

// Seam follows the nearer of the band's two edges.
func (b *Band) Seam(p Vec) Seam {
	q := sub(p, b.Pos)
	s := Seam{Depth: b.Width/2 - math.Abs(dot(q, b.axis(1))), Total: b.cum[bandSteps]}
	a := math.Atan2(dot(q, b.axis(0)), dot(q, b.axis(2))) / (2 * math.Pi)
	a = (a - math.Floor(a)) * bandSteps
	k := min(int(a), bandSteps-1)
	s.Along = b.cum[k] + (b.cum[k+1]-b.cum[k])*(a-float64(k))
	return s
}

func (b *Band) Fine(Vec, float64) Fine { return Fine{} }
