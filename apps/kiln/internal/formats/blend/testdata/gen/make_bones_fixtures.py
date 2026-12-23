# Builds the armature fixtures of testdata/deform, each a .blend file and a .json of what Blender 5.2 does with it, recorded through bpy alone so the importer can be held to Blender's own deformation:
#
#   bones_<suffix>: one armature per bone inheritance setting (Inherit Rotation on and off with each Inherit Scale mode, and Local Location off), each a chain G > P > C > T whose bone C carries the setting, posed and keyed so its parents turn and scale, and a box the armature deforms along the chain.
#
# The .json holds, at each frame of the scene, where Blender puts every vertex of each deformed mesh in the world, in its vertex order, with the frame the file is saved on.
#
#   timeout 300 Blender -b --factory-startup --disable-autoexec --python make_bones_fixtures.py -- <testdata dir>/deform <suffix> [fixture]
import bmesh
import bpy
import json
import os
import sys

from mathutils import Vector

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = os.path.abspath(args[0]), args[1]
ONLY = args[2] if len(args) > 2 else None
FRAMES = range(1, 5)
SAVED = 3


def reset():
    bpy.ops.wm.read_factory_settings(use_empty=True)
    bpy.context.preferences.filepaths.save_version = 0
    sc = bpy.context.scene
    sc.render.fps = 24
    sc.frame_start, sc.frame_end = FRAMES[0], FRAMES[-1]
    return sc


def link(ob):
    bpy.context.scene.collection.objects.link(ob)
    return ob


def box(name, size, rings, at):
    # A box of the given size, centred at at, cut across its length (Y) into rings loops so it bends along it.
    bm = bmesh.new()
    bmesh.ops.create_cube(bm, size=1.0)
    for v in bm.verts:
        v.co = Vector((v.co.x * size[0] + at[0], v.co.y * size[1] + at[1], v.co.z * size[2] + at[2]))
    for k in range(1, rings + 1):
        y = at[1] - size[1] / 2 + size[1] * k / (rings + 1)
        geom = bm.verts[:] + bm.edges[:] + bm.faces[:]
        bmesh.ops.bisect_plane(bm, geom=geom, plane_co=(0, y, 0), plane_no=(0, 1, 0))
    me = bpy.data.meshes.new(name)
    bm.to_mesh(me)
    bm.free()
    return link(bpy.data.objects.new(name, me))


def tent_groups(ob, names, starts):
    # Weighs each vertex between the bones whose spans along Y start at starts, falling linearly from each bone's middle to its neighbours'.
    mids = [starts[i] + 0.5 * (starts[i + 1] - starts[i]) for i in range(len(names))]
    groups = [ob.vertex_groups.new(name=n) for n in names]
    for v in ob.data.vertices:
        y = v.co.y
        if y <= mids[0]:
            groups[0].add([v.index], 1.0, "REPLACE")
            continue
        if y >= mids[-1]:
            groups[-1].add([v.index], 1.0, "REPLACE")
            continue
        for i in range(len(mids) - 1):
            if mids[i] <= y <= mids[i + 1]:
                t = (y - mids[i]) / (mids[i + 1] - mids[i])
                groups[i].add([v.index], round(1 - t, 4), "REPLACE")
                groups[i + 1].add([v.index], round(t, 4), "REPLACE")
                break


def key_pose(rig, frames):
    # Keys each named pose bone's channels at each frame: frames maps a frame to {bone: (location, euler, scale)}.
    for f, bones in frames.items():
        for name, (loc, rot, scale) in bones.items():
            pb = rig.pose.bones[name]
            pb.rotation_mode = "XYZ"
            pb.location, pb.rotation_euler, pb.scale = loc, rot, scale
            for path in ("location", "rotation_euler", "scale"):
                pb.keyframe_insert(path, frame=f)


# Each inheritance case: its name, Inherit Rotation, Inherit Scale and Local Location of bone C, whether bone G scales unevenly (so P's pose shears), whether C turns from its own pose, and whether C's rest is turned from P's. A case Blender poses with a shear glTF cannot hold is marked so.
INHERIT = [
    ("Full", True, "FULL", True, True, True, True),
    ("FixShear", True, "FIX_SHEAR", True, True, False, True),
    ("Average", True, "AVERAGE", True, True, True, True),
    ("None", True, "NONE", True, True, True, True),
    ("NoneLegacy", True, "NONE_LEGACY", True, False, True, True),
    ("Aligned", True, "ALIGNED", True, True, True, True),
    ("NoRotFull", False, "FULL", True, True, False, False),
    ("NoRotFixShear", False, "FIX_SHEAR", True, True, False, True),
    ("NoRotAverage", False, "AVERAGE", True, True, True, True),
    ("NoRotNone", False, "NONE", True, True, True, True),
    ("NoRotNoneLegacy", False, "NONE_LEGACY", True, True, True, True),
    ("NoRotAligned", False, "ALIGNED", True, True, True, True),
    ("NoLocal", True, "FULL", False, True, True, True),
    ("NoRotNoLocal", False, "NONE", False, True, True, True),
    # Fix Shear under a sheared parent with C turned leaves C sheared in the armature's space too.
    ("ShearFixShear", True, "FIX_SHEAR", True, True, True, True),
]


