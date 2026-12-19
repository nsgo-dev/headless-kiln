package authornormal

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// ---- Character shading ----
//
// A material's shading role (skin, eye or hair) moves it from the engine's standard lit model onto the one each engine has for that surface. Verified against Unity-Technologies/Graphics (master, December 2026): HDRP Lit's _MaterialID (0 is subsurface scattering), _SubsurfaceMask, _TransmissionEnable, _DiffusionProfileHash and _DiffusionProfileAsset (Runtime/Material/Lit/Lit.shader), the keywords LitAPI.cs derives from them, the stencil values BaseLitAPI.ComputeStencilProperties gives a split-lighting material that receives SSR, the diffusion profile asset (Runtime/Material/DiffusionProfile/DiffusionProfileSettings.cs and its Migration.cs at version 2, the layout of Runtime/RenderPipelineResources/SkinDiffusionProfile.asset), its hash (DiffusionProfileHashTable.GetDiffusionProfileHash) and its guid packed into a Vector4 (HDUtils.ConvertGUIDToVector4); and the Eye and Hair Shader Graphs HDRP ships in Runtime/RenderPipelineResources/ShaderGraph (shader names HDRP/Eye and HDRP/Hair, their .meta guids, the reference names of their properties, Hair's Specular Shift wired straight to SpecularShift, which ShiftTangent in core's BSDF.hlsl adds to the tangent as normalize(T + N * shift)). Godot's subsurf_scatter_*, anisotropy, transparency and alpha_antialiasing_mode properties are verified in scene/resources/material.cpp of Godot 4.3. Not verified, since Unreal's source is not public: the Python names of MaterialInstanceBasePropertyOverrides (override_shading_model, shading_model), MaterialInstance's override_subsurface_profile and subsurface_profile, the MaterialShadingModel members, SubsurfaceProfileFactory and the SubsurfaceProfileStruct fields, which the script sets one by one and reports when one is missing.

// Character shading roles of MaterialExportOptions.ShadingMap and extras.kiln_shading.
const (
	ShadingSkin = "skin"
	ShadingEye  = "eye"
	ShadingHair = "hair"
	// ShadingNone keeps a material on the standard lit model whatever its name or tag says.
	ShadingNone = "none"
)

// ShadingRoles lists the character shading roles.
var ShadingRoles = []string{ShadingSkin, ShadingEye, ShadingHair}

// ShadingExtrasKey is the material extras key that carries a material's character shading role in the glTF.
const ShadingExtrasKey = "kiln_shading"

// Where a material's shading role comes from.
const (
	ShadingFromMap       = "map"
	ShadingFromExtras    = "extras"
	ShadingFromName      = "name"
	ShadingFromExtension = "extension"
)

// CharacterShading holds the parameters of a character shading role that a glTF material has no field for.
type CharacterShading struct {
	Role string `json:"role"`
	// ScatterRadiusMM is the mean free path of light under the surface per red, green and blue channel, in millimetres.
	ScatterRadiusMM [3]float64 `json:"scatterRadiusMM,omitzero"`
	// CorneaIOR and CorneaRoughness describe the eye's clear outer layer.
	CorneaIOR       float64 `json:"corneaIOR,omitzero"`
	CorneaRoughness float64 `json:"corneaRoughness,omitzero"`
	// SpecularShiftDeg and SecondaryShiftDeg tilt hair's primary (reflected) and secondary (internally reflected, hair-coloured) highlights along the strand, in degrees.
	SpecularShiftDeg  float64 `json:"specularShiftDeg,omitzero"`
	SecondaryShiftDeg float64 `json:"secondaryShiftDeg,omitzero"`
	// Anisotropy stretches hair's highlight along the strand, from 0 to 1.
	Anisotropy float64 `json:"anisotropy,omitzero"`
}

