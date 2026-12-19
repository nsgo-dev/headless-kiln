// Package interact finds where a character uses a prop, the smart-object anchors of `kiln interact`: seats, lean surfaces, handles and ladders read from the prop's triangles and checked for room against a character of a given height.
package interact

import (
	"cmp"
	"math"
	"slices"
	"strconv"
)

// Anchor kinds.
const (
	KindSit          = "sit"
	KindLean         = "lean"
	KindGrab         = "grab"
	KindLadderBottom = "ladder_bottom"
	KindLadderTop    = "ladder_top"
)

// Kinds lists the anchor kinds in the order anchors are sorted and named.
var Kinds = []string{KindSit, KindLean, KindGrab, KindLadderBottom, KindLadderTop}

// kindClip is the `kiln clip` kind a character plays at an anchor of each kind; lean has none.
var kindClip = map[string]string{KindSit: "sit", KindGrab: "interact", KindLadderBottom: "climb", KindLadderTop: "climb"}

// DefaultHeight is the character height in metres anchors are checked against when none is given; seat, hip and reach heights scale from it.
const DefaultHeight = 1.8

// Anchor is one place a character uses the prop. Position is the character's root on the ground when playing Clip: for sit the seated root, whose hips the sit clip puts 0.1 of the height behind it; Forward is the horizontal unit direction the character faces, and Rotation the yaw turning +Z onto it as x, y, z, w; Contact is the point on the prop the character touches, the seat, the surface at hip height, the handle or the rung.
type Anchor struct {
	Name     string     `json:"name"`
	Kind     string     `json:"kind"`
	Clip     string     `json:"clip,omitempty"`
	Position [3]float64 `json:"position"`
	Forward  [3]float64 `json:"forward"`
	Rotation [4]float64 `json:"rotation"`
	Contact  [3]float64 `json:"contact"`
	Height   float64    `json:"height"`
}

type vec = [3]float64

