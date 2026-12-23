# Builds testdata/sim/sim_b52.blend, grids whose Geometry Nodes modifiers run simulation zones (falling points with a velocity field, counters, the delta time, a sum of the scene frame, a Skip input, a zone inside a node group) and Bake nodes, some baked into the .blend or to disk (testdata/sim/blendcache_sim_b52) and then changed so only their bakes give Blender's values; and sim_b52.json, the attributes Blender evaluates at frame 24 after playing frames 1 to 24.
#
#   timeout 300 Blender -b --factory-startup --python make_sim_fixtures.py -- <testdata dir>/sim
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
sc = bpy.context.scene
sc.frame_start, sc.frame_end = 1, 24
OUTPUTS = {"VALUE": "NodeSocketFloat", "INT": "NodeSocketInt", "VECTOR": "NodeSocketVector"}


def link(t, a, b):
    return t.links.new(a, b)


def node(t, idname, ins=None, **props):
    n = t.nodes.new(idname)
    for k, v in props.items():
        setattr(n, k, v)
    for k, v in (ins or {}).items():
        if isinstance(v, bpy.types.NodeSocket):
            link(t, v, n.inputs[k])
        else:
            n.inputs[k].default_value = v
    return n


def sim_body(t, geo, gravity, skip_after=None):
    """Adds a simulation zone to tree t run on geo: points fall with velocity V (a point field), C counts the steps, D keeps the delta time and S sums the scene frame. Returns the zone's output node."""
    si = node(t, "GeometryNodeSimulationInput")
    so = node(t, "GeometryNodeSimulationOutput")
    si.pair_with_output(so)
    for st, nm in (("VECTOR", "V"), ("FLOAT", "C"), ("FLOAT", "D"), ("INT", "S")):
        so.state_items.new(st, nm)
    link(t, geo, si.inputs["Geometry"])
    idx = node(t, "GeometryNodeInputIndex")
    cx = node(t, "ShaderNodeCombineXYZ", {"X": idx.outputs[0]})
    sc_ = node(t, "ShaderNodeVectorMath", {0: cx.outputs[0], "Scale": 0.01}, operation="SCALE")
    link(t, sc_.outputs[0], si.inputs["V"])
    si.inputs["C"].default_value = 0.5
    dt = si.outputs["Delta Time"]
    g = node(t, "ShaderNodeVectorMath", {"Scale": dt}, operation="SCALE")
    g.inputs[0].default_value = (0, 0, gravity)
    v = node(t, "ShaderNodeVectorMath", {0: si.outputs["V"], 1: g.outputs[0]}, operation="ADD")
    step = node(t, "ShaderNodeVectorMath", {0: v.outputs[0], "Scale": dt}, operation="SCALE")
    sp = node(t, "GeometryNodeSetPosition", {"Geometry": si.outputs["Geometry"], "Offset": step.outputs[0]})
    link(t, sp.outputs[0], so.inputs["Geometry"])
    link(t, v.outputs[0], so.inputs["V"])
    c = node(t, "ShaderNodeMath", {0: si.outputs["C"], 1: 1.0}, operation="ADD")
    link(t, c.outputs[0], so.inputs["C"])
    link(t, dt, so.inputs["D"])
    st = node(t, "GeometryNodeInputSceneTime")
    s = node(t, "FunctionNodeIntegerMath", {0: si.outputs["S"]}, operation="ADD")
    fi = node(t, "FunctionNodeFloatToInt", {0: st.outputs["Frame"]})
    link(t, fi.outputs[0], s.inputs[1])
    link(t, s.outputs[0], so.inputs["S"])
    if skip_after is not None:
        cmp = node(t, "FunctionNodeCompare", {0: st.outputs["Frame"], 1: float(skip_after)}, data_type="FLOAT", operation="GREATER_THAN")
        link(t, cmp.outputs[0], so.inputs["Skip"])
    return so, g


def outputs(tr, so):
    """Stores the zone's items and the final positions on the points."""
    t = tr.t
    link(t, so.outputs["Geometry"], tr.gout.inputs[0])
    tr.output("V", so.outputs["V"], "NodeSocketVector")
    tr.output("P", node(t, "GeometryNodeInputPosition").outputs[0], "NodeSocketVector")
    for nm, st in (("C", "NodeSocketFloat"), ("D", "NodeSocketFloat"), ("S", "NodeSocketInt")):
        tr.output(nm, so.outputs[nm], st)


