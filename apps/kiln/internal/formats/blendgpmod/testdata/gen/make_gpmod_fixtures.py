# Builds testdata/gpmod_<suffix>.blend, one Grease Pencil object per modifier setting, all sharing one drawing of two layers (an open wave with varying radius, opacity and vertex colour, a short 3D stroke, a cyclic filled square and an open stroke, the second layer moved and turned), and gpmod_<suffix>.json, the strokes Blender evaluates for each object at frame 1 (or the frame FRAMES gives), layer by layer, so blendgpmod's output can be held to Blender's. The Time Offset objects share another drawing of two layers keyed at frames 1, 4, 6 and 9, and the file records for each the key every layer shows at frames -2 to 25.
#
#   timeout 300 Blender -b --factory-startup --python make_gpmod_fixtures.py -- <testdata dir> <suffix>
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
scene.frame_start, scene.frame_end = 1, 20


def gp_material(name, stroke, fill=None, pass_index=0):
    m = bpy.data.materials.new(name)
    bpy.data.materials.create_gpencil_data(m)
    g = m.grease_pencil
    g.color = stroke
    g.show_fill = fill is not None
    if fill is not None:
        g.fill_color = fill
    g.pass_index = pass_index
    return m


ink = gp_material("Ink", (0.05, 0.1, 0.6, 1))
paper = gp_material("Paper", (0.2, 0.2, 0.2, 1), fill=(0.9, 0.6, 0.1, 0.8), pass_index=3)

base = bpy.data.grease_pencils.new("Base")
base.materials.append(ink)
base.materials.append(paper)


def stroke(d, points, material=0, cyclic=False, radius=0.02, opacity=1.0, colors=None, fill=None, fill_opacity=None):
    d.add_strokes([len(points)])
    s = d.strokes[len(d.strokes) - 1]
    s.material_index, s.cyclic = material, cyclic
    if fill:
        s.fill_color = fill
    if fill_opacity is not None:
        s.fill_opacity = fill_opacity
    for i, p in enumerate(s.points):
        p.position = points[i]
        p.radius = radius(i) if callable(radius) else radius
        p.opacity = opacity(i) if callable(opacity) else opacity
        if colors:
            p.vertex_color = colors[i % len(colors)]


wave = [(-1 + 2 * i / 9, 0.3 * math.sin(i * 0.7), 0.05 * i) for i in range(10)]
a = base.layers.new("A")
d = a.frames.new(1).drawing
stroke(d, wave, radius=lambda i: 0.01 + 0.003 * i, opacity=lambda i: 1 - 0.05 * i, colors=[(1, 0, 0, 0.5), (0, 1, 0, 0.25), (0, 0, 1, 0)])
stroke(d, [(0.2, -0.5, 0), (0.5, -0.4, 0.1), (0.7, -0.6, 0.3)], radius=0.03)
b = base.layers.new("B")
b.pass_index = 2
b.translation = (0.3, 0.1, 0.0)
b.rotation = (0.0, 0.0, 0.3)
d = b.frames.new(1).drawing
stroke(d, [(-0.4, -0.4, 0), (0.4, -0.4, 0), (0.5, 0.4, 0), (-0.4, 0.4, 0)], material=1, cyclic=True, fill=(0.1, 0.7, 0.3, 0.5), fill_opacity=0.6)
stroke(d, [(-0.8, 0.6, 0), (-0.2, 0.7, 0), (0.3, 0.9, 0), (0.6, 0.8, 0), (0.9, 1.1, 0)], radius=0.015, opacity=0.8)

pivot = bpy.data.objects.new("Pivot", None)
pivot.location = (0.3, 0.2, 0.1)
pivot.rotation_euler = (0.0, 0.0, 0.4)
pivot.scale = (1.0, 1.2, 1.0)
scene.collection.objects.link(pivot)

hook = bpy.data.objects.new("HookTarget", None)
hook.location = (0.2, 0.1, 0.0)
hook.rotation_euler = (0.0, 0.3, 0.2)
scene.collection.objects.link(hook)

