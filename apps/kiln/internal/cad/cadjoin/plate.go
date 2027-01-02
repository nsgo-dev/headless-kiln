package cadjoin

import (
	"cmp"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// region is a stretch of a part's surface that is flat enough to lay heads on, with a frame: u along its longest edge, v across and n out.
type region struct {
	o, u, v, n cadcore.Vec3
	lo, hi     cadcore.Vec2
	// low and high are how far the surface lies under and over the frame.
	low, high float64
	area      float64
}

const (
	// flatCos is how far a face may turn from the one its region began with.
	flatCos = .985
	// mostRegions is how many of a part's regions are tried, the largest first.
	mostRegions = 14
	// leastCells and mostCells bound the grid a face is tried on.
	leastCells, mostCells = 9, 56
)

var noBox = cadcore.Vec2{X: math.Inf(1), Y: math.Inf(1)}

func (a *region) widen(q cadcore.Vec2) {
	a.lo.X, a.lo.Y = min(a.lo.X, q.X), min(a.lo.Y, q.Y)
	a.hi.X, a.hi.Y = max(a.hi.X, q.X), max(a.hi.Y, q.Y)
}

// regions are the flat stretches of part i, the largest first.
func (j *joiner) regions(i int) []region {
	if r, ok := j.faces[i]; ok {
		return r
	}
	m := j.parts[i].Mesh
	normal := make([]cadcore.Vec3, len(m.Faces))
	size := make([]float64, len(m.Faces))
	beside := make(map[cadcore.EdgeKey][]int, 2*len(m.Faces))
	order := make([]int, len(m.Faces))
	for f := range m.Faces {
		vs := m.Faces[f].Verts
		n := m.FaceNormalArea(vs)
		size[f] = n.Len() / 2
		normal[f], order[f] = n.Norm(), f
		for k, a := range vs {
			e := cadcore.MakeEdgeKey(a, vs[(k+1)%len(vs)])
			beside[e] = append(beside[e], f)
		}
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(size[b], size[a]) })
	in := make([]int, len(m.Faces))
	least := math.Pow(leastHead*j.scale(i), 2)
	var out []region
	groups := 0
	for _, seed := range order {
		if in[seed] != 0 || size[seed] == 0 {
			continue
		}
		groups++
		id := groups
		in[seed] = id
		group := []int{seed}
		for k := 0; k < len(group); k++ {
			vs := m.Faces[group[k]].Verts
			for q, a := range vs {
				for _, f := range beside[cadcore.MakeEdgeKey(a, vs[(q+1)%len(vs)])] {
					if in[f] == 0 && size[f] > 0 && normal[f].Dot(normal[seed]) > flatCos {
						in[f] = id
						group = append(group, f)
					}
				}
			}
		}
		r := region{}
		for _, f := range group {
			r.n = r.n.Add(normal[f].Scale(size[f]))
			r.area += size[f]
		}
		if r.area < least {
			continue
		}
		r.n = r.n.Norm()
		r.o = m.Verts[m.Faces[seed].Verts[0]]
		r.u, r.v = across(r.n)
		box := func() {
			r.lo, r.hi = noBox, noBox.Scale(-1)
			for _, f := range group {
				for _, a := range m.Faces[f].Verts {
					h := m.Verts[a].Sub(r.o).Dot(r.n)
					r.low, r.high = max(r.low, -h), max(r.high, h)
					r.widen(r.flat(m.Verts[a]))
				}
			}
		}
		box()
		// The longest straight edge gives the region its direction, and one that is round keeps the level one.
		var long cadcore.Vec3
		for _, f := range group {
			vs := m.Faces[f].Verts
			for q, a := range vs {
				b := vs[(q+1)%len(vs)]
				inner := slices.ContainsFunc(beside[cadcore.MakeEdgeKey(a, b)], func(g int) bool { return g != f && in[g] == id })
				if d := m.Verts[b].Sub(m.Verts[a]); !inner && d.LenSq() > long.LenSq()*(1+1e-9) {
					long = d
				}
			}
		}
		if long.Len() > .3*r.hi.Sub(r.lo).Len() {
			if u := long.Sub(r.n.Scale(long.Dot(r.n))).Norm(); u.LenSq() > 0 {
				r.u, r.v = u, r.n.Cross(u)
				box()
			}
		}
		out = append(out, r)
	}
	slices.SortStableFunc(out, func(a, b region) int { return cmp.Compare(b.area, a.area) })
	out = out[:min(len(out), mostRegions)]
	j.faces[i] = out
	return out
}

