package blendfunc

import "testing"

func TestRadialTilingMatchesBlender(t *testing.T) {
	g := loadGolden(t, "radialtiling")
	pos := g.in("position")
	for _, tc := range g.Cases {
		p := tc.Params
		c := newChecker(t, tc.Name)
		coords := tc.Out["coords"]
		for i := 0; i < g.N; i++ {
			r := RadialTiling(pos.vec3(i), p.f("sides"), p.f("roundness"), p.b("normalize"))
			c.near("coords.x", i, r.SegmentCoordinates.X, coords[2*i])
			c.near("coords.y", i, r.SegmentCoordinates.Y, coords[2*i+1])
			c.near("id", i, r.SegmentID, tc.Out["id"][i])
			c.near("width", i, r.SegmentWidth, tc.Out["width"][i])
			c.near("rotation", i, r.SegmentRotation, tc.Out["rotation"][i])
		}
		c.done()
	}
}