lt = bpy.data.lattices.new("Lat")
lt.points_u, lt.points_v, lt.points_w = 3, 3, 2
lattice = bpy.data.objects.new("Lattice", lt)
lattice.location = (0.0, 0.1, 0.2)
lattice.scale = (2.6, 2.4, 1.2)
scene.collection.objects.link(lattice)
for i, p in enumerate(lt.points):
    x, y, z = p.co
    p.co_deform = (x + 0.08 * y, y + 0.1 * x * x, z + 0.05 * (i % 3))

arm_data = bpy.data.armatures.new("Arm")
arm = bpy.data.objects.new("Arm", arm_data)
arm.location = (0.1, 0.0, 0.0)
arm.rotation_euler = (0.0, 0.0, 0.2)
scene.collection.objects.link(arm)
bpy.context.view_layer.objects.active = arm
bpy.ops.object.mode_set(mode="EDIT")
root = arm_data.edit_bones.new("Root")
root.head, root.tail = (-1.0, 0.0, 0.0), (0.0, 0.0, 0.0)
tip = arm_data.edit_bones.new("Tip")
tip.head, tip.tail, tip.parent = (0.0, 0.0, 0.0), (1.0, 0.0, 0.0), root
bpy.ops.object.mode_set(mode="OBJECT")
arm.pose.bones["Root"].rotation_mode = "XYZ"
arm.pose.bones["Root"].rotation_euler = (0.0, 0.0, 0.15)
arm.pose.bones["Tip"].rotation_mode = "XYZ"
arm.pose.bones["Tip"].rotation_euler = (0.2, 0.0, 0.5)
arm.pose.bones["Tip"].location = (0.0, 0.1, 0.0)

import bmesh
tm = bpy.data.meshes.new("Target")
bm = bmesh.new()
bmesh.ops.create_icosphere(bm, subdivisions=2, radius=0.8)
bm.to_mesh(tm)
bm.free()
target = bpy.data.objects.new("Target", tm)
target.location = (0.1, 0.0, -0.3)
target.rotation_euler = (0.3, 0.0, 0.2)
scene.collection.objects.link(target)

OBJECTS = []


def obj(name, kind, **props):
    ob = bpy.data.objects.new(name, base)
    scene.collection.objects.link(ob)
    if kind:
        m = ob.modifiers.new(kind, kind)
        for k, v in props.items():
            if k == "material_filter":
                v = bpy.data.materials[v]
            elif k in ("object", "offset_object", "target", "auxiliary_target") and isinstance(v, str):
                v = bpy.data.objects[v]
            setattr(m, k, v)
    OBJECTS.append(ob)
    return ob


obj("Plain", None)
# Vertex groups belong to the Grease Pencil data, so the first object adds them for all; the weights go on the shared drawings' points, numbered across their strokes.
for name in ("W", "Root", "Tip", "Out"):
    OBJECTS[0].vertex_groups.new(name=name)
for layer, n in ((a, 13), (b, 9)):
    d = layer.frames[0].drawing
    d.set_vertex_weights(vertex_group_name="W", indices=list(range(1, n)), weights=[i / (n - 1) for i in range(1, n)], assign_mode="REPLACE")
    d.set_vertex_weights(vertex_group_name="Root", indices=list(range(n - 1)), weights=[1 - i / (n - 1) for i in range(n - 1)], assign_mode="REPLACE")
    d.set_vertex_weights(vertex_group_name="Tip", indices=list(range(2, n)), weights=[0.2 + 0.6 * i / (n - 1) for i in range(2, n)], assign_mode="REPLACE")
