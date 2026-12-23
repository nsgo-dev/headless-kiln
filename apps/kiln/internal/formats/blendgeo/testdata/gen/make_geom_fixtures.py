# Builds testdata/geom/geom_b52.blend, objects whose Geometry Nodes modifiers run the geometry basics of GN-1 (switches, attribute and domain nodes, the mesh, point and smooth inputs, capture, join, transform, set position and the other setters, scene time) on a test mesh; and geom_b52.json, the whole geometry set Blender evaluates for each, every component with all its attributes.
#
#   timeout 300 Blender -b --factory-startup --python make_geom_fixtures.py -- <testdata dir>/geom
import math
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
scene = bpy.context.scene
scene.render.fps, scene.render.fps_base = 30, 1.001
scene.frame_set(37)
vals = gnlib.Values(31)
SOCK = {"FLOAT": "NodeSocketFloat", "INT": "NodeSocketInt", "BOOLEAN": "NodeSocketBool", "VECTOR": "NodeSocketVector", "RGBA": "NodeSocketColor", "ROTATION": "NodeSocketRotation", "MATRIX": "NodeSocketMatrix"}


class Case:
    """An object on the test mesh, with point attribute f (float) and v (vector), face attribute k (integer), sharp faces and edges and material indices, whose tree's geometry output is what final gives (the input by default) and whose field outputs are stored on it."""

    def __init__(self, name, loc=(0, 0, 0)):
        self.me = gnlib.test_mesh(name)
        me = self.me
        gnlib.set_attribute(me, "f", "FLOAT", "POINT", [vals.one("FLOAT") for _ in me.vertices])
        gnlib.set_attribute(me, "v", "FLOAT_VECTOR", "POINT", [vals.one("FLOAT_VECTOR") for _ in me.vertices])
        gnlib.set_attribute(me, "k", "INT", "FACE", [vals.one("INT") for _ in me.polygons])
        me.attributes["sharp_face"].data.foreach_set("value", [i % 3 == 0 for i in range(len(me.polygons))])
        gnlib.set_attribute(me, "sharp_edge", "BOOLEAN", "EDGE", [i % 4 == 1 for i in range(len(me.edges))])
        gnlib.set_attribute(me, "material_index", "INT", "FACE", [i % 3 for i in range(len(me.polygons))])
        self.ob = gnlib.add_object(name, me, loc)
        self.t = gnlib.Tree(name)
        self.geo = self.t.gin.outputs[0]

    def n(self, idname, **props):
        return self.t.node(idname, **props)

    def link(self, a, b):
        return self.t.link(a, b)

    def put(self, sock, v):
        if isinstance(v, bpy.types.NodeSocket):
            self.link(v, sock)
        elif v is not None:
            sock.default_value = v

    def read(self, name, dtype):
        na = self.n("GeometryNodeInputNamedAttribute", data_type=dtype)
        na.inputs["Name"].default_value = name
        return na.outputs["Attribute"]

    def out(self, name, sock, domain="POINT"):
        self.t.output(name, sock, SOCK[sock.type if sock.type != "VALUE" else "FLOAT"], domain)

    def geometry(self, idname, geo=None, inputs=None, **props):
        """A node taking geometry geo (the case's current geometry) in its first input, with inputs set, whose first output becomes the case's geometry."""
        nd = self.n(idname, **props)
        self.link(geo or self.geo, nd.inputs[0])
        for k, v in (inputs or {}).items():
            self.put(nd.inputs[k], v)
        self.geo = nd.outputs[0]
        return nd

    def join(self, *socks):
        j = self.n("GeometryNodeJoinGeometry")
        for s in socks:
            self.link(s, j.inputs[0])
        self.geo = j.outputs[0]
        return j

    def done(self):
        self.link(self.geo, self.t.gout.inputs[0])
        self.t.attach(self.ob)


