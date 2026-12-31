package landscape

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// masonryTile is how many metres one repeat of the image of old stone covers.
const masonryTile = 1.8

// Masonry gives the parts of a prop that neither glow nor are metal old stone in their own colour: weathered, pitted and stained by lichen. The image lies on each face from the side it looks to most.
func Masonry(b *scenemodel.Built, seed int64) error {
	for _, d := range b.Drawables {
		for i := range d.Parts {
			p := &d.Parts[i]
			if p.Material.Emissive != (math3d.Vec3{}) || p.Material.Metallic > 0.3 {
				continue
			}
			c := p.Material.BaseColor
			color, bumps, err := oldStone(Vec{float64(c.X), float64(c.Y), float64(c.Z)}, seed)
			if err != nil {
				return err
			}
			p.Mesh = boxed(p.Mesh, masonryTile)
			p.VertexColors = p.Mesh.LinearColors
			if err := tangents(&p.Mesh); err != nil {
				return err
			}
			m := &p.Material
			m.BaseColor, m.BaseColorTexture = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, color
			m.NormalTexture, m.NormalScale, m.Roughness = bumps, 1, 0.93
		}
	}
	return nil
}

func oldStone(stone Vec, seed int64) (color, bumps *scenemodel.Texture, err error) {
	const n = 512
	s := uint64(seed) + 40
	c := NewCanvas(n, n, stone, 1)
	rows(n, func(y int) {
		for x := range n {
			u, v := (float64(x)+0.5)/n, (float64(y)+0.5)/n
			f := func(k, oct int, salt uint64) float64 {
				return Fractal(u*float64(k), v*float64(k), k, k, oct, s+salt)
			}
			i := y*n + x
			big, fine := f(3, 5, 1)-0.5, f(24, 4, 2)-0.5
			pit := Smooth(0.64, 0.74, f(18, 3, 3))
			c.Height[i] = 7*big + 5*fine - 5*pit
			col := Scale(stone, 1+0.7*big+0.55*fine)
			col = Lerp(col, Scale(stone, 0.42), 0.8*pit)
			// Rain leaves dark streaks, lichen pale patches with grey-green rims.
			wet := Smooth(0.52, 0.72, Fractal(u*14, v*2, 14, 2, 4, s+4))
			col = Lerp(col, Vec{stone[0] * 0.42, stone[1] * 0.42, stone[2] * 0.36}, 0.55*wet)
			lichen := f(7, 5, 5)
			col = Lerp(col, RGB("#8f9468"), 0.7*Smooth(0.60, 0.64, lichen))
			col = Lerp(col, RGB("#c4bf9c"), 0.8*Smooth(0.66, 0.70, lichen))
			c.Color[i] = col
		}
	})
	if color, err = picture("stone_baseColor", c.Base(), 88, render3d.SamplerLinearRepeat()); err != nil {
		return nil, nil, err
	}
	bumps, err = picture("stone_normal", c.Normal(0.55), 88, render3d.SamplerLinearRepeat())
	return color, bumps, err
}

// boxed gives a mesh UVs that lie flat on each face from the axis it looks along most, tile metres to a repeat.
func boxed(m render3d.Mesh, tile float64) render3d.Mesh {
	type corner struct {
		v    uint32
		axis int
	}
	out := render3d.Mesh{}
	made := map[corner]uint32{}
	index := func(i int) uint32 {
		if len(m.Indices) == 0 {
			return uint32(i)
		}
		return m.Indices[i]
	}
	count := len(m.Indices)
	if count == 0 {
		count = len(m.Positions)
	}
	for t := 0; t+2 < count; t += 3 {
		a, b, c := vec(m.Positions[index(t)]), vec(m.Positions[index(t+1)]), vec(m.Positions[index(t+2)])
		n := Cross(Sub(b, a), Sub(c, a))
		axis := 0
		for k := 1; k < 3; k++ {
			if math.Abs(n[k]) > math.Abs(n[axis]) {
				axis = k
			}
		}
		sign := math.Copysign(1, n[axis])
		if n[axis] < 0 {
			axis += 3
		}
		for k := range 3 {
			v := index(t + k)
			key := corner{v, axis}
			id, ok := made[key]
			if !ok {
				id = uint32(len(out.Positions))
				made[key] = id
				p := vec(m.Positions[v])
				var uv [2]float64
				switch axis % 3 {
				case 0:
					uv = [2]float64{-sign * p[2], -p[1]}
				case 1:
					uv = [2]float64{p[0], sign * p[2]}
				default:
					uv = [2]float64{sign * p[0], -p[1]}
				}
				out.Positions = append(out.Positions, m.Positions[v])
				out.Normals = append(out.Normals, m.Normals[v])
				out.UVs = append(out.UVs, math3d.Vec2{X: float32(uv[0] / tile), Y: float32(uv[1] / tile)})
				if len(m.LinearColors) > 0 {
					out.LinearColors = append(out.LinearColors, m.LinearColors[v])
				}
			}
			out.Indices = append(out.Indices, id)
		}
	}
	return out
}