obj("Thickness", "GREASE_PENCIL_THICKNESS", thickness_factor=2.5)
obj("ThicknessUniform", "GREASE_PENCIL_THICKNESS", use_uniform_thickness=True, thickness=0.04)
obj("Opacity", "GREASE_PENCIL_OPACITY", color_factor=0.4)
obj("OpacityHigh", "GREASE_PENCIL_OPACITY", color_factor=1.1)
obj("OpacityStroke", "GREASE_PENCIL_OPACITY", color_mode="STROKE", color_factor=0.7, material_filter="Paper", invert_material_filter=True)
obj("OpacityFill", "GREASE_PENCIL_OPACITY", color_mode="FILL", color_factor=0.3)
obj("OpacityUniform", "GREASE_PENCIL_OPACITY", use_uniform_opacity=True, color_factor=0.6)
obj("Tint", "GREASE_PENCIL_TINT", color=(1, 0.5, 0), factor=0.4)
obj("TintMaterialPass", "GREASE_PENCIL_TINT", color=(0.2, 1, 0.2), factor=0.5, use_material_pass_filter=True, material_pass_filter=3)
obj("TintLayerPassInvert", "GREASE_PENCIL_TINT", color=(0.2, 1, 0.2), factor=1.0, use_layer_pass_filter=True, layer_pass_filter=2, invert_layer_pass_filter=True)
obj("TintFill", "GREASE_PENCIL_TINT", color=(0, 0.2, 1), factor=0.7, color_mode="FILL")
obj("Color", "GREASE_PENCIL_COLOR", hue=0.3, saturation=1.4, value=0.8)
obj("ColorStroke", "GREASE_PENCIL_COLOR", hue=0.6, saturation=0.5, value=1.3, color_mode="STROKE")
obj("OffsetLayer", "GREASE_PENCIL_OFFSET", location=(0.1, -0.2, 0.3), rotation=(0.2, 0.1, 0.5), scale=(0.2, -0.1, 0.3), tree_node_filter="A")
obj("OffsetLayerMode", "GREASE_PENCIL_OFFSET", offset_mode="LAYER", stroke_location=(0.1, 0, 0.2), stroke_rotation=(0, 0, 0.3), stroke_scale=(0.5, 0, 0), stroke_step=1)
obj("OffsetStrokeMode", "GREASE_PENCIL_OFFSET", offset_mode="STROKE", stroke_location=(0.1, 0.05, 0), stroke_rotation=(0.1, 0, 0.2), stroke_scale=(0.2, 0.2, 0.2), stroke_step=2, stroke_start_offset=1)
obj("OffsetMaterialMode", "GREASE_PENCIL_OFFSET", offset_mode="MATERIAL", stroke_location=(0, 0.3, 0), stroke_scale=(0.1, 0.1, 0.1), stroke_step=1)
obj("OffsetBoth", "GREASE_PENCIL_OFFSET", offset_mode="LAYER", location=(0.1, 0, 0), rotation=(0, 0, 0.2), scale=(0.1, 0.1, 0.1), stroke_location=(0, 0.2, 0), stroke_rotation=(0.3, 0, 0), stroke_scale=(0.2, 0, 0), stroke_step=1)
obj("OffsetRandom", "GREASE_PENCIL_OFFSET", stroke_location=(0.1, 0.1, 0.1), seed=5)
obj("OffsetMaterial", "GREASE_PENCIL_OFFSET", location=(0.0, 0.5, 0), material_filter="Paper")
obj("OffsetInvert", "GREASE_PENCIL_OFFSET", location=(0.3, 0, 0), tree_node_filter="A", invert_layer_filter=True)
obj("OffsetPass", "GREASE_PENCIL_OFFSET", location=(0, 0, 0.4), use_layer_pass_filter=True, layer_pass_filter=2)
obj("MirrorX", "GREASE_PENCIL_MIRROR", use_axis_x=True)
obj("MirrorYZ", "GREASE_PENCIL_MIRROR", use_axis_x=False, use_axis_y=True, use_axis_z=True)
obj("MirrorObject", "GREASE_PENCIL_MIRROR", use_axis_x=True, use_axis_y=True, object="Pivot")
obj("ArrayObject", "GREASE_PENCIL_ARRAY", count=3, use_relative_offset=False, use_object_offset=True, offset_object="Pivot")
obj("ArrayMaterial", "GREASE_PENCIL_ARRAY", count=2, constant_offset=(0, 0, 0.5), use_constant_offset=True, use_relative_offset=False, replace_material=2)
obj("Array", "GREASE_PENCIL_ARRAY", count=3, use_relative_offset=False, use_constant_offset=True, constant_offset=(0.5, 0.1, 0))
obj("ArrayRelative", "GREASE_PENCIL_ARRAY", count=2, relative_offset=(1, 0.5, 0))
obj("LatticeAll", "GREASE_PENCIL_LATTICE", object="Lattice")
obj("LatticeWeighted", "GREASE_PENCIL_LATTICE", object="Lattice", strength=0.7, vertex_group_name="W")
obj("HookFull", "GREASE_PENCIL_HOOK", object="HookTarget", strength=0.8, falloff_type="NONE")
obj("HookFalloff", "GREASE_PENCIL_HOOK", object="HookTarget", falloff_type="SMOOTH", falloff_radius=1.2, vertex_group_name="W", invert_vertex_group=True)
obj("ArmatureGroups", "GREASE_PENCIL_ARMATURE", object="Arm")
obj("ArmatureMasked", "GREASE_PENCIL_ARMATURE", object="Arm", vertex_group_name="W")
obj("Smooth", "GREASE_PENCIL_SMOOTH", factor=0.6, step=2)
obj("SmoothAll", "GREASE_PENCIL_SMOOTH", factor=0.8, step=3, use_edit_strength=True, use_edit_thickness=True, use_smooth_ends=True)
obj("Subdiv", "GREASE_PENCIL_SUBDIV", level=2)
obj("SubdivSimple", "GREASE_PENCIL_SUBDIV", level=1, subdivision_type="SIMPLE")
obj("SmoothKeepShape", "GREASE_PENCIL_SMOOTH", factor=0.5, step=1, use_keep_shape=True)
obj("SimplifyFixed", "GREASE_PENCIL_SIMPLIFY", mode="FIXED", step=1)
obj("SimplifyAdaptive", "GREASE_PENCIL_SIMPLIFY", mode="ADAPTIVE", factor=0.05)
obj("SimplifySample", "GREASE_PENCIL_SIMPLIFY", mode="SAMPLE", length=0.2)
obj("SimplifyMerge", "GREASE_PENCIL_SIMPLIFY", mode="MERGE", distance=0.3)
obj("SimplifyMergeFar", "GREASE_PENCIL_SIMPLIFY", mode="MERGE", distance=0.6)
obj("SimplifyFixedTwice", "GREASE_PENCIL_SIMPLIFY", mode="FIXED", step=2)
obj("SimplifyAdaptiveCoarse", "GREASE_PENCIL_SIMPLIFY", mode="ADAPTIVE", factor=0.3)
obj("SimplifySampleShort", "GREASE_PENCIL_SIMPLIFY", mode="SAMPLE", length=0.07)
obj("Length", "GREASE_PENCIL_LENGTH", start_factor=0.2, end_factor=-0.3)
obj("LengthAbsolute", "GREASE_PENCIL_LENGTH", mode="ABSOLUTE", start_length=0.1, end_length=0.2)
obj("LengthStraight", "GREASE_PENCIL_LENGTH", start_factor=0.2, end_factor=-0.3, use_curvature=False)
obj("LengthTrim", "GREASE_PENCIL_LENGTH", start_factor=-0.1, end_factor=-0.45)
obj("LengthAbsoluteStraight", "GREASE_PENCIL_LENGTH", mode="ABSOLUTE", start_length=0.1, end_length=-0.2, use_curvature=False)
obj("Multiply", "GREASE_PENCIL_MULTIPLY", duplicates=2, distance=0.05, offset=0.3)
obj("Envelope", "GREASE_PENCIL_ENVELOPE", spread=3)
obj("MultiplyFade", "GREASE_PENCIL_MULTIPLY", duplicates=3, distance=0.08, offset=-0.2, use_fade=True, fading_center=0.3, fading_thickness=0.6, fading_opacity=0.4)
obj("MultiplyPaper", "GREASE_PENCIL_MULTIPLY", duplicates=2, distance=0.05, material_filter="Paper")
obj("EnvelopeSegments", "GREASE_PENCIL_ENVELOPE", mode="SEGMENTS", spread=2, thickness=0.5, strength=0.7)
obj("EnvelopeSkip", "GREASE_PENCIL_ENVELOPE", mode="SEGMENTS", spread=4, skip=1, mat_nr=1)
obj("EnvelopeFills", "GREASE_PENCIL_ENVELOPE", mode="FILLS", spread=2, thickness=0.8, strength=0.6)
obj("EnvelopeFillsSkip", "GREASE_PENCIL_ENVELOPE", mode="FILLS", spread=3, skip=1, mat_nr=0)
obj("EnvelopeDeform", "GREASE_PENCIL_ENVELOPE", mode="DEFORM", spread=3, thickness=0.5)
obj("Outline", "GREASE_PENCIL_OUTLINE", thickness=2, sample_length=0.0)
obj("Noise", "GREASE_PENCIL_NOISE", factor=0.5, factor_strength=0.3, factor_thickness=0.2, seed=3)


