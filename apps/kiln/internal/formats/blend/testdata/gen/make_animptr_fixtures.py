# Builds testdata/deform/animptr_<suffix>.blend, lights and cameras whose data is keyed: a point light's power and colour, a spot's power, cone and blend, a sun's strength, and a camera's focal length and clip range, each in its own action, and a cube whose material's Principled BSDF has its base colour, metallic, roughness, alpha, emission and IOR keyed; and animptr_<suffix>.glb, Blender's glTF export of it with its animation pointers (export_pointer_animation), one clip per object in its scene mode, which kiln's KHR_animation_pointer channels are compared with.; planes whose materials animate properties of their nodes other than socket values: RampPos and RampCol a Color Ramp stop's position and colour, Curve a point of an RGB Curves node's combined curve and FloatCurve one of a Float Curve's, ClampMath, ClampMix and ClampRange the clamp switches of Math, Mix and Map Range nodes, and Brick a Brick Texture's offset, which only its baked map carries; and animptr_<suffix>.json, what Cycles bakes for each of those but Brick at every frame, its base colour, roughness or emission, which kiln's pointer channels are held to.
#
#   timeout 120 Blender -b --factory-startup --python make_animptr_fixtures.py -- <testdata dir>/deform <suffix>
import bpy
import json
import os
import sys

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
scene.frame_start, scene.frame_end = 1, 12


def keyed(data, frames):
    # frames maps a frame to the properties set and keyed on it; the keys interpolate linearly.
    for frame, props in frames.items():
        for path, v in props.items():
            setattr(data, path, v)
            data.keyframe_insert(path, frame=frame)
    act = data.animation_data.action
    act.name = data.name + "Action"
    for fc in act.layers[0].strips[0].channelbag(act.slots[0]).fcurves:
        for k in fc.keyframe_points:
            k.interpolation = "LINEAR"


def obj(name, data, loc):
    ob = bpy.data.objects.new(name, data)
    scene.collection.objects.link(ob)
    ob.location = loc
    return ob


def build():
    lamp = bpy.data.lights.new("Lamp", "POINT")
    keyed(lamp, {1: {"energy": 100, "color": (1, 0.5, 0.2)}, 12: {"energy": 400, "color": (0.2, 0.6, 1)}})
    obj("Lamp", lamp, (0, 0, 2))
    spot = bpy.data.lights.new("Spot", "SPOT")
    keyed(spot, {1: {"energy": 50, "spot_size": 0.6, "spot_blend": 0.1}, 12: {"energy": 250, "spot_size": 1.4, "spot_blend": 0.6}})
    obj("Spot", spot, (2, 0, 2))
    sun = bpy.data.lights.new("Sun", "SUN")
    keyed(sun, {1: {"energy": 1}, 12: {"energy": 6}})
    obj("Sun", sun, (4, 0, 2))
    cam = bpy.data.cameras.new("Cam")
    keyed(cam, {1: {"lens": 35, "clip_start": 0.1, "clip_end": 100}, 12: {"lens": 85, "clip_start": 0.5, "clip_end": 40}})
    scene.camera = obj("Cam", cam, (0, -6, 1))
    bpy.ops.mesh.primitive_cube_add(size=1, location=(0, 0, 0))
    mat = bpy.data.materials.new("Mat")
    mat.use_nodes = True
    bpy.context.object.data.materials.append(mat)
    p = mat.node_tree.nodes["Principled BSDF"]
    for frame, vals in {1: {"Base Color": (1, 0.5, 0.2, 1), "Metallic": 0.1, "Roughness": 0.2, "Alpha": 1.0, "Emission Color": (0.2, 0.4, 1, 1), "Emission Strength": 0.5, "IOR": 1.3},
                        12: {"Base Color": (0.1, 0.6, 0.9, 1), "Metallic": 0.9, "Roughness": 0.7, "Alpha": 0.4, "Emission Color": (1, 0.3, 0.1, 1), "Emission Strength": 4.0, "IOR": 1.8}}.items():
        for name, v in vals.items():
            p.inputs[name].default_value = v
            p.inputs[name].keyframe_insert("default_value", frame=frame)
    act = mat.node_tree.animation_data.action
    act.name = "MatAction"
    for fc in act.layers[0].strips[0].channelbag(act.slots[0]).fcurves:
        for k in fc.keyframe_points:
            k.interpolation = "LINEAR"


