package spritephysics

import (
	"github.com/nsgo-dev/nsgo-game/pkg/pathfind/navbake"
	"github.com/nsgo-dev/nsgo/core"
)

// NavSource is frame f as the source of a navigation mesh, as a top-down level drawn in one image is: the untrimmed frame's rectangle as the outline and every convex piece of its opaque islands as an obstacle, in pixels of the frame from its top left, y down, so the transparent pixels, holes inside islands included, are the walkable area.
func NavSource(f FrameShapes) navbake.Source {
	w, h := core.Points(f.SourceW), core.Points(f.SourceH)
	src := navbake.Source{Outlines: [][]core.Point{{{X: 0, Y: 0}, {X: w, Y: 0}, {X: w, Y: h}, {X: 0, Y: h}}}}
	for _, p := range f.Polygons {
		for _, piece := range p.Pieces {
			pts := make([]core.Point, len(piece))
			for i, v := range piece {
				pts[i] = core.Point{X: core.Points(v[0]), Y: core.Points(v[1])}
			}
			src.Obstacles = append(src.Obstacles, pts)
		}
	}
	return src
}