def segments(ob, *segs):
    # Dot Dash segments are added by an operator; each dict sets one segment's properties.
    m = ob.modifiers[0]
    for _ in segs[1:]:
        with bpy.context.temp_override(object=ob, active_object=ob):
            bpy.ops.object.grease_pencil_dash_modifier_segment_add(modifier=m.name)
    for i, props in enumerate(segs):
        for k, v in props.items():
            setattr(m.segments[i], k, v)


segments(obj("Dash", "GREASE_PENCIL_DASH", dash_offset=1), {"dash": 3, "gap": 2, "radius": 0.5, "opacity": 0.4, "material_index": 1})
segments(obj("DashMulti", "GREASE_PENCIL_DASH", dash_offset=-2), {"dash": 2, "gap": 0}, {"dash": 1, "gap": 1, "radius": 0.7, "use_cyclic": True}, {"dash": 3, "gap": 2, "material_index": 0})
segments(obj("DashPaper", "GREASE_PENCIL_DASH", material_filter="Paper"), {"dash": 1, "gap": 1})
segments(obj("DashDots", "GREASE_PENCIL_DASH"), {"dash": 1, "gap": 0}, {"dash": 1, "gap": 0})
# Outline draws as the scene camera's orientation sees the strokes.
cam = bpy.data.objects.new("Camera", bpy.data.cameras.new("Camera"))
cam.location = (2.3, -4.1, 3.2)
cam.rotation_euler = (math.radians(58), math.radians(4), math.radians(31))
scene.collection.objects.link(cam)
scene.camera = cam
obj("OutlineFlat", "GREASE_PENCIL_OUTLINE", subdivision=0, use_keep_shape=False, thickness=4, outline_material=bpy.data.materials["Paper"])
obj("OutlineSample", "GREASE_PENCIL_OUTLINE", subdivision=1, sample_length=0.05, object="Pivot")
scaled = obj("OutlineScaled", "GREASE_PENCIL_OUTLINE", subdivision=2, thickness=3)
scaled.scale = (1.5, 0.8, 1.1)
scaled.rotation_euler = (0.3, 0.1, 0.5)
obj("ShrinkNearest", "GREASE_PENCIL_SHRINKWRAP", target="Target", offset=0.05, smooth_factor=0.0)
obj("ShrinkVertex", "GREASE_PENCIL_SHRINKWRAP", target="Target", wrap_method="NEAREST_VERTEX", smooth_factor=0.0)
obj("ShrinkProject", "GREASE_PENCIL_SHRINKWRAP", target="Target", wrap_method="PROJECT", use_project_z=True, use_negative_direction=True, offset=0.02, smooth_factor=0.0)
obj("ShrinkOutside", "GREASE_PENCIL_SHRINKWRAP", target="Target", wrap_mode="OUTSIDE_SURFACE", offset=0.1, smooth_factor=0.0)
obj("ShrinkWeighted", "GREASE_PENCIL_SHRINKWRAP", target="Target", vertex_group_name="W", smooth_factor=0.0)
obj("Texture", "GREASE_PENCIL_TEXTURE", mode="STROKE_AND_FILL", uv_offset=0.3, uv_scale=2.0, fill_rotation=0.5, fill_offset=(0.1, 0.2), fill_scale=1.5)
obj("ShrinkSmooth", "GREASE_PENCIL_SHRINKWRAP", target="Target", smooth_factor=0.5, smooth_step=2)