func (r *region) flat(p cadcore.Vec3) cadcore.Vec2 {
	d := p.Sub(r.o)
	return cadcore.Vec2{X: d.Dot(r.u), Y: d.Dot(r.v)}
}

func (r *region) solid(q cadcore.Vec2) cadcore.Vec3 {
	return r.o.Add(r.u.Scale(q.X)).Add(r.v.Scale(q.Y))
}

// face is a region of plate that base bears on from behind, where it was tried.
type face struct {
	*region
	j           *joiner
	plate, base int
	// scale is the joint's (joiner.scale).
	scale float64
	// near are the parts that may stand in the way of a head.
	near []int
	// slant is the least cosine between the face and what lies behind it.
	slant float64
	// held bounds the places that hold, full is their share of that box, and thick how thick the plate is there.
	held  region
	full  float64
	thick float64
	// ledge is whether the face is what other parts leave free of a top they stand on.
	ledge bool
	// line is the number of the boards it shares its lines of nails with, 0 for none.
	line int
}

// spot is where a head could stand.
type spot struct {
	p cadcore.Vec3
	// deep is how far under p the base begins.
	deep float64
}

// clearOf is how much room a head needs over it, as a share of the joint's scale: nobody sees one closer under another part, nor could drive it.
const clearOf = .012

// on finds the surface of the plate at q and says whether a head there would be seen and go through the plate into what lies behind.
func (f *face) on(q cadcore.Vec2) (spot, bool) {
	j := f.j
	skin, eps, room := 1e-6*j.diag, bearGap*f.scale, clearOf*f.scale
	top := f.solid(q).Add(f.n.Scale(f.high + eps))
	hit := j.tree(f.plate).Raycast(top, f.n.Neg(), 0, f.high+f.low+2*eps)
	if !hit.Hit || hit.Normal.Dot(f.n) < .9 {
		return spot{}, false
	}
	p := hit.Point
	for _, k := range f.near {
		if j.tree(k).Raycast(p, f.n, -skin/1000, room).Hit {
			return spot{}, false
		}
	}
	if j.tree(f.plate).Raycast(p, f.n, skin, room).Hit {
		return spot{}, false
	}
	down := f.n.Neg()
	back := j.tree(f.plate).Raycast(p, down, skin, 2*j.diag)
	if !back.Hit {
		return spot{}, false
	}
	into := j.tree(f.base).Raycast(p, down, skin, back.Dist+eps)
	if !into.Hit || into.Normal.Dot(f.n) < f.slant {
		return spot{}, false
	}
	// Behind the plate there has to be enough to hold.
	out := j.tree(f.base).Raycast(p, down, into.Dist+skin, 2*j.diag)
	if !out.Hit || out.Dist < max(into.Dist, back.Dist)+.25*into.Dist {
		return spot{}, false
	}
	return spot{p, into.Dist}, true
}

// covered reports whether another part stands on the plate at q, or goes through it there.
func (f *face) covered(q cadcore.Vec2) bool {
	j, eps := f.j, bearGap*f.scale
	top := f.solid(q).Add(f.n.Scale(f.high + eps))
	hit := j.tree(f.plate).Raycast(top, f.n.Neg(), 0, f.high+f.low+2*eps)
	if !hit.Hit {
		return false
	}
	return slices.ContainsFunc(f.near, func(k int) bool {
		// The way up from inside a part first meets it from within.
		up := j.tree(k).Raycast(hit.Point, f.n, -1e-9*j.diag, 2*j.diag)
		return up.Hit && (up.Dist < clearOf*f.scale || up.Normal.Dot(f.n) > 0)
	})
}

