# Kiln toon material from a shader pack, written by kiln gen tex shader -engine unreal.
# Run in the Unreal Editor (Tools > Execute Python Script): it imports toon_ramp.png and rim_lut.png from the pack, builds M_KilnToon and M_KilnToonOutline in DEST and creates MI_KilnToon and MI_KilnToonOutline with the pack's parameters. Assign MI_KilnToon to a mesh's material slots and MI_KilnToonOutline as its Overlay Material.
import os

import unreal

DEST = "/Game/Kiln/Toon"

# Kiln toon shading for Unreal Engine 5, written by kiln: build_kiln_toon makes M_KilnToon, which draws NSGo Game's cel shading (as kiln import -look toon previews it) from the shader pack's lookup textures, and M_KilnToonOutline, the inverted-hull outline. Both are built from Custom expressions whose code is KilnToon.hlsl, KilnToonMask.hlsl and KilnToonOutline.hlsl beside this script.
# M_KilnToon is Unlit: Unreal gives a material graph no light loop, so it shades one key light whose direction (toward the light, world space), colour and ambient are the kiln_light_direction, kiln_light_color and kiln_ambient_color parameters, to be driven from your directional light (a Material Parameter Collection or a Blueprint setting them on dynamic instances), without shadows or other lights. Use a fixed exposure, as auto exposure rescales emissive colour.
# Unreal draws outlines differently from NSGo Game: post-process outlines (depth and normal edge detection) are its usual way, and a material cannot cull front faces. M_KilnToonOutline instead draws the inverted hull as a mesh's Overlay Material (UE 5.1 and later): two-sided, masked to back faces and pushed out along the normals in World Position Offset.

HERE = os.path.dirname(os.path.abspath(__file__))
MEL = unreal.MaterialEditingLibrary
WHITE = "/Engine/EngineResources/WhiteSquareTexture"

# Linear defaults of the colour parameters and defaults of the scalar ones, as in shader_pack.json.
KILN_VECTORS = {
    "kiln_base_color": (0.527115, 0.215861, 0.051269, 1.0),
    "kiln_specular_color": (1.0, 0.854993, 0.723055, 1.0),
    "kiln_outline_color": (0.005182, 0.014444, 0.029557, 1.0),
    "kiln_light_direction": (0.4, -0.3, 0.866, 0.0),
    "kiln_light_color": (1.0, 1.0, 1.0, 1.0),
    "kiln_ambient_color": (0.08, 0.08, 0.1, 1.0),
}
KILN_SCALARS = {
    "kiln_bands": 4.0,
    "kiln_threshold": 0.2,
    "kiln_softness": 0.125,
    "kiln_ramp_v": 0.25,
    "kiln_specular_size": 0.375,
    "kiln_specular_smoothness": 0.0625,
    "kiln_rim_strength": 0.75,
    "kiln_outline_width": 3.5,
    "kiln_alpha_cutoff": 0.5,
}
KILN_SHADE_INPUTS = ["kiln_base_texture", "kiln_toon_ramp", "kiln_rim_lut", "kiln_uv", "kiln_normal", "kiln_camera_vector", "kiln_base_color", "kiln_specular_color", "kiln_light_direction", "kiln_light_color", "kiln_ambient_color", "kiln_bands", "kiln_threshold", "kiln_softness", "kiln_ramp_v", "kiln_specular_size", "kiln_specular_smoothness", "kiln_rim_strength"]
# The mask reads the base colour texture's alpha alone: a Vector Parameter's first output is its RGB, so kiln_base_color's alpha does not reach a Custom expression.
KILN_MASK_INPUTS = ["kiln_base_texture", "kiln_uv", "kiln_alpha_cutoff"]
KILN_OUTLINE_INPUTS = ["kiln_normal", "kiln_distance", "kiln_outline_width"]


def kiln_read(name):
    with open(os.path.join(HERE, name), encoding="utf-8") as f:
        return f.read()


def kiln_material(dest, name):
    path = dest + "/" + name
    if unreal.EditorAssetLibrary.does_asset_exist(path):
        mat = unreal.EditorAssetLibrary.load_asset(path)
        MEL.delete_all_material_expressions(mat)
        return mat
    return unreal.AssetToolsHelpers.get_asset_tools().create_asset(name, dest, unreal.Material, unreal.MaterialFactoryNew())


def kiln_expression(mat, cls, x, y, **props):
    e = MEL.create_material_expression(mat, cls, x, y)
    for k, v in props.items():
        e.set_editor_property(k, v)
    return e