def weighed(name, kind, **props):
    # A weight modifier followed by a Hook weighted by its target group, so the weights it sets show in where the points go.
    ob = obj(name, kind, target_vertex_group="Out", **props)
    h = ob.modifiers.new("Hook", "GREASE_PENCIL_HOOK")
    h.object, h.falloff_type, h.strength, h.vertex_group_name = bpy.data.objects["HookTarget"], "NONE", 1.0, "Out"
    return ob


weighed("Proximity", "GREASE_PENCIL_VERTEX_WEIGHT_PROXIMITY", object="Pivot", distance_start=0.3, distance_end=1.2)
weighed("ProximityInvertMin", "GREASE_PENCIL_VERTEX_WEIGHT_PROXIMITY", object="Pivot", distance_start=1.0, distance_end=0.2, use_invert_output=True, minimum_weight=0.3).location = (0.2, -0.1, 0.1)
weighed("ProximityMasked", "GREASE_PENCIL_VERTEX_WEIGHT_PROXIMITY", object="Pivot", distance_start=0.3, distance_end=1.2, vertex_group_name="W")
weighed("AngleY", "GREASE_PENCIL_VERTEX_WEIGHT_ANGLE", axis="Y", angle=0.4)
weighed("AngleX", "GREASE_PENCIL_VERTEX_WEIGHT_ANGLE", axis="X", angle=-0.3, minimum_weight=0.1)
weighed("AngleWorld", "GREASE_PENCIL_VERTEX_WEIGHT_ANGLE", axis="Y", space="WORLD", angle=0.2, use_invert_output=True).rotation_euler = (0.3, 0.2, 0.4)
weighed("AngleZ", "GREASE_PENCIL_VERTEX_WEIGHT_ANGLE", axis="Z", angle=0.3)
FRAMES = {}