// try looks for the places of region r of plate that base bears on from behind.
func (j *joiner) try(plate, base int, r *region, slant float64) (*face, bool) {
	f := &face{region: r, j: j, plate: plate, base: base, scale: j.scale(plate, base), slant: slant, held: region{lo: noBox, hi: noBox.Scale(-1)}}
	// The window is where the base lies behind the region.
	win, back := region{lo: noBox, hi: noBox.Scale(-1)}, math.Inf(1)
	bb := j.boxes[base]
	for c := range 8 {
		p := bb.Min
		for a := range 3 {
			if c>>a&1 == 1 {
				p.SetAxis(a, bb.Max.Axis(a))
			}
		}
		win.widen(r.flat(p))
		back = min(back, p.Sub(r.o).Dot(r.n))
	}
	lo := cadcore.Vec2{X: max(win.lo.X, r.lo.X), Y: max(win.lo.Y, r.lo.Y)}
	hi := cadcore.Vec2{X: min(win.hi.X, r.hi.X), Y: min(win.hi.Y, r.hi.Y)}
	if lo.X >= hi.X || lo.Y >= hi.Y || back > 0 {
		return nil, false
	}
	box := cadcore.EmptyBBox()
	for _, q := range []cadcore.Vec2{lo, {X: lo.X, Y: hi.Y}, {X: hi.X, Y: lo.Y}, hi} {
		p := r.solid(q)
		box.Expand(p.Add(r.n.Scale(r.high + clearOf*f.scale)))
		box.Expand(p.Sub(r.n.Scale(r.low)))
	}
	for k := range j.parts {
		if k != plate && cadcore.BoxesOverlap(j.boxes[k], box, 0) {
			f.near = append(f.near, k)
		}
	}
	size := hi.Sub(lo)
	cell := .006 * f.scale
	nu, nv := min(max(int(size.X/cell), leastCells), mostCells), min(max(int(size.Y/cell), leastCells), mostCells)
	half := cadcore.Vec2{X: size.X / float64(nu) / 2, Y: size.Y / float64(nv) / 2}
	var deep []float64
	covered := 0
	for a := range nu {
		for b := range nv {
			q := cadcore.Vec2{X: lo.X + float64(2*a+1)*half.X, Y: lo.Y + float64(2*b+1)*half.Y}
			if r.n.Y > .5 && f.covered(q) {
				covered++
			} else if s, ok := f.on(q); ok {
				deep = append(deep, s.deep)
				f.held.widen(q.Sub(half))
				f.held.widen(q.Add(half))
			}
		}
	}
	if len(deep) < 3 {
		return nil, false
	}
	slices.Sort(deep)
	f.thick = deep[len(deep)/2]
	ext := f.held.hi.Sub(f.held.lo)
	f.full = float64(4*len(deep)) * half.X * half.Y / (ext.X * ext.Y)
	if free, wide := ext.X, r.hi.X-r.lo.X; 3*covered > nu*nv {
		if w := r.hi.Y - r.lo.Y; w < wide {
			free, wide = ext.Y, w
		}
		f.ledge = free < .6*wide
	}
	return f, true
}

// plate finds the face of a whose heads go through it into b, or the other way round, whichever is the thinner.
func (j *joiner) plate(a, b int, want *Want) *face {
	var best *face
	for _, p := range [][2]int{{a, b}, {b, a}} {
		plate, base := p[0], p[1]
		slant := .4
		if want == nil {
			if s := j.parts[plate].Stuff; s == Stone || s == Living || s == Hard {
				continue
			}
			slant = .9
		}
		rs := j.regions(plate)
		for i := range rs {
			r := &rs[i]
			// Nobody sees the underside, so heads there only cost triangles.
			if r.n.Y < -.5 && want == nil {
				continue
			}
			f, ok := j.try(plate, base, r, slant)
			if ok && (want != nil || f.sound()) && (best == nil || f.better(best)) {
				best = f
			}
		}
	}
	return best
}

// sound reports whether a plate is one to fasten unasked: thinner than it is wide, no block that only lies on something, no sill that what stands on it holds down, and without heads of its own.
func (f *face) sound() bool {
	if f.ledge {
		return false
	}
	ext := f.hi.Sub(f.lo)
	wide := min(ext.X, ext.Y)
	if f.low+f.high > .03*wide {
		// One side of something round.
		return false
	}
	if f.j.parts[f.plate].Stuff != Wood {
		if f.thick > .4*wide {
			return false
		}
		// The author has laid heads on it already.
		if slices.ContainsFunc(f.near, func(k int) bool {
			return f.j.parts[k].Stuff.metal() && f.j.boxes[k].Size().Len() < .45*wide
		}) {
			return false
		}
	}
	return f.thick <= 1.05*wide
}

