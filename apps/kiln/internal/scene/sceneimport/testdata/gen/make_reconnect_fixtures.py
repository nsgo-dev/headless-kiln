# Builds testdata/nodereads/reconnect_b52.blend, meshes whose modifiers connect their vertices anew over the scene's frames 1 to 6. The tetrahedron Cutter turns in the top of the cubes "Cut" and "Cut Rigged", a Boolean cutting it from each so that their vertices and faces keep their counts while the corners come to name other vertices; Turner turns less in "Turned", whose cut keeps its surface while the triangles of the face around it would come to lie over the hole; Slider moves along an edge of "Slid" and "Slid Rigged", whose cut keeps its surface and triangles while its vertices come to be listed in another order; the grids "Built" and "Built Rigged" gain faces by a Build modifier; and "Moved" is a grid that a Wave only moves. The rigged ones have a Vertex Weight Edit modifier that weighs every vertex by the bone and an Armature modifier last, whose armature Rig turns and moves its bone. The file is saved at frame 4. reconnect_b52.json records the corners of each mesh's triangles, three for each, in the world, as Blender evaluates them at every frame of the range.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_reconnect_fixtures.py -- <testdata dir>/nodereads
import bpy
import json
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

blendscrub.install()

OUT = sys.argv[sys.argv.index("--") + 1]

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
    o = add(name, me)
    o.vertex_groups.new(name="Bone").add(range(len(verts)), 1, "REPLACE")
    return o


def key(o, path, target, prop, values):
    """Keys path of o, target's prop, to values at frames 1 and 6, linearly."""
    for frame, v in zip((1, 6), values):
        setattr(target, prop, v)
        o.keyframe_insert(path, frame=frame)
    for layer in o.animation_data.action.layers:
        for strip in layer.strips:
            for bag in strip.channelbags:
                for fc in bag.fcurves:
                    for kp in fc.keyframe_points:
                        kp.interpolation = "LINEAR"


rig = add("Rig", bpy.data.armatures.new("Rig"))
bpy.context.view_layer.objects.active = rig
bpy.ops.object.mode_set(mode="EDIT")
b = rig.data.edit_bones.new("Bone")
b.head, b.tail = (0.1, 0, -0.5), (0.1, 0.2, 0.7)
bpy.ops.object.mode_set(mode="OBJECT")
bone = rig.pose.bones["Bone"]
bone.rotation_mode = "XYZ"
key(rig, 'pose.bones["Bone"].location', bone, "location", ((0.1, 0.2, -0.1), (0.3, 0.4, -0.2)))
key(rig, 'pose.bones["Bone"].rotation_euler', bone, "rotation_euler", ((0.2, 0.1, -0.1), (0.4, 0.3, -0.2)))

TETRAHEDRON = [(-0.7, -0.7, 1.5), (0, -0.6, 1.5), (-0.4, 0, 1.5), (-0.4, -0.4, 0.4)], [(0, 1, 2), (0, 3, 1), (1, 3, 2), (2, 3, 0)]
cutter, turner, slider = mesh("Cutter", *TETRAHEDRON), mesh("Turner", *TETRAHEDRON), mesh("Slider", *TETRAHEDRON)
key(turner, "rotation_euler", turner, "rotation_euler", ((0.05, 0.1, 0.2), (0.05, 0.1, 1.2)))
key(slider, "location", slider, "location", ((1.1, 0.1, 0), (1.2, 0.7, 0.1)))
key(cutter, "rotation_euler", cutter, "rotation_euler", ((0.05, 0.1, 0.2), (0.05, 0.1, 3)))


def cube(name, by):
    o = mesh(name, [(x, y, z) for z in (-1, 1) for y in (-1, 1) for x in (-1, 1)], [(0, 2, 3, 1), (4, 5, 7, 6), (0, 1, 5, 4), (2, 6, 7, 3), (0, 4, 6, 2), (1, 3, 7, 5)])
    md = o.modifiers.new("Boolean", "BOOLEAN")
    md.object, md.solver = by, "EXACT"
    return o


def grid(name):
    n = 4
    return mesh(name, [(x / 2, y / 2, 0) for y in range(n) for x in range(n)], [(y * n + x, y * n + x + 1, y * n + x + n + 1, y * n + x + n) for y in range(n - 1) for x in range(n - 1)])


def built(name):
    o = grid(name)
    md = o.modifiers.new("Build", "BUILD")
    md.frame_start, md.frame_duration = 0, 8
    return o


def rigged(o):
    # The Boolean leaves the vertices of its cut without weights.
    md = o.modifiers.new("Weights", "VERTEX_WEIGHT_EDIT")
    md.vertex_group, md.use_add, md.add_threshold, md.default_weight = "Bone", True, 0, 1
    o.modifiers.new("Armature", "ARMATURE").object = rig
    return o


moved = grid("Moved")
md = moved.modifiers.new("Wave", "WAVE")
md.height, md.width, md.narrowness, md.time_offset = 0.4, 1, 2, -10
readers = [cube("Cut", cutter), rigged(cube("Cut Rigged", cutter)), cube("Turned", turner), cube("Slid", slider), rigged(cube("Slid Rigged", slider)), built("Built"), rigged(built("Built Rigged")), moved]
truth = {}
for f in range(scene.frame_start, scene.frame_end + 1):
    scene.frame_set(f)
    dg = bpy.context.evaluated_depsgraph_get()
    frame = {}
    for o in readers:
        ev = o.evaluated_get(dg)
        m = ev.to_mesh()
        m.calc_loop_triangles()
        frame[o.name] = [[round(c, 6) for c in ev.matrix_world @ m.vertices[v].co] for t in m.loop_triangles for v in t.vertices]
        print("@", f, o.name, len(m.vertices), len(m.polygons), hash(tuple(v for p in m.polygons for v in p.vertices)) % 1000)
        ev.to_mesh_clear()
    truth[str(f)] = frame

scene.frame_set(4)
os.makedirs(OUT, exist_ok=True)
with open(os.path.join(OUT, "reconnect_b52.json"), "w") as fp:
    json.dump(truth, fp, separators=(",", ":"), sort_keys=True)
    fp.write("\n")
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "reconnect_b52.blend"), compress=True, relative_remap=False)