def plane(name, x):
    bpy.ops.mesh.primitive_plane_add(size=1, location=(x, 4, 0))
    ob = bpy.context.object
    ob.name = name
    mat = bpy.data.materials.new(name)
    mat.use_nodes = True
    ob.data.materials.append(mat)
    nt = mat.node_tree
    return nt, nt.nodes["Principled BSDF"]


def keys(nt, path, frames, index=-1, interp="LINEAR"):
    # frames maps a frame to the value the property at path, an RNA path in the node tree, is keyed to on it.
    holder, prop = path.rsplit(".", 1)
    for frame, v in frames.items():
        if index >= 0:
            getattr(nt.path_resolve(holder), prop)[index] = v
        else:
            setattr(nt.path_resolve(holder), prop, v)
        nt.keyframe_insert(path, index=index, frame=frame)
    act = nt.animation_data.action
    for fc in act.layers[0].strips[0].channelbag(act.slots[0]).fcurves:
        if fc.data_path == path:
            for k in fc.keyframe_points:
                k.interpolation = interp


# BAKES holds what Cycles bakes of each material: "emit", its emission, or "rough", its roughness.
BAKES = {}


def emitter(name, x):
    # The material emits what its nodes give, a colour at strength one or white at a strength, which Cycles bakes exactly.
    nt, p = plane(name, x)
    p.inputs["Base Color"].default_value = (0, 0, 0, 1)
    p.inputs["Emission Color"].default_value = (1, 1, 1, 1)
    p.inputs["Emission Strength"].default_value = 1
    BAKES[name] = "emit"
    return nt, p


def node_materials():
    nt, p = emitter("RampPos", 0)
    r = nt.nodes.new("ShaderNodeValToRGB")
    r.inputs["Fac"].default_value = 0.5
    r.color_ramp.elements[0].color = (0, 0, 0, 1)
    r.color_ramp.elements[1].color = (1, 0.5, 0.25, 1)
    nt.links.new(r.outputs["Color"], p.inputs["Emission Color"])
    keys(nt, 'nodes["Color Ramp"].color_ramp.elements[1].position', {1: 0.6, 12: 0.9})

    nt, p = emitter("RampCol", 2)
    r = nt.nodes.new("ShaderNodeValToRGB")
    r.inputs["Fac"].default_value = 0.5
    r.color_ramp.elements[0].color = (0.2, 0.2, 0.2, 1)
    nt.links.new(r.outputs["Color"], p.inputs["Emission Color"])
    for i, (a, b) in enumerate([(1, 0), (0, 0.5), (0, 1)]):
        keys(nt, 'nodes["Color Ramp"].color_ramp.elements[1].color', {1: a, 12: b}, index=i)

    nt, p = emitter("Curve", 4)
    c = nt.nodes.new("ShaderNodeRGBCurve")
    c.inputs["Color"].default_value = (0.5, 0.5, 0.5, 1)
    c.mapping.curves[3].points.new(0.5, 0.5)
    nt.links.new(c.outputs["Color"], p.inputs["Emission Color"])
    keys(nt, 'nodes["RGB Curves"].mapping.curves[3].points[1].location', {1: 0.5, 12: 0.8}, index=1)

    nt, p = plane("FloatCurve", 6)
    c = nt.nodes.new("ShaderNodeFloatCurve")
    c.inputs["Value"].default_value = 0.25
    c.mapping.curves[0].points.new(0.25, 0.25)
    nt.links.new(c.outputs["Value"], p.inputs["Roughness"])
    keys(nt, 'nodes["Float Curve"].mapping.curves[0].points[1].location', {1: 0.25, 12: 0.75}, index=1)
    BAKES["FloatCurve"] = "rough"

    nt, p = emitter("ClampMath", 8)
    m = nt.nodes.new("ShaderNodeMath")
    m.operation = "ADD"
    m.inputs[0].default_value, m.inputs[1].default_value = 0.7, 0.6
    nt.links.new(m.outputs["Value"], p.inputs["Emission Strength"])
    keys(nt, 'nodes["Math"].use_clamp', {1: False, 7: True}, interp="CONSTANT")

    nt, p = emitter("ClampMix", 10)
    m = nt.nodes.new("ShaderNodeMix")
    m.data_type = "FLOAT"
    m.inputs["Factor"].default_value = 1.5
    m.inputs["A"].default_value, m.inputs["B"].default_value = 0, 1
    nt.links.new(m.outputs["Result"], p.inputs["Emission Strength"])
    keys(nt, 'nodes["Mix"].clamp_factor', {1: True, 7: False}, interp="CONSTANT")

    nt, p = emitter("ClampRange", 12)
    m = nt.nodes.new("ShaderNodeMapRange")
    m.inputs["Value"].default_value = 1.5
    nt.links.new(m.outputs["Result"], p.inputs["Emission Strength"])
    keys(nt, 'nodes["Map Range"].clamp', {1: True, 7: False}, interp="CONSTANT")

    nt, p = plane("Brick", 14)
    b = nt.nodes.new("ShaderNodeTexBrick")
    nt.links.new(b.outputs["Color"], p.inputs["Base Color"])
    keys(nt, 'nodes["Brick Texture"].offset', {1: 0.5, 12: 0.2})

    for name in list(BAKES) + ["Brick"]:
        bpy.data.materials[name].node_tree.animation_data.action.name = name + "Nodes"


