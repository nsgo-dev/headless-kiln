package scenelay

import "math"

// Coat is a layer of moss, snow, icing or mud: it lies on the solid wherever an ellipsoid reaches it, Thickness deep in the middle and thinning to nothing at an edge that Ragged, 0 to 1, frays into lobes that run down the slope, its top then tufted as well. Like a band it fills the solid inside, which hides that.
type Coat struct {
	skin
	pos       Vec
	rot       [3][3]float64
	radii     Vec
	thickness float64
	ragged    float64
	seed      uint64
	// small and large are the least and the greatest of the radii.
	small, large float64
	lo, hi       Vec
}

// The form of a coat, in thicknesses.
const (
	// coatRise is how far in from its edge it is full, coatSlope how steeply it rises there, coatLip how high it stands at the edge itself and coatDive how steeply it goes under the surface outside. The lip makes the edge a fold of the coat's own mesh: a coat that runs out flat crosses the surface wherever its triangles happen to, which reads as a saw.
	coatRise, coatSlope = 3.2, .4
	coatLip, coatDive   = .1, 3
	// coatFray is how far its edge strays at most, and coatLobe and coatTongue how wide and how long the lobes of that are, coatRound how wide the round tufts that end them.
	coatFray, coatLobe, coatTongue, coatRound = 3.4, 2.8, 6, 1.5
	// coatCalm is how wide the stretches are, in lobes, over which the edge goes from nearly even to its longest tongues.
	coatCalm = 1.9
	// coatSwell is how much its depth varies over coatLobe, and coatTuft and coatTip how high its tufts and the tips on them stand, coatTuftWide and coatTipWide apart.
	coatSwell              = .3
	coatTuft, coatTuftWide = .62, 1.35
	coatTip, coatTipWide   = .3, .55
	// coatHigh is the most it stands over the solid.
	coatHigh = 1 + coatSwell + coatTuft/2 + coatTip/2
)

// NewCoat lays a coat over solid, which fills the box from lo to hi, where the ellipsoid of the given radii at pos reaches it.
func NewCoat(solid Solid, lo, hi, pos Vec, rot [3][3]float64, radii Vec, thickness, ragged float64, seed uint64) (*Coat, error) {
	c := &Coat{skin: skin{solid: solid, reach: thickness}, pos: pos, rot: rot, radii: radii, thickness: thickness, ragged: ragged, seed: seed, small: min(radii[0], radii[1], radii[2]), large: max(radii[0], radii[1], radii[2])}
	switch {
	case !(c.small > 0) || math.IsInf(c.large, 0):
		return nil, &Error{Key: "radii", Index: -1, Msg: "a layer lies where an ellipsoid reaches the body, so it needs three positive radii", Fix: "set radii to the half-sizes of the area it covers, such as [0.3, 0.2, 0.3]"}
	case !(thickness > 0) || math.IsInf(thickness, 0):
		return nil, &Error{Key: "thickness", Index: -1, Msg: "a layer needs a positive thickness", Fix: "set thickness, how deep the layer is in metres, such as 0.03"}
	case !(ragged >= 0 && ragged <= 1):
		return nil, &Error{Key: "ragged", Index: -1, Msg: "must be from 0, a smooth layer with a clean edge, to 1", Fix: "drop it, or give 0 for icing, 0.3 for snow and 1 for moss"}
	}
	c.bound(lo, hi)
	if !c.meets() {
		return nil, &Error{Key: "pos", Index: -1, Msg: "the layer's ellipsoid does not reach the surface of the body", Fix: "move pos onto the surface the layer covers, or widen radii"}
	}
	return c, nil
}

// bound sets the coat's box from that of the solid and of the ellipsoid.
func (c *Coat) bound(lo, hi Vec) {
	out := c.skirt()
	for k := range 3 {
		e := math.Sqrt(float64(c.rot[k][0]*c.radii[0]*c.rot[k][0]*c.radii[0])+float64(c.rot[k][1]*c.radii[1]*c.rot[k][1]*c.radii[1])+float64(c.rot[k][2]*c.radii[2]*c.rot[k][2]*c.radii[2])) + out
		c.lo[k] = max(lo[k]-coatHigh*c.thickness, c.pos[k]-e)
		c.hi[k] = min(hi[k]+coatHigh*c.thickness, c.pos[k]+e)
	}
}

