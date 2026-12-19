package sceneclothproxy

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// isoMesh is an open, welded triangle mesh under isotropic remeshing (Botsch and Kobbelt, "A Remeshing Approach to Multiresolution Modeling", 2004): positions in rest world space, triangles (a dead one has t[0] < 0), each vertex's live triangles, the corners that never move, and the source surface and boundary every vertex is projected back onto.
type isoMesh struct {
	pos    [][3]float64
	tris   [][3]int32
	vt     [][]int32
	corner []bool
	src    *scenecore7.SurfaceBVH
	bnd    [][2][3]float64
}

// isoCornerCos is the cosine of the turn, between a boundary vertex's two boundary edges, beyond which the vertex is a corner of the outline (45 degrees).
const isoCornerCos = 0.7071

// isoFlipCos is the cosine of the largest dihedral angle across which an edge may flip or a collapse may turn a triangle (60 degrees): beyond it the edge is a fold the proxy keeps.
const isoFlipCos = 0.5

// newIsoMesh starts a remesh from the welded source pos and tris; their triangles are the surface and their boundary edges the outline the result is projected onto.
func newIsoMesh(pos [][3]float64, tris [][3]int32) *isoMesh {
	m := &isoMesh{pos: slices.Clone(pos), vt: make([][]int32, len(pos)), corner: make([]bool, len(pos))}
	src := make([][3][3]float64, 0, len(tris))
	for _, t := range tris {
		m.AddTri(t)
		src = append(src, [3][3]float64{pos[t[0]], pos[t[1]], pos[t[2]]})
	}
	m.src = scenecore8.NewSurfaceBVH(src)
	for v := range m.pos {
		ns, nb := m.neighbors(int32(v))
		if len(ns) == 0 {
			continue
		}
		var bn []int32
		for _, u := range ns {
			if len(m.edgeTris(int32(v), u)) == 1 {
				bn = append(bn, u)
				if int32(v) < u {
					m.bnd = append(m.bnd, [2][3]float64{m.pos[v], m.pos[u]})
				}
			}
		}
		if !nb {
			continue
		}
		if len(bn) != 2 {
			m.corner[v] = true
			continue
		}
		in, out := scenecore3.Sub3(m.pos[v], m.pos[bn[0]]), scenecore3.Sub3(m.pos[bn[1]], m.pos[v])
		li, lo := scenesculpt.Norm3(in), scenesculpt.Norm3(out)
		if li == 0 || lo == 0 || math.Abs(scenecore3.Dot3(in, out))/(li*lo) < isoCornerCos {
			m.corner[v] = true
		}
	}
	return m
}

func (m *isoMesh) AddTri(t [3]int32) int32 {
	ti := int32(len(m.tris))
	m.tris = append(m.tris, t)
	for _, v := range t {
		m.vt[v] = append(m.vt[v], ti)
	}
	return ti
}

func (m *isoMesh) killTri(ti int32) {
	for _, v := range m.tris[ti] {
		m.vt[v] = slices.DeleteFunc(m.vt[v], func(x int32) bool { return x == ti })
	}
	m.tris[ti] = [3]int32{-1, -1, -1}
}

func (m *isoMesh) setTri(ti int32, t [3]int32) {
	m.killTri(ti)
	m.tris[ti] = t
	for _, v := range t {
		m.vt[v] = append(m.vt[v], ti)
	}
}

// edgeTris returns the live triangles holding edge (a, b), in index order.
func (m *isoMesh) edgeTris(a, b int32) []int32 {
	var out []int32
	for _, ti := range m.vt[a] {
		if slices.Contains(m.tris[ti][:], b) {
			out = append(out, ti)
		}
	}
	slices.Sort(out)
	return out
}

// neighbors returns v's neighbours in index order and whether v lies on the boundary (an edge of v with one triangle).
func (m *isoMesh) neighbors(v int32) ([]int32, bool) {
	count := map[int32]int{}
	for _, ti := range m.vt[v] {
		for _, u := range m.tris[ti] {
			if u != v {
				count[u]++
			}
		}
	}
	ns := make([]int32, 0, len(count))
	boundary := false
	for u, c := range count {
		ns = append(ns, u)
		if c == 1 {
			boundary = true
		}
	}
	slices.Sort(ns)
	return ns, boundary
}

// rotateTo returns triangle t rotated so that it starts with a, and whether it holds a.
func rotateTo(t [3]int32, a int32) ([3]int32, bool) {
	for k := range 3 {
		if t[k] == a {
			return [3]int32{t[k], t[(k+1)%3], t[(k+2)%3]}, true
		}
	}
	return t, false
}

