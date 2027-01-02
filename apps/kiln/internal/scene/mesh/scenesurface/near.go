package scenesurface

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
)

// near measures a shape around points of one triangle after another. Neighbouring texels have the same few faces around them, so it gathers those once for a handful of texels and then asks each only what rules it out. What it finds is, to the last bit, what a walk through the whole shape for every point would. It is for one goroutine at a time.
type near struct {
	s *shape
	t int32
	// faces are those around the points, in the order a walk meets them, and edged says whether any makes an edge with the triangle.
	faces []face
	edged bool
	walls []side
}

// bound is what shows without the distance to it that a face does nothing to a point: its box, how far its corners reach back along its normal, and whether it is too thin for the measured point nearest to another to be sure to lie on it.
type bound struct {
	lo, hi vec
	low    float64
	thin   bool
}

// face is a face seen from the triangle a near looks from.
type face struct {
	bound
	tri  *[3]vec
	o    vec
	leaf int32
	// other says that it belongs to another piece, and beside that it makes an edge with the triangle where it is near enough, as strong as sharp and towards toward.
	other, beside bool
	sharp         float64
	toward        vec
	// top is how far along the triangle's normal it reaches, ledge how far it gathers dirt, and edge2 and joint2 the squared distances from which it makes no edge and no joint or wall.
	top, ledge, edge2, joint2 float64
}

// slack widens the distances that rule a face out, so that no rounding does.
const slack = 1.001

func newBound(t *[3]vec, n vec) bound {
	b := bound{lo: t[0], hi: t[0], low: math.Inf(1)}
	long := 0.0
	for k, p := range t {
		for a := range 3 {
			b.lo[a], b.hi[a] = min(b.lo[a], p[a]), max(b.hi[a], p[a])
		}
		b.low = min(b.low, dot(p, n))
		e := sub(t[(k+1)%3], p)
		long = max(long, dot(e, e))
	}
	b.thin = !(length(cross(sub(t[1], t[0]), sub(t[2], t[0]))) > 1e-4*long)
	return b
}

// apart2 is the squared distance between two boxes.
func apart2(alo, ahi, blo, bhi *vec) float64 {
	d := 0.0
	for a := range 3 {
		if g := max(blo[a]-ahi[a], alo[a]-bhi[a]); g > 0 {
			d += g * g
		}
	}
	return d
}

// look makes w ready for points of the triangle t that lie between lo and hi. It drops the faces that can do nothing to any of them: a box is never farther from another than a point in it is, so none that a walk from one would find is missing.
func (w *near) look(t int32, lo, hi vec) {
	s := w.s
	n, piece, reach := s.normal[t], s.piece[t], s.reach[s.piece[t]]
	limit := max(reach, s.deep)
	square := func(r float64) float64 { return r * slack * (r * slack) }
	far := square(limit)
	foot, _ := extent2(&n, &lo, &hi)
	w.t, w.edged, w.faces = t, false, w.faces[:0]
	b := s.bvh
	if len(b.Nodes) == 0 {
		return
	}
	var stack [64]int32
	sp := 1
	for sp > 0 {
		sp--
		leaf := stack[sp]
		node := &b.Nodes[leaf]
		if apart2(&lo, &hi, &node.Lo, &node.Hi) > far {
			continue
		}
		if node.Left >= 0 {
			stack[sp], stack[sp+1] = node.Left, node.Right
			sp += 2
			continue
		}
		for _, ti := range b.Order[node.Start : node.Start+node.Count] {
			d := apart2(&lo, &hi, &s.bound[ti].lo, &s.bound[ti].hi)
			if ti == t || d > far && !s.bound[ti].thin {
				continue
			}
			o := s.normal[ti]
			c := dot(n, o)
			if c > 0.95 {
				continue
			}
			f := face{bound: s.bound[ti], tri: &b.Tris[ti], o: o, leaf: leaf, other: s.piece[ti] != piece, ledge: s.ledge[s.piece[ti]], edge2: -1}
			f.beside = !f.other && c > -0.6
			f.top = max(dot(f.tri[0], n), dot(f.tri[1], n), dot(f.tri[2], n))
			if f.beside && (f.thin || d <= square(reach)) {
				if f.sharp = ease(dullTurn, sharpTurn, math.Acos(min(1, max(-1, c)))); f.sharp > 0 {
					f.edge2, f.toward = square(reach), along(o, n)
				}
			}
			f.joint2 = square(f.ledge)
			if f.other {
				f.joint2 = far
			}
			if f.thin {
				f.joint2, f.top, f.low = math.Inf(1), math.Inf(1), math.Inf(-1)
				if f.sharp > 0 {
					f.edge2 = math.Inf(1)
				}
			} else if _, front := extent2(&o, &lo, &hi); f.edge2 < 0 && (d > f.joint2 || f.top-foot < -2e-3*limit || f.low-front > 3e-6) {
				continue
			}
			w.edged = w.edged || f.sharp > 0
			w.faces = append(w.faces, f)
		}
	}
}

// extent2 is how far the box from lo to hi reaches along n, from the least to the most.
func extent2(n, lo, hi *vec) (least, most float64) {
	for a := range 3 {
		x, y := n[a]*lo[a], n[a]*hi[a]
		least += min(x, y)
		most += max(x, y)
	}
	return least, most
}

