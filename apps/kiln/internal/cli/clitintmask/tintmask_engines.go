package clitintmask

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
)

// Every engine computes the same tint as scene.ApplyTintPalette, in linear light: the mask channels sum to at most 1, so the tint is white blended towards each channel's colour by its weight, multiplied into the tintable base.
//
// Unity: Shader Graph's Custom Function node in File mode calls <Name>_float or <Name>_half from an .hlsl file, and Color properties reach shaders in linear in the Linear colour space (docs.unity3d.com Custom-Function-Node and Material properties). Unreal: a Custom expression's Code is a function body over its named inputs; VectorParameter values are linear; the Python calls are those kiln material -export unreal uses, plus MaterialEditingLibrary.create_material_expression, connect_material_expressions and connect_material_property for the parent material. Godot 4: source_color uniforms decode sRGB, and .tres ext_resource paths resolve against the resource's directory.

// tintRoleParams are each engine's parameter names, per palette role, with the base and mask textures.
var tintRoleParams = map[string][6]string{
	"unity":  {"_TintBase", "_TintMask", "_TintPrimary", "_TintSecondary", "_TintAccent", "_TintDetail"},
	"unreal": {"TintBase", "TintMask", "TintPrimary", "TintSecondary", "TintAccent", "TintDetail"},
	"godot":  {"tint_base", "tint_mask", "tint_primary", "tint_secondary", "tint_accent", "tint_detail"},
	"nsgo":   {"tint_base", "tint_mask", "tint_primary", "tint_secondary", "tint_accent", "tint_detail"},
}

// tintParameters is the palette file's parameters table: per engine, base, mask and each role's parameter name.
func tintParameters() map[string]map[string]string {
	out := map[string]map[string]string{}
	for engine, p := range tintRoleParams {
		m := map[string]string{"base": p[0], "mask": p[1]}
		for k, role := range scenelighting.TintChannelRoles {
			m[role] = p[2+k]
		}
		out[engine] = m
	}
	return out
}

type tintFile struct{ name, text string }

// tintEngineFiles writes the Unity, Unreal, Godot and NSGo Game material files for the palettes into out, paths relative to it.
func tintEngineFiles(out, stem, maskFile, baseFile string, palettes []tintPreset) ([]tintFile, error) {
	godot, err := tintGodot(stem, maskFile, baseFile, palettes)
	if err != nil {
		return nil, err
	}
	unreal, err := tintUnreal(stem, maskFile, baseFile, palettes)
	if err != nil {
		return nil, err
	}
	nsgo, err := tintNSGo(out, stem, maskFile, baseFile, palettes)
	if err != nil {
		return nil, err
	}
	return append(append([]tintFile{{"unity/KilnTint.hlsl", tintUnityHLSL()}, unreal}, godot...), nsgo...), nil
}

func tintUnityHLSL() string {
	p := tintRoleParams["unity"]
	var b strings.Builder
	b.WriteString("// Kiln tint mask for a Shader Graph Custom Function node (Type File, Name KilnTint), written by kiln tintmask.\n")
	b.WriteString("// Wire Base from a Sample Texture 2D of " + p[0] + " (sRGB), Mask from one of " + p[1] + " (import with sRGB off, Type Default), and the four Color properties " + strings.Join(p[2:], ", ") + "; Out is the Base Color.\n")
	b.WriteString("//\n// Properties block for a hand-written shader:\n")
	fmt.Fprintf(&b, "//   %s (\"Tint Base\", 2D) = \"white\" {}\n//   %s (\"Tint Mask\", 2D) = \"black\" {}\n", p[0], p[1])
	for k, role := range scenelighting.TintChannelRoles {
		fmt.Fprintf(&b, "//   %s (\"Tint %s\", Color) = (1, 1, 1, 1)\n", p[2+k], strings.ToUpper(role[:1])+role[1:])
	}
	b.WriteString(`
#ifndef KILN_TINT_INCLUDED
#define KILN_TINT_INCLUDED

void KilnTint_float(float3 Base, float4 Mask, float3 Primary, float3 Secondary, float3 Accent, float3 Detail, out float3 Out)
{
    float s = saturate(Mask.r + Mask.g + Mask.b + Mask.a);
    Out = Base * ((1.0 - s).xxx + Mask.r * Primary + Mask.g * Secondary + Mask.b * Accent + Mask.a * Detail);
}

void KilnTint_half(half3 Base, half4 Mask, half3 Primary, half3 Secondary, half3 Accent, half3 Detail, out half3 Out)
{
    half s = saturate(Mask.r + Mask.g + Mask.b + Mask.a);
    Out = Base * ((1.0 - s).xxx + Mask.r * Primary + Mask.g * Secondary + Mask.b * Accent + Mask.a * Detail);
}

#endif
`)
	return b.String()
}

