# Builds testdata/geom/inst_b52.blend, objects whose Geometry Nodes modifiers place, move, realize and read instances: Instance on Points, the instance transform nodes and inputs, Instances to Points, Geometry to Instance, Object Info, Self Object and Collection Info; and inst_b52.json, the whole geometry set Blender evaluates for each, with what each instance reference places; and inst_b52.glb, Blender's glTF export of it.
#
#   timeout 300 Blender -b --factory-startup --python make_inst_fixtures.py -- <testdata dir>/geom
import math
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
row = [0]
SOCK = {"VECTOR": "NodeSocketVector", "ROTATION": "NodeSocketRotation", "MATRIX": "NodeSocketMatrix", "VALUE": "NodeSocketFloat", "INT": "NodeSocketInt", "BOOLEAN": "NodeSocketBool"}


def target(name, loc, rot, scale, verts=((0, 0, 0), (1, 0, 0), (0, 1, 0)), coll=None):
    """A mesh object of one triangle at loc, rotated by Euler rot and scaled, in collection coll or the scene's."""
    me = bpy.data.meshes.new(name)
    me.from_pydata(list(verts), [], [(0, 1, 2)])
    ob = bpy.data.objects.new(name, me)
    ob.location, ob.rotation_euler, ob.scale = loc, rot, scale
    (coll or bpy.context.scene.collection).objects.link(ob)
    return ob


class Case:
    """An object on the test mesh at a transform of its own, whose tree's geometry output is what the nodes added make."""

    def __init__(self, name):
        me = gnlib.test_mesh(name)
        self.ob = gnlib.add_object(name, me, (row[0] * 6, 1, 0.5))
        self.ob.rotation_euler = (0, 0, 0.4)
        row[0] += 1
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

    def idx(self):
        return self.n("GeometryNodeInputIndex").outputs[0]

    def math(self, op, a, b):
        m = self.n("ShaderNodeMath", operation=op)
        self.put(m.inputs[0], a)
        self.put(m.inputs[1], b)
        return m.outputs[0]

    def geometry(self, idname, inputs=None, **props):
        nd = self.n(idname, **props)
        self.link(self.geo, nd.inputs[0])
        for k, v in (inputs or {}).items():
            self.put(nd.inputs[k], v)
        self.geo = nd.outputs[0]
        return nd

    def out(self, name, sock, domain="INSTANCE"):
        self.t.output(name, sock, SOCK[sock.type], domain)

    def done(self):
        self.link(self.geo, self.t.gout.inputs[0])
        self.t.attach(self.ob)

    def scatter(self, instance=None, select=True):
        """Instances of instance (a cone by default) on the points of a 3 by 2 grid, each turned and scaled by its index, with a point attribute w carried to them."""
        grid = self.n("GeometryNodeMeshGrid")
        grid.inputs["Vertices X"].default_value, grid.inputs["Vertices Y"].default_value = 3, 2
        st = self.n("GeometryNodeStoreNamedAttribute", data_type="FLOAT", domain="POINT")
        self.link(grid.outputs[0], st.inputs[0])
        st.inputs["Name"].default_value = "w"
        self.link(self.math("MULTIPLY", self.idx(), 1.5), st.inputs["Value"])
        if instance is None:
            cone = self.n("GeometryNodeMeshCone")
            cone.inputs["Vertices"].default_value = 5
            instance = cone.outputs[0]
        rot = self.n("FunctionNodeEulerToRotation")
        xyz = self.n("ShaderNodeCombineXYZ")
        self.link(self.math("MULTIPLY", self.idx(), 0.3), xyz.inputs[0])
        self.link(self.math("MULTIPLY", self.idx(), -0.2), xyz.inputs[2])
        self.link(xyz.outputs[0], rot.inputs[0])
        sc = self.n("ShaderNodeCombineXYZ")
        self.link(self.math("ADD", self.math("MULTIPLY", self.idx(), 0.1), 0.5), sc.inputs[0])
        sc.inputs[1].default_value, sc.inputs[2].default_value = 1, 0.75
        iop = self.n("GeometryNodeInstanceOnPoints")
        self.link(st.outputs[0], iop.inputs["Points"])
        self.put(iop.inputs["Instance"], instance)
        if select:
            ne = self.n("FunctionNodeCompare", data_type="INT", operation="NOT_EQUAL")
            self.link(self.idx(), ne.inputs[0])
            ne.inputs[1].default_value = 2
            self.link(ne.outputs[0], iop.inputs["Selection"])
        self.link(rot.outputs[0], iop.inputs["Rotation"])
        self.link(sc.outputs[0], iop.inputs["Scale"])
        self.geo = iop.outputs[0]
        return iop


