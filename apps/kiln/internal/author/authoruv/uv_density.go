package authoruv

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MinUVTexSize is the smallest texture side, in pixels, UVTransformOptions.TexSize takes.
const MinUVTexSize = 16

const uvfxAreaEps = 1e-12

// uvfxTexelDensity returns the area-weighted texel density, in px/m, the UV channel of the parts pick selects has on a square texture of texSize pixels: the root of their UV area over their area in the scene, so one factor on the whole layout scales it. It is 0 when either area is.
func uvfxTexelDensity(b *scenemodel.Built, pick func(*scenemodel.Part) bool, channel, texSize int) float64 {
	var world, uv float64
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		toWorld := math3d.Mat4Identity()
		if d.Node != nil {
			toWorld = d.Node.WorldMatrix()
		}
		for pi := range d.Parts {
			if pick(&d.Parts[pi]) {
				w, u := uvfxAreas(&d.Parts[pi].Mesh, channel, toWorld)
				world += w
				uv += u
			}
		}
	}
	if world <= uvfxAreaEps || uv <= 0 {
		return 0
	}
	density := float64(texSize) * math.Sqrt(uv/world)
	if !uvfxFinite(density) {
		return 0
	}
	return density
}

// uvfxAreas returns the area of m's triangles where toWorld places them and in the UV channel, leaving out triangles without an area in the scene.
func uvfxAreas(m *render3d.Mesh, channel int, toWorld math3d.Mat4) (world, uv float64) {
	n := len(m.Positions)
	uvs := uvfxChannelSlice(m, channel)
	if n < 3 || len(uvs) != n {
		return 0, 0
	}
	tris := n / 3
	if len(m.Indices) > 0 {
		tris = len(m.Indices) / 3
	}
	for t := range tris {
		i := [3]int{t * 3, t*3 + 1, t*3 + 2}
		if len(m.Indices) > 0 {
			i = [3]int{int(m.Indices[t*3]), int(m.Indices[t*3+1]), int(m.Indices[t*3+2])}
		}
		if max(i[0], i[1], i[2]) >= n {
			continue
		}
		var p [3][3]float64
		for k := range 3 {
			w := toWorld.TransformPoint(m.Positions[i[k]])
			p[k] = [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
		}
		e1 := [3]float64{p[1][0] - p[0][0], p[1][1] - p[0][1], p[1][2] - p[0][2]}
		e2 := [3]float64{p[2][0] - p[0][0], p[2][1] - p[0][1], p[2][2] - p[0][2]}
		cx, cy, cz := e1[1]*e2[2]-e1[2]*e2[1], e1[2]*e2[0]-e1[0]*e2[2], e1[0]*e2[1]-e1[1]*e2[0]
		a, b, c := uvs[i[0]], uvs[i[1]], uvs[i[2]]
		worldArea := 0.5 * math.Sqrt(cx*cx+cy*cy+cz*cz)
		uvArea := 0.5 * math.Abs((float64(b.X)-float64(a.X))*(float64(c.Y)-float64(a.Y))-(float64(b.Y)-float64(a.Y))*(float64(c.X)-float64(a.X)))
		if uvfxFinite(worldArea) && uvfxFinite(uvArea) && worldArea > uvfxAreaEps {
			world += worldArea
			uv += uvArea
		}
	}
	return world, uv
}

func uvfxFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