def kiln_custom(mat, code, output_type, inputs, x, y):
    items = []
    for name in inputs:
        item = unreal.CustomInput()
        item.set_editor_property("input_name", name)
        items.append(item)
    return kiln_expression(mat, unreal.MaterialExpressionCustom, x, y, code=code, output_type=output_type, inputs=items)


def kiln_parameters(mat, names, textures, x, y):
    out = {}
    for name in dict.fromkeys(names):
        if name in textures:
            out[name] = kiln_expression(mat, unreal.MaterialExpressionTextureObjectParameter, x, y, parameter_name=name, texture=textures[name])
        elif name in KILN_VECTORS:
            out[name] = kiln_expression(mat, unreal.MaterialExpressionVectorParameter, x, y, parameter_name=name, default_value=unreal.LinearColor(*KILN_VECTORS[name]))
        elif name in KILN_SCALARS:
            out[name] = kiln_expression(mat, unreal.MaterialExpressionScalarParameter, x, y, parameter_name=name, default_value=KILN_SCALARS[name])
        else:
            continue
        y += 120
    return out


def kiln_connect(sources, custom, inputs):
    for name in inputs:
        if not MEL.connect_material_expressions(sources[name], "", custom, name):
            raise RuntimeError("kiln: could not connect %s" % name)


def build_kiln_toon(dest, ramp, rim):
    """Builds M_KilnToon and M_KilnToonOutline in dest, with ramp and rim, the imported toon_ramp.png and rim_lut.png, as the defaults of kiln_toon_ramp and kiln_rim_lut, and returns them."""
    textures = {"kiln_base_texture": unreal.EditorAssetLibrary.load_asset(WHITE), "kiln_toon_ramp": ramp, "kiln_rim_lut": rim}
    mat = kiln_material(dest, "M_KilnToon")
    mat.set_editor_property("shading_model", unreal.MaterialShadingModel.MSM_UNLIT)
    mat.set_editor_property("blend_mode", unreal.BlendMode.BLEND_MASKED)
    mat.set_editor_property("opacity_mask_clip_value", 0.5)
    sources = kiln_parameters(mat, KILN_SHADE_INPUTS + KILN_MASK_INPUTS, textures, -1400, -600)
    sources["kiln_uv"] = kiln_expression(mat, unreal.MaterialExpressionTextureCoordinate, -1000, -700)
    sources["kiln_normal"] = kiln_expression(mat, unreal.MaterialExpressionVertexNormalWS, -1000, -600)
    sources["kiln_camera_vector"] = kiln_expression(mat, unreal.MaterialExpressionCameraVectorWS, -1000, -500)
    shade = kiln_custom(mat, kiln_read("KilnToon.hlsl"), unreal.CustomMaterialOutputType.CMOT_FLOAT3, KILN_SHADE_INPUTS, -500, -200)
    kiln_connect(sources, shade, KILN_SHADE_INPUTS)
    MEL.connect_material_property(shade, "", unreal.MaterialProperty.MP_EMISSIVE_COLOR)
    mask = kiln_custom(mat, kiln_read("KilnToonMask.hlsl"), unreal.CustomMaterialOutputType.CMOT_FLOAT1, KILN_MASK_INPUTS, -500, 200)
    kiln_connect(sources, mask, KILN_MASK_INPUTS)
    MEL.connect_material_property(mask, "", unreal.MaterialProperty.MP_OPACITY_MASK)
    MEL.recompile_material(mat)
    unreal.EditorAssetLibrary.save_loaded_asset(mat)

    outline = kiln_material(dest, "M_KilnToonOutline")
    outline.set_editor_property("shading_model", unreal.MaterialShadingModel.MSM_UNLIT)
    outline.set_editor_property("blend_mode", unreal.BlendMode.BLEND_MASKED)
    outline.set_editor_property("two_sided", True)
    outline.set_editor_property("opacity_mask_clip_value", 0.5)
    params = kiln_parameters(outline, ["kiln_outline_color", "kiln_outline_width"], {}, -1000, 0)
    position = kiln_expression(outline, unreal.MaterialExpressionWorldPosition, -1000, 300, world_position_shader_offset=unreal.WorldPositionIncludedOffsets.WPT_EXCLUDE_ALL_SHADER_OFFSETS)
    camera = kiln_expression(outline, unreal.MaterialExpressionCameraPositionWS, -1000, 400)
    distance = kiln_expression(outline, unreal.MaterialExpressionDistance, -800, 350)
    MEL.connect_material_expressions(position, "", distance, "A")
    MEL.connect_material_expressions(camera, "", distance, "B")
    sources = {"kiln_normal": kiln_expression(outline, unreal.MaterialExpressionVertexNormalWS, -1000, 200), "kiln_distance": distance, "kiln_outline_width": params["kiln_outline_width"]}
    offset = kiln_custom(outline, kiln_read("KilnToonOutline.hlsl"), unreal.CustomMaterialOutputType.CMOT_FLOAT3, KILN_OUTLINE_INPUTS, -500, 200)
    kiln_connect(sources, offset, KILN_OUTLINE_INPUTS)
    MEL.connect_material_property(offset, "", unreal.MaterialProperty.MP_WORLD_POSITION_OFFSET)
    MEL.connect_material_property(params["kiln_outline_color"], "", unreal.MaterialProperty.MP_EMISSIVE_COLOR)
    back = kiln_custom(outline, "return kiln_side < 0.0 ? 1.0 : 0.0;", unreal.CustomMaterialOutputType.CMOT_FLOAT1, ["kiln_side"], -500, 0)
    MEL.connect_material_expressions(kiln_expression(outline, unreal.MaterialExpressionTwoSidedSign, -800, 0), "", back, "kiln_side")
    MEL.connect_material_property(back, "", unreal.MaterialProperty.MP_OPACITY_MASK)
    MEL.recompile_material(outline)
    unreal.EditorAssetLibrary.save_loaded_asset(outline)
    return mat, outline