// DefaultCharacterShading is the role's parameters. Skin's mean free path is 1/σtr of Jensen et al. 2001 (A Practical Model for Subsurface Light Transport), skin1: σa = (0.032, 0.17, 0.48) and σs' = (0.74, 0.88, 1.01) per mm. The cornea's index is Gullstrand's 1.376. Hair's shifts are Marschner et al. 2003's longitudinal shifts for a cuticle tilt of -2.5°: -5° for the primary highlight and 7.5° for the secondary.
func DefaultCharacterShading(role string) CharacterShading {
	switch role {
	case ShadingSkin:
		return CharacterShading{Role: role, ScatterRadiusMM: [3]float64{3.67, 1.37, 0.68}}
	case ShadingEye:
		return CharacterShading{Role: role, CorneaIOR: 1.376, CorneaRoughness: 0.02}
	case ShadingHair:
		return CharacterShading{Role: role, SpecularShiftDeg: -5, SecondaryShiftDeg: 7.5, Anisotropy: 0.8}
	}
	return CharacterShading{}
}

// ShadingMapRule assigns a shading role, or ShadingNone, to the materials whose names match a glob.
type ShadingMapRule struct {
	Glob string `json:"glob"`
	Role string `json:"role"`
}

// ParseShadingMap parses glob=role pairs separated by commas, such as 'Body*=skin,Eye*=eye,Lash*=hair,Teeth=none'. Globs follow path.Match and ignore case; the first that matches a material wins.
func ParseShadingMap(s string) ([]ShadingMapRule, error) {
	var out []ShadingMapRule
	for part := range strings.SplitSeq(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		glob, role, ok := strings.Cut(part, "=")
		glob, role = strings.TrimSpace(glob), strings.ToLower(strings.TrimSpace(role))
		if !ok || glob == "" || role == "" {
			return nil, fmt.Errorf("%q: want glob=role", part)
		}
		if !slices.Contains(ShadingRoles, role) && role != ShadingNone {
			return nil, fmt.Errorf("%q: role must be one of %s or %s", part, strings.Join(ShadingRoles, ", "), ShadingNone)
		}
		if _, err := path.Match(strings.ToLower(glob), ""); err != nil {
			return nil, fmt.Errorf("%q: %w", glob, err)
		}
		out = append(out, ShadingMapRule{Glob: glob, Role: role})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no glob=role pairs in %q", s)
	}
	return out, nil
}

// shadingKeywords are the material name words that name a role; hair is checked before eye, so Eye_Lash is hair.
var shadingKeywords = []struct {
	role  string
	words []string
}{
	{ShadingHair, []string{"hair", "hairs", "fur", "eyebrow", "eyebrows", "brow", "brows", "eyelash", "eyelashes", "lash", "lashes", "beard", "mustache", "moustache", "sideburns"}},
	{ShadingEye, []string{"eye", "eyes", "eyeball", "eyeballs", "iris", "cornea", "pupil", "sclera"}},
	{ShadingSkin, []string{"skin", "flesh"}},
}

// shadingWords are the lower-case letter runs of a material name's words, so Skin.001 and Eye2 read as skin and eye.
func shadingWords(name string) []string {
	var out []string
	for _, w := range authorglb.NameWords(name) {
		out = append(out, strings.FieldsFunc(strings.ToLower(w), func(r rune) bool { return !unicode.IsLetter(r) })...)
	}
	return out
}

// matxShading is the character shading of one material: its role, where it comes from and its parameters with the material's own data applied.
type matxShading struct {
	role, from, evidence string
	params               CharacterShading
	// weight and color are the subsurface weight and linear scatter colour; ior is the skin's specular index, skin's 1.4 unless the material has KHR_materials_ior.
	weight, ior float64
	color       [3]float64
}

// matxDiffuseTransmission is a material's KHR_materials_diffuse_transmission.
type matxDiffuseTransmission struct {
	factor float64
	color  [3]float64
	tex    bool
}

