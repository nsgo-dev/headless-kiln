package authornormal

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// ---- Godot ----
//
// Property names and enum values are verified in Godot 4.3's scene/resources/material.cpp: albedo_color, albedo_texture, metallic, metallic_texture, metallic_texture_channel and roughness_texture_channel (Red, Green, Blue, Alpha, Gray), roughness, roughness_texture, normal_enabled, normal_scale, normal_texture, ao_enabled, ao_texture, ao_texture_channel, emission_enabled, emission, emission_energy_multiplier, emission_operator (Add, Multiply), emission_texture, clearcoat_enabled, clearcoat, clearcoat_roughness, clearcoat_texture (mask from R and roughness from G, each times its factor), transparency (Disabled, Alpha, Alpha Scissor, ...), alpha_scissor_threshold, cull_mode (Back, Front, Disabled) and shading_mode (Unshaded, Per-Pixel, ...). The generated shader multiplies the metallic, roughness and clear coat textures by their factors, so the glTF textures need no packing besides the clear coat pair. The text resource format (format=3, ext_resource paths relative to the .tres, which the loader resolves against the resource's directory) is verified in scene/resources/resource_format_text.cpp; albedo and emission colors are sRGB, as Godot's own glTF importer converts them.

var godotChannels = []string{"red", "green", "blue", "alpha", "gray"}

// writeGodot writes a StandardMaterial3D .tres per material and the .import of every texture the materials reference.
func (x *matxExport) writeGodot() ([]MatExportAsset, error) {
	dir := filepath.Join(x.outDir, MatExportGodot)
	var assets []MatExportAsset
	for _, m := range x.materials {
		var (
			props    []string
			exts     []string
			bindings []MatExportBinding
			ids      = map[string]string{}
		)
		set := func(k, v string) { props = append(props, k+" = "+v) }
		ref := func(prop, file string, channel int) error {
			rel, err := filepath.Rel(dir, file)
			if err != nil {
				return err
			}
			id, ok := ids[file]
			if !ok {
				id = fmt.Sprintf("%d_%s", len(exts)+1, strings.TrimSuffix(prop, "_texture"))
				ids[file] = id
				exts = append(exts, fmt.Sprintf("[ext_resource type=\"Texture2D\" path=%s id=%s]", authorglb.TexJSONString(filepath.ToSlash(rel)), authorglb.TexJSONString(id)))
			}
			set(prop, fmt.Sprintf("ExtResource(%s)", authorglb.TexJSONString(id)))
			b := MatExportBinding{Property: prop, File: x.rel(file)}
			if channel >= 0 {
				b.Channel = godotChannels[channel]
				set(prop+"_channel", fmt.Sprint(channel))
			}
			bindings = append(bindings, b)
			return nil
		}
		image := func(prop string, t *matxTex, channel int) error {
			file, err := x.imageSettings(t)
			if err != nil || file == "" {
				return err
			}
			return ref(prop, file, channel)
		}
		set("resource_name", authorglb.TexJSONString(m.name))
		switch m.mode {
		case "blend":
			set("transparency", "1")
		case "mask":
			set("transparency", "2")
			set("alpha_scissor_threshold", matxFloat(m.cutoff))
		}
		hair := m.shading != nil && m.shading.role == ShadingHair
		if m.doubleSided || hair {
			// Hair cards are seen from both sides.
			set("cull_mode", "2")
		}
		if m.unlit {
			set("shading_mode", "0")
		}
		c := srgbColor([3]float64(m.baseColor[:3]), m.baseColor[3])
		set("albedo_color", godotColor(c))
		if err := image("albedo_texture", m.baseTex, -1); err != nil {
			return nil, err
		}
		if !m.unlit {
			set("metallic", matxFloat(m.metallic))
			if err := image("metallic_texture", m.mrTex, 2); err != nil {
				return nil, err
			}
			set("roughness", matxFloat(m.roughness))
			if err := image("roughness_texture", m.mrTex, 1); err != nil {
				return nil, err
			}
			if m.normalTex != nil {
				set("normal_enabled", "true")
				set("normal_scale", matxFloat(m.normalScale))
				if err := image("normal_texture", m.normalTex, -1); err != nil {
					return nil, err
				}
			}
			if m.occTex != nil {
				set("ao_enabled", "true")
				if err := image("ao_texture", m.occTex, 0); err != nil {
					return nil, err
				}
				if m.occStrength != 1 {
					x.note("%s: Godot has no occlusion strength; the occlusion texture applies in full", m.name)
				}
			}
			if m.emits() {
				set("emission_enabled", "true")
				set("emission", godotColor(srgbColor(m.emissive, 1)))
				set("emission_energy_multiplier", matxFloat(m.emissiveStrength))
				if m.emissiveTex != nil {
					set("emission_operator", "1")
					if err := image("emission_texture", m.emissiveTex, -1); err != nil {
						return nil, err
					}
				}
			}
			if m.clearcoat {
				set("clearcoat_enabled", "true")
				set("clearcoat", matxFloat(m.ccFactor))
				set("clearcoat_roughness", matxFloat(m.ccRough))
				if m.ccTex != nil || m.ccRoughTex != nil {
					p, err := x.Pack(m, "godot_clearcoat", []string{"clearcoatTexture", "clearcoatRoughnessTexture"}, [4]matxChannel{
						texOr(m.ccTex, "r", 1), texOr(m.ccRoughTex, "g", 1), {constant: 0}, {constant: 1},
					}, nil)
					if err != nil {
						return nil, err
					}
					if err := ref("clearcoat_texture", p, -1); err != nil {
						return nil, err
					}
				}
				if m.ccNormTex != nil {
					x.note("%s: Godot's StandardMaterial3D has no clear coat normal map", m.name)
				}
			}
			if m.transmission || m.volume {
				x.note("%s: Godot's StandardMaterial3D has no glTF transmission or volume; the material is exported without them", m.name)
			}
			if m.shading != nil {
				x.godotShading(m, set)
			}
		}
		var b strings.Builder
		loadSteps := ""
		if len(exts) > 0 {
			loadSteps = fmt.Sprintf("load_steps=%d ", len(exts)+1)
		}
		fmt.Fprintf(&b, "[gd_resource type=\"StandardMaterial3D\" %sformat=3]\n\n", loadSteps)
		for _, e := range exts {
			b.WriteString(e + "\n")
		}
		if len(exts) > 0 {
			b.WriteString("\n")
		}
		b.WriteString("[resource]\n")
		for _, p := range props {
			b.WriteString(p + "\n")
		}
		p := filepath.Join(dir, m.stem+".tres")
		if err := mediaexr.WriteFile(p, []byte(b.String())); err != nil {
			return nil, err
		}
		x.written = append(x.written, p)
		assets = append(assets, MatExportAsset{Target: MatExportGodot, File: x.rel(p), Shader: "StandardMaterial3D", Textures: bindings})
		for _, bd := range bindings {
			file := filepath.Join(x.outDir, filepath.FromSlash(bd.File))
			imp := file + ".import"
			if err := mediaexr.WriteFile(imp, authorglb.GodotTexImport(x.engineSettings(file, authorglb.TexEngineGodot), x.targets)); err != nil {
				return nil, err
			}
			x.written = append(x.written, imp)
		}
	}
	return assets, nil
}

