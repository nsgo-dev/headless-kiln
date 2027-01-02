package scenemesh

import (
	"errors"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
)

const (
	// fineAtlasScale is the most texels along a side the fine triangles of an atlas take for each one the others take, and fineAtlasShare the most surface they may count as next to the others'.
	fineAtlasScale = 6
	fineAtlasShare = 0.5
	// fineAtlasTrade is how much of that scale goes into a smaller texture before the rest goes into sharper fine triangles.
	fineAtlasTrade = 3
)

// UnwrapForAtlasFine is UnwrapForAtlas giving the triangles fine marks more texels than the others: up to fineAtlasScale times as many along a side, less where they cover much of the surface. fineDensity is the least texels per unit of world length they get while the texture can grow, minDensity what every triangle gets. The two kinds never share a chart. A fineDensity of 0 leaves the texture at the size the triangles need without marks. An atlas too small for the charts the marks add is unwrapped as if there were none.
func UnwrapForAtlasFine(m render3d.Mesh, world math3d.Mat4, size, maxSize, gap int, minDensity, fineDensity float64, unfold bool, fine []bool) (lightbake.UnwrapResult, int, error) {
	scale := 1.0
	if len(fine) > 0 && len(fine) == len(m.Indices)/3 {
		var marked render3d.Mesh
		marked.Positions = m.Positions
		for t, f := range fine {
			if f {
				marked.Indices = append(marked.Indices, m.Indices[3*t:3*t+3]...)
			}
		}
		if len(marked.Indices) > 0 {
			part := meshSurfaceArea(marked, world)
			if rest := meshSurfaceArea(m, world) - part; part > 0 && rest > 0 {
				scale = min(max(math.Sqrt(fineAtlasShare*rest/part), 1), fineAtlasScale)
			}
		}
	}
	least := max(minDensity, fineDensity/min(scale, fineAtlasTrade))
	if scale < 1.25 {
		return UnwrapForAtlas(m, world, size, maxSize, gap, least, unfold)
	}
	if fineDensity <= 0 {
		plain, got, err := UnwrapForAtlas(m, world, size, maxSize, gap, minDensity, unfold)
		if err != nil {
			return plain, got, err
		}
		size, maxSize, least = got, got, 0
	}
	spread := spreadFine(m, fine, float32(scale))
	res, got, err := UnwrapForAtlas(spread, world, size, maxSize, gap, least, unfold)
	if _, small := errors.AsType[*AtlasTooSmallError](err); small {
		return UnwrapForAtlas(m, world, size, maxSize, gap, max(minDensity, fineDensity), unfold)
	}
	if err != nil || res.PerCorner {
		return res, got, err
	}
	corners := make([]math3d.Vec2, len(spread.Indices))
	for c, v := range spread.Indices {
		corners[c] = res.UV2[v]
	}
	res.UV2, res.PerCorner = corners, true
	return res, got, nil
}

// spreadFine is m with the triangles fine marks scaled up by scale and moved clear of the others, on vertices of their own, for an unwrapper that gives every triangle texels by its size. Its triangles stay in m's order.
func spreadFine(m render3d.Mesh, fine []bool, scale float32) render3d.Mesh {
	lo, hi := m.Positions[0], m.Positions[0]
	for _, p := range m.Positions {
		lo = math3d.Vec3{X: min(lo.X, p.X), Y: min(lo.Y, p.Y), Z: min(lo.Z, p.Z)}
		hi = math3d.Vec3{X: max(hi.X, p.X), Y: max(hi.Y, p.Y), Z: max(hi.Z, p.Z)}
	}
	normals := len(m.Normals) == len(m.Positions)
	out := render3d.Mesh{Positions: append([]math3d.Vec3(nil), m.Positions...), Indices: append([]uint32(nil), m.Indices...)}
	if normals {
		out.Normals = append([]math3d.Vec3(nil), m.Normals...)
	}
	up := 2 * (hi.Y - lo.Y)
	moved := make(map[uint32]uint32)
	for t, f := range fine {
		if !f {
			continue
		}
		for k := 3 * t; k < 3*t+3; k++ {
			v := m.Indices[k]
			nv, ok := moved[v]
			if !ok {
				nv = uint32(len(out.Positions))
				moved[v] = nv
				p := m.Positions[v]
				out.Positions = append(out.Positions, math3d.Vec3{X: (p.X - lo.X) * scale, Y: (p.Y-lo.Y)*scale + hi.Y + up, Z: (p.Z - lo.Z) * scale})
				if normals {
					out.Normals = append(out.Normals, m.Normals[v])
				}
			}
			out.Indices[k] = nv
		}
	}
	return out
}