// tintUnrealCode is the Custom expression body, over inputs Base, Mask, Primary, Secondary, Accent and Detail.
const tintUnrealCode = "float s = saturate(Mask.r + Mask.g + Mask.b + Mask.a);\nreturn Base * ((1.0 - s).xxx + Mask.r * Primary + Mask.g * Secondary + Mask.b * Accent + Mask.a * Detail);"

func tintUnreal(stem, maskFile, baseFile string, palettes []tintPreset) (tintFile, error) {
	p := tintRoleParams["unreal"]
	q := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	var b strings.Builder
	fmt.Fprintf(&b, "# Tint mask materials of %s, written by kiln tintmask.\n", stem)
	b.WriteString("# Run in the Unreal Editor (Tools > Execute Python Script): it imports the tint base and mask beside this script into DEST, builds the parent material M_KilnTint (a Custom expression tinting " + p[0] + " by " + p[1] + " into Base Color) unless it exists, and creates a Material Instance per palette setting " + strings.Join(p[2:], ", ") + ".\n")
	b.WriteString("# Wire the rest of the surface (normal, roughness, metallic) in M_KilnTint by hand.\n")
	fmt.Fprintf(&b, "import os\n\nimport unreal\n\nHERE = os.path.dirname(os.path.abspath(__file__))\nDEST = %s\n", q("/Game/Kiln/"+stem))
	fmt.Fprintf(&b, "BASE = (%s, %s)\nMASK = (%s, %s)\nCODE = %s\n", q("T_"+strings.TrimSuffix(baseFile, ".png")), q("../"+baseFile), q("T_"+strings.TrimSuffix(maskFile, ".png")), q("../"+maskFile), q(tintUnrealCode))
	fmt.Fprintf(&b, "PARAMS = {%s: %s, %s: %s, %s: %s, %s: %s}\n", q("Primary"), q(p[2]), q("Secondary"), q(p[3]), q("Accent"), q(p[4]), q("Detail"), q(p[5]))
	b.WriteString("\n# material instance name: linear colour per vector parameter\nPALETTES = {\n")
	for _, pal := range palettes {
		lin, err := tintLinearPalette(pal)
		if err != nil {
			return tintFile{}, err
		}
		var vecs []string
		for k := range scenelighting.TintChannelNames {
			if _, ok := pal.Colors[scenelighting.TintChannelNames[k]]; ok {
				vecs = append(vecs, fmt.Sprintf("%s: (%.6g, %.6g, %.6g)", q(p[2+k]), lin[k][0], lin[k][1], lin[k][2]))
			}
		}
		fmt.Fprintf(&b, "    %s: {%s},\n", q("MI_"+stem+"_"+clicore.SanitizeFilePart(pal.Name)), strings.Join(vecs, ", "))
	}
	fmt.Fprintf(&b, "}\nBASE_PARAM, MASK_PARAM = %s, %s\n", q(p[0]), q(p[1]))
	b.WriteString(`

def import_texture(name, rel, srgb, compression):
    task = unreal.AssetImportTask()
    task.filename = os.path.normpath(os.path.join(HERE, rel))
    task.destination_path = DEST + "/Textures"
    task.destination_name = name
    task.automated = True
    task.replace_existing = True
    task.save = False
    unreal.AssetToolsHelpers.get_asset_tools().import_asset_tasks([task])
    tex = unreal.EditorAssetLibrary.load_asset(DEST + "/Textures/" + name)
    if tex is None:
        raise RuntimeError("kiln: texture %s did not import" % name)
    tex.set_editor_property("srgb", srgb)
    tex.set_editor_property("compression_settings", compression)
    unreal.EditorAssetLibrary.save_loaded_asset(tex)
    return tex


def ensure_parent(base, mask):
    path = DEST + "/M_KilnTint"
    if unreal.EditorAssetLibrary.does_asset_exist(path):
        return unreal.EditorAssetLibrary.load_asset(path)
    mel = unreal.MaterialEditingLibrary
    mat = unreal.AssetToolsHelpers.get_asset_tools().create_asset("M_KilnTint", DEST, unreal.Material, unreal.MaterialFactoryNew())
    custom = mel.create_material_expression(mat, unreal.MaterialExpressionCustom, -300, 0)
    custom.set_editor_property("code", CODE)
    custom.set_editor_property("output_type", unreal.CustomMaterialOutputType.CMOT_FLOAT3)
    inputs = []
    for name in ["Base", "Mask"] + list(PARAMS):
        ci = unreal.CustomInput()
        ci.set_editor_property("input_name", name)
        inputs.append(ci)
    custom.set_editor_property("inputs", inputs)
    for i, (param, tex, sampler, pin, out) in enumerate([(BASE_PARAM, base, unreal.MaterialSamplerType.SAMPLERTYPE_COLOR, "Base", "RGB"), (MASK_PARAM, mask, unreal.MaterialSamplerType.SAMPLERTYPE_MASKS, "Mask", "RGBA")]):
        node = mel.create_material_expression(mat, unreal.MaterialExpressionTextureSampleParameter2D, -800, -300 + 250 * i)
        node.set_editor_property("parameter_name", param)
        node.set_editor_property("texture", tex)
        node.set_editor_property("sampler_type", sampler)
        mel.connect_material_expressions(node, out, custom, pin)
    for i, (pin, param) in enumerate(PARAMS.items()):
        node = mel.create_material_expression(mat, unreal.MaterialExpressionVectorParameter, -800, 200 + 150 * i)
        node.set_editor_property("parameter_name", param)
        node.set_editor_property("default_value", unreal.LinearColor(1, 1, 1, 1))
        mel.connect_material_expressions(node, "", custom, pin)
    mel.connect_material_property(custom, "", unreal.MaterialProperty.MP_BASE_COLOR)
    mel.recompile_material(mat)
    unreal.EditorAssetLibrary.save_loaded_asset(mat)
    return mat


def create_instances():
    base = import_texture(BASE[0], BASE[1], True, unreal.TextureCompressionSettings.TC_DEFAULT)
    mask = import_texture(MASK[0], MASK[1], False, unreal.TextureCompressionSettings.TC_MASKS)
    parent = ensure_parent(base, mask)
    tools = unreal.AssetToolsHelpers.get_asset_tools()
    mel = unreal.MaterialEditingLibrary
    for name, vectors in PALETTES.items():
        path = DEST + "/" + name
        if unreal.EditorAssetLibrary.does_asset_exist(path):
            mi = unreal.EditorAssetLibrary.load_asset(path)
        else:
            mi = tools.create_asset(name, DEST, unreal.MaterialInstanceConstant, unreal.MaterialInstanceConstantFactoryNew())
        mel.set_material_instance_parent(mi, parent)
        mel.set_material_instance_texture_parameter_value(mi, BASE_PARAM, base)
        mel.set_material_instance_texture_parameter_value(mi, MASK_PARAM, mask)
        for param, (r, g, b) in vectors.items():
            mel.set_material_instance_vector_parameter_value(mi, param, unreal.LinearColor(r, g, b, 1))
        mel.update_material_instance(mi)
        unreal.EditorAssetLibrary.save_loaded_asset(mi)
    unreal.log("kiln: created %d tint material instance(s) in %s" % (len(PALETTES), DEST))


create_instances()
`)
	return tintFile{"unreal/" + stem + "_tint.py", b.String()}, nil
}

