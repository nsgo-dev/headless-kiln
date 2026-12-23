# Builds testdata/deform/latticeobj_<suffix>.blend, meshes deformed by Lattice modifiers whose lattice objects carry modifiers of their own (hooks, an armature over the lattice's vertex groups, a cast, a stack of them, one off in the viewport) or have Outside set with inner points edited after; and latticeobj_<suffix>.json, where Blender moves every vertex of each mesh object, in the object's own space and vertex order.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_latticeobj_fixtures.py -- <testdata dir>/deform <suffix>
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
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
placed = [0]
movers = []


def link(ob):
    scene.collection.objects.link(ob)
    return ob


def setup(name, res=(3, 3, 3), interp="KEY_BSPLINE"):
    """A lattice of res points turned and scaled about a ball that a Lattice modifier deforms by it, the pair placed on a row."""
    k = placed[0]
    placed[0] += 1
    loc = Vector((4 * (k % 5), 4 * (k // 5), 0))
    lt = bpy.data.lattices.new(name + "Lattice")
    lt.points_u, lt.points_v, lt.points_w = res
    lt.interpolation_type_u = lt.interpolation_type_v = lt.interpolation_type_w = interp
    lat = link(bpy.data.objects.new(name + "Lattice", lt))
    lat.location, lat.rotation_euler, lat.scale = loc, (0.2, -0.1, 0.3), (2.4, 2.0, 2.2)
    me = bpy.data.meshes.new(name)
    bm = bmesh.new()
    bmesh.ops.create_uvsphere(bm, u_segments=16, v_segments=10, radius=0.9)
    bm.to_mesh(me)
    bm.free()
    ob = link(bpy.data.objects.new(name, me))
    ob.location, ob.rotation_euler = loc + Vector((0.1, -0.1, 0.05)), (0.0, 0.3, 0.1)
    m = ob.modifiers.new("Lattice", "LATTICE")
    m.object = lat
    bpy.context.view_layer.update()
    return lat


def hook(lat, indices, at, by, rot=(0, 0, 0), **props):
    """Hooks lattice points to an empty at the lattice-space point at, which is moved by by and turned by rot once every hook is set."""
    bpy.context.view_layer.update()
    e = link(bpy.data.objects.new(lat.name + "Hook", None))
    e.location = lat.matrix_world @ Vector(at)
    bpy.context.view_layer.update()
    m = lat.modifiers.new("Hook", "HOOK")
    m.object = e
    m.vertex_indices_set(indices)
    m.matrix_inverse = (lat.matrix_world.inverted() @ e.matrix_world).inverted()
    m.center = at
    for k, v in props.items():
        setattr(m, k, v)
    movers.append((e, by, rot))
    return m


def rig(lat):
    """An armature of two bones over the lattice, bent at the second, deforming it through the lattice's vertex groups Root and Tip, weighted along its U axis."""
    arm = bpy.data.armatures.new(lat.name + "Rig")
    ob = link(bpy.data.objects.new(lat.name + "Rig", arm))
    ob.location = lat.location
    bpy.context.view_layer.objects.active = ob
    bpy.ops.object.mode_set(mode="EDIT")
    root = arm.edit_bones.new("Root")
    root.head, root.tail = (-1.2, 0, 0), (0, 0, 0)
    tip = arm.edit_bones.new("Tip")
    tip.head, tip.tail, tip.parent = (0, 0, 0), (1.2, 0, 0), root
    bpy.ops.object.mode_set(mode="OBJECT")
    tip_pose = ob.pose.bones["Tip"]
    tip_pose.rotation_mode = "XYZ"
    tip_pose.rotation_euler = (0.0, 0.0, 0.6)
    ob.pose.bones["Root"].location = (0.0, 0.1, 0.05)
    groups = {n: lat.vertex_groups.new(name=n) for n in ("Root", "Tip")}
    pu = lat.data.points_u
    for i in range(len(lat.data.points)):
        u = (i % pu) / (pu - 1)
        groups["Root"].add([i], round(1 - u, 3), "REPLACE")
        groups["Tip"].add([i], round(u, 3), "REPLACE")
    m = lat.modifiers.new("Armature", "ARMATURE")
    m.object = ob
    return m


lat = setup("LatHook")
hook(lat, [26, 25, 23], (0.5, 0.5, 0.5), (0.3, 0.2, 0.5), (0.3, 0.0, 0.4))

lat = setup("LatHookFalloff", (4, 4, 4), "KEY_LINEAR")
hook(lat, [42, 41, 38, 26, 21], (0.5, 0.5, 0.5), (0.0, -0.4, 0.6), falloff_type="SMOOTH", falloff_radius=1.6, strength=0.7)

lat = setup("LatArmature", (4, 3, 3))
rig(lat)

lat = setup("LatArmatureMasked", (4, 3, 3))
m = rig(lat)
mask = lat.vertex_groups.new(name="Mask")
for i in range(len(lat.data.points)):
    mask.add([i], 0.5 if i % 2 else 1.0, "REPLACE")
m.vertex_group, m.invert_vertex_group = "Mask", True

lat = setup("LatCast", (3, 3, 4), "KEY_CARDINAL")
c = lat.modifiers.new("Cast", "CAST")
c.factor, c.cast_type = 0.6, "SPHERE"

lat = setup("LatStack", (4, 3, 3))
rig(lat)
hook(lat, [0, 4, 8], (-0.5, -0.5, -0.5), (-0.2, 0.0, -0.4))
off = lat.modifiers.new("Off", "CAST")
off.factor, off.show_viewport = 1.0, False

# Outside: inner points are recomputed when the setting is turned on, then one is edited by hand, and a hook moves the outer ones.
lat = setup("LatOutside", (4, 4, 4))
lat.data.points[5].co_deform = Vector(lat.data.points[5].co_deform) + Vector((0.1, 0.05, -0.2))
lat.data.use_outside = True
lat.data.points[21].co_deform = Vector(lat.data.points[21].co_deform) + Vector((0.12, -0.1, 0.15))
hook(lat, [48, 52, 56, 60, 21], (0.0, 0.0, 0.5), (0.0, 0.6, 0.9))

bpy.context.view_layer.update()
for e, by, rot in movers:
    e.location = e.location + Vector(by)
    e.rotation_euler = rot
bpy.context.view_layer.update()
dg = bpy.context.evaluated_depsgraph_get()
truth = {"blender": bpy.app.version_string, "deformed": {}}
for ob in scene.objects:
    if ob.type != "MESH":
        continue
    me = ob.evaluated_get(dg).to_mesh()
    truth["deformed"][ob.name] = [[round(c, 6) + 0.0 for c in v.co] for v in me.vertices]
    ob.evaluated_get(dg).to_mesh_clear()
os.makedirs(OUT, exist_ok=True)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "latticeobj_%s.blend" % SUFFIX), compress=True)
with open(os.path.join(OUT, "latticeobj_%s.json" % SUFFIX), "w") as f:
    json.dump(truth, f, separators=(",", ":"))
    f.write("\n")
