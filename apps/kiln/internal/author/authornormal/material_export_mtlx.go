package authornormal

import (
	"path/filepath"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmtlx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportusd"
)

// ---- MaterialX ----
//
// scene.EncodeMaterialX writes the documents; its comment says which mappings are verified against the MaterialX 1.39 libraries and which are inferred.

// mtlxWraps are the MaterialX address modes of the glTF sampler wrap modes.
var mtlxWraps = map[int]string{33071: "clamp", 33648: "mirror", 10497: "periodic"}

// writeMtlx writes a standalone MaterialX document per material, sampling the images in textures/ as they are, unpacked.
func (x *matxExport) writeMtlx(shader string) ([]MatExportAsset, error) {
	dir := filepath.Join(x.outDir, MatExportMtlx)
	var assets []MatExportAsset
	for _, m := range x.materials {
		var bindings []MatExportBinding
		var err error
		tex := func(property string, t *matxTex) *sceneexportmtlx.MtlxTexture {
			if t == nil || err != nil {
				return nil
			}
			var rel string
			if rel, err = filepath.Rel(dir, t.file); err != nil {
				return nil
			}
			bindings = append(bindings, MatExportBinding{Property: property, File: x.rel(t.file)})
			if t.rotation != 0 {
				x.note("%s: MaterialX export applies the offset and scale of KHR_texture_transform but not its rotation", m.name)
			}
			return &sceneexportmtlx.MtlxTexture{File: filepath.ToSlash(rel), TexCoord: t.texCoord, Scale: t.scale, Offset: t.offset, WrapU: mtlxWraps[t.wrapS], WrapV: mtlxWraps[t.wrapT]}
		}
		emissive := [3]float64{}
		if m.emits() {
			for i, c := range m.emissive {
				emissive[i] = c * m.emissiveStrength
			}
		}
		mm := sceneexportmtlx.MtlxMaterial{
			Name: m.name, Unlit: m.unlit,
			BaseColor: [3]float64(m.baseColor[:3]), Alpha: m.baseColor[3], BaseColorTex: tex("baseColorTexture", m.baseTex),
			Metallic: m.metallic, Roughness: m.roughness, MetallicRoughnessTex: tex("metallicRoughnessTexture", m.mrTex),
			NormalTex: tex("normalTexture", m.normalTex), NormalScale: m.normalScale,
			Emissive: emissive, EmissiveTex: tex("emissiveTexture", m.emissiveTex),
			AlphaMode: m.mode, AlphaCutoff: m.cutoff,
			IOR:        m.ior,
			SheenColor: m.sheenColor, SheenRoughness: m.sheenRough,
			Specular: m.specular, SpecularWeight: m.specFactor, SpecularColor: m.specColor,
			Anisotropy: m.anisotropy,
		}
		if m.clearcoat {
			mm.Coat, mm.CoatRoughness, mm.CoatNormalScale = m.ccFactor, m.ccRough, m.ccNormScale
			mm.CoatTex, mm.CoatRoughnessTex, mm.CoatNormalTex = tex("clearcoatTexture", m.ccTex), tex("clearcoatRoughnessTexture", m.ccRoughTex), tex("clearcoatNormalTexture", m.ccNormTex)
		}
		if m.sheenColor != [3]float64{} {
			mm.SheenColorTex, mm.SheenRoughnessTex = tex("sheenColorTexture", m.sheenTex), tex("sheenRoughnessTexture", m.sheenRoughTex)
		}
		if m.specular {
			mm.SpecularTex, mm.SpecularColorTex = tex("specularTexture", m.specTex), tex("specularColorTexture", m.specColorTex)
		}
		if m.transmission {
			mm.Transmission, mm.TransmissionTex = m.transFactor, tex("transmissionTexture", m.transTex)
		}
		if m.volume {
			mm.Thickness, mm.AttenuationDistance, mm.AttenuationColor = m.thickness, m.attDistance, m.attColor
		}
		if m.shading != nil {
			x.mtlxShading(&mm, m)
		}
		if err != nil {
			return nil, err
		}
		if m.occTex != nil && !m.unlit {
			x.note("%s: MaterialX surface shaders have no ambient occlusion input, so the occlusion map is left out", m.name)
		}
		if m.anisoTex != nil {
			x.note("%s: MaterialX export takes the anisotropy strength but not the anisotropy texture's direction", m.name)
		}
		if m.thickTex != nil {
			x.note("%s: MaterialX export takes the volume thickness factor but not the thickness texture", m.name)
		}
		data, err := sceneexportusd.EncodeMaterialX([]sceneexportmtlx.MtlxMaterial{mm}, shader)
		if err != nil {
			return nil, err
		}
		p := filepath.Join(dir, m.stem+".mtlx")
		if err := mediaexr.WriteFile(p, data); err != nil {
			return nil, err
		}
		x.written = append(x.written, p)
		assets = append(assets, MatExportAsset{Target: MatExportMtlx, File: x.rel(p), Shader: sceneexportmtlx.MtlxShaderDef(shader), Textures: bindings})
	}
	return assets, nil
}

// mtlxShading adds m's character shading: skin scatters under the surface, the eye's cornea is a coat at the cornea's index, and hair takes an anisotropic highlight and a fuzz layer of its own colour.
func (x *matxExport) mtlxShading(mm *sceneexportmtlx.MtlxMaterial, m *matxMaterial) {
	p := m.shading.params
	switch m.shading.role {
	case ShadingSkin:
		mm.Subsurface, mm.SubsurfaceColor = m.shading.weight, m.shading.color
		for i, r := range p.ScatterRadiusMM {
			mm.SubsurfaceRadius[i] = r / 1000
		}
	case ShadingEye:
		if !m.clearcoat {
			mm.Coat, mm.CoatRoughness = 1, p.CorneaRoughness
		}
		mm.CoatIOR = p.CorneaIOR
	case ShadingHair:
		if mm.Anisotropy == 0 {
			mm.Anisotropy = p.Anisotropy
		}
		if mm.SheenColor == [3]float64{} {
			mm.SheenColor, mm.SheenRoughness = [3]float64(m.baseColor[:3]), 0.5
		}
		x.note("%s: MaterialX export approximates hair with an anisotropic highlight and fuzz; MaterialX's chiang_hair_bsdf needs a hand-built network", m.name)
	}
}