def sim_object(name, gravity=-9.8, skip_after=None):
    me = gnlib.grid_mesh(name)
    ob = gnlib.add_object(name, me)
    tr = gnlib.Tree(name)
    so, g = sim_body(tr.t, tr.gin.outputs[0], gravity, skip_after)
    outputs(tr, so)
    md = tr.attach(ob)
    return ob, md, g


def nested_object(name):
    """A simulation zone inside a node group, used by the modifier's tree."""
    me = gnlib.grid_mesh(name)
    ob = gnlib.add_object(name, me)
    grp = bpy.data.node_groups.new(name + "Group", "GeometryNodeTree")
    grp.interface.new_socket("Geometry", in_out="INPUT", socket_type="NodeSocketGeometry")
    for nm, st in (("Geometry", "NodeSocketGeometry"), ("V", "NodeSocketVector"), ("C", "NodeSocketFloat"), ("D", "NodeSocketFloat"), ("S", "NodeSocketInt")):
        grp.interface.new_socket(nm, in_out="OUTPUT", socket_type=st)
    gi = node(grp, "NodeGroupInput")
    go = node(grp, "NodeGroupOutput")
    so, g = sim_body(grp, gi.outputs[0], -4.0)
    for nm in ("Geometry", "V", "C", "D", "S"):
        link(grp, so.outputs[nm], go.inputs[nm])
    tr = gnlib.Tree(name)
    gn = node(tr.t, "GeometryNodeGroup")
    gn.node_tree = grp
    link(tr.t, tr.gin.outputs[0], gn.inputs["Geometry"])
    outputs(tr, gn)
    md = tr.attach(ob)
    return ob, md, g


def bake_object(name):
    """A Bake node holding a geometry moved by the scene time and the scene frame."""
    me = gnlib.grid_mesh(name)
    ob = gnlib.add_object(name, me)
    tr = gnlib.Tree(name)
    t = tr.t
    bk = node(t, "GeometryNodeBake")
    bk.bake_items.new("GEOMETRY", "Geometry")
    bk.bake_items.new("FLOAT", "F")
    st = node(t, "GeometryNodeInputSceneTime")
    m = node(t, "ShaderNodeMath", {0: st.outputs["Seconds"], 1: 1.0}, operation="MULTIPLY")
    cx = node(t, "ShaderNodeCombineXYZ", {"Z": m.outputs[0]})
    sp = node(t, "GeometryNodeSetPosition", {"Geometry": tr.gin.outputs[0], "Offset": cx.outputs[0]})
    link(t, sp.outputs[0], bk.inputs["Geometry"])
    link(t, st.outputs["Frame"], bk.inputs["F"])
    link(t, bk.outputs["Geometry"], tr.gout.inputs[0])
    tr.output("F", bk.outputs["F"], "NodeSocketFloat")
    tr.output("P", node(t, "GeometryNodeInputPosition").outputs[0], "NodeSocketVector")
    md = tr.attach(ob)
    return ob, md, m


def bake(ob, md, target, mode="ANIMATION"):
    md.bake_target = target
    if target == "DISK":
        md.bake_directory = "//blendcache_sim_b52/" + ob.name
    for b in md.bakes:
        b.bake_mode = mode
        with bpy.context.temp_override(object=ob, active_object=ob):
            r = bpy.ops.object.geometry_node_bake_single(session_uid=ob.session_uid, modifier_name=md.name, bake_id=b.bake_id)
        assert r == {"FINISHED"}, r


sim_object("Unbaked")
sim_object("Skip", skip_after=20)
nested_object("Nested")
packed = sim_object("Packed")
disk = sim_object("Disk", gravity=-2.0)
nb = nested_object("NestedPacked")
bko = bake_object("BakeNode")
still = bake_object("BakeStill")
# The bakes need the .blend saved first, for the disk bake's relative path.
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "sim_b52.blend"))
bake(*packed[:2], "PACKED")
bake(*disk[:2], "DISK")
bake(*nb[:2], "PACKED")
bake(*bko[:2], "PACKED")
sc.frame_set(7)
bake(*still[:2], "PACKED", "STILL")
# Changed after baking, so only the bakes give what Blender shows.
for _, _, gv in (packed, disk, nb):
    gv.inputs[0].default_value = (0, 0, 50.0)
for _, _, mv in (bko, still):
    mv.inputs[1].default_value = -3.0
for f in range(1, 25):
    sc.frame_set(f)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "sim_b52.blend"), compress=True)
gnlib.record(os.path.join(OUT, "sim_b52.json"))