def bake_references():
    # Cycles bakes each material's plane at every frame into a 4x4 float image, whose texels are all alike.
    scene.render.engine = "CYCLES"
    scene.cycles.device = "CPU"
    scene.cycles.samples = 1
    scene.render.bake.margin = 0
    out = {}
    for name, kind in sorted(BAKES.items()):
        ob = bpy.data.objects[name]
        nt = ob.active_material.node_tree
        img = bpy.data.images.new("bake_" + name, 4, 4, float_buffer=True)
        tex = nt.nodes.new("ShaderNodeTexImage")
        tex.image = img
        nt.nodes.active = tex
        bpy.ops.object.select_all(action="DESELECT")
        ob.select_set(True)
        bpy.context.view_layer.objects.active = ob
        vals = []
        for f in range(scene.frame_start, scene.frame_end + 1):
            scene.frame_set(f)
            bpy.ops.object.bake(type="ROUGHNESS" if kind == "rough" else "EMIT")
            px = list(img.pixels)
            vals.append([round(px[c], 6) for c in range(1 if kind == "rough" else 3)])
        out[name] = {"kind": kind, "frames": list(range(scene.frame_start, scene.frame_end + 1)), "values": vals}
    return out


build()
scene.frame_set(1)
os.makedirs(OUT, exist_ok=True)
# Blender's exporter fails on the node materials' animation (a KeyError in sampled/data/keyframes.py), so the GLB is written before they are made.
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "animptr_%s.glb" % SUFFIX), export_format="GLB", export_cameras=True, export_lights=True, export_animations=True, export_pointer_animation=True, export_animation_mode="SCENE", export_force_sampling=True, export_optimize_animation_size=False)
node_materials()
scene.frame_set(1)
path = os.path.join(OUT, "animptr_%s.blend" % SUFFIX)
bpy.data.libraries.write(path, {scene}, path_remap="NONE", compress=False)
# A curves node's table is built when its points are first read and not again as they move within the session that set them, so the references are baked from the file as written, read afresh.
bpy.ops.wm.open_mainfile(filepath=path, load_ui=False)
scene = bpy.context.scene
with open(os.path.join(OUT, "animptr_%s.json" % SUFFIX), "w") as f:
    json.dump(bake_references(), f, indent=1, sort_keys=True)
