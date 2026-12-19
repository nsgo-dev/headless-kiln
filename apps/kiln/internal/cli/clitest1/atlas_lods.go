package clitest1

import (
	"image"
	"image/color"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// atlasLODGrid is a cols x rows grid of quads over [0, 1]^2 on the z = 0 plane, with UVs running 0..repeat along X.
func AtlasLODGrid(cols, rows int, repeat float32) render3d.Mesh {
	var m render3d.Mesh
	for r := 0; r <= rows; r++ {
		for c := 0; c <= cols; c++ {
			x, y := float32(c)/float32(cols), float32(r)/float32(rows)
			m.Positions = append(m.Positions, math3d.Vec3{X: x, Y: y})
			m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
			m.UVs = append(m.UVs, math3d.Vec2{X: repeat * x, Y: 1 - y})
		}
	}
	for r := range rows {
		for c := range cols {
			i := uint32(r*(cols+1) + c)
			j := i + uint32(cols+1)
			m.Indices = append(m.Indices, i, i+1, j+1, i, j+1, j)
		}
	}
	return m
}

// texelAt returns the texel of img that m samples at point (x, y) of its z = 0 plane, or false when m does not cover it.
func TexelAt(m render3d.Mesh, img image.Image, x, y float64) (color.NRGBA, bool) {
	tri := func(t int) [3]uint32 { return [3]uint32{m.Indices[t], m.Indices[t+1], m.Indices[t+2]} }
	for t := 0; t+2 < len(m.Indices); t += 3 {
		vs := tri(t)
		var px, py [3]float64
		for k, vi := range vs {
			px[k], py[k] = float64(m.Positions[vi].X), float64(m.Positions[vi].Y)
		}
		den := (py[1]-py[2])*(px[0]-px[2]) + (px[2]-px[1])*(py[0]-py[2])
		if den == 0 {
			continue
		}
		l0 := ((py[1]-py[2])*(x-px[2]) + (px[2]-px[1])*(y-py[2])) / den
		l1 := ((py[2]-py[0])*(x-px[2]) + (px[0]-px[2])*(y-py[2])) / den
		l2 := 1 - l0 - l1
		if l0 < -1e-9 || l1 < -1e-9 || l2 < -1e-9 {
			continue
		}
		u := l0*float64(m.UVs[vs[0]].X) + l1*float64(m.UVs[vs[1]].X) + l2*float64(m.UVs[vs[2]].X)
		v := l0*float64(m.UVs[vs[0]].Y) + l1*float64(m.UVs[vs[1]].Y) + l2*float64(m.UVs[vs[2]].Y)
		bd := img.Bounds()
		ix := bd.Min.X + min(max(int(u*float64(bd.Dx())), 0), bd.Dx()-1)
		iy := bd.Min.Y + min(max(int(v*float64(bd.Dy())), 0), bd.Dy()-1)
		return color.NRGBAModel.Convert(img.At(ix, iy)).(color.NRGBA), true
	}
	return color.NRGBA{}, false
}
