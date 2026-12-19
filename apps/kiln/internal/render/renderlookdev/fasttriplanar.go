package renderlookdev

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texsample"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

type MeshProjection struct {
	Normal       *texsample.Sampler `json:"-" yaml:"-" xml:"-"`
	NormalScale  float32            `json:"-" yaml:"-" xml:"-"`
	NormalMatrix [9]float32
	Skinned      bool `json:"-" yaml:"-" xml:"-"`
}

func (t *FpTri) LocalPosition(a, b, c float32) math3d.Vec3 {
	return math3d.Vec3{X: t.U0*a + t.U1*b + t.U2*c, Y: t.V0*a + t.V1*b + t.V2*c, Z: t.Tx0*a + t.Tx1*b + t.Tx2*c}
}

func (t *FpTri) LocalNormal(a, b, c float32) math3d.Vec3 {
	n := math3d.Vec3{X: t.Ty0*a + t.Ty1*b + t.Ty2*c, Y: t.Tz0*a + t.Tz1*b + t.Tz2*c, Z: t.Tw0*a + t.Tw1*b + t.Tw2*c}
	if n.LenSq() <= 1e-12 {
		n, _ = TriNormal(t.LocalPosition(1, 0, 0), t.LocalPosition(0, 1, 0), t.LocalPosition(0, 0, 1))
	}
	return n
}

// Project before computing gradients so each plane selects its own mip footprint.
func (part *FpPartInfo) projectAlbedo(t *FpTri, a, b, c, w0, w1, w2 float32) [4]float64 {
	weights := render3d.EvaluateTerrainTriplanarWeights(t.LocalNormal(a, b, c), render3d.DefaultTerrainTriplanarSharp)
	plane := *t
	var out [4]float64
	add := func(weight float32) {
		sample := part.sampleUV(&plane, a, b, c, w0, w1, w2)
		for k := range out {
			out[k] += sample[k] * float64(weight)
		}
	}
	plane.U0, plane.U1, plane.U2 = t.Tx0, t.Tx1, t.Tx2
	plane.V0, plane.V1, plane.V2 = -t.V0, -t.V1, -t.V2
	add(weights.X)
	plane.U0, plane.U1, plane.U2 = t.U0, t.U1, t.U2
	plane.V0, plane.V1, plane.V2 = t.Tx0, t.Tx1, t.Tx2
	add(weights.Y)
	plane.V0, plane.V1, plane.V2 = -t.V0, -t.V1, -t.V2
	add(weights.Z)
	return out
}

// Match the object-space whiteout blend used by the material baker, including mirrored UV scales.
func (p *MeshProjection) Perturb(pos, n math3d.Vec3, uv render3d.UVTransform) math3d.Vec3 {
	if n.LenSq() <= 1e-12 {
		return n
	}
	n = n.Norm()
	w := render3d.EvaluateTerrainTriplanarWeights(n, render3d.DefaultTerrainTriplanarSharp)
	sx := p.NormalScale * float32(math.Copysign(1, float64(uv.Scale[0])))
	sy := p.NormalScale * float32(math.Copysign(1, float64(uv.Scale[1])))
	read := func(u, v float32) math3d.Vec3 {
		s := p.Normal.Sample(float64(u*uv.Scale[0]+uv.Offset[0]), float64(v*uv.Scale[1]+uv.Offset[1]), false)
		return math3d.Vec3{X: float32(s[0]*2-1) * sx, Y: float32(s[1]*2-1) * sy, Z: float32(s[2]*2 - 1)}
	}
	x, y, z := read(pos.Z, -pos.Y), read(pos.X, pos.Z), read(pos.X, -pos.Y)
	nx := math3d.Vec3{X: x.Z * n.X, Y: n.Y + x.Y, Z: n.Z + x.X}
	ny := math3d.Vec3{X: n.X + y.X, Y: y.Z * n.Y, Z: n.Z - y.Y}
	nz := math3d.Vec3{X: n.X + z.X, Y: n.Y + z.Y, Z: z.Z * n.Z}
	return nx.Scale(w.X).Add(ny.Scale(w.Y)).Add(nz.Scale(w.Z))
}
