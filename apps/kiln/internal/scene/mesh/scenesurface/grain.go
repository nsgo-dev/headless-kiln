package scenesurface

import (
	"cmp"
	"math"
	"slices"
	"sort"
)

// Grain is the way boards, fibres and courses run on a material.
type Grain string

const (
	// Upright grain stands up, Level grain lies level, Along grain follows the longest side of each piece and Across grain crosses it.
	Upright Grain = "up"
	Level   Grain = "level"
	Along   Grain = "along"
	Across  Grain = "across"
)

// through is the grain of a slice sawn off a log, which runs through it from one round face to the other.
const through Grain = "through"

// Grains are the ways grain can run, in the order a message lists them.
var Grains = []Grain{Upright, Level, Along, Across}

// Turn gives the materials that Material names, a name or glob, another grain than their surface's own.
type Turn struct {
	Material string
	Grain    Grain
}

// unit counts of the surfaces laid in courses and of bark: how many stones a repeat holds from side to side and how many courses on top of each other. What closes round a post holds whole ones.
var courses = map[Surface][2]float64{Brick: {4, 12}, Masonry: {3, 6}, Tiles: {4, 4}, Roof: {8, 6}, Slate: {8, 8}, Shingle: {6, 8}, Thatch: {1, 6}}

// coursed reports whether s is laid in level courses.
func coursed(s Surface) bool { return courses[s] != [2]float64{} }

// level reports whether s is the courses of a wall, whose height fits that of the wall.
func level(s Surface) bool { return s == Brick || s == Masonry }

// roofed reports whether s covers the slopes of a roof.
func roofed(s Surface) bool { return s == Roof || s == Slate || s == Shingle || s == Thatch }

// loose is what a piece of each of these surfaces that is no larger than one of their stones, boards or tiles is made of.
var loose = map[Surface]Surface{planks: Wood, Brick: Stone, Masonry: Stone, Tiles: Paint, Roof: Terracotta, Slate: Stone, Shingle: Wood, Thatch: Thatch}

// walled reports whether the piece is large enough to be a wall of s, whose repeat covers repeat metres, and not one of its bricks or stones.
func (o *shell) walled(s Surface, repeat float64) bool {
	n := courses[s]
	size := []float64{o.size[0], o.size[1], o.size[2]}
	slices.Sort(size)
	return size[2] > 1.5*repeat/n[0] && size[1] > 3*repeat/n[1]
}

// laid is where a part's triangles lie on a tile: the place of each corner in repeats, and for each triangle the directions in which U and V grow.
type laid struct {
	uv   [][2]float64
	u, v []vec
	// cuts are the triangles that lie across the grain of wood, by ends, or nil without any.
	cuts []cut
}

// lay lays the shells of a part on a tile of repeat metres, by grain where the surface s or turn has one: bark goes up a stump and along a branch, courses run level round a tower, whatever its walls face and as bonds lays them where that is given. A boxed face keeps the place project gives it.
func lay(pos []vec, tri []int, shells []shell, s Surface, turn Grain, repeat float64, bonds []bond) laid {
	out := laid{uv: make([][2]float64, len(pos)), u: make([]vec, len(tri)), v: make([]vec, len(tri))}
	face := facings(pos)
	if turn == "" && s != Bark && !coursed(s) {
		for t, n := range face {
			o := &shells[tri[t]]
			out.put(pos, t, o, repeat, n, s == planks)
		}
		return out
	}
	of := make([][]int, len(shells))
	for t, i := range tri {
		of[i] = append(of[i], t)
	}
	for i, ts := range of {
		w := wrap{pos: pos, face: face, tris: ts, o: &shells[i], out: &out, repeat: repeat, units: [2]float64{1, 1}}
		if n := courses[s]; coursed(s) {
			w.units, w.roof = n, roofed(s)
			if bonds != nil {
				w.bond = bonds[i]
			}
		}
		w.turn(s, turn)
		w.lay()
	}
	return out
}