func godotColor(c [4]float64) string {
	return fmt.Sprintf("Color(%s, %s, %s, %s)", matxFloat(c[0]), matxFloat(c[1]), matxFloat(c[2]), matxFloat(c[3]))
}

// ---- Unreal ----
//
// The parents are the material instances Unreal's Interchange glTF importer parents its own instances to, at the paths its Predefined glTF Material Library lists (Engine/Plugins/Interchange/Runtime/Config/BaseInterchange.ini, 5.4): /Interchange/gltf/MaterialInstances/MI_<Default|Unlit|ClearCoat|Transmission>[_<Opaque|Mask|Blend>][_DS], named as InterchangeGLTFMaterial.cpp's GetIdentifier names them (Transmission has no alpha mode). The parameter names (BaseColorTexture, BaseColorFactor, MetallicRoughnessTexture, MetallicFactor, RoughnessFactor, NormalTexture, NormalScale, OcclusionTexture, OcclusionStrength, EmissiveTexture, EmissiveFactor, EmissiveStrength, AlphaCutoff, IOR, ClearCoatTexture, ClearCoatFactor, ClearCoatRoughnessTexture, ClearCoatRoughnessFactor, ClearCoatNormalTexture, ClearCoatNormalScale, TransmissionTexture, TransmissionFactor and <Texture>_TexCoord) are verified in InterchangeGLTFMaterial.h and the importer's expected-parameter list in InterchangeglTFPipeline.cpp; those materials read glTF's metallic-roughness and occlusion channels as they are, so no texture is packed. The script uses AssetImportTask, AssetToolsHelpers, MaterialInstanceConstantFactoryNew, MaterialEditingLibrary (set_material_instance_parent and the set_material_instance_*_parameter_value functions) and EditorAssetLibrary from https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api (5.4).

const unrealParentDir = "/Interchange/gltf/MaterialInstances/"

