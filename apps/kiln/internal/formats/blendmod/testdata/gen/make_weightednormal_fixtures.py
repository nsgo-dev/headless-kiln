# Builds testdata/weightednormal_b52.blend, bevelled boxes made lopsided whose Weighted Normal modifiers weigh by face area, corner angle and both, with and without Keep Sharp, at a weight that ranks the faces and one that does not, on a box shaded flat and one with every other face flat; and weightednormal_b52.json, the corner normals Blender evaluates for each, by object.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_weightednormal_fixtures.py -- <testdata dir>
import json
import os
import sys

import bmesh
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

MODES = (("Area", "FACE_AREA"), ("Angle", "CORNER_ANGLE"), ("AreaAngle", "FACE_AREA_WITH_ANGLE"))
row = [0]


def box(name, flat):
    """A unit box bevelled once, its +Y half stretched along X so its faces differ in area and angle, with the faces flat marks shaded flat."""
    me = bpy.data.meshes.new(name)
    bm = bmesh.new()
    bmesh.ops.create_cube(bm, size=1.0)
    bmesh.ops.bevel(bm, geom=bm.edges[:], offset=0.15, segments=1, affect="EDGES")
    for v in bm.verts:
        if v.co.y > 0:
            v.co.x *= 1.3
    bm.to_mesh(me)
    bm.free()
    for p in me.polygons:
        p.use_smooth = not flat(p.index)
    return me


for shading, flat in (("Flat", lambda i: True), ("Mixed", lambda i: i % 2 == 0)):
    for label, mode in MODES:
        for keep in (False, True):
            for weight in (50, 80):
                name = f"{shading}{label}{'Keep' if keep else ''}{weight}"
                ob = bpy.data.objects.new(name, box(name, flat))
                sc.collection.objects.link(ob)
                ob.location = (2 * (row[0] % 6), 2 * (row[0] // 6), 0)
                row[0] += 1
                m = ob.modifiers.new("WeightedNormal", "WEIGHTED_NORMAL")
                m.mode, m.keep_sharp, m.weight = mode, keep, weight

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "weightednormal_b52.blend"), compress=True)
dg = bpy.context.evaluated_depsgraph_get()
out = {"version": bpy.app.version_string, "cornerNormals": {}}
for ob in sc.objects:
    me = ob.evaluated_get(dg).data
    out["cornerNormals"][ob.name] = [[round(x, 6) for x in c.vector] for c in me.corner_normals]
with open(os.path.join(OUT, "weightednormal_b52.json"), "w") as f:
    json.dump(out, f, indent=0, sort_keys=True)
