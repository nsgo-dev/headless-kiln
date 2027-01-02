package furcoat

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// raisePasses is how often raise looks again after lifting: a corner moves along its own normal, which at the tip of an ear is far from that of the triangle it has to lift.
const raisePasses = 8

// raiseLast is how much farther than its limit a corner goes in the later half of the passes, where the skin still shows: a little swelling is seen less than a bald patch.
const raiseLast = 2

// raise lifts the corners of c until no furry skin stands out of the coarse mesh, where it would show as a bald patch in the fur. Corner i goes no further than most[i] unless that leaves a patch, and a place farther than limit from the mesh is none of its surface.
func (s *source) raise(c *coarse, limit float64, most []float64) {
	if len(c.idx) == 0 {
		return
	}
	flat, outs := make([][3][3]float64, len(c.idx)/3), make([][3]float64, len(c.idx)/3)
	stands := make([]stand, len(s.tris))
	for pass := range raisePasses {
		for t := range flat {
			for k, i := range c.idx[3*t : 3*t+3] {
				flat[t][k] = add(c.pos[i], scale(c.nrm[i], c.lift[i]))
			}
			outs[t] = unit(cross(sub(flat[t][1], flat[t][0]), sub(flat[t][2], flat[t][0])))
		}
		shells := scenecore8.NewSurfaceBVH(flat)
		s.standing(shells, outs, limit, stands)
		raised, want := false, make([]float64, len(c.pos))
		for i := range stands {
			for k, e := range stands[i].by {
				if e <= 1e-6 {
					continue
				}
				raised = true
				ti := stands[i].tri[k]
				for _, v := range c.idx[3*ti : 3*ti+3] {
					want[v] = max(want[v], e)
				}
			}
		}
		if !raised {
			break
		}
		for i, e := range want {
			far := most[i]
			if pass >= raisePasses/2 {
				far *= raiseLast
			}
			if c.bare[i] > 0.1 {
				// At its edge the fur runs out flat on the skin.
				far = min(far, 0.2*limit)
			}
			if c.under[i] {
				far = 0
			}
			c.lift[i] = min(c.lift[i]+e, far)
		}
	}
}

// stand is how far a furry triangle's corners and its middle stand out of a coarse mesh, each over the triangle of it in tri, -1 for none.
type stand struct {
	tri [4]int32
	by  [4]float64
}

// standing measures into how far the furry skin, but for its edge, stands out of mesh, whose triangles face outs; nothing farther than reach from it counts.
func (s *source) standing(mesh *scenecore7.SurfaceBVH, outs [][3]float64, reach float64, into []stand) {
	over := func(q, n [3]float64) (int32, float64) {
		// The far side of a thin part is not what this side of it has to cover.
		ti, _ := mesh.ClosestWithin(q, func(t int32) bool { return dot(n, outs[t]) > 0 }, reach)
		if ti < 0 {
			return -1, 0
		}
		// At a ridge the plane of either triangle may say nothing of a place beyond both.
		f := &mesh.Tris[ti]
		on, _, _ := scenecore4.ClosestPointOnTri(q, f[0], f[1], f[2])
		return ti, max(dot(sub(q, f[0]), outs[ti]), dot(sub(q, on), n))
	}
	scenesculpt.ParallelChunks(len(s.tris), func(lo, hi int) {
		for ti := lo; ti < hi; ti++ {
			t, o := s.tris[ti], &into[ti]
			if s.edge(t) {
				*o = stand{tri: [4]int32{-1, -1, -1, -1}}
				continue
			}
			w := &s.world[ti]
			var mid [3]float64
			for k, v := range t.v {
				o.tri[k], o.by[k] = over(w[k], s.normals[t.part][v])
				mid = add(mid, scale(w[k], 1.0/3))
			}
			o.tri[3], o.by[3] = over(mid, unit(cross(sub(w[1], w[0]), sub(w[2], w[0]))))
		}
	})
}

// edge reports whether t is at the edge of the fur, which runs out flat on the skin.
func (s *source) edge(t srcTri) bool {
	for _, v := range t.v {
		if c := &s.covers[t.part][v]; c.Share <= 0 || c.Bare > 0.5 || c.Under {
			return true
		}
	}
	return false
}

// points puts the corners of m, a simplified copy of the furry surface, back on the tips it cut off, such as an ear's: where the surface goes on past the end of the mesh, the nearest corner moves out to the farthest of it.
func (s *source) points(m *render3d.Mesh) {
	for range 2 {
		flat, outs := make([][3][3]float64, len(m.Indices)/3), make([][3]float64, len(m.Indices)/3)
		for t := range flat {
			for k, i := range m.Indices[3*t : 3*t+3] {
				flat[t][k] = array(m.Positions[i])
			}
			outs[t] = unit(cross(sub(flat[t][1], flat[t][0]), sub(flat[t][2], flat[t][0])))
		}
		mesh := scenecore8.NewSurfaceBVH(flat)
		far, to := make([]float64, len(m.Positions)), make([][3]float64, len(m.Positions))
		nears := make([][3]int32, len(s.tris))
		scenesculpt.ParallelChunks(len(s.tris), func(lo, hi int) {
			for ti := lo; ti < hi; ti++ {
				if s.edge(s.tris[ti]) {
					continue
				}
				for k := range 3 {
					nears[ti][k], _ = mesh.Closest(s.world[ti][k], nil)
				}
			}
		})
		for ti, t := range s.tris {
			if s.edge(t) {
				continue
			}
			for k, v := range t.v {
				q, n := s.world[ti][k], s.normals[t.part][v]
				near := nears[ti][k]
				f := &flat[near]
				on, _, _ := scenecore4.ClosestPointOnTri(q, f[0], f[1], f[2])
				way := sub(q, on)
				d, edge := norm(way), norm(sub(f[1], f[0]))
				if d < 0.06*edge || d > edge || dot(way, n) < 0 || dot(way, outs[near]) > 0.5*d {
					continue
				}
				best := 0
				for c := range 3 {
					if norm(sub(q, f[c])) < norm(sub(q, f[best])) {
						best = c
					}
				}
				if i := m.Indices[3*near+int32(best)]; d > far[i] {
					far[i], to[i] = d, q
				}
			}
		}
		moved := false
		for i, d := range far {
			if d > 0 && !turns(m, uint32(i), to[i], outs) {
				m.Positions[i], moved = vec3(to[i]), true
			}
		}
		if !moved {
			return
		}
	}
}

// turns reports whether a triangle of m, whose way out is in outs, would turn away with the corner i at p.
func turns(m *render3d.Mesh, i uint32, p [3]float64, outs [][3]float64) bool {
	for t, out := range outs {
		v := m.Indices[3*t : 3*t+3]
		if v[0] != i && v[1] != i && v[2] != i {
			continue
		}
		var at [3][3]float64
		for k, j := range v {
			at[k] = array(m.Positions[j])
			if j == i {
				at[k] = p
			}
		}
		if dot(unit(cross(sub(at[1], at[0]), sub(at[2], at[0]))), out) < 0.6 {
			return true
		}
	}
	return false
}
