package sceneplume

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/raytree"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
)

// Plumage is the feathers of one wing, fan, plume or coat, as one layer of a sculpt whose surface is the mesh they are made of.
type Plumage struct {
	Shape    string
	feathers []*feather
	// crystals are what it is made of instead where its shape is Crystals, and breadth how broad the broadest of them is.
	crystals []*crystal
	breadth  float64
	arm      func(v, angle float64) Vec
	mesh     mesh
	tree     *raytree.Tree
	lo, hi   Vec
	size     float64
	// deep is the depth of the thickest vane, and longest the length of the longest.
	deep    float64
	longest float64
	palette palette
	art     Art
	plate   bool
	scale   bool
	// fold is the outline of a wing that is folded, and lies the sheet it is in.
	fold *closed
	lies *sheet
	lid  *lid
	// grown lays the feathers anew, larger by a factor, where that makes them fewer.
	grown func(by float64) (*Plumage, error)
	by    float64
	level int
}

var _ scenelay.Layer = (*Plumage)(nil)

// limb adds the closed tube whose skin is at at, v of the way along it and angle round it.
func (p *Plumage) limb(at func(v, angle float64) Vec) { p.arm = at }

// putArm adds the limb to the mesh.
func (p *Plumage) putArm(at func(v, angle float64) Vec) {
	const rings, segs = 14, 8
	m := &p.mesh
	first, from := len(m.pos), len(m.idx)
	var ends [2]Vec
	for i := range rings {
		v := float64(i) / (rings - 1)
		for k := range segs {
			q := at(v, 2*math.Pi*float64(k)/segs)
			m.pos, m.uv = append(m.pos, q), append(m.uv, vec2{v, 0})
			if i == 0 {
				ends[0] = add(ends[0], mul(q, 1./segs))
			}
			if i == rings-1 {
				ends[1] = add(ends[1], mul(q, 1./segs))
			}
		}
	}
	m.pos, m.uv = append(m.pos, ends[0], ends[1]), append(m.uv, vec2{}, vec2{1, 0})
	tri := func(a, b, c int) {
		m.idx = append(m.idx, uint32(first+a), uint32(first+b), uint32(first+c))
		m.owner, m.top = append(m.owner, -1), append(m.top, true)
	}
	for k := range segs {
		n := (k + 1) % segs
		for i := 0; i+1 < rings; i++ {
			a, b := i*segs, (i+1)*segs
			tri(a+k, a+n, b+k)
			tri(b+k, a+n, b+n)
		}
		tri(rings*segs, n, k)
		tri(rings*segs+1, (rings-1)*segs+k, (rings-1)*segs+n)
	}
	// The sign of the volume tells whether the triangles look outwards.
	volume := 0.0
	for t := from; t < len(m.idx); t += 3 {
		a, b, c := sub(m.pos[m.idx[t]], ends[0]), sub(m.pos[m.idx[t+1]], ends[0]), sub(m.pos[m.idx[t+2]], ends[0])
		volume += dot(a, cross(b, c))
	}
	if volume < 0 {
		for t := from; t < len(m.idx); t += 3 {
			m.idx[t+1], m.idx[t+2] = m.idx[t+2], m.idx[t+1]
		}
	}
	m.normals(first, from, Vec{0, 1, 0})
}

// ready finishes the feathers and makes their mesh, in all its detail.
func (p *Plumage) ready(s *Spec, size float64) (*Plumage, error) {
	p.size, p.plate, p.scale = size, s.plate(), s.scale()
	for _, f := range p.feathers {
		if p.plate {
			f.blunt, f.thick, f.camber, f.metal, f.soft = f.blunt*1.25, f.thick*1.5, 0, true, 0
		}
		if p.scale {
			// A scale is thick, domed and comes to a blunt point.
			f.tip, f.blunt, f.thick, f.camber, f.soft = .62, 1.55, f.thick*1.6, .2*f.half[1], 0
			if f.broad {
				f.tip, f.blunt, f.camber = .34, 2.4, 0
			}
		}
		if f.root == (Vec{}) {
			f.root = f.at(0, 0, 0)
		}
		p.deep, p.longest = max(p.deep, 1.5*f.thick), max(p.longest, f.length)
	}
	p.build(0)
	for _, q := range p.mesh.pos {
		for k := range q {
			if math.IsNaN(q[k]) || math.IsInf(q[k], 0) {
				return nil, &Error{Key: "pos", Own: true, Msg: "the feathers come out without a place", Fix: "check pos, length and the body the feathers are on"}
			}
		}
	}
	return p, nil
}

