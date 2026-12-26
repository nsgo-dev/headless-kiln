package sceneexportcamera

import (
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmtlx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportusd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// writeMtlx writes g as the UsdShade prims of the Material at path: the surface shader MtlxSurface and the node graph MtlxGraph it reads.
func (s *usdStage) writeMtlx(path string, g sceneexportmtlx.MtlxGraph) {
	graph := path + "/MtlxGraph"
	writeIns := func(n sceneexportmtlx.MtlxNode, conn func(from string) string) {
		for _, in := range n.Ins {
			typ := sceneexportmtlx.MtlxPortType(n.Def, in.Name)
			decl := sceneexportmtlx.MtlxUSDType(typ) + " inputs:" + in.Name
			switch {
			case in.From != "":
				s.Line("%s.connect = <%s>", decl, conn(in.From))
			case in.Colorspace != "":
				s.Line("%s = %s (", decl, sceneexportmtlx.MtlxUSDValue(typ, in))
				s.depth++
				s.Line("colorSpace = %q", in.Colorspace)
				s.depth--
				s.Line(")")
			default:
				s.Line("%s = %s", decl, sceneexportmtlx.MtlxUSDValue(typ, in))
			}
		}
		s.Line("%s outputs:out", sceneexportmtlx.MtlxUSDType(sceneexportmtlx.MtlxDefs[n.Def].Out))
	}
	s.open("def Shader", "MtlxSurface")
	s.Line("uniform token info:id = %q", g.Shader.Def)
	writeIns(g.Shader, func(from string) string { return graph + ".outputs:" + from })
	s.close()
	if len(g.Nodes) == 0 {
		return
	}
	s.open("def NodeGraph", "MtlxGraph")
	for _, o := range g.Outs {
		s.Line("%s outputs:%s.connect = <%s/%s.outputs:out>", sceneexportmtlx.MtlxUSDType(sceneexportmtlx.MtlxDefs[g.NodeDef(o.From)].Out), o.Name, graph, o.From)
	}
	for _, n := range g.Nodes {
		s.open("def Shader", n.Name)
		s.Line("uniform token info:id = %q", n.Def)
		writeIns(n, func(from string) string { return graph + "/" + from + ".outputs:out" })
		s.close()
	}
	s.close()
}

// mtlxMaterial is material um in the MaterialX writer's terms, its maps written beside the layer as the preview surface writes them.
func (s *usdStage) mtlxMaterial(um sceneexportusd.UsdMaterial) sceneexportmtlx.MtlxMaterial {
	m := um.Mat
	written := sceneexportmesh.WrittenMaps("usda", s.opts.USDMaterial)(m)
	tex := func(slot string, at sceneuvsets.Map, field **scenemodel.Texture) *sceneexportmtlx.MtlxTexture {
		t := *field
		if !slices.Contains(written, field) {
			return nil
		}
		uv := sceneuvsets.FileUV(m, at, true)
		primvar := ""
		if uv.UVSet == 1 {
			primvar = "st1"
		}
		return &sceneexportmtlx.MtlxTexture{
			File: s.Texture(um.Name, slot, t), TexCoord: int(uv.UVSet), Primvar: primvar,
			Scale: [2]float64{float64(uv.Transform.Scale[0]), float64(uv.Transform.Scale[1])}, Offset: [2]float64{float64(uv.Transform.Offset[0]), float64(uv.Transform.Offset[1])}, Rotation: float64(uv.Transform.Rotation),
			WrapU: sceneexportmtlx.MtlxWrap(t.Sampler.AddressU), WrapV: sceneexportmtlx.MtlxWrap(t.Sampler.AddressV),
		}
	}
	f := func(v float32) float64 { return float64(v) }
	out := sceneexportmtlx.MtlxMaterial{
		Name: um.Name, Unlit: m.Unlit,
		BaseColor: [3]float64{f(m.BaseColor.X), f(m.BaseColor.Y), f(m.BaseColor.Z)}, Alpha: f(m.BaseColor.W),
		BaseColorTex: tex("baseColor", sceneuvsets.BaseColor, &m.BaseColorTexture),
		Metallic:     f(m.Metallic), Roughness: f(m.Roughness),
		MetallicRoughnessTex: tex("metallicRoughness", sceneuvsets.MetallicRoughness, &m.MetallicRoughnessTexture),
		NormalTex:            tex("normal", sceneuvsets.Normal, &m.NormalTexture), NormalScale: f(m.NormalScale),
		Emissive:    [3]float64{f(m.Emissive.X), f(m.Emissive.Y), f(m.Emissive.Z)},
		EmissiveTex: tex("emissive", sceneuvsets.Emissive, &m.EmissiveTexture),
		AlphaCutoff: f(m.AlphaCutoff),
		Coat:        f(m.Clearcoat), CoatRoughness: f(m.ClearcoatRoughness),
		SheenColor: [3]float64{f(m.Sheen.Color[0]), f(m.Sheen.Color[1]), f(m.Sheen.Color[2])}, SheenRoughness: f(m.Sheen.Roughness),
		Transmission: f(m.Transmission), IOR: f(m.IOR),
		Thickness: f(m.Volume.ThicknessFactor), AttenuationDistance: f(m.Volume.AttenuationDistance),
		AttenuationColor: [3]float64{f(m.Volume.AttenuationColor.X), f(m.Volume.AttenuationColor.Y), f(m.Volume.AttenuationColor.Z)},
		Anisotropy:       f(m.Anisotropy.Strength),
	}
	out.VertexColor = out.BaseColorTex == nil && um.Vc
	if out.MetallicRoughnessTex == nil {
		out.RoughnessTex = tex("roughness", sceneuvsets.MetallicRoughness, &m.RoughnessTexture)
	}
	if out.Coat > 0 {
		out.CoatTex = tex("clearcoat", sceneuvsets.Clearcoat, &m.ClearcoatTexture)
		out.CoatRoughnessTex = tex("clearcoatRoughness", sceneuvsets.ClearcoatRoughness, &m.ClearcoatRoughnessTexture)
		out.CoatNormalTex, out.CoatNormalScale = tex("clearcoatNormal", sceneuvsets.ClearcoatNormal, &m.ClearcoatNormalTexture), f(m.ClearcoatNormalScale)
	}
	if sp := m.Specular; sp.Enabled {
		out.Specular, out.SpecularWeight = true, f(sp.Factor)
		out.SpecularColor = [3]float64{f(sp.Color.X), f(sp.Color.Y), f(sp.Color.Z)}
		out.SpecularTex, out.SpecularColorTex = tex("specular", sceneuvsets.Specular, &m.SpecularTexture), tex("specularColor", sceneuvsets.SpecularColor, &m.SpecularColorTexture)
	}
	if out.SheenColor != [3]float64{} {
		out.SheenColorTex = tex("sheenColor", sceneuvsets.SheenColor, &m.SheenColorTexture)
		out.SheenRoughnessTex = tex("sheenRoughness", sceneuvsets.SheenRoughness, &m.SheenRoughnessTexture)
	}
	if out.Transmission > 0 {
		out.TransmissionTex = tex("transmission", sceneuvsets.Transmission, &m.TransmissionTexture)
	}
	switch m.AlphaMode {
	case render3d.AlphaMask:
		out.AlphaMode = "mask"
	case render3d.AlphaBlend:
		out.AlphaMode = "blend"
	default:
		out.AlphaMode = "opaque"
	}
	return out
}