// assignShading picks material m's role: a map glob first, then extras.kiln_shading, a role word in the name and, for skin, diffuse transmission through a volume.
func (x *matxExport) assignShading(m *matxMaterial, extras json.RawMessage, dt *matxDiffuseTransmission) *matxShading {
	role, from, evidence := "", "", ""
	lower := strings.ToLower(m.name)
	for _, r := range x.shadingMap {
		if ok, _ := path.Match(strings.ToLower(r.Glob), lower); ok {
			role, from, evidence = r.Role, ShadingFromMap, r.Glob
			break
		}
	}
	if from == "" {
		var ex map[string]json.RawMessage
		if json.Unmarshal(extras, &ex) == nil {
			if tag := strings.ToLower(strings.TrimSpace(authorglb.RawString(ex, ShadingExtrasKey))); tag != "" {
				if slices.Contains(ShadingRoles, tag) || tag == ShadingNone {
					role, from, evidence = tag, ShadingFromExtras, "extras."+ShadingExtrasKey
				} else {
					x.note("%s: extras.%s %q is not one of %s or %s, so it is ignored", m.name, ShadingExtrasKey, tag, strings.Join(ShadingRoles, ", "), ShadingNone)
				}
			}
		}
	}
	if from == "" {
		words := shadingWords(m.name)
	roles:
		for _, k := range shadingKeywords {
			for _, w := range words {
				if slices.Contains(k.words, w) {
					role, from, evidence = k.role, ShadingFromName, w
					break roles
				}
			}
		}
	}
	if from == "" && dt != nil && dt.factor > 0 && m.volume && m.thickness > 0 && !m.transmission && m.metallic < 0.5 {
		role, from, evidence = ShadingSkin, ShadingFromExtension, "KHR_materials_diffuse_transmission, KHR_materials_volume"
	}
	if role == "" || role == ShadingNone || m.unlit {
		return nil
	}
	s := &matxShading{role: role, from: from, evidence: evidence, params: DefaultCharacterShading(role), weight: 1, color: [3]float64(m.baseColor[:3])}
	switch role {
	case ShadingSkin:
		s.ior = 1.4
		if m.hasIOR {
			s.ior = max(1, min(2, m.ior))
		}
		if dt != nil {
			s.weight, s.color = dt.factor, dt.color
			if dt.tex {
				x.note("%s: the diffuse transmission textures are not mapped; the subsurface weight and colour are the factors", m.name)
			}
		}
		// A volume's attenuation colour after attenuationDistance gives each channel's extinction, σ = -ln(c) / d, and so its mean free path.
		if d, c := m.attDistance, m.attColor; m.volume && d > 0 && !math.IsInf(d, 0) && c[0] < 1 && c[1] < 1 && c[2] < 1 {
			for i := range 3 {
				s.params.ScatterRadiusMM[i] = d / -math.Log(max(c[i], 1e-4)) * 1000
			}
		}
	case ShadingEye:
		if m.hasIOR {
			s.params.CorneaIOR = m.ior
		}
		if m.clearcoat {
			s.params.CorneaRoughness = m.ccRough
		}
	}
	return s
}

// shadingProfileKey identifies a skin material's subsurface profile, so materials that scatter alike share one asset.
func (s *matxShading) profileKey() string {
	return fmt.Sprint(s.params.ScatterRadiusMM, s.color, s.ior)
}

// scatterShape is the mean free path divided by its widest channel, and that widest channel.
func (s *matxShading) scatterShape() ([3]float64, float64) {
	r := s.params.ScatterRadiusMM
	k := max(r[0], r[1], r[2])
	if k <= 0 {
		return [3]float64{1, 1, 1}, 0
	}
	return [3]float64{r[0] / k, r[1] / k, r[2] / k}, k
}

// ---- HDRP ----

const (
	unityShaderGraphFileID = -6465566751694194690
	unityHDRPEyeGraph      = "bcebc9ce27c38914ab465c3189313b56"
	unityHDRPHairGraph     = "384d88ff5b296a44b89f1fb2d4442c01"
	unityHDRPDiffusion     = "b2686e09ec7aef44bad2843e4416f057"
	// HDRP's StencilUsage bits.
	hdrpStencilDeferred   = 1 << 1
	hdrpStencilSSS        = 1 << 2
	hdrpStencilReflection = 1 << 3
	hdrpStencilMotion     = 1 << 5
)