// build makes the mesh of the feathers at a level of detail, and the tree that finds the nearest of them.
func (p *Plumage) build(level int) {
	p.mesh, p.level = mesh{}, level
	if p.arm != nil {
		p.putArm(p.arm)
	}
	for i, f := range p.feathers {
		p.mesh.put(f, int32(i), level)
	}
	for i, g := range p.crystals {
		p.mesh.grown(g, int32(i))
	}
	if p.breadth = p.Breadth(); p.breadth > 0 {
		p.deep = p.breadth / 2
	}
	p.lo, p.hi = Vec{math.Inf(1), math.Inf(1), math.Inf(1)}, Vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, q := range p.mesh.pos {
		for k := range q {
			p.lo[k], p.hi[k] = min(p.lo[k], q[k]), max(p.hi[k], q[k])
		}
	}
	ids := make([]int, len(p.mesh.idx)/3)
	for i := range ids {
		ids[i] = i
	}
	p.tree = raytree.Build(ids, p.corners)
}

// Triangles is how many the feathers are made of.
func (p *Plumage) Triangles() int { return len(p.mesh.idx) / 3 }

// Fit makes the plumages of a sculpt of at most budget triangles together, count telling how many of each there are: each vane of fewer, and then the feathers of the bodies and the coverts larger and so fewer. A budget of 0 is none. What no such change brings down stays over it.
func Fit(all []*Plumage, count []int, budget int) error {
	total := func() (n int) {
		for i, p := range all {
			n += count[i] * p.Triangles()
		}
		return n
	}
	for _, p := range all {
		// An earlier fit may have left fewer.
		if p.by > 1 {
			if err := p.grow(1); err != nil {
				return err
			}
		}
		if p.level > 0 {
			p.build(0)
		}
	}
	if budget <= 0 {
		return nil
	}
	for level := 1; level < len(levels) && total() > budget; level++ {
		for _, p := range all {
			if len(p.crystals) == 0 {
				p.build(level)
			}
		}
	}
	for by := 1.25; by < 4 && total() > budget; by *= 1.25 {
		for _, p := range all {
			if p.grown == nil {
				continue
			}
			if err := p.grow(by); err != nil {
				return err
			}
		}
	}
	return nil
}

// grow lays the feathers of a coat or a spread wing anew, by times as large as they are written, at the level of detail they have.
func (p *Plumage) grow(by float64) error {
	q, err := p.grown(by)
	if err != nil {
		return err
	}
	level, art, grown := p.level, p.art, p.grown
	*p = *q
	p.art, p.grown, p.by = art, grown, by
	// The tree asks the plumage it was made for, which was q.
	p.build(level)
	return nil
}

func (p *Plumage) corners(t int) (a, b, c Vec) {
	m := &p.mesh
	return m.pos[m.idx[3*t]], m.pos[m.idx[3*t+1]], m.pos[m.idx[3*t+2]]
}

// Mesh is the surface of every feather: positions, normals and triangles. A feather that lies on others or on the body has its upper side alone.
func (p *Plumage) Mesh() (pos, nrm []Vec, idx []uint32) { return p.mesh.pos, p.mesh.nrm, p.mesh.idx }

// Feathers is how many feathers there are.
func (p *Plumage) Feathers() int { return len(p.feathers) }

// spot is the place of the surface nearest a point: the triangle, the point on it, and the shares of its corners there.
type spot struct {
	tri int
	at  Vec
	w   Vec
	d2  float64
}

// facing is the place nearest q, which is on the mesh, among those close to it that look the way n does, or the nearest of all when none do: along an edge both sides of a vane are as near.
func (p *Plumage) facing(q, n Vec) spot {
	looks := func(id int) bool {
		a, b, c := p.corners(id)
		return dot(cross(sub(b, a), sub(c, a)), n) > 0
	}
	first := p.near(q)
	if looks(first.tri) {
		return first
	}
	best := spot{tri: -1, d2: p.deep * p.deep}
	p.tree.Nearest(q, func(id int) float64 {
		if !looks(id) {
			return best.d2
		}
		a, b, c := p.corners(id)
		at, w := closest(q, a, b, c)
		d := sub(q, at)
		if d2 := dot(d, d); d2 < best.d2 || d2 == best.d2 && best.tri >= 0 && id < best.tri {
			best = spot{id, at, w, d2}
		}
		return best.d2
	})
	if best.tri < 0 {
		return first
	}
	return best
}

