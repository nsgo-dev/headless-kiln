package scenecore7

// visit walks the hierarchy, entering a node when enter accepts its box and calling leaf with each triangle of an entered leaf; leaf returning false stops the walk.
func (b *SurfaceBVH) Visit(enter func(lo, hi [3]float64) bool, leaf func(ti int32) bool) {
	if len(b.Nodes) == 0 {
		return
	}
	var stack [64]int32
	sp := 1
	for sp > 0 {
		sp--
		n := &b.Nodes[stack[sp]]
		if !enter(n.Lo, n.Hi) {
			continue
		}
		if n.Left < 0 {
			for _, ti := range b.Order[n.Start : n.Start+n.Count] {
				if !leaf(ti) {
					return
				}
			}
			continue
		}
		stack[sp], stack[sp+1] = n.Right, n.Left
		sp += 2
	}
}
