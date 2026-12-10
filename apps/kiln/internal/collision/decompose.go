package collision

import (
	"math"
	"slices"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad"
)

// The decomposition follows V-HACD: the mesh is voxelized, the piece whose hull wastes the most volume is cut by the axis-aligned voxel plane that leaves the least wasted volume in its two halves, and that repeats until the pieces are near convex or there are enough of them; then neighbours whose joint hull wastes little are merged. Each piece's hull is exact, the hull of the mesh's surface clipped to the piece's box and of the box corners inside the mesh, so it hugs the mesh instead of its voxels.
const (
	// decomposeResolution is the number of voxels along the mesh's longest side.
	decomposeResolution = 64
	// concavityTolerance is the wasted volume, as a fraction of the mesh's volume, below which a piece counts as convex and two pieces may merge.
	concavityTolerance = 0.01
	// candidatesPerAxis is how many evenly spaced cut planes a split tries along each axis before refining around the best.
	candidatesPerAxis = 12
	// tieTolerance is how close, as a fraction of a piece's waste, two cuts' costs must be to count as equally good.
	tieTolerance = 0.02
)

type piece struct {
	// lo and hi are the piece's voxel index range; boxMin and boxMax its region in world space, the cut planes that bound it and the mesh's padded bounds elsewhere.
	lo, hi         [3]int
	boxMin, boxMax cad.Vec3
	// polys are the mesh's triangles clipped to the region.
	polys [][]cad.Vec3
	solid float64
	h     hull
	// waste is the volume the piece's hull holds beyond the mesh: hull volume less the voxels inside the mesh.
	waste float64
	// done marks a piece no cut can improve, or one made by merging.
	done bool
}

type decomposer struct {
	g      *grid
	bvh    *cad.TriBVH
	bb     cad.BBox
	inside map[cad.Vec3]bool
	total  float64
}

// cornerInside reports whether a region corner lies inside the mesh, by its generalized winding number.
func (d *decomposer) cornerInside(p cad.Vec3) bool {
	if p.X <= d.bb.Min.X || p.Y <= d.bb.Min.Y || p.Z <= d.bb.Min.Z || p.X >= d.bb.Max.X || p.Y >= d.bb.Max.Y || p.Z >= d.bb.Max.Z {
		return false
	}
	in, ok := d.inside[p]
	if !ok {
		in = math.Abs(d.bvh.WindingNumber(p)) > 0.5
		d.inside[p] = in
	}
	return in
}

// points returns the clipped surface's corners and the region corners inside the mesh, the points whose hull is the hull of the piece of the solid in the region.
func (d *decomposer) points(polys [][]cad.Vec3, bmin, bmax cad.Vec3) []cad.Vec3 {
	var pts []cad.Vec3
	for _, p := range polys {
		pts = append(pts, p...)
	}
	for i := range 8 {
		c := cad.Vec3{X: pick(i&1, bmin.X, bmax.X), Y: pick(i&2, bmin.Y, bmax.Y), Z: pick(i&4, bmin.Z, bmax.Z)}
		if d.cornerInside(c) {
			pts = append(pts, c)
		}
	}
	return pts
}

func pick(bit int, lo, hi float64) float64 {
	if bit != 0 {
		return hi
	}
	return lo
}

// finish computes the piece's hull and wasted volume; it reports false when the piece's points span no volume.
func (d *decomposer) finish(p *piece) bool {
	p.solid = float64(d.g.count(p.lo, p.hi)) * d.g.voxelVolume()
	h, err := makeHull(d.points(p.polys, p.boxMin, p.boxMax))
	if err != nil {
		return false
	}
	p.h = h
	p.waste = max(0, h.vol-p.solid)
	return true
}

// clipPoly returns the part of poly with coordinate a at most v (below) or at least v, or nil when that part has no area. Corners on the plane belong to both parts, and an edge is cut only where it passes from one side to the other.
func clipPoly(poly []cad.Vec3, a int, v float64, below bool) []cad.Vec3 {
	side := func(p cad.Vec3) float64 {
		if below {
			return v - p.Axis(a)
		}
		return p.Axis(a) - v
	}
	var out []cad.Vec3
	for i, cur := range poly {
		prev := poly[(i+len(poly)-1)%len(poly)]
		sc, sp := side(cur), side(prev)
		if (sc > 0 && sp < 0) || (sc < 0 && sp > 0) {
			x := prev.Lerp(cur, sp/(sp-sc))
			x.SetAxis(a, v)
			out = append(out, x)
		}
		if sc >= 0 {
			out = append(out, cur)
		}
	}
	if len(out) < 3 {
		return nil
	}
	return out
}

