# Builds testdata/parentdeform_b52.blend, objects that a lattice parent deforms and a curve parent moves along its path over frames 1 to 12, and parentdeform_b52.json, each object's world matrix and evaluated vertices in its own space as Blender evaluates them at frame 0, which the importer poses, and at frames 1, 4, 8 and 12. Caged hangs from Cage, a lattice parent with edited points that its action moves; Wander hangs from Pen, a still lattice, and its action moves it through it; Rider hangs from Track, a curve with Path Animation, Follow and Radius whose path time its data's action keys, and its own action moves it a little, with Pillion below it; Parked hangs from Rail, a curve with Follow only at a still path time, by its -Y and X axes.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_parentdeform_fixtures.py -- <testdata dir>
import json
import os
import sys

import bpy

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

OUT = sys.argv[sys.argv.index("--") + 1]
bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
sc = bpy.context.scene
sc.render.fps = 24
sc.frame_start, sc.frame_end = 1, 12
bpy.context.preferences.edit.keyframe_new_interpolation_type = "LINEAR"


def link(ob):
    sc.collection.objects.link(ob)
    return ob


def mesh(name, n=3, size=0.6):
    """A grid of n by n vertices across size, its quads in a plane tipped out of XY so every axis varies."""
    me = bpy.data.meshes.new(name)
    vs = [((i / (n - 1) - 0.5) * size, (j / (n - 1) - 0.5) * size, 0.2 * (i - j) / (n - 1)) for j in range(n) for i in range(n)]
    fs = [(j * n + i, j * n + i + 1, (j + 1) * n + i + 1, (j + 1) * n + i) for j in range(n - 1) for i in range(n - 1)]
    me.from_pydata(vs, [], fs)
    return link(bpy.data.objects.new(name, me))


def keys(target, path, values, frames=(1, 12)):
    """Keys target's path at frames to values, linearly."""
    for f, v in zip(frames, values):
        setattr(target, path, v)
        target.keyframe_insert(path, frame=f)


def lattice(name, loc, edit):
    lt = bpy.data.lattices.new(name)
    lt.points_u = lt.points_v = lt.points_w = 3
    if edit:
        for i, p in enumerate(lt.points):
            if i % 4 == 0:
                p.co_deform = (p.co.x * 1.4, p.co.y + 0.1, p.co.z + 0.25)
    ob = link(bpy.data.objects.new(name, lt))
    ob.location, ob.scale = loc, (1.5, 1.5, 1.5)
    return ob


cage = lattice("Cage", (0, 0, 0), True)
keys(cage, "location", [(0, 0, 0), (1, 0.5, 0)])
caged = mesh("Caged")
caged.parent, caged.parent_type, caged.location = cage, "LATTICE", (0.1, 0, 0.05)

pen = lattice("Pen", (4, 0, 0), True)
wander = mesh("Wander", size=0.4)
wander.parent, wander.parent_type = pen, "LATTICE"
keys(wander, "location", [(-0.5, -0.2, 0), (0.5, 0.3, 0.2)])


def path(name, loc, pts, follow, radius):
    cu = bpy.data.curves.new(name, "CURVE")
    cu.dimensions = "3D"
    cu.use_path, cu.use_path_follow, cu.use_radius = True, follow, radius
    cu.path_duration = 12
    s = cu.splines.new("POLY")
    s.points.add(len(pts) - 1)
    for i, (p, tilt, r) in enumerate(pts):
        s.points[i].co, s.points[i].tilt, s.points[i].radius = (*p, 1), tilt, r
    ob = link(bpy.data.objects.new(name, cu))
    ob.location, ob.rotation_euler = loc, (0, 0, 0.4)
    return ob


track = path("Track", (0, 5, 0), [((0, 0, 0), 0, 1), ((2, 0, 0), 0, 1.5), ((3, 2, 1), 0.7, 1), ((3, 4, 0), 0, 0.8)], True, True)
keys(track.data, "eval_time", [0, 12])
rider = mesh("Rider", size=0.3)
rider.parent = track
keys(rider, "location", [(0.2, 0, 0), (0.2, 0.3, 0.1)])
pillion = mesh("Pillion", size=0.2)
pillion.parent, pillion.location = rider, (0, 0, 0.3)

rail = path("Rail", (6, 5, 0), [((0, 0, 0), 0, 1), ((0, 3, 1), 0.4, 1), ((2, 4, 1), 0, 1)], True, False)
rail.data.eval_time = 5
parked = mesh("Parked", size=0.3)
parked.parent, parked.location = rail, (0.1, 0.2, 0)
parked.track_axis, parked.up_axis = "NEG_Y", "X"

sc.frame_set(1)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "parentdeform_b52.blend"), compress=True)

out = {"version": bpy.app.version_string, "frames": {}}
for f in (0, 1, 4, 8, 12):
    sc.frame_set(f)
    dg = bpy.context.evaluated_depsgraph_get()
    objs = {}
    for ob in sc.objects:
        if ob.type != "MESH":
            continue
        e = ob.evaluated_get(dg)
        objs[ob.name] = {"world": [list(r) for r in e.matrix_world], "verts": [list(v.co) for v in e.data.vertices]}
    out["frames"][str(f)] = objs
with open(os.path.join(OUT, "parentdeform_b52.json"), "w") as fh:
    json.dump(out, fh, indent=0, sort_keys=True)
