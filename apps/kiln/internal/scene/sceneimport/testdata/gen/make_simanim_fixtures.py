# Builds testdata/nodereads/simanim_b52.blend, triangles whose Geometry Nodes modifiers run a simulation zone without a bake that adds a value of its own frame along X at each of the scene's frames 1 to 6: Keyed the modifier's input, keyed to the square of the frame; Driven the input, driven by the frame; Follow the location of a keyed empty the tree reads; Upstream the mean height of the mesh it gets from a Displace modifier with a keyed strength; Reader the mean X of Keyed, as its own zone moves it; Second the mean X of Reader; and Constant an input that does not change. simanim_b52.json holds the X of each one's first vertex at each frame, as Blender evaluates it. The file is saved at frame 5.
#
#   timeout 300 Blender -b --factory-startup --disable-autoexec --python make_simanim_fixtures.py -- <testdata dir>/nodereads
import json
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402
import bpy  # noqa: E402

blendscrub.install()
OUT = sys.argv[sys.argv.index("--") + 1]
bpy.ops.wm.read_factory_settings(use_empty=True)
sc = bpy.context.scene
sc.frame_start, sc.frame_end = 1, 6


def zone(name, value, step=0.0):
    """A triangle whose zone moves it each frame by what value(tree, input socket, geometry) gives, along X."""
    me = bpy.data.meshes.new(name)
    me.from_pydata([(0, 0, 0), (1, 0, 0), (0, 1, 0)], [], [(0, 1, 2)])
    ob = bpy.data.objects.new(name, me)
    sc.collection.objects.link(ob)
    t = bpy.data.node_groups.new(name, "GeometryNodeTree")
    t.interface.new_socket("Geometry", in_out="INPUT", socket_type="NodeSocketGeometry")
    sock = t.interface.new_socket("Step", in_out="INPUT", socket_type="NodeSocketFloat")
    t.interface.new_socket("Geometry", in_out="OUTPUT", socket_type="NodeSocketGeometry")
    gi, go = t.nodes.new("NodeGroupInput"), t.nodes.new("NodeGroupOutput")
    si, so = t.nodes.new("GeometryNodeSimulationInput"), t.nodes.new("GeometryNodeSimulationOutput")
    si.pair_with_output(so)
    sp, xyz = t.nodes.new("GeometryNodeSetPosition"), t.nodes.new("ShaderNodeCombineXYZ")
    t.links.new(gi.outputs["Geometry"], si.inputs["Geometry"])
    t.links.new(si.outputs["Geometry"], sp.inputs["Geometry"])
    t.links.new(value(t, gi), xyz.inputs["X"])
    t.links.new(xyz.outputs[0], sp.inputs["Offset"])
    t.links.new(sp.outputs[0], so.inputs["Geometry"])
    t.links.new(so.outputs["Geometry"], go.inputs["Geometry"])
    return ob, t, sock, step


def attach(z):
    ob, t, sock, step = z
    md = ob.modifiers.new("Zone", "NODES")
    md.node_group = t
    item = getattr(md.properties.inputs, sock.identifier)
    item.value = step
    return ob, item


def mean(t, geo, axis):
    st, pos = t.nodes.new("GeometryNodeAttributeStatistic"), t.nodes.new("GeometryNodeInputPosition")
    st.data_type = "FLOAT_VECTOR"
    sep = t.nodes.new("ShaderNodeSeparateXYZ")
    t.links.new(geo, st.inputs["Geometry"])
    t.links.new(pos.outputs[0], next(s for s in st.inputs if s.name == "Attribute" and s.enabled))
    t.links.new(next(s for s in st.outputs if s.name == "Mean" and s.enabled), sep.inputs[0])
    return sep.outputs[axis]


def info(ob, out):
    def value(t, gi):
        n = t.nodes.new("GeometryNodeObjectInfo")
        n.inputs["Object"].default_value = ob
        if out == "Geometry":
            return mean(t, n.outputs["Geometry"], "X")
        sep = t.nodes.new("ShaderNodeSeparateXYZ")
        t.links.new(n.outputs[out], sep.inputs[0])
        return sep.outputs["X"]
    return value


def step_input(t, gi):
    return gi.outputs["Step"]


keyed, item = attach(zone("Keyed", step_input))
for f in range(1, 7):
    item.value = f * f
    item.keyframe_insert("value", frame=f)
driven, item = attach(zone("Driven", step_input))
item.driver_add("value").driver.expression = "frame * 2"
constant, _ = attach(zone("Constant", step_input, 0.5))
mover = bpy.data.objects.new("Mover", None)
sc.collection.objects.link(mover)
for f in range(1, 7):
    mover.location.x = f * f * 0.5
    mover.keyframe_insert("location", index=0, frame=f)
follow, _ = attach(zone("Follow", info(mover, "Location")))
upz = zone("Upstream", lambda t, gi: mean(t, gi.outputs["Geometry"], "Z"))
d = upz[0].modifiers.new("Displace", "DISPLACE")
d.direction, d.mid_level = "Z", 0.0
for f in range(1, 7):
    d.strength = f * f * 0.25
    d.keyframe_insert("strength", frame=f)
upstream, _ = attach(upz)
reader, _ = attach(zone("Reader", info(keyed, "Geometry")))
second, _ = attach(zone("Second", info(reader, "Geometry")))

truth = {}
for f in range(1, 7):
    sc.frame_set(f)
    dg = bpy.context.evaluated_depsgraph_get()
    row = {}
    for ob in (keyed, driven, constant, follow, upstream, reader, second):
        ev = ob.evaluated_get(dg)
        me = ev.to_mesh()
        row[ob.name] = round(me.vertices[0].co.x, 5)
        ev.to_mesh_clear()
    truth[str(f)] = row
sc.frame_set(5)
with open(os.path.join(OUT, "simanim_b52.json"), "w") as fp:
    json.dump(truth, fp, indent=0, sort_keys=True)
    fp.write("\n")
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "simanim_b52.blend"), compress=True)