// better reports whether heads on f serve better than on g.
func (f *face) better(g *face) bool {
	if a, b := f.thick, g.thick; a < .8*b || b < .8*a {
		return a < b
	}
	return f.area > 1.01*g.area
}

// sizes are how wide a head of each kind is, as shares of the width of its face and of the plate's thickness, how many of its widths the heads stand apart, and into how many spaces they part a side at most.
var sizes = map[Kind]struct {
	wide, thick, pitch float64
	spans              int
}{
	Screw: {.28, .9, 14, 3},
	Nail:  {.24, 1.1, 9, 2},
	Bolt:  {.42, 1.6, 9, 3},
	Rivet: {.28, 2.4, 7, 10},
	Peg:   {.34, .8, 12, 2},
}

// heading is what goes on a face: heads of one kind and size, pitch apart, which part a side into spans spaces at most.
type heading struct {
	kind  Kind
	like  int
	size  float64
	pitch float64
	spans int
	count int
	// round is whether nails have round heads.
	round bool
}

// heading is what suits f, or what is wanted on it; its kind is empty where nothing does.
func (f *face) heading(want *Want) heading {
	j := f.j
	ext := f.held.hi.Sub(f.held.lo)
	wide, long := min(ext.X, ext.Y), max(ext.X, ext.Y)
	p, b := &j.parts[f.plate], &j.parts[f.base]
	kind, like := headKind(p.Stuff, b.Stuff, f.thick/wide, j.opts.Metal, f.plate, f.base)
	count, size := 0, 0.0
	if want != nil {
		if want.Kind != "" {
			kind, like = want.Kind, f.likeFor(want.Kind)
		} else if kind == "" {
			kind = Screw
			if !p.Stuff.metal() && !b.Stuff.metal() {
				if kind = Peg; j.opts.Metal {
					kind = Nail
				}
			}
			like = f.likeFor(kind)
		}
		count, size = want.Count, want.Size
	}
	if kind == "" {
		return heading{}
	}
	s := sizes[kind]
	space := leastSpace * f.scale
	if kind == Rivet {
		space = 0
	}
	if kind == Nail && (p.Stuff == Soft || b.Stuff == Soft) {
		// Tacks along a hem.
		s.spans, s.pitch, space = 9, 7, 0
	}
	if size == 0 {
		share := s.wide
		if long < 2.2*wide && wide < .03*f.scale {
			// The only one, in the middle, may be wider.
			share *= 1.7
		}
		thick := s.thick * f.thick
		switch kind {
		case Peg:
			if thick = max(thick, .5*wide); long < 1.25*wide && f.full < .87 {
				// The end of a round leg, which comes through.
				share, thick = .8, .8*wide
			}
		case Rivet, Bolt:
			// A thin sheet still takes a head wide enough to be seen.
			thick = max(thick, 2*leastHead*f.scale)
		}
		if size = min(share*wide, thick, mostHead*f.scale); size < leastHead*f.scale {
			return heading{}
		}
		// A head as small as the real one would be lost in a picture of the whole.
		size = max(snap(size), min(seenHead*f.scale, .28*wide))
	}
	if size > .9*wide {
		return heading{}
	}
	round := kind == Nail && (j.opts.Round || want != nil && want.Round || p.Stuff == Soft || b.Stuff == Soft)
	return heading{kind, like, size, max(s.pitch*size, space), s.spans, count, round}
}

