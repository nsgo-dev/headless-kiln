package collision

import (
	"math"
	"slices"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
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
	boxMin, boxMax cadcore.Vec3
	// polys are the mesh's triangles clipped to the region.
	polys [][]cadcore.Vec3
	// cutter weighs the cuts of a dense piece while split looks for the best.
	cutter *Cutter
	solid  float64
	h      hull
	// waste is the volume the piece's hull holds beyond the mesh: hull volume less the voxels inside the mesh.
	waste float64
	// done marks a piece no cut can improve, or one made by merging.
	done bool
}

type decomposer struct {
	g   *grid
	bvh *cadcore.TriBVH
	bb  cadcore.BBox
	// inside holds the corners cornerInside has answered for, under mu.
	mu     sync.Mutex
	inside map[cadcore.Vec3]bool
	total  float64
}

// cornerInside reports whether a region corner lies inside the mesh, by its generalized winding number.
func (d *decomposer) cornerInside(p cadcore.Vec3) bool {
	if p.X <= d.bb.Min.X || p.Y <= d.bb.Min.Y || p.Z <= d.bb.Min.Z || p.X >= d.bb.Max.X || p.Y >= d.bb.Max.Y || p.Z >= d.bb.Max.Z {
		return false
	}
	d.mu.Lock()
	in, ok := d.inside[p]
	d.mu.Unlock()
	if !ok {
		in = math.Abs(d.bvh.WindingNumber(p)) > 0.5
		d.mu.Lock()
		d.inside[p] = in
		d.mu.Unlock()
	}
	return in
}

