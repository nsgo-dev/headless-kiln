# Builds testdata/curve/grease_b52.blend, objects whose Geometry Nodes modifiers make and change Grease Pencil: Curves to Grease Pencil with and without instances as layers, Grease Pencil to Curves with and without layers as instances, Merge Layers by name and by ID, Named Layer Selection, Set Grease Pencil Color, Depth and Softness, and a Grease Pencil object read, moved and joined through Object Info, each selected in part; and grease_b52.json, the whole geometry set Blender evaluates for each.
#
#   timeout 300 Blender -b --factory-startup --python make_grease_fixtures.py -- <testdata dir>/curve
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]

from curvelib import index, node, obj, store  # noqa: E402

gnlib.reset()
FRAME = 3


def gp_object():
    """A Grease Pencil object of three layers: one moved and half opaque keyed at frames 1 and 5, one rotated and scaled, and one hidden, their strokes with radii, opacities, vertex colours, fill colours and softness."""
    gpd = bpy.data.grease_pencils.new("GPData")
    ob = bpy.data.objects.new("GP", gpd)
    ob.location = (0, -6, 0)
    bpy.context.scene.collection.objects.link(ob)
    mat = bpy.data.materials.new("Ink")
    bpy.data.materials.create_gpencil_data(mat)
    gpd.materials.append(mat)
    specs = [("Ink", (0, 0, 1), (0, 0, 0), (1, 1, 1), 0.5, False, (1, 5)), ("Wash", (0.5, 0, 0), (0.3, 0.2, 0.1), (1, 2, 1), 1.0, False, (2,)), ("Hidden", (0, 0, 0), (0, 0, 0), (1, 1, 1), 1.0, True, (1,))]
    for name, loc, rot, scale, opacity, hide, frames in specs:
        layer = gpd.layers.new(name)
        layer.translation, layer.rotation, layer.scale, layer.opacity, layer.hide = loc, rot, scale, opacity, hide
        for f in frames:
            d = layer.frames.new(f).drawing
            d.add_strokes([3, 2, 4] if f < 5 else [5])
            for i, s in enumerate(d.strokes):
                for k, p in enumerate(s.points):
                    p.position = (k * 0.5, i * 0.25 + f, 0.1 * k * i)
                    p.radius = 0.02 * (k + 1)
                    p.opacity = 0.9 - 0.1 * k
                    p.vertex_color = (0.1 * k, 0.2, 0.3 * i, 0.5)
                s.cyclic = i == 0
                s.softness = 0.25 * i
                s.fill_color = (0.4, 0.5, 0.6, 0.7)
    return ob


GPOBJ = gp_object()


def object_info(t):
    n = t.node("GeometryNodeObjectInfo")
    n.inputs["Object"].default_value = GPOBJ
    return n.outputs["Geometry"]


def named(t, g, name):
    return node(t, g, "GeometryNodeSetGeometryName", inputs={"Name": name})


def compare(t, a, op, b):
    n = t.node("FunctionNodeCompare", data_type="INT", operation=op)
    t.link(a, n.inputs[0])
    n.inputs[1].default_value = b
    return n.outputs[0]


def join(t, parts):
    """Joins parts in their order: Blender lists a multi-input socket's links newest first."""
    j = t.node("GeometryNodeJoinGeometry")
    for g in reversed(parts):
        t.link(g, j.inputs[0])
    return j.outputs[0]


def layered(t):
    """Grease Pencil of four layers, from instances of named curves, one of a mesh, placed apart and turned, with instance attributes, named a, b, a and c and their index stored as li."""
    parts = []
    for k, name in enumerate(("a", "b", "a", "c")):
        if k == 3:
            src = t.node("GeometryNodeMeshCube").outputs[0]
        elif k == 1:
            star = t.node("GeometryNodeCurveStar")
            star.inputs["Points"].default_value = 3
            src = node(t, star.outputs[0], "GeometryNodeSetCurveRadius", inputs={"Radius": 0.3})
        else:
            line = t.node("GeometryNodeCurvePrimitiveLine")
            line.inputs["End"].default_value = (k, 1, 0.5 * k)
            src = line.outputs[0]
        parts.append(node(t, named(t, src, name), "GeometryNodeGeometryToInstance"))
    g = join(t, parts)
    offset = t.node("ShaderNodeVectorMath", operation="SCALE")
    t.link(t.node("GeometryNodeInputIndex").outputs[0], offset.inputs["Scale"])
    offset.inputs[0].default_value = (1, 0.5, 0.25)
    g = node(t, g, "GeometryNodeTranslateInstances", links={"Translation": offset.outputs[0]})
    g = node(t, g, "GeometryNodeRotateInstances", inputs={"Rotation": (0.3, 0.2, 0.1)}, links={"Selection": compare(t, index(t), "EQUAL", 2)})
    g = node(t, g, "GeometryNodeScaleInstances", inputs={"Scale": (1, 2, 3)}, links={"Selection": compare(t, index(t), "EQUAL", 1)})
    g = store(t, g, "foo", index(t), "INT", "INSTANCE")
    g = node(t, g, "GeometryNodeCurvesToGreasePencil", inputs={"Instances as Layers": True})
    return store(t, g, "li", index(t), "INT", "LAYER")


