package furcoat

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// tucked is how long fur under the skin of another piece may be, and how far its lowest shell may stand off, as a share of how deep it lies there.
const tucked = 0.4

// tuckedLike is how alike, as the cosine between them, hair under another piece's skin and the hair on that skin lie where it needs no shortening, and tuckedUnlike where it gets all of it.
const tuckedLike, tuckedUnlike = 0.9, 0.5

// tuck shortens the fur that grows inside another closed piece of the mesh, such as that on the top of a paw made apart from its leg, so that it stays inside: it would come out through the piece's skin in a ring where the two meet. Hair that lies as the hair on that skin does goes over into it and stays. Deep inside, where a bent joint may bring the skin to light, it stays as it is.
func (s *source) tuck(c *coarse, o Options) {
	piece := s.pieces()
	if piece == nil {
		return
	}
	tip := func(i int, n [3]float64) [3]float64 {
		lie := c.lieOn(n, i, o)
		return unit(add(scale(n, 1-0.3*min(norm(lie), 1)), lie))
	}
	scenesculpt.Parallel(len(c.pos), func(i int) {
		// What lies on another surface, as moss does, is made to grow out of it.
		if c.laid[i] {
			return
		}
		// What lies above a place inside another piece is the inner side of that piece.
		depth, in, skin := math.Inf(1), false, [3]float64{}
		s.all.Walk(c.pos[i], c.nrm[i], 0, math.Inf(1), func(ti int32) bool {
			if piece[s.allPlaces[ti][0]] == piece[c.place[i]] {
				return true
			}
			tri := &s.all.Tris[ti]
			if t, ok := scenecore6.RayTri(c.pos[i], c.nrm[i], tri); ok && t >= 0 && t < depth {
				skin = unit(cross(sub(tri[1], tri[0]), sub(tri[2], tri[0])))
				depth, in = t, dot(skin, c.nrm[i]) > 0
			}
			return true
		})
		if !in {
			return
		}
		if unlike := min((tuckedLike-dot(tip(i, c.nrm[i]), tip(i, skin)))/(tuckedLike-tuckedUnlike), 1); unlike > 0 {
			most := tucked * depth / unlike
			c.len[i], c.lift[i] = min(c.len[i], most), min(c.lift[i], most)
		}
	})
}

// pieces numbers the connected pieces of the mesh by place, nil when only one of them has fur.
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
	furry := map[uint32]bool{}
	for _, t := range s.tris {
		furry[root(s.weld[t.part][t.v[0]])] = true
	}
	if len(furry) < 2 {
		return nil
	}
	for i := range up {
		up[i] = root(uint32(i))
	}
	return up
}
