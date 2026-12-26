package scenemesh

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// Decimation walks a mesh's UV seams on both sides at once and gives up the corners where they meet only once nothing cheaper is left (render3d.SimplifyMesh), but it cannot close a seam that ends inside a chart, so a mesh with many such cuts stops above a small budget. Free-seam decimation decimates the geometry without its UVs and maps each new triangle back into the texture the source drew it with: it finds the source chart under the triangle's centre and gives each corner the UV of the closest point of that chart, so every triangle samples one chart and the texture needs no rebake. The chart must face the same way as the triangle: decimation moves the surface by millimetres, as far as the layers of a skirt ruffle, a cuff over an arm or a strand of hair lie apart, and the closest surface regardless of facing is often the far side of the layer or the body under the clothes. Near a seam a corner whose closest point lies across it takes the chart's border instead, which stretches the texture along the seam by up to the distance the decimation moved the surface there.

// uvCharts returns the chart of each triangle of m: triangles sharing an edge whose two corners have the same UVs on both sides belong to one chart, whether or not the corners share vertices.
func uvCharts(m render3d.Mesh) []int32 {
	n := scenecore2.TriangleCount(m)
	parent := make([]int32, n)
	for i := range parent {
		parent[i] = int32(i)
	}
	var find func(int32) int32
	find = func(x int32) int32 {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	type corner struct {
		p  math3d.Vec3
		uv math3d.Vec2
	}
	type edgeKey struct{ a, b corner }
	less := func(a, b corner) bool {
		if a.p != b.p {
			if a.p.X != b.p.X {
				return a.p.X < b.p.X
			}
			if a.p.Y != b.p.Y {
				return a.p.Y < b.p.Y
			}
			return a.p.Z < b.p.Z
		}
		if a.uv.X != b.uv.X {
			return a.uv.X < b.uv.X
		}
		return a.uv.Y < b.uv.Y
	}
	first := map[edgeKey]int32{}
	t := int32(0)
	scenecore2.ForEachTriangle(m, func(i0, i1, i2 int) {
		idx := [3]int{i0, i1, i2}
		for k := range 3 {
			a := corner{m.Positions[idx[k]], m.UVs[idx[k]]}
			b := corner{m.Positions[idx[(k+1)%3]], m.UVs[idx[(k+1)%3]]}
			if less(b, a) {
				a, b = b, a
			}
			key := edgeKey{a, b}
			if o, ok := first[key]; ok {
				ra, rb := find(o), find(t)
				if ra != rb {
					parent[max(ra, rb)] = min(ra, rb)
				}
			} else {
				first[key] = t
			}
		}
		t++
	})
	out := make([]int32, n)
	for i := range out {
		out[i] = find(int32(i))
	}
	return out
}

// reprojectUVs gives dec, a decimation of src without its UVs in the same space, UVs from src's charts: each triangle takes the chart of the source surface closest to its centre among the source triangles facing its way, or of any closest one when none does, and each of its corners the UV of the closest point of that chart. Corners of one vertex that land in different charts become separate vertices; srcIdx gives, for each vertex of the result, the vertex of dec it copies, so per-vertex data such as joint influences and colours can follow.
func ReprojectUVs(src, dec render3d.Mesh) (render3d.Mesh, []int) {
	charts := uvCharts(src)
	var tris [][3][3]float64
	var normals [][3]float64
	var uvs [][3]math3d.Vec2
	scenecore2.ForEachTriangle(src, func(i0, i1, i2 int) {
		var t [3][3]float64
		for k, i := range [3]int{i0, i1, i2} {
			p := src.Positions[i]
			t[k] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
		}
		tris = append(tris, t)
		normals = append(normals, scenecore3.Cross3(scenecore3.Sub3(t[1], t[0]), scenecore3.Sub3(t[2], t[0])))
		uvs = append(uvs, [3]math3d.Vec2{src.UVs[i0], src.UVs[i1], src.UVs[i2]})
	})
	bvh := scenecore8.NewSurfaceBVH(tris)
	vec := func(p math3d.Vec3) [3]float64 { return [3]float64{float64(p.X), float64(p.Y), float64(p.Z)} }
	uvAt := func(ti int32, p [3]float64) math3d.Vec2 {
		t := &tris[ti]
		_, u, v := scenecore4.ClosestPointOnTri(p, t[0], t[1], t[2])
		w := uvs[ti]
		return math3d.Vec2{
			X: float32((1-u-v)*float64(w[0].X) + u*float64(w[1].X) + v*float64(w[2].X)),
			Y: float32((1-u-v)*float64(w[0].Y) + u*float64(w[1].Y) + v*float64(w[2].Y)),
		}
	}
	type wedge struct {
		v     int
		chart int32
	}
	ids := map[wedge]uint32{}
	var srcIdx []int
	var cornerUV []math3d.Vec2
	var idx []uint32
	scenecore2.ForEachTriangle(dec, func(i0, i1, i2 int) {
		corners := [3]int{i0, i1, i2}
		var c [3]float64
		var p [3][3]float64
		for k, i := range corners {
			p[k] = vec(dec.Positions[i])
			for a := range 3 {
				c[a] += p[k][a] / 3
			}
		}
		n := scenecore3.Cross3(scenecore3.Sub3(p[1], p[0]), scenecore3.Sub3(p[2], p[0]))
		home, _ := bvh.Closest(c, func(ti int32) bool { return scenecore3.Dot3(normals[ti], n) > 0 })
		if home < 0 {
			home, _ = bvh.Closest(c, nil)
		}
		chart := charts[home]
		inChart := func(ti int32) bool { return charts[ti] == chart }
		for _, i := range corners {
			k := wedge{i, chart}
			id, ok := ids[k]
			if !ok {
				p := vec(dec.Positions[i])
				ti, _ := bvh.Closest(p, inChart)
				id = uint32(len(srcIdx))
				ids[k] = id
				srcIdx = append(srcIdx, i)
				cornerUV = append(cornerUV, uvAt(ti, p))
			}
			idx = append(idx, id)
		}
	})
	out := render3d.Mesh{Indices: idx, UVs: cornerUV}
	n := len(dec.Positions)
	out.Positions = Pick(dec.Positions, srcIdx, n)
	out.Normals = Pick(dec.Normals, srcIdx, n)
	out.Colors = Pick(dec.Colors, srcIdx, n)
	out.LinearColors = Pick(dec.LinearColors, srcIdx, n)
	return out, srcIdx
}
