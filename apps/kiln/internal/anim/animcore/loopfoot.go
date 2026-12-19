package animcore

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Track each sole sample in the frame of its dominant foot or toe joint.
type LoopFoot struct {
	Side        string `json:"-" yaml:"-" xml:"-"`
	HeldAtBlend bool
	Leg         GaitLeg
	Points      map[int][]math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
}

func (foot *LoopFoot) Low(g []math3d.Transform) float32 {
	low := float32(math.MaxFloat32)
	for j, pts := range foot.Points {
		m := g[j].ToMat4()
		for _, pt := range pts {
			low = min(low, m.TransformPoint(pt).Y)
		}
	}
	return low
}

// Redistribute the horizontal displacement with a triangular velocity pulse. Keep the two keys at each end, including the matched seam velocity, and reject changes that increase peak acceleration or deviate too far from the authored path.
func SmoothFootPath(path []math3d.Vec3, times []float64, limit float32) {
	n := len(path) - 1
	step := float32(times[1] - times[0])
	velocity := func(k int) math3d.Vec3 {
		d := path[k].Sub(path[k-1])
		d.Y = 0
		return d.Scale(step / float32(times[k]-times[k-1]))
	}
	from, to := velocity(1), velocity(n)
	var peak, sum float32
	prev := from
	var residual math3d.Vec3
	for k := 2; k < n; k++ {
		v := velocity(k)
		peak = max(peak, v.Sub(prev).Len())
		prev = v
		u := float32(k-1) / float32(n-1)
		residual = residual.Add(v.Sub(from.Lerp(to, u)))
		sum += min(u, 1-u)
	}
	peak = max(peak, to.Sub(prev).Len())
	pulse := residual.Scale(1 / sum)
	if pulse.Len()+to.Sub(from).Len() >= peak*float32(n-1) {
		return
	}
	pos := path[1]
	candidate := make([]math3d.Vec3, n)
	for k := 2; k < n-1; k++ {
		u := float32(k-1) / float32(n-1)
		pos = pos.Add(from.Lerp(to, u)).Add(pulse.Scale(min(u, 1-u)))
		pos.Y = path[k].Y
		if pos.Sub(path[k]).Len() > limit {
			return
		}
		// Retain half of the authored timing to avoid concentrating the stride into the middle frame.
		candidate[k] = path[k].Lerp(pos, .5)
	}
	copy(path[2:n-1], candidate[2:n-1])
}
