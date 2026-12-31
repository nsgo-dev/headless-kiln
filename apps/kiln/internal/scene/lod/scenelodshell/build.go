package scenelodshell

import (
	"math"
	"slices"
)

// Vertex is a corner of a redrawn shell: where it lies, its normal, and the source vertices its other attributes blend from.
type Vertex struct {
	Pos, Normal Vec
	Src         [4]int32
	Weight      [4]float64
}

// Face is a triangle of a redrawn shell and the part it belongs to.
type Face struct {
	V    [3]Vertex
	Part int32
}

const (
	// keepNormal is how many degrees a source normal may lie off the face it now shades before the face's own takes its place.
	keepNormal = 25
	// smoothCrease is how many degrees apart the normals on both sides of an edge may lie for it to count as smooth.
	smoothCrease = 8
)

// drawing is a fit being turned into triangles.
type drawing struct {
	Fit
	// at holds the positions, node by node, one for each column.
	at [][]Vec
	// from is the strip of the source each strip takes its attributes from at its lower and its upper node, and place where in it.
	from [][2]place
	// normals holds the normal of each quad of each strip.
	normals [][]Vec
	// flat is set when sides that were round are too few to look it, so each is shaded as the flat face it is.
	flat bool
	caps [2]Vec
}

// Faces returns the triangles f redraws its shell with. Not every fit needs them: one that is Whole is the source's own.
func (f Fit) Faces() []Face {
	r, m := f.r, len(f.columns)
	d := &drawing{Fit: f, flat: r.nearly && m <= 4 && r.n >= 6 && r.tall <= slender*r.widest}
	for i, k := range f.nodes {
		nd := &r.nodes[k]
		pos := nd.pos
		if f.pos != nil {
			pos = f.pos[i]
		}
		d.at = append(d.at, d.ring(nd, pos))
	}
	for s := range len(f.nodes) - 1 {
		a, b := &r.nodes[f.nodes[s]], &r.nodes[f.nodes[s+1]]
		from := [2]place{a.above, b.below}
		if len(r.src.UVs) > 0 {
			for k := a.hi + 1; k < b.lo; k++ {
				if r.seams[k] {
					// The whole strip takes its texture from the longest one under it, carried on past that strip's rings.
					best, _ := r.mainStrip(a.hi, b.lo)
					from = [2]place{r.along(best, a.pos), r.along(best, b.pos)}
					break
				}
			}
		}
		d.from = append(d.from, from)
		row := make([]Vec, m)
		for j := range m {
			i := (j + 1) % m
			row[j] = unit(cross(sub(d.at[s+1][i], d.at[s][j]), sub(d.at[s+1][j], d.at[s][i])))
		}
		d.normals = append(d.normals, row)
	}
	for end, c := range r.caps {
		if c == nil {
			continue
		}
		ring := d.at[0]
		if end == 1 {
			ring = d.at[len(d.at)-1]
		}
		n := ringNormal(ring)
		if end == 0 {
			n = scale(n, -1)
		}
		d.caps[end] = n
	}
	var out []Face
	for s := range d.from {
		part := r.strips[d.from[s][0].strip][0].part
		for j := range m {
			lowPole, highPole := r.nodes[f.nodes[s]].pole, r.nodes[f.nodes[s+1]].pole
			a, b := d.corner(s, j, 0, false), d.corner(s, j, 0, true)
			if lowPole {
				a.Src, a.Weight = d.tip(s, j, 0)
			}
			c, e := d.corner(s, j, 1, true), d.corner(s, j, 1, false)
			switch {
			case lowPole:
				out = append(out, Face{V: [3]Vertex{a, c, e}, Part: part})
			case highPole:
				c.Src, c.Weight = d.tip(s, j, 1)
				out = append(out, Face{V: [3]Vertex{a, b, c}, Part: part})
			default:
				out = append(out, Face{V: [3]Vertex{a, b, c}, Part: part}, Face{V: [3]Vertex{a, c, e}, Part: part})
			}
		}
	}
	for end := range r.caps {
		out = append(out, d.cap(end)...)
	}
	return out
}

// along returns where in strip k a ring at pos lies, carried on past the strip's own rings.
func (r *Rings) along(k int, pos []Vec) place {
	sum := 0.0
	for i := range r.n {
		d := sub(r.pos[k+1][i], r.pos[k][i])
		if l := dot(d, d); l > 0 {
			sum += dot(sub(pos[i], r.pos[k][i]), d) / l
		}
	}
	return place{k, sum / float64(r.n)}
}

// ring returns the corners of the redrawn ring at nd, whose columns lie at pos.
func (d *drawing) ring(nd *node, pos []Vec) []Vec {
	out := make([]Vec, len(d.columns))
	n := len(pos)
	if nd.pole {
		return slices.Repeat(pos[:1], len(d.columns))
	}
	if !d.round {
		for j, u := range d.columns {
			out[j] = pos[int(math.Round(u))%n]
		}
		return out
	}
	return resample(pos, d.columns, d.bulge)
}