// hdrpSkin turns the HDRP Lit material u of skin m into a subsurface-scattering one with its diffusion profile.
func (x *matxExport) hdrpSkin(u *unityMat, m *matxMaterial) error {
	if m.mode == "blend" || m.transmission {
		x.note("%s: HDRP scatters light under opaque surfaces only, so the transparent skin is exported as standard Lit", m.name)
		return nil
	}
	guid, err := x.hdrpDiffusionProfile(m)
	if err != nil {
		return err
	}
	u.floats["_MaterialID"] = 0
	u.floats["_SubsurfaceMask"] = m.shading.weight
	u.floats["_TransmissionEnable"] = 1
	u.floats["_DiffusionProfileHash"] = float64(math.Float32frombits(unityDiffusionHash(guid)))
	u.colors["_DiffusionProfileAsset"] = unityGUIDVector(guid)
	u.keyword("_MATERIAL_FEATURE_SUBSURFACE_SCATTERING", true)
	u.keyword("_MATERIAL_FEATURE_TRANSMISSION", true)
	// BaseLitAPI.SetupStencil for a split-lighting (subsurface) material that receives SSR.
	u.floats["_StencilRef"], u.floats["_StencilWriteMask"] = hdrpStencilSSS, hdrpStencilDeferred|hdrpStencilSSS
	u.floats["_StencilRefGBuffer"] = hdrpStencilDeferred | hdrpStencilSSS | hdrpStencilReflection
	u.floats["_StencilWriteMaskGBuffer"] = hdrpStencilDeferred | hdrpStencilSSS | hdrpStencilReflection
	u.floats["_StencilRefDepth"], u.floats["_StencilWriteMaskDepth"] = hdrpStencilReflection, hdrpStencilReflection
	u.floats["_StencilRefMV"], u.floats["_StencilWriteMaskMV"] = hdrpStencilMotion|hdrpStencilReflection, hdrpStencilMotion|hdrpStencilReflection
	return nil
}

// hdrpDiffusionProfile writes the diffusion profile asset of skin m, shared with the materials that scatter alike, and returns its guid.
func (x *matxExport) hdrpDiffusionProfile(m *matxMaterial) (string, error) {
	ior := m.shading.ior
	key := m.shading.profileKey()
	if guid, ok := x.profiles[key]; ok {
		return guid, nil
	}
	name := m.stem + "_diffusion"
	file := filepath.Join(x.outDir, MatExportUnityHDRP, name+".asset")
	guid, err := unityAssetGUID(file+".meta", "kiln-diffusion\x00"+name)
	if err != nil {
		return "", err
	}
	shape, mm := m.shading.scatterShape()
	thickness := 5.0
	if m.volume && m.thickness > 0 {
		thickness = m.thickness * 1000
	}
	c := m.shading.color
	var b strings.Builder
	b.WriteString("%YAML 1.1\n%TAG !u! tag:unity3d.com,2011:\n--- !u!114 &11400000\nMonoBehaviour:\n  m_ObjectHideFlags: 0\n  m_CorrespondingSourceObject: {fileID: 0}\n  m_PrefabInstance: {fileID: 0}\n  m_PrefabAsset: {fileID: 0}\n  m_GameObject: {fileID: 0}\n  m_Enabled: 1\n  m_EditorHideFlags: 0\n")
	fmt.Fprintf(&b, "  m_Script: {fileID: 11500000, guid: %s, type: 3}\n  m_Name: %s\n  m_EditorClassIdentifier: \n  profile:\n", unityHDRPDiffusion, unityYAMLString(name))
	fmt.Fprintf(&b, "    scatteringDistance: {r: %s, g: %s, b: %s, a: 1}\n    scatteringDistanceMultiplier: %s\n", matxFloat(shape[0]), matxFloat(shape[1]), matxFloat(shape[2]), matxFloat(mm))
	fmt.Fprintf(&b, "    transmissionTint: {r: %s, g: %s, b: %s, a: 1}\n    texturingMode: 0\n    smoothnessMultipliers: {x: 1, y: 1}\n    lobeMix: 0.5\n    diffuseShadingPower: 1\n    borderAttenuationColor: {r: 0, g: 0, b: 0, a: 1}\n", matxFloat(c[0]), matxFloat(c[1]), matxFloat(c[2]))
	fmt.Fprintf(&b, "    transmissionMode: 0\n    thicknessRemap: {x: 0, y: %s}\n    worldScale: 1\n    ior: %s\n    hash: %d\n  m_Version: 2\n", matxFloat(thickness), matxFloat(ior), unityDiffusionHash(guid))
	if err := mediaexr.WriteFile(file, []byte(b.String())); err != nil {
		return "", err
	}
	meta := fmt.Appendf(nil, "fileFormatVersion: 2\nguid: %s\nNativeFormatImporter:\n  externalObjects: {}\n  mainObjectFileID: 11400000\n  userData: \n  assetBundleName: \n  assetBundleVariant: \n", guid)
	if err := mediaexr.WriteFile(file+".meta", meta); err != nil {
		return "", err
	}
	x.written = append(x.written, file, file+".meta")
	x.profiles[key] = guid
	x.note("HDRP draws a diffusion profile only once it is in the Diffusion Profile List of the HDRP Global Settings or of a Diffusion Profile Override volume; add %s", x.rel(file))
	return guid, nil
}

