// Package scenepiece tells the pieces a sculpt's covers lay apart where its maps are baked: the frame each draws its pattern in, the joints between them and their worn rims.
package scenepiece

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// jointReach is how wide the shade of a joint is on either side of it, and jointDeep how far the surface rolls down into it, in thicknesses of the piece.
const jointReach, jointDeep = .6, .3

// Set is the pieces of a sculpt's covers.
type Set struct {
	prims []scenesculpt.CompiledPrim
	of    []int32
	list  []piece
}

type piece struct {
	// near are the other pieces whose boxes come within the joint's reach of this one's.
	near []int32
	// lo and hi are the box of the piece and its joints, of the half the file writes.
	lo, hi [3]float64
	// frames are those of the piece and of its reflection, mirror the axis that is taken across or -1.
	frames [2]scenelook.Frame
	mirror int
	out    [3]float64
	// reach is the width of a joint's shade and deep how far the surface rolls down into it, in metres.
	reach, deep float64
	// wide is how far the piece's middle lies in from its outline, in metres, where a pattern follows that (Measure).
	wide float64
}

// New is the set of the pieces among prims, or nil without any.
func New(prims []scenesculpt.CompiledPrim) *Set {
	var s *Set
	var at []int32
	for i := range prims {
		cp := &prims[i]
		if !cp.Plate {
			continue
		}
		if s == nil {
			s = &Set{prims: prims, of: make([]int32, len(prims))}
			for k := range s.of {
				s.of[k] = -1
			}
		}
		h := scenesculpt.PrimThickness(cp)
		pc := piece{mirror: -1, reach: jointReach * h, deep: jointDeep * h}
		if cp.MirrorAxis != "" {
			pc.mirror = scenesculpt.AxisIdx(cp.MirrorAxis)
		}
		r := [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
		if cp.Rotated {
			r = cp.Rot
		}
		pc.out = [3]float64{r[0][2], r[1][2], r[2][2]}
		for side := range pc.frames {
			pc.frames[side] = frame(r, cp.Pos, uint64(2*i+side))
		}
		pc.lo, pc.hi = scenesculpt.PrimBounds(cp)
		for a := range 3 {
			pc.lo[a] -= pc.reach
			pc.hi[a] += pc.reach
		}
		s.of[i] = int32(len(s.list))
		s.list, at = append(s.list, pc), append(at, int32(i))
	}
	if s == nil {
		return nil
	}
	for i := range s.list {
		for j := range s.list {
			if i == j {
				continue
			}
			a, b := &s.list[i], &s.list[j]
			meets := touch(a.lo, a.hi, b.lo, b.hi)
			if m := max(a.mirror, b.mirror); m >= 0 && !meets {
				lo, hi := b.lo, b.hi
				lo[m], hi[m] = -hi[m], -lo[m]
				meets = touch(a.lo, a.hi, lo, hi)
			}
			if meets {
				s.list[i].near = append(s.list[i].near, at[j])
			}
		}
	}
	return s
}

func touch(alo, ahi, blo, bhi [3]float64) bool {
	for a := range 3 {
		if alo[a] > bhi[a] || blo[a] > ahi[a] {
			return false
		}
	}
	return true
}

// frame is the frame the piece numbered key, which lies at pos with the axes r, draws its pattern in: turned about its own outward axis and moved by amounts of its own.
func frame(r [3][3]float64, pos [3]float64, key uint64) scenelook.Frame {
	rnd := func(k uint64) float64 {
		return float64(scenesculpt.Splitmix64(key*0x9e3779b97f4a7c15+k)>>11)*(2.0/(1<<53)) - 1
	}
	turn := .7 * rnd(1)
	c, s := math.Cos(turn), math.Sin(turn)
	var f scenelook.Frame
	for a := range 3 {
		x, y := r[a][0], r[a][1]
		f.Axes[0][a], f.Axes[1][a], f.Axes[2][a] = c*x+s*y, c*y-s*x, r[a][2]
	}
	for a := range 3 {
		f.Origin[a] = pos[a]
		// Far enough apart for every pattern, and near enough for its lattice to keep its precision.
		f.Shift[a] = 400 * rnd(uint64(2+a))
	}
	return f
}

// Mark is where a point lies on its piece: Joint how close to another piece, from 0 to 1, Slope that of the surface rolling down into the joint, to take from the normal, Lean how far its surface leans out of the piece's face, from 0 to 1, and Frame the piece's own.
type Mark struct {
	Frame       *scenelook.Frame
	Joint, Lean float64
	Slope       [3]float64
}

// Has reports whether primitive i is a piece.
func (s *Set) Has(i int) bool { return s != nil && s.of[i] >= 0 }

// At marks the point p of primitive i, a piece, on the surface with unit normal n, for a map with texels of the given size.
func (s *Set) At(i int, p, n [3]float64, texel float64) Mark {
	pc := &s.list[s.of[i]]
	m := Mark{Frame: &pc.frames[0]}
	q, out := p, pc.out
	if pc.mirror >= 0 {
		r := p
		r[pc.mirror] = -r[pc.mirror]
		if scenesculpt.EvalPrim(&s.prims[i], r[0], r[1], r[2]) < scenesculpt.EvalPrim(&s.prims[i], q[0], q[1], q[2]) {
			m.Frame = &pc.frames[1]
			out[pc.mirror] = -out[pc.mirror]
		}
	}
	m.Lean = 1 - math.Abs(scenecore3.Dot3(n, out))
	// A joint narrower than the texels would come and go along its length.
	reach := max(pc.reach, 1.5*texel)
	// Seen from a little above the surface, a piece that stands out beside the point is as near as from the point itself, and one hidden below the face is not.
	top := scenecore3.Vec3Add(p, scenesculpt.Scale3(n, .6*reach))
	for _, j := range pc.near {
		if o := &s.list[s.of[j]]; o.mirror < 0 && reach <= pc.reach && !touch(top, top, o.lo, o.hi) {
			continue
		}
		gap := s.dist(j, top)
		if gap >= reach || 1-gap/reach <= m.Joint {
			continue
		}
		h := .02 * reach
		var g [3]float64
		for a := range 3 {
			b := top
			b[a] += h
			g[a] = (s.dist(j, b) - gap) / h
		}
		// Only a piece to the side makes a joint, not one straight down.
		g = scenecore3.Sub3(g, scenesculpt.Scale3(n, scenecore3.Dot3(g, n)))
		beside := scenesculpt.ClampF64((scenesculpt.Norm3(g)-.35)/.45, 0, 1)
		if t := beside * (1 - max(gap, 0)/reach); t > m.Joint {
			m.Joint, m.Slope = t, scenesculpt.Scale3(g, 2*pc.deep/reach*t)
		}
	}
	return m
}

// dist is the distance from p to primitive j or its reflection, without detail.
func (s *Set) dist(j int32, p [3]float64) float64 {
	cp := &s.prims[j]
	d := scenesculpt.EvalPrim(cp, p[0], p[1], p[2])
	if a := s.list[s.of[j]].mirror; a >= 0 {
		p[a] = -p[a]
		d = min(d, scenesculpt.EvalPrim(cp, p[0], p[1], p[2]))
	}
	return d
}