func add(a, b vec) vec           { return vec{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub(a, b vec) vec           { return vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func scale(a vec, s float64) vec { return vec{a[0] * s, a[1] * s, a[2] * s} }
func dot(a, b vec) float64       { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func cross(a, b vec) vec {
	return vec{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func norm(a vec) vec {
	l := math.Sqrt(dot(a, a))
	if l < 1e-12 {
		return vec{}
	}
	return scale(a, 1/l)
}

// mesh is a prop's welded triangles with their unit normals and bounds, in metres with +Y up.
type mesh struct {
	v      []vec
	t      [][3]int32
	n      []vec
	lo, hi []vec
	min    vec
	max    vec
}

func newMesh(verts []vec, tris [][3]int32) *mesh {
	m := &mesh{v: verts, t: tris, n: make([]vec, len(tris)), lo: make([]vec, len(tris)), hi: make([]vec, len(tris))}
	m.min = vec{math.Inf(1), math.Inf(1), math.Inf(1)}
	m.max = vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i, t := range tris {
		a, b, c := verts[t[0]], verts[t[1]], verts[t[2]]
		m.n[i] = norm(cross(sub(b, a), sub(c, a)))
		for k := range 3 {
			m.lo[i][k] = min(a[k], b[k], c[k])
			m.hi[i][k] = max(a[k], b[k], c[k])
			m.min[k] = min(m.min[k], m.lo[i][k])
			m.max[k] = max(m.max[k], m.hi[i][k])
		}
	}
	return m
}

// ray returns the distance along the unit direction d from o to the nearest triangle within maxT facing back along it, and whether one lies there. Faces turned away are ignored, so a ray starting inside a solid, such as a bed frame's lip past the mattress, leaves it unhindered and only meets what it runs into.
func (m *mesh) ray(o, d vec, maxT float64) (float64, int, bool) {
	e := add(o, scale(d, maxT))
	var rlo, rhi vec
	for k := range 3 {
		rlo[k], rhi[k] = min(o[k], e[k])-1e-9, max(o[k], e[k])+1e-9
	}
	best, bi := maxT, -1
	for i, t := range m.t {
		if m.hi[i][0] < rlo[0] || m.lo[i][0] > rhi[0] || m.hi[i][1] < rlo[1] || m.lo[i][1] > rhi[1] || m.hi[i][2] < rlo[2] || m.lo[i][2] > rhi[2] || dot(m.n[i], d) >= 0 {
			continue
		}
		a := m.v[t[0]]
		e1, e2 := sub(m.v[t[1]], a), sub(m.v[t[2]], a)
		p := cross(d, e2)
		det := dot(e1, p)
		if math.Abs(det) < 1e-14 {
			continue
		}
		inv := 1 / det
		s := sub(o, a)
		u := dot(s, p) * inv
		if u < 0 || u > 1 {
			continue
		}
		q := cross(s, e1)
		v := dot(d, q) * inv
		if v < 0 || u+v > 1 {
			continue
		}
		if tt := dot(e2, q) * inv; tt > 1e-9 && tt < best {
			best, bi = tt, i
		}
	}
	return best, bi, bi >= 0
}

func (m *mesh) blocked(o, d vec, length float64) bool {
	_, _, hit := m.ray(o, d, length)
	return hit
}

// Find returns the anchors of the prop drawn by verts and tris (welded, in metres with +Y up, outward winding), checked against a character height metres tall and standing on the prop's lowest point, sorted by kind and position and named socket_<kind>_<n>.
func Find(verts [][3]float64, tris [][3]int32, height float64) []Anchor {
	if len(tris) == 0 || height <= 0 {
		return nil
	}
	f := finder{m: newMesh(verts, tris), h: height, s: height / DefaultHeight}
	f.floor = f.m.min[1]
	ladders, rungTris := f.ladders()
	var out []Anchor
	out = append(out, f.sits()...)
	out = append(out, f.leans()...)
	out = append(out, f.grabs(rungTris)...)
	out = append(out, ladders...)
	return finish(out, height)
}

type finder struct {
	m     *mesh
	h, s  float64
	floor float64
}

// anchor builds an anchor of kind standing at pos facing the horizontal direction fwd.
func (f *finder) anchor(kind string, pos, fwd, contact vec) Anchor {
	fwd = norm(vec{fwd[0], 0, fwd[2]})
	// Adding zero turns -0 into 0, so a turn about +Y reads one way whichever sign of zero reached it.
	fwd = vec{fwd[0] + 0, 0, fwd[2] + 0}
	yaw := math.Atan2(fwd[0], fwd[2])
	return Anchor{Kind: kind, Clip: kindClip[kind], Position: pos, Forward: fwd, Rotation: [4]float64{0, math.Sin(yaw / 2), 0, math.Cos(yaw / 2)}, Contact: contact}
}

func round4(v float64) float64 {
	r := math.Round(v*1e4) / 1e4
	if r == 0 {
		return 0
	}
	return r
}

func round4v(v vec) vec { return vec{round4(v[0]), round4(v[1]), round4(v[2])} }

// finish rounds, sorts, drops anchors of a kind standing within a quarter metre of an earlier one facing about the same way (grabs reaching within 0.1 m of one), and names them.
func finish(in []Anchor, height float64) []Anchor {
	for i := range in {
		a := &in[i]
		a.Position, a.Forward, a.Contact = round4v(a.Position), round4v(a.Forward), round4v(a.Contact)
		for k := range 4 {
			a.Rotation[k] = round4(a.Rotation[k])
		}
		a.Height = height
	}
	slices.SortStableFunc(in, func(a, b Anchor) int {
		if c := cmp.Compare(slices.Index(Kinds, a.Kind), slices.Index(Kinds, b.Kind)); c != 0 {
			return c
		}
		for _, k := range []int{0, 2, 1} {
			if c := cmp.Compare(a.Position[k], b.Position[k]); c != 0 {
				return c
			}
		}
		return cmp.Compare(math.Atan2(a.Forward[0], a.Forward[2]), math.Atan2(b.Forward[0], b.Forward[2]))
	})
	minGap := 0.25 * height / DefaultHeight
	var out []Anchor
	count := map[string]int{}
	for _, a := range in {
		near := false
		for _, b := range out {
			d, gap := sub(a.Position, b.Position), minGap
			if a.Kind == KindGrab {
				// Handles stacked on drawers share a stand point and differ in what the hand reaches.
				d, gap = sub(a.Contact, b.Contact), 0.1*height/DefaultHeight
			}
			if b.Kind == a.Kind && dot(d, d) < gap*gap && dot(a.Forward, b.Forward) > 0.5 {
				near = true
				break
			}
		}
		if near {
			continue
		}
		a.Name = "socket_" + a.Kind + "_" + strconv.Itoa(count[a.Kind])
		count[a.Kind]++
		out = append(out, a)
	}
	return out
}

// horizontal directions in the order a free choice prefers them: a prop faces +Z.
var dirs = []vec{{0, 0, 1}, {0, 0, -1}, {1, 0, 0}, {-1, 0, 0}}

// --- sit ---

// sits finds seats: upward faces 0.38 to 0.55 of a 1.8 m character above the floor with headroom for a seated character, at least a seat wide and deep, each side with room for the legs in front taking one sit point per 0.6 of width. A side with a backrest behind the seat is the back; without one, a long seat seats both long sides and a square one its first clear side.
func (f *finder) sits() []Anchor {
	s := f.s
	lo, hi := f.floor+0.38*s-0.02, f.floor+0.55*s+0.02
	cell := 0.05
	ext := max(f.m.max[0]-f.m.min[0], f.m.max[2]-f.m.min[2])
	if ext/cell > 400 {
		cell = ext / 400
	}
	nx := int((f.m.max[0]-f.m.min[0])/cell) + 1
	nz := int((f.m.max[2]-f.m.min[2])/cell) + 1
	at := func(i, j int) vec {
		return vec{f.m.min[0] + (float64(i)+0.5)*cell, 0, f.m.min[2] + (float64(j)+0.5)*cell}
	}
	seat := make([]float64, nx*nz)
	for i := range seat {
		seat[i] = math.NaN()
	}
	for ti, t := range f.m.t {
		if f.m.n[ti][1] < 0.9 || f.m.hi[ti][1] < lo || f.m.lo[ti][1] > hi {
			continue
		}
		a, b, c := f.m.v[t[0]], f.m.v[t[1]], f.m.v[t[2]]
		i0, i1 := int((f.m.lo[ti][0]-f.m.min[0])/cell), min(nx-1, int((f.m.hi[ti][0]-f.m.min[0])/cell))
		j0, j1 := int((f.m.lo[ti][2]-f.m.min[2])/cell), min(nz-1, int((f.m.hi[ti][2]-f.m.min[2])/cell))
		for j := j0; j <= j1; j++ {
			for i := i0; i <= i1; i++ {
				p := at(i, j)
				y, ok := heightAt(a, b, c, p[0], p[2])
				if !ok || y < lo || y > hi {
					continue
				}
				if k := j*nx + i; math.IsNaN(seat[k]) || y > seat[k] {
					seat[k] = y
				}
			}
		}
	}
	for k, y := range seat {
		if math.IsNaN(y) {
			continue
		}
		p := at(k%nx, k/nx)
		if f.m.blocked(vec{p[0], y + 0.01, p[2]}, vec{0, 1, 0}, 0.5*f.h) {
			seat[k] = math.NaN()
		}
	}

	var out []Anchor
	seen := make([]bool, len(seat))
	for k0 := range seat {
		if seen[k0] || math.IsNaN(seat[k0]) {
			continue
		}
		// Flood the 4-connected cells of one seat height.
		region := []int{k0}
		seen[k0] = true
		for q := 0; q < len(region); q++ {
			k := region[q]
			i, j := k%nx, k/nx
			for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				ii, jj := i+d[0], j+d[1]
				if ii < 0 || jj < 0 || ii >= nx || jj >= nz {
					continue
				}
				kk := jj*nx + ii
				if !seen[kk] && !math.IsNaN(seat[kk]) && math.Abs(seat[kk]-seat[k]) <= 0.03 {
					seen[kk] = true
					region = append(region, kk)
				}
			}
		}
		out = append(out, f.seatAnchors(region, seat, nx, cell, at)...)
	}
	return out
}

// heightAt is the height of triangle abc above the point x, z, if the point lies inside it seen from above.
func heightAt(a, b, c vec, x, z float64) (float64, bool) {
	d := (b[2]-c[2])*(a[0]-c[0]) + (c[0]-b[0])*(a[2]-c[2])
	if math.Abs(d) < 1e-14 {
		return 0, false
	}
	u := ((b[2]-c[2])*(x-c[0]) + (c[0]-b[0])*(z-c[2])) / d
	v := ((c[2]-a[2])*(x-c[0]) + (a[0]-c[0])*(z-c[2])) / d
	w := 1 - u - v
	const e = -1e-9
	if u < e || v < e || w < e {
		return 0, false
	}
	return u*a[1] + v*b[1] + w*c[1], true
}

func (f *finder) seatAnchors(region []int, seat []float64, nx int, cell float64, at func(i, j int) vec) []Anchor {
	s := f.s
	i0, i1, j0, j1 := math.MaxInt, -1, math.MaxInt, -1
	y := 0.0
	in := map[int]bool{}
	for _, k := range region {
		i, j := k%nx, k/nx
		i0, i1, j0, j1 = min(i0, i), max(i1, i), min(j0, j), max(j1, j)
		y += seat[k]
		in[k] = true
	}
	y /= float64(len(region))
	w, d := float64(i1-i0+1)*cell, float64(j1-j0+1)*cell
	if min(w, d) < 0.28*s || float64(len(region)) < 0.5*float64((i1-i0+1)*(j1-j0+1)) {
		return nil
	}
	c0, c1 := at(i0, j0), at(i1, j1)
	center := vec{(c0[0] + c1[0]) / 2, y, (c0[2] + c1[2]) / 2}
	half := func(dir vec) float64 { return math.Abs(dir[0])*w/2 + math.Abs(dir[2])*d/2 }

	var backs []vec
	for _, dir := range dirs {
		reach := half(dir) + 0.12
		if f.m.blocked(add(center, vec{0, 0.15 * s, 0}), dir, reach) && f.m.blocked(add(center, vec{0, 0.4 * s, 0}), dir, reach) {
			backs = append(backs, dir)
		}
	}
	var fronts []vec
	switch {
	case len(backs) == 1 || (len(backs) == 2 && dot(backs[0], backs[1]) == 0):
		fronts = []vec{scale(backs[0], -1)}
	case len(backs) > 0:
		return nil
	case w > 1.4*d:
		fronts = []vec{{0, 0, 1}, {0, 0, -1}}
	case d > 1.4*w:
		fronts = []vec{{1, 0, 0}, {-1, 0, 0}}
	default:
		fronts = dirs
	}

	var out []Anchor
	for _, fwd := range fronts {
		tan := vec{fwd[2], 0, -fwd[0]}
		length := half(tan) * 2
		depth := half(fwd) * 2
		n := max(1, int(length/(0.6*s)))
		var side []Anchor
		for k := range n {
			off := (float64(k)+0.5)*length/float64(n) - length/2
			edge := add(add(center, scale(fwd, depth/2)), scale(tan, off))
			contact := add(edge, scale(fwd, -min(0.2*s, depth/2)))
			ci := int(math.Floor((contact[0]-at(0, 0)[0])/cell + 0.5))
			cj := int(math.Floor((contact[2]-at(0, 0)[2])/cell + 0.5))
			if ci < 0 || ci >= nx || cj < 0 || !in[cj*nx+ci] || !f.legRoom(edge, fwd, y) {
				continue
			}
			pos := add(contact, scale(fwd, 0.1*s))
			pos[1] = f.floor
			side = append(side, f.anchor(KindSit, pos, fwd, contact))
		}
		out = append(out, side...)
		if len(side) > 0 && len(fronts) == len(dirs) {
			break
		}
	}
	return out
}

// legRoom reports whether nothing stands in front of a seat's front edge at seat height y, where the shins and feet go.
func (f *finder) legRoom(edge, fwd vec, y float64) bool {
	o := add(edge, scale(fwd, 0.06))
	for _, h := range []float64{f.floor + 0.12*f.s, (f.floor + y) / 2, y - 0.03} {
		if f.m.blocked(vec{o[0], h, o[2]}, fwd, 0.45*f.s) {
			return false
		}
	}
	// The seat must drop away at its edge, at least 0.1 of a 1.8 m character: a bed's blanket or a sofa's chaise past it is more seat, which the rays above, starting inside it, miss.
	for _, k := range []float64{0.1, 0.3} {
		p := add(edge, scale(fwd, k*f.s))
		top := y + 0.15*f.s
		if f.m.blocked(vec{p[0], top, p[2]}, vec{0, -1, 0}, 0.25*f.s) {
			return false
		}
	}
	return true
}

// --- lean ---

type leanPlane struct {
	key  [2]int
	tris []int
}

// leans finds walls a character can rest its back on: vertical faces sharing one plane that run unbroken from 0.15 of the height up to hip height for at least 0.4 of a 1.8 m character's width, with room in front from the knees to the shoulders, one lean point per 0.6 of width.
func (f *finder) leans() []Anchor {
	s := f.s
	hip := f.floor + 0.5*f.h
	low := f.floor + 0.15*f.h
	const angStep = 5 * math.Pi / 180
	groups := map[[2]int]*leanPlane{}
	var keys [][2]int
	for ti := range f.m.t {
		n := f.m.n[ti]
		if math.Abs(n[1]) > 0.2 || f.m.hi[ti][1] < low || f.m.lo[ti][1] > hip {
			continue
		}
		nh := norm(vec{n[0], 0, n[2]})
		a := f.m.v[f.m.t[ti][0]]
		key := [2]int{int(math.Round(math.Atan2(nh[0], nh[2]) / angStep)), int(math.Round(dot(nh, a) / 0.02))}
		if key[0] == int(math.Round(math.Pi/angStep)) {
			key[0] = -key[0]
		}
		g := groups[key]
		if g == nil {
			g = &leanPlane{key: key}
			groups[key] = g
			keys = append(keys, key)
		}
		g.tris = append(g.tris, ti)
	}
	slices.SortFunc(keys, func(a, b [2]int) int {
		if c := cmp.Compare(a[0], b[0]); c != 0 {
			return c
		}
		return cmp.Compare(a[1], b[1])
	})
	var out []Anchor
	for _, key := range keys {
		g := groups[key]
		var nsum vec
		var off float64
		for _, ti := range g.tris {
			nsum = add(nsum, vec{f.m.n[ti][0], 0, f.m.n[ti][2]})
		}
		nh := norm(nsum)
		for _, ti := range g.tris {
			off += dot(nh, f.m.v[f.m.t[ti][0]])
		}
		off /= float64(len(g.tris))
		tan := vec{nh[2], 0, -nh[0]}
		spans := intersectSpans(f.planeSpans(g.tris, tan, hip-0.03*f.h), f.planeSpans(g.tris, tan, low))
		for _, sp := range spans {
			length := sp[1] - sp[0]
			if length < 0.4*s {
				continue
			}
			n := max(1, int(length/(0.6*s)))
			for k := range n {
				along := sp[0] + (float64(k)+0.5)*length/float64(n)
				contact := add(scale(nh, off), scale(tan, along))
				contact[1] = hip
				pos := add(contact, scale(nh, 0.25*s))
				pos[1] = f.floor
				if !f.standRoom(contact, nh) || !f.footRoom(pos) {
					continue
				}
				out = append(out, f.anchor(KindLean, pos, nh, contact))
			}
		}
	}
	return out
}

// footRoom reports whether nothing lies over the floor point pos below the character's shoulders, which the rays of standRoom miss when they start inside a solid touching the surface, such as a bed frame against its headboard.
func (f *finder) footRoom(pos vec) bool {
	top := f.floor + 0.8*f.h
	return !f.m.blocked(vec{pos[0], top, pos[2]}, vec{0, -1, 0}, top-f.floor-0.02)
}

// standRoom reports whether nothing stands in front of contact along out, as far as a 1.8 m character's 0.45 m and from its knees to its shoulders.
func (f *finder) standRoom(contact, out vec) bool {
	o := add(contact, scale(out, 0.02))
	for _, h := range []float64{f.floor + 0.15*f.h, contact[1], f.floor + 0.8*f.h} {
		if f.m.blocked(vec{o[0], h, o[2]}, out, 0.45*f.s) {
			return false
		}
	}
	return true
}

// planeSpans returns where the triangles tris cut the horizontal plane at height y, as merged intervals along tan.
func (f *finder) planeSpans(tris []int, tan vec, y float64) [][2]float64 {
	var spans [][2]float64
	for _, ti := range tris {
		if f.m.lo[ti][1] > y || f.m.hi[ti][1] < y {
			continue
		}
		t := f.m.t[ti]
		var pts []float64
		for e := range 3 {
			a, b := f.m.v[t[e]], f.m.v[t[(e+1)%3]]
			if (a[1]-y)*(b[1]-y) > 0 || a[1] == b[1] {
				if a[1] == y {
					pts = append(pts, dot(a, tan))
				}
				continue
			}
			u := (y - a[1]) / (b[1] - a[1])
			pts = append(pts, dot(add(a, scale(sub(b, a), u)), tan))
		}
		if len(pts) >= 2 {
			spans = append(spans, [2]float64{slices.Min(pts), slices.Max(pts)})
		}
	}
	return mergeSpans(spans)
}

func mergeSpans(spans [][2]float64) [][2]float64 {
	slices.SortFunc(spans, func(a, b [2]float64) int { return cmp.Compare(a[0], b[0]) })
	var out [][2]float64
	for _, s := range spans {
		if n := len(out); n > 0 && s[0] <= out[n-1][1]+0.01 {
			out[n-1][1] = max(out[n-1][1], s[1])
			continue
		}
		out = append(out, s)
	}
	return out
}

func intersectSpans(a, b [][2]float64) [][2]float64 {
	var out [][2]float64
	for _, x := range a {
		for _, y := range b {
			if lo, hi := max(x[0], y[0]), min(x[1], y[1]); hi > lo {
				out = append(out, [2]float64{lo, hi})
			}
		}
	}
	return out
}

// --- islands ---

// islands groups triangles sharing a vertex, returning the islands' triangles in triangle order.
func (m *mesh) islands() [][]int {
	parent := make([]int, len(m.v))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	for _, t := range m.t {
		a := find(int(t[0]))
		for _, v := range t[1:] {
			if b := find(int(v)); b != a {
				parent[max(a, b)] = min(a, b)
				a = min(a, b)
			}
		}
	}
	id := map[int]int{}
	var groups [][]int
	for ti, t := range m.t {
		r := find(int(t[0]))
		g, ok := id[r]
		if !ok {
			g = len(groups)
			id[r] = g
			groups = append(groups, nil)
		}
		groups[g] = append(groups[g], ti)
	}
	return groups
}

// --- ladder ---

type rung struct {
	center vec // middle of the rung's top
	axis   vec // horizontal unit direction along the rung
	length float64
	tris   []int
}

// ladders finds ladders: three or more thin horizontal bars stacked at even steps of 0.18 to 0.5 m, parallel and of one length, leaning at most about 30 degrees. The bottom anchor stands on the floor before the lowest rung facing the ladder, on the side away from the way it leans or, for an upright ladder, its first side with room; the top anchor stands on a floor past the top rung within reach of it, else on the top rung. It also returns the triangles of every rung found, which are no handles.
func (f *finder) ladders() ([]Anchor, map[int]bool) {
	groups := f.upIslands()
	var rungs []rung
	for _, g := range groups {
		if r, ok := f.asRung(g); ok {
			rungs = append(rungs, r)
		}
	}
	slices.SortStableFunc(rungs, func(a, b rung) int { return cmp.Compare(a.center[1], b.center[1]) })
	used := make([]bool, len(rungs))
	rungTris := map[int]bool{}
	var out []Anchor
	for i := range rungs {
		if used[i] {
			continue
		}
		chain := []int{i}
		for {
			last := rungs[chain[len(chain)-1]]
			next := -1
			for j := chain[len(chain)-1] + 1; j < len(rungs); j++ {
				r := rungs[j]
				dy := r.center[1] - last.center[1]
				if used[j] || dy < 0.18 || dy > 0.5 || math.Abs(dot(r.axis, last.axis)) < 0.98 || min(r.length, last.length) < 0.7*max(r.length, last.length) {
					continue
				}
				diff := sub(r.center, last.center)
				if math.Abs(dot(diff, last.axis)) > 0.1 || math.Hypot(diff[0], diff[2]) > 0.6*dy {
					continue
				}
				next = j
				break
			}
			if next < 0 {
				break
			}
			chain = append(chain, next)
		}
		if len(chain) < 3 || !evenSteps(rungs, chain) || !f.seeThrough(rungs, chain) {
			continue
		}
		for _, k := range chain {
			used[k] = true
			for _, ti := range rungs[k].tris {
				rungTris[ti] = true
			}
		}
		out = append(out, f.ladderAnchors(rungs[chain[0]], rungs[chain[len(chain)-1]])...)
	}
	return out, rungTris
}

// seeThrough reports whether at least half the gaps between the rungs of chain are open, right through the ladder and from each rung up to the next, as a ladder's are and the gaps between stacked drawer handles, books on shelves and a chair's rails are not.
func (f *finder) seeThrough(rungs []rung, chain []int) bool {
	open := 0
	for k := 1; k < len(chain); k++ {
		a, b := rungs[chain[k-1]], rungs[chain[k]]
		perp := vec{-a.axis[2], 0, a.axis[0]}
		mid := scale(add(a.center, b.center), 0.5)
		dy := b.center[1] - a.center[1]
		// Both ways, since a ray starting inside a solid passes out of it unseen.
		through := !f.m.blocked(sub(mid, scale(perp, 0.15)), perp, 0.3) && !f.m.blocked(add(mid, scale(perp, 0.15)), scale(perp, -1), 0.3)
		if through && !f.m.blocked(add(a.center, vec{0, 0.005, 0}), vec{0, 1, 0}, dy-0.07) {
			open++
		}
	}
	return 2*open >= len(chain)-1
}

func evenSteps(rungs []rung, chain []int) bool {
	var steps []float64
	for k := 1; k < len(chain); k++ {
		steps = append(steps, rungs[chain[k]].center[1]-rungs[chain[k-1]].center[1])
	}
	sorted := slices.Clone(steps)
	slices.Sort(sorted)
	med := sorted[len(sorted)/2]
	for _, s := range steps {
		if math.Abs(s-med) > 0.25*med {
			return false
		}
	}
	return true
}

// upIslands groups the upward-facing triangles that share a vertex, the tops of bars and shelves.
func (f *finder) upIslands() [][]int {
	var up [][3]int32
	var idx []int
	for ti, t := range f.m.t {
		if f.m.n[ti][1] >= 0.7 {
			up = append(up, t)
			idx = append(idx, ti)
		}
	}
	tops := &mesh{v: f.m.v, t: up}
	groups := tops.islands()
	for _, g := range groups {
		for k := range g {
			g[k] = idx[g[k]]
		}
	}
	return groups
}

// asRung reports whether the upward triangles tris are the top of a rung: a strip 0.25 to 1.2 m long, at most 0.12 m wide and three times as long as wide.
func (f *finder) asRung(tris []int) (rung, bool) {
	var pts []vec
	seen := map[int32]bool{}
	for _, ti := range tris {
		for _, v := range f.m.t[ti] {
			if !seen[v] {
				seen[v] = true
				pts = append(pts, f.m.v[v])
			}
		}
	}
	slices.SortFunc(pts, func(a, b vec) int {
		for k := range 3 {
			if c := cmp.Compare(a[k], b[k]); c != 0 {
				return c
			}
		}
		return 0
	})
	var mx, mz, top float64
	top = math.Inf(-1)
	for _, p := range pts {
		mx, mz = mx+p[0], mz+p[2]
		top = max(top, p[1])
	}
	mx, mz = mx/float64(len(pts)), mz/float64(len(pts))
	var sxx, sxz, szz float64
	for _, p := range pts {
		dx, dz := p[0]-mx, p[2]-mz
		sxx, sxz, szz = sxx+dx*dx, sxz+dx*dz, szz+dz*dz
	}
	ang := 0.5 * math.Atan2(2*sxz, sxx-szz)
	axis := vec{math.Cos(ang), 0, math.Sin(ang)}
	// Snap to the axes when within a hair, so an axis-aligned rung reads exactly.
	for k := range 3 {
		if math.Abs(axis[k]) < 1e-9 {
			axis[k] = 0
		}
	}
	if axis[0] < 0 || (axis[0] == 0 && axis[2] < 0) {
		axis = scale(axis, -1)
	}
	perp := vec{-axis[2], 0, axis[0]}
	a0, a1, p0, p1 := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, p := range pts {
		a, q := dot(p, axis), dot(p, perp)
		a0, a1, p0, p1 = min(a0, a), max(a1, a), min(p0, q), max(p1, q)
	}
	length, width := a1-a0, p1-p0
	if length < 0.25 || length > 1.2 || width > 0.12 || length < 3*width {
		return rung{}, false
	}
	c := add(scale(axis, (a0+a1)/2), scale(perp, (p0+p1)/2))
	c[1] = top
	return rung{center: c, axis: axis, length: length, tris: tris}, true
}

func (f *finder) ladderAnchors(bottom, top rung) []Anchor {
	s := f.s
	perp := vec{-bottom.axis[2], 0, bottom.axis[0]}
	rise := top.center[1] - bottom.center[1]
	shift := sub(top.center, bottom.center)
	shift[1] = 0
	var side vec
	if lean := dot(shift, perp); math.Abs(lean) > 0.05*rise {
		// The ladder leans toward what holds it up; the climber stands on the other side.
		side = scale(perp, -math.Copysign(1, lean))
	} else {
		cands := []vec{perp, scale(perp, -1)}
		slices.SortStableFunc(cands, func(a, b vec) int {
			if c := cmp.Compare(b[2], a[2]); c != 0 {
				return c
			}
			return cmp.Compare(b[0], a[0])
		})
		for _, c := range cands {
			o := add(bottom.center, add(scale(c, 0.1), vec{0, 0.05, 0}))
			if !f.m.blocked(o, c, 0.45*s) && !f.m.blocked(add(o, vec{0, 0.5, 0}), c, 0.45*s) {
				side = c
				break
			}
		}
		if side == (vec{}) {
			return nil
		}
	}
	fwd := scale(side, -1)
	base := sub(bottom.center, scale(shift, (bottom.center[1]-f.floor)/rise))
	pos := add(base, scale(side, 0.35*s))
	pos[1] = f.floor
	if !f.footRoom(pos) {
		return nil
	}
	out := []Anchor{f.anchor(KindLadderBottom, pos, fwd, bottom.center)}

	exit := add(top.center, scale(side, 0.12*s))
	for _, k := range []float64{0.3, 0.45, 0.6} {
		p := add(top.center, scale(fwd, k*s))
		from := vec{p[0], top.center[1] + 0.6, p[2]}
		t, ti, hit := f.m.ray(from, vec{0, -1, 0}, 1.1)
		if !hit || f.m.n[ti][1] < 0.7 {
			continue
		}
		y := from[1] - t
		if f.m.blocked(vec{p[0], y + 0.01, p[2]}, vec{0, 1, 0}, 0.9*f.h) {
			continue
		}
		exit = vec{p[0], y, p[2]}
		break
	}
	out = append(out, f.anchor(KindLadderTop, exit, fwd, top.center))
	return out
}

// --- grab ---

// grabs finds handles and levers: small mesh islands, at most 0.6 m long and 0.12 by 0.06 m across, set against a body at least eight times their size and standing out of its bounds sideways, between 0.15 and 1.1 of the height above the floor, with room for the character before them. The character faces the body from the side the handle stands out on.
func (f *finder) grabs(rungTris map[int]bool) []Anchor {
	s := f.s
	groups := f.m.islands()
	type box struct{ lo, hi vec }
	boxes := make([]box, len(groups))
	for g, tris := range groups {
		b := box{lo: vec{math.Inf(1), math.Inf(1), math.Inf(1)}, hi: vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}}
		for _, ti := range tris {
			for k := range 3 {
				b.lo[k], b.hi[k] = min(b.lo[k], f.m.lo[ti][k]), max(b.hi[k], f.m.hi[ti][k])
			}
		}
		boxes[g] = b
	}
	vol := func(b box) float64 {
		return max(b.hi[0]-b.lo[0], 0.01) * max(b.hi[1]-b.lo[1], 0.01) * max(b.hi[2]-b.lo[2], 0.01)
	}
	var out []Anchor
	for g, tris := range groups {
		if slices.ContainsFunc(tris, func(ti int) bool { return rungTris[ti] }) {
			continue
		}
		b := boxes[g]
		dims := []float64{b.hi[0] - b.lo[0], b.hi[1] - b.lo[1], b.hi[2] - b.lo[2]}
		slices.Sort(dims)
		if dims[2] < 0.04 || dims[2] > 0.6 || dims[1] > 0.12 || dims[0] > 0.06 {
			continue
		}
		h := scale(add(b.lo, b.hi), 0.5)
		if h[1] < f.floor+0.15*f.h || h[1] > f.floor+1.1*f.h {
			continue
		}
		body := -1
		for o, ob := range boxes {
			if o == g || vol(ob) < 8*vol(b) {
				continue
			}
			if ob.lo[0] > b.hi[0]+0.03 || ob.hi[0] < b.lo[0]-0.03 || ob.lo[1] > b.hi[1]+0.03 || ob.hi[1] < b.lo[1]-0.03 || ob.lo[2] > b.hi[2]+0.03 || ob.hi[2] < b.lo[2]-0.03 {
				continue
			}
			if body < 0 || vol(ob) > vol(boxes[body]) {
				body = o
			}
		}
		if body < 0 {
			continue
		}
		B := boxes[body]
		var u vec
		best := 0.0
		for _, k := range []int{2, 0} {
			if o := B.lo[k] - h[k]; o > best {
				best, u = o, vec{}
				u[k] = -1
			}
			if o := h[k] - B.hi[k]; o > best {
				best, u = o, vec{}
				u[k] = 1
			}
		}
		if best == 0 {
			// Set into, under or on top of the body, such as a chair's leg or a finial: nothing a hand reaches from the side.
			continue
		}
		halfU := math.Abs(u[0])*(b.hi[0]-b.lo[0])/2 + math.Abs(u[2])*(b.hi[2]-b.lo[2])/2
		o := add(h, scale(u, halfU+0.01))
		if f.m.blocked(o, u, 0.4*s) || f.m.blocked(vec{o[0], f.floor + 0.15*f.h, o[2]}, u, 0.4*s) {
			continue
		}
		pos := add(h, scale(u, 0.4*s))
		pos[1] = f.floor
		if !f.footRoom(pos) {
			continue
		}
		out = append(out, f.anchor(KindGrab, pos, scale(u, -1), h))
	}
	return out
}
