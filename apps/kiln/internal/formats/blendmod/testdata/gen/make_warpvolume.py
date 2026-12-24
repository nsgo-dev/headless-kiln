# Builds testdata/warpvolume_b52.blend, grids under Warp modifiers with Preserve Volume, between objects and bones turned, scaled unevenly and mirrored, so the transform between them shears, with every falloff type, a vertex group, a texture and strengths past 1 and below 0; and warpvolume_b52.json.gz, where Blender moves every vertex of each mesh object, in the object's own space and vertex order, so blendmod's Warp can be held to Blender's.
#
#   timeout 120 Blender -b --factory-startup --python make_warpvolume.py -- <blendmod testdata dir>
import bpy
import gzip
import json
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

OUT = os.path.abspath(sys.argv[sys.argv.index("--") + 1])
bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
row = [0]


def link(ob):
    scene.collection.objects.link(ob)
    return ob


def grid_mesh(name, n=8, size=2.0):
    verts, faces = [], []
    for j in range(n + 1):
        for i in range(n + 1):
            x, y = size * i / n - size / 2, size * j / n - size / 2
            verts.append((x, y, 0.1 * x * y))
    for j in range(n):
        for i in range(n):
            a = j * (n + 1) + i
            faces.append((a, a + 1, a + n + 2, a + n + 1))
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, [], faces)
    return me


def empty(name, loc, rot=(0, 0, 0), scale=(1, 1, 1)):
    e = link(bpy.data.objects.new(name, None))
    e.location, e.rotation_euler, e.scale = loc, rot, scale
    return e


