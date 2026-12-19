package scenecore7

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
)

// within calls f with every triangle whose bounds lie within r of p.
func (b *SurfaceBVH) Within(p [3]float64, r float64, f func(ti int32)) {
	if len(b.Nodes) == 0 {
		return
	}
	r2 := r * r
	var stack [64]int32
	sp := 1
	for sp > 0 {
		sp--
		n := &b.Nodes[stack[sp]]
		if scenecore1.PointAABBDistSq(p, n.Lo, n.Hi) > r2 {
			continue
		}
		if n.Left < 0 {
			for _, ti := range b.Order[n.Start : n.Start+n.Count] {
				f(ti)
			}
			continue
		}
		stack[sp], stack[sp+1] = n.Left, n.Right
		sp += 2
	}
}