// liveEdges returns every edge of a live triangle once, a < b, in the order the triangles first name them.
func (m *isoMesh) liveEdges() [][2]int32 {
	seen := map[[2]int32]bool{}
	var out [][2]int32
	for _, t := range m.tris {
		if t[0] < 0 {
			continue
		}
		for k := range 3 {
			a, b := t[k], t[(k+1)%3]
			if a > b {
				a, b = b, a
			}
			if e := [2]int32{a, b}; !seen[e] {
				seen[e] = true
				out = append(out, e)
			}
		}
	}
	return out
}

func (m *isoMesh) edgeLen(e [2]int32) float64 {
	return scenesculpt.Norm3(scenecore3.Sub3(m.pos[e[0]], m.pos[e[1]]))
}

// split splits every edge longer than hi at its midpoint, longest first, until none is left; it returns how many it split.
func (m *isoMesh) split(hi float64) int {
	total := 0
	for range 16 {
		var long [][2]int32
		for _, e := range m.liveEdges() {
			if m.edgeLen(e) > hi {
				long = append(long, e)
			}
		}
		if len(long) == 0 {
			break
		}
		slices.SortStableFunc(long, func(x, y [2]int32) int { return -sceneface.CmpFloat(m.edgeLen(x), m.edgeLen(y)) })
		for _, e := range long {
			ts := m.edgeTris(e[0], e[1])
			if len(ts) == 0 || len(ts) > 2 || m.edgeLen(e) <= hi {
				continue
			}
			mid := int32(len(m.pos))
			m.pos = append(m.pos, scenesculpt.Scale3(scenecore1.Add3(m.pos[e[0]], m.pos[e[1]]), 0.5))
			m.vt = append(m.vt, nil)
			m.corner = append(m.corner, false)
			for _, ti := range ts {
				t := m.tris[ti]
				// Rotate so the edge runs t[0] -> t[1] in the triangle's own winding.
				for k := range 3 {
					if (t[k] == e[0] || t[k] == e[1]) && (t[(k+1)%3] == e[0] || t[(k+1)%3] == e[1]) {
						t = [3]int32{t[k], t[(k+1)%3], t[(k+2)%3]}
						break
					}
				}
				m.setTri(ti, [3]int32{t[0], mid, t[2]})
				m.AddTri([3]int32{mid, t[1], t[2]})
			}
			total++
		}
	}
	return total
}

// collapse collapses edges shorter than lo, shortest first, where that keeps the mesh manifold, its outline and corners in place, no new edge longer than hi and no triangle turned past isoFlipCos; it returns how many it collapsed.
func (m *isoMesh) collapse(lo, hi float64) int {
	var short [][2]int32
	for _, e := range m.liveEdges() {
		if m.edgeLen(e) < lo {
			short = append(short, e)
		}
	}
	slices.SortStableFunc(short, func(x, y [2]int32) int { return sceneface.CmpFloat(m.edgeLen(x), m.edgeLen(y)) })
	n := 0
	for _, e := range short {
		if len(m.vt[e[0]]) == 0 || len(m.vt[e[1]]) == 0 || m.edgeLen(e) >= lo {
			continue
		}
		if m.tryCollapse(e[0], e[1], hi) {
			n++
		}
	}
	return n
}

