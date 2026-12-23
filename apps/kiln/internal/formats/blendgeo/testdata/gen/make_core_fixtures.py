# Builds testdata/func/core_b52.blend, test meshes whose Geometry Nodes modifiers exercise the evaluator core: attributes of every field type read on each mesh domain and stored on every other, so the domain interpolation is held to Blender's; every implicit conversion; nested groups with defaults, implicit inputs, reroutes, a muted node and link, frames and panels; the modifier's inputs as values and attributes; and the normal of each mesh domain; and core_b52.json, the attributes Blender evaluates.
#
#   timeout 300 Blender -b --factory-startup --python make_core_fixtures.py -- <testdata dir>/func
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
vals = gnlib.Values(7)


def interpolation():
    for i, dtype in enumerate(gnlib.SOCKETS):
        me = gnlib.test_mesh("Interp_" + dtype)
        counts = {"POINT": len(me.vertices), "EDGE": len(me.edges), "FACE": len(me.polygons), "CORNER": len(me.loops)}
        for d in gnlib.DOMAINS:
            gnlib.set_attribute(me, "src_" + d.lower(), dtype, d, [vals.one(dtype) for _ in range(counts[d])])
        ob = gnlib.add_object("Interp_" + dtype, me, (0, 6 * i, 0))
        t = gnlib.Tree("Interp_" + dtype)
        for src in gnlib.DOMAINS:
            na = t.node("GeometryNodeInputNamedAttribute", data_type=dtype)
            na.inputs["Name"].default_value = "src_" + src.lower()
            for dst in gnlib.DOMAINS:
                t.output("%s_%s" % (src.lower(), dst.lower()), na.outputs["Attribute"], gnlib.SOCKETS[dtype], dst)
        t.attach(ob)


def conversions():
    """Every field type read as an attribute and linked to a group output of every other type, so each implicit conversion is held to Blender's; an Implicit Conversion node converts too."""
    me = gnlib.test_mesh("Convert")
    n = len(me.vertices)
    for dtype in gnlib.SOCKETS:
        gnlib.set_attribute(me, "src_" + dtype.lower(), dtype, "POINT", [vals.one(dtype) for _ in range(n)])
    ob = gnlib.add_object("Convert", me, (8, 0, 0))
    t = gnlib.Tree("Convert")
    for src in gnlib.SOCKETS:
        na = t.node("GeometryNodeInputNamedAttribute", data_type=src)
        na.inputs["Name"].default_value = "src_" + src.lower()
        for dst, sock in gnlib.SOCKETS.items():
            if dst != src:
                t.output("%s_to_%s" % (src.lower(), dst.lower()), na.outputs["Attribute"], sock)
    ic = t.node("NodeImplicitConversion", socket_idname="NodeSocketInt")
    na = t.node("GeometryNodeInputNamedAttribute", data_type="FLOAT")
    na.inputs["Name"].default_value = "src_float"
    t.link(na.outputs["Attribute"], ic.inputs[0])
    t.output("implicit_node", ic.outputs[0], "NodeSocketInt")
    t.attach(ob)


