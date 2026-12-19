package scenecore2

import (
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// forEachTriangle calls f with the vertex indices of every triangle of m, indexed or not, skipping indices out of range.
func ForEachTriangle(m render3d.Mesh, f func(i0, i1, i2 int)) {
	n := len(m.Positions)
	if len(m.Indices) >= 3 {
		for t := 0; t+2 < len(m.Indices); t += 3 {
			i0, i1, i2 := int(m.Indices[t]), int(m.Indices[t+1]), int(m.Indices[t+2])
			if i0 < n && i1 < n && i2 < n {
				f(i0, i1, i2)
			}
		}
		return
	}
	for t := 0; t+2 < n; t += 3 {
		f(t, t+1, t+2)
	}
}