// withCorners adds the region corners inside the mesh to pts, the corners of the surface clipped to the region: the points whose hull is the hull of the piece of the solid in the region.
func (d *decomposer) withCorners(pts []cadcore.Vec3, bmin, bmax cadcore.Vec3) []cadcore.Vec3 {
	for i := range 8 {
		c := cadcore.Vec3{X: pick(i&1, bmin.X, bmax.X), Y: pick(i&2, bmin.Y, bmax.Y), Z: pick(i&4, bmin.Z, bmax.Z)}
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

// finish computes the piece's hull and wasted volume from surface, the corners of its polygons or the outermost of them; it reports false when the piece's points span no volume.
func (d *decomposer) finish(p *piece, surface []cadcore.Vec3) bool {
	p.solid = float64(d.g.count(p.lo, p.hi)) * d.g.voxelVolume()
	h, err := makeHull(d.withCorners(surface, p.boxMin, p.boxMax))
	if err != nil {
		return false
	}
	p.h = h
	p.waste = max(0, h.vol-p.solid)
	return true
}

// clipPoly returns the part of poly with coordinate a at most v (below) or at least v, or nil when that part has no area. Corners on the plane belong to both parts, and an edge is cut only where it passes from one side to the other.
func clipPoly(poly []cadcore.Vec3, a int, v float64, below bool) []cadcore.Vec3 {
	side := func(p cadcore.Vec3) float64 {
		if below {
			return v - p.Axis(a)
		}
		return p.Axis(a) - v
	}
	var out []cadcore.Vec3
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

func inPlane(poly []cadcore.Vec3, a int, v, eps float64) bool {
	for _, q := range poly {
		if math.Abs(q.Axis(a)-v) > eps {
			return false
		}
	}
	return true
}

// polyNormal returns the area-weighted normal of a planar polygon by Newell's method.
func polyNormal(poly []cadcore.Vec3) cadcore.Vec3 {
	var n cadcore.Vec3
	for i, c := range poly {
		nx := poly[(i+1)%len(poly)]
		n.X += (c.Y - nx.Y) * (c.Z + nx.Z)
		n.Y += (c.Z - nx.Z) * (c.X + nx.X)
		n.Z += (c.X - nx.X) * (c.Y + nx.Y)
	}
	return n
}

// halves returns the parts of p's region on either side of voxel plane k along axis a, without their surfaces and hulls; it reports false when either holds no voxel of the mesh.
func (d *decomposer) halves(p *piece, a, k int) (*piece, *piece, bool) {
	v := d.g.plane(a, k)
	l := &piece{lo: p.lo, hi: p.hi, boxMin: p.boxMin, boxMax: p.boxMax}
	r := &piece{lo: p.lo, hi: p.hi, boxMin: p.boxMin, boxMax: p.boxMax}
	l.hi[a], r.lo[a] = k, k
	l.boxMax.SetAxis(a, v)
	r.boxMin.SetAxis(a, v)
	return l, r, d.g.count(l.lo, l.hi) > 0 && d.g.count(r.lo, r.hi) > 0
}

// cut splits p at voxel plane k along axis a; it reports false when either half holds no voxel of the mesh or spans no volume.
func (d *decomposer) cut(p *piece, a, k int) (*piece, *piece, bool) {
	l, r, ok := d.halves(p, a, k)
	if !ok {
		return nil, nil, false
	}
	v := d.g.plane(a, k)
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
	if !d.finish(l, slices.Concat(l.polys...)) || !d.finish(r, slices.Concat(r.polys...)) {
		return nil, nil, false
	}
	return l, r, true
}

// weigh returns the volume wasted by the halves of p at each voxel plane ks, increasing, along axis a, or +Inf where p cannot be cut.
func (d *decomposer) weigh(p *piece, a int, ks []int) []float64 {
	costs := make([]float64, len(ks))
	var sides []CutSides
	if p.cutter != nil {
		ds := make([]float64, len(ks))
		for i, k := range ks {
			ds[i] = d.g.plane(a, k)
		}
		var normal cadcore.Vec3
		normal.SetAxis(a, 1)
		sides = p.cutter.Cut(normal, ds, 1e-9*d.g.cell)
	}
	Parallel(len(ks), func(i int) {
		var l, r *piece
		var ok bool
		if sides == nil {
			l, r, ok = d.cut(p, a, ks[i])
		} else if l, r, ok = d.halves(p, a, ks[i]); ok {
			ok = d.finish(l, sides[i].Below) && d.finish(r, sides[i].Above)
		}
		costs[i] = math.Inf(1)
		if ok {
			costs[i] = l.waste + r.waste
		}
	})
	return costs
}

// split returns the halves of p at the cut that leaves the least wasted volume, trying candidatesPerAxis planes per axis and then every plane near the best. Cuts within tieTolerance of the best count as equally good, and of those the one across the piece's longest side wins: a ring's waste falls no matter which way it is first cut, and cutting across its height there would only stack rings.
func (d *decomposer) split(p *piece) (*piece, *piece, bool) {
	type cand struct {
		a, k int
		cost float64
	}
	corners := 0
	for _, poly := range p.polys {
		corners += len(poly)
	}
	if corners >= CutterMinCorners {
		p.cutter = NewCutter(p.polys)
		defer func() { p.cutter = nil }()
	}
	var cands []cand
	try := func(a int, ks []int) {
		ks = slices.DeleteFunc(ks, func(k int) bool {
			return k <= p.lo[a] || k >= p.hi[a] || slices.ContainsFunc(cands, func(c cand) bool { return c.a == a && c.k == k })
		})
		for i, cost := range d.weigh(p, a, ks) {
			if !math.IsInf(cost, 1) {
				cands = append(cands, cand{a, ks[i], cost})
			}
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
		var ks []int
		for k := p.lo[a] + stride[a]; k < p.hi[a]; k += stride[a] {
			ks = append(ks, k)
		}
		try(a, ks)
	}
	if len(cands) == 0 {
		return nil, nil, false
	}
	c := choose()
	var ks []int
	for k := c.k - stride[c.a] + 1; k < c.k+stride[c.a]; k++ {
		ks = append(ks, k)
	}
	try(c.a, ks)
	c = choose()
	return d.cut(p, c.a, c.k)
}

// decompose cuts the solid tris enclose into at most maxPieces convex hulls.
func decompose(tris [][3]cadcore.Vec3, maxPieces, res int) ([]Shape, error) {
	bb := cadcore.EmptyBBox()
	bvhTris := make([]cadcore.BVHTri, len(tris))
	for i, t := range tris {
		tb := cadcore.EmptyBBox()
		for _, v := range t {
			bb.Expand(v)
			tb.Expand(v)
		}
		bvhTris[i] = cadcore.BVHTri{V: t, Normal: t[1].Sub(t[0]).Cross(t[2].Sub(t[0])).Norm(), Bounds: tb, Index: i}
	}
	d := &decomposer{g: voxelize(tris, bb, res), bvh: cadcore.NewTriBVH(bvhTris), bb: bb, inside: map[cadcore.Vec3]bool{}}
	d.total = float64(d.g.count([3]int{}, d.g.n)) * d.g.voxelVolume()
	if d.total == 0 {
		return nil, ErrNoVolume
	}
	pad := d.g.cell
	root := &piece{hi: d.g.n, boxMin: bb.Min.Sub(cadcore.Vec3{X: pad, Y: pad, Z: pad}), boxMax: bb.Max.Add(cadcore.Vec3{X: pad, Y: pad, Z: pad})}
	for _, t := range tris {
		root.polys = append(root.polys, []cadcore.Vec3{t[0], t[1], t[2]})
	}
	if !d.finish(root, slices.Concat(root.polys...)) {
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
	type bounds struct{ min, max cadcore.Vec3 }
	box := func(p *piece) bounds {
		bb := cadcore.EmptyBBox()
		for _, v := range p.h.verts {
			bb.Expand(v)
		}
		return bounds{bb.Min, bb.Max}
	}
	touch := func(a, b bounds) bool {
		e := d.g.cell
		return a.min.X <= b.max.X+e && b.min.X <= a.max.X+e && a.min.Y <= b.max.Y+e && b.min.Y <= a.max.Y+e && a.min.Z <= b.max.Z+e && b.min.Z <= a.max.Z+e
	}
	type pair struct{ a, b *piece }
	join := func(p pair) (hull, error) { return makeHull(append(slices.Clone(p.a.h.verts), p.b.h.verts...)) }
	// wastes holds what the pairs seen so far would waste, +Inf for those that cannot merge; each round only adds the pairs of the piece the last one made.
	wastes := map[pair]float64{}
	for len(pieces) > 1 {
		var fresh []pair
		for i := range pieces {
			for j := i + 1; j < len(pieces); j++ {
				p := pair{pieces[i], pieces[j]}
				if _, ok := wastes[p]; !ok {
					fresh = append(fresh, p)
				}
			}
		}
		found := make([]float64, len(fresh))
		Parallel(len(fresh), func(i int) {
			p := fresh[i]
			found[i] = math.Inf(1)
			if !touch(box(p.a), box(p.b)) {
				return
			}
			if h, err := join(p); err == nil {
				found[i] = h.vol - p.a.solid - p.b.solid
			}
		})
		for i, p := range fresh {
			wastes[p] = found[i]
		}
		bi, bj := -1, -1
		bestWaste := tol
		for i := range pieces {
			for j := i + 1; j < len(pieces); j++ {
				if w := wastes[pair{pieces[i], pieces[j]}]; w < bestWaste {
					bi, bj, bestWaste = i, j, w
				}
			}
		}
		if bi < 0 {
			break
		}
		best, err := join(pair{pieces[bi], pieces[bj]})
		if err != nil {
			break
		}
		merged := &piece{h: best, solid: pieces[bi].solid + pieces[bj].solid, waste: max(0, bestWaste), done: true}
		pieces[bi] = merged
		pieces = slices.Delete(pieces, bj, bj+1)
	}
	return pieces
}