// hdrpShaderGraph maps eye or hair m onto the Eye or Hair Shader Graph HDRP ships; u already has the surface settings.
func (x *matxExport) hdrpShaderGraph(u *unityMat, m *matxMaterial, base string, baseColor [4]float64) (*unityMat, error) {
	u.shaderFileID = unityShaderGraphFileID
	normal, err := x.imageSettings(m.normalTex)
	if err != nil {
		return nil, err
	}
	p := m.shading.params
	switch m.shading.role {
	case ShadingEye:
		u.shaderName, u.shader = "HDRP/Eye", unityHDRPEyeGraph
		if base != "" {
			u.texs["Texture2D_5F873FC1"] = base // Sclera Texture
			u.texs["Texture2D_D8BF6575"] = base // Iris Texture
		}
		if normal != "" {
			u.texs["Texture2D_B9F5688C"] = normal // Sclera Normal
		}
		u.floats["Vector1_70564D59"] = m.normalScale         // Sclera Normal Strength
		u.floats["Vector1_F084AE9E"] = 1 - m.roughness       // Sclera Smoothness
		u.floats["Vector1_8F0D1174"] = 1 - p.CorneaRoughness // Cornea Smoothness
		x.note("%s: HDRP's Eye graph projects the iris texture from the eye's object space, scaled by Mesh Scale, and refracts at its own cornea index; the base color texture is bound as both sclera and iris", m.name)
	case ShadingHair:
		u.shaderName, u.shader = "HDRP/Hair", unityHDRPHairGraph
		if base != "" {
			u.texs["_BaseColorMap"] = base
		}
		if normal != "" {
			u.texs["_NormalMap"] = normal
		}
		u.colors["_BaseColor"] = baseColor
		u.floats["_NormalScale"] = m.normalScale
		u.floats["_SmoothnessMin"], u.floats["_SmoothnessMax"] = 1-m.roughness, 1-m.roughness
		u.floats["_SpecularShift"] = math.Tan(p.SpecularShiftDeg * math.Pi / 180)
		u.floats["_SecondarySpecularShift"] = math.Tan(p.SecondaryShiftDeg * math.Pi / 180)
		u.floats["_AlphaClipThreshold"] = 0
		if m.mode == "mask" {
			u.floats["_AlphaClipThreshold"] = m.cutoff
		}
		if m.occTex != nil {
			x.note("%s: HDRP's Hair graph reads occlusion from its own AO map layout, so the occlusion texture is not bound", m.name)
		}
	}
	if m.mrTex != nil || m.emits() {
		x.note("%s: HDRP's %s graph has no metallic-roughness or emissive input; the roughness factor alone is mapped", m.name, u.shaderName)
	}
	return u, nil
}

// unityDiffusionHash is the hash HDRP gives the diffusion profile asset with guid, as DiffusionProfileHashTable.GetDiffusionProfileHash computes it: Mono's string hash of the guid with the exponent of a float in [2, 4).
func unityDiffusionHash(guid string) uint32 {
	h1, h2 := int32(5381), int32(5381)
	for i := 0; i < len(guid); i += 2 {
		h1 = (h1<<5 + h1) ^ int32(guid[i])
		if i+1 >= len(guid) {
			break
		}
		h2 = (h2<<5 + h2) ^ int32(guid[i+1])
	}
	return 0b10000000<<23 | uint32(h1+h2*1566083941)&0x7FFFFF
}

// unityGUIDVector is the guid as HDUtils.ConvertGUIDToVector4 stores it: its 16 bytes read as four little-endian floats.
func unityGUIDVector(guid string) [4]float64 {
	b, _ := hex.DecodeString(guid)
	var v [4]float64
	for i := range 4 {
		v[i] = float64(math.Float32frombits(uint32(b[i*4]) | uint32(b[i*4+1])<<8 | uint32(b[i*4+2])<<16 | uint32(b[i*4+3])<<24))
	}
	return v
}