def at(frame, ob):
    FRAMES[ob.name] = frame


at(4, obj("BuildSequential", "GREASE_PENCIL_BUILD", mode="SEQUENTIAL", start_delay=0, length=10))
at(6, obj("BuildShrink", "GREASE_PENCIL_BUILD", transition="SHRINK", length=10))
at(5, obj("BuildVanish", "GREASE_PENCIL_BUILD", transition="FADE", length=10))
at(4, obj("BuildConcurrent", "GREASE_PENCIL_BUILD", mode="CONCURRENT", length=8))
at(6, obj("BuildConcurrentEnd", "GREASE_PENCIL_BUILD", mode="CONCURRENT", concurrent_time_alignment="END", length=8))
at(3, obj("BuildConcurrentShrink", "GREASE_PENCIL_BUILD", mode="CONCURRENT", transition="SHRINK", length=8))
at(3, obj("BuildConcurrentVanish", "GREASE_PENCIL_BUILD", mode="CONCURRENT", transition="FADE", length=8))
at(5, obj("BuildDelay", "GREASE_PENCIL_BUILD", start_delay=2, length=6))
at(3, obj("BuildRestrictOut", "GREASE_PENCIL_BUILD", length=6, use_restrict_frame_range=True, frame_start=5, frame_end=9))
at(6, obj("BuildRestrictIn", "GREASE_PENCIL_BUILD", length=6, use_restrict_frame_range=True, frame_start=5, frame_end=9))
obj("BuildPercentage", "GREASE_PENCIL_BUILD", time_mode="PERCENTAGE", percentage_factor=0.55)
at(5, obj("BuildFade", "GREASE_PENCIL_BUILD", length=10, use_fading=True, fade_factor=0.5, fade_opacity_strength=0.6, fade_thickness_strength=0.4))
at(5, obj("BuildFadeShrink", "GREASE_PENCIL_BUILD", transition="SHRINK", length=10, use_fading=True, fade_factor=0.2, fade_opacity_strength=1.0, fade_thickness_strength=0.7))
at(4, obj("BuildPaper", "GREASE_PENCIL_BUILD", length=6, material_filter="Paper"))