def kiln_import_textures(dest, files):
    """Imports files (asset name: path relative to this script) into dest as clamped, sRGB colour textures without mipmaps, as the lookup textures want, and returns them by name."""
    tasks = []
    for name, rel in files.items():
        task = unreal.AssetImportTask()
        task.filename = os.path.normpath(os.path.join(HERE, rel))
        task.destination_path = dest
        task.destination_name = name
        task.automated = True
        task.replace_existing = True
        task.save = False
        tasks.append(task)
    unreal.AssetToolsHelpers.get_asset_tools().import_asset_tasks(tasks)
    out = {}
    for name in files:
        tex = unreal.EditorAssetLibrary.load_asset(dest + "/" + name)
        if tex is None:
            raise RuntimeError("kiln: texture %s did not import" % name)
        tex.set_editor_property("srgb", True)
        tex.set_editor_property("address_x", unreal.TextureAddress.TA_CLAMP)
        tex.set_editor_property("address_y", unreal.TextureAddress.TA_CLAMP)
        tex.set_editor_property("mip_gen_settings", unreal.TextureMipGenSettings.TMGS_NO_MIPMAPS)
        unreal.EditorAssetLibrary.save_loaded_asset(tex)
        out[name] = tex
    return out


def kiln_instance(dest, name, parent, textures, scalars, vectors):
    """Creates or updates the Material Instance dest/name of parent with the given parameter values."""
    path = dest + "/" + name
    if unreal.EditorAssetLibrary.does_asset_exist(path):
        mi = unreal.EditorAssetLibrary.load_asset(path)
    else:
        mi = unreal.AssetToolsHelpers.get_asset_tools().create_asset(name, dest, unreal.MaterialInstanceConstant, unreal.MaterialInstanceConstantFactoryNew())
    MEL.set_material_instance_parent(mi, parent)
    for param, tex in textures.items():
        MEL.set_material_instance_texture_parameter_value(mi, param, tex)
    for param, value in scalars.items():
        MEL.set_material_instance_scalar_parameter_value(mi, param, value)
    for param, (r, g, b, a) in vectors.items():
        MEL.set_material_instance_vector_parameter_value(mi, param, unreal.LinearColor(r, g, b, a))
    MEL.update_material_instance(mi)
    unreal.EditorAssetLibrary.save_loaded_asset(mi)
    return mi


textures = kiln_import_textures(DEST, {"T_KilnToonRamp": "../toon_ramp.png", "T_KilnRimLut": "../rim_lut.png"})
parent, outline_parent = build_kiln_toon(DEST, textures["T_KilnToonRamp"], textures["T_KilnRimLut"])
kiln_instance(DEST, "MI_KilnToon", parent, {}, KILN_SCALARS, {k: v for k, v in KILN_VECTORS.items() if k != "kiln_outline_color"})
kiln_instance(DEST, "MI_KilnToonOutline", outline_parent, {}, {"kiln_outline_width": KILN_SCALARS["kiln_outline_width"]}, {"kiln_outline_color": KILN_VECTORS["kiln_outline_color"]})
unreal.log("kiln: built the toon materials in %s" % DEST)