func tintGodot(stem, maskFile, baseFile string, palettes []tintPreset) ([]tintFile, error) {
	p := tintRoleParams["godot"]
	var sh strings.Builder
	sh.WriteString("// Kiln tint mask, written by kiln tintmask: " + p[0] + " multiplied by white blended towards each channel's colour by " + p[1] + ".\nshader_type spatial;\n\n")
	fmt.Fprintf(&sh, "uniform sampler2D %s : source_color, filter_linear_mipmap, repeat_enable;\n", p[0])
	fmt.Fprintf(&sh, "uniform sampler2D %s : hint_default_black, filter_linear_mipmap, repeat_enable;\n", p[1])
	for k := range scenelighting.TintChannelRoles {
		fmt.Fprintf(&sh, "uniform vec3 %s : source_color = vec3(1.0);\n", p[2+k])
	}
	sh.WriteString("uniform float roughness : hint_range(0.0, 1.0) = 0.5;\nuniform float metallic : hint_range(0.0, 1.0) = 0.0;\n\n")
	fmt.Fprintf(&sh, "void fragment() {\n\tvec4 base = texture(%s, UV);\n\tvec4 m = texture(%s, UV);\n\tfloat s = clamp(m.r + m.g + m.b + m.a, 0.0, 1.0);\n", p[0], p[1])
	fmt.Fprintf(&sh, "\tvec3 tint = vec3(1.0 - s) + m.r * %s + m.g * %s + m.b * %s + m.a * %s;\n\tALBEDO = base.rgb * tint;\n\tROUGHNESS = roughness;\n\tMETALLIC = metallic;\n}\n", p[2], p[3], p[4], p[5])
	files := []tintFile{{"godot/kiln_tint.gdshader", sh.String()}}
	for _, pal := range palettes {
		var b strings.Builder
		b.WriteString("[gd_resource type=\"ShaderMaterial\" load_steps=4 format=3]\n\n")
		b.WriteString("[ext_resource type=\"Shader\" path=\"kiln_tint.gdshader\" id=\"1_shader\"]\n")
		fmt.Fprintf(&b, "[ext_resource type=\"Texture2D\" path=\"../%s\" id=\"2_base\"]\n[ext_resource type=\"Texture2D\" path=\"../%s\" id=\"3_mask\"]\n\n", baseFile, maskFile)
		fmt.Fprintf(&b, "[resource]\nresource_name = %q\nshader = ExtResource(\"1_shader\")\n", stem+"_"+pal.Name)
		fmt.Fprintf(&b, "shader_parameter/%s = ExtResource(\"2_base\")\nshader_parameter/%s = ExtResource(\"3_mask\")\n", p[0], p[1])
		for k, ch := range scenelighting.TintChannelNames {
			c, ok := pal.Colors[ch]
			if !ok {
				continue
			}
			rgb, err := sceneproctex.ParseHexColorRGB(c)
			if err != nil {
				return nil, err
			}
			fmt.Fprintf(&b, "shader_parameter/%s = Color(%.6g, %.6g, %.6g, 1)\n", p[2+k], rgb[0], rgb[1], rgb[2])
		}
		files = append(files, tintFile{"godot/" + stem + "_" + clicore.SanitizeFilePart(pal.Name) + ".tres", b.String()})
	}
	return files, nil
}
