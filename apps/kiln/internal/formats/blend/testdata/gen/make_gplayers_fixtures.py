# Builds testdata/gpencil/gplayers_<suffix>.blend, a Grease Pencil object whose layers exercise the layer settings: a layer tinted with a radius offset, one parented to an animated empty, one parented to a bone of an animated armature, one masked by two layers (one inverted, one hidden), one in Multiply blend mode, a material whose strokes and fills are holdouts, and one visual effect of each kind, and gplayers_<suffix>.json, what Blender reports: the strokes it evaluates for each layer at frame 1, and where it puts each point in the world with the armature in rest pose at frame 1 and posed at frames 1 and 12, read back from the object converted to a mesh.
#
#   timeout 120 Blender -b --factory-startup --python make_gplayers_fixtures.py -- <testdata dir> <suffix>
import bpy
import json
import math
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
scene.frame_start, scene.frame_end = 1, 12
view = bpy.context.view_layer


def gp_material(name, stroke, fill=None):
    m = bpy.data.materials.new(name)
    bpy.data.materials.create_gpencil_data(m)
    g = m.grease_pencil
    g.show_stroke = True
    g.color = stroke
    g.show_fill = fill is not None
    if fill is not None:
        g.fill_color = fill
    return m


ink = gp_material("Ink", (0.05, 0.1, 0.6, 1), fill=(0.9, 0.6, 0.1, 0.8))
cutter = gp_material("Cutter", (0.2, 0.2, 0.2, 1), fill=(0.3, 0.3, 0.3, 1))
cutter.grease_pencil.use_stroke_holdout = True
cutter.grease_pencil.use_fill_holdout = True

gp = bpy.data.grease_pencils.new("Layers")
gp.materials.append(ink)
gp.materials.append(cutter)


def stroke(layer, points, material=0, cyclic=False, radius=0.02, colors=None, fill=None):
    d = layer.frames[0].drawing if len(layer.frames) else layer.frames.new(1).drawing
    d.add_strokes([len(points)])
    s = d.strokes[len(d.strokes) - 1]
    s.material_index, s.cyclic = material, cyclic
    if fill is not None:
        s.fill_color = fill
    for i, p in enumerate(s.points):
        p.position = points[i]
        p.radius = radius(i) if callable(radius) else radius
        if colors:
            p.vertex_color = colors[i % len(colors)]


def wave(n, y=0.0, z=0.0):
    return [(-1 + 2 * i / (n - 1), y + 0.2 * math.sin(3 * i / (n - 1) * math.pi), z + 0.03 * i) for i in range(n)]


tinted = gp.layers.new("Tinted")
stroke(tinted, wave(6), radius=lambda i: 0.01 + 0.004 * i, colors=[(1, 0, 0, 0.5), (0, 1, 0, 1), (0, 0, 1, 0)])
stroke(tinted, wave(4, y=-0.5))
stroke(tinted, [(-0.3, 0.4, 0), (0.3, 0.4, 0), (0.3, 0.9, 0), (-0.3, 0.9, 0)], cyclic=True, fill=(0.1, 0.7, 0.3, 0.5))
tinted.tint_color = (0.9, 0.2, 0.1)
tinted.tint_factor = 0.4
tinted.radius_offset = 0.015

on_empty = gp.layers.new("OnEmpty")
stroke(on_empty, wave(5, y=0.3))
on_empty.translation = (0.2, 0.1, 0.0)
on_empty.rotation = (0.0, 0.0, 0.3)

on_bone = gp.layers.new("OnBone")
stroke(on_bone, wave(5, y=-0.3, z=0.2))
on_bone.translation = (0.0, -0.1, 0.1)

masked = gp.layers.new("Masked")
stroke(masked, wave(4, y=0.8))
masked.use_masks = True
mask = masked.mask_layers.add(tinted)
mask.invert = True
mask = masked.mask_layers.add(on_empty)
mask.hide = True

multiply = gp.layers.new("Multiply")
stroke(multiply, wave(4, y=-0.8))
multiply.blend_mode = "MULTIPLY"

holdout = gp.layers.new("Holdout")
stroke(holdout, [(-0.2, -0.2, 0), (0.2, -0.2, 0), (0.2, 0.2, 0), (-0.2, 0.2, 0)], material=1, cyclic=True)

ob = bpy.data.objects.new("Layers", gp)
ob.location = (0.5, -1.0, 0.75)
ob.rotation_euler = (0.2, 0.0, 0.6)
scene.collection.objects.link(ob)
for kind in ("FX_BLUR", "FX_COLORIZE", "FX_FLIP", "FX_GLOW", "FX_PIXEL", "FX_RIM", "FX_SHADOW", "FX_SWIRL", "FX_WAVE"):
    ob.shader_effects.new(kind.title().replace("_", " "), kind)
