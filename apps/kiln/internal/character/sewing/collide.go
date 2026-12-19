package sewing

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
)

// collider answers signed distances to the body's surface, positive outside. A body is often closed parts that overlap, such as arm tubes running into the torso, so each part answers on its own and the body's distance is the least of them: inside any part is inside the body.
type collider struct {
	parts []*bodyPart
}

// bodyPart is one connected piece of the body's surface.
type bodyPart struct {
	bvh    *scenecore7.SurfaceBVH
	tris   [][3]v3
	nrm    []v3
	lo, hi v3
}

func newCollider(tris [][3]v3) *collider {
	// Join triangles sharing a corner into parts.
	index := map[v3]int{}
	parent := []int{}
	find := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	corner := make([][3]int, len(tris))
	for ti, t := range tris {
		for k, p := range t {
			id, ok := index[p]
			if !ok {
				id = len(parent)
				index[p] = id
				parent = append(parent, id)
			}
			corner[ti][k] = id
		}
		for k := 1; k < 3; k++ {
			a, b := find(corner[ti][0]), find(corner[ti][k])
			if a != b {
				parent[max(a, b)] = min(a, b)
			}
		}
	}
	c := &collider{}
	byRoot := map[int]*bodyPart{}
	for ti, t := range tris {
		r := find(corner[ti][0])
		bp, ok := byRoot[r]
		if !ok {
			bp = &bodyPart{lo: v3{math.Inf(1), math.Inf(1), math.Inf(1)}, hi: v3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}}
			byRoot[r] = bp
			c.parts = append(c.parts, bp)
		}
		bp.tris = append(bp.tris, t)
		bp.nrm = append(bp.nrm, norm3(cross3(sub3(t[1], t[0]), sub3(t[2], t[0]))))
		for _, p := range t {
			for a := range 3 {
				bp.lo[a], bp.hi[a] = min(bp.lo[a], p[a]), max(bp.hi[a], p[a])
			}
		}
	}
	for _, bp := range c.parts {
		bp.bvh = scenecore8.NewSurfaceBVH(bp.tris)
	}
	return c
}

// query returns p's signed distance from the body, the closest point of the part it is nearest the surface of (or deepest inside), and the direction out of that part there.
func (c *collider) query(p v3) (float64, v3, v3) {
	best, bq, bn := math.Inf(1), p, v3{0, 1, 0}
	for _, bp := range c.parts {
		// a part whose bounds lie farther than the best outside distance can neither be nearer nor hold p
		var d2 float64
		for a := range 3 {
			if e := max(bp.lo[a]-p[a], p[a]-bp.hi[a], 0); e > 0 {
				d2 += e * e
			}
		}
		if best >= 0 && d2 > best*best {
			continue
		}
		sd, q, n := bp.query(p)
		if sd < best {
			best, bq, bn = sd, q, n
		}
	}
	return best, bq, bn
}

// query is the part's signed distance at p, its closest point and the way out there. Where the closest point is a triangle's edge or corner, the side comes from every triangle that close, summed, so a crease does not flip it.
func (bp *bodyPart) query(p v3) (float64, v3, v3) {
	ti, dist := bp.bvh.Closest(p, nil)
	t := &bp.tris[ti]
	q, u, v := scenecore4.ClosestPointOnTri(p, t[0], t[1], t[2])
	n := bp.nrm[ti]
	const eps = 1e-6
	if u <= eps || v <= eps || 1-u-v <= eps {
		var sum v3
		bp.bvh.Within(p, dist+1e-7, func(tj int32) {
			s := &bp.tris[tj]
			qj, _, _ := scenecore4.ClosestPointOnTri(p, s[0], s[1], s[2])
			if len3(sub3(p, qj)) <= dist+1e-7 {
				sum = add3(sum, bp.nrm[tj])
			}
		})
		if len3(sum) > 1e-9 {
			n = norm3(sum)
		}
	}
	d := sub3(p, q)
	if dist < 1e-9 {
		return 0, q, n
	}
	if dot3(d, n) >= 0 {
		return dist, q, scale3(d, 1/dist)
	}
	return -dist, q, scale3(d, -1/dist)
}