func (m *isoMesh) tryCollapse(a, b int32, hi float64) bool {
	ts := m.edgeTris(a, b)
	if len(ts) == 0 || len(ts) > 2 || (m.corner[a] && m.corner[b]) {
		return false
	}
	na, ba := m.neighbors(a)
	nb, bb := m.neighbors(b)
	onEdge := len(ts) == 1
	keep, drop := a, b
	p := scenesculpt.Scale3(scenecore1.Add3(m.pos[a], m.pos[b]), 0.5)
	switch {
	case ba && bb:
		if !onEdge {
			return false
		}
	case ba != bb:
		if bb {
			keep, drop = b, a
		}
		p = m.pos[keep]
	}
	if m.corner[drop] {
		keep, drop = drop, keep
	}
	if m.corner[keep] {
		p = m.pos[keep]
	}
	common := 0
	for _, u := range na {
		if _, ok := slices.BinarySearch(nb, u); ok {
			common++
		}
	}
	if common != len(ts) {
		return false
	}
	if onEdge {
		// A boundary loop of three would close up.
		t, _ := rotateTo(m.tris[ts[0]], a)
		c := t[1]
		if c == b {
			c = t[2]
		}
		if len(m.edgeTris(c, a)) == 1 && len(m.edgeTris(c, b)) == 1 {
			return false
		}
	}
	for _, ns := range [][]int32{na, nb} {
		for _, u := range ns {
			if u != a && u != b && scenesculpt.Norm3(scenecore3.Sub3(p, m.pos[u])) > hi {
				return false
			}
		}
	}
	for _, v := range []int32{a, b} {
		for _, ti := range m.vt[v] {
			if slices.Contains(ts, ti) {
				continue
			}
			t := m.tris[ti]
			var before, after [3][3]float64
			for k, u := range t {
				before[k] = m.pos[u]
				after[k] = m.pos[u]
				if u == a || u == b {
					after[k] = p
				}
			}
			n0, a0 := triNormalArea(before)
			n1, a1 := triNormalArea(after)
			if a1 <= 1e-12*max(a0, 1e-12) || scenecore3.Dot3(n0, n1) < isoFlipCos {
				return false
			}
		}
	}
	for _, ti := range ts {
		m.killTri(ti)
	}
	m.pos[keep] = p
	for _, ti := range slices.Clone(m.vt[drop]) {
		t := m.tris[ti]
		for k := range 3 {
			if t[k] == drop {
				t[k] = keep
			}
		}
		m.setTri(ti, t)
	}
	m.corner[keep] = m.corner[keep] || m.corner[drop]
	m.vt[drop] = nil
	return true
}

// triNormalArea returns triangle t's unit normal and area.
func triNormalArea(t [3][3]float64) ([3]float64, float64) {
	c := scenecore3.Cross3(scenecore3.Sub3(t[1], t[0]), scenecore3.Sub3(t[2], t[0]))
	l := scenesculpt.Norm3(c)
	if l == 0 {
		return c, 0
	}
	return scenesculpt.Scale3(c, 1/l), 0.5 * l
}

// flip flips interior edges where that brings the valences of the four vertices nearer 6 (4 on the boundary) without folding; it returns how many it flipped.
func (m *isoMesh) flip() int {
	val := func(v int32) (int, int) {
		ns, b := m.neighbors(v)
		if b {
			return len(ns), 4
		}
		return len(ns), 6
	}
	n := 0
	for _, e := range m.liveEdges() {
		ts := m.edgeTris(e[0], e[1])
		if len(ts) != 2 {
			continue
		}
		t1, ok := rotateTo(m.tris[ts[0]], e[0])
		if !ok {
			continue
		}
		a, b := e[0], e[1]
		var c int32
		switch b {
		case t1[1]:
			c = t1[2]
		case t1[2]:
			// The triangle runs b -> a: swap the roles so t1 runs a -> b.
			a, b, c = e[1], e[0], t1[1]
		default:
			continue
		}
		t2, _ := rotateTo(m.tris[ts[1]], b)
		if t2[1] != a {
			continue
		}
		d := t2[2]
		if c == d || len(m.edgeTris(c, d)) > 0 {
			continue
		}
		va, ta := val(a)
		vb, tb := val(b)
		vc, tc := val(c)
		vd, td := val(d)
		dev := func(x, t int) int { return (x - t) * (x - t) }
		before := dev(va, ta) + dev(vb, tb) + dev(vc, tc) + dev(vd, td)
		after := dev(va-1, ta) + dev(vb-1, tb) + dev(vc+1, tc) + dev(vd+1, td)
		if after >= before || va <= 3 || vb <= 3 {
			continue
		}
		n1, _ := triNormalArea([3][3]float64{m.pos[a], m.pos[b], m.pos[c]})
		n2, _ := triNormalArea([3][3]float64{m.pos[b], m.pos[a], m.pos[d]})
		if scenecore3.Dot3(n1, n2) < isoFlipCos {
			continue
		}
		avg := scenecore1.Add3(n1, n2)
		n3, a3 := triNormalArea([3][3]float64{m.pos[c], m.pos[a], m.pos[d]})
		n4, a4 := triNormalArea([3][3]float64{m.pos[d], m.pos[b], m.pos[c]})
		if a3 == 0 || a4 == 0 || scenecore3.Dot3(n3, avg) <= 0 || scenecore3.Dot3(n4, avg) <= 0 || scenecore3.Dot3(n3, n4) < isoFlipCos {
			continue
		}
		m.setTri(ts[0], [3]int32{c, a, d})
		m.setTri(ts[1], [3]int32{d, b, c})
		n++
	}
	return n
}

