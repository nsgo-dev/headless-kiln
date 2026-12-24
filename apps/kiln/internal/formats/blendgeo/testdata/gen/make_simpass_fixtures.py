# Builds testdata/sim/simpass_b52.blend, test meshes whose Geometry Nodes modifiers run a simulation zone that passes the geometry through and one whose Delta Time is linked to Skip and whose geometry output is left unlinked; and simpass_b52.json, the whole geometry set Blender evaluates for each at frame 0, before the zone starts, and at frames 1, 2 and 5 of playing frames 1 to 5.
#
#   timeout 300 Blender -b --factory-startup --disable-autoexec --python make_simpass_fixtures.py -- <testdata dir>/sim
import json
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
sc = bpy.context.scene
sc.frame_start, sc.frame_end = 1, 5


def sim_object(name, x, build):
    ob = gnlib.add_object(name, gnlib.test_mesh(name), (x, 0, 0))
    tr = gnlib.Tree(name)
    t = tr.t
    si = t.nodes.new("GeometryNodeSimulationInput")
    so = t.nodes.new("GeometryNodeSimulationOutput")
    si.pair_with_output(so)
    t.links.new(tr.gin.outputs[0], si.inputs["Geometry"])
    build(t, si, so)
    t.links.new(so.outputs["Geometry"], tr.gout.inputs[0])
    tr.attach(ob)


sim_object("Pass", 0, lambda t, si, so: t.links.new(si.outputs["Geometry"], so.inputs["Geometry"]))
sim_object("SkipByDelta", 6, lambda t, si, so: t.links.new(si.outputs["Delta Time"], so.inputs["Skip"]))
sc.frame_set(0)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "simpass_b52.blend"), compress=True)


def record():
    dg = bpy.context.evaluated_depsgraph_get()
    return {ob.name: gnlib.geometry_truth(ob.evaluated_get(dg).evaluated_geometry()) for ob in sc.objects}


out = {"version": bpy.app.version_string, "frames": {"0": record()}}
for f in range(1, 6):
    sc.frame_set(f)
    if f in (1, 2, 5):
        out["frames"][str(f)] = record()
with open(os.path.join(OUT, "simpass_b52.json"), "w") as f:
    json.dump(out, f, indent=0, sort_keys=True)