def scene_inputs():
    c = Case("SceneTime")
    st = c.n("GeometryNodeInputSceneTime")
    c.out("seconds", st.outputs["Seconds"])
    c.out("frame", st.outputs["Frame"])
    c.out("viewport", c.n("GeometryNodeIsViewport").outputs[0])
    w = c.n("GeometryNodeWarning")
    w.inputs["Show"].default_value = True
    c.out("warning", w.outputs[0])
    viewer = c.n("GeometryNodeViewer")
    c.link(c.geo, viewer.inputs[0])
    c.done()

    c = Case("MeshInputs")
    c.out("edge_smooth", c.n("GeometryNodeInputEdgeSmooth").outputs[0], "EDGE")
    c.out("face_smooth", c.n("GeometryNodeInputShadeSmooth").outputs[0], "FACE")
    c.out("edge_smooth_points", c.n("GeometryNodeInputEdgeSmooth").outputs[0], "POINT")
    c.out("material_index_out", c.n("GeometryNodeInputMaterialIndex").outputs[0], "FACE")
    c.out("radius_mesh", c.n("GeometryNodeInputRadius").outputs[0])
    c.done()


def switches():
    c = Case("Switches")
    f, v, k = c.read("f", "FLOAT"), c.read("v", "FLOAT_VECTOR"), c.read("k", "INT")
    cmp = c.n("FunctionNodeCompare", data_type="FLOAT", operation="GREATER_THAN")
    c.link(f, cmp.inputs[0])
    for dt, a, b in (("FLOAT", f, 2.5), ("VECTOR", v, (1, 2, 3)), ("INT", k, 7), ("BOOLEAN", True, False), ("RGBA", (0.1, 0.2, 0.3, 1.0), None), ("ROTATION", None, None), ("MATRIX", None, None)):
        s = c.n("GeometryNodeSwitch", input_type=dt)
        c.link(cmp.outputs[0], s.inputs["Switch"])
        c.put(s.inputs["False"], a)
        c.put(s.inputs["True"], b)
        c.out("switch_" + dt.lower(), s.outputs[0], "FACE" if dt == "INT" else "POINT")
    s = c.n("GeometryNodeSwitch", input_type="FLOAT")
    s.inputs["Switch"].default_value = True
    c.put(s.inputs["True"], f)
    c.out("switch_single", s.outputs[0])
    idx = c.n("GeometryNodeInputIndex").outputs[0]
    mod = c.n("ShaderNodeMath", operation="MODULO")
    c.link(idx, mod.inputs[0])
    mod.inputs[1].default_value = 4
    for dt, items in (("FLOAT", (f, 1.5, -2.0)), ("VECTOR", (v, (0, 1, 0), None)), ("INT", (k, 3, -4))):
        s = c.n("GeometryNodeIndexSwitch", data_type=dt)
        s.index_switch_items.new()
        c.link(mod.outputs[0], s.inputs["Index"])
        for i, it in enumerate(items):
            c.put(s.inputs[i + 1], it)
        c.out("index_switch_" + dt.lower(), s.outputs[0])
    for pick in ("A", "B", "C"):
        s = c.n("GeometryNodeMenuSwitch", data_type="FLOAT")
        s.enum_items.new("C")
        c.put(s.inputs[1], f)
        c.put(s.inputs[2], 4.0)
        c.put(s.inputs[3], -1.0)
        s.inputs["Menu"].default_value = pick
        c.out("menu_switch_" + pick, s.outputs[0])
        c.out("menu_is_A_" + pick, s.outputs[1])
        c.out("menu_is_C_" + pick, s.outputs[3])
    # A switch between geometries: the input, or it moved.
    sp = c.n("GeometryNodeSetPosition")
    c.link(c.geo, sp.inputs[0])
    sp.inputs["Offset"].default_value = (0, 0, 1)
    s = c.n("GeometryNodeSwitch", input_type="GEOMETRY")
    s.inputs["Switch"].default_value = True
    c.link(c.geo, s.inputs["False"])
    c.link(sp.outputs[0], s.inputs["True"])
    c.geo = s.outputs[0]
    c.done()


