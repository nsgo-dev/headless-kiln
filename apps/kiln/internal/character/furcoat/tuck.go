package furcoat

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// tucked is how long fur under the skin of another piece may be, and how far its lowest shell may stand off, as a share of how deep it lies there.
const tucked = 0.4

// tuck shortens the fur that grows inside another closed piece of the mesh, such as that on the top of a paw made apart from its leg, so that it stays inside: it would come out through the piece's skin in a ring where the two meet. Deep inside, where a bent joint may bring the skin to light, it stays as it is.
func (s *source) tuck(c *coarse) {
	piece := s.pieces()
	if piece == nil {
		return
	}
	scenesculpt.Parallel(len(c.pos), func(i int) {
		// What lies above a place inside another piece is the inner side of that piece.
		depth, in := math.Inf(1), false
		s.all.Walk(c.pos[i], c.nrm[i], 0, math.Inf(1), func(ti int32) bool {
			if piece[s.allPlaces[ti][0]] == piece[c.place[i]] {
				return true
			}
			tri := &s.all.Tris[ti]
			if t, ok := scenecore6.RayTri(c.pos[i], c.nrm[i], tri); ok && t >= 0 && t < depth {
				depth, in = t, dot(cross(sub(tri[1], tri[0]), sub(tri[2], tri[0])), c.nrm[i]) > 0
			}
			return true
		})
		if in {
			c.len[i], c.lift[i] = min(c.len[i], tucked*depth), min(c.lift[i], tucked*depth)
		}
	})
}

// pieces numbers the connected pieces of the mesh by place, nil when it is a single one.
func (s *source) pieces() []uint32 {
	up := make([]uint32, len(s.places))
	for i := range up {
		up[i] = uint32(i)
	}
	root := func(i uint32) uint32 {
		for up[i] != i {
			up[i] = up[up[i]]
			i = up[i]
		}
		return i
	}
	for _, t := range s.allPlaces {
		a := root(t[0])
		for _, v := range t[1:] {
			b := root(v)
			up[max(a, b)] = min(a, b)
			a = min(a, b)
		}
	}
	if len(s.allPlaces) == 0 {
		return nil
	}
	first, several := root(s.allPlaces[0][0]), false
	for _, t := range s.allPlaces {
		several = several || root(t[0]) != first
	}
	if !several {
		return nil
	}
	for i := range up {
		up[i] = root(uint32(i))
	}
	return up
}