// meets reports whether the solid has surface within the ellipsoid: points of it on both sides of that, or close to it.
func (c *Coat) meets() bool {
	in, out := false, false
	const n = 16
	for i := range (n + 1) * (n + 1) * (n + 1) {
		q := Vec{float64(i%(n+1))*2/n - 1, float64(i/(n+1)%(n+1))*2/n - 1, float64(i/(n+1)/(n+1))*2/n - 1}
		if norm(q) > 1 {
			continue
		}
		p := c.pos
		for k := range 3 {
			p[k] += float64(c.rot[k][0]*q[0]*c.radii[0]) + float64(c.rot[k][1]*q[1]*c.radii[1]) + float64(c.rot[k][2]*q[2]*c.radii[2])
		}
		d := c.solid(p)
		in, out = in || d <= 0, out || d >= 0
		if in && out {
			return true
		}
	}
	return false
}

// fray is how far in metres the edge strays at most.
func (c *Coat) fray() float64 { return coatFray * c.ragged * c.thickness }

// skirt is how far outside the ellipsoid the coat ends, under the surface by then.
func (c *Coat) skirt() float64 { return c.fray() + c.thickness }

// local is p in the ellipsoid's frame, its axes of length 1.
func (c *Coat) local(p Vec) Vec {
	q := sub(p, c.pos)
	return Vec{
		(float64(c.rot[0][0]*q[0]) + float64(c.rot[1][0]*q[1]) + float64(c.rot[2][0]*q[2])) / c.radii[0],
		(float64(c.rot[0][1]*q[0]) + float64(c.rot[1][1]*q[1]) + float64(c.rot[2][1]*q[2])) / c.radii[1],
		(float64(c.rot[0][2]*q[0]) + float64(c.rot[1][2]*q[1]) + float64(c.rot[2][2]*q[2])) / c.radii[2],
	}
}

// within is how far p lies inside the ellipsoid, about in metres, negative outside.
func (c *Coat) within(p Vec) float64 {
	q := c.local(p)
	k := norm(q)
	if k < 1e-9 {
		return c.small
	}
	return (1 - k) * k / norm(Vec{q[0] / c.radii[0], q[1] / c.radii[1], q[2] / c.radii[2]})
}

// ease is how full the coat is at e metres in from its edge, negative well outside, where the layer dives under the surface.
func (c *Coat) ease(e float64) float64 {
	t := e / c.thickness
	if t <= 0 {
		return coatLip + coatDive*t
	}
	t = min(t/coatRise, 1)
	// It leaves the edge at coatSlope and levels out at its full depth.
	const a = coatSlope * coatRise / (1 - coatLip)
	return coatLip + (1-coatLip)*t*(a+t*((3-2*a)+t*(a-2)))
}

// edge is how far in metres p, e metres inside the ellipsoid, lies in from the edge of the coat, which strays from that of the ellipsoid.
func (c *Coat) edge(p Vec, e float64) float64 {
	t, out := c.thickness, c.fray()
	if e <= -2*out {
		return e
	}
	lobe := coatLobe * t
	// The lobes are longer than wide, down the slope.
	n := .8*noise(Vec{p[0] / lobe, p[1] / (coatTongue * t), p[2] / lobe}, c.seed) + .2*noise(Vec{p[0] / (.4 * lobe), p[1] / (.5 * coatTongue * t), p[2] / (.4 * lobe)}, c.seed+1)
	// Long tongues and short ones take turns, or the edge would be a zigzag, and all end in round tufts.
	n *= max(.12, min(.6+1.1*noise(mul(p, 1/(coatCalm*lobe)), c.seed+5), 1))
	n = .8*n + .2*(1-2*tuft(mul(p, 1/(coatRound*t)), c.seed+7))
	return e + out*n*min(2+e/out, 1)
}

// depth is how high the coat stands over the solid at p.
func (c *Coat) depth(p Vec) float64 {
	t := c.thickness
	e := c.within(p)
	if c.ragged == 0 {
		return t * c.ease(e)
	}
	full := c.ease(c.edge(p, e))
	if full <= 0 {
		return t * full
	}
	d := 1 + coatSwell*noise(mul(p, 1/(coatLobe*t)), c.seed+2)
	d += coatTuft * (.5 - tuft(mul(p, 1/(coatTuftWide*t)), c.seed+3))
	d += coatTip * (.5 - tuft(mul(p, 1/(coatTipWide*t)), c.seed+4))
	return t * full * (1 + c.ragged*(d-1))
}

func (c *Coat) Dist(p Vec) float64 { return c.Under(p, math.Inf(1)) }