// near is the place nearest q.
func (p *Plumage) near(q Vec) spot {
	best := spot{tri: -1, d2: math.Inf(1)}
	p.tree.Nearest(q, func(id int) float64 {
		a, b, c := p.corners(id)
		at, w := closest(q, a, b, c)
		d := sub(q, at)
		if d2 := dot(d, d); d2 < best.d2 || d2 == best.d2 && id < best.tri {
			best = spot{id, at, w, d2}
		}
		return best.d2
	})
	return best
}

// closest is the point of the triangle a, b, c nearest p and its barycentric coordinates.
func closest(p, a, b, c Vec) (Vec, Vec) {
	ab, ac, ap := sub(b, a), sub(c, a), sub(p, a)
	d1, d2 := dot(ab, ap), dot(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return a, Vec{1, 0, 0}
	}
	bp := sub(p, b)
	d3, d4 := dot(ab, bp), dot(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return b, Vec{0, 1, 0}
	}
	if vc := float64(d1*d4) - float64(d3*d2); vc <= 0 && d1 >= 0 && d3 <= 0 {
		v := d1 / (d1 - d3)
		return add(a, mul(ab, v)), Vec{1 - v, v, 0}
	}
	cp := sub(p, c)
	d5, d6 := dot(ab, cp), dot(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return c, Vec{0, 0, 1}
	}
	if vb := float64(d5*d2) - float64(d1*d6); vb <= 0 && d2 >= 0 && d6 <= 0 {
		w := d2 / (d2 - d6)
		return add(a, mul(ac, w)), Vec{1 - w, 0, w}
	}
	if va := float64(d3*d6) - float64(d5*d4); va <= 0 && d4-d3 >= 0 && d5-d6 >= 0 {
		w := (d4 - d3) / ((d4 - d3) + (d5 - d6))
		return add(b, mul(sub(c, b), w)), Vec{0, 1 - w, w}
	}
	n := cross(ab, ac)
	l := dot(n, n)
	if l == 0 {
		return a, Vec{1, 0, 0}
	}
	v, w := dot(cross(ap, ac), n)/l, dot(cross(ab, ap), n)/l
	return add(a, add(mul(ab, v), mul(ac, w))), Vec{1 - v - w, v, w}
}

// Dist is the distance to the nearest feather, negative within its vane.
func (p *Plumage) Dist(q Vec) float64 {
	s := p.near(q)
	a, b, c := p.corners(s.tri)
	// Farther off the nearest place is often an edge, which says nothing of the side q is on.
	if s.d2 < p.deep*p.deep && dot(sub(q, s.at), cross(sub(b, a), sub(c, a))) < 0 {
		return -math.Sqrt(s.d2)
	}
	return math.Sqrt(s.d2)
}

func (p *Plumage) box(q Vec) float64 {
	var o Vec
	for k := range o {
		o[k] = max(p.lo[k]-q[k], q[k]-p.hi[k], 0)
	}
	return norm(o)
}

func (p *Plumage) Under(q Vec, lose float64) float64 {
	if d := p.box(q); d >= lose {
		return d
	}
	return p.Dist(q)
}

func (p *Plumage) Interval(q Vec, r float64) (lo, hi float64) {
	d := p.Dist(q)
	return d - r, d + r
}

func (p *Plumage) Bounds() (lo, hi Vec) { return p.lo, p.hi }

// Thickness is as much as any grid asks of it: the feathers bring their own mesh.
func (p *Plumage) Thickness() float64                 { return math.Inf(1) }
func (p *Plumage) Thickened(float64) scenelay.Layer   { return p }
func (p *Plumage) Over(scenelay.Solid) scenelay.Layer { return p }
func (p *Plumage) Seam(Vec) scenelay.Seam             { return scenelay.Seam{} }

