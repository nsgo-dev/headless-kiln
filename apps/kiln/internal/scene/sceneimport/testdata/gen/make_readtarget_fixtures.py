# Builds testdata/nodereads/readtarget_b52.blend, meshes whose Shrinkwrap, Mesh Deform, Surface Deform, Data Transfer and Vertex Weight Proximity modifiers read a barrel that its own modifiers or shape keys shape, over the scene's frames 1 to 6. The barrels are: Mirrored, half of one under a Mirror modifier; Subdivided, under a Subdivision modifier; Keyed, a shape key's value keyed; Posed, by the keyed bone of the armature Rig; and Dressed, half of one with the keyed shape key, a Mirror modifier and Rig's bone. "<reader> <barrel>" is an icosahedron whose modifier reads that barrel: Nearest, Project, Vertex and Normal are Shrinkwraps by each method, Nearest outside the surface; Cage and Grid Mesh Deforms with a static and a dynamic bind; Surface a Surface Deform; Weights and Normals Data Transfers of vertex weights and custom normals, and Near a proximity to the faces, a Displace after each of those three moving the vertices by the weights or along the normals. The binds are made at frame 3, the upper halves of Mirrored and Subdivided moved after that, and the file is saved at frame 4. readtarget_b52.json.gz records each reader's vertices, in its own space, as Blender evaluates them at every frame of the range and at frame 0, where Blender's glTF exporter poses the scene.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_readtarget_fixtures.py -- <testdata dir>/nodereads
import bpy
import gzip
import json
import math
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

blendscrub.install()

OUT = sys.argv[sys.argv.index("--") + 1]
BIND = 3

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
scene.render.fps = 24
scene.frame_start, scene.frame_end = 1, 6


def add(name, data=None):
    o = bpy.data.objects.new(name, data)
    scene.collection.objects.link(o)
    return o


def mesh(name, verts, faces):
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, [], faces)
    return add(name, me)


def linear(owner):
    for layer in owner.animation_data.action.layers:
        for strip in layer.strips:
            for bag in strip.channelbags:
                for fc in bag.fcurves:
                    for kp in fc.keyframe_points:
                        kp.interpolation = "LINEAR"


def key(owner, path, target, prop, to):
    """Keys path of the ID owner, target's prop, from what it is to to, linearly."""
    owner.keyframe_insert(path, frame=1)
    setattr(target, prop, to)
    owner.keyframe_insert(path, frame=6)
    linear(owner)


def barrel(name, half=False):
    """A closed barrel about Z, or its half on the +X side open at X = 0, its vertices weighted in Bone by height."""
    rings, n = ((-1.1, 0.8), (-0.3, 1.2), (0.5, 1.1), (1.2, 0.7)), 5 if half else 8
    verts = []
    for z, r in rings:
        for i in range(n):
            a = math.pi * (i / 4 - 0.5)
            verts.append((0 if half and i in (0, 4) else r * math.cos(a), r * math.sin(a), z))
    faces = [tuple(reversed(range(n))), tuple(range(3 * n, 4 * n))]
    for k in range(3):
        for i in range(n - 1 if half else n):
            j = (i + 1) % n
            faces.append((k * n + i, k * n + j, (k + 1) * n + j, (k + 1) * n + i))
    o = mesh(name, verts, faces)
    # Smooth, so that a point nearest an edge has one normal whichever face Blender takes it on.
    o.data.shade_smooth()
    g = o.vertex_groups.new(name="Bone")
    for i, v in enumerate(verts):
        g.add([i], round(0.5 + 0.35 * v[2] + 0.05 * v[1], 3), "REPLACE")
    o.location = (0.05, -0.1, 0.1)
    return o


def keyed(o):
    o.shape_key_add(name="Basis")
    k = o.shape_key_add(name="Wide", from_mix=False)
    for v in k.data:
        v.co = (v.co.x * 1.4, v.co.y * 1.1, v.co.z * 0.9 + 0.2)
    k.value = 0
    key(o.data.shape_keys, 'key_blocks["Wide"].value', k, "value", 1)
    return o


rig = add("Rig", bpy.data.armatures.new("Rig"))
bpy.context.view_layer.objects.active = rig
bpy.ops.object.mode_set(mode="EDIT")
b = rig.data.edit_bones.new("Bone")
b.head, b.tail = (0, 0, -1), (0, 0, 1)
bpy.ops.object.mode_set(mode="OBJECT")
bone = rig.pose.bones["Bone"]
bone.rotation_mode = "XYZ"
key(rig, 'pose.bones["Bone"].rotation_euler', bone, "rotation_euler", (0.5, 0.3, 0.2))


def rigged(o):
    o.modifiers.new("Armature", "ARMATURE").object = rig
    return o


mirrored = barrel("Mirrored", True)
mirrored.modifiers.new("Mirror", "MIRROR")
subdivided = barrel("Subdivided")
subdivided.modifiers.new("Subdivision", "SUBSURF").levels = 1
dressed = keyed(barrel("Dressed", True))
dressed.modifiers.new("Mirror", "MIRROR")
barrels = (mirrored, subdivided, keyed(barrel("Keyed")), rigged(barrel("Posed")), rigged(dressed))
scene.frame_set(BIND)

