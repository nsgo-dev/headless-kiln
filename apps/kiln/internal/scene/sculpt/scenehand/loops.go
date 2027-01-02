package scenehand

import (
	"cmp"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

const (
	// LoopShare is the share of a hand's triangles that Loops lays round its joints.
	LoopShare = .35
	// loopEvery is how far apart, in radii of a finger, the rings round a joint lie, and loopReach how far from the joint they go.
	loopEvery, loopReach = .6, 1.2
	loopPasses           = 12
)

// Joint is a place a finger bends at: where it lies, the way the finger runs through it and its radius.
type Joint struct {
	At, Along math3d.Vec3
	R         float32
}

// Joints are the bends of the fingers and the thumb among prims, the members of a hand's group, and of the mirrored hand where there is one.
func Joints(prims []scenesculpt.CompiledPrim, members []int32) []Joint {
	var out []Joint
	for _, i := range members {
		t := prims[i].Tube
		// Only they have as many points.
		if t == nil || t.Closed || len(t.PointT) < 6 {
			continue
		}
		at := make([]scenesculpt.TubeStation, len(t.PointT))
		for _, s := range t.Stations(0) {
			for k, pt := range t.PointT {
				if math.Abs(s.T-pt) <= math.Abs(at[k].T-pt) {
					at[k] = s
				}
			}
		}
		for k := 1; k+1 < len(at); k++ {
			to := scenecore3.Sub3(at[k].Pos, at[k-1].Pos)
			on := scenecore3.Sub3(at[k+1].Pos, at[k].Pos)
			if scenecore3.Dot3(scenesculpt.Unit3(to), scenesculpt.Unit3(on)) > .998 {
				continue
			}
			pos, along := at[k].Pos, scenesculpt.Unit3(scenecore3.Sub3(at[k+1].Pos, at[k-1].Pos))
			out = append(out, Joint{At: vec(pos), Along: vec(along), R: float32(at[k].R)})
			if prims[i].MirrorAxis != "" {
				// The other hand of the pair.
				ax := scenesculpt.AxisIdx(prims[i].MirrorAxis)
				pos[ax], along[ax] = -pos[ax], -along[ax]
				out = append(out, Joint{At: vec(pos), Along: vec(along), R: float32(at[k].R)})
			}
		}
	}
	return out
}

func vec(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

// Loops is m, a hand's decimated surface, with rings of vertices round its joints, where a finger bends sharply once it is rigged: decimating leaves a straight finger long thin triangles that run past them, and bent those show as corners and creases. It takes at most most triangles in all.
func Loops(m render3d.Mesh, joints []Joint, most int) render3d.Mesh {
	if len(m.Normals) != len(m.Positions) || len(joints) == 0 {
		return m
	}
	m.Positions, m.Normals, m.Indices = slices.Clone(m.Positions), slices.Clone(m.Normals), slices.Clone(m.Indices)
	// over is how many times too long the edge from a to b is.
	over := func(a, b uint32) float32 {
		p := m.Positions[a]
		d := m.Positions[b].Sub(p)
		size := max(d.Dot(d), 1e-20)
		worst := float32(0)
		for i := range joints {
			j := &joints[i]
			// An edge that only ends near the joint bends with it too.
			near := min(max(j.At.Sub(p).Dot(d)/size, 0), 1)
			if p.Add(d.Scale(near)).Sub(j.At).Len() > loopReach*j.R {
				continue
			}
			if l := d.Dot(j.Along); l < 0 {
				worst = max(worst, -l/(loopEvery*j.R))
			} else {
				worst = max(worst, l/(loopEvery*j.R))
			}
		}
		return worst
	}
	type edge struct {
		a, b uint32
		by   float32
	}
	for range loopPasses {
		across := make(map[[2]uint32]int, len(m.Indices))
		for i := range m.Indices {
			across[[2]uint32{m.Indices[i], m.Indices[i-i%3+(i+1)%3]}] = i
		}
		var long []edge
		for i, a := range m.Indices {
			b := m.Indices[i-i%3+(i+1)%3]
			if _, ok := across[[2]uint32{b, a}]; !ok || a > b {
				continue
			}
			if by := over(a, b); by > 1 {
				long = append(long, edge{a, b, by})
			}
		}
		slices.SortStableFunc(long, func(x, y edge) int { return cmp.Compare(y.by, x.by) })
		done := map[int]bool{}
		for _, e := range long {
			if len(m.Indices)/3+2 > most {
				return m
			}
			i, o := across[[2]uint32{e.a, e.b}], across[[2]uint32{e.b, e.a}]
			if done[i/3] || done[o/3] {
				continue
			}
			done[i/3], done[o/3] = true, true
			mid := uint32(len(m.Positions))
			p, n := between(&m, e.a, e.b)
			m.Positions, m.Normals = append(m.Positions, p), append(m.Normals, n)
			for _, c := range [2]int{i, o} {
				t := c - c%3
				from, far := m.Indices[c], m.Indices[t+(c+2)%3]
				m.Indices[c] = mid
				m.Indices = append(m.Indices, from, mid, far)
			}
		}
		if len(long) == 0 {
			break
		}
	}
	return m
}

// between is the middle of the surface from a to b, which bulges as far as their normals say, and its normal.
func between(m *render3d.Mesh, a, b uint32) (math3d.Vec3, math3d.Vec3) {
	p, q, n, o := m.Positions[a], m.Positions[b], m.Normals[a], m.Normals[b]
	mid := p.Add(q).Scale(.5)
	lift := n.Scale(mid.Sub(p).Dot(n)).Add(o.Scale(mid.Sub(q).Dot(o)))
	up := n.Add(o)
	if l := up.Len(); l > 1e-6 {
		return mid.Sub(lift.Scale(.25)), up.Scale(1 / l)
	}
	return mid, n
}
