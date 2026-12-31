package scenesurface

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
)

// The turn between two faces, in radians, from which their edge begins to wear and at which it wears in full, so that the two edges of a bevel do as much as one square one. The facets of a round post turn less than the first.
const (
	dullTurn  = 0.42
	sharpTurn = 1.0
)

// shape answers how a model's own form exposes or shelters a point of its surface. It measures distances to the faces around the point and not vertex by vertex, so a crate of twelve triangles has edges as good as a dense mesh's.
type shape struct {
	bvh *scenecore7.SurfaceBVH
	// normal is each triangle's unit normal and piece the connected piece it belongs to, across the materials.
	normal []vec
	piece  []int32
	// reach is how far from an edge each piece still wears, and hold how much of that the maps can show, below 1 for lettering and other things too fine for them.
	reach, hold []float64
	// ledge is how far from its foot each piece gathers dirt, and deep the most any does.
	ledge []float64
	deep  float64
}

// form is what the shape does at a point: how sharp the convex edge beside it is, the slope of that per metre, and how deep it lies in a crevice.
type form struct {
	edge, crevice float64
	slope         vec
}

// wearReach is how far from its edges, in metres, a model whose longest side is e metres shows wear: 4 mm on a hand tool, 8 on a crate, 2 cm on a car.
func wearReach(e float64) float64 { return 0.012 * math.Pow(e, 0.75) }

// newShape measures the pieces of the triangles tris, whose corners wind anticlockwise seen from outside. finest is the shortest reach worth measuring, a few texels of the maps.
func newShape(tris [][3]vec, reach, finest float64) *shape {
	s := &shape{bvh: scenecore8.NewSurfaceBVH(tris), normal: make([]vec, len(tris)), piece: make([]int32, len(tris)), deep: max(2.2*reach, finest)}
	pos := make([]vec, 0, 3*len(tris))
	for _, t := range tris {
		pos = append(pos, t[0], t[1], t[2])
	}
	piece, n := pieces(pos)
	for t := range tris {
		s.normal[t] = unit(cross(sub(tris[t][1], tris[t][0]), sub(tris[t][2], tris[t][0])))
		s.piece[t] = int32(piece[t])
	}
	s.reach, s.hold, s.ledge = make([]float64, n), make([]float64, n), make([]float64, n)
	half := halfWidths(pos, s.normal, piece, n)
	for i, sh := range layOut(pos, piece, n, 0) {
		// The middle one of a piece's three sizes is the width of a board and the thickness of a rod. A letter or a frame is far wider than its strokes.
		a, b, c := sh.size[0], sh.size[1], sh.size[2]
		wear := min(reach, 0.2*max(min(a, b), min(max(a, b), c)), 0.4*half[i])
		s.reach[i], s.hold[i], s.ledge[i] = max(finest, wear), min(1, wear/finest), min(s.deep, max(finest, 2.2*wear))
	}
	return s
}

// halfWidths returns half the width of the faces between the convex edges of each of the n pieces, on average: their area over the length of those edges, which count as far as they wear. It is infinite for a piece without any.
func halfWidths(pos, normal []vec, piece []int, n int) []float64 {
	area, edge := make([]float64, n), make([]float64, n)
	first := map[[2]vec]int{} // the corner opposite each edge in the triangle that had it first
	for c := range pos {
		t, k := c/3, c%3
		a, b := pos[3*t+(k+1)%3], pos[3*t+(k+2)%3]
		if k == 0 {
			area[piece[t]] += length(cross(sub(a, pos[c]), sub(b, pos[c]))) / 2
		}
		if slices.Compare(a[:], b[:]) > 0 {
			a, b = b, a
		}
		o, ok := first[[2]vec{a, b}]
		if !ok {
			first[[2]vec{a, b}] = c
			continue
		}
		if dot(sub(pos[c], a), normal[o/3]) < 0 {
			edge[piece[t]] += length(sub(b, a)) * ease(dullTurn, sharpTurn, math.Acos(min(1, max(-1, dot(normal[t], normal[o/3])))))
		}
	}
	for i := range area {
		if edge[i] == 0 {
			area[i] = math.Inf(1)
		} else {
			area[i] /= edge[i]
		}
	}
	return area
}

// at measures the shape at the point p of the triangle t.
func (s *shape) at(t int32, p vec) form {
	n, piece, reach := s.normal[t], s.piece[t], s.reach[s.piece[t]]
	type side struct {
		weight, far float64
		toward      vec
	}
	var edges, joints [2]side
	var walls []side // of other parts, whose far is less by the gap they shelter
	// The sides of a bevel and of a groove lie opposite each other and add up, while faces on the same side are one edge in several pieces.
	add := func(at *[2]side, w, far float64, toward vec) {
		if w <= 0 {
			return
		}
		if w > at[0].weight {
			at[0], w, far, toward = side{w, far, toward}, at[0].weight, at[0].far, at[0].toward
		}
		if w *= 0.5 - 0.5*dot(toward, at[0].toward); w > at[1].weight {
			at[1] = side{w, far, toward}
		}
	}
	slope := func(v vec) vec { // v along the surface
		d := dot(v, n)
		return unit(vec{v[0] - n[0]*d, v[1] - n[1]*d, v[2] - n[2]*d})
	}
	limit := max(reach, s.deep)
	s.bvh.Within(p, limit, func(ti int32) {
		if ti == t {
			return
		}
		tri := &s.bvh.Tris[ti]
		q, _, _ := scenecore4.ClosestPointOnTri(p, tri[0], tri[1], tri[2])
		o := s.normal[ti]
		c := dot(n, o)
		away := sub(q, p)
		d := length(away)
		if d >= limit {
			return
		}
		up := dot(away, n)
		if s.piece[ti] == piece && d < reach && c < 0.95 && c > -0.6 && up <= 1e-3*reach && dot(away, o) >= -1e-3*reach {
			turn := math.Acos(min(1, max(-1, c)))
			add(&edges, ease(dullTurn, sharpTurn, turn)*(1-d/reach), d, slope(o))
			return
		}
		if up < -1e-3*limit || c > 0.95 {
			return
		}
		facing := 1.0 // for a point in the joint itself
		if d > 1e-6 {
			facing = max(0, -dot(away, o)/d)
		}
		if deep := s.ledge[s.piece[ti]]; d < deep {
			add(&joints, facing*(1-d/deep), d, slope(away))
		}
		if s.piece[ti] != piece && facing > 0 {
			rise := max(dot(sub(tri[0], p), n), dot(sub(tri[1], p), n), dot(sub(tri[2], p), n))
			walls = append(walls, side{facing, d - 0.3*reach*ease(0, 0.03, rise/reach), slope(away)})
		}
	})
	for i := range edges {
		// An edge below another part, or right beside one that stands higher, is out of the way of use: the rim of a hole a knob or a frame sits in.
		e, open := &edges[i], s.hold[piece]
		for _, w := range walls {
			if e.weight > 0 && w.far < e.far-0.02*reach {
				open = min(open, s.hold[piece]*(1-ease(0.2, 0.6, w.weight*dot(e.toward, w.toward))))
			}
		}
		e.weight *= open
	}
	f := form{edge: min(1, edges[0].weight+edges[1].weight), crevice: min(1, joints[0].weight+0.5*joints[1].weight)}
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
