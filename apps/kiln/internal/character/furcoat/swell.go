package furcoat

import (
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// swell is how many shells' distance a shell rises or dips from corner to corner.
const swell = 1.5

// height is how high the shell k of shells stands over the corner at p, as a share of the fur's length. Even shells, seen edge on at the outline of a body, leave gaps of light between them like the teeth of a comb; so each rises and dips from corner to corner and shows the strands at the height it has there, and the next ones close its gaps. The shell that casts the coat's shadow (see Middle) stays even.
func height(p [3]float64, k, shells int) float64 {
	n := float64(shells)
	if k == shells/2+1 {
		return float64(k) / n
	}
	h := uint64(k)
	for _, v := range p {
		// The corners of a seam lie in the same place and have to rise alike.
		h = mix(h ^ math.Float64bits(v))
	}
	return min(max(float64(k)+swell*(2*unitFloat(h)-1), 1), n) / n
}

// layersOf is how many times the corners and the triangles of p repeat, layer on layer, or 1 when they do not. A file may turn the corners of a triangle round, so their order does not count.
func layersOf(p *scenemodel.Part) int {
	idx := p.Mesh.Indices
	for l := min(MaxShells, len(p.Mesh.Positions)/3); l > 1; l-- {
		if len(p.Mesh.Positions)%l != 0 || len(idx)%(3*l) != 0 {
			continue
		}
		n, each, same := uint32(len(p.Mesh.Positions)/l), len(idx)/l, true
		for t := each; t < len(idx) && same; t += 3 {
			a, b := [3]uint32(idx[t-each:t-each+3]), [3]uint32(idx[t:t+3])
			slices.Sort(a[:])
			slices.Sort(b[:])
			same = b[0] == a[0]+n && b[1] == a[1]+n && b[2] == a[2]+n
		}
		if same {
			return l
		}
	}
	return 1
}
