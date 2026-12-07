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

// meshTriangle returns the vertex indices of triangle ti of m, indexed or not, and whether they are in range.
func meshTriangle(m render3d.Mesh, ti int) ([3]uint32, bool) {
	var tri [3]uint32
	if len(m.Indices) >= 3 {
		if ti*3+2 >= len(m.Indices) {
			return tri, false
		}
		tri = [3]uint32{m.Indices[ti*3], m.Indices[ti*3+1], m.Indices[ti*3+2]}
	} else {
		if ti*3+2 >= len(m.Positions) {
			return tri, false
		}
		tri = [3]uint32{uint32(ti * 3), uint32(ti*3 + 1), uint32(ti*3 + 2)}
	}
	n := uint32(len(m.Positions))
	return tri, tri[0] < n && tri[1] < n && tri[2] < n
}

// barycentric returns the barycentric weights of p projected onto the plane of triangle (a, b, c), clamped into the triangle and renormalised; a degenerate triangle gives equal weights.
func barycentric(p, a, b, c math3d.Vec3) [3]float64 {
	v0 := [3]float64{float64(b.X - a.X), float64(b.Y - a.Y), float64(b.Z - a.Z)}
	v1 := [3]float64{float64(c.X - a.X), float64(c.Y - a.Y), float64(c.Z - a.Z)}
	v2 := [3]float64{float64(p.X - a.X), float64(p.Y - a.Y), float64(p.Z - a.Z)}
	dot := func(x, y [3]float64) float64 { return x[0]*y[0] + x[1]*y[1] + x[2]*y[2] }
	d00, d01, d11 := dot(v0, v0), dot(v0, v1), dot(v1, v1)
	d20, d21 := dot(v2, v0), dot(v2, v1)
	den := d00*d11 - d01*d01
	if math.Abs(den) <= 1e-18*max(d00*d11, 1e-30) {
		return [3]float64{1.0 / 3, 1.0 / 3, 1.0 / 3}
	}
	v := (d11*d20 - d01*d21) / den
	w := (d00*d21 - d01*d20) / den
	ws := [3]float64{max(1-v-w, 0), max(v, 0), max(w, 0)}
	sum := ws[0] + ws[1] + ws[2]
	if sum <= 0 {
		return [3]float64{1.0 / 3, 1.0 / 3, 1.0 / 3}
	}
	return [3]float64{ws[0] / sum, ws[1] / sum, ws[2] / sum}
}

// blendSubdivided maps every vertex of out, the result of in.Subdivide(levels), back onto in: it takes the lowest-index output triangle using the vertex, whose parent is input triangle i/4^levels (upstream render3d documents that order), and calls blend with the output vertex, the parent's three input vertex indices and the barycentric weights of the vertex within the parent. A vertex used by no triangle is not visited.
func blendSubdivided(in, out render3d.Mesh, levels int, blend func(dst int, src [3]uint32, w [3]float64)) {
	per := 1
	for range levels {
		per *= 4
	}
	visited := make([]bool, len(out.Positions))
	outTris := len(out.Indices) / 3
	if len(out.Indices) < 3 {
		outTris = len(out.Positions) / 3
	}
	for ti := range outTris {
		otri, ok := meshTriangle(out, ti)
		if !ok {
			continue
		}
		ptri, ok := meshTriangle(in, ti/per)
		if !ok {
			continue
		}
		a, b, c := in.Positions[ptri[0]], in.Positions[ptri[1]], in.Positions[ptri[2]]
		for _, v := range otri {
			if visited[v] {
				continue
			}
			visited[v] = true
			blend(int(v), ptri, barycentric(out.Positions[v], a, b, c))
		}
	}
}

// subdivideExtras carries ex from in onto out, the result of in.Subdivide(levels), by blending each output vertex's parent triangle corners.
func subdivideExtras(in, out render3d.Mesh, levels int, ex vertexExtras) vertexExtras {
	var res vertexExtras
	if len(ex.Colors) == len(in.Positions) && len(ex.Colors) > 0 {
		res.Colors = make([]math3d.Vec4, len(out.Positions))
		blendSubdivided(in, out, levels, func(dst int, src [3]uint32, w [3]float64) {
			var acc [4]float64
			for k, s := range src {
				c := ex.Colors[s]
				acc[0] += w[k] * float64(c.X)
				acc[1] += w[k] * float64(c.Y)
				acc[2] += w[k] * float64(c.Z)
				acc[3] += w[k] * float64(c.W)
			}
			res.Colors[dst] = math3d.Vec4{X: float32(acc[0]), Y: float32(acc[1]), Z: float32(acc[2]), W: float32(acc[3])}
		})
	}
	return res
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
	extent := float64(max(hi.X-lo.X, hi.Y-lo.Y, hi.Z-lo.Z))
	// About one source vertex per cell along each axis of a cube holding them all.
	cell := extent / math.Max(1, math.Ceil(math.Cbrt(float64(len(src)))))
	if !(cell > 1e-9) {
		cell = 1
	}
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
		for r := int64(0); r <= maxR; r++ {
			for dx := -r; dx <= r; dx++ {
				for dy := -r; dy <= r; dy++ {
					// Off the shell's X and Y faces only its two Z faces belong to shell r.
					step := int64(1)
					if abs64(dx) != r && abs64(dy) != r {
						step = max(2*r, 1)
					}
					for dz := -r; dz <= r; dz += step {
						for _, si := range grid[[3]int64{qc[0] + dx, qc[1] + dy, qc[2] + dz}] {
							if d := distSq(q, src[si]); d < bestD || (d == bestD && si < best) {
								best, bestD = si, d
							}
						}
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

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// transferExtrasNearest carries ex from the vertices at src onto the vertices at dst by copying each from the nearest source vertex, exact for vertices a simplifier kept in place.
func transferExtrasNearest(src, dst []math3d.Vec3, ex vertexExtras) vertexExtras {
	var res vertexExtras
	if len(ex.Colors) == len(src) && len(ex.Colors) > 0 {
		near := nearestSourceVertices(src, dst)
		res.Colors = make([]math3d.Vec4, len(dst))
		for i, s := range near {
			res.Colors[i] = ex.Colors[s]
		}
	}
	return res
}
