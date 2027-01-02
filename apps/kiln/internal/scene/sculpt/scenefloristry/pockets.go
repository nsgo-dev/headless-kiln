package scenefloristry

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// FillPockets is m, the surface of f, without the pockets that plates closed down to their body leave between the two and whatever stands beside them. They lie inside the solid, where nobody sees them, and would be told as stray pieces. A hollow that no plate encloses, such as the inside of a vessel, stays, and so does the surface of a sculpt without such plates.
func FillPockets(f *sceneclothedit2.SculptField, m render3d.Mesh) render3d.Mesh {
	if !slices.ContainsFunc(f.Prims, func(cp scenesculpt.CompiledPrim) bool { return cp.Skirted() }) {
		return m
	}
	islands := scenescatter.MeshLooseIslands(m)
	if len(islands) < 2 {
		return m
	}
	drop := make([]bool, len(m.Indices)/3)
	any := false
	for _, tris := range islands {
		// The surface of a pocket faces inwards, so its volume comes out negative.
		volume := 0.0
		for _, t := range tris {
			a, b, c := m.Positions[m.Indices[3*t]], m.Positions[m.Indices[3*t+1]], m.Positions[m.Indices[3*t+2]]
			o := m.Positions[m.Indices[3*tris[0]]]
			volume += float64(a.Sub(o).Dot(b.Sub(o).Cross(c.Sub(o))))
		}
		if volume < 0 && underPlates(f, m, tris) {
			any = true
			for _, t := range tris {
				drop[t] = true
			}
		}
	}
	if !any {
		return m
	}
	out, _, _, _ := scenemesh.KeepTriangles(m, nil, nil, drop)
	return out
}

// pocketSamples is how many places on a pocket say what encloses it, and pocketShare which part of them has to be the surface of a plate: a wall thin enough for a plate to come through here and there is no pocket.
const (
	pocketSamples = 64
	pocketShare   = .25
)

// underPlates reports whether plates closed down to their body make up the inward-facing piece tris of m, the surface of f.
func underPlates(f *sceneclothedit2.SculptField, m render3d.Mesh, tris []int) bool {
	n := min(len(tris), pocketSamples)
	plates := 0
	for k := range n {
		p := m.Positions[m.Indices[3*tris[k*len(tris)/n]]]
		best, skirted := math.Inf(1), false
		for i := range f.Prims {
			if f.Prims[i].Op == "paint" {
				continue
			}
			if d, _ := f.PrimDistance(i, float64(p.X), float64(p.Y), float64(p.Z)); math.Abs(d) < best {
				best, skirted = math.Abs(d), f.Prims[i].Skirted()
			}
		}
		if skirted {
			plates++
		}
	}
	return float64(plates) >= pocketShare*float64(n)
}
