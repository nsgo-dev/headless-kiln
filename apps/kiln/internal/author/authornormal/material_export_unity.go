package authornormal

import (
	"fmt"
	"image"
	"math"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// ---- Unity ----
//
// Shader property names, keywords and the channels each map is read from are verified against Unity-Technologies/Graphics (master, December 2026). URP: Shaders/Lit.shader, ComplexLit.shader and Unlit.shader for the properties; Shaders/Utils/MetallicSpecGloss.hlsl (metallic in R, smoothness in A times _Smoothness, _Metallic unused when _METALLICSPECGLOSSMAP is on), Utils/OcclusionMap.hlsl (occlusion from G, lerped from white by _OcclusionStrength) and Utils/ClearCoat.hlsl (_ClearCoatMap R mask and G smoothness, times _ClearCoatMask and _ClearCoatSmoothness); Editor/ShaderGUI/BaseShaderGUI.cs and ShadingModels/LitGUI.cs for the keywords (_NORMALMAP, _METALLICSPECGLOSSMAP, _OCCLUSIONMAP, _EMISSION, _ALPHATEST_ON, _SURFACE_TYPE_TRANSPARENT, _ALPHAPREMULTIPLY_ON, _CLEARCOAT, _CLEARCOATMAP), the blend factors, render queues, RenderType tags and disabled passes it derives from _Surface, _Blend and _AlphaClip, and the RenderFace values of _Cull. Clear coat is in Complex Lit only (Lit declares _ClearCoatMask only for SRP batching), which URP has shipped since 10 (Unity 2020.2). HDRP: Runtime/Material/Lit/Lit.shader and Unlit/Unlit.shader for the properties, LitDataIndividualLayer.hlsl for the mask map (R metallic, G occlusion, B detail mask, A smoothness, each lerped between its _*RemapMin and _*RemapMax), _CoatMaskMap R and _ThicknessMap R, and LitAPI.cs, BaseLitAPI.cs and BaseUnlitAPI.cs for the keywords, blend factors and depth tests. Shader guids are those of each shader's .meta in the same repository. HDRP runs every material migration on a .mat without its AssetVersion sub-asset (Editor/AssetProcessors/MaterialPostProcessor.cs), and MetallicRemapping among them rewrites _MetallicRemapMax, so HDRP materials carry an AssetVersion at the 13 migrations of master; URP assumes a .mat without one is current. The surrounding layout (serializedVersion 8, m_ValidKeywords and m_SavedProperties with m_TexEnvs, m_Ints, m_Floats and m_Colors) follows .mat files Unity 2022.3 and Unity 6 write, and colors are stored in sRGB as Unity's material inspector stores them.

const (
	unityURPLit         = "933532a4fcc9baf4fa0491de14d08ed7"
	unityURPComplexLit  = "ee7e4c9a5f6364b688a332c67fc32cca"
	unityURPUnlit       = "650dd9526735d5b46b79224bc6e94025"
	unityHDRPLit        = "6e4ae4064600d784cac1e41a9e6f2e59"
	unityHDRPUnlit      = "c4edd00ff2db5b24391a4fcb1762e459"
	unityHDRPAssetVer   = "da692e001514ec24dbc4cca1949ff7e8"
	unityHDRPMigrations = 13
)

// Unity's UnityEngine.Rendering.BlendMode and CompareFunction values.
const (
	ubZero             = 0
	ubOne              = 1
	ubSrcAlpha         = 5
	ubOneMinusSrcAlpha = 10
	ucEqual            = 3
	ucLessEqual        = 4
)

// unityMat is a Unity material to serialize; shaderFileID is the shader's local id in its asset, a .shader's or a Shader Graph's.
type unityMat struct {
	name, shaderName, shader string
	shaderFileID             int64
	keywords                 []string
	queue                    int
	renderType               string
	disabledPasses           []string
	lightmapFlags            int
	texs                     map[string]string // property -> texture file
	floats                   map[string]float64
	colors                   map[string][4]float64
	hdrpVersion              bool
	doubleSidedGI            bool
}

func newUnityMat(name string) *unityMat {
	return &unityMat{name: name, shaderFileID: 4800000, queue: 2000, lightmapFlags: 4, texs: map[string]string{}, floats: map[string]float64{}, colors: map[string][4]float64{}}
}

func (u *unityMat) keyword(k string, on bool) {
	if on {
		u.keywords = append(u.keywords, k)
	}
}

// srgbColor is a linear glTF color as Unity and Godot store it.
func srgbColor(c [3]float64, alpha float64) [4]float64 {
	return [4]float64{matxSRGB(c[0]), matxSRGB(c[1]), matxSRGB(c[2]), alpha}
}

// writeUnity writes a .mat per material for URP or HDRP and the .meta of every texture the materials reference.
func (x *matxExport) writeUnity(target string) ([]MatExportAsset, error) {
	if target == MatExportUnityURP {
		return x.writeUnityMats(target, x.urpMaterial)
	}
	return x.writeUnityMats(target, x.hdrpMaterial)
}

// writeUnityMats writes the .mat material makes of each material into the target's directory and the .meta of every texture they reference.
func (x *matxExport) writeUnityMats(target string, material func(*matxMaterial) (*unityMat, error)) ([]MatExportAsset, error) {
	dir := filepath.Join(x.outDir, target)
	var assets []MatExportAsset
	for _, m := range x.materials {
		u, err := material(m)
		if err != nil {
			return nil, err
		}
		guids := map[string]string{}
		var bindings []MatExportBinding
		props := authorglb.SortedKeys(u.texs)
		for _, prop := range props {
			file := u.texs[prop]
			meta := file + ".meta"
			data, err := authorglb.UnityTexMeta(meta, x.engineSettings(file, authorglb.TexEngineUnity), x.targets)
			if err != nil {
				return nil, err
			}
			if err := mediaexr.WriteFile(meta, data); err != nil {
				return nil, err
			}
			x.written = append(x.written, meta)
			guid := authorglb.InternalUnityGUID.FindSubmatch(data)
			guids[prop] = string(guid[1])
			bindings = append(bindings, MatExportBinding{Property: prop, File: x.rel(file), GUID: guids[prop]})
		}
		p := filepath.Join(dir, m.stem+".mat")
		if err := mediaexr.WriteFile(p, u.yaml(guids)); err != nil {
			return nil, err
		}
		x.written = append(x.written, p)
		slices.Sort(u.keywords)
		assets = append(assets, MatExportAsset{Target: target, File: x.rel(p), Shader: u.shaderName, Keywords: u.keywords, Textures: bindings})
	}
	return assets, nil
}

// urpMaterial maps m onto URP Lit, Complex Lit when it has a clear coat, or Unlit.
func (x *matxExport) urpMaterial(m *matxMaterial) (*unityMat, error) {
	u := newUnityMat(m.name)
	u.shaderName, u.shader = "Universal Render Pipeline/Lit", unityURPLit
	switch {
	case m.unlit:
		u.shaderName, u.shader = "Universal Render Pipeline/Unlit", unityURPUnlit
	case m.clearcoat:
		u.shaderName, u.shader = "Universal Render Pipeline/Complex Lit", unityURPComplexLit
	}
	base, err := x.imageSettings(m.baseTex)
	if err != nil {
		return nil, err
	}
	if base != "" {
		u.texs["_BaseMap"] = base
	}
	baseColor := srgbColor([3]float64(m.baseColor[:3]), m.baseColor[3])
	u.colors["_BaseColor"] = baseColor
	x.unitySurface(u, m, false)
	if m.unlit {
		return u, nil
	}
	u.colors["_Color"] = baseColor
	u.floats["_WorkflowMode"] = 1
	u.floats["_Metallic"] = m.metallic
	u.floats["_Smoothness"] = 1 - m.roughness
	u.floats["_SmoothnessTextureChannel"] = 0
	u.floats["_OcclusionStrength"] = m.occStrength
	u.floats["_BumpScale"] = m.normalScale
	u.floats["_ReceiveShadows"] = 1
	u.floats["_QueueOffset"] = 0
	u.floats["_EnvironmentReflections"] = 1
	u.floats["_SpecularHighlights"] = 1
	if m.mrTex != nil || m.occTex != nil {
		// URP reads metallic from R and smoothness from A unscaled by _Metallic, and occlusion from G of _OcclusionMap, so both share one map with the factors baked in.
		mr, rough := m.metallic, m.roughness
		p, err := x.Pack(m, "urp_metallicgloss", []string{"metallicRoughnessTexture", "occlusionTexture"}, [4]matxChannel{
			texOr(m.mrTex, mediatexpack.ChannelB, 1), texOr(m.occTex, mediatexpack.ChannelR, 1), {constant: 0}, texOr(m.mrTex, mediatexpack.ChannelG, 1),
		}, func(img *image.NRGBA) {
			matxMap(img, 0, func(v float64) float64 { return v * mr })
			matxMap(img, 3, func(v float64) float64 { return 1 - v*rough })
		})
		if err != nil {
			return nil, err
		}
		u.texs["_MetallicGlossMap"] = p
		u.floats["_Smoothness"] = 1
		if m.occTex != nil {
			u.texs["_OcclusionMap"] = p
		}
	}
	u.keyword("_METALLICSPECGLOSSMAP", u.texs["_MetallicGlossMap"] != "")
	u.keyword("_OCCLUSIONMAP", u.texs["_OcclusionMap"] != "")
	if n, err := x.imageSettings(m.normalTex); err != nil {
		return nil, err
	} else if n != "" {
		u.texs["_BumpMap"] = n
		u.keyword("_NORMALMAP", true)
	}
	if m.emits() {
		e, err := x.imageSettings(m.emissiveTex)
		if err != nil {
			return nil, err
		}
		if e != "" {
			u.texs["_EmissionMap"] = e
		}
		u.colors["_EmissionColor"] = srgbColor(scale3(m.emissive, m.emissiveStrength), 1)
		u.keyword("_EMISSION", true)
		u.lightmapFlags = 2
	} else {
		u.colors["_EmissionColor"] = [4]float64{0, 0, 0, 1}
	}
	if m.clearcoat {
		u.floats["_ClearCoat"] = 1
		u.floats["_ClearCoatMask"] = m.ccFactor
		u.floats["_ClearCoatSmoothness"] = 1 - m.ccRough
		if m.ccTex != nil || m.ccRoughTex != nil {
			rough := m.ccRough
			p, err := x.Pack(m, "urp_clearcoat", []string{"clearcoatTexture", "clearcoatRoughnessTexture"}, [4]matxChannel{
				texOr(m.ccTex, mediatexpack.ChannelR, 1), texOr(m.ccRoughTex, mediatexpack.ChannelG, 1), {constant: 0}, {constant: 1},
			}, func(img *image.NRGBA) { matxMap(img, 1, func(v float64) float64 { return 1 - v*rough }) })
			if err != nil {
				return nil, err
			}
			u.texs["_ClearCoatMap"] = p
			u.floats["_ClearCoatSmoothness"] = 1
		}
		u.keyword("_CLEARCOATMAP", u.texs["_ClearCoatMap"] != "")
		u.keyword("_CLEARCOAT", u.texs["_ClearCoatMap"] == "")
		if m.ccNormTex != nil {
			x.note("%s: URP Complex Lit has no clear coat normal map", m.name)
		}
	}
	if m.transmission || m.volume {
		x.note("%s: URP Lit has no transmission or volume; the material is exported without them", m.name)
	}
	if m.shading != nil {
		x.note("%s: URP Lit has no %s shading, so the %s material is exported as standard Lit", m.name, m.shading.role, m.shading.role)
	}
	return u, nil
}

// unitySurface sets the surface type, alpha clipping and culling URP (hdrp false) or HDRP derive from glTF's alphaMode and doubleSided.
func (x *matxExport) unitySurface(u *unityMat, m *matxMaterial, hdrp bool) {
	blend := m.mode == "blend" || (hdrp && m.transmission)
	cull := 2.0
	if m.doubleSided {
		cull = 0
	}
	u.doubleSidedGI = m.doubleSided
	if !hdrp {
		u.floats["_Cull"] = cull
		u.floats["_Surface"] = b2f(blend)
		u.floats["_Blend"] = 0
		u.floats["_AlphaClip"] = b2f(m.mode == "mask")
		u.floats["_Cutoff"] = m.cutoff
		u.keyword("_ALPHATEST_ON", m.mode == "mask")
		u.disabledPasses = []string{"MOTIONVECTORS"}
		switch {
		case blend:
			premul := !m.unlit
			u.floats["_BlendModePreserveSpecular"] = b2f(premul)
			u.floats["_SrcBlend"] = ubSrcAlpha
			if premul {
				u.floats["_SrcBlend"] = ubOne
			}
			u.floats["_DstBlend"], u.floats["_SrcBlendAlpha"], u.floats["_DstBlendAlpha"], u.floats["_ZWrite"] = ubOneMinusSrcAlpha, ubOne, ubOneMinusSrcAlpha, 0
			u.keyword("_SURFACE_TYPE_TRANSPARENT", true)
			u.keyword("_ALPHAPREMULTIPLY_ON", premul)
			u.queue, u.renderType = 3000, "Transparent"
			u.disabledPasses = []string{"DepthOnly", "MOTIONVECTORS", "SHADOWCASTER"}
		case m.mode == "mask":
			u.floats["_SrcBlend"], u.floats["_DstBlend"], u.floats["_SrcBlendAlpha"], u.floats["_DstBlendAlpha"], u.floats["_ZWrite"] = ubOne, ubZero, ubOne, ubZero, 1
			u.queue, u.renderType = 2450, "TransparentCutout"
		default:
			u.floats["_SrcBlend"], u.floats["_DstBlend"], u.floats["_SrcBlendAlpha"], u.floats["_DstBlendAlpha"], u.floats["_ZWrite"] = ubOne, ubZero, ubOne, ubZero, 1
			u.queue, u.renderType = 2000, "Opaque"
		}
		return
	}
	u.floats["_SurfaceType"] = b2f(blend)
	u.floats["_BlendMode"] = 0
	u.floats["_AlphaCutoffEnable"] = b2f(m.mode == "mask")
	u.floats["_AlphaCutoff"] = m.cutoff
	u.floats["_DoubleSidedEnable"] = b2f(m.doubleSided)
	u.floats["_CullMode"] = cull
	u.floats["_EnableFogOnTransparent"] = 1
	u.keyword("_ALPHATEST_ON", m.mode == "mask")
	u.keyword("_DOUBLESIDED_ON", m.doubleSided)
	if !m.unlit {
		u.floats["_CullModeForward"] = cull
		u.floats["_DoubleSidedNormalMode"] = 0
		u.floats["_ZTestGBuffer"] = ucLessEqual
		if m.mode == "mask" {
			u.floats["_ZTestGBuffer"] = ucEqual
		}
		u.floats["_ZTestDepthEqualForOpaque"] = ucEqual
	}
	if blend {
		u.floats["_SrcBlend"], u.floats["_DstBlend"], u.floats["_AlphaSrcBlend"], u.floats["_AlphaDstBlend"], u.floats["_ZWrite"] = ubOne, ubOneMinusSrcAlpha, ubOne, ubOneMinusSrcAlpha, 0
		if !m.unlit {
			u.floats["_ZTestDepthEqualForOpaque"] = ucLessEqual
		}
		u.keyword("_SURFACE_TYPE_TRANSPARENT", true)
		u.keyword("_ENABLE_FOG_ON_TRANSPARENT", true)
		u.queue, u.renderType = 3000, "Transparent"
		return
	}
	u.floats["_SrcBlend"], u.floats["_DstBlend"], u.floats["_AlphaSrcBlend"], u.floats["_AlphaDstBlend"], u.floats["_ZWrite"] = ubOne, ubZero, ubOne, ubZero, 1
	if m.mode == "mask" {
		u.queue, u.renderType = 2450, "TransparentCutout"
	}
}

// hdrpMaterial maps m onto HDRP Lit or Unlit.
func (x *matxExport) hdrpMaterial(m *matxMaterial) (*unityMat, error) {
	u := newUnityMat(m.name)
	u.hdrpVersion = true
	base, err := x.imageSettings(m.baseTex)
	if err != nil {
		return nil, err
	}
	baseColor := srgbColor([3]float64(m.baseColor[:3]), m.baseColor[3])
	x.unitySurface(u, m, true)
	if m.unlit {
		u.shaderName, u.shader = "HDRP/Unlit", unityHDRPUnlit
		if base != "" {
			u.texs["_UnlitColorMap"] = base
		}
		u.colors["_UnlitColor"] = baseColor
		return u, nil
	}
	if m.shading != nil && m.shading.role != ShadingSkin {
		return x.hdrpShaderGraph(u, m, base, baseColor)
	}
	u.shaderName, u.shader = "HDRP/Lit", unityHDRPLit
	if base != "" {
		u.texs["_BaseColorMap"] = base
	}
	u.colors["_BaseColor"] = baseColor
	u.floats["_MaterialID"] = 1
	u.floats["_Metallic"] = m.metallic
	u.floats["_Smoothness"] = 1 - m.roughness
	u.floats["_MetallicRemapMin"], u.floats["_MetallicRemapMax"] = 0, m.metallic
	u.floats["_SmoothnessRemapMin"], u.floats["_SmoothnessRemapMax"] = 1-m.roughness, 1
	u.floats["_AORemapMin"], u.floats["_AORemapMax"] = 1-m.occStrength, 1
	u.floats["_NormalScale"] = m.normalScale
	u.floats["_ReceivesSSR"], u.floats["_ReceivesSSRTransparent"], u.floats["_SupportDecals"] = 1, 0, 1
	u.keyword("_DISABLE_SSR_TRANSPARENT", true)
	if m.mrTex != nil || m.occTex != nil {
		p, err := x.Pack(m, "hdrp_mask", []string{"metallicRoughnessTexture", "occlusionTexture"}, [4]matxChannel{
			texOr(m.mrTex, mediatexpack.ChannelB, 1), texOr(m.occTex, mediatexpack.ChannelR, 1), {constant: 1}, func() matxChannel { c := texOr(m.mrTex, mediatexpack.ChannelG, 1); c.invert = true; return c }(),
		}, nil)
		if err != nil {
			return nil, err
		}
		u.texs["_MaskMap"] = p
		u.keyword("_MASKMAP", true)
	}
	if n, err := x.imageSettings(m.normalTex); err != nil {
		return nil, err
	} else if n != "" {
		u.texs["_NormalMap"] = n
		u.keyword("_NORMALMAP", true)
	}
	u.floats["_NormalMapSpace"] = 0
	u.keyword("_NORMALMAP_TANGENT_SPACE", true)
	u.floats["_UseEmissiveIntensity"], u.floats["_EmissiveIntensity"], u.floats["_EmissiveExposureWeight"] = 0, 1, 1
	u.colors["_EmissiveColor"], u.colors["_EmissiveColorLDR"] = [4]float64{0, 0, 0, 1}, [4]float64{0, 0, 0, 1}
	if m.emits() {
		e, err := x.imageSettings(m.emissiveTex)
		if err != nil {
			return nil, err
		}
		if e != "" {
			u.texs["_EmissiveColorMap"] = e
			u.keyword("_EMISSIVE_COLOR_MAP", true)
		}
		u.colors["_EmissiveColor"] = srgbColor(scale3(m.emissive, m.emissiveStrength), 1)
		u.colors["_EmissiveColorLDR"] = srgbColor(m.emissive, 1)
		u.lightmapFlags = 2
	}
	if m.clearcoat {
		u.floats["_CoatMask"] = m.ccFactor
		if c, err := x.imageSettings(m.ccTex); err != nil {
			return nil, err
		} else if c != "" {
			u.texs["_CoatMaskMap"] = c
		}
		u.keyword("_MATERIAL_FEATURE_CLEAR_COAT", m.ccFactor > 0 || m.ccTex != nil)
		if m.ccRough != 0 || m.ccRoughTex != nil || m.ccNormTex != nil {
			x.note("%s: HDRP's coat is smooth and has no normal map; clear coat roughness and normal are dropped", m.name)
		}
	}
	if m.volume {
		u.floats["_Thickness"] = m.thickness
		if m.thickTex != nil {
			p, err := x.Pack(m, "hdrp_thickness", []string{"thicknessTexture"}, [4]matxChannel{texOr(m.thickTex, mediatexpack.ChannelG, 1), texOr(m.thickTex, mediatexpack.ChannelG, 1), texOr(m.thickTex, mediatexpack.ChannelG, 1), {constant: 1}}, nil)
			if err != nil {
				return nil, err
			}
			u.texs["_ThicknessMap"] = p
			u.keyword("_THICKNESSMAP", true)
			u.colors["_ThicknessRemap"] = [4]float64{0, m.thickness, 0, 0}
		}
		u.colors["_TransmittanceColor"] = srgbColor(m.attColor, 1)
		if m.attDistance > 0 {
			u.floats["_ATDistance"] = m.attDistance
		}
	}
	if m.transmission {
		// glTF transmission is refraction through the surface; HDRP refracts transparent Lit surfaces by a refraction model: thin without a volume, a sphere with one.
		model, kw := 3.0, "_REFRACTION_THIN"
		if m.volume && m.thickness > 0 {
			model, kw = 2, "_REFRACTION_SPHERE"
		}
		u.floats["_RefractionModel"] = model
		u.floats["_Ior"] = math.Max(1, math.Min(2.5, m.ior))
		u.keyword(kw, true)
		if m.transFactor < 1 || m.transTex != nil {
			x.note("%s: HDRP refracts the whole surface; transmissionFactor and transmissionTexture are not mapped", m.name)
		}
	}
	if m.shading != nil {
		if err := x.hdrpSkin(u, m); err != nil {
			return nil, err
		}
	}
	return u, nil
}

func b2f(v bool) float64 {
	if v {
		return 1
	}
	return 0
}

func scale3(c [3]float64, s float64) [3]float64 {
	return [3]float64{c[0] * s, c[1] * s, c[2] * s}
}

// yaml serializes the material, referencing each texture property's file by guids.
func (u *unityMat) yaml(guids map[string]string) []byte {
	var b strings.Builder
	b.WriteString("%YAML 1.1\n%TAG !u! tag:unity3d.com,2011:\n")
	if u.hdrpVersion {
		b.WriteString("--- !u!114 &-6800000000000000001\nMonoBehaviour:\n  m_ObjectHideFlags: 11\n  m_CorrespondingSourceObject: {fileID: 0}\n  m_PrefabInstance: {fileID: 0}\n  m_PrefabAsset: {fileID: 0}\n  m_GameObject: {fileID: 0}\n  m_Enabled: 1\n  m_EditorHideFlags: 0\n")
		fmt.Fprintf(&b, "  m_Script: {fileID: 11500000, guid: %s, type: 3}\n  m_Name: \n  m_EditorClassIdentifier: \n  version: %d\n  hdPluginSubTargetMaterialVersions:\n    m_Keys: []\n    m_Values: \n", unityHDRPAssetVer, unityHDRPMigrations)
	}
	b.WriteString("--- !u!21 &2100000\nMaterial:\n  serializedVersion: 8\n  m_ObjectHideFlags: 0\n  m_CorrespondingSourceObject: {fileID: 0}\n  m_PrefabInstance: {fileID: 0}\n  m_PrefabAsset: {fileID: 0}\n")
	fmt.Fprintf(&b, "  m_Name: %s\n  m_Shader: {fileID: %d, guid: %s, type: 3}\n  m_Parent: {fileID: 0}\n  m_ModifiedSerializedProperties: 0\n", unityYAMLString(u.name), u.shaderFileID, u.shader)
	kws := slices.Clone(u.keywords)
	slices.Sort(kws)
	kws = slices.Compact(kws)
	if len(kws) == 0 {
		b.WriteString("  m_ValidKeywords: []\n")
	} else {
		b.WriteString("  m_ValidKeywords:\n")
		for _, k := range kws {
			fmt.Fprintf(&b, "  - %s\n", k)
		}
	}
	fmt.Fprintf(&b, "  m_InvalidKeywords: []\n  m_LightmapFlags: %d\n  m_EnableInstancingVariants: 0\n  m_DoubleSidedGI: %d\n  m_CustomRenderQueue: %d\n", u.lightmapFlags, int(b2f(u.doubleSidedGI)), u.queue)
	if u.renderType == "" {
		b.WriteString("  stringTagMap: {}\n")
	} else {
		fmt.Fprintf(&b, "  stringTagMap:\n    RenderType: %s\n", u.renderType)
	}
	if len(u.disabledPasses) == 0 {
		b.WriteString("  disabledShaderPasses: []\n")
	} else {
		b.WriteString("  disabledShaderPasses:\n")
		for _, p := range u.disabledPasses {
			fmt.Fprintf(&b, "  - %s\n", p)
		}
	}
	b.WriteString("  m_LockedProperties: \n  m_SavedProperties:\n    serializedVersion: 3\n")
	unityListKey(&b, "m_TexEnvs", len(u.texs))
	for _, p := range authorglb.SortedKeys(u.texs) {
		fmt.Fprintf(&b, "    - %s:\n        m_Texture: {fileID: 2800000, guid: %s, type: 3}\n        m_Scale: {x: 1, y: 1}\n        m_Offset: {x: 0, y: 0}\n", p, guids[p])
	}
	b.WriteString("    m_Ints: []\n")
	unityListKey(&b, "m_Floats", len(u.floats))
	for _, p := range authorglb.SortedKeys(u.floats) {
		fmt.Fprintf(&b, "    - %s: %s\n", p, matxFloat(u.floats[p]))
	}
	unityListKey(&b, "m_Colors", len(u.colors))
	for _, p := range authorglb.SortedKeys(u.colors) {
		c := u.colors[p]
		fmt.Fprintf(&b, "    - %s: {r: %s, g: %s, b: %s, a: %s}\n", p, matxFloat(c[0]), matxFloat(c[1]), matxFloat(c[2]), matxFloat(c[3]))
	}
	b.WriteString("  m_BuildTextureStacks: []\n  m_AllowLocking: 1\n")
	return []byte(b.String())
}

// unityListKey writes the key of an m_SavedProperties list, with the empty list inline as Unity writes it: a flow [] on the line below the key is not valid YAML.
func unityListKey(b *strings.Builder, key string, n int) {
	if n == 0 {
		fmt.Fprintf(b, "    %s: []\n", key)
		return
	}
	fmt.Fprintf(b, "    %s:\n", key)
}

// unityYAMLString quotes a name that plain YAML would misread.
func unityYAMLString(s string) string {
	if s == "" || strings.ContainsAny(s, ":#{}[],&*!|>'\"%@`\n") || strings.TrimSpace(s) != s {
		return authorglb.TexJSONString(s)
	}
	return s
}