def c2g_plain(t):
    line = t.node("GeometryNodeCurvePrimitiveLine").outputs[0]
    star = t.node("GeometryNodeCurveStar")
    star.inputs["Points"].default_value = 3
    g = named(t, join(t, [line, star.outputs[0]]), "gname")
    g = store(t, g, "cv", index(t), "FLOAT", "CURVE")
    return node(t, g, "GeometryNodeCurvesToGreasePencil", inputs={"Instances as Layers": False}, links={"Selection": compare(t, index(t), "EQUAL", 1)})


def c2g_layers(sel):
    def build(t):
        g = layered(t)
        if sel:
            # Rebuilt from the layered Grease Pencil's instances, selected in part.
            g = node(t, g, "GeometryNodeGreasePencilToCurves", inputs={"Layers as Instances": True})
            g = node(t, g, "GeometryNodeCurvesToGreasePencil", inputs={"Instances as Layers": True}, links={"Selection": compare(t, index(t), "NOT_EQUAL", 1)})
        return g

    return build


def g2c(lai, sel, src):
    def build(t):
        g = layered(t) if src == "layered" else object_info(t)
        links = {"Selection": compare(t, index(t), "NOT_EQUAL", sel)} if sel is not None else {}
        return node(t, g, "GeometryNodeGreasePencilToCurves", inputs={"Layers as Instances": lai}, links=links)

    return build


def merge(mode, sel, src, modulo=True):
    def build(t):
        g = layered(t) if src == "layered" else object_info(t)
        links = {}
        if sel is not None:
            links["Selection"] = compare(t, index(t), "NOT_EQUAL", sel)
        if mode == "MERGE_BY_ID" and modulo:
            mod = t.node("FunctionNodeIntegerMath", operation="MODULO")
            t.link(index(t), mod.inputs[0])
            mod.inputs[1].default_value = 2
            links["Group ID"] = mod.outputs[0]
        return node(t, g, "GeometryNodeMergeLayers", {"mode": mode}, links=links)

    return build


def named_selection(t):
    g = layered(t)
    a = t.node("GeometryNodeInputNamedLayerSelection")
    a.inputs["Name"].default_value = "a"
    g = store(t, g, "lsel", a.outputs[0], "BOOLEAN", "LAYER")
    b = t.node("GeometryNodeInputNamedLayerSelection")
    b.inputs["Name"].default_value = "b"
    g = store(t, g, "psel", b.outputs[0], "BOOLEAN", "POINT")
    g = store(t, g, "pidx", index(t), "INT", "POINT")
    return store(t, g, "cidx", index(t), "INT", "CURVE")


def color(mode, src):
    def build(t):
        g = layered(t) if src == "layered" else object_info(t)
        c = t.node("GeometryNodeInputPosition").outputs[0]
        return node(t, g, "GeometryNodeSetGreasePencilColor", {"mode": mode}, {"Opacity": 0.7}, {"Color": c, "Selection": compare(t, index(t), "NOT_EQUAL", 1)})

    return build


def softness(t):
    g = object_info(t)
    return node(t, g, "GeometryNodeSetGreasePencilSoftness", inputs={"Softness": 0.3}, links={"Selection": compare(t, index(t), "EQUAL", 0)})


def depth(t):
    return node(t, layered(t), "GeometryNodeSetGreasePencilDepth", {"depth_order": "3D"})


def moved(t):
    return node(t, object_info(t), "GeometryNodeTransform", inputs={"Translation": (1, 0, 0), "Rotation": (0, 0, 0.5)})


def round_trip(t):
    g = node(t, object_info(t), "GeometryNodeGreasePencilToCurves", inputs={"Layers as Instances": True})
    return node(t, g, "GeometryNodeCurvesToGreasePencil", inputs={"Instances as Layers": True})


def joined(t):
    return join(t, [object_info(t), c2g_plain(t)])


cases = {
    "c2g_plain": c2g_plain,
    "c2g_layers": c2g_layers(False),
    "c2g_layers_sel": c2g_layers(True),
    "g2c_curves": g2c(False, None, "layered"),
    "g2c_curves_sel": g2c(False, 0, "layered"),
    "g2c_inst_sel": g2c(True, 2, "layered"),
    "g2c_object": g2c(False, None, "object"),
    "g2c_object_inst": g2c(True, None, "object"),
    "merge_name": merge("MERGE_BY_NAME", None, "layered"),
    "merge_id_sel": merge("MERGE_BY_ID", 1, "layered"),
    "merge_object": merge("MERGE_BY_ID", None, "object", modulo=False),
    "named": named_selection,
    "color_stroke": color("STROKE", "layered"),
    "color_fill": color("FILL", "object"),
    "softness": softness,
    "depth": depth,
    "object": object_info,
    "moved": moved,
    "joined": joined,
    "round_trip": round_trip,
}
for name, build in cases.items():
    obj(name, build)
bpy.context.scene.frame_set(FRAME)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "grease_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "grease_b52.json"))