// Ground is the root of the feather at q, so that a feather moves as one piece with what it grows from.
func (p *Plumage) Ground(q Vec) Vec {
	s := p.near(q)
	if len(p.crystals) > 0 {
		return p.crystals[p.mesh.owner[s.tri]].root
	}
	if f := p.mesh.owner[s.tri]; f >= 0 {
		return p.feathers[f].root
	}
	return q
}

// Size is the length of the wing, fan or plume, or of the longest feather of a plumage.
func (p *Plumage) Size() float64 { return p.size }

// Detail is how wide the finest line the colours draw is: the shaft of a feather.
func (p *Plumage) Detail() float64 {
	w := math.Inf(1)
	for _, f := range p.feathers {
		w = min(w, 2*f.shaftAt(.3))
	}
	return w
}

// OnTop reports whether q is on the upper side of a feather.
func (p *Plumage) OnTop(q Vec) bool { return p.mesh.top[p.near(q).tri] }

// Covers reports whether a feather is within reach of q along the unit vector n.
func (p *Plumage) Covers(q, n Vec, reach float64) bool {
	return p.tree.Any(q, n, 1e-5, reach)
}

// place is where the spot n is on its feather: s, y and the share of the half width, whether that is the upper side, and the feather, nil on a wing's arm.
func (p *Plumage) place(n spot) (f *feather, s, y, t float64, top bool) {
	m := &p.mesh
	var uv vec2
	for k := range 3 {
		for a := range uv {
			uv[a] += m.uv[m.idx[3*n.tri+k]][a] * n.w[k]
		}
	}
	id := m.owner[n.tri]
	if id < 0 {
		return nil, uv[0], uv[1], 0, true
	}
	f, s, y = p.feathers[id], uv[0], uv[1]
	return f, s, y, clamp(y/max(f.edge(s, y), 1e-9), -1, 1), m.top[n.tri]
}

// shaftAt is half the width of the shaft at s.
func (f *feather) shaftAt(s float64) float64 { return .095 * f.half[1] * (1 - .75*s) }

// pitch is how far apart the barbs the maps draw are.
func (f *feather) pitch() float64 { return .022 * f.length }

// Fine is nothing: the relief of feathers is in Normal.
func (p *Plumage) Fine(Vec, float64) scenelay.Fine { return scenelay.Fine{} }

// beside are the ways Beside looks, as the cosine and the sine of the angle round the normal: near the surface, where the step up to the next feather is.
var beside = func() (d [10]vec2) {
	for i := range d {
		d[i][1], d[i][0] = math.Sincos(2 * math.Pi * float64(i) / float64(len(d)))
	}
	return d
}()

// Beside is how close to q, a place of the mesh that looks along n, another feather stands over the one it is on, from 0 as far off as reach to 1 where they touch. Small feathers have narrower seams: they look no further than a share of their own width.
func (p *Plumage) Beside(q, n Vec, reach float64) float64 {
	own := p.mesh.owner[p.facing(q, n).tri]
	if len(p.crystals) > 0 {
		reach = min(reach, .7*p.crystals[own].half)
	} else if own >= 0 {
		reach = min(reach, .35*p.feathers[own].half[1])
	}
	u := off(Vec{0, 1, 0}, n, off(Vec{1, 0, 0}, n, Vec{0, 0, 1}))
	v := cross(n, u)
	const low, up = .94, .34
	at, near := add(q, mul(n, 1e-5)), reach
	other := func(id int) bool { return p.mesh.owner[id] != own }
	for _, d := range beside {
		w := add(mul(add(mul(u, d[0]), mul(v, d[1])), low), mul(n, up))
		if hit, ok := p.tree.ClosestOf(at, w, 0, near, other); ok {
			near = hit.T
		}
	}
	return 1 - near/reach
}

