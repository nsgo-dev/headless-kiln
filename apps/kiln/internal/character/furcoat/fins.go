package furcoat

import (
	"os"
	"strconv"
)

func tryNum(name string, d float64) float64 {
	if v, err := strconv.ParseFloat(os.Getenv(name), 64); err == nil {
		return v
	}
	return d
}

var (
	tryFins = tryNum("KT_FINS", 1)
	tryLow  = tryNum("KT_LOW", 0.6)
	tryTop  = tryNum("KT_TOP", 1)
)

// finTris is how many triangles of fins stand for each triangle of the skin: two each way on every edge, which two triangles share.
const finTris = 6

// fins are upright sheets of fur along the edges of c, which the shells seen edge on leave gaps between. They stand on two more layers of corners: first, at the skin, and the one after it, at the tips.
func (c *coarse) fins(first uint32) []uint32 {
	n := uint32(len(c.pos))
	type edge [2][3]float64
	seen := map[edge]bool{}
	var out []uint32
	for t := 0; t < len(c.idx); t += 3 {
		for e := range 3 {
			i, j := c.idx[t+e], c.idx[t+(e+1)%3]
			// The corners of a seam lie in the same place twice.
			if seen[edge{c.pos[i], c.pos[j]}] || seen[edge{c.pos[j], c.pos[i]}] {
				continue
			}
			seen[edge{c.pos[i], c.pos[j]}] = true
			if unitFloat(mix(uint64(i)*1000003^uint64(j))) >= tryFins {
				continue
			}
			i, j = first+i, first+j
			out = append(out, i, j, i+n, j, j+n, i+n, j, i, i+n, j, i+n, j+n)
		}
	}
	return out
}
