package scenevoxel

import (
	"math"
	"math/bits"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendvol"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

const (
	// inset is how far inside its cell a vertex stays, in voxels, so that those of neighbouring cells never meet.
	inset = 0.002
	// flatter is how much more alike the normals of a quad's halves must be for it to split along the longer diagonal.
	flatter = 1e-3
	// sameFace is the cosine within which two normals count as one face's.
	sameFace = 0.9
)

// Surface is a closed surface of quads, each going counterclockwise seen from outside, that split best into the triangles of the corners 0, 1, 2 and 0, 2, 3.
type Surface struct {
	Positions [][3]float32
	Quads     [][4]int32
	// Feature marks the vertices placed on an edge or a corner of the input, nil when there are none.
	Feature []bool
}

// Remesh rebuilds the surface of tris from voxels of the given width. It places a vertex on the surface in every cell of eight voxels the surface passes through, one for each sheet of it, and a quad across every edge from an inside voxel to an outside one. With sharp, a cell in which the surface turns gets its vertex on the edge or the corner the surface makes there.
func Remesh(tris [][3]vec3, voxel float64, sharp bool) (*Surface, error) {
	lo, hi := vec3{math.Inf(1), math.Inf(1), math.Inf(1)}, vec3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i := range tris {
		for _, p := range tris[i] {
			for a := range 3 {
				lo[a], hi[a] = min(lo[a], p[a]), max(hi[a], p[a])
			}
		}
	}
	if len(tris) == 0 {
		return nil, ErrEmpty
	}
	g, err := newGrid(lo, hi, voxel)
	if err != nil {
		return nil, err
	}
	in := make([][3]vec3, len(tris))
	parallel((len(tris)+4095)/4096, func(c int) {
		for i := c * 4096; i < min((c+1)*4096, len(tris)); i++ {
			for k := range 3 {
				in[i][k] = g.toGrid(tris[i][k])
			}
		}
	})
	b := &builder{solid: &solid{grid: g, bits: make([]uint64, g.words*g.n[1]*g.n[2])}, tris: in}
	b.caps = newCaps(in)
	for a := range 3 {
		if b.cross[a], err = g.cast(in, a); err != nil {
			return nil, err
		}
	}
	if b.caps == nil {
		for a := range 3 {
			b.cross[a].keepChanges()
		}
		b.fill(b.cross[0])
	} else {
		if b.closed, err = g.cast(append(in[:len(in):len(in)], b.caps.tris...), 0); err != nil {
			return nil, err
		}
		b.fill(b.closed)
		b.uncap(b.closed, b.caps)
		b.clip()
	}
	b.resolveFaces()
	if sharp {
		b.bvh = scenecore8.NewSurfaceBVH(in)
	}
	b.findCells()
	if len(b.cells) == 0 {
		return nil, ErrEmpty
	}
	s := b.placeVertices()
	b.addQuads(s)
	b.turnQuads(s)
	return s, nil
}

// builder is the state of a Remesh.
type builder struct {
	*solid
	tris [][3]vec3
	// cross holds the crossings of tris with the lines along each axis.
	cross [3]*lines
	// caps closes an open surface, and closed holds the crossings along x of the surface so closed; both are nil for a closed one.
	caps   *caps
	closed *lines
	// bvh finds the triangle nearest a point, for sharp surfaces.
	bvh *scenecore7.SurfaceBVH
	// active marks the cells the surface passes through, by their lowest voxel, as solid.bits does the voxels; rank counts those before each word and cells holds them in order.
	active []uint64
	rank   []int32
	cells  []cell
}

// cell is a cell the surface passes through: which of its corners are inside, a bit each, and its first vertex.
type cell struct {
	mask  uint8
	first int32
}

// sheetTable describes the sheets of a cell: label tells the corners apart by the part of the cell they are in, and edge is the sheet crossing the edge that runs along an axis from a corner.
type sheetTable struct {
	label [8]int
	count int32
	edge  [3][8]uint8
}

// sheets holds the table of each mask.
var sheets = func() (t [256]sheetTable) {
	for m := range t {
		var in [8]bool
		for n := range in {
			in[n] = m>>n&1 != 0
		}
		s := &t[m]
		s.label = blendvol.CornerSheets(in)
		ids := map[[2]int]uint8{}
		for axis := range 3 {
			for a := range 8 {
				b := a | 1<<axis
				if a == b || in[a] == in[b] {
					continue
				}
				id := [2]int{s.label[a], s.label[b]}
				if in[b] {
					id = [2]int{s.label[b], s.label[a]}
				}
				if _, ok := ids[id]; !ok {
					ids[id] = uint8(len(ids))
				}
				s.edge[axis][a] = ids[id]
			}
		}
		s.count = int32(len(ids))
	}
	return t
}()

// mask is which corners of the cell at p are inside, corner n offset by its bits x, y and z.
func (s *solid) mask(p [3]int) uint8 {
	m := uint8(0)
	for n := range 8 {
		if s.inside([3]int{p[0] + n&1, p[1] + n>>1&1, p[2] + n>>2&1}) {
			m |= 1 << n
		}
	}
	return m
}

// findCells fills active, rank and cells.
func (b *builder) findCells() {
	b.active = make([]uint64, len(b.bits))
	b.rank = make([]int32, len(b.bits))
	counts := make([]int32, b.n[2]-1)
	parallel(b.n[2]-1, func(k int) {
		for j := range b.n[1] - 1 {
			r := [4][]uint64{b.row(j, k), b.row(j+1, k), b.row(j, k+1), b.row(j+1, k+1)}
			at := (k*b.n[1] + j) * b.words
			for w := range b.words {
				some, all := uint64(0), ^uint64(0)
				for _, r := range r {
					next := shifted(r, w)
					some |= r[w] | next
					all &= r[w] & next
				}
				b.active[at+w] = some &^ all
				b.rank[at+w] = counts[k]
				counts[k] += int32(bits.OnesCount64(some &^ all))
			}
		}
	})
	starts := sums(counts)
	b.cells = make([]cell, starts[len(counts)])
	b.eachSlab(func(k int) {
		at := k * b.n[1] * b.words
		for w := at; w < at+b.n[1]*b.words; w++ {
			b.rank[w] += starts[k]
		}
		b.eachCell(k, func(c int32, p [3]int) { b.cells[c].mask = b.mask(p) })
	})
	first := int32(0)
	for i := range b.cells {
		b.cells[i].first = first
		first += sheets[b.cells[i].mask].count
	}
}

func (b *builder) eachSlab(f func(k int)) { parallel(b.n[2]-1, f) }

// eachCell calls f with the number and place of every active cell of slab k.
func (b *builder) eachCell(k int, f func(c int32, p [3]int)) {
	for j := range b.n[1] - 1 {
		at := (k*b.n[1] + j) * b.words
		for w, m := range b.active[at : at+b.words] {
			for c := b.rank[at+w]; m != 0; m &= m - 1 {
				f(c, [3]int{w<<6 + bits.TrailingZeros64(m), j, k})
				c++
			}
		}
	}
}

// cellAt is the active cell at p.
func (b *builder) cellAt(p [3]int) *cell {
	w := (p[2]*b.n[1]+p[1])*b.words + p[0]>>6
	return &b.cells[b.rank[w]+int32(bits.OnesCount64(b.active[w]&(1<<(p[0]&63)-1)))]
}

// sums returns the running totals of counts, from zero.
func sums(counts []int32) []int32 {
	out := make([]int32, len(counts)+1)
	for i, n := range counts {
		out[i+1] = out[i] + n
	}
	return out
}

// crossingAt is where the surface crosses the edge along axis from voxel p, a fraction of it, and the triangle there, -1 for none: the caps have none, and neither has a voxel turned outside.
func (b *builder) crossingAt(p [3]int, axis int) (float64, int32) {
	u, w := lineAxes(axis)
	if c, ok := b.cross[axis].between(p[w]*b.n[u]+p[u], p[axis]); ok {
		return c.at - float64(p[axis]), c.triangle()
	}
	q := p
	q[axis]++
	switch {
	case b.cut[p]:
		return 0.1, -1
	case b.cut[q]:
		return 0.9, -1
	case b.caps != nil:
		x, y := b.excess(b.closed, b.caps, p), b.excess(b.closed, b.caps, q)
		if (x < 0) != (y < 0) {
			return x / (x - y), -1
		}
	}
	return 0.5, -1
}

// placeVertices places the vertices of every cell.
func (b *builder) placeVertices() *Surface {
	last := b.cells[len(b.cells)-1]
	n := last.first + sheets[last.mask].count
	s := &Surface{Positions: make([][3]float32, n)}
	feature := make([]bool, n)
	b.eachSlab(func(k int) {
		b.eachCell(k, func(c int32, p [3]int) {
			t := &sheets[b.cells[c].mask]
			var fits [4]fit
			for axis := range 3 {
				for a := range 8 {
					if a>>axis&1 != 0 || b.cells[c].mask>>a&1 == b.cells[c].mask>>(a|1<<axis)&1 {
						continue
					}
					v := [3]int{p[0] + a&1, p[1] + a>>1&1, p[2] + a>>2&1}
					at, tri := b.crossingAt(v, axis)
					x := vec3{float64(v[0]), float64(v[1]), float64(v[2])}
					x[axis] += at
					fits[t.edge[axis][a]].add(x, tri)
				}
			}
			for i := range t.count {
				q, sharp := b.place(&fits[i], p)
				if sharp && t.count > 1 {
					// Solids that touch along an edge have it in common, and their surfaces must not.
					q = add3(q, scale3(sub3(fits[i].mean(), q), inset))
				}
				q = b.toWorld(q)
				n := b.cells[c].first + i
				s.Positions[n] = [3]float32{float32(q[0]), float32(q[1]), float32(q[2])}
				feature[n] = sharp
			}
		})
	})
	for _, f := range feature {
		if f {
			s.Feature = feature
			break
		}
	}
	return s
}

// fit gathers the crossings of one sheet of a cell, with the triangles they are on.
type fit struct {
	at  [12]vec3
	tri [12]int32
	n   int
}

func (f *fit) add(at vec3, tri int32) {
	f.at[f.n], f.tri[f.n] = at, tri
	f.n++
}

func (f *fit) mean() vec3 {
	var m vec3
	for _, x := range f.at[:f.n] {
		m = add3(m, x)
	}
	return scale3(m, 1/float64(f.n))
}

// place returns the vertex of the sheet f of the cell at p, and whether it is on an edge or corner.
func (b *builder) place(f *fit, p [3]int) (vec3, bool) {
	mean := f.mean()
	box := [2]vec3{}
	for a := range 3 {
		box[0][a], box[1][a] = float64(p[a])+inset, float64(p[a])+1-inset
	}
	var at, normal [12]vec3
	n := 0
	var sum vec3
	for i, t := range f.tri[:f.n] {
		if t < 0 {
			continue
		}
		at[n], normal[n] = f.at[i], b.normal(t)
		sum = add3(sum, normal[n])
		n++
	}
	if n == 0 {
		return mean, false
	}
	if b.bvh != nil {
		if q, rank := scenesculpt.SolveQEF(at[:n], normal[:n], mean, &box); rank >= 2 {
			if q, ok := b.settle(b.refit(at[:n], normal[:n], q, mean, &box), &box); ok {
				return q, true
			}
		}
	}
	// The mean of the crossings lies on the hollow side of a curved surface. The planes at the crossings pass as far over the surface there, on the average, as the mean lies under it, so half the way to them is the surface.
	over := 0.0
	for i := range n {
		over += dot3(normal[i], sub3(at[i], mean))
	}
	q := add3(mean, scale3(unit3(sum), over/float64(2*n)))
	for a := range 3 {
		q[a] = min(max(q[a], box[0][a]), box[1][a])
	}
	return q, false
}

// normal is the unit normal of triangle t.
func (b *builder) normal(t int32) vec3 {
	v := &b.tris[t]
	return unit3(cross3(sub3(v[1], v[0]), sub3(v[2], v[0])))
}

// nearest is the point of the input nearest p, its distance and the normal there.
func (b *builder) nearest(p vec3) (vec3, float64, vec3) {
	t, d := b.bvh.Closest(p, nil)
	if t < 0 {
		return p, math.Inf(1), vec3{}
	}
	v := &b.tris[t]
	q, _, _ := scenecore4.ClosestPointOnTri(p, v[0], v[1], v[2])
	return q, d, b.normal(t)
}

// refit fits the edge or corner q again to planes taken nearer it: each crossing's plane moves to the surface halfway between them, where that is the same face. On a curved face the planes at the cell's edges are tilted from the one at the crease.
func (b *builder) refit(at, normal []vec3, q, mean vec3, box *[2]vec3) vec3 {
	var at2, normal2 [12]vec3
	for i := range at {
		at2[i], normal2[i] = at[i], normal[i]
		if p, _, n := b.nearest(scale3(add3(q, at[i]), 0.5)); dot3(n, normal[i]) >= sameFace {
			at2[i], normal2[i] = p, n
		}
	}
	if q2, rank := scenesculpt.SolveQEF(at2[:len(at)], normal2[:len(at)], mean, box); rank >= 2 {
		return q2
	}
	return q
}

// settle moves q, where the planes of an edge or a corner meet, onto the surface within box, as they meet outside it where the edge is rounded, and reports whether it gets there.
func (b *builder) settle(q vec3, box *[2]vec3) (vec3, bool) {
	p, d, _ := b.nearest(q)
	if d <= 0.01 {
		return q, true
	}
	for a := range 3 {
		p[a] = min(max(p[a], box[0][a]), box[1][a])
	}
	_, d, _ = b.nearest(p)
	return p, d <= scenesculpt.SculptFeatureTol
}

// addQuads adds the quad across every edge from an inside voxel to an outside one, between the cells around it.
func (b *builder) addQuads(s *Surface) {
	parts := make([][][4]int32, b.n[2]-1)
	b.eachSlab(func(k int) {
		var out [][4]int32
		add := func(p [3]int, axis int, flip bool) {
			u, w := lineAxes(axis)
			var q [4]int32
			for n, d := range [4][2]int{{1, 1}, {0, 1}, {0, 0}, {1, 0}} {
				at := p
				at[u] -= d[0]
				at[w] -= d[1]
				c := b.cellAt(at)
				q[n] = c.first + int32(sheets[c.mask].edge[axis][d[0]<<u|d[1]<<w])
			}
			if flip {
				q[1], q[3] = q[3], q[1]
			}
			out = append(out, q)
		}
		for j := range b.n[1] - 1 {
			row, up, over := b.row(j, k), b.row(j+1, k), b.row(j, k+1)
			for w := range b.words {
				here := row[w]
				d := [3]uint64{here ^ shifted(row, w), here ^ up[w], here ^ over[w]}
				for m := d[0] | d[1] | d[2]; m != 0; m &= m - 1 {
					i := bits.TrailingZeros64(m)
					for axis := range 3 {
						if d[axis]>>i&1 != 0 {
							add([3]int{w<<6 + i, j, k}, axis, here>>i&1 == 0)
						}
					}
				}
			}
		}
		parts[k] = out
	})
	total := 0
	for _, p := range parts {
		total += len(p)
	}
	s.Quads = make([][4]int32, 0, total)
	for _, p := range parts {
		s.Quads = append(s.Quads, p...)
	}
}

// turnQuads turns each quad to start at the diagonal it splits best along: the one that does not fold it over, then, beside an edge or a corner of the input, the one whose middle is nearer the surface, which follows the edge where the other cuts across it, then the one that leaves its halves more in one plane, then the shorter.
func (b *builder) turnQuads(s *Surface) {
	const chunk = 4096
	parallel((len(s.Quads)+chunk-1)/chunk, func(c int) {
		for i := c * chunk; i < min((c+1)*chunk, len(s.Quads)); i++ {
			q := &s.Quads[i]
			var p [4]vec3
			feature := false
			for k, v := range q {
				for a := range 3 {
					p[k][a] = float64(s.Positions[v][a])
				}
				feature = feature || s.Feature != nil && s.Feature[v]
			}
			if b.splits(&p, feature) {
				q[0], q[1], q[2], q[3] = q[1], q[2], q[3], q[0]
			}
		}
	})
}

// splits reports whether the quad p splits better along the diagonal from corner 1 to 3 than along that from 0 to 2.
func (b *builder) splits(p *[4]vec3, feature bool) bool {
	face := cross3(sub3(p[2], p[0]), sub3(p[3], p[1]))
	half := func(i, j, k int) (vec3, int) {
		n := cross3(sub3(p[j], p[i]), sub3(p[k], p[i]))
		if dot3(n, face) <= 0 {
			return n, 1
		}
		return n, 0
	}
	n0, f0 := half(0, 1, 2)
	n1, f1 := half(0, 2, 3)
	m0, g0 := half(1, 2, 3)
	m1, g1 := half(1, 3, 0)
	if f0+f1 != g0+g1 {
		return f0+f1 > g0+g1
	}
	if feature {
		off := func(i, j int) float64 {
			m := scale3(add3(p[i], p[j]), 0.5)
			_, d := b.bvh.Closest(b.toGrid(m), nil)
			return d
		}
		if x, y := off(0, 2), off(1, 3); math.Abs(x-y) > scenesculpt.SculptDiagonalTol {
			return x > y
		}
	} else if x, y := dot3(unit3(n0), unit3(n1)), dot3(unit3(m0), unit3(m1)); math.Abs(x-y) > flatter {
		return x < y
	}
	d, e := sub3(p[2], p[0]), sub3(p[3], p[1])
	return dot3(d, d) > dot3(e, e)
}