def domains():
    c = Case("DomainSize")
    pts = c.n("GeometryNodePoints")
    pts.inputs["Count"].default_value = 5
    joined = c.join(c.t.gin.outputs[0], pts.outputs[0])
    for comp in ("MESH", "POINTCLOUD", "CURVE", "INSTANCES"):
        ds = c.n("GeometryNodeAttributeDomainSize", component=comp)
        c.link(joined.outputs[0], ds.inputs[0])
        for o in ds.outputs:
            if o.enabled:
                c.out("size_%s_%s" % (comp.lower(), o.name.replace(" ", "_").lower()), o)
    c.done()


def capture():
    c = Case("Capture")
    cap = c.geometry("GeometryNodeCaptureAttribute", domain="POINT")
    cap.capture_items.new("VECTOR", "pos")
    cap.capture_items.new("INT", "idx")
    c.link(c.n("GeometryNodeInputPosition").outputs[0], cap.inputs["pos"])
    c.link(c.n("GeometryNodeInputIndex").outputs[0], cap.inputs["idx"])
    capf = c.geometry("GeometryNodeCaptureAttribute", domain="FACE")
    capf.capture_items.new("VECTOR", "normal")
    capf.capture_items.new("FLOAT", "f")
    c.link(c.n("GeometryNodeInputNormal").outputs[0], capf.inputs["normal"])
    c.link(c.read("f", "FLOAT"), capf.inputs["f"])
    # Moving the points after the capture: the captured values stay those of before.
    sp = c.geometry("GeometryNodeSetPosition", inputs={"Offset": (0.3, -0.2, 0.5)})
    c.out("captured_pos", cap.outputs["pos"])
    c.out("captured_idx", cap.outputs["idx"])
    c.out("captured_normal_face", capf.outputs["normal"], "FACE")
    c.out("captured_normal_point", capf.outputs["normal"], "POINT")
    c.out("captured_f_corner", capf.outputs["f"], "CORNER")
    c.done()


def join():
    c = Case("Join")
    second = c.n("GeometryNodeTransform")
    c.link(c.geo, second.inputs[0])
    second.inputs["Translation"].default_value = (5, 0, 0)
    store = c.n("GeometryNodeStoreNamedAttribute", data_type="INT", domain="FACE")
    c.link(second.outputs[0], store.inputs[0])
    store.inputs["Name"].default_value = "f"
    store.inputs["Value"].default_value = 3
    store2 = c.n("GeometryNodeStoreNamedAttribute", data_type="FLOAT_COLOR", domain="CORNER")
    c.link(store.outputs[0], store2.inputs[0])
    store2.inputs["Name"].default_value = "only_second"
    store2.inputs["Value"].default_value = (0.5, 0.25, 1, 1)
    pts = c.n("GeometryNodePoints")
    pts.inputs["Count"].default_value = 4
    c.link(c.n("GeometryNodeInputIndex").outputs[0], pts.inputs["Position"])
    pts.inputs["Radius"].default_value = 0.2
    store3 = c.n("GeometryNodeStoreNamedAttribute", data_type="FLOAT", domain="POINT")
    c.link(pts.outputs[0], store3.inputs[0])
    store3.inputs["Name"].default_value = "f"
    c.link(c.n("GeometryNodeInputIndex").outputs[0], store3.inputs["Value"])
    c.join(c.t.gin.outputs[0], store2.outputs[0], store3.outputs[0])
    c.done()