# Additive Build needs a layer with two keys, the second drawing adding strokes to the first's; drawing speed timing needs recorded times.
addbase = bpy.data.grease_pencils.new("AddBase")
addbase.materials.append(ink)
layer = addbase.layers.new("A")
for kf, n in ((1, 2), (5, 4)):
    d = layer.frames.new(kf).drawing
    for k in range(n):
        stroke(d, [(0.2 * i, 0.3 * k, 0.05 * i * k) for i in range(5)], radius=0.02 + 0.002 * k)
speedbase = bpy.data.grease_pencils.new("SpeedBase")
speedbase.materials.append(ink)
d = speedbase.layers.new("A").frames.new(1).drawing
for k in range(3):
    stroke(d, [(0.2 * i, 0.3 * k, 0.05 * i * k) for i in range(5)], radius=0.02 + 0.002 * k)
dt = d.attributes.new("delta_time", "FLOAT", "POINT")
it = d.attributes.new("init_time", "FLOAT", "CURVE")
for k, t0 in enumerate((0.0, 1.37, 3.11)):
    it.data[k].value = t0
    for i in range(5):
        dt.data[k * 5 + i].value = 0.13 * i + 0.01 * i * i


def built(name, frame, data=addbase, **props):
    ob = bpy.data.objects.new(name, data)
    scene.collection.objects.link(ob)
    m = ob.modifiers.new("Build", "GREASE_PENCIL_BUILD")
    for k, v in props.items():
        setattr(m, k, v)
    OBJECTS.append(ob)
    FRAMES[name] = frame


built("BuildAdditive", 7, mode="ADDITIVE", length=4)
built("BuildAdditiveFirst", 3, mode="ADDITIVE", length=4)
built("BuildSpeed", 32, speedbase, time_mode="DRAWSPEED", speed_factor=1.1, speed_maxgap=0.5)
built("BuildSpeedEarly", 11, speedbase, time_mode="DRAWSPEED", speed_factor=1.1)
built("BuildSpeedLate", 60, speedbase, time_mode="DRAWSPEED", speed_maxgap=2.0)
built("BuildSpeedShrink", 11, speedbase, time_mode="DRAWSPEED", transition="SHRINK")

# The Time Offset objects share a drawing whose single point sits at x = the frame of its key, so the key a layer shows reads back from the evaluated point.
timebase = bpy.data.grease_pencils.new("TimeBase")
for lname in ("T1", "T2"):
    layer = timebase.layers.new(lname)
    for kf in (1, 4, 6, 9):
        d = layer.frames.new(kf).drawing
        d.add_strokes([1])
        d.strokes[0].points[0].position = (kf, 0, 0)
TIMES = []


def timed(name, *mods):
    ob = bpy.data.objects.new(name, timebase)
    scene.collection.objects.link(ob)
    for props in mods:
        m = ob.modifiers.new("Time", "GREASE_PENCIL_TIME")
        segs = props.pop("segments", [])
        for k, v in props.items():
            setattr(m, k, v)
        # Chain segments are added by an operator; the modifier starts with one.
        for _ in segs[1:]:
            with bpy.context.temp_override(object=ob, active_object=ob):
                bpy.ops.object.grease_pencil_time_modifier_segment_add(modifier=m.name)
        for i, seg in enumerate(segs):
            for k, v in seg.items():
                setattr(m.segments[i], k, v)
    TIMES.append(ob)


