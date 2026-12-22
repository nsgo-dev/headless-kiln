# Generates driver_fmod_golden.json: Blender's swing-twist Transform Channel driver values and F-Curve modifier influence weights, observed through bpy.
# Run: blender --background --factory-startup --python driver_fmod_golden.py -- <out.json>
import json, math, random, sys
import bpy
from mathutils import Quaternion

scene = bpy.context.scene
for o in list(bpy.data.objects):
    bpy.data.objects.remove(o)

# Swing-twist: three driven channels read X, Y and Z of a quaternion-rotated source in one swing-twist mode.
src = bpy.data.objects.new("Src", None)
scene.collection.objects.link(src)
src.rotation_mode = 'QUATERNION'
dst = bpy.data.objects.new("Dst", None)
scene.collection.objects.link(dst)
targets = []
for i in range(3):
    d = dst.driver_add("location", i).driver
    d.type, d.expression = 'SCRIPTED', 'v'
    v = d.variables.new()
    v.name, v.type = 'v', 'TRANSFORMS'
    t = v.targets[0]
    t.id, t.transform_type, t.transform_space = src, 'ROT_' + 'XYZ'[i], 'WORLD_SPACE'
    targets.append(t)

random.seed(11)
quats = [Quaternion((1, 0, 0), 0.3) @ Quaternion((0, 1, 0), 0.7), Quaternion((0, 1, 0), 3.0), Quaternion((0, 0, 1), -2.5) @ Quaternion((1, 0, 0), 2.9)]
while len(quats) < 24:
    q = Quaternion([random.gauss(0, 1) for _ in range(4)])
    q.normalize()
    quats.append(q)
swing = []
for q in quats:
    src.rotation_quaternion = q
    stored = list(src.rotation_quaternion)
    for mode in ('swing_twist_x', 'swing_twist_y', 'swing_twist_z'):
        for t in targets:
            t.rotation_mode = mode.upper()
        scene.frame_set(2)
        scene.frame_set(1)
        swing.append({"quat": stored, "mode": mode, "want": list(dst.location)})

# F-Curve modifier weight: a Generator replacing a zero curve with the constant 1 evaluates to its weight.
o = bpy.data.objects.new("Curve", None)
scene.collection.objects.link(o)
o.keyframe_insert("location", index=0, frame=0)
o.keyframe_insert("location", index=0, frame=40)
act = o.animation_data.action
fc = act.layers[0].strips[0].channelbag(o.animation_data.action_slot).fcurves[0]
m = fc.modifiers.new('GENERATOR')
m.mode, m.poly_order, m.coefficients, m.use_additive = 'POLYNOMIAL', 1, (1.0, 0.0), False
fmod = []
for influence, rng in ((None, (6, 18, 4, 2)), (0.5, (6, 18, 4, 2)), (0.3, None), (None, (10, 12, 0, 0)), (0.8, (2.5, 30, 7.5, 0)), (None, (5, 9, 0, 4))):
    m.use_influence = influence is not None
    if influence is not None:
        m.influence = influence
    m.use_restricted_range = rng is not None
    case = {}
    if influence is not None:
        case["influence"] = influence
    if rng is not None:
        m.frame_start, m.frame_end, m.blend_in, m.blend_out = rng
        case.update(start=rng[0], end=rng[1], blendIn=rng[2], blendOut=rng[3])
    case["frames"] = [[f / 4, fc.evaluate(f / 4)] for f in range(0, 4 * 36, 3)]
    fmod.append(case)

json.dump({"swingTwist": swing, "fmodWeight": fmod}, open(sys.argv[sys.argv.index("--") + 1], "w"))