// unrealParent names the glTF importer's parent instance for m.
func unrealParent(m *matxMaterial) string {
	model := "Default"
	switch {
	case m.unlit:
		model = "Unlit"
	case m.clearcoat:
		model = "ClearCoat"
	case m.transmission:
		model = "Transmission"
	}
	name := "MI_" + model
	if model != "Transmission" {
		name += "_" + strings.ToUpper(m.mode[:1]) + m.mode[1:]
	}
	if m.doubleSided {
		name += "_DS"
	}
	return unrealParentDir + name + "." + name
}

// writeUnreal writes one editor Python script that imports the textures and creates a Material Instance per material.
func (x *matxExport) writeUnreal(model string) ([]MatExportAsset, error) {
	dir := filepath.Join(x.outDir, MatExportUnreal)
	script := filepath.Join(dir, "import_materials.py")
	stem := authorglb.GtexSanitizeName(strings.TrimSuffix(filepath.Base(model), filepath.Ext(model)))
	var assets []MatExportAsset
	var mats strings.Builder
	files := map[string]bool{}
	var shadings []unrealShading
	var profiles []unrealProfile
	profileNames := map[string]string{}
	for _, m := range x.materials {
		var bindings []MatExportBinding
		var texs, scalars, vectors []string
		scalar := func(k string, v float64) {
			scalars = append(scalars, fmt.Sprintf("%s: %s", authorglb.TexJSONString(k), matxFloat(v)))
		}
		vector := func(k string, c [4]float64) {
			vectors = append(vectors, fmt.Sprintf("%s: (%s, %s, %s, %s)", authorglb.TexJSONString(k), matxFloat(c[0]), matxFloat(c[1]), matxFloat(c[2]), matxFloat(c[3])))
		}
		tex := func(param string, t *matxTex) error {
			file, err := x.imageSettings(t)
			if err != nil || file == "" {
				return err
			}
			files[file] = true
			bindings = append(bindings, MatExportBinding{Property: param, File: x.rel(file)})
			texs = append(texs, fmt.Sprintf("%s: %s", authorglb.TexJSONString(param), authorglb.TexJSONString(unrealAssetName(file))))
			if t.texCoord != 0 {
				scalar(param+"_TexCoord", float64(t.texCoord))
			}
			return nil
		}
		vector("BaseColorFactor", m.baseColor)
		if err := tex("BaseColorTexture", m.baseTex); err != nil {
			return nil, err
		}
		if m.mode == "mask" {
			scalar("AlphaCutoff", m.cutoff)
		}
		if !m.unlit {
			for _, p := range []struct {
				param string
				t     *matxTex
			}{{"MetallicRoughnessTexture", m.mrTex}, {"NormalTexture", m.normalTex}, {"OcclusionTexture", m.occTex}, {"EmissiveTexture", m.emissiveTex}, {"ClearCoatTexture", m.ccTex}, {"ClearCoatRoughnessTexture", m.ccRoughTex}, {"ClearCoatNormalTexture", m.ccNormTex}, {"TransmissionTexture", m.transTex}} {
				if err := tex(p.param, p.t); err != nil {
					return nil, err
				}
			}
			scalar("MetallicFactor", m.metallic)
			scalar("RoughnessFactor", m.roughness)
			scalar("NormalScale", m.normalScale)
			scalar("OcclusionStrength", m.occStrength)
			vector("EmissiveFactor", [4]float64{m.emissive[0], m.emissive[1], m.emissive[2], 1})
			scalar("EmissiveStrength", m.emissiveStrength)
			scalar("IOR", m.ior)
			if m.clearcoat {
				scalar("ClearCoatFactor", m.ccFactor)
				scalar("ClearCoatRoughnessFactor", m.ccRough)
			}
			if m.transmission {
				scalar("TransmissionFactor", m.transFactor)
			}
			if m.volume {
				x.note("%s: Unreal's glTF parent materials have no volume (thickness and attenuation)", m.name)
			}
			if m.shading != nil {
				shadings = append(shadings, x.unrealShading(m, &profiles, profileNames))
			}
		}
		parent := unrealParent(m)
		fmt.Fprintf(&mats, "    {\n        \"name\": %s,\n        \"parent\": %s,\n", authorglb.TexJSONString("MI_"+m.stem), authorglb.TexJSONString(parent))
		fmt.Fprintf(&mats, "        \"textures\": {%s},\n        \"scalars\": {%s},\n        \"vectors\": {%s},\n    },\n", strings.Join(texs, ", "), strings.Join(scalars, ", "), strings.Join(vectors, ", "))
		assets = append(assets, MatExportAsset{Target: MatExportUnreal, File: x.rel(script) + "#MI_" + m.stem, Shader: parent, Textures: bindings})
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Materials of %s, written by kiln material -export unreal.\n", filepath.Base(model))
	b.WriteString("# Run in the Unreal Editor (Tools > Execute Python Script) with the Interchange plugin enabled: it imports the textures beside this script into DEST and creates a Material Instance per material, parented to the glTF importer's material instances under /Interchange/gltf/MaterialInstances.\n")
	b.WriteString("# Left to do by hand: assigning the instances to the mesh's material slots, texture transforms (KHR_texture_transform) and glTF volume.\n")
	fmt.Fprintf(&b, "import os\n\nimport unreal\n\nHERE = os.path.dirname(os.path.abspath(__file__))\nDEST = %s\n\n", authorglb.TexJSONString("/Game/Kiln/"+stem))
	b.WriteString("# texture asset name: file relative to this script, sRGB, compression settings\nTEXTURES = {\n")
	for _, file := range authorglb.SortedKeys(files) {
		t := x.engineSettings(file, authorglb.TexEngineUnreal)
		rel, err := filepath.Rel(dir, file)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&b, "    %s: (%s, %s, unreal.TextureCompressionSettings.%s),\n", authorglb.TexJSONString(unrealAssetName(file)), authorglb.TexJSONString(filepath.ToSlash(rel)), map[bool]string{true: "True", false: "False"}[t.SRGB], authorglb.UnrealTexCompression(t, x.targets))
	}
	b.WriteString("}\n\nMATERIALS = [\n")
	b.WriteString(mats.String())
	b.WriteString("]\n")
	b.WriteString(unrealShadingScript(shadings, profiles))
	b.WriteString(`

def import_textures():
    tasks = []
    for name, (rel, _, _) in TEXTURES.items():
        task = unreal.AssetImportTask()
        task.filename = os.path.normpath(os.path.join(HERE, rel))
        task.destination_path = DEST + "/Textures"
        task.destination_name = name
        task.automated = True
        task.replace_existing = True
        task.save = False
        tasks.append(task)
    unreal.AssetToolsHelpers.get_asset_tools().import_asset_tasks(tasks)
    textures = {}
    for name, (_, srgb, compression) in TEXTURES.items():
        tex = unreal.EditorAssetLibrary.load_asset(DEST + "/Textures/" + name)
        if tex is None:
            raise RuntimeError("kiln: texture %s did not import" % name)
        tex.set_editor_property("srgb", srgb)
        tex.set_editor_property("compression_settings", compression)
        unreal.EditorAssetLibrary.save_loaded_asset(tex)
        textures[name] = tex
    return textures


def create_materials(textures):
    tools = unreal.AssetToolsHelpers.get_asset_tools()
    mel = unreal.MaterialEditingLibrary
    for spec in MATERIALS:
        parent = unreal.EditorAssetLibrary.load_asset(spec["parent"])
        if parent is None:
            raise RuntimeError("kiln: parent %s not found; enable the Interchange plugin" % spec["parent"])
        path = DEST + "/" + spec["name"]
        if unreal.EditorAssetLibrary.does_asset_exist(path):
            mi = unreal.EditorAssetLibrary.load_asset(path)
        else:
            mi = tools.create_asset(spec["name"], DEST, unreal.MaterialInstanceConstant, unreal.MaterialInstanceConstantFactoryNew())
        mel.set_material_instance_parent(mi, parent)
        for param, name in spec["textures"].items():
            mel.set_material_instance_texture_parameter_value(mi, param, textures[name])
        for param, value in spec["scalars"].items():
            mel.set_material_instance_scalar_parameter_value(mi, param, value)
        for param, (r, g, b, a) in spec["vectors"].items():
            mel.set_material_instance_vector_parameter_value(mi, param, unreal.LinearColor(r, g, b, a))
        mel.update_material_instance(mi)
        unreal.EditorAssetLibrary.save_loaded_asset(mi)
    unreal.log("kiln: created %d material instance(s) in %s" % (len(MATERIALS), DEST))


create_materials(import_textures())
`)
	if len(shadings) > 0 {
		b.WriteString("apply_shading(create_profiles())\n")
	}
	if err := mediaexr.WriteFile(script, []byte(b.String())); err != nil {
		return nil, err
	}
	x.written = append(x.written, script)
	return assets, nil
}

// unrealAssetName is the asset name a texture file imports as.
func unrealAssetName(file string) string {
	return "T_" + strings.TrimSuffix(filepath.Base(file), filepath.Ext(filepath.Base(file)))
}