// put lays the triangle t boxed: from the side of the shell it faces most. Boards set the seams of planks out from its middle.
func (l *laid) put(pos []vec, t int, o *shell, repeat float64, n vec, boards bool) {
	u, v := o.side(n)
	off := o.offset
	if boards {
		off[0] = o.seamed(u, repeat)
	}
	l.u[t], l.v[t] = u, v
	for k := range 3 {
		l.uv[3*t+k] = [2]float64{dot(pos[3*t+k], u)/repeat + off[0], dot(pos[3*t+k], v)/repeat + off[1]}
	}
}

// capped is how far a face turns towards the axis the grain is laid by before it is an end and no side, as a cosine.
const capped = 0.8

// roundest is how well the faces round an axis must point away from it for the piece to be a post or a tower.
const roundest = 0.93

// roundLooks is how many places along each side of a triangle round looks at.
const roundLooks = 4

// wrap lays one shell round an axis: one direction of the tile runs along the axis and the other round it.
type wrap struct {
	pos  []vec
	face []vec
	tris []int
	o    *shell
	out  *laid
	// axis is a unit vector, and swap is set where U runs along it and not V.
	axis   vec
	swap   bool
	repeat float64
	units  [2]float64
	bond   bond
	// roof is set for what covers only slopes, and dome for a round shell that curves in over itself and has courses almost to its top.
	roof, dome bool
}

// turn finds the axis.
func (w *wrap) turn(s Surface, g Grain) {
	up, long := vec{0, 1, 0}, w.o.axes[2]
	if g == "" {
		if coursed(s) {
			g = Level
		} else {
			w.axis = w.trunk()
			return
		}
	}
	if g == through {
		w.axis = w.slice()
		return
	}
	w.axis = up
	if g == Along || g == Across {
		w.axis = long
	}
	along := g == Upright || g == Along
	w.swap = along == coursed(s)
}