def groups():
    """Nested groups: a group whose inputs read their defaults, an implicit position and index, and values from the group node; a group inside it; reroutes, a muted node passing its input on, a muted link, frames and interface panels."""
    inner = bpy.data.node_groups.new("Inner", "GeometryNodeTree")
    i_val = inner.interface.new_socket("Value", in_out="INPUT", socket_type="NodeSocketFloat")
    i_val.default_value = 2.5
    i_pos = inner.interface.new_socket("Pos", in_out="INPUT", socket_type="NodeSocketVector")
    i_pos.default_input = "POSITION"
    i_pos.hide_value = True
    panel = inner.interface.new_panel("Extra")
    i_idx = inner.interface.new_socket("Idx", in_out="INPUT", socket_type="NodeSocketInt", parent=panel)
    i_idx.default_input = "INDEX"
    i_idx.hide_value = True
    i_unused = inner.interface.new_socket("Linked", in_out="INPUT", socket_type="NodeSocketColor", parent=panel)
    for name, st in (("Value", "NodeSocketFloat"), ("Pos", "NodeSocketVector"), ("Idx", "NodeSocketInt"), ("Linked", "NodeSocketColor")):
        inner.interface.new_socket(name, in_out="OUTPUT", socket_type=st)
    gi, go = inner.nodes.new("NodeGroupInput"), inner.nodes.new("NodeGroupOutput")
    r1 = inner.nodes.new("NodeReroute")
    r2 = inner.nodes.new("NodeReroute")
    inner.links.new(gi.outputs["Value"], r1.inputs[0])
    inner.links.new(r1.outputs[0], r2.inputs[0])
    inner.links.new(r2.outputs[0], go.inputs["Value"])
    muted = inner.nodes.new("NodeImplicitConversion")
    muted.socket_idname = "NodeSocketVector"
    muted.mute = True
    inner.links.new(gi.outputs["Pos"], muted.inputs[0])
    inner.links.new(muted.outputs[0], go.inputs["Pos"])
    inner.links.new(gi.outputs["Idx"], go.inputs["Idx"])
    inner.links.new(gi.outputs["Linked"], go.inputs["Linked"])
    frame = inner.nodes.new("NodeFrame")
    r1.parent = frame

    # Middle runs Inner twice: with its defaults, and with values from its own inputs.
    middle = bpy.data.node_groups.new("Middle", "GeometryNodeTree")
    m_in = middle.interface.new_socket("Scale", in_out="INPUT", socket_type="NodeSocketFloat")
    m_in.default_value = -4.0
    for name, st in (("A", "NodeSocketFloat"), ("B", "NodeSocketVector"), ("C", "NodeSocketInt"), ("D", "NodeSocketFloat"), ("E", "NodeSocketVector"), ("F", "NodeSocketColor")):
        middle.interface.new_socket(name, in_out="OUTPUT", socket_type=st)
    gi, go = middle.nodes.new("NodeGroupInput"), middle.nodes.new("NodeGroupOutput")
    g1 = middle.nodes.new("GeometryNodeGroup")
    g1.node_tree = inner
    middle.links.new(g1.outputs["Value"], go.inputs["A"])
    middle.links.new(g1.outputs["Pos"], go.inputs["B"])
    middle.links.new(g1.outputs["Idx"], go.inputs["C"])
    g2 = middle.nodes.new("GeometryNodeGroup")
    g2.node_tree = inner
    middle.links.new(gi.outputs["Scale"], g2.inputs["Value"])
    g2.inputs["Pos"].hide_value = False
    pos = middle.nodes.new("GeometryNodeInputIndex")
    middle.links.new(pos.outputs[0], g2.inputs["Pos"])
    g2.inputs["Linked"].default_value = (0.25, 0.5, 0.75, 1.0)
    middle.links.new(g2.outputs["Value"], go.inputs["D"])
    middle.links.new(g2.outputs["Pos"], go.inputs["E"])
    l = middle.links.new(g2.outputs["Linked"], go.inputs["F"])
    middle.interface.items_tree["F"].default_value = (0.1, 0.2, 0.3, 0.4)
    l.is_muted = True

    me = gnlib.test_mesh("Groups")
    ob = gnlib.add_object("Groups", me, (8, 6, 0))
    t = gnlib.Tree("Groups")
    g = t.node("GeometryNodeGroup")
    g.node_tree = middle
    g.inputs["Scale"].default_value = 3.0
    for name, st, dom in (("A", "NodeSocketFloat", "POINT"), ("B", "NodeSocketVector", "FACE"), ("C", "NodeSocketInt", "CORNER"), ("D", "NodeSocketFloat", "EDGE"), ("E", "NodeSocketVector", "POINT"), ("F", "NodeSocketColor", "POINT")):
        t.output("group_" + name.lower(), g.outputs[name], st, dom)
    t.attach(ob)