func (c *Coat) Under(p Vec, lose float64) float64 {
	if far := boxDist(p, c.lo, c.hi); far > lose {
		return far
	}
	return beyond(max(c.height(p)-c.depth(p), -c.within(p)-c.skirt()), p, c.lo, c.hi)
}

// inside bounds within over the ball of radius r about p.
func (c *Coat) inside(p Vec, r float64) span {
	// The ellipsoid's own measure k moves by at most r over the least radius, and the metres in from its edge are from small to large times 1 - k.
	k, dk := norm(c.local(p)), r/c.small
	e := span{1 - k - dk, min(1, 1-k+dk)}
	in := span{e.lo * c.small, e.hi * c.large}
	if e.lo < 0 {
		in.lo = e.lo * c.large
	}
	if e.hi < 0 {
		in.hi = e.hi * c.small
	}
	return in
}

func (c *Coat) Interval(p Vec, r float64) (lo, hi float64) {
	box := boxDist(p, c.lo, c.hi)
	h := c.heights(p, r)
	in := c.inside(p, r)
	full := span{c.ease(in.lo - c.fray()), c.ease(in.hi + c.fray())}
	vary := c.ragged * (coatHigh - 1)
	d := span{min(full.lo, full.lo*(1-vary)), max(full.hi, full.hi*(1+vary))}
	low, high := max(h.lo-c.thickness*d.hi, -in.hi-c.skirt()), max(h.hi-c.thickness*d.lo, -in.lo-c.skirt())
	return least(low, box, r), most(high, p, c.lo, c.hi, r)
}

func (c *Coat) Bounds() (lo, hi Vec) { return c.lo, c.hi }

func (c *Coat) Thickness() float64 { return c.thickness }

func (c *Coat) Thickened(least float64) Layer {
	if c.thickness >= least {
		return c
	}
	d := *c
	d.thickness, d.reach = least, least
	grow := max(coatHigh*(least-c.thickness), d.skirt()-c.skirt())
	for k := range 3 {
		d.lo[k] -= grow
		d.hi[k] += grow
	}
	return &d
}

func (c *Coat) Over(s Solid) Layer {
	d := *c
	d.solid = s
	return &d
}

func (c *Coat) Ground(p Vec) Vec {
	_, q := c.over(p)
	return q
}

func (c *Coat) Seam(Vec) Seam          { return Seam{} }
func (c *Coat) Fine(Vec, float64) Fine { return Fine{} }

// mix is a well spread hash of a cell.
func mix(x, y, z int64, seed uint64) uint64 {
	h := seed*0x9e3779b97f4a7c15 ^ uint64(x)*0xbf58476d1ce4e5b9 ^ uint64(y)*0x94d049bb133111eb ^ uint64(z)*0xd6e8feb86659fd93
	h ^= h >> 32
	h *= 0xd6e8feb86659fd93
	h ^= h >> 29
	h *= 0xbf58476d1ce4e5b9
	return h ^ h>>32
}

// noise is smooth noise from -1 to 1 with a feature for each unit.
func noise(p Vec, seed uint64) float64 {
	var i [3]int64
	var f Vec
	for k := range 3 {
		fl := math.Floor(p[k])
		i[k], f[k] = int64(fl), smooth(p[k]-fl)
	}
	sum := 0.0
	for c := range 8 {
		w := 1.0
		var at [3]int64
		for k := range 3 {
			if c>>k&1 == 1 {
				at[k], w = i[k]+1, w*f[k]
			} else {
				at[k], w = i[k], w*(1-f[k])
			}
		}
		sum += w * (float64(mix(at[0], at[1], at[2], seed)>>11)/(1<<52) - 1)
	}
	return sum
}

// tuft is how far p lies from the middle of the nearest tuft of a field with one for each unit, 0 at it and at most 1, rising with the square of the distance so that tufts are round on top and meet in creases.
func tuft(p Vec, seed uint64) float64 {
	var i [3]int64
	for k := range 3 {
		i[k] = int64(math.Floor(p[k]))
	}
	best := 1.0
	for c := range 27 {
		at := [3]int64{i[0] + int64(c%3) - 1, i[1] + int64(c/3%3) - 1, i[2] + int64(c/9) - 1}
		h := mix(at[0], at[1], at[2], seed)
		d := 0.0
		for k := range 3 {
			o := float64(at[k]) + .5 + .8*(float64(h>>(21*k)&0x1fffff)/0x200000-.5) - p[k]
			d += float64(o * o)
		}
		best = min(best, d)
	}
	return best
}
