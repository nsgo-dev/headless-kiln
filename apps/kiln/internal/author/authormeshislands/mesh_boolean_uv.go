package authormeshislands

import (
	"cmp"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// chartUVEps is how far a triangle's UVs may lie from another's mapping carried on to it for both to count as one mapping; the boolean's result takes UVs this close for one.
const chartUVEps = 1e-4

// uvChart is a flat piece of an input's texture mapping: the UVs at the corners of a triangle, which carry on across its plane.
type uvChart struct {
	p  [3]cadcore.Vec3
	uv [3]math3d.Vec2
}

// at returns the UV of p, a point in the chart's plane, inside or outside its triangle.
func (c *uvChart) at(p cadcore.Vec3) math3d.Vec2 {
	e1, e2, d := c.p[1].Sub(c.p[0]), c.p[2].Sub(c.p[0]), p.Sub(c.p[0])
	d11, d12, d22 := e1.Dot(e1), e1.Dot(e2), e2.Dot(e2)
	d1, d2 := d.Dot(e1), d.Dot(e2)
	den := d11*d22 - d12*d12
	v := (d22*d1 - d12*d2) / den
	w := (d11*d2 - d12*d1) / den
	u := 1 - v - w
	return math3d.Vec2{
		X: float32(u*float64(c.uv[0].X) + v*float64(c.uv[1].X) + w*float64(c.uv[2].X)),
		Y: float32(u*float64(c.uv[0].Y) + v*float64(c.uv[1].Y) + w*float64(c.uv[2].Y)),
	}
}

// uvCharts sorts the triangles that have UVs into charts, each grown from its largest triangle over the neighbours in the same plane that carry its mapping on, and returns the charts and each triangle's, numbered from 1, or 0 for a triangle without UVs or area. The boolean carries the number to every piece it cuts from a triangle and joins pieces of one chart only, so a face of the result is textured by one chart throughout.
func uvCharts(verts [][3]float64, tris [][3]int32, uvs [][3]math3d.Vec2, hasUV []bool, diag float64) (charts []uvChart, of []int) {
	vec := func(i int32) cadcore.Vec3 { return cadcore.Vec3{X: verts[i][0], Y: verts[i][1], Z: verts[i][2]} }
	of = make([]int, len(tris))
	if !slices.Contains(hasUV, true) {
		return nil, of
	}
	normals := make([]cadcore.Vec3, len(tris))
	areas := make([]float64, len(tris))
	var order []int
	place := make(map[[3]float64]int32, len(verts))
	at := make([]int32, len(verts))
	for i, v := range verts {
		w, ok := place[v]
		if !ok {
			w = int32(i)
			place[v] = w
		}
		at[i] = w
	}
	edge := func(a, b int32) [2]int32 {
		a, b = at[a], at[b]
		return [2]int32{min(a, b), max(a, b)}
	}
	beside := map[[2]int32][]int{}
	for i, t := range tris {
		n := vec(t[1]).Sub(vec(t[0])).Cross(vec(t[2]).Sub(vec(t[0])))
		areas[i] = n.Len()
		if !hasUV[i] || areas[i] <= 1e-12*diag*diag {
			continue
		}
		normals[i] = n.Scale(1 / areas[i])
		order = append(order, i)
		for k := range 3 {
			e := edge(t[k], t[(k+1)%3])
			beside[e] = append(beside[e], i)
		}
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(areas[b], areas[a]) })
	for _, seed := range order {
		if of[seed] != 0 {
			continue
		}
		t := tris[seed]
		c := uvChart{p: [3]cadcore.Vec3{vec(t[0]), vec(t[1]), vec(t[2])}, uv: uvs[seed]}
		charts = append(charts, c)
		of[seed] = len(charts)
		carriesOn := func(i int) bool {
			if normals[i].Dot(normals[seed]) < 0.999 {
				return false
			}
			for k, v := range tris[i] {
				p := vec(v)
				if math.Abs(p.Sub(c.p[0]).Dot(normals[seed])) > 2e-6*diag {
					return false
				}
				uv := c.at(p)
				if math.Abs(float64(uv.X-uvs[i][k].X)) > chartUVEps || math.Abs(float64(uv.Y-uvs[i][k].Y)) > chartUVEps {
					return false
				}
			}
			return true
		}
		for queue := []int{seed}; len(queue) > 0; queue = queue[1:] {
			q := tris[queue[0]]
			for k := range 3 {
				for _, i := range beside[edge(q[k], q[(k+1)%3])] {
					if of[i] == 0 && carriesOn(i) {
						of[i] = len(charts)
						queue = append(queue, i)
					}
				}
			}
		}
	}
	return charts, of
}