def instancing():
    c = Case("Scatter")
    c.scatter()
    c.done()

    c = Case("ScatterRealized")
    c.scatter()
    c.geometry("GeometryNodeRealizeInstances")
    c.done()

    c = Case("InstanceTransforms")
    c.scatter()
    odd = c.n("FunctionNodeCompare", data_type="INT", operation="EQUAL")
    m = c.n("FunctionNodeIntegerMath", operation="MODULO")
    c.link(c.idx(), m.inputs[0])
    m.inputs[1].default_value = 2
    c.link(m.outputs[0], odd.inputs[0])
    odd.inputs[1].default_value = 1
    rot = c.n("FunctionNodeEulerToRotation")
    rot.inputs[0].default_value = (0.2, -0.5, 0.7)
    c.geometry("GeometryNodeTranslateInstances", {"Translation": (0.5, -1, 2), "Local Space": True})
    c.geometry("GeometryNodeTranslateInstances", {"Selection": odd.outputs[0], "Translation": (1, 0.25, 0), "Local Space": False})
    c.geometry("GeometryNodeRotateInstances", {"Rotation": rot.outputs[0], "Pivot Point": (0.5, 0, 1), "Local Space": True})
    c.geometry("GeometryNodeRotateInstances", {"Selection": odd.outputs[0], "Rotation": rot.outputs[0], "Pivot Point": (1, 2, 0), "Local Space": False})
    c.geometry("GeometryNodeScaleInstances", {"Scale": (1.5, 0.5, 2), "Center": (0.2, 0.1, 0), "Local Space": True})
    c.geometry("GeometryNodeScaleInstances", {"Selection": odd.outputs[0], "Scale": (0.5, 2, 1), "Center": (1, 0, 0), "Local Space": False})
    cm = c.n("FunctionNodeCombineTransform")
    cm.inputs["Translation"].default_value = (3, 2, 1)
    cm.inputs["Scale"].default_value = (2, 2, 0.5)
    first = c.n("FunctionNodeCompare", data_type="INT", operation="EQUAL")
    c.link(c.idx(), first.inputs[0])
    c.geometry("GeometryNodeSetInstanceTransform", {"Selection": first.outputs[0], "Transform": cm.outputs[0]})
    c.out("xf", c.n("GeometryNodeInstanceTransform").outputs[0])
    c.out("rot", c.n("GeometryNodeInputInstanceRotation").outputs[0])
    c.out("scl", c.n("GeometryNodeInputInstanceScale").outputs[0])
    c.done()

    c = Case("InstancesToPoints")
    c.scatter()
    c.geometry("GeometryNodeInstancesToPoints", {"Position": c.n("GeometryNodeInputInstanceScale").outputs[0], "Radius": 0.3})
    c.done()

    c = Case("GeometryToInstance")
    pts = c.n("GeometryNodePoints")
    pts.inputs["Count"].default_value = 3
    cube = c.n("GeometryNodeMeshCube")
    gti = c.n("GeometryNodeGeometryToInstance")
    for s in (c.geo, cube.outputs[0], pts.outputs[0]):
        c.link(s, gti.inputs[0])
    c.geo = gti.outputs[0]
    c.geometry("GeometryNodeTranslateInstances", {"Translation": (0, 0, 1)})
    c.done()

    c = Case("RealizeDepth")
    inner = c.scatter()
    g2i = c.n("GeometryNodeGeometryToInstance")
    c.link(inner.outputs[0], g2i.inputs[0])
    c.geo = g2i.outputs[0]
    c.geometry("GeometryNodeRealizeInstances", {"Depth": 0})
    c.done()


