package sceneboids

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// movingObstacle is an obstacle whose vertices a clip moves, in world space at every baked frame, so skinned and morphed ones move as they are drawn.
type movingObstacle struct {
	node   *rigidNode
	frames [][][3]float64
}

// sampleMoving poses b by pose at every baked frame and splits obstacles into those that stay put and those that move.
func sampleMoving(b *scenemodel.Built, pose func(t float64), obstacles []*rigidNode, o LiquidSimOptions) (still []*rigidNode, moving []*movingObstacle, err error) {
	all := make([]*movingObstacle, len(obstacles))
	for i, rn := range obstacles {
		all[i] = &movingObstacle{node: rn}
	}
	for f := range o.Frames {
		pose(float64(f) / float64(o.FPS))
		posed := map[*scene3d.Node]*rigidNode{}
		for _, rn := range rigidNodes(b) {
			posed[rn.node] = rn
		}
		for i, m := range all {
			rn := posed[m.node.node]
			if rn == nil || len(rn.verts) != len(obstacles[i].verts) {
				return nil, nil, fmt.Errorf("liquidsim: obstacle %q is hidden or changes its mesh at frame %d of the clip; an obstacle must be drawn in every frame", m.node.name, f)
			}
			if f == 0 {
				m.node = rn
			}
			m.frames = append(m.frames, rn.verts)
		}
	}
	pose(0)
	for _, m := range all {
		if m.travels() {
			moving = append(moving, m)
		} else {
			still = append(still, m.node)
		}
	}
	return still, moving, nil
}

// travels reports whether any vertex leaves its place in frame 0.
func (m *movingObstacle) travels() bool {
	for _, vs := range m.frames[1:] {
		for i, v := range vs {
			for c := range 3 {
				if math.Abs(v[c]-m.frames[0][i][c]) > 1e-6 {
					return true
				}
			}
		}
	}
	return false
}

// obstacleSpeed is the speed of the fastest obstacle vertex on the way to frame f, each frame dt long.
func (s *liquidSim) obstacleSpeed(f int, dt float64) float64 {
	var top float64
	for _, m := range s.moving {
		a, b := m.frames[f-1], m.frames[f]
		for i := range a {
			top = max(top, (b[i][0]-a[i][0])*(b[i][0]-a[i][0])+(b[i][1]-a[i][1])*(b[i][1]-a[i][1])+(b[i][2]-a[i][2])*(b[i][2]-a[i][2]))
		}
	}
	return math.Sqrt(top) / dt
}

// moveObstacles puts the moving obstacles where they are the fraction t of the way from frame f-1 to frame f, each frame dt long, with the velocities that brings, and marks the cells inside them and the still ones solid.
func (s *liquidSim) moveObstacles(f int, t, dt float64) {
	if len(s.moving) == 0 {
		return
	}
	var field *meshField
	for _, m := range s.moving {
		a, b := m.frames[max(f-1, 0)], m.frames[f]
		vel := make([][3]float64, len(a))
		rn := &rigidNode{name: m.node.name, tris: m.node.tris, verts: make([][3]float64, len(a))}
		for i := range a {
			for c := range 3 {
				rn.verts[i][c] = a[i][c] + t*(b[i][c]-a[i][c])
				vel[i][c] = (b[i][c] - a[i][c]) / dt
			}
		}
		g := s.meshField([]*rigidNode{rn})
		for i := range g.parts {
			g.parts[i].vel = func(ti int32, u, v float64) [3]float64 {
				tri := rn.tris[ti]
				p, q, r := vel[tri[0]], vel[tri[1]], vel[tri[2]]
				var out [3]float64
				for c := range 3 {
					out[c] = (1-u-v)*p[c] + u*q[c] + v*r[c]
				}
				return out
			}
		}
		field = field.join(g)
	}
	s.obstacle = field.join(s.still)
	s.walls = nil
	clear(s.solid)
	s.markSolid()
	if s.solidVel == nil {
		s.solidVel = make([][3]float64, len(s.solid))
	}
	clear(s.solidVel)
	parallelSlabs(s.nz, func(k0, k1 int) {
		for k := k0; k < k1; k++ {
			for j := range s.ny {
				for i := range s.nx {
					if c := s.Cell(i, j, k); s.solid[c] {
						_, _, s.solidVel[c] = s.obstacle.exact([3]float64{s.lo[0] + (float64(i)+0.5)*s.h, s.lo[1] + (float64(j)+0.5)*s.h, s.lo[2] + (float64(k)+0.5)*s.h})
					}
				}
			}
		}
	})
}

// markSolid marks the cells whose centres the obstacle holds.
func (s *liquidSim) markSolid() {
	for k := range s.nz {
		for j := range s.ny {
			for i := range s.nx {
				if s.obstacle.sampleCell(s, i, j, k) < 0 {
					s.solid[s.Cell(i, j, k)] = true
				}
			}
		}
	}
}

// join is the union of f and g, either of which may be nil.
func (f *meshField) join(g *meshField) *meshField {
	if f == nil || g == nil {
		if f == nil {
			return g
		}
		return f
	}
	out := &meshField{phi: make([]float64, len(f.phi)), parts: append(append([]meshFieldPart(nil), f.parts...), g.parts...)}
	for i := range out.phi {
		out.phi[i] = min(f.phi[i], g.phi[i])
	}
	return out
}

// speedAt is the velocity of the part's surface at the point of triangle ti nearest p, zero for a part that stays put.
func (part *meshFieldPart) speedAt(ti int32, p [3]float64) [3]float64 {
	if part.vel == nil {
		return [3]float64{}
	}
	t := part.bvh.Tris[ti]
	_, u, v := scenecore4.ClosestPointOnTri(p, t[0], t[1], t[2])
	return part.vel(ti, u, v)
}