def build_inherit():
    for i, (name, rot, scale, local, uneven, turns, turned) in enumerate(INHERIT):
        x = 3.0 * i
        arm = bpy.data.armatures.new("Inh%sData" % name)
        rig = link(bpy.data.objects.new("Inh" + name, arm))
        rig.location = (x, 0, 0)
        bpy.context.view_layer.objects.active = rig
        bpy.ops.object.mode_set(mode="EDIT")
        g = arm.edit_bones.new("G")
        g.head, g.tail, g.roll = (0, 0, 0), (0, 1, 0), 0.2
        p = arm.edit_bones.new("P")
        p.head, p.tail, p.roll, p.parent = (0, 1.05, 0), (0, 2, 0), 0.0, g
        c = arm.edit_bones.new("C")
        c.parent = p
        if turned:
            c.head, c.tail, c.roll = (0.1, 2.1, 0), (0.15, 3, 0.25), 0.5
        else:
            c.head, c.tail, c.roll = (0, 2.1, 0), (0, 3, 0), 0.0
        t = arm.edit_bones.new("T")
        t.head, t.tail, t.parent, t.use_connect = c.tail, c.tail + Vector((0.1, 1, -0.2)), c, True
        bpy.ops.object.mode_set(mode="OBJECT")
        b = arm.bones["C"]
        b.use_inherit_rotation, b.inherit_scale, b.use_local_location = rot, scale, local
        frames = {}
        for f in FRAMES:
            k = f - 1
            gs = (1 + 0.15 * k, 1 - 0.1 * k, 1 + 0.25 * k) if uneven else (1 + 0.1 * k,) * 3
            frames[f] = {
                "G": ((0, 0.05 * k, 0), (0.1 * k, 0.2 - 0.05 * k, 0.15 * k), gs),
                "P": ((0.02 * k, 0, -0.03 * k), (0.3 - 0.1 * k, 0.2 * k, 0.4 + 0.05 * k), (1.2 - 0.05 * k, 0.8 + 0.1 * k, 1.1)),
                "C": ((0.1, 0.05 * k, -0.08), (0.2 * k - 0.1, 0.1, 0.3 - 0.1 * k) if turns else (0, 0, 0), (0.9, 1.1 + 0.05 * k, 1.2)),
                "T": ((0, 0, 0), (0.25, -0.1 * k, 0.2), (1, 1, 1)),
            }
        key_pose(rig, frames)
        ob = box("InhMesh" + name, (0.4, 4.1, 0.4), 15, (x, 2.05, 0))
        tent_groups(ob, ["G", "P", "C", "T"], [0, 1.05, 2.1, 3, 4.1])
        m = ob.modifiers.new("Armature", "ARMATURE")
        m.object = rig


FIXTURES = {"bones": build_inherit}


def world_deformed(ob):
    deps = bpy.context.evaluated_depsgraph_get()
    ev = ob.evaluated_get(deps)
    me = ev.to_mesh()
    out = [[round(x, 6) + 0.0 for x in ev.matrix_world @ v.co] for v in me.vertices]
    ev.to_mesh_clear()
    return out


def save(name):
    sc = bpy.context.scene
    path = os.path.join(OUT, "%s_%s" % (name, SUFFIX))
    truth = {"blender": bpy.app.version_string, "saved": SAVED, "frames": {}}
    for f in FRAMES:
        sc.frame_set(f)
        truth["frames"][str(f)] = {ob.name: world_deformed(ob) for ob in sc.objects if ob.type == "MESH"}
    sc.frame_set(SAVED)
    bpy.ops.wm.save_as_mainfile(filepath=path + ".blend", compress=True)
    if os.path.exists(path + ".blend1"):
        os.remove(path + ".blend1")
    with open(path + ".json", "w") as fh:
        json.dump(truth, fh, separators=(",", ":"))
        fh.write("\n")


os.makedirs(OUT, exist_ok=True)
for name, build in FIXTURES.items():
    if ONLY and name != ONLY:
        continue
    reset()
    build()
    save(name)