// relief is how high the shaft and the barbs stand, or a plate's bevel and rivets, for maps of a texel's size. In a cast feather the barbs are cut by hand, fewer and deeper.
func (p *Plumage) relief(f *feather, s, y, t float64, top bool, texel float64, cast bool) float64 {
	half := f.half[0]
	if y > 0 {
		half = f.half[1]
	}
	if p.plate {
		bevel := min(max(.12*half, 5*texel), .5*half)
		h := -.35 * .12 * half * (1 - smooth(0, bevel, min((1-math.Abs(t))*half*f.outline(s), (1-s)*f.length)))
		if r := max(.16*half, 3*texel); top && math.Abs(y) < r {
			h += 1.2 * f.thick * (1 + math.Cos(math.Pi*y/r)) / 2
		}
		r := .1 * half
		for _, at := range []float64{.1, .24} {
			if d := math.Hypot((s-at)*f.length, y); d < 2.2*r {
				h = max(h, .8*math.Sqrt(4.84*r*r-d*d))
			}
		}
		return h
	}
	if p.scale {
		// A keel runs down the middle of a scale, and its rim is rounded; a broad plate has the rim alone.
		h := 0.0
		if f.broad {
			half = .4 * f.length
		} else if r := max(.3*half, 3*texel); top && math.Abs(y) < r {
			h = .1 * half * (1 - .6*s) * (1 + math.Cos(math.Pi*y/r)) / 2
		}
		round := min(max(.25*half, 4*texel), half)
		rim := clamp(min((1-math.Abs(t))*f.half[1]*f.outline(s), (1-s)*f.length)/round, 0, 1)
		return h - .1*half*(1-rim)*(1-rim)
	}
	h, pitch, deep := 0.0, f.pitch(), .05
	show := smooth(1.5, 3, pitch/texel)
	if cast {
		pitch, deep = min(1.7*pitch, .2*f.half[1]), .035
		// Barbs of fewer texels would be bars, and a smooth feather with a clear shaft is better than a ribbed one.
		show = smooth(3.5, 5.5, pitch/texel)
	}
	if show > 0 {
		h = deep * pitch * show * math.Sin(2*math.Pi*f.leaves(s, y)*f.length/pitch)
		if cast {
			// The burin runs out before the edge.
			h *= 1 - smooth(.8, .97, math.Abs(t))
		}
	}
	// A shaft thinner than the map draws is wider there and as much lower, so that it stays a line and no string of beads.
	shaft := f.shaftAt(s)
	if cast {
		// The one line a smooth feather has is cut boldly.
		shaft *= 2.2
	}
	r := max(1.3*shaft, 2.5*texel)
	if d := math.Abs(y); d < r {
		lift := .6
		if !top {
			lift = .4
		}
		h += lift * (1 - .7*f.soft) * shaft * (1 + math.Cos(math.Pi*d/r)) / 2
	}
	return h
}

// Normal is the way out of the feather at q, a place of its mesh that looks along n, with the curve of the vane and its relief, both of which the mesh leaves out, as maps of a texel's size show them. The normal of a wing's arm is n.
func (p *Plumage) Normal(q, n Vec, texel float64) Vec { return p.normal(q, n, texel, false) }

// CastNormal is Normal for feathers of metal or stone.
func (p *Plumage) CastNormal(q, n Vec, texel float64) Vec { return p.normal(q, n, texel, true) }

func (p *Plumage) normal(q, n Vec, texel float64, cast bool) Vec {
	if len(p.crystals) > 0 {
		a, b, c := p.corners(p.facing(q, n).tri)
		return unit(cross(sub(b, a), sub(c, a)), n)
	}
	f, s, y, _, top := p.place(p.facing(q, n))
	if f == nil {
		return n
	}
	at := func(s, y float64) Vec {
		t := clamp(y/max(f.edge(clamp(s, 0, .995), y), 1e-9), -1, 1)
		return f.at(s, y, (1-f.soft)*f.high(s, t, top)+p.relief(f, s, y, t, top, texel, cast))
	}
	h := max(.5*texel, 1e-4*f.length)
	if p.plate {
		// A crease in metal turns what it mirrors at once. Over fewer texels than these it would show their steps, a saw-tooth of light and dark along the edge.
		h *= 4
	}
	lo, hi := max(s-h/f.length, 0), min(s+h/f.length, 1)
	left, right := min(max(y-h, -f.edge(s, -1)), y), max(min(y+h, f.edge(s, 1)), y)
	if right-left < .1*h {
		left, right = y-h, y+h
	}
	out := cross(sub(at(hi, y), at(lo, y)), sub(at(s, right), at(s, left)))
	if dot(out, n) < 0 {
		out = mul(out, -1)
	}
	return unit(out, n)
}

// Shade is how much of the shade the feathers throw on each other the maps keep: contour feathers melt into a coat, scales and those of a wing stand apart.
func (p *Plumage) Shade() float64 {
	if p.Shape == "plumage" && !p.plate && !p.scale {
		return .6
	}
	return 1
}
