package scene

import (
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/nsgo/core"
)

// vertexExtras carries per-vertex attributes that live on scenemodel.Part rather than on render3d.Mesh, so a modifier that rebuilds vertices keeps them aligned with the positions. A slice whose length differs from the position count is treated as absent.
type vertexExtras struct {
	Colors []math3d.Vec4 // Part.VertexColors: linear RGBA, as loaded from glTF COLOR_0
}

// lerpColor interpolates each 8-bit channel of the packed 0xRRGGBBAA colours a and b by f, rounding to nearest, the byte-space convention upstream render3d uses when it interpolates Mesh.Colors.
func lerpColor(a, b core.Color, f float32) core.Color {
	var out core.Color
	for shift := 0; shift < 32; shift += 8 {
		ca, cb := float64((a>>shift)&0xFF), float64((b>>shift)&0xFF)
		v := math.Round(ca + (cb-ca)*float64(f))
		v = min(max(v, 0), 255)
		out |= core.Color(v) << shift
	}
	return out
}

// lerpVec4 interpolates a and b component-wise by f.
func lerpVec4(a, b math3d.Vec4, f float32) math3d.Vec4 {
	return math3d.Vec4{X: a.X + (b.X-a.X)*f, Y: a.Y + (b.Y-a.Y)*f, Z: a.Z + (b.Z-a.Z)*f, W: a.W + (b.W-a.W)*f}
}

// subdivideWithExtras returns m.Subdivide(levels) and ex carried onto it through Mesh.LinearColors, which upstream interpolates linearly within each input triangle in floating point and keeps apart at colour seams like any other attribute. The result's LinearColors are kept only when m had its own.
func subdivideWithExtras(m render3d.Mesh, levels int, ex vertexExtras) (render3d.Mesh, vertexExtras, error) {
	in, carry := withLinearColors(m, ex)
	sm, err := in.Subdivide(levels)
	if err != nil {
		return render3d.Mesh{}, vertexExtras{}, err
	}
	return takeLinearColors(m, sm, carry)
}

// withLinearColors returns m with ex's colours as its Mesh.LinearColors, so an upstream mesh operation carries them, and whether it set them.
func withLinearColors(m render3d.Mesh, ex vertexExtras) (render3d.Mesh, bool) {
	if n := len(m.Positions); n == 0 || len(ex.Colors) != n {
		return m, false
	}
	m.LinearColors = ex.Colors
	return m, true
}

// takeLinearColors returns res, the result of an upstream operation on src, with the colours withLinearColors carried through it moved back out into vertexExtras; res keeps its LinearColors only when src had its own.
func takeLinearColors(src, res render3d.Mesh, carried bool) (render3d.Mesh, vertexExtras, error) {
	if !carried {
		return res, vertexExtras{}, nil
	}
	ex := vertexExtras{Colors: res.LinearColors}
	if len(src.LinearColors) == 0 {
		res.LinearColors = nil
	}
	return res, ex, nil
}

// nearestSourceVertices returns, for every position in dst, the index of the nearest position in src (ties go to the lowest index), found through a uniform grid over src so the search stays near linear; it returns nil when src is empty.
func nearestSourceVertices(src, dst []math3d.Vec3) []int {
	if len(src) == 0 {
		return nil
	}
	lo, hi := src[0], src[0]
	for _, p := range src[1:] {
		lo = math3d.Vec3{X: min(lo.X, p.X), Y: min(lo.Y, p.Y), Z: min(lo.Z, p.Z)}
		hi = math3d.Vec3{X: max(hi.X, p.X), Y: max(hi.Y, p.Y), Z: max(hi.Z, p.Z)}
	}
	cell := gridCellSize([3]float64{float64(hi.X - lo.X), float64(hi.Y - lo.Y), float64(hi.Z - lo.Z)}, len(src))
	cellOf := func(p math3d.Vec3) [3]int64 {
		return [3]int64{
			int64(math.Floor(float64(p.X-lo.X) / cell)),
			int64(math.Floor(float64(p.Y-lo.Y) / cell)),
			int64(math.Floor(float64(p.Z-lo.Z) / cell)),
		}
	}
	grid := make(map[[3]int64][]int, len(src))
	var maxCell [3]int64
	for i, p := range src {
		c := cellOf(p)
		grid[c] = append(grid[c], i)
		maxCell = [3]int64{max(maxCell[0], c[0]), max(maxCell[1], c[1]), max(maxCell[2], c[2])}
	}
	distSq := func(a, b math3d.Vec3) float64 {
		dx, dy, dz := float64(a.X-b.X), float64(a.Y-b.Y), float64(a.Z-b.Z)
		return dx*dx + dy*dy + dz*dz
	}
	out := make([]int, len(dst))
	for di, q := range dst {
		qc := cellOf(q)
		// The farthest shell that can still hold a source cell.
		var maxR int64
		for k := range 3 {
			maxR = max(maxR, abs64(qc[k]), abs64(qc[k]-maxCell[k]))
		}
		best, bestD := -1, math.Inf(1)
		visit := func(c [3]int64) {
			for _, si := range grid[c] {
				if d := distSq(q, src[si]); d < bestD || (d == bestD && si < best) {
					best, bestD = si, d
				}
			}
		}
		for r := int64(0); r <= maxR; r++ {
			// Only cells inside the grid's bounds can hold source vertices, which keeps thin axes cheap.
			x0, x1 := max(qc[0]-r, 0), min(qc[0]+r, maxCell[0])
			y0, y1 := max(qc[1]-r, 0), min(qc[1]+r, maxCell[1])
			z0, z1 := max(qc[2]-r, 0), min(qc[2]+r, maxCell[2])
			for x := x0; x <= x1; x++ {
				for y := y0; y <= y1; y++ {
					if abs64(x-qc[0]) == r || abs64(y-qc[1]) == r {
						for z := z0; z <= z1; z++ {
							visit([3]int64{x, y, z})
						}
						continue
					}
					// Off the shell's X and Y faces only its two Z faces belong to shell r.
					if z := qc[2] - r; z >= 0 && z <= maxCell[2] {
						visit([3]int64{x, y, z})
					}
					if z := qc[2] + r; r > 0 && z >= 0 && z <= maxCell[2] {
						visit([3]int64{x, y, z})
					}
				}
			}
			// Every cell in shell r+1 or beyond is at least r cells away from q.
			if bound := float64(r) * cell; best >= 0 && bestD < bound*bound {
				break
			}
		}
		out[di] = best
	}
	return out
}

