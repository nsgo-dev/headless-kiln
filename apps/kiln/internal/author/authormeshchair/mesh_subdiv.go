package authormeshchair

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo/core"
)

// subdivAppendInterpolatedVertex appends a new vertex with explicit 3D position and equal-weight averaged attributes from src.
func (sm *SeamMesh) SubdivAppendInterpolatedVertex(pos [3]float64, src []uint32) uint32 {
	out := uint32(len(sm.Positions))
	k := float64(len(src))
	sm.Positions = append(sm.Positions, math3d.Vec3{
		X: float32(pos[0]),
		Y: float32(pos[1]),
		Z: float32(pos[2]),
	})
	if len(sm.Normals) > 0 {
		var nx, ny, nz float64
		for _, v := range src {
			n := sm.Normals[v]
			nx += float64(n.X)
			ny += float64(n.Y)
			nz += float64(n.Z)
		}
		if l := math.Sqrt(nx*nx + ny*ny + nz*nz); l > 1e-12 {
			sm.Normals = append(sm.Normals, math3d.Vec3{X: float32(nx / l), Y: float32(ny / l), Z: float32(nz / l)})
		} else {
			sm.Normals = append(sm.Normals, math3d.Vec3{Y: 1})
		}
	}
	if len(sm.Uvs) > 0 {
		var u, v float64
		for _, idx := range src {
			u += float64(sm.Uvs[idx].X)
			v += float64(sm.Uvs[idx].Y)
		}
		sm.Uvs = append(sm.Uvs, math3d.Vec2{X: float32(u / k), Y: float32(v / k)})
	}
	if len(sm.Uv2s) > 0 {
		var u, v float64
		for _, idx := range src {
			u += float64(sm.Uv2s[idx].X)
			v += float64(sm.Uv2s[idx].Y)
		}
		sm.Uv2s = append(sm.Uv2s, math3d.Vec2{X: float32(u / k), Y: float32(v / k)})
	}
	if len(sm.Colors) > 0 {
		var r, g, b, a float64
		for _, idx := range src {
			c := uint32(sm.Colors[idx])
			r += float64((c >> 24) & 0xff)
			g += float64((c >> 16) & 0xff)
			b += float64((c >> 8) & 0xff)
			a += float64(c & 0xff)
		}
		packed := (uint32(math.Round(r/k)) << 24) |
			(uint32(math.Round(g/k)) << 16) |
			(uint32(math.Round(b/k)) << 8) |
			uint32(math.Round(a/k))
		sm.Colors = append(sm.Colors, core.Color(packed))
	}
	if len(sm.LinearColors) > 0 {
		var x, y, z, w float64
		for _, idx := range src {
			c := sm.LinearColors[idx]
			x += float64(c.X)
			y += float64(c.Y)
			z += float64(c.Z)
			w += float64(c.W)
		}
		sm.LinearColors = append(sm.LinearColors, math3d.Vec4{
			X: float32(x / k), Y: float32(y / k), Z: float32(z / k), W: float32(w / k),
		})
	}
	if len(sm.Tangents) > 0 {
		var x, y, z, w float64
		for _, idx := range src {
			t := sm.Tangents[idx]
			x += float64(t.X)
			y += float64(t.Y)
			z += float64(t.Z)
			w += float64(t.W)
		}
		sign := float32(1)
		if w < 0 {
			sign = -1
		}
		if l := math.Sqrt(x*x + y*y + z*z); l > 1e-12 {
			sm.Tangents = append(sm.Tangents, math3d.Vec4{X: float32(x / l), Y: float32(y / l), Z: float32(z / l), W: sign})
		} else {
			sm.Tangents = append(sm.Tangents, math3d.Vec4{X: 1, Y: 0, Z: 0, W: sign})
		}
	}
	if len(sm.VertexColors) > 0 {
		var x, y, z, w float64
		for _, idx := range src {
			c := sm.VertexColors[idx]
			x += float64(c.X)
			y += float64(c.Y)
			z += float64(c.Z)
			w += float64(c.W)
		}
		sm.VertexColors = append(sm.VertexColors, math3d.Vec4{
			X: float32(x / k), Y: float32(y / k), Z: float32(z / k), W: float32(w / k),
		})
	}
	if len(sm.Parts) > 0 {
		sm.Parts = append(sm.Parts, sm.Parts[src[0]])
	}
	if sm.Skin != nil {
		j, w := authorcore.BlendSkinWeights(sm.Skin, src)
		sm.Skin.Joints = append(sm.Skin.Joints, j)
		sm.Skin.Weights = append(sm.Skin.Weights, w)
	}
	return out
}