func inPlane(poly []cad.Vec3, a int, v, eps float64) bool {
	for _, q := range poly {
		if math.Abs(q.Axis(a)-v) > eps {
			return false
		}
	}
	return true
}

// polyNormal returns the area-weighted normal of a planar polygon by Newell's method.
func polyNormal(poly []cad.Vec3) cad.Vec3 {
	var n cad.Vec3
	for i, c := range poly {
		nx := poly[(i+1)%len(poly)]
		n.X += (c.Y - nx.Y) * (c.Z + nx.Z)
		n.Y += (c.Z - nx.Z) * (c.X + nx.X)
		n.Z += (c.X - nx.X) * (c.Y + nx.Y)
	}
	return n
}

// cut splits p at voxel plane k along axis a; it reports false when either half holds no voxel of the mesh or spans no volume.
func (d *decomposer) cut(p *piece, a, k int) (*piece, *piece, bool) {
	v := d.g.plane(a, k)
	l := &piece{lo: p.lo, hi: p.hi, boxMin: p.boxMin, boxMax: p.boxMax}
	r := &piece{lo: p.lo, hi: p.hi, boxMin: p.boxMin, boxMax: p.boxMax}
	l.hi[a], r.lo[a] = k, k
	l.boxMax.SetAxis(a, v)
	r.boxMin.SetAxis(a, v)
	if d.g.count(l.lo, l.hi) == 0 || d.g.count(r.lo, r.hi) == 0 {
		return nil, nil, false
	}
	eps := 1e-9 * d.g.cell
	for _, poly := range p.polys {
		// A face lying in the cut plane bounds only the side the solid is on, the one its outward normal points away from.
		if inPlane(poly, a, v, eps) {
			if n := polyNormal(poly); n.Axis(a) > 0 {
				l.polys = append(l.polys, poly)
			} else {
				r.polys = append(r.polys, poly)
			}
			continue
		}
		if lp := clipPoly(poly, a, v, true); lp != nil {
			l.polys = append(l.polys, lp)
		}
		if rp := clipPoly(poly, a, v, false); rp != nil {
			r.polys = append(r.polys, rp)
		}
	}
	if !d.finish(l) || !d.finish(r) {
		return nil, nil, false
	}
	return l, r, true
}

// split returns the halves of p at the cut that leaves the least wasted volume, trying candidatesPerAxis planes per axis and then every plane near the best. Cuts within tieTolerance of the best count as equally good, and of those the one across the piece's longest side wins: a ring's waste falls no matter which way it is first cut, and cutting across its height there would only stack rings.
func (d *decomposer) split(p *piece) (*piece, *piece, bool) {
	type cand struct {
		a, k int
		l, r *piece
		cost float64
	}
	var cands []cand
	try := func(a, k int) {
		if k <= p.lo[a] || k >= p.hi[a] || slices.ContainsFunc(cands, func(c cand) bool { return c.a == a && c.k == k }) {
			return
		}
		if l, r, ok := d.cut(p, a, k); ok {
			cands = append(cands, cand{a, k, l, r, l.waste + r.waste})
		}
	}
	choose := func() cand {
		best := math.Inf(1)
		for _, c := range cands {
			best = min(best, c.cost)
		}
		limit := best + tieTolerance*p.waste
		var pick cand
		found := false
		for _, c := range cands {
			if c.cost > limit {
				continue
			}
			if !found {
				pick, found = c, true
				continue
			}
			cl, pl := p.hi[c.a]-p.lo[c.a], p.hi[pick.a]-p.lo[pick.a]
			if cl > pl || (cl == pl && c.a == pick.a && c.cost < pick.cost) {
				pick = c
			}
		}
		return pick
	}
	stride := [3]int{}
	for a := range 3 {
		stride[a] = max(1, (p.hi[a]-p.lo[a])/candidatesPerAxis)
		for k := p.lo[a] + stride[a]; k < p.hi[a]; k += stride[a] {
			try(a, k)
		}
	}
	if len(cands) == 0 {
		return nil, nil, false
	}
	c := choose()
	for k := c.k - stride[c.a] + 1; k < c.k+stride[c.a]; k++ {
		try(c.a, k)
	}
	c = choose()
	return c.l, c.r, true
}