// gridCellSize returns the edge of the cubic cells nearestSourceVertices bins n points spanning ext into: about n cells over the box, counting only the axes at least one cell long, so a long thin part (a rope or a tail) gets as many cells as a compact one instead of about cbrt(n).
func gridCellSize(ext [3]float64, n int) float64 {
	used := [3]bool{ext[0] > 0, ext[1] > 0, ext[2] > 0}
	for {
		vol, dims := 1.0, 0
		for k := range 3 {
			if used[k] {
				vol *= ext[k]
				dims++
			}
		}
		if dims == 0 {
			return 1
		}
		cell := math.Pow(vol/float64(max(n, 1)), 1/float64(dims))
		if !(cell > 0) || math.IsInf(cell, 0) {
			return 1
		}
		// Dropping an axis shorter than a cell makes the cell larger, so the loop ends within three rounds.
		drop := -1
		for k := range 3 {
			if used[k] && ext[k] < cell && (drop < 0 || ext[k] < ext[drop]) {
				drop = k
			}
		}
		if drop < 0 {
			return cell
		}
		used[drop] = false
	}
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// simplifyWithExtras returns render3d.SimplifyMesh(m, opts) and ex carried onto it through Mesh.LinearColors, which upstream interpolates along each collapsed edge and keeps apart at colour seams.
func simplifyWithExtras(m render3d.Mesh, opts render3d.SimplifyOptions, ex vertexExtras) (render3d.Mesh, vertexExtras, error) {
	in, carry := withLinearColors(m, ex)
	sm, err := render3d.SimplifyMesh(in, opts)
	if err != nil {
		return render3d.Mesh{}, vertexExtras{}, err
	}
	return takeLinearColors(m, sm, carry)
}

// nearestWedges returns, for every vertex of dst, the source vertex of src to copy per-vertex data from: the nearest one by position and, where several source vertices share that position (the wedges of a hard edge, UV seam or colour seam), the one whose normal, UVs, UV2s and Mesh.Colors are closest to the destination vertex's, then the lowest index, so a vertex a simplifier kept in place gets back exactly its own values. It returns nil when src has no vertices.
func nearestWedges(src, dst render3d.Mesh) []int {
	near := nearestSourceVertices(src.Positions, dst.Positions)
	if near == nil {
		return nil
	}
	type posKey [3]uint32
	keyOf := func(p math3d.Vec3) posKey {
		// Adding 0 turns -0 into +0, so both zeros share a key.
		return posKey{math.Float32bits(p.X + 0), math.Float32bits(p.Y + 0), math.Float32bits(p.Z + 0)}
	}
	wedges := make(map[posKey][]int, len(src.Positions))
	for i, p := range src.Positions {
		k := keyOf(p)
		wedges[k] = append(wedges[k], i)
	}
	out := make([]int, len(near))
	for di, s := range near {
		best := s
		if group := wedges[keyOf(src.Positions[s])]; len(group) > 1 {
			bestD := math.Inf(1)
			for _, si := range group {
				if d := wedgeDistance(src, si, dst, di); d < bestD {
					best, bestD = si, d
				}
			}
		}
		out[di] = best
	}
	return out
}

// wedgeDistance sums the squared differences between vertex i of a and vertex j of b over the attributes both meshes carry: normals, UVs, UV2s and Mesh.Colors (each channel scaled to [0, 1]).
func wedgeDistance(a render3d.Mesh, i int, b render3d.Mesh, j int) float64 {
	has := func(n, m int) bool { return n > 0 && n == len(a.Positions) && m == len(b.Positions) }
	sq := func(x, y float32) float64 { d := float64(x) - float64(y); return d * d }
	var d float64
	if has(len(a.Normals), len(b.Normals)) {
		p, q := a.Normals[i], b.Normals[j]
		d += sq(p.X, q.X) + sq(p.Y, q.Y) + sq(p.Z, q.Z)
	}
	if has(len(a.UVs), len(b.UVs)) {
		p, q := a.UVs[i], b.UVs[j]
		d += sq(p.X, q.X) + sq(p.Y, q.Y)
	}
	if has(len(a.UV2s), len(b.UV2s)) {
		p, q := a.UV2s[i], b.UV2s[j]
		d += sq(p.X, q.X) + sq(p.Y, q.Y)
	}
	if has(len(a.Colors), len(b.Colors)) {
		p, q := a.Colors[i], b.Colors[j]
		for shift := 0; shift < 32; shift += 8 {
			d += sq(float32((p>>shift)&0xFF)/255, float32((q>>shift)&0xFF)/255)
		}
	}
	return d
}
