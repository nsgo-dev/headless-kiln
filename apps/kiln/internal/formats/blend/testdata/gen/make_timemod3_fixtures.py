# Builds testdata/deform/time/timemod3_<suffix>.blend, meshes whose modifier stacks change over the scene's frames 1 to 12 through what the modifiers read rather than their own keys: Driven, a grid under a Displace modifier whose strength a driver sets from the location of the empty Knob, which its action moves; Led, a grid under a Hook to the empty Leader, which no action moves but a Copy Location constraint ties to the empty Mover, which its action moves; and Boned, a grid under a Hook to the bone Tip of the armature Arm, whose action turns and moves the bone. timemod3_<suffix>.json records each mesh's vertices, in its own space, as Blender evaluates them at every frame of the range.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_timemod3_fixtures.py -- <testdata dir>/deform/time <suffix>
import bpy
import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import blendscrub  # noqa: E402

blendscrub.install()

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
scene.render.fps = 24
scene.frame_start, scene.frame_end = 1, 12


def grid(name, x, n=5):
    """A flat n by n grid of quads, one unit wide, at x, with the vertex group All holding every vertex."""
    me = bpy.data.meshes.new(name)
    vs = [(i / n, j / n, 0) for j in range(n + 1) for i in range(n + 1)]
    fs = [(j * (n + 1) + i, j * (n + 1) + i + 1, (j + 1) * (n + 1) + i + 1, (j + 1) * (n + 1) + i) for j in range(n) for i in range(n)]
    me.from_pydata(vs, [], fs)
    o = bpy.data.objects.new(name, me)
    o.location.x = x
    scene.collection.objects.link(o)
    o.vertex_groups.new(name="All").add(list(range(len(vs))), 1.0, "REPLACE")
    return o


def empty(name, loc):
    o = bpy.data.objects.new(name, None)
    o.location = loc
    scene.collection.objects.link(o)
    return o


def key(o, path, index, frames):
    """Keys element index of o's property at path at each (frame, value) of frames, linearly."""
    for f, v in frames:
        getattr(o, path)[index] = v
        o.keyframe_insert(path, index=index, frame=f)


def hook(o, name, target, bone=""):
    """Hooks every vertex of o to target, or its bone, where it stands now, with a smooth falloff around o's centre."""
    h = o.modifiers.new(name, "HOOK")
    h.object, h.vertex_group = target, "All"
    if bone:
        h.subtarget = bone
        tw = target.matrix_world @ target.pose.bones[bone].matrix
    else:
        tw = target.matrix_world
    h.matrix_inverse = (o.matrix_world.inverted() @ tw).inverted()
    h.center = (0.5, 0.5, 0)
    h.falloff_type, h.falloff_radius = "SMOOTH", 0.8
    return h


driven = grid("Driven", 0)
knob = empty("Knob", (0, -2, 0))
key(knob, "location", 0, [(1, 0.0), (12, 2.0)])
d = driven.modifiers.new("Displace", "DISPLACE")
d.direction = "Z"
fc = d.driver_add("strength")
fc.driver.type = "SCRIPTED"
var = fc.driver.variables.new()
var.name, var.type = "x", "TRANSFORMS"
var.targets[0].id, var.targets[0].transform_type, var.targets[0].transform_space = knob, "LOC_X", "WORLD_SPACE"
fc.driver.expression = "x * 0.4"

led = grid("Led", 2)
leader = empty("Leader", (2.5, 0.5, 1))
mover = empty("Mover", (2.5, 0.5, 1))
key(mover, "location", 2, [(1, 1.0), (12, 2.0)])
key(mover, "location", 0, [(1, 2.5), (12, 3.0)])
cl = leader.constraints.new("COPY_LOCATION")
cl.target = mover
bpy.context.view_layer.update()
hook(led, "Hook", leader)

boned = grid("Boned", 4)
arm = bpy.data.armatures.new("Arm")
rig = bpy.data.objects.new("Arm", arm)
rig.location = (4.5, 0.5, 0.5)
scene.collection.objects.link(rig)
bpy.context.view_layer.objects.active = rig
bpy.ops.object.mode_set(mode="EDIT")
root = arm.edit_bones.new("Root")
root.head, root.tail = (0, 0, 0), (0, 0, 0.5)
tip = arm.edit_bones.new("Tip")
tip.head, tip.tail, tip.parent = (0, 0, 0.5), (0, 0, 1), root
bpy.ops.object.mode_set(mode="POSE")
bpy.context.view_layer.update()
hook(boned, "Hook", rig, "Tip")
pb = rig.pose.bones["Root"]
pb.rotation_mode = "XYZ"
for f, v in [(1, 0.0), (12, 0.6)]:
    pb.rotation_euler = (v, 0, 0)
    pb.keyframe_insert("rotation_euler", frame=f)
for f, v in [(1, 0.0), (12, 0.3)]:
    rig.pose.bones["Tip"].location = (0, v, 0)
    rig.pose.bones["Tip"].keyframe_insert("location", frame=f)
bpy.ops.object.mode_set(mode="OBJECT")

for o in (knob, mover, rig):
    for layer in o.animation_data.action.layers:
        for strip in layer.strips:
            for bag in strip.channelbags:
                for c in bag.fcurves:
                    for kp in c.keyframe_points:
                        kp.interpolation = "LINEAR"

objects = (driven, led, boned)
truth = {}
for f in range(scene.frame_start, scene.frame_end + 1):
    scene.frame_set(f)
    dg = bpy.context.evaluated_depsgraph_get()
    frame = {}
    for o in objects:
        ev = o.evaluated_get(dg)
        me = ev.to_mesh()
        frame[o.name] = [[round(c, 6) for c in v.co] for v in me.vertices]
        ev.to_mesh_clear()
    truth[str(f)] = frame

scene.frame_set(1)
os.makedirs(OUT, exist_ok=True)
with open(os.path.join(OUT, "timemod3_%s.json" % SUFFIX), "w") as fp:
    json.dump(truth, fp, separators=(",", ":"), sort_keys=True)
    fp.write("\n")
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "timemod3_%s.blend" % SUFFIX), compress=True, relative_remap=False)