// lay puts the heads of h on f, at the places given or else where f has them.
func (f *face) lay(h heading, at []cadcore.Vec2) []Joint {
	j := f.j
	if at == nil {
		at = f.places(h.kind, h.size, h.pitch, h.spans, h.count)
	}
	at = f.onPlanks(at, h)
	look := h.kind
	if h.round {
		look = stud
	}
	out := cadcore.NewPolyMesh()
	heads := 0
	var feet [][2]cadcore.Vec3
	for i, q := range at {
		s, ok := f.fits(q, h.size/2)
		if !ok {
			continue
		}
		sink := .25 * h.size
		if h.kind == Peg {
			// A plug is longer than it is wide, so that its grain is that of a stick and not of the board.
			sink = max(sink, min(1.3*h.size, 1.2*s.deep))
		}
		turn := 2 * math.Pi * unit("turn", f.plate, i+97*f.base)
		out.Merge(stand(headMesh(look, h.size/2, sink, turn, len(j.heads)), s.p, f.n))
		j.heads = append(j.heads, taken{s.p, h.size / 2, f})
		feet = append(feet, [2]cadcore.Vec3{s.p, f.n})
		heads++
	}
	if heads == 0 {
		return nil
	}
	return []Joint{{A: f.plate, B: f.base, Kind: h.kind, Heads: heads, Mesh: out, Feet: feet, Like: h.like}}
}

