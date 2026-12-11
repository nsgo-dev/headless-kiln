package scene

import (
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// projectBaseSource is one part's own base colour as it was before the projection, with the mesh it was sampled through: a fill from the model's own colours reads it at every texel, so a texture's detail survives where no view sees, and a cutout or blended material keeps the alpha its shape comes from.
type projectBaseSource struct {
	tris  int
	idx   []uint32
	uvs   []math3d.Vec2
	uvT   render3d.UVTransform
	base  math3d.Vec4
	vc    []math3d.Vec4 // linear vertex colours, or nil
	tex   *bakeTex
	alpha bool // the material draws its base colour's alpha (a cutout or a blend)
}

// projectBase is what captureProjectBase kept of the parts' base colours, with each part's triangles found by their corners after an unwrap, which keeps each triangle and its corners in order.
type projectBase struct {
	src  []*projectBaseSource
	keys []map[[3]int]int
}

// captureProjectBase keeps every part's base colour factor, vertex colours and base colour texture with the UVs it is sampled through, before an unwrap replaces them.
func captureProjectBase(parts []projectPart) map[*scenemodel.Part]*projectBaseSource {
	out := make(map[*scenemodel.Part]*projectBaseSource, len(parts))
	for _, pp := range parts {
		p := pp.p
		m := &p.Mesh
		n := len(m.Positions)
		s := &projectBaseSource{tris: projectTriCount(m), idx: m.Indices, base: p.Material.BaseColor, alpha: p.Material.AlphaMode != render3d.AlphaOpaque}
		switch {
		case len(p.VertexColors) == n:
			s.vc = p.VertexColors
		case len(m.Colors) == n:
			s.vc = make([]math3d.Vec4, n)
			for v, c := range m.Colors {
				mc := uint32(c)
				s.vc[v] = math3d.Vec4{X: srgbByteToLinear(uint8(mc >> 24)), Y: srgbByteToLinear(uint8(mc >> 16)), Z: srgbByteToLinear(uint8(mc >> 8)), W: float32(uint8(mc)) / 255}
			}
		}
		if p.Material.BaseColorTexture != nil && len(m.UVs) == n && !p.Material.Triplanar {
			if tex, err := newBakeTex(p.Material.BaseColorTexture); err == nil && tex != nil {
				s.tex, s.uvs, s.uvT = tex, m.UVs, p.Material.UVTransform.Normalized()
			}
		}
		out[p] = s
	}
	return out
}

// resolveProjectBase pairs the parts, as they are after any unwrap, with their captured base colours; a part whose triangles the unwrap changed has none.
func resolveProjectBase(srcs map[*scenemodel.Part]*projectBaseSource, parts []projectPart) *projectBase {
	pb := &projectBase{src: make([]*projectBaseSource, len(parts)), keys: make([]map[[3]int]int, len(parts))}
	for i, pp := range parts {
		s := srcs[pp.p]
		m := &pp.p.Mesh
		if s == nil || projectTriCount(m) != s.tris {
			continue
		}
		k := make(map[[3]int]int, s.tris)
		for t := range s.tris {
			k[cornerIdx(m.Indices, t)] = t
		}
		pb.src[i], pb.keys[i] = s, k
	}
	return pb
}

// at is the linear colour and alpha the part drew at barycentric bw of its triangle t, before the projection: its base colour factor times its vertex colours and its base colour texture. The alpha leaves out the factor's, which the material keeps; it is 1 for a material that draws no alpha. ok is false for a part without a captured base colour.
func (pb *projectBase) at(t atlasTri, bw [3]float64) (rgb [3]float64, alpha float64, ok bool) {
	s := pb.src[t.mesh]
	if s == nil {
		return rgb, 1, false
	}
	ot, found := pb.keys[t.mesh][t.idx]
	if !found {
		return rgb, 1, false
	}
	oi := cornerIdx(s.idx, ot)
	c := [4]float64{float64(s.base.X), float64(s.base.Y), float64(s.base.Z), 1}
	if s.vc != nil {
		var v [4]float64
		for k := range 3 {
			vc := s.vc[oi[k]]
			v[0] += bw[k] * float64(vc.X)
			v[1] += bw[k] * float64(vc.Y)
			v[2] += bw[k] * float64(vc.Z)
			v[3] += bw[k] * float64(vc.W)
		}
		for k := range 4 {
			c[k] *= v[k]
		}
	}
	if s.tex != nil {
		var u, v float64
		for k := range 3 {
			uv := s.uvs[oi[k]]
			u += bw[k] * float64(uv.X)
			v += bw[k] * float64(uv.Y)
		}
		u, v = u*float64(s.uvT.Scale[0])+float64(s.uvT.Offset[0]), v*float64(s.uvT.Scale[1])+float64(s.uvT.Offset[1])
		tc := s.tex.sampleBilinear(u, v, true)
		for k := range 4 {
			c[k] *= tc[k]
		}
	}
	if !s.alpha {
		c[3] = 1
	}
	return [3]float64{c[0], c[1], c[2]}, min(max(c[3], 0), 1), true
}

// anyAlpha reports whether a part draws its base colour's alpha, so the atlas must carry it.
func (pb *projectBase) anyAlpha() bool {
	for _, s := range pb.src {
		if s != nil && s.alpha {
			return true
		}
	}
	return false
}