// decompose cuts the solid tris enclose into at most maxPieces convex hulls.
func decompose(tris [][3]cad.Vec3, maxPieces, res int) ([]Shape, error) {
	bb := cad.EmptyBBox()
	bvhTris := make([]cad.BVHTri, len(tris))
	for i, t := range tris {
		tb := cad.EmptyBBox()
		for _, v := range t {
			bb.Expand(v)
			tb.Expand(v)
		}
		bvhTris[i] = cad.BVHTri{V: t, Normal: t[1].Sub(t[0]).Cross(t[2].Sub(t[0])).Norm(), Bounds: tb, Index: i}
	}
	d := &decomposer{g: voxelize(tris, bb, res), bvh: cad.NewTriBVH(bvhTris), bb: bb, inside: map[cad.Vec3]bool{}}
	d.total = float64(d.g.count([3]int{}, d.g.n)) * d.g.voxelVolume()
	if d.total == 0 {
		return nil, ErrNoVolume
	}
	pad := d.g.cell
	root := &piece{hi: d.g.n, boxMin: bb.Min.Sub(cad.Vec3{X: pad, Y: pad, Z: pad}), boxMax: bb.Max.Add(cad.Vec3{X: pad, Y: pad, Z: pad})}
	for _, t := range tris {
		root.polys = append(root.polys, []cad.Vec3{t[0], t[1], t[2]})
	}
	if !d.finish(root) {
		return nil, ErrNoVolume
	}
	tol := concavityTolerance * d.total
	pieces := []*piece{root}
	for len(pieces) < maxPieces {
		worst := -1
		for i, p := range pieces {
			if !p.done && p.waste > tol && (worst < 0 || p.waste > pieces[worst].waste*(1+1e-9)) {
				worst = i
			}
		}
		if worst < 0 {
			break
		}
		l, r, ok := d.split(pieces[worst])
		if !ok {
			pieces[worst].done = true
			continue
		}
		pieces = slices.Insert(slices.Delete(pieces, worst, worst+1), worst, l, r)
	}
	pieces = d.merge(pieces, tol)

	shapes := make([]Shape, 0, len(pieces))
	for _, p := range pieces {
		h, err := capHull(p.h, MaxHullVertices)
		if err != nil {
			return nil, err
		}
		shapes = append(shapes, convexShape(h))
	}
	return shapes, nil
}

// merge joins, while any pair qualifies, the two pieces whose joint hull wastes the least volume, as long as that is under tol.
func (d *decomposer) merge(pieces []*piece, tol float64) []*piece {
	type bounds struct{ min, max cad.Vec3 }
	box := func(p *piece) bounds {
		bb := cad.EmptyBBox()
		for _, v := range p.h.verts {
			bb.Expand(v)
		}
		return bounds{bb.Min, bb.Max}
	}
	touch := func(a, b bounds) bool {
		e := d.g.cell
		return a.min.X <= b.max.X+e && b.min.X <= a.max.X+e && a.min.Y <= b.max.Y+e && b.min.Y <= a.max.Y+e && a.min.Z <= b.max.Z+e && b.min.Z <= a.max.Z+e
	}
	for len(pieces) > 1 {
		bi, bj := -1, -1
		var best hull
		bestWaste := tol
		for i := range pieces {
			for j := i + 1; j < len(pieces); j++ {
				if !touch(box(pieces[i]), box(pieces[j])) {
					continue
				}
				h, err := makeHull(append(slices.Clone(pieces[i].h.verts), pieces[j].h.verts...))
				if err != nil {
					continue
				}
				if w := h.vol - pieces[i].solid - pieces[j].solid; w < bestWaste {
					bi, bj, best, bestWaste = i, j, h, w
				}
			}
		}
		if bi < 0 {
			break
		}
		merged := &piece{h: best, solid: pieces[bi].solid + pieces[bj].solid, waste: max(0, bestWaste), done: true}
		pieces[bi] = merged
		pieces = slices.Delete(pieces, bj, bj+1)
	}
	return pieces
}
