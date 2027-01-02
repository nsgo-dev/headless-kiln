package furcoat

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

const (
	// maxStride is the most a strand may step sideways from shell to shell, in cells of the pattern, before its slices are left apart, and strideStep how finely the strands of a colour map follow it.
	maxStride  = 4.0
	strideStep = 0.5
)

// comb turns the pieces of the unfolded fur so that each leans along the second axis of the strand pattern, and keeps how far, in cells, the tip of a strand at each vertex moves from one of the shells to the next. It returns the mean of that.
//
// A shell shows a slice of each strand. Where the fur lies down, the slices of a thin strand no longer meet and the coat breaks up into the teeth of a comb; the pattern draws them longer by this much (see newPattern).
func (c *coarse) comb(o Options, shells int) float64 {
	c.stride = make([]float64, len(c.pos))
	sum, all := 0.0, 0.0
	for _, ch := range c.charts() {
		var verts []uint32
		seen := map[uint32]bool{}
		var way [2]float64
		for _, t := range ch.tris {
			v := c.idx[3*t : 3*t+3]
			area := norm(cross(sub(c.pos[v[1]], c.pos[v[0]]), sub(c.pos[v[2]], c.pos[v[0]])))
			for _, i := range v {
				lie, l := c.lie(int(i), o), c.len[i]
				if !seen[i] {
					seen[i], verts = true, append(verts, i)
					// A tip leans with the square of its height, twice as fast at the end as on average.
					c.stride[i] = min(2*l*norm(lie)/(float64(shells)*o.cell()), maxStride)
				}
				way[0] += area * l * lie[(c.axis[i]+1)%3]
				way[1] += area * l * lie[(c.axis[i]+2)%3]
				sum, all = sum+area*c.stride[i], all+area
			}
		}
		long := math.Hypot(way[0], way[1])
		if long < 1e-12 {
			continue
		}
		x, y := way[0]/long, way[1]/long
		for _, i := range verts {
			u := c.uv[i]
			c.uv[i] = [2]float64{u[0]*y - u[1]*x, u[0]*x + u[1]*y}
		}
	}
	if all == 0 {
		return 0
	}
	return sum / all
}

// strides are the patterns for the strides the vertices of c have, every strideStep.
func (c *coarse) strides(o Options) []*strands {
	used := make([]bool, strideLevel(maxStride)+1)
	for t := 0; t < len(c.idx); t += 3 {
		v := c.idx[t : t+3]
		lo, hi := min(c.stride[v[0]], c.stride[v[1]], c.stride[v[2]]), max(c.stride[v[0]], c.stride[v[1]], c.stride[v[2]])
		for l := strideLevel(lo); l <= strideLevel(hi); l++ {
			used[l] = true
		}
	}
	out := make([]*strands, len(used))
	scenesculpt.Parallel(len(out), func(l int) {
		if used[l] {
			out[l] = newPattern(o, float64(l)*strideStep)
		}
	})
	return out
}

// strideLevel is the place of a stride among strides, the next one up, so that the slices meet.
func strideLevel(stride float64) int { return int(math.Ceil(stride/strideStep - 1e-9)) }
