package scenesurface

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// walked is what near.at finds, by a walk through the whole shape that leaves no face out.
func walked(s *shape, t int32, p vec) form {
	n, piece, reach := s.normal[t], s.piece[t], s.reach[s.piece[t]]
	var edges, joints pair
	var walls []side
	limit := max(reach, s.deep)
	s.bvh.Within(p, limit, func(ti int32) {
		if ti == t {
			return
		}
		tri := &s.bvh.Tris[ti]
		o := s.normal[ti]
		c := dot(n, o)
		if c > 0.95 {
			return
		}
		q, _, _ := scenecore4.ClosestPointOnTri(p, tri[0], tri[1], tri[2])
		away := sub(q, p)
		d := length(away)
		if d >= limit {
			return
		}
		up := dot(away, n)
		if s.piece[ti] == piece && d < reach && c > -0.6 && up <= 1e-3*reach && dot(away, o) >= -1e-3*reach {
			turn := math.Acos(min(1, max(-1, c)))
			edges.add(ease(dullTurn, sharpTurn, turn)*(1-d/reach), d, along(o, n))
			return
		}
		if up < -1e-3*limit {
			return
		}
		facing := 1.0
		if d > 1e-6 {
			facing = max(0, -dot(away, o)/d)
		}
		if deep := s.ledge[s.piece[ti]]; d < deep {
			joints.add(facing*(1-d/deep), d, along(away, n))
		}
		if s.piece[ti] != piece && facing > 0 {
			rise := max(dot(sub(tri[0], p), n), dot(sub(tri[1], p), n), dot(sub(tri[2], p), n))
			walls = append(walls, side{facing, d - 0.3*reach*ease(0, 0.03, rise/reach), along(away, n)})
		}
	})
	for i := range edges {
		e, open := &edges[i], s.hold[piece]
		for _, w := range walls {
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

// TestNear checks that what near finds on a heap of boxes, pipes and slivers that lie through and on one another is to the last bit what a walk through all of them finds.
func TestNear(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 11))
	var tris [][3]vec
	for i := range 30 {
		m := box(float32(0.02+0.1*rng.Float64()), float32(0.004+0.03*rng.Float64()), float32(0.02+0.1*rng.Float64()))
		if i%3 == 0 {
			m = pipe(0.005+0.02*rng.Float64(), 0.03+0.05*rng.Float64(), 10, 2)
		}
		x := unit(vec{rng.Float64() - 0.5, rng.Float64() - 0.5, rng.Float64() - 0.5})
		if i%4 == 0 {
			x = vec{1, 0, 0}
		}
		y, z := basis(x)
		at := vec{0.15 * rng.Float64(), 0.06 * rng.Float64(), 0.15 * rng.Float64()}
		tris = append(tris, placed(&m, x, y, z, at)...)
	}
	for range 10 {
		a := vec{0.15 * rng.Float64(), 0.06 * rng.Float64(), 0.15 * rng.Float64()}
		tris = append(tris, [3]vec{a, {a[0] + 0.1, a[1], a[2]}, {a[0] + 0.05, a[1] + 1e-7, a[2]}})
	}
	for _, size := range []struct{ reach, finest float64 }{{0.004, 0.0005}, {0.012, 0.001}, {0.03, 0.02}} {
		s := newShape(tris, size.reach, size.finest)
		around := &near{s: s}
		asked, edged, sheltered := 0, 0, 0
		for i, q := range tris {
			var points []vec
			for k := range 12 {
				u, v := rng.Float64(), rng.Float64()
				if k < 4 {
					// Close to one another and to an edge.
					u, v = 0.01*u, 0.3+0.01*v
				}
				if u+v > 1 {
					u, v = 1-u, 1-v
				}
				var p vec
				for a := range p {
					p[a] = q[0][a]*(1-u-v) + q[1][a]*u + q[2][a]*v
				}
				points = append(points, p)
			}
			for _, few := range [][]vec{points, points[:4], points[7:8]} {
				lo, hi := bounds(few)
				around.look(int32(i), lo, hi)
				for _, p := range few {
					want, got := walked(s, int32(i), p), around.at(p)
					if got != want {
						t.Fatalf("reach %g: triangle %d at %v has %+v, a walk finds %+v", size.reach, i, p, got, want)
					}
					if crevice := around.creviceAt(p); math.Abs(crevice-want.crevice) > 1e-9 {
						t.Fatalf("reach %g: triangle %d at %v lies %g deep in a crevice, a walk finds %g", size.reach, i, p, crevice, want.crevice)
					}
					if want.edge > 0 {
						edged++
					}
					if want.crevice > 0 {
						sheltered++
					}
					asked++
				}
			}
		}
		if edged < asked/20 || sheltered < asked/20 {
			t.Errorf("reach %g: %d of %d points by an edge and %d in a crevice, want more for the test to say anything", size.reach, edged, asked, sheltered)
		}
	}
}

func basis(x vec) (y, z vec) {
	up := vec{0, 1, 0}
	if math.Abs(x[1]) > 0.9 {
		up = vec{1, 0, 0}
	}
	z = unit(cross(x, up))
	return cross(z, x), z
}

func placed(m *render3d.Mesh, x, y, z, at vec) [][3]vec {
	idx := indices(m)
	out := make([][3]vec, len(idx)/3)
	for c, i := range idx {
		p := m.Positions[i]
		for a := range 3 {
			out[c/3][c%3][a] = at[a] + x[a]*float64(p.X) + y[a]*float64(p.Y) + z[a]*float64(p.Z)
		}
	}
	return out
}

func bounds(points []vec) (lo, hi vec) {
	lo, hi = points[0], points[0]
	for _, p := range points {
		for a := range 3 {
			lo[a], hi[a] = min(lo[a], p[a]), max(hi[a], p[a])
		}
	}
	return lo, hi
}
