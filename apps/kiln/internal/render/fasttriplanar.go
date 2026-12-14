package render

import (
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/texsample"
)

type meshProjection struct {
	normal       *texsample.Sampler
	normalScale  float32
	normalMatrix [9]float32
	skinned      bool
}

func (t *fpTri) localPosition(a, b, c float32) math3d.Vec3 {
	return math3d.Vec3{X: t.u0*a + t.u1*b + t.u2*c, Y: t.v0*a + t.v1*b + t.v2*c, Z: t.tx0*a + t.tx1*b + t.tx2*c}
}

func (t *fpTri) localNormal(a, b, c float32) math3d.Vec3 {
	n := math3d.Vec3{X: t.ty0*a + t.ty1*b + t.ty2*c, Y: t.tz0*a + t.tz1*b + t.tz2*c, Z: t.tw0*a + t.tw1*b + t.tw2*c}
	if n.LenSq() <= 1e-12 {
		n, _ = triNormal(t.localPosition(1, 0, 0), t.localPosition(0, 1, 0), t.localPosition(0, 0, 1))
	}
	return n
}

// Project before computing gradients so each plane selects its own mip footprint.
func (part *fpPartInfo) projectAlbedo(t *fpTri, a, b, c, w0, w1, w2 float32) [4]float64 {
	weights := render3d.EvaluateTerrainTriplanarWeights(t.localNormal(a, b, c), render3d.DefaultTerrainTriplanarSharp)
	plane := *t
	var out [4]float64
	add := func(weight float32) {
		sample := part.sampleUV(&plane, a, b, c, w0, w1, w2)
		for k := range out {
			out[k] += sample[k] * float64(weight)
		}
	}
	plane.u0, plane.u1, plane.u2 = t.tx0, t.tx1, t.tx2
	plane.v0, plane.v1, plane.v2 = -t.v0, -t.v1, -t.v2
	add(weights.X)
	plane.u0, plane.u1, plane.u2 = t.u0, t.u1, t.u2
	plane.v0, plane.v1, plane.v2 = t.tx0, t.tx1, t.tx2
	add(weights.Y)
	plane.v0, plane.v1, plane.v2 = -t.v0, -t.v1, -t.v2
	add(weights.Z)
	return out
}

// Match the object-space whiteout blend used by the material baker, including mirrored UV scales.
func (p *meshProjection) perturb(pos, n math3d.Vec3, uv render3d.UVTransform) math3d.Vec3 {
	if n.LenSq() <= 1e-12 {
		return n
	}
	n = n.Norm()
	w := render3d.EvaluateTerrainTriplanarWeights(n, render3d.DefaultTerrainTriplanarSharp)
	sx := p.normalScale * float32(math.Copysign(1, float64(uv.Scale[0])))
	sy := p.normalScale * float32(math.Copysign(1, float64(uv.Scale[1])))
	read := func(u, v float32) math3d.Vec3 {
		s := p.normal.Sample(float64(u*uv.Scale[0]+uv.Offset[0]), float64(v*uv.Scale[1]+uv.Offset[1]), false)
		return math3d.Vec3{X: float32(s[0]*2-1) * sx, Y: float32(s[1]*2-1) * sy, Z: float32(s[2]*2 - 1)}
	}
	x, y, z := read(pos.Z, -pos.Y), read(pos.X, pos.Z), read(pos.X, -pos.Y)
	nx := math3d.Vec3{X: x.Z * n.X, Y: n.Y + x.Y, Z: n.Z + x.X}
	ny := math3d.Vec3{X: n.X + y.X, Y: y.Z * n.Y, Z: n.Z - y.Y}
	nz := math3d.Vec3{X: n.X + z.X, Y: n.Y + z.Y, Z: z.Z * n.Z}
	return nx.Scale(w.X).Add(ny.Scale(w.Y)).Add(nz.Scale(w.Z))
}