// unityAssetGUID keeps the guid of an existing .meta, which references to the asset go by, or derives one from seed.
func unityAssetGUID(meta, seed string) (string, error) {
	old, err := os.ReadFile(meta)
	if err == nil {
		if m := authorglb.InternalUnityGUID.FindSubmatch(old); m != nil {
			return strings.ToLower(string(m[1])), nil
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	sum := md5.Sum([]byte(seed))
	return hex.EncodeToString(sum[:]), nil
}

// ---- Godot ----

// godotShading adds the StandardMaterial3D settings of m's role.
func (x *matxExport) godotShading(m *matxMaterial, set func(k, v string)) {
	p := m.shading.params
	switch m.shading.role {
	case ShadingSkin:
		set("subsurf_scatter_enabled", "true")
		set("subsurf_scatter_strength", matxFloat(m.shading.weight))
		set("subsurf_scatter_skin_mode", "true")
		set("subsurf_scatter_transmittance_enabled", "true")
		set("subsurf_scatter_transmittance_color", godotColor(srgbColor(m.shading.color, 1)))
		if m.volume && m.thickness > 0 {
			set("subsurf_scatter_transmittance_depth", matxFloat(m.thickness))
		}
		x.note("%s: Godot scatters every material by one radius, the project's rendering/environment/subsurface_scattering/subsurface_scattering_scale; set it near %s m for skin", m.name, matxFloat(max(p.ScatterRadiusMM[0], p.ScatterRadiusMM[1], p.ScatterRadiusMM[2])/1000))
	case ShadingEye:
		if !m.clearcoat {
			set("clearcoat_enabled", "true")
			set("clearcoat", "1")
			set("clearcoat_roughness", matxFloat(p.CorneaRoughness))
		}
		x.note("%s: Godot has no eye model; the cornea is a clear coat over the sclera and iris", m.name)
	case ShadingHair:
		set("anisotropy_enabled", "true")
		set("anisotropy", matxFloat(p.Anisotropy))
		if m.mode == "mask" {
			set("alpha_antialiasing_mode", "2")
		}
		x.note("%s: Godot's anisotropy follows the mesh tangents, so hair cards need tangents along the strands; it has no highlight shift", m.name)
	}
}

// ---- Unreal ----

// unrealShading is the shading model override, and for skin the subsurface profile, of one material instance.
type unrealShading struct {
	instance, model, profile string
}

// unrealShadingModels are the MaterialShadingModel members of the roles.
var unrealShadingModels = map[string]string{ShadingSkin: "MSM_SUBSURFACE_PROFILE", ShadingEye: "MSM_EYE", ShadingHair: "MSM_HAIR"}

// unrealProfile is a Subsurface Profile asset the script creates: its name and SubsurfaceProfileStruct fields.
type unrealProfile struct {
	name     string
	settings []string
}

// unrealShading records the shading override of m's instance, and the subsurface profile it uses, shared with the materials that scatter alike.
func (x *matxExport) unrealShading(m *matxMaterial, profiles *[]unrealProfile, byKey map[string]string) unrealShading {
	s := unrealShading{instance: "MI_" + m.stem, model: unrealShadingModels[m.shading.role]}
	switch m.shading.role {
	case ShadingSkin:
		key := m.shading.profileKey()
		if name, ok := byKey[key]; ok {
			s.profile = name
			break
		}
		shape, mm := m.shading.scatterShape()
		c := m.shading.color
		color := func(v [3]float64) string {
			return fmt.Sprintf("unreal.LinearColor(%s, %s, %s, 1)", matxFloat(v[0]), matxFloat(v[1]), matxFloat(v[2]))
		}
		// Burley's mean free path mode: the distance in centimetres, Unreal's world unit, and its per-channel shape.
		p := unrealProfile{name: "SP_" + m.stem, settings: []string{
			`"enable_burley": True`, `"enable_mean_free_path": True`,
			`"surface_albedo": ` + color(c), `"mean_free_path_color": ` + color(shape),
			`"mean_free_path_distance": ` + matxFloat(mm/10), `"world_unit_scale": 1`, `"ior": ` + matxFloat(m.shading.ior),
		}}
		*profiles = append(*profiles, p)
		byKey[key] = p.name
		s.profile = p.name
	case ShadingEye:
		x.note("%s: Unreal's Eye shading model reads the iris mask, iris distance and iris normal from custom data the glTF parent material does not connect; build an eye material from them for a refracting iris", m.name)
	case ShadingHair:
		x.note("%s: Unreal's Hair shading model reads Metallic as scatter and the tangent from the material; the glTF parent connects neither", m.name)
	}
	return s
}

// unrealShadingScript is the script section that creates the subsurface profiles and overrides the shading models, or "" when no material has a role.
func unrealShadingScript(shadings []unrealShading, profiles []unrealProfile) string {
	if len(shadings) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n# subsurface profile asset name: SubsurfaceProfileStruct fields\nPROFILES = {\n")
	for _, p := range profiles {
		fmt.Fprintf(&b, "    %s: {%s},\n", authorglb.TexJSONString(p.name), strings.Join(p.settings, ", "))
	}
	b.WriteString("}\n\n# material instance: shading model, subsurface profile or None\nSHADING = [\n")
	for _, s := range shadings {
		profile := "None"
		if s.profile != "" {
			profile = authorglb.TexJSONString(s.profile)
		}
		fmt.Fprintf(&b, "    (%s, unreal.MaterialShadingModel.%s, %s),\n", authorglb.TexJSONString(s.instance), s.model, profile)
	}
	b.WriteString(`]


def set_fields(struct, fields, what):
    # Field names differ between engine versions; a missing one is reported, not fatal.
    for name, value in fields.items():
        try:
            struct.set_editor_property(name, value)
        except Exception as error:
            unreal.log_warning("kiln: %s has no %s (%s)" % (what, name, error))


def create_profiles():
    tools = unreal.AssetToolsHelpers.get_asset_tools()
    profiles = {}
    for name, fields in PROFILES.items():
        path = DEST + "/" + name
        if unreal.EditorAssetLibrary.does_asset_exist(path):
            profile = unreal.EditorAssetLibrary.load_asset(path)
        else:
            profile = tools.create_asset(name, DEST, unreal.SubsurfaceProfile, unreal.SubsurfaceProfileFactory())
        settings = profile.get_editor_property("settings")
        set_fields(settings, fields, name)
        profile.set_editor_property("settings", settings)
        unreal.EditorAssetLibrary.save_loaded_asset(profile)
        profiles[name] = profile
    return profiles


def apply_shading(profiles):
    for name, model, profile in SHADING:
        mi = unreal.EditorAssetLibrary.load_asset(DEST + "/" + name)
        overrides = mi.get_editor_property("base_property_overrides")
        overrides.set_editor_property("override_shading_model", True)
        overrides.set_editor_property("shading_model", model)
        mi.set_editor_property("base_property_overrides", overrides)
        if profile is not None:
            mi.set_editor_property("override_subsurface_profile", True)
            mi.set_editor_property("subsurface_profile", profiles[profile])
        unreal.MaterialEditingLibrary.update_material_instance(mi)
        unreal.EditorAssetLibrary.save_loaded_asset(mi)
    unreal.log("kiln: set the shading model of %d material instance(s)" % len(SHADING))
`)
	return b.String()
}

// TagShadingGLB returns glb with extras.kiln_shading set to role on the materials named in names, keeping their other extras; material -export reads the tag.
func TagShadingGLB(glb []byte, names []string, role string) ([]byte, error) {
	c, err := authorglb.GtexUnpackGLB(glb)
	if err != nil {
		return nil, err
	}
	mats, err := authorglb.GtexParseObjectArray(c.Doc, "materials")
	if err != nil {
		return nil, fmt.Errorf("materials: %w", err)
	}
	for i, m := range mats {
		if !slices.Contains(names, authorglb.RawString(m, "name")) {
			continue
		}
		if err := authorglb.SetExtrasString(m, ShadingExtrasKey, role); err != nil {
			return nil, fmt.Errorf("material %d: %w", i, err)
		}
	}
	raw, err := json.Marshal(mats)
	if err != nil {
		return nil, err
	}
	c.Doc["materials"] = raw
	return authorglb.GtexPackGLB(c)
}