def objects():
    coll = bpy.data.collections.new("Coll")
    bpy.context.scene.collection.children.link(coll)
    coll.instance_offset = (0.5, 0, 0)
    target("CollA", (1, 2, 0), (0.3, 0, 0), (1, 1, 1), coll=coll)
    target("CollB", (-1, 0, 1), (0, 0, 1.2), (0.5, 0.5, 0.5), ((0, 0, 0), (0, 1, 0), (0, 0, 1)), coll=coll)
    tgt = target("Target", (2, -1, 0.5), (0.1, 0.2, 0.3), (1, 2, 0.5))
    tm = bpy.data.materials.new("TargetMat")
    tgt.data.materials.append(tm)

    for space in ("ORIGINAL", "RELATIVE"):
        for inst in (False, True):
            c = Case("ObjectInfo%s%s" % (space.title(), "Instance" if inst else ""))
            oi = c.n("GeometryNodeObjectInfo", transform_space=space)
            oi.inputs["Object"].default_value = tgt
            oi.inputs["As Instance"].default_value = inst
            c.geo = oi.outputs["Geometry"]
            for name in ("Transform", "Location", "Rotation", "Scale"):
                c.out(name.lower(), oi.outputs[name], "POINT" if not inst else "INSTANCE")
            c.done()

    c = Case("SelfObject")
    oi = c.n("GeometryNodeObjectInfo")
    c.link(c.n("GeometryNodeSelfObject").outputs[0], oi.inputs["Object"])
    c.out("loc", oi.outputs["Location"], "POINT")
    io = c.n("GeometryNodeInputObject")
    io.object = tgt
    oi2 = c.n("GeometryNodeObjectInfo")
    c.link(io.outputs[0], oi2.inputs["Object"])
    c.out("tloc", oi2.outputs["Location"], "POINT")
    c.done()

    for space in ("ORIGINAL", "RELATIVE"):
        for sep, reset in ((False, False), (True, False), (True, True)):
            c = Case("Collection%s%s%s" % (space.title(), "Separate" if sep else "", "Reset" if reset else ""))
            ci = c.n("GeometryNodeCollectionInfo", transform_space=space)
            ic = c.n("GeometryNodeInputCollection")
            ic.collection = coll
            c.link(ic.outputs[0], ci.inputs["Collection"])
            ci.inputs["Separate Children"].default_value = sep
            ci.inputs["Reset Children"].default_value = reset
            c.geo = ci.outputs[0]
            c.done()

    c = Case("CollectionRealized")
    ci = c.n("GeometryNodeCollectionInfo", transform_space="RELATIVE")
    ci.inputs["Collection"].default_value = coll
    ci.inputs["Separate Children"].default_value = True
    c.geo = ci.outputs[0]
    c.geometry("GeometryNodeRealizeInstances")
    c.done()

    c = Case("PickInstance")
    ci = c.n("GeometryNodeCollectionInfo")
    ci.inputs["Collection"].default_value = coll
    ci.inputs["Separate Children"].default_value = True
    ci.inputs["Reset Children"].default_value = True
    iop = c.scatter(ci.outputs[0], select=False)
    iop.inputs["Pick Instance"].default_value = True
    c.link(c.idx(), iop.inputs["Instance Index"])
    c.done()


instancing()
objects()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "inst_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "inst_b52.json"))
# Blender's glTF export of the file, which writes each instance as a node of its own, for sceneimport's instancing test.
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "inst_b52.glb"), export_format="GLB", export_apply=True, export_gn_mesh=True)