# An effect off in both the viewport and the render is not reported.
off = ob.shader_effects.new("Off", "FX_BLUR")
off.show_viewport = off.show_render = False

handle = bpy.data.objects.new("Handle", None)
handle.location = (1.0, 0.5, 0.2)
handle.rotation_euler = (0.0, 0.3, 0.0)
handle.scale = (1.2, 1.2, 1.2)
scene.collection.objects.link(handle)

arm = bpy.data.armatures.new("Rig")
rig = bpy.data.objects.new("Rig", arm)
rig.location = (-1.0, 0.5, 0.0)
scene.collection.objects.link(rig)
view.objects.active = rig
bpy.ops.object.mode_set(mode="EDIT")
root = arm.edit_bones.new("Root")
root.head, root.tail = (0, 0, 0), (0, 0, 1)
tip = arm.edit_bones.new("Tip")
tip.head, tip.tail, tip.roll = (0, 0, 1), (0.5, 0, 1.6), 0.4
tip.parent = root
bpy.ops.object.mode_set(mode="OBJECT")

# Parenting computes the parent inverse from the parent's place then; the parents move again after it.
view.update()
on_empty.parent = handle
on_bone.parent = rig
on_bone.parent_bone = "Tip"

handle.keyframe_insert("location", frame=1)
handle.keyframe_insert("rotation_euler", frame=1)
handle.location = (1.5, 0.0, 0.6)
handle.rotation_euler = (0.4, 0.3, 0.8)
handle.keyframe_insert("location", frame=12)
handle.keyframe_insert("rotation_euler", frame=12)
for pb in rig.pose.bones:
    pb.rotation_mode = "XYZ"
pose = {1: {"Root": (0.2, 0.0, 0.0), "Tip": (0.0, 0.3, 0.5)}, 12: {"Root": (0.0, 0.0, 0.9), "Tip": (0.7, 0.0, -0.4)}}
for f, bones in pose.items():
    for name, rot in bones.items():
        pb = rig.pose.bones[name]
        pb.rotation_euler = rot
        pb.keyframe_insert("rotation_euler", frame=f)
rig.pose.bones["Tip"].location = (0.0, 0.2, 0.0)
rig.pose.bones["Tip"].keyframe_insert("location", frame=1)
rig.pose.bones["Tip"].keyframe_insert("location", frame=12)
scene.frame_set(1)

dst = os.path.join(OUT, "gpencil")
os.makedirs(dst, exist_ok=True)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(dst, f"gplayers_{SUFFIX}.blend"), compress=True)

golden = {"blender": bpy.app.version_string, "objects": {"Layers": []}, "world": {}}
ev = ob.evaluated_get(bpy.context.evaluated_depsgraph_get()).data
for layer in ev.layers:
    strokes = []
    for s in layer.current_frame().drawing.strokes:
        strokes.append({
            "cyclic": s.cyclic, "material": s.material_index, "fill_color": list(s.fill_color), "fill_opacity": s.fill_opacity,
            "points": [list(p.position) + [p.radius, p.opacity] + list(p.vertex_color) for p in s.points],
        })
    golden["objects"]["Layers"].append({"name": layer.name, "strokes": strokes})


def world_points(name):
    """Where Blender puts the points of layer name in the world: a copy of the object showing only that layer, converted to a mesh."""
    data = gp.copy()
    for layer in data.layers:
        layer.hide = layer.name != name
    tmp = bpy.data.objects.new("Probe", data)
    tmp.matrix_world = ob.matrix_world
    scene.collection.objects.link(tmp)
    view.update()
    for o in view.objects:
        o.select_set(o == tmp)
    view.objects.active = tmp
    with bpy.context.temp_override(selected_objects=[tmp], selected_editable_objects=[tmp], active_object=tmp, object=tmp):
        bpy.ops.object.convert(target="MESH")
    me = view.objects.active
    pts = [list(me.matrix_world @ v.co) for v in me.data.vertices]
    bpy.data.objects.remove(me)
    return pts


for state, frame, position in (("rest", 1, "REST"), ("1", 1, "POSE"), ("12", 12, "POSE")):
    arm.pose_position = position
    scene.frame_set(frame)
    golden["world"][state] = {name: world_points(name) for name in ("Tinted", "OnEmpty", "OnBone")}

with open(os.path.join(dst, f"gplayers_{SUFFIX}.json"), "w") as f:
    json.dump(golden, f, indent=1)
    f.write("\n")