def warped(name, src=None, dst=None, turn=(0.2, -0.1, 0.3), scale=(1.1, 0.9, 1.2), **settings):
    """A grid of its own on a row, itself turned and scaled unless turn and scale say otherwise, under a Warp modifier with Preserve Volume from src to dst, each (location, rotation, scale) relative to the grid's place, and the settings given."""
    k = row[0]
    row[0] += 1
    loc = (3.5 * (k % 6), 3.5 * (k // 6), 0)
    ob = link(bpy.data.objects.new(name, grid_mesh(name + "Mesh")))
    ob.location, ob.rotation_euler, ob.scale = loc, turn, scale
    m = ob.modifiers.new("Warp", "WARP")
    m.use_volume_preserve = True
    for key, spec in (("object_from", src), ("object_to", dst)):
        if spec is not None:
            l, r, s = spec
            setattr(m, key, empty(name + key[7:].title(), tuple(a + b for a, b in zip(loc, l)), r, s))
    for key, val in settings.items():
        setattr(m, key, val)
    return ob, m


TURNED = ((0.2, -0.1, 0.1), (0.1, 0.3, -0.2), (1, 1, 1))
TARGET = ((0.5, 0.2, 0.6), (0.6, -0.3, 0.9), (1, 1, 1))
SHEAR = ((0.4, -0.3, 0.5), (0.5, 0.2, 1.1), (1.4, 0.7, 1.1))

warped("WarpVolRotate", TURNED, TARGET, falloff_type="NONE", strength=0.6)
warped("WarpVolPlain", ((0, 0, 0), (0, 0, 0), (1, 1, 1)), ((0.3, 0.1, 0.4), (0, 0, 1.2), (1, 1, 1)), turn=(0, 0, 0), scale=(1, 1, 1), falloff_type="NONE", strength=0.5)
warped("WarpVolShear", ((0.2, -0.1, 0.1), (0.3, 0.6, -0.2), (0.8, 1.3, 1.0)), SHEAR, falloff_type="SMOOTH", falloff_radius=2.4)
warped("WarpVolSlightShear", TURNED, ((0.5, 0.2, 0.6), (0.4, 0.3, 0.9), (1.02, 1.0, 0.99)), falloff_type="NONE", strength=0.7)
warped("WarpVolMirror", TURNED, ((0.3, 0.2, 0.4), (0.2, 0.1, 0.5), (-1.1, 0.9, 1.0)), falloff_type="NONE", strength=0.45)
warped("WarpVolHalfTurn", ((0, 0, 0), (0, 0, 0), (1, 1, 1)), ((0.2, 0, 0.3), (0.1, 0.05, 3.05), (1, 1, 1)), falloff_type="LINEAR", falloff_radius=3.0)
warped("WarpVolOver", TURNED, SHEAR, falloff_type="NONE", strength=1.4)
warped("WarpVolNegative", TURNED, SHEAR, falloff_type="NONE", strength=-0.5)
for kind in ("CURVE", "SHARP", "ROOT", "CONSTANT", "SPHERE", "INVERSE_SQUARE"):
    ob, m = warped("WarpVol" + kind.title().replace("_", ""), TURNED, SHEAR, falloff_type=kind, falloff_radius=1.8, strength=0.9)
    if kind == "CURVE":
        cv = m.falloff_curve.curves[0]
        cv.points[0].location, cv.points[-1].location = (0, 0.1), (1, 0.7)
        cv.points.new(0.4, 0.9)
        m.falloff_curve.update()

ob, m = warped("WarpVolGroup", TURNED, SHEAR, falloff_type="NONE")
g = ob.vertex_groups.new(name="Grip")
for v in ob.data.vertices:
    g.add([v.index], round(min(max((v.co.x + 1) / 2, 0), 1), 3), "REPLACE")
m.vertex_group = "Grip"
ob, m = warped("WarpVolGroupInvert", TURNED, SHEAR, falloff_type="SMOOTH", falloff_radius=2.5)
g = ob.vertex_groups.new(name="Grip")
for v in ob.data.vertices:
    g.add([v.index], round(min(max((v.co.y + 1) / 2, 0), 1), 3), "REPLACE")
m.vertex_group, m.invert_vertex_group = "Grip", True

ob, m = warped("WarpVolTexture", TURNED, SHEAR, falloff_type="NONE", strength=0.9)
tex = bpy.data.textures.new("WarpVolClouds", "CLOUDS")
tex.noise_scale = 0.6
m.texture = tex

# Bones as source and target: their posed matrices, at their heads, turned and scaled unevenly.
arm = bpy.data.armatures.new("WarpVolRigData")
rig = link(bpy.data.objects.new("WarpVolRig", arm))
rig.location, rig.rotation_euler = (3.5 * (row[0] % 6) + 0.3, 3.5 * (row[0] // 6) - 0.2, 0.1), (0, 0, 0.4)
bpy.context.view_layer.objects.active = rig
bpy.ops.object.mode_set(mode="EDIT")
b = arm.edit_bones.new("Root")
b.head, b.tail = (0, 0, 0), (0, 0, 1)
c = arm.edit_bones.new("Tip")
c.head, c.tail, c.parent = (0, 0, 1), (0.5, 0, 1.5), b
bpy.ops.object.mode_set(mode="OBJECT")
pb = rig.pose.bones["Root"]
pb.rotation_mode, pb.rotation_euler = "XYZ", (0.3, 0, 0.2)
pc = rig.pose.bones["Tip"]
pc.location, pc.rotation_quaternion, pc.scale = (0.1, 0.2, 0), (0.9, 0.2, 0.1, 0.3), (1.3, 0.8, 1.1)
ob, m = warped("WarpVolBones", falloff_type="SMOOTH", falloff_radius=3.0, strength=0.8)
m.object_from, m.bone_from, m.object_to, m.bone_to = rig, "Root", rig, "Tip"

deps = bpy.context.evaluated_depsgraph_get()
golden = {"deformed": {}}
for ob in scene.objects:
    if ob.type != "MESH":
        continue
    ev = ob.evaluated_get(deps)
    me = ev.to_mesh()
    golden["deformed"][ob.name] = [[round(x, 6) + 0.0 for x in v.co] for v in me.vertices]
    ev.to_mesh_clear()

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "warpvolume_b52.blend"), compress=True)
with gzip.open(os.path.join(OUT, "warpvolume_b52.json.gz"), "wt", compresslevel=9) as fh:
    json.dump(golden, fh, separators=(",", ":"), sort_keys=True)