// joins reports whether the face may shelter p, which lies dist2 from its box at most and up along the normal of its triangle: it shelters only what lies in front of it, or in the face itself, and only faces that do not lie behind p. below is how far those may.
func (f *face) joins(p *vec, dist2, up, below, joint2 float64) bool {
	return dist2 <= joint2 && f.top-up >= below && f.low-dot(*p, f.o) <= 3e-6
}

// creviceAt is the crevice of at alone, for a fraction of the work where the surface is made of many small faces: most of those around a point lie behind it or face away, which shows without the distance to them.
func (w *near) creviceAt(p vec) float64 {
	s, t := w.s, w.t
	n, reach := s.normal[t], s.reach[s.piece[t]]
	limit := max(reach, s.deep)
	height := dot(p, n)
	var joints pair
	for i := range w.faces {
		f := &w.faces[i]
		if f.ledge <= 0 || !f.joins(&p, scenecore1.PointAABBDistSq(p, f.lo, f.hi), height, -2e-3*limit, f.joint2) {
			continue
		}
		if leaf := &s.bvh.Nodes[f.leaf]; scenecore1.PointAABBDistSq(p, leaf.Lo, leaf.Hi) > s.deep*s.deep {
			continue
		}
		tri, o := f.tri, f.o
		a := sub(tri[0], p)
		if behind := dot(a, o); behind > 2e-6 || behind < -s.deep {
			continue
		}
		if max(dot(a, n), dot(sub(tri[1], p), n), dot(sub(tri[2], p), n)) < -1e-3*limit {
			continue
		}
		q, _, _ := scenecore4.ClosestPointOnTri(p, tri[0], tri[1], tri[2])
		away := sub(q, p)
		d := length(away)
		if d >= f.ledge {
			continue
		}
		up := dot(away, n)
		if up < -1e-3*limit || f.beside && d < reach && up <= 1e-3*reach && dot(away, o) >= -1e-3*reach {
			continue
		}
		facing := 1.0
		if d > 1e-6 {
			facing = max(0, -dot(away, o)/d)
		}
		joints.add(facing*(1-d/f.ledge), d, along(away, n))
	}
	return joints.joint()
}

// at measures the shape at p, one of the points of the last look.
func (w *near) at(p vec) form {
	s, t := w.s, w.t
	n, piece, reach := s.normal[t], s.piece[t], s.reach[s.piece[t]]
	var edges, joints pair
	w.walls = w.walls[:0] // of other parts, whose far is less by the gap they shelter
	limit := max(reach, s.deep)
	height := dot(p, n)
	for i := range w.faces {
		f := &w.faces[i]
		dist2 := scenecore1.PointAABBDistSq(p, f.lo, f.hi)
		if dist2 > f.edge2 && !f.joins(&p, dist2, height, -2e-3*limit, f.joint2) {
			continue
		}
		if leaf := &s.bvh.Nodes[f.leaf]; scenecore1.PointAABBDistSq(p, leaf.Lo, leaf.Hi) > limit*limit {
			continue
		}
		tri, o := f.tri, f.o
		q, _, _ := scenecore4.ClosestPointOnTri(p, tri[0], tri[1], tri[2])
		away := sub(q, p)
		d := length(away)
		if d >= limit {
			continue
		}
		up := dot(away, n)
		if f.beside && d < reach && up <= 1e-3*reach && dot(away, o) >= -1e-3*reach {
			edges.add(f.sharp*(1-d/reach), d, f.toward)
			continue
		}
		if up < -1e-3*limit {
			continue
		}
		facing := 1.0 // for a point in the joint itself
		if d > 1e-6 {
			facing = max(0, -dot(away, o)/d)
		}
		if d < f.ledge {
			joints.add(facing*(1-d/f.ledge), d, along(away, n))
		}
		if w.edged && f.other && facing > 0 {
			rise := max(dot(sub(tri[0], p), n), dot(sub(tri[1], p), n), dot(sub(tri[2], p), n))
			w.walls = append(w.walls, side{facing, d - 0.3*reach*ease(0, 0.03, rise/reach), along(away, n)})
		}
	}
	for i := range edges {
		// An edge below another part, or right beside one that stands higher, is out of the way of use: the rim of a hole a knob or a frame sits in.
		e, open := &edges[i], s.hold[piece]
		for _, w := range w.walls {
			if e.weight > 0 && w.far < e.far-0.02*reach {
				open = min(open, s.hold[piece]*(1-ease(0.2, 0.6, w.weight*dot(e.toward, w.toward))))
			}
		}
		e.weight *= open
	}
	f := form{edge: min(1, edges[0].weight+edges[1].weight), crevice: joints.joint(), gap: math.Inf(1)}
	if joints[0].weight > 0 {
		f.gap = joints[0].far
	}
	for _, e := range edges {
		for k := range f.slope {
			f.slope[k] += e.toward[k] * e.weight
		}
	}
	if l := length(f.slope); l > 0 {
		for k := range f.slope {
			f.slope[k] *= 1 / (l * reach)
		}
	}
	return f
}