// onPlanks moves the heads at the places at to the middle of the planks they are on, and leaves out those on one too narrow for a head. A number that is asked for is kept, clear of the seams.
func (f *face) onPlanks(at []cadcore.Vec2, h heading) []cadcore.Vec2 {
	b := f.j.parts[f.plate].Planks
	if b == nil || math.Abs(b.Across.Dot(f.n)) > .3 {
		return at
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, v := range f.j.parts[f.plate].Mesh.Verts {
		lo, hi = min(lo, v.Dot(b.Across)), max(hi, v.Dot(b.Across))
	}
	way := cadcore.Vec2{X: f.u.Dot(b.Across), Y: f.v.Dot(b.Across)}
	way = way.Scale(1 / way.Dot(way))
	out := make([]cadcore.Vec2, 0, len(at))
	for _, q := range at {
		x := f.solid(q).Dot(b.Across)
		seam := b.At + b.Width*math.Floor((x-b.At)/b.Width)
		from, to := max(lo, seam), min(hi, seam+b.Width)
		if to-from < 1.8*h.size {
			continue
		}
		mid := q.Add(way.Scale((from+to)/2 - x))
		if _, ok := f.on(mid); h.count > 0 || !ok {
			// It only bears on a part of this plank, or the file says how many there are.
			mid = q.Add(way.Scale(min(max(x, from+.9*h.size), to-.9*h.size) - x))
		}
		out = append(out, mid)
	}
	return out
}

// likeFor is the part whose material a head of kind k has that the file asks for.
func (f *face) likeFor(k Kind) int {
	p, b := f.j.parts[f.plate].Stuff, f.j.parts[f.base].Stuff
	switch {
	case k == Peg && p != Wood && b == Wood:
		return f.base
	case k == Peg, p.metal():
		return f.plate
	case b.metal():
		return f.base
	}
	return -1
}

// crowded reports whether a head of radius r at p, one of those on f, stands too near to another.
func (j *joiner) crowded(p cadcore.Vec3, r float64, f *face) bool {
	return slices.ContainsFunc(j.heads, func(t taken) bool {
		room := 1.15
		if t.on != f && (f.line == 0 || t.on.line != f.line) {
			// Two joints that meet at a corner do with the heads of one there.
			room = 2.4
		}
		return t.at.Sub(p).Len() < room*(t.r+r)
	})
}

// fits is where on the surface a head of radius r stands at q, if it lies flat there and nothing is in its way.
func (f *face) fits(q cadcore.Vec2, r float64) (spot, bool) {
	s, ok := f.on(q)
	if !ok {
		return s, false
	}
	if f.j.crowded(s.p, r, f) {
		return s, false
	}
	for k := range 8 {
		sin, cos := math.Sincos(math.Pi * float64(k) / 4)
		p := s.p.Add(f.u.Scale(1.02 * r * cos)).Add(f.v.Scale(1.02 * r * sin)).Add(f.n.Scale(r))
		hit := f.j.tree(f.plate).Raycast(p, f.n.Neg(), 0, 1.3*r)
		if !hit.Hit || hit.Dist < .8*r {
			return s, false
		}
		for _, o := range f.near {
			if f.j.tree(o).Raycast(p, f.n.Neg(), 0, hit.Dist-1e-6*f.j.diag).Hit {
				return s, false
			}
		}
	}
	return s, true
}

// leastSpace is how far heads stand apart at least, as a share of the joint's scale, so that a model of many boards is not all nails.
const leastSpace = .16

// places are where heads of width d go, about pitch apart: one in the middle of a small face, a row along a narrow one, and else round its rim.
func (f *face) places(kind Kind, d, pitch float64, spans, count int) []cadcore.Vec2 {
	ext, mid := f.held.hi.Sub(f.held.lo), f.held.lo.Add(f.held.hi).Scale(.5)
	along, over := cadcore.Vec2{X: 1}, cadcore.Vec2{Y: 1}
	long, wide := ext.X, ext.Y
	if wide > long {
		along, over, long, wide = over, along, wide, long
	}
	in := func(side float64) float64 { return min(max(1.15*d, min(.1*side, 2.5*d)), side/2) }
	parts := func(side float64) int { return min(max(int(math.Round(side/pitch)), 1), spans) }
	// at is a place a and b from the middle, where a nail is never quite.
	var out []cadcore.Vec2
	at := func(a, b float64) {
		if i := len(out); kind == Nail {
			a, b = a+.15*d*(unit("along", f.plate, i)-.5), b+.15*d*(unit("over", f.plate, i)-.5)
		}
		out = append(out, mid.Add(along.Scale(a)).Add(over.Scale(b)))
	}
	if count == 1 || count == 0 && long < 3.4*d {
		at(0, 0)
		return out
	}
	// A strap has one row, and only boards take two heads at each end.
	strap := kind != Nail && kind != Peg && long > 4.5*wide && wide < 8*d
	if count == 2 || strap || wide < 3.6*d || count > 0 && wide < 4.5*d && long > 2*wide {
		half := long/2 - in(long)
		n := parts(2*half) + 1
		if count > 0 {
			n = count
		}
		for i := range n {
			at(-half+2*half*float64(i)/float64(n-1), 0)
		}
		return out
	}
	if f.full < .93 {
		if rim := f.rim(mid, d, pitch, spans, count); rim != nil {
			return rim
		}
	}
	ha, hb := long/2-in(long), wide/2-in(wide)
	na, nb := parts(2*ha), parts(2*hb)
	if count > 0 {
		// The corners first and the rest along the longer sides.
		na, nb = max((count-2)/2, 1), 1
	}
	for i := range na + 1 {
		a := -ha + 2*ha*float64(i)/float64(na)
		at(a, -hb)
		at(a, hb)
	}
	for i := 1; i < nb; i++ {
		b := -hb + 2*hb*float64(i)/float64(nb)
		at(-ha, b)
		at(ha, b)
	}
	return out
}

// rim follows the edge of a face that is no rectangle, all of which is seen from its middle mid.
func (f *face) rim(mid cadcore.Vec2, d, pitch float64, spans, count int) []cadcore.Vec2 {
	const steps = 72
	reach := f.held.hi.Sub(f.held.lo).Len() / 2
	var line [steps]cadcore.Vec2
	var run [steps + 1]float64
	for i := range steps {
		sin, cos := math.Sincos(2 * math.Pi * float64(i) / steps)
		dir := cadcore.Vec2{X: cos, Y: sin}
		// From outside in, so that a ring round something else is found as well.
		r, step := reach, reach/24
		for ; r > 0; r -= step {
			if _, ok := f.on(mid.Add(dir.Scale(r))); ok {
				break
			}
		}
		for range 6 {
			step /= 2
			if _, ok := f.on(mid.Add(dir.Scale(r + step))); ok {
				r += step
			}
		}
		if r < 1.3*d {
			return nil
		}
		line[i] = mid.Add(dir.Scale(r - 1.2*d))
	}
	for i := range steps {
		run[i+1] = run[i] + line[(i+1)%steps].Sub(line[i]).Len()
	}
	n := count
	if n == 0 {
		n = min(max(2*int(math.Round(run[steps]/pitch/2)), 4), 2*spans+2)
	}
	out := make([]cadcore.Vec2, 0, n)
	k := 0
	for i := range n {
		// Half a space off the axis, where the halves of a model often meet.
		want := run[steps] * (float64(i) + .5) / float64(n)
		for run[k+1] < want {
			k++
		}
		t := (want - run[k]) / (run[k+1] - run[k])
		out = append(out, between(line[k], line[(k+1)%steps], t))
	}
	return out
}