// cellAt returns the column of the source and the place in it, from 0 to 1, that the left or right corner of side j of strip k takes its attributes from. A side over a seam of the texture stays in the chart most of it lies on, carried on past its edge.
func (d *drawing) cellAt(j int, right bool) (int, float64) {
	n := d.r.n
	u0 := d.columns[j]
	u1 := d.columns[0] + float64(n)
	if j+1 < len(d.columns) {
		u1 = d.columns[j+1]
	}
	first, last := int(math.Floor(u0+1e-6)), int(math.Ceil(u1-1e-6))-1
	if len(d.r.src.UVs) > 0 {
		for c := first + 1; c <= last; c++ {
			if d.r.splits[c%n] {
				first = int(math.Floor((u0 + u1) / 2))
				last = first
				break
			}
		}
	}
	if right {
		return last % n, u1 - float64(last)
	}
	return first % n, u0 - float64(first)
}

// blend returns the source vertices and weights of the spot across, from 0 to 1 between the columns of cell c, and up in it.
func blend(c cell, across, up float64) ([4]int32, [4]float64) {
	return [4]int32{c.lo0, c.lo1, c.hi1, c.hi0}, [4]float64{(1 - across) * (1 - up), across * (1 - up), across * up, (1 - across) * up}
}

// tip returns what the pole end of side j of strip s blends from: the middle of the source's cell.
func (d *drawing) tip(s, j, upper int) ([4]int32, [4]float64) {
	a, fa := d.cellAt(j, false)
	b, fb := d.cellAt(j, true)
	c, f := a, (fa+1)/2
	if a == b {
		f = (fa + fb) / 2
	} else if mid := (a + b) / 2; b > a {
		c, f = mid, 0.5
	}
	p := d.from[s][upper]
	return blend(d.r.strips[p.strip][c], f, p.t)
}

// corner returns the corner of side j of strip s at its lower or upper node, on its left or right.
func (d *drawing) corner(s, j, upper int, right bool) Vertex {
	m := len(d.columns)
	i := j
	if right {
		i = (j + 1) % m
	}
	v := Vertex{Pos: d.at[s+upper][i]}
	c, across := d.cellAt(j, right)
	p := d.from[s][upper]
	v.Src, v.Weight = blend(d.r.strips[p.strip][c], across, p.t)
	if len(d.r.src.Normals) > 0 {
		v.Normal = d.shade(s, j, upper, right)
	}
	return v
}

// sourceNormal returns the source's normal at the corner of side j in the strip and place p.
func (d *drawing) sourceNormal(p place, j int, right bool) Vec {
	c, across := d.cellAt(j, right)
	src, w := blend(d.r.strips[p.strip][c], min(max(across, 0), 1), min(max(p.t, 0), 1))
	var n Vec
	for k := range 4 {
		n = add(n, scale(d.r.src.Normals[src[k]], w[k]))
	}
	return unit(n)
}