def attributes():
    c = Case("StoreAttributes")
    idx = c.n("GeometryNodeInputIndex").outputs[0]
    even = c.n("FunctionNodeCompare", data_type="INT", operation="EQUAL")
    mod = c.n("FunctionNodeIntegerMath", operation="MODULO")
    c.link(idx, mod.inputs[0])
    mod.inputs[1].default_value = 2
    c.link(mod.outputs[0], even.inputs[1])
    for dt, dom, v in (("FLOAT", "POINT", c.read("f", "FLOAT")), ("INT", "FACE", idx), ("BOOLEAN", "EDGE", True), ("FLOAT_VECTOR", "CORNER", c.read("v", "FLOAT_VECTOR")), ("FLOAT_COLOR", "POINT", (0.2, 0.4, 0.6, 0.8)), ("QUATERNION", "FACE", None), ("FLOAT4X4", "POINT", None), ("INT8", "POINT", idx), ("FLOAT2", "CORNER", c.read("v", "FLOAT_VECTOR")), ("BYTE_COLOR", "CORNER", (0.2, 0.4, 0.6, 0.8))):
        st = c.geometry("GeometryNodeStoreNamedAttribute", data_type=dt, domain=dom)
        st.inputs["Name"].default_value = "s_" + dt.lower()
        c.link(even.outputs[0], st.inputs["Selection"])
        c.put(st.inputs["Value"], v)
    # Storing over an attribute of another type and domain replaces it; over a built-in one sets it.
    st = c.geometry("GeometryNodeStoreNamedAttribute", data_type="FLOAT", domain="EDGE")
    st.inputs["Name"].default_value = "k"
    c.link(idx, st.inputs["Value"])
    st = c.geometry("GeometryNodeStoreNamedAttribute", data_type="FLOAT", domain="FACE")
    st.inputs["Name"].default_value = "material_index"
    st.inputs["Value"].default_value = 2.7
    st = c.geometry("GeometryNodeStoreNamedAttribute", data_type="FLOAT", domain="POINT")
    st.inputs["Name"].default_value = ""
    c.geometry("GeometryNodeSetMaterialIndex", inputs={"Selection": even.outputs[0], "Material Index": 5})
    c.geometry("GeometryNodeSetShadeSmooth", domain="FACE", inputs={"Selection": even.outputs[0], "Shade Smooth": True})
    c.geometry("GeometryNodeSetShadeSmooth", domain="EDGE", inputs={"Shade Smooth": False})
    c.geometry("GeometryNodeSetID", inputs={"Selection": even.outputs[0], "ID": idx})
    c.geometry("GeometryNodeSetGeometryName", inputs={"Name": "named"})
    c.done()

    c = Case("RemoveAttributes", (0, 6, 0))
    for name in ("s_a", "s_b", "t_a", "keep"):
        st = c.geometry("GeometryNodeStoreNamedAttribute", data_type="FLOAT", domain="POINT")
        st.inputs["Name"].default_value = name
        st.inputs["Value"].default_value = 1.0
    c.geometry("GeometryNodeRemoveAttribute", inputs={"Name": "f"})
    c.geometry("GeometryNodeRemoveAttribute", inputs={"Name": "s_*", "Pattern Mode": "Wildcard"})
    c.geometry("GeometryNodeRemoveAttribute", inputs={"Name": "*a", "Pattern Mode": "Wildcard"})
    c.geometry("GeometryNodeRemoveAttribute", inputs={"Name": "position"})
    c.geometry("GeometryNodeRemoveAttribute", inputs={"Name": "missing"})
    c.done()

    c = Case("RenameAttributes", (0, 12, 0))
    for name in ("p_one", "p_two", "q"):
        st = c.geometry("GeometryNodeStoreNamedAttribute", data_type="INT", domain="FACE")
        st.inputs["Name"].default_value = name
        st.inputs["Value"].default_value = 4
    c.geometry("GeometryNodeRenameAttribute", inputs={"Old": "f", "New": "g"})
    c.geometry("GeometryNodeRenameAttribute", inputs={"Old": "v", "New": "k", "Overwrite": False})
    c.geometry("GeometryNodeRenameAttribute", inputs={"Old": "q", "New": "k", "Overwrite": True})
    c.geometry("GeometryNodeRenameAttribute", inputs={"Old": "p_", "New": "r_", "Mode": "Prefix"})
    c.geometry("GeometryNodeRenameAttribute", inputs={"Old": "missing", "New": "x"})
    c.done()