def modifier_inputs():
    """The modifier's inputs of each type, as values and as attributes, passed to its outputs."""
    me = gnlib.test_mesh("Inputs")
    n = len(me.vertices)
    gnlib.set_attribute(me, "weights", "FLOAT", "POINT", [vals.one("FLOAT") for _ in range(n)])
    gnlib.set_attribute(me, "dirs", "FLOAT_VECTOR", "FACE", [vals.one("FLOAT_VECTOR") for _ in range(len(me.polygons))])
    ob = gnlib.add_object("Inputs", me, (8, 12, 0))
    t = gnlib.Tree("Inputs")
    specs = [
        ("f", "NodeSocketFloat", 1.25), ("i", "NodeSocketInt", -7), ("b", "NodeSocketBool", True),
        ("v", "NodeSocketVector", (0.5, -1.5, 2.0)), ("c", "NodeSocketColor", (0.1, 0.2, 0.3, 0.9)),
        ("r", "NodeSocketRotation", (0.3, -0.6, 1.2)), ("fa", "NodeSocketFloat", None), ("va", "NodeSocketVector", None),
        ("fd", "NodeSocketFloat", None),
    ]
    panel = t.t.interface.new_panel("Settings")
    socks = {}
    for name, st, _ in specs:
        socks[name] = t.t.interface.new_socket(name, in_out="INPUT", socket_type=st, parent=panel if name in ("v", "c") else None)
    socks["fd"].default_value = 0.75
    gi = [n for n in t.t.nodes if n.bl_idname == "NodeGroupInput"][0]
    for name, st, _ in specs:
        dom = "FACE" if name == "va" else "POINT"
        t.output("in_" + name, gi.outputs[socks[name].identifier], st, dom)
    md = t.attach(ob)
    ins = md.properties.inputs
    for name, st, value in specs:
        it = getattr(ins, socks[name].identifier)
        if value is not None:
            it.value = value
    getattr(ins, socks["fa"].identifier).type = "ATTRIBUTE"
    getattr(ins, socks["fa"].identifier).attribute_name = "weights"
    getattr(ins, socks["va"].identifier).type = "ATTRIBUTE"
    getattr(ins, socks["va"].identifier).attribute_name = "dirs"


def normals():
    """The Normal input on every mesh domain, of a smooth mesh and of one with a flat face and a sharp edge, and a group input whose implicit default is the normal."""
    for k, name in enumerate(("Normals", "NormalsSharp")):
        me = gnlib.test_mesh(name)
        if name == "NormalsSharp":
            me.polygons[4].use_smooth = False
            me.edges[5].use_edge_sharp = True
        ob = gnlib.add_object(name, me, (16, 6 * k, 0))
        t = gnlib.Tree(name)
        nn = t.node("GeometryNodeInputNormal")
        for d in gnlib.DOMAINS:
            t.output("normal_" + d.lower(), nn.outputs[0], "NodeSocketVector", d)
        g = bpy.data.node_groups.new(name + "Implicit", "GeometryNodeTree")
        s = g.interface.new_socket("N", in_out="INPUT", socket_type="NodeSocketVector")
        s.default_input = "NORMAL"
        s.hide_value = True
        g.interface.new_socket("N", in_out="OUTPUT", socket_type="NodeSocketVector")
        gi, go = g.nodes.new("NodeGroupInput"), g.nodes.new("NodeGroupOutput")
        g.links.new(gi.outputs[0], go.inputs[0])
        gn = t.node("GeometryNodeGroup")
        gn.node_tree = g
        t.output("implicit_face", gn.outputs[0], "NodeSocketVector", "FACE")
        t.attach(ob)


interpolation()
conversions()
normals()
groups()
modifier_inputs()
gnlib.record(os.path.join(OUT, "core_b52.json"))
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "core_b52.blend"), compress=True)