T = (1 + math.sqrt(5)) / 2
ICO = [(-1, T, 0), (1, T, 0), (-1, -T, 0), (1, -T, 0), (0, -1, T), (0, 1, T), (0, -1, -T), (0, 1, -T), (T, 0, -1), (T, 0, 1), (-T, 0, -1), (-T, 0, 1)]
FACES = [(0, 11, 5), (0, 5, 1), (0, 1, 7), (0, 7, 10), (0, 10, 11), (1, 5, 9), (5, 11, 4), (11, 10, 2), (10, 7, 6), (7, 1, 8), (3, 9, 4), (3, 4, 2), (3, 2, 6), (3, 6, 8), (3, 8, 9), (4, 9, 5), (2, 4, 11), (6, 2, 10), (8, 6, 7), (9, 8, 1)]


def icosahedron(name, r, weight):
    o = mesh(name, [tuple(c * r / math.hypot(1, T) for c in v) for v in ICO], FACES)
    o.data.shade_smooth()
    o.vertex_groups.new(name="Bone").add(range(12), weight, "REPLACE")
    o.location, o.rotation_euler = (0, 0.05, 0), (0.1, 0.2, 0.3)
    return o


def displace(o, **settings):
    md = o.modifiers.new("Displace", "DISPLACE")
    md.strength, md.mid_level = 0.5, 0
    for k, v in settings.items():
        setattr(md, k, v)


def bind(o, op):
    bpy.context.view_layer.update()
    with bpy.context.temp_override(object=o, active_object=o):
        op(modifier=o.modifiers[0].name)


def reader(kind, target):
    o = icosahedron(kind + " " + target.name, 0.6 if kind in ("Cage", "Grid", "Surface") else 1.6, 0 if kind == "Weights" else 1)
    if kind in ("Nearest", "Project", "Vertex", "Normal"):
        md = o.modifiers.new(kind, "SHRINKWRAP")
        md.target = target
        md.wrap_method = {"Nearest": "NEAREST_SURFACEPOINT", "Project": "PROJECT", "Vertex": "NEAREST_VERTEX", "Normal": "TARGET_PROJECT"}[kind]
        if kind == "Nearest":
            md.wrap_mode, md.offset = "OUTSIDE_SURFACE", 0.1
        if kind == "Project":
            md.use_negative_direction = True
    elif kind in ("Cage", "Grid"):
        md = o.modifiers.new(kind, "MESH_DEFORM")
        md.object, md.precision, md.use_dynamic_bind = target, 2, kind == "Grid"
        bind(o, bpy.ops.object.meshdeform_bind)
        assert md.is_bound, o.name
    elif kind == "Surface":
        md = o.modifiers.new(kind, "SURFACE_DEFORM")
        md.target = target
        bind(o, bpy.ops.object.surfacedeform_bind)
        assert md.is_bound, o.name
    elif kind == "Weights":
        md = o.modifiers.new(kind, "DATA_TRANSFER")
        md.object, md.use_vert_data, md.data_types_verts, md.vert_mapping = target, True, {"VGROUP_WEIGHTS"}, "POLYINTERP_NEAREST"
        displace(o, vertex_group="Bone", direction="Z")
    elif kind == "Normals":
        md = o.modifiers.new(kind, "DATA_TRANSFER")
        md.object, md.use_loop_data, md.data_types_loops, md.loop_mapping = target, True, {"CUSTOM_NORMAL"}, "POLYINTERP_NEAREST"
        displace(o, direction="CUSTOM_NORMAL")
    else:
        md = o.modifiers.new(kind, "VERTEX_WEIGHT_PROXIMITY")
        md.vertex_group, md.target, md.proximity_mode, md.proximity_geometry, md.min_dist, md.max_dist = "Bone", target, "GEOMETRY", {"FACE"}, 0, 1.5
        displace(o, vertex_group="Bone", direction="Z")
    return o


KINDS = ("Nearest", "Project", "Vertex", "Normal", "Cage", "Grid", "Surface", "Weights", "Normals", "Near")
readers = [reader(k, t) for t in barrels for k in KINDS]
for o in (mirrored, subdivided):
    for v in o.data.vertices:
        if v.co.z > 0:
            v.co = (v.co.x * 1.2, v.co.y + 0.15, v.co.z + 0.25)
    o.data.update()
truth = {}
for f in [0, *range(scene.frame_start, scene.frame_end + 1)]:
    scene.frame_set(f)
    dg = bpy.context.evaluated_depsgraph_get()
    frame = {}
    for o in readers:
        ev = o.evaluated_get(dg)
        m = ev.to_mesh()
        frame[o.name] = [[round(c, 6) for c in v.co] for v in m.vertices]
        ev.to_mesh_clear()
    truth[str(f)] = frame
for o in readers:
    moved = max(abs(a - b) for v, w in zip(o.data.vertices, truth["3"][o.name]) for a, b in zip(v.co, w))
    print("@", o.name, "%.3f" % moved, truth["1"][o.name] != truth["6"][o.name])

scene.frame_set(4)
os.makedirs(OUT, exist_ok=True)
with gzip.GzipFile(os.path.join(OUT, "readtarget_b52.json.gz"), "wb", mtime=0) as fp:
    fp.write((json.dumps(truth, separators=(",", ":"), sort_keys=True) + "\n").encode())
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "readtarget_b52.blend"), compress=True, relative_remap=False)