// trunk is the axis bark grows along: the one the piece is round about, which is not the longest side of a stump, else upwards on what stands and along what lies.
func (w *wrap) trunk() vec {
	up := vec{0, 1, 0}
	best, most := vec{}, roundest
	for i, a := range []vec{up, w.o.axes[2], w.o.axes[0], w.o.axes[1]} {
		if _, r, share := w.round(a); share > 0.35 && r-0.01*float64(i) > most {
			best, most = a, r-0.01*float64(i)
		}
	}
	if best != (vec{}) {
		return best
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, t := range w.tris {
		for _, p := range w.pos[3*t : 3*t+3] {
			lo, hi = min(lo, p[1]), max(hi, p[1])
		}
	}
	if hi-lo > 0.6*w.o.size[2] {
		return up
	}
	return w.o.axes[2]
}

// slice is the axis of a round slice of wood, or the longest side of a piece that is none.
func (w *wrap) slice() vec {
	thin := 0
	for k := range w.o.size {
		if w.o.size[k] < w.o.size[thin] {
			thin = k
		}
	}
	if _, r, _ := w.round(w.o.axes[thin]); r > roundest {
		return w.o.axes[thin]
	}
	return w.o.axes[2]
}

// round returns the middle of the shell's sides round the axis a, how well they face away from it, 1 for a cylinder, and their share of its surface.
func (w *wrap) round(a vec) (centre vec, round, share float64) {
	whole, sides := 0.0, 0.0
	for _, t := range w.tris {
		n := cross(sub(w.pos[3*t+1], w.pos[3*t]), sub(w.pos[3*t+2], w.pos[3*t]))
		l := length(n)
		whole += l
		if !w.sided(n, a, l) {
			continue
		}
		sides += l
		m := w.middle(t)
		for k := range centre {
			centre[k] += l * m[k]
		}
	}
	if sides == 0 {
		return centre, 0, 0
	}
	for k := range centre {
		centre[k] /= sides
	}
	for _, t := range w.tris {
		n := cross(sub(w.pos[3*t+1], w.pos[3*t]), sub(w.pos[3*t+2], w.pos[3*t]))
		l := length(n)
		if !w.sided(n, a, l) {
			continue
		}
		// A wall of two large triangles faces away from the axis in their middles only, so they are looked at all over.
		c, out := w.pos[3*t:3*t+3], flat(n, a)
		for i := range roundLooks {
			for j := range roundLooks - i {
				x, y := (float64(i)+1.0/3)/roundLooks, (float64(j)+1.0/3)/roundLooks
				var p vec
				for k := range p {
					p[k] = c[0][k] + x*(c[1][k]-c[0][k]) + y*(c[2][k]-c[0][k]) - centre[k]
				}
				round += l * math.Abs(dot(out, flat(p, a))) / (roundLooks * (roundLooks + 1) / 2)
			}
		}
	}
	return centre, round / sides, sides / whole
}

// sided reports whether a face with the normal n of length l stands round the axis a and not across it. A roof's sides are all its slopes.
func (w *wrap) sided(n, a vec, l float64) bool {
	up := dot(n, a)
	if w.roof {
		least := wallSteep
		if w.dome {
			least = domeSteep
		}
		return up >= least*l && up <= roofFlat*l && l > 0
	}
	if w.dome {
		return l > 0 && math.Abs(up) <= roofFlat*l
	}
	return l > 0 && math.Abs(up) <= capped*l
}

func (w *wrap) middle(t int) vec {
	p := w.pos[3*t : 3*t+3]
	return vec{(p[0][0] + p[1][0] + p[2][0]) / 3, (p[0][1] + p[1][1] + p[2][1]) / 3, (p[0][2] + p[1][2] + p[2][2]) / 3}
}

// flat is the direction of v across the axis a.
func flat(v, a vec) vec {
	d := dot(v, a)
	return unit(vec{v[0] - a[0]*d, v[1] - a[1]*d, v[2] - a[2]*d})
}

// lay places every face of the shell.
func (w *wrap) lay() {
	a := w.axis
	if w.dome = w.domed(); w.dome {
		w.bond = bond{}
	}
	if w.roof {
		// The foot of a round roof stands nearly upright and has its courses too.
		_, r, share := w.round(a)
		w.dome = r > roundest && share >= leastRoof
	}
	var sides []int
	tops := map[bool][]int{}
	for _, t := range w.tris {
		n := unit(w.face[t])
		switch {
		case w.sided(n, a, length(n)):
			sides = append(sides, t)
		case w.roof:
			w.bare(t)
		default:
			w.end(t, n)
			tops[dot(n, a) > 0] = append(tops[dot(n, a) > 0], t)
		}
	}
	if w.bond.rise > 0 {
		w.cap(tops[true])
		w.cap(tops[false])
	}
	if len(sides) == 0 {
		return
	}
	around := make([][3]float64, len(sides)) // metres round the axis
	centre, r, share := w.round(a)
	if w.roof && share < leastRoof {
		for _, t := range sides {
			w.bare(t)
		}
		return
	}
	var up meridian
	if r > roundest {
		w.turned(sides, around, centre)
		if w.bond.rise == 0 {
			up = w.meridian(sides, centre)
		}
	} else {
		w.unrolled(sides, around)
	}
	if !w.roof {
		centre = vec{}
	}
	// Two walls that meet keep their courses in line, so a shell is moved by whole stones and by pairs of courses.
	off := w.o.offset
	if w.units[0] > 1 {
		off = [2]float64{math.Floor(off[0]*w.units[0]) / w.units[0], 2 * math.Floor(off[1]*w.units[1]/2) / w.units[1]}
	}
	for i, t := range sides {
		n := unit(w.face[t])
		tan := unit(cross(a, n))
		// On a slope the tile lies in the face and not upright behind it.
		lean, base, steep := dot(n, a), 0.0, 1.0
		if math.Abs(lean) > 0.35 {
			base, steep = lean*dot(sub(w.middle(t), centre), n), math.Sqrt(1-lean*lean)
		}
		rise := unit(sub(a, vec{n[0] * lean, n[1] * lean, n[2] * lean}))
		w.out.u[t], w.out.v[t] = tan, vec{-rise[0], -rise[1], -rise[2]}
		if w.swap {
			w.out.u[t], w.out.v[t] = rise, tan
		}
		for k := range 3 {
			h := (dot(w.pos[3*t+k], a) - base) / steep
			if up != nil {
				h = up.length(dot(w.pos[3*t+k], a))
			}
			if w.bond.rise > 0 {
				h = (h*w.bond.rise + w.bond.foot) * w.repeat / w.units[1]
			}
			uv := [2]float64{around[i][k] / w.repeat, -h / w.repeat}
			if w.swap {
				uv = [2]float64{h / w.repeat, around[i][k] / w.repeat}
			}
			w.out.uv[3*t+k] = [2]float64{uv[0] + off[0], uv[1] + off[1]}
		}
	}
}

// domed reports whether the shell is a dome or a cone of courses: round about its axis, with a good part of its sides leaning.
func (w *wrap) domed() bool {
	if w.roof || w.swap || w.units[0] <= 1 {
		return false
	}
	lean, whole := 0.0, 0.0
	for _, t := range w.tris {
		l := length(w.face[t])
		whole += l
		if up := math.Abs(dot(w.face[t], w.axis)); up > 0.35*l && up < roofFlat*l {
			lean += l
		}
	}
	if lean < 0.3*whole {
		return false
	}
	_, r, _ := w.round(w.axis)
	return r > roundest
}

// The cosines between which a face turns up enough to be the slope of a roof and not its gable, its eaves or its flat top.
const (
	wallSteep = 0.17
	domeSteep = 0.03
	roofFlat  = 0.985
)

// leastRoof is the share of a shell's surface its slopes take at least for it to be a roof: less is the bevel of a flat slab.
const leastRoof = 0.2

// meridian is the way up the outside of a round shell, for each height along its axis that has corners, lowest first. On a cone or a dome the courses are laid by it, so that they meet from face to face.
type meridian []struct{ height, radius, length float64 }

// length is how far up the height h lies.
func (m meridian) length(h float64) float64 {
	i := sort.Search(len(m), func(i int) bool { return m[i].height >= h })
	if i == 0 {
		return m[0].length + h - m[0].height
	}
	if i == len(m) {
		return m[i-1].length + h - m[i-1].height
	}
	lo, hi := m[i-1], m[i]
	return lo.length + (h-lo.height)/(hi.height-lo.height)*(hi.length-lo.length)
}

// meridian returns the way up the faces sides of the shell about centre, or nil where they are upright and heights say it.
func (w *wrap) meridian(sides []int, centre vec) meridian {
	leans := false
	type corner struct{ height, radius float64 }
	var cs []corner
	for _, t := range sides {
		leans = leans || math.Abs(dot(unit(w.face[t]), w.axis)) > 0.35
		for _, p := range w.pos[3*t : 3*t+3] {
			d := sub(p, centre)
			k := dot(d, w.axis)
			cs = append(cs, corner{dot(p, w.axis), length(vec{d[0] - w.axis[0]*k, d[1] - w.axis[1]*k, d[2] - w.axis[2]*k})})
		}
	}
	if !leans {
		return nil
	}
	slices.SortFunc(cs, func(a, b corner) int { return cmp.Or(cmp.Compare(a.height, b.height), cmp.Compare(a.radius, b.radius)) })
	var m meridian
	near := 1e-4 * w.o.size[2]
	for i := 0; i < len(cs); {
		j, r := i, 0.0
		for ; j < len(cs) && cs[j].height-cs[i].height <= near; j++ {
			r = max(r, cs[j].radius)
		}
		m, i = append(m, struct{ height, radius, length float64 }{cs[i].height, r, cs[i].height}), j
	}
	steep := w.steepest(sides, m)
	for i := 1; i < len(m); i++ {
		up := m[i].height - m[i-1].height
		way := math.Hypot(up, m[i].radius-m[i-1].radius)
		// On a trunk that is a little crooked the corners of one ring lie at many heights, each at a radius of its own, and going from one to the next would zigzag. The corners of a six-sided spire climb up to 1.155 times as far as its faces.
		if most := up * steep[i]; way > 1.16*most {
			way = most
		}
		m[i].length = m[i-1].length + way
	}
	return m
}

// steepest is, for each height of m, how much longer than the height below it is the way up the face that leans most of those between the two.
func (w *wrap) steepest(sides []int, m meridian) []float64 {
	type face struct {
		lo, hi int
		way    float64
	}
	at := func(h float64) int {
		i := sort.Search(len(m), func(i int) bool { return m[i].height > h })
		return max(i-1, 0)
	}
	faces := make([]face, len(sides))
	for i, t := range sides {
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, p := range w.pos[3*t : 3*t+3] {
			lo, hi = min(lo, dot(p, w.axis)), max(hi, dot(p, w.axis))
		}
		lean := dot(unit(w.face[t]), w.axis)
		faces[i] = face{at(lo), at(hi), 1 / math.Sqrt(max(1-lean*lean, 1e-4))}
	}
	slices.SortStableFunc(faces, func(a, b face) int { return cmp.Compare(b.way, a.way) })
	out := make([]float64, len(m))
	// next leads from each height to the first above it that no face has reached yet.
	next := make([]int, len(m)+1)
	for i := range next {
		next[i] = i
	}
	find := func(i int) int {
		for next[i] != i {
			next[i] = next[next[i]]
			i = next[i]
		}
		return i
	}
	for _, f := range faces {
		for i := find(f.lo + 1); i <= f.hi; i = find(i) {
			out[i], next[i] = f.way, i+1
		}
	}
	for i, v := range out {
		if v == 0 {
			out[i] = math.Inf(1)
		}
	}
	return out
}

// bare lays the face t within the middle of one tile, so that it has the colour of the roof and no courses.
func (w *wrap) bare(t int) {
	u, v := w.o.side(w.face[t])
	w.out.u[t], w.out.v[t] = u, v
	for k := range 3 {
		p := sub(w.pos[3*t+k], w.pos[w.tris[0]*3])
		w.out.uv[3*t+k] = [2]float64{0.5/w.units[0] + 1e-3*dot(p, u)/w.repeat, 0.5/w.units[1] + 1e-3*dot(p, v)/w.repeat}
	}
}

// end lays the face t that looks along the axis, with the normal n: its courses run along the longer of the shell's other two sides.
func (w *wrap) end(t int, n vec) {
	var u vec
	most := -1.0
	for k, s := range w.o.axes {
		if w.o.size[k] > most && math.Abs(dot(s, w.axis)) < 0.7 {
			most, u = w.o.size[k], flat(s, w.axis)
		}
	}
	v := cross(w.axis, u)
	if dot(cross(u, v), n) > 0 {
		v = vec{-v[0], -v[1], -v[2]}
	}
	w.out.u[t], w.out.v[t] = u, v
	for k := range 3 {
		w.out.uv[3*t+k] = [2]float64{dot(w.pos[3*t+k], u)/w.repeat + w.o.offset[0], dot(w.pos[3*t+k], v)/w.repeat + w.o.offset[1]}
	}
}

// cap fits a whole number of courses between the two long edges of the faces ts on top of a wall. A hollow tower's run round it.
func (w *wrap) cap(ts []int) {
	if len(ts) == 0 {
		return
	}
	centre, round, _ := w.round(w.axis)
	course := w.repeat / w.units[1]
	inf := math.Inf(1)
	if round > roundest {
		near, far := inf, 0.0
		for _, t := range ts {
			for _, p := range w.pos[3*t : 3*t+3] {
				d := sub(p, centre)
				k := dot(d, w.axis)
				r := length(vec{d[0] - w.axis[0]*k, d[1] - w.axis[1]*k, d[2] - w.axis[2]*k})
				near, far = min(near, r), max(far, r)
			}
		}
		// A lid cut into triangles from rim to rim has no ring to lay them in.
		if near < 0.3*far || far-near < 0.01*far {
			return
		}
		e1 := flat(w.o.axes[0], w.axis)
		if math.Abs(dot(w.o.axes[0], w.axis)) > 0.7 {
			e1 = flat(w.o.axes[1], w.axis)
		}
		e2 := cross(w.axis, e1)
		// A joint between two stones points at the middle, so they are measured halfway across.
		metre := (near + far) / 2
		metre *= w.closing(2 * math.Pi * metre)
		n := max(1, math.Round((far-near)/course)) / w.units[1]
		for _, t := range ts {
			at := func(p vec) (angle, r float64) {
				d := sub(p, centre)
				x, y := dot(d, e1), dot(d, e2)
				return math.Atan2(y, x), math.Hypot(x, y)
			}
			mid, _ := at(w.middle(t))
			side := 1.0
			if dot(w.face[t], w.axis) < 0 {
				side = -1
			}
			for k := range 3 {
				angle, r := at(w.pos[3*t+k])
				angle = mid + math.Remainder(angle-mid, 2*math.Pi)
				w.out.uv[3*t+k] = [2]float64{side * angle * metre / w.repeat, -(r - near) / (far - near) * n}
			}
			out := flat(sub(w.middle(t), centre), w.axis)
			w.out.v[t] = vec{-out[0], -out[1], -out[2]}
			w.out.u[t] = cross(w.axis, out)
			if side < 0 {
				w.out.u[t] = cross(out, w.axis)
			}
		}
		return
	}
	lo, hi := inf, -inf
	for _, t := range ts {
		for k := range 3 {
			lo, hi = min(lo, w.out.uv[3*t+k][1]), max(hi, w.out.uv[3*t+k][1])
		}
	}
	if hi-lo <= 0 {
		return
	}
	n := max(1, math.Round((hi-lo)*w.units[1])) / w.units[1]
	for _, t := range ts {
		for k := range 3 {
			v := &w.out.uv[3*t+k][1]
			*v = (*v - lo) / (hi - lo) * n
		}
	}
}

// stone is the length in metres of one whole piece of the pattern round the axis.
func (w *wrap) stone() float64 {
	if w.swap {
		return w.repeat / w.units[1]
	}
	return w.repeat / w.units[0]
}

// closing is what to stretch the way round of length l by, so that it holds whole stones and the pattern closes. A way too short for one is left alone.
func (w *wrap) closing(l float64) float64 {
	n := math.Round(l / w.stone())
	if n < 1 {
		return 1
	}
	if k := n * w.stone() / l; k > 0.7 && k < 1.43 {
		return k
	}
	return 1
}

// turned measures the faces sides of a shell that is round about centre by their angle, its inside and its outside each at their own radius.
func (w *wrap) turned(sides []int, around [][3]float64, centre vec) {
	a := w.axis
	e1 := w.o.axes[0]
	if math.Abs(dot(e1, a)) > 0.7 {
		e1 = w.o.axes[1]
	}
	e1 = flat(e1, a)
	e2 := cross(a, e1)
	var far, weight [2]float64
	inside := make([]int, len(sides))
	for i, t := range sides {
		out := flat(sub(w.middle(t), centre), a)
		if dot(w.face[t], out) < 0 {
			inside[i] = 1
		}
		m := sub(w.middle(t), centre)
		l := length(w.face[t])
		far[inside[i]] += l * math.Hypot(dot(m, e1), dot(m, e2))
		weight[inside[i]] += l
	}
	var metre [2]float64 // to the radian
	for k := range metre {
		if weight[k] > 0 {
			r := far[k] / weight[k]
			metre[k] = r * w.closing(2*math.Pi*r)
		}
	}
	for i, t := range sides {
		angle := func(p vec) float64 {
			d := sub(p, centre)
			return math.Atan2(dot(d, e2), dot(d, e1))
		}
		mid := angle(w.middle(t))
		// The tip of a cone faces every way: there the face's own tiles narrow towards their middle.
		tip, wide, stone := mid, 0.0, w.stone()/metre[inside[i]]
		var turns [3]float64
		var onAxis [3]bool
		for k := range 3 {
			d := sub(w.pos[3*t+k], centre)
			onAxis[k] = math.Hypot(dot(d, e1), dot(d, e2)) < 1e-3*w.o.size[2]
			if turns[k] = math.Remainder(angle(w.pos[3*t+k])-mid, 2*math.Pi); onAxis[k] {
				turns[k] = 0
			}
			wide = max(wide, 2*math.Abs(turns[k]))
		}
		if wide < stone {
			tip = (math.Floor(mid/stone) + 0.5) * stone
		}
		for k := range 3 {
			turn := turns[k]
			if onAxis[k] {
				turn = tip - mid
			}
			around[i][k] = (mid + turn) * metre[inside[i]]
			if inside[i] == 1 {
				around[i][k] = -around[i][k]
			}
		}
	}
}

// unrolled measures the faces sides as if the shell's walls were folded out flat: a course runs on round each corner, and the walls come apart at the sharpest one.
func (w *wrap) unrolled(sides []int, around [][3]float64) {
	type sheet struct {
		parent int
		shift  float64 // to the parent's measure
	}
	sheets := make([]sheet, len(sides))
	for i := range sheets {
		sheets[i].parent = i
	}
	var find func(i int) (root int, shift float64)
	find = func(i int) (int, float64) {
		if sheets[i].parent == i {
			return i, 0
		}
		r, s := find(sheets[i].parent)
		sheets[i] = sheet{r, sheets[i].shift + s}
		return r, sheets[i].shift
	}
	tan := make([]vec, len(sides))
	for i, t := range sides {
		tan[i] = unit(cross(w.axis, unit(w.face[t])))
	}
	// Faces in one plane are one wall, also where a cut left them without a common edge.
	type plane [4]int64
	walls := map[plane]int{}
	for i, t := range sides {
		n := unit(w.face[t])
		k := plane{int64(math.Round(n[0] * 200)), int64(math.Round(n[1] * 200)), int64(math.Round(n[2] * 200)), int64(math.Round(dot(w.middle(t), n) / (1e-3*w.o.size[2] + 1e-9)))}
		if j, ok := walls[k]; ok {
			sheets[i].parent = j
		} else {
			walls[k] = i
		}
	}
	type fold struct {
		a, b       int
		turn, step float64 // step is how much less b measures on the edge than a
	}
	var folds []fold
	first := map[[2]vec]int{}
	for i, t := range sides {
		for k := range 3 {
			p, q := w.pos[3*t+k], w.pos[3*t+(k+1)%3]
			if slices.Compare(p[:], q[:]) > 0 {
				p, q = q, p
			}
			j, ok := first[[2]vec{p, q}]
			if !ok {
				first[[2]vec{p, q}] = i
				continue
			}
			mid := vec{(p[0] + q[0]) / 2, (p[1] + q[1]) / 2, (p[2] + q[2]) / 2}
			turn := math.Round(100 * (1 - dot(tan[i], tan[j])))
			folds = append(folds, fold{j, i, turn, dot(mid, tan[j]) - dot(mid, tan[i])})
		}
	}
	slices.SortStableFunc(folds, func(a, b fold) int { return cmp.Compare(a.turn, b.turn) })
	var loops []float64
	for _, f := range folds {
		a, sa := find(f.a)
		b, sb := find(f.b)
		if gap := f.step + sa - sb; a != b {
			sheets[b] = sheet{a, gap}
		} else if f.turn < 20 && math.Abs(gap) > 0.3*w.stone() {
			loops = append(loops, math.Abs(gap))
		}
	}
	stretch := 1.0
	if len(loops) > 0 {
		slices.Sort(loops)
		stretch = w.closing(loops[len(loops)/2])
	}
	for i, t := range sides {
		_, shift := find(i)
		for k := range 3 {
			around[i][k] = stretch * (dot(w.pos[3*t+k], tan[i]) + shift)
		}
	}
}
