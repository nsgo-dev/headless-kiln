package collision

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// hull is a convex polyhedron: its corners, its triangles wound counterclockwise seen from outside, and its volume.
type hull struct {
	verts []cadcore.Vec3
	tris  [][3]int
	vol   float64
}

// makeHull returns the convex hull of pts with only the points it uses as corners.
func makeHull(pts []cadcore.Vec3) (hull, error) {
	tris, err := cadcore.ConvexHullTriangles(pts)
	if err != nil {
		return hull{}, err
	}
	remap := make(map[int]int)
	var h hull
	for _, t := range tris {
		var nt [3]int
		for e, i := range t {
			id, ok := remap[i]
			if !ok {
				id = len(h.verts)
				remap[i] = id
				h.verts = append(h.verts, pts[i])
			}
			nt[e] = id
		}
		h.tris = append(h.tris, nt)
	}
	h.vol = meshVolume(h.verts, h.tris)
	return h, nil
}

// meshVolume returns the signed volume a closed outward-wound triangle mesh encloses, measured from its first corner for precision far from the origin.
func meshVolume(verts []cadcore.Vec3, tris [][3]int) float64 {
	if len(verts) == 0 {
		return 0
	}
	o := verts[0]
	var v float64
	for _, t := range tris {
		a, b, c := verts[t[0]].Sub(o), verts[t[1]].Sub(o), verts[t[2]].Sub(o)
		v += a.Dot(b.Cross(c))
	}
	return v / 6
}

// planes returns the outward unit normal and offset of each triangle of h.
func (h hull) planes() ([]cadcore.Vec3, []float64) {
	ns := make([]cadcore.Vec3, 0, len(h.tris))
	ds := make([]float64, 0, len(h.tris))
	for _, t := range h.tris {
		a, b, c := h.verts[t[0]], h.verts[t[1]], h.verts[t[2]]
		n := b.Sub(a).Cross(c.Sub(a)).Norm()
		if n == (cadcore.Vec3{}) {
			continue
		}
		ns = append(ns, n)
		ds = append(ds, n.Dot(a))
	}
	return ns, ds
}

// capHull returns a hull of at most maxVerts corners chosen from h's: starting from the extreme corners along each axis, it adds the corner farthest outside the hull of those chosen so far until none is left or the limit is reached. The result lies inside h and keeps its most prominent corners.
func capHull(h hull, maxVerts int) (hull, error) {
	if len(h.verts) <= maxVerts {
		return h, nil
	}
	chosen := make([]bool, len(h.verts))
	var sel []int
	add := func(i int) {
		if !chosen[i] {
			chosen[i] = true
			sel = append(sel, i)
		}
	}
	for a := range 3 {
		lo, hi := 0, 0
		for i, p := range h.verts {
			if p.Axis(a) < h.verts[lo].Axis(a) {
				lo = i
			}
			if p.Axis(a) > h.verts[hi].Axis(a) {
				hi = i
			}
		}
		add(lo)
		add(hi)
	}
	pick := func() []cadcore.Vec3 {
		pts := make([]cadcore.Vec3, len(sel))
		for k, i := range sel {
			pts[k] = h.verts[i]
		}
		return pts
	}
	cur, err := makeHull(pick())
	// Too few extremes to span a volume: add the corner farthest from their centroid until they do.
	for err != nil && len(sel) < len(h.verts) {
		var c cadcore.Vec3
		for _, i := range sel {
			c = c.Add(h.verts[i])
		}
		c = c.Scale(1 / float64(len(sel)))
		best, bestD := -1, -1.0
		for i, p := range h.verts {
			if d := p.Sub(c).LenSq(); !chosen[i] && d > bestD {
				best, bestD = i, d
			}
		}
		add(best)
		cur, err = makeHull(pick())
	}
	if err != nil {
		return hull{}, err
	}
	for len(sel) < maxVerts {
		ns, ds := cur.planes()
		// Each block finds its first farthest corner, and the first of the farthest blocks wins, as in one pass over all corners.
		const block = 1024
		bests, bestDs := make([]int, (len(h.verts)+block-1)/block), make([]float64, (len(h.verts)+block-1)/block)
		Parallel(len(bests), func(b int) {
			bests[b] = -1
			for i := b * block; i < min(len(h.verts), (b+1)*block); i++ {
				if chosen[i] {
					continue
				}
				d := math.Inf(-1)
				for f, n := range ns {
					d = max(d, n.Dot(h.verts[i])-ds[f])
				}
				if d > bestDs[b] {
					bests[b], bestDs[b] = i, d
				}
			}
		})
		best, bestD := -1, 0.0
		for b, d := range bestDs {
			if d > bestD {
				best, bestD = bests[b], d
			}
		}
		if best < 0 {
			break
		}
		add(best)
		if cur, err = makeHull(pick()); err != nil {
			return hull{}, err
		}
	}
	return cur, nil
}