// relax moves every vertex but the corners to the centroid of its neighbours within its tangent plane (a boundary vertex to the midpoint of its two boundary neighbours) and projects it back onto the source surface or outline, all at once.
func (m *isoMesh) Relax() {
	nrm := make([][3]float64, len(m.pos))
	for _, t := range m.tris {
		if t[0] < 0 {
			continue
		}
		c := scenecore3.Cross3(scenecore3.Sub3(m.pos[t[1]], m.pos[t[0]]), scenecore3.Sub3(m.pos[t[2]], m.pos[t[0]]))
		for _, v := range t {
			nrm[v] = scenecore1.Add3(nrm[v], c)
		}
	}
	next := slices.Clone(m.pos)
	for v := range m.pos {
		vi := int32(v)
		if len(m.vt[v]) == 0 || m.corner[v] {
			continue
		}
		ns, boundary := m.neighbors(vi)
		p := m.pos[v]
		if boundary {
			var bn []int32
			for _, u := range ns {
				if len(m.edgeTris(vi, u)) == 1 {
					bn = append(bn, u)
				}
			}
			if len(bn) != 2 {
				continue
			}
			mid := scenesculpt.Scale3(scenecore1.Add3(m.pos[bn[0]], m.pos[bn[1]]), 0.5)
			next[v] = m.projectBoundary(scenecore1.Add3(p, scenesculpt.Scale3(scenecore3.Sub3(mid, p), 0.5)))
			continue
		}
		var c [3]float64
		for _, u := range ns {
			c = scenecore1.Add3(c, m.pos[u])
		}
		c = scenesculpt.Scale3(c, 1/float64(len(ns)))
		d := scenecore3.Sub3(c, p)
		if l := scenesculpt.Norm3(nrm[v]); l > 0 {
			n := scenesculpt.Scale3(nrm[v], 1/l)
			d = scenecore3.Sub3(d, scenesculpt.Scale3(n, scenecore3.Dot3(d, n)))
		}
		next[v] = m.projectSurface(scenecore1.Add3(p, d))
	}
	m.pos = next
}

func (m *isoMesh) projectSurface(p [3]float64) [3]float64 {
	ti, _ := m.src.Closest(p, nil)
	if ti < 0 {
		return p
	}
	t := &m.src.Tris[ti]
	q, _, _ := scenecore4.ClosestPointOnTri(p, t[0], t[1], t[2])
	return q
}

func (m *isoMesh) projectBoundary(p [3]float64) [3]float64 {
	best, bestD := p, math.Inf(1)
	for _, s := range m.bnd {
		d := scenecore3.Sub3(s[1], s[0])
		l2 := scenecore3.Dot3(d, d)
		u := 0.0
		if l2 > 0 {
			u = min(max(scenecore3.Dot3(scenecore3.Sub3(p, s[0]), d)/l2, 0), 1)
		}
		q := scenecore1.Add3(s[0], scenesculpt.Scale3(d, u))
		if dd := scenecore3.Dot3(scenecore3.Sub3(p, q), scenecore3.Sub3(p, q)); dd < bestD {
			best, bestD = q, dd
		}
	}
	return best
}

// isoRemeshMaxIters bounds the split, collapse, flip and relax rounds; a round that changes no topology after isoRemeshMinIters ends the remesh early.
const (
	isoRemeshMaxIters = 40
	isoRemeshMinIters = 8
)

// isotropicRemesh remeshes the welded open surface pos, tris toward edge length target and returns the compacted result, its vertices in the order of their first index.
func isotropicRemesh(pos [][3]float64, tris [][3]int32, target float64) ([][3]float64, [][3]int32) {
	m := newIsoMesh(pos, tris)
	lo, hi := 0.8*target, 4.0/3*target
	quiet := 0
	for it := range isoRemeshMaxIters {
		changed := m.split(hi)
		changed += m.collapse(lo, hi)
		m.flip()
		m.Relax()
		if changed == 0 {
			quiet++
		} else {
			quiet = 0
		}
		if it+1 >= isoRemeshMinIters && quiet >= 2 {
			break
		}
	}
	for range 3 {
		m.flip()
		m.Relax()
	}
	remap := make([]int32, len(m.pos))
	for i := range remap {
		remap[i] = -1
	}
	var outPos [][3]float64
	for v := range m.pos {
		if len(m.vt[v]) > 0 {
			remap[v] = int32(len(outPos))
			outPos = append(outPos, m.pos[v])
		}
	}
	var outTris [][3]int32
	for _, t := range m.tris {
		if t[0] < 0 {
			continue
		}
		outTris = append(outTris, [3]int32{remap[t[0]], remap[t[1]], remap[t[2]]})
	}
	return outPos, outTris
}