timed("TimePlain", {})
timed("TimeOffset", {"offset": 2})
timed("TimeNoLoop", {"offset": 2, "use_keep_loop": False})
timed("TimeScale", {"frame_scale": 0.5})
timed("TimeScaleOffset", {"offset": 1, "frame_scale": 2.0})
timed("TimeReverse", {"mode": "REVERSE"})
timed("TimeReverseOffset", {"mode": "REVERSE", "offset": 3, "frame_scale": 1.5})
timed("TimeFix", {"mode": "FIX", "offset": 5})
timed("TimePingPong", {"mode": "PINGPONG"})
timed("TimePingPongRange", {"mode": "PINGPONG", "offset": 2, "use_custom_frame_range": True, "frame_start": 2, "frame_end": 8})
timed("TimeCustom", {"use_custom_frame_range": True, "frame_start": 3, "frame_end": 7})
timed("TimeCustomReverse", {"mode": "REVERSE", "use_custom_frame_range": True, "frame_start": 3, "frame_end": 7})
timed("TimeLayer", {"offset": 3, "tree_node_filter": "T2"})
timed("TimeStack", {"offset": 2}, {"mode": "REVERSE"})
timed("TimeChain", {"mode": "CHAIN", "segments": [{"segment_start": 2, "segment_end": 5}, {"segment_start": 9, "segment_end": 6, "segment_mode": "REVERSE", "segment_repeat": 2}]})
timed("TimeChainPingPong", {"mode": "CHAIN", "use_keep_loop": False, "offset": 3, "frame_scale": 0.5, "segments": [{"segment_start": 1, "segment_end": 9, "segment_mode": "PINGPONG"}]})

golden = {"blender": bpy.app.version_string, "objects": {}, "keys": {}}
for ob in OBJECTS:
    frame = FRAMES.get(ob.name, 1)
    scene.frame_set(frame)
    ev = ob.evaluated_get(bpy.context.evaluated_depsgraph_get()).data
    layers = []
    for layer in ev.layers:
        fr = layer.get_frame_at(frame)
        strokes = []
        if fr:
            for s in fr.drawing.strokes:
                strokes.append({
                    "cyclic": s.cyclic, "material": s.material_index, "fill_color": [round(x, 6) for x in s.fill_color], "fill_opacity": round(s.fill_opacity, 6),
                    "points": [[round(x, 6) for x in (*p.position, p.radius, p.opacity, *p.vertex_color)] for p in s.points],
                })
        layers.append({"name": layer.name, "strokes": strokes})
    golden["objects"][ob.name] = layers

for frame in range(-2, 26):
    scene.frame_set(frame)
    dg = bpy.context.evaluated_depsgraph_get()
    for ob in TIMES:
        keys = golden["keys"].setdefault(ob.name, [[] for _ in ob.data.layers])
        for li, layer in enumerate(ob.evaluated_get(dg).data.layers):
            fr = layer.current_frame()
            keys[li].append(round(fr.drawing.strokes[0].points[0].position[0]) if fr and len(fr.drawing.strokes) else -1)
scene.frame_set(1)

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, f"gpmod_{SUFFIX}.blend"), compress=True)
# One line per object keeps the golden file short and its diffs readable.
with open(os.path.join(OUT, f"gpmod_{SUFFIX}.json"), "w") as f:
    f.write('{"blender": %s, "objects": {\n' % json.dumps(golden["blender"]))
    f.write(",\n".join("%s: %s" % (json.dumps(k), json.dumps(v, separators=(",", ":"))) for k, v in golden["objects"].items()))
    f.write("\n}, \"frames\": %s, \"keys\": {\n" % json.dumps(FRAMES))
    f.write(",\n".join("%s: %s" % (json.dumps(k), json.dumps(v, separators=(",", ":"))) for k, v in golden["keys"].items()))
    f.write("\n}}\n")
