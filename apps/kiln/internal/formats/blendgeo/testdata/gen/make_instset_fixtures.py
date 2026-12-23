# Builds testdata/geom/instset_b52.blend, objects whose Geometry Nodes modifiers run the attribute and setter nodes on instances of a geometry of a mesh, a point cloud and a Bézier curve, once and twice nested: Store Named Attribute on each domain, Remove Named Attribute and the Set nodes, which change the geometry the instances place unless they change the instances themselves, as Set ID, Set Position and Store Named Attribute on the instance domain do; and instset_b52.json, the whole geometry set Blender evaluates for each, with what each instance reference places.
#
#   timeout 300 Blender -b --factory-startup --python make_instset_fixtures.py -- <testdata dir>/geom
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
row = [0]


def case(name, setter, nested=False, realize=False):
    """An object whose tree places the instanced geometry on two points, twice nested when nested is set, and runs setter on the instances."""
    t = gnlib.Tree(name)
    line = t.node("GeometryNodeMeshLine")
    line.inputs["Count"].default_value = 2
    cube = t.node("GeometryNodeMeshCube")
    pts = t.node("GeometryNodePoints")
    pts.inputs["Count"].default_value = 2
    curve = t.node("GeometryNodeCurvePrimitiveBezierSegment")
    j = t.node("GeometryNodeJoinGeometry")
    for s in (cube.outputs[0], pts.outputs[0], curve.outputs[0]):
        t.link(s, j.inputs[0])
    geo = j.outputs[0]
    for _ in range(2 if nested else 1):
        iop = t.node("GeometryNodeInstanceOnPoints")
        t.link(line.outputs[0], iop.inputs["Points"])
        t.link(geo, iop.inputs["Instance"])
        geo = iop.outputs[0]
    geo = setter(t, geo)
    if realize:
        r = t.node("GeometryNodeRealizeInstances")
        t.link(geo, r.inputs[0])
        geo = r.outputs[0]
    t.link(geo, t.gout.inputs[0])
    ob = gnlib.add_object(name, bpy.data.meshes.new(name), (row[0] * 6, 0, 0))
    row[0] += 1
    t.attach(ob)


def index_value(t, n, key, scale=1.0):
    """Links a value of the element index times scale plus one to input key of node n."""
    idx = t.node("GeometryNodeInputIndex")
    m = t.node("ShaderNodeMath", operation="MULTIPLY_ADD")
    t.link(idx.outputs[0], m.inputs[0])
    m.inputs[1].default_value = scale
    m.inputs[2].default_value = 1
    t.link(m.outputs[0], n.inputs[key])


def node(idname, inputs=None, indexed=None, **props):
    def build(t, geo):
        n = t.node(idname, **props)
        for k, v in (inputs or {}).items():
            n.inputs[k].default_value = v
        if indexed:
            index_value(t, n, indexed, 0.25)
        t.link(geo, n.inputs[0])
        return n.outputs[0]

    return build


def store(domain, dt="FLOAT"):
    return node("GeometryNodeStoreNamedAttribute", {"Name": "g"}, "Value", data_type=dt, domain=domain)


for d in ("POINT", "EDGE", "FACE", "CORNER", "CURVE", "INSTANCE"):
    case("Store" + d.title(), store(d))
case("StorePointNested", store("POINT"), nested=True)
case("StoreInstanceNested", store("INSTANCE"), nested=True)
case("StorePointRealized", store("POINT"), realize=True)
case("StoreInstanceRealized", store("INSTANCE"), realize=True)
case("RemoveRadius", node("GeometryNodeRemoveAttribute", {"Name": "radius"}))
case("SetID", node("GeometryNodeSetID", indexed="ID"))
case("SetIDNested", node("GeometryNodeSetID", indexed="ID"), nested=True)
case("SetPosition", node("GeometryNodeSetPosition", {"Offset": (0, 0, 5)}))
case("SetPositionNested", node("GeometryNodeSetPosition", {"Offset": (0, 0, 5)}), nested=True)
case("SetMaterialIndex", node("GeometryNodeSetMaterialIndex", indexed="Material Index"))
case("SetPointRadius", node("GeometryNodeSetPointRadius", indexed="Radius"))
case("SetShadeSmooth", node("GeometryNodeSetShadeSmooth", {"Shade Smooth": False}))
case("SetShadeSmoothEdge", node("GeometryNodeSetShadeSmooth", {"Shade Smooth": False}, domain="EDGE"))
case("SetShadeSmoothNested", node("GeometryNodeSetShadeSmooth", {"Shade Smooth": False}), nested=True)
case("SetCurveRadius", node("GeometryNodeSetCurveRadius", indexed="Radius"))
case("SetCurveTilt", node("GeometryNodeSetCurveTilt", indexed="Tilt"))
case("SetSplineCyclic", node("GeometryNodeSetSplineCyclic", {"Cyclic": True}))
case("SetSplineResolution", node("GeometryNodeSetSplineResolution", {"Resolution": 5}))
case("SetHandlePositions", node("GeometryNodeSetCurveHandlePositions", {"Offset": (0, 0, 1)}))
case("SetCurveNormal", node("GeometryNodeSetCurveNormal", {"Mode": "Z Up"}))


def capture_stored(t, geo):
    """Captures the index plus one on the point domain and stores what was captured as attribute c."""
    cap = t.node("GeometryNodeCaptureAttribute", domain="POINT")
    cap.capture_items.new("FLOAT", "v")
    index_value(t, cap, 1)
    t.link(geo, cap.inputs[0])
    st = t.node("GeometryNodeStoreNamedAttribute", data_type="FLOAT", domain="POINT")
    st.inputs["Name"].default_value = "c"
    t.link(cap.outputs[0], st.inputs[0])
    t.link(cap.outputs[1], st.inputs["Value"])
    return st.outputs[0]


case("CaptureStored", capture_stored)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "instset_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "instset_b52.json"))