def positions():
    c = Case("SetPosition")
    idx = c.n("GeometryNodeInputIndex").outputs[0]
    sel = c.n("FunctionNodeCompare", data_type="INT", operation="LESS_THAN")
    c.link(idx, sel.inputs[0])
    sel.inputs[1].default_value = 9
    # The normals are read before the move, while the faces are still nearly flat.
    c.geometry("GeometryNodeSetPosition", inputs={"Offset": c.n("GeometryNodeInputNormal").outputs[0]})
    c.geometry("GeometryNodeSetPosition", inputs={"Selection": sel.outputs[0], "Position": c.read("v", "FLOAT_VECTOR"), "Offset": (0.1, 0.2, 0.3)})
    c.done()

    for k, (mode, tr) in enumerate((("Components", ((1, -2, 0.5), (0.3, 0.2, -0.4), (1.5, 0.5, -2))), ("Matrix", None))):
        c = Case("Transform" + mode, (0, 6 * (k + 1), 0))
        pts = c.n("GeometryNodePoints")
        pts.inputs["Count"].default_value = 3
        c.link(c.n("GeometryNodeInputIndex").outputs[0], pts.inputs["Position"])
        pts.inputs["Radius"].default_value = 0.3
        c.join(c.t.gin.outputs[0], pts.outputs[0])
        if tr:
            rot = c.n("FunctionNodeEulerToRotation")
            rot.inputs[0].default_value = tr[1]
            c.geometry("GeometryNodeTransform", inputs={"Mode": mode, "Translation": tr[0], "Rotation": rot.outputs[0], "Scale": tr[2]})
        else:
            cm = c.n("FunctionNodeCombineMatrix")
            for i, x in enumerate((1.2, 0.3, 0.1, 0, -0.2, 0.9, 0.4, 0, 0.5, 0.1, 1.4, 0, 2, 1, -1, 1)):
                cm.inputs[i].default_value = x
            c.geometry("GeometryNodeTransform", inputs={"Mode": mode, "Transform": cm.outputs[0]})
        c.done()


def points():
    c = Case("Points")
    idx = c.n("GeometryNodeInputIndex").outputs[0]
    pos = c.n("ShaderNodeCombineXYZ")
    c.link(idx, pos.inputs[0])
    sin = c.n("ShaderNodeMath", operation="SINE")
    c.link(idx, sin.inputs[0])
    c.link(sin.outputs[0], pos.inputs[2])
    pts = c.n("GeometryNodePoints")
    pts.inputs["Count"].default_value = 7
    c.link(pos.outputs[0], pts.inputs["Position"])
    c.link(sin.outputs[0], pts.inputs["Radius"])
    c.geo = pts.outputs[0]
    sel = c.n("FunctionNodeCompare", data_type="INT", operation="GREATER_THAN")
    c.link(idx, sel.inputs[0])
    sel.inputs[1].default_value = 3
    c.geometry("GeometryNodeSetPointRadius", inputs={"Selection": sel.outputs[0], "Radius": 0.75})
    c.geometry("GeometryNodeSetID", inputs={"ID": idx})
    c.geometry("GeometryNodeSetPosition", inputs={"Offset": (0, 0, 1)})
    c.out("radius", c.n("GeometryNodeInputRadius").outputs[0])
    c.out("point_id", c.n("GeometryNodeInputID").outputs[0])
    c.done()

    c = Case("Separate", (0, 6, 0))
    pts = c.n("GeometryNodePoints")
    pts.inputs["Count"].default_value = 2
    joined = c.join(c.t.gin.outputs[0], pts.outputs[0])
    sep = c.n("GeometryNodeSeparateComponents")
    c.link(joined.outputs[0], sep.inputs[0])
    tr = c.n("GeometryNodeTransform")
    c.link(sep.outputs["Point Cloud"], tr.inputs[0])
    tr.inputs["Translation"].default_value = (0, 0, 3)
    c.join(sep.outputs["Mesh"], tr.outputs[0], sep.outputs["Instances"], sep.outputs["Curve"])
    c.done()


scene_inputs()
switches()
domains()
capture()
join()
attributes()
positions()
points()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "geom_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "geom_b52.json"))
