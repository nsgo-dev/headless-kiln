package sceneuvpack

import (
	"cmp"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

const (
	// keptDensityGain is how much denser than the new packing a layout must be for PackUVCharts to keep it, more than the rounding of its UVs.
	keptDensityGain = 1.001
	// keptDensityOff is how far an island's texel density may be from the layout's, and keptAreaOff the share of the area that may be further off, as slivers are.
	keptDensityOff = 0.01
	keptAreaOff    = 0.001
	// keptMarginOff is how many texels rounding may take from a margin.
	keptMarginOff = 0.01
)

// uvLayout is the packing the UVs of a set of charts already are.
type uvLayout struct {
	// density is its texels per metre, 0 when the UVs are no packing that PackUVCharts could have made.
	density, coverage float64
	// uvs are those of each chart's vertices.
	uvs [][]math3d.Vec2
}

// layoutOf reads the packing charts have in the UV set opts packs: one texel density for every island, times its part's DensityScale, their bounding rectangles a margin apart and from the texture's border. The packer's search stops at the density where the islands first fail to fit, and they may fit again further up, so packing a layout again can end a few percent lower than it was; then PackUVCharts keeps it.
func layoutOf(meshes []*render3d.Mesh, charts []UvPackChart, opts UVPackOptions) uvLayout {
	if opts.TexelDensity > 0 || opts.Tile != 0 && opts.Tile != 1001 || slices.Contains(opts.pinned, true) {
		return uvLayout{}
	}
	size := float64(opts.Size)
	if opts.Size <= 0 {
		size = scenemesh.DefaultUVSize
	}
	margin := float64(max(opts.Margin, 0)) - keptMarginOff

	l := uvLayout{uvs: make([][]math3d.Vec2, len(charts))}
	type rect struct{ x0, y0, x1, y1 float64 }
	rects := make([]rect, len(charts))
	// wanted is a chart's metres per UV unit after its part's density scale, whose square times the UV area is the area to pack.
	wanted := make([]float64, len(charts))
	area := 0.0
	for ci := range charts {
		c := &charts[ci]
		r := rect{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
		l.uvs[ci] = make([]math3d.Vec2, len(c.Verts))
		for k, v := range c.Verts {
			m := meshes[c.partOf(k)]
			uv := m.UVs[v]
			if opts.Channel == 1 {
				uv = m.UV2s[v]
			}
			l.uvs[ci][k] = uv
			x, y := float64(uv.X)*size, float64(uv.Y)*size
			r = rect{min(r.x0, x), min(r.y0, y), max(r.x1, x), max(r.y1, y)}
		}
		if !(r.x0 >= margin && r.y0 >= margin && r.x1 <= size-margin && r.y1 <= size-margin) {
			return uvLayout{}
		}
		rects[ci] = r
		if !(c.scale > 0) {
			continue
		}
		wanted[ci] = c.scale
		if c.Part < len(opts.DensityScale) && opts.DensityScale[c.Part] > 0 {
			wanted[ci] *= opts.DensityScale[c.Part]
		}
		uvArea := c.Area / (c.scale * c.scale)
		l.coverage += uvArea
		area += uvArea * wanted[ci] * wanted[ci]
	}
	if !(area > 0) {
		return uvLayout{}
	}
	density := size * math.Sqrt(l.coverage/area)
	off := 0.0
	for ci, w := range wanted {
		if w > 0 && math.Abs(size/w-density) > keptDensityOff*density {
			off += charts[ci].Area / (charts[ci].scale * charts[ci].scale) * w * w
		}
	}
	if off > keptAreaOff*area {
		return uvLayout{}
	}
	slices.SortFunc(rects, func(a, b rect) int { return cmp.Compare(a.x0, b.x0) })
	for i, a := range rects {
		for _, b := range rects[i+1:] {
			if b.x0 >= a.x1+margin {
				break
			}
			if b.y0 < a.y1+margin && a.y0 < b.y1+margin {
				return uvLayout{}
			}
		}
	}
	l.density = density
	return l
}

// restore writes the layout back to UV set channel of meshes, and to their second set beside the first as packing does.
func (l *uvLayout) restore(meshes []*render3d.Mesh, charts []UvPackChart, channel int) {
	for ci := range charts {
		c := &charts[ci]
		for k, v := range c.Verts {
			m := meshes[c.partOf(k)]
			if channel == 1 {
				m.UV2s[v] = l.uvs[ci][k]
				continue
			}
			m.UVs[v] = l.uvs[ci][k]
			if len(m.UV2s) == len(m.UVs) {
				m.UV2s[v] = l.uvs[ci][k]
			}
		}
	}
}