// smoothAcross reports whether the source shades strip k smoothly over column u, or over most of its columns when u lies between two.
func (r *Rings) smoothAcross(k int, u float64) bool {
	smooth := func(i int) bool {
		a, b := r.strips[k][(i+r.n-1)%r.n], r.strips[k][i%r.n]
		p, q := a.lo1, b.lo0
		if r.pole[k] {
			p, q = a.hi1, b.hi0
		}
		return angle(unit(r.src.Normals[p]), unit(r.src.Normals[q])) < smoothCrease
	}
	if i := math.Round(u); math.Abs(u-i) < 1e-6 {
		return smooth(int(i))
	}
	count := 0
	for i := range r.n {
		count += b2i(smooth(i))
	}
	return 2*count >= r.n
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// faceNormal returns the normal the geometry gives a corner of side j in strip s: that of the side, or the mean of it and the one beside it where the source shades smoothly between them.
func (d *drawing) faceNormal(s, j int, right bool) Vec {
	m := len(d.columns)
	own := d.normals[s][j]
	i, beside := j, (j+m-1)%m
	if right {
		i, beside = (j+1)%m, (j+1)%m
	}
	if d.flat || !d.r.smoothAcross(d.from[s][0].strip, d.columns[i]) {
		return own
	}
	return unit(add(own, d.normals[s][beside]))
}

// shade returns the normal of a corner. The source's own stays where it still fits the faces around the corner; where the redrawn faces turn from it, as beside a bevel that is gone, the corner takes the normal of its faces, and the edge between them becomes a hard one.
func (d *drawing) shade(s, j, upper int, right bool) Vec {
	k := s + upper
	nd := &d.r.nodes[d.nodes[k]]
	own := d.faceNormal(s, j, right)
	src := d.sourceNormal(d.from[s][upper], j, right)
	off := angle(src, own)
	if nd.pole {
		if off < 60 {
			return src
		}
		return own
	}
	// other is what lies across the ring.
	other, across := own, src
	last := len(d.nodes) - 1
	next := s - 1
	if upper == 1 {
		next = s + 1
	}
	end := 0
	if k == last {
		end = 1
	}
	switch {
	case d.r.closed && (next < 0 || next >= last):
		next = (next + last) % last
		fallthrough
	case next >= 0 && next < last:
		other = d.faceNormal(next, j, right)
		across = d.sourceNormal(d.from[next][1-upper], j, right)
	case d.r.caps[end] != nil:
		other = d.caps[end]
		across = unit(d.r.src.Normals[d.r.caps[end].at[int(math.Round(d.columns[j]))%d.r.n]])
	}
	turn := angle(own, other)
	smooth := nd.lo == nd.hi && angle(src, across) < smoothCrease
	switch {
	case !smooth || turn < 15:
		if off < keepNormal {
			return src
		}
		return own
	case off > 0.15*turn && off < 0.85*turn && angle(src, other) < 0.85*turn+5:
		return src
	case off < 5 && turn < 40:
		// The source shades this side flat and rounds the edge on the other: still smooth, since the turn is slight.
		return src
	case turn < 40:
		return unit(add(own, other))
	}
	return own
}

// cap returns the flat face over one end.
func (d *drawing) cap(end int) []Face {
	c := d.r.caps[end]
	if c == nil {
		return nil
	}
	ring, m := d.at[0], len(d.columns)
	if end == 1 {
		ring = d.at[len(d.at)-1]
	}
	corner := func(j int) Vertex {
		at, f := d.cellAt(j, false)
		v := Vertex{Pos: ring[j], Normal: d.caps[end], Src: [4]int32{c.at[at], c.at[(at+1)%d.r.n]}, Weight: [4]float64{1 - f, f}}
		if len(d.r.src.Normals) > 0 {
			if n := unit(d.r.src.Normals[v.Src[0]]); angle(n, v.Normal) < 5 {
				v.Normal = n
			}
		}
		return v
	}
	verts := make([]Vertex, m)
	for j := range m {
		verts[j] = corner(j)
	}
	normal := d.caps[end]
	if end == 0 {
		normal = scale(normal, -1)
	}
	var out []Face
	for _, t := range triangulate(ring, normal) {
		if end == 0 {
			t[1], t[2] = t[2], t[1]
		}
		out = append(out, Face{V: [3]Vertex{verts[t[0]], verts[t[1]], verts[t[2]]}, Part: c.part})
	}
	return out
}

// triangulate splits the flat outline ring, which runs counter-clockwise about normal, into triangles, cutting off the best shaped corner each time.
func triangulate(ring []Vec, normal Vec) [][3]int {
	x := unit(sub(ring[1], ring[0]))
	y := cross(normal, x)
	pts := make([][2]float64, len(ring))
	for i, p := range ring {
		pts[i] = [2]float64{dot(sub(p, ring[0]), x), dot(sub(p, ring[0]), y)}
	}
	area := func(a, b, c int) float64 {
		return (pts[b][0]-pts[a][0])*(pts[c][1]-pts[a][1]) - (pts[b][1]-pts[a][1])*(pts[c][0]-pts[a][0])
	}
	left := make([]int, len(ring))
	for i := range left {
		left[i] = i
	}
	// shape is twice the area over the square of the longest side, or negative when the corner cannot go.
	shape := func(i int) float64 {
		n := len(left)
		a, b, c := left[(i+n-1)%n], left[i], left[(i+1)%n]
		s := area(a, b, c)
		if s <= 0 {
			return s - 1
		}
		for _, p := range left {
			if p != a && p != b && p != c && area(a, b, p) >= 0 && area(b, c, p) >= 0 && area(c, a, p) >= 0 && pts[p] != pts[a] && pts[p] != pts[b] && pts[p] != pts[c] {
				return -1
			}
		}
		long := 0.0
		for _, e := range [][2]int{{a, b}, {b, c}, {c, a}} {
			long = max(long, math.Hypot(pts[e[0]][0]-pts[e[1]][0], pts[e[0]][1]-pts[e[1]][1]))
		}
		return s / (long * long)
	}
	shapes := make([]float64, len(left))
	for i := range left {
		shapes[i] = shape(i)
	}
	var out [][3]int
	for len(left) > 3 {
		best := 0
		for i, s := range shapes {
			if s > shapes[best]+1e-9 {
				best = i
			}
		}
		n := len(left)
		out = append(out, [3]int{left[(best+n-1)%n], left[best], left[(best+1)%n]})
		left, shapes = slices.Delete(left, best, best+1), slices.Delete(shapes, best, best+1)
		n--
		shapes[best%n], shapes[(best+n-1)%n] = shape(best%n), shape((best+n-1)%n)
	}
	return append(out, [3]int{left[0], left[1], left[2]})
}
