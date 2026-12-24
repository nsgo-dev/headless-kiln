# Builds testdata/mesh/distribute_b52.blend, objects whose Geometry Nodes modifiers scatter points with Distribute Points on Faces, in Random and Poisson Disk mode, over several seeds and densities, with density and selection fields read from attributes, on flat, smooth and upside-down surfaces, inside instances and feeding Instance on Points; and distribute_b52.json, the whole geometry set Blender evaluates for each, the points' Normal and Rotation stored as attributes N and R.
#
#   timeout 300 Blender -b --factory-startup --disable-autoexec --python make_distribute_fixtures.py -- <testdata dir>/mesh
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
vals = gnlib.Values(88)
row = [0]


def attributed(me):
    """Mesh me with attributes of every kind Distribute Points on Faces carries to its points, and one on its edges, which it leaves out."""
    gnlib.set_attribute(me, "pf", "FLOAT", "POINT", [vals.one("FLOAT") for _ in me.vertices])
    gnlib.set_attribute(me, "pi", "INT", "POINT", [vals.one("INT") for _ in me.vertices])
    gnlib.set_attribute(me, "pb", "BOOLEAN", "POINT", [vals.one("BOOLEAN") for _ in me.vertices])
    gnlib.set_attribute(me, "pc", "FLOAT_COLOR", "POINT", [vals.one("FLOAT_COLOR") for _ in me.vertices])
    gnlib.set_attribute(me, "fk", "INT", "FACE", [vals.one("INT") for _ in me.polygons])
    gnlib.set_attribute(me, "fq", "QUATERNION", "FACE", [vals.one("QUATERNION") for _ in me.polygons])
    gnlib.set_attribute(me, "cv", "FLOAT_VECTOR", "CORNER", [vals.one("FLOAT_VECTOR") for _ in me.loops])
    gnlib.set_attribute(me, "cq", "QUATERNION", "CORNER", [vals.one("QUATERNION") for _ in me.loops])
    gnlib.set_attribute(me, "e", "INT", "EDGE", [vals.one("INT") for _ in me.edges])
    uv = me.uv_layers.new(name="uv")
    for lp in me.loops:
        co = me.vertices[lp.vertex_index].co
        uv.data[lp.index].uv = (co.x * 0.3, co.y * 0.4)
    return me


def fields_mesh(name):
    """The test mesh with density d and selection s on its points."""
    me = gnlib.test_mesh(name)
    gnlib.set_attribute(me, "d", "FLOAT", "POINT", [float((i * 7) % 11) * 4.0 - 6.0 for i in range(len(me.vertices))])
    gnlib.set_attribute(me, "u", "FLOAT", "POINT", [float((i * 5) % 9) / 8.0 for i in range(len(me.vertices))])
    gnlib.set_attribute(me, "s", "BOOLEAN", "POINT", [i % 4 != 1 for i in range(len(me.vertices))])
    gnlib.set_attribute(me, "fs", "BOOLEAN", "FACE", [i % 3 != 2 for i in range(len(me.polygons))])
    return me


def plane(name, up=True):
    """Two triangles and a quad level at height 0.2, facing up or down."""
    me = bpy.data.meshes.new(name)
    verts = [(0, 0, 0.2), (2, 0, 0.2), (2, 1.5, 0.2), (0, 1.5, 0.2), (3, 0.5, 0.2)]
    faces = [(0, 1, 2, 3), (1, 4, 2)]
    if not up:
        faces = [tuple(reversed(f)) for f in faces]
    me.from_pydata(verts, [], faces)
    me.update()
    return me


def bumpy(name):
    """A 5 by 5 grid of bumps, shaded smooth, so the corner normals differ inside each face."""
    me = gnlib.grid_mesh(name, 5)
    me.shade_smooth()
    return me


class Case:
    """An object on mesh me whose tree scatters points on its input geometry, the node's Normal and Rotation stored as N and R."""

    def __init__(self, name, me):
        self.ob = gnlib.add_object(name, me, (row[0] * 6, 0, 0))
        row[0] += 1
        self.t = gnlib.Tree(name)
        self.geo = self.t.gin.outputs[0]

    def n(self, idname, inputs=None, **props):
        nd = self.t.node(idname, **props)
        for k, v in (inputs or {}).items():
            if isinstance(v, bpy.types.NodeSocket):
                self.t.link(v, nd.inputs[k])
            else:
                nd.inputs[k].default_value = v
        return nd

    def attr(self, name, dtype="FLOAT"):
        a = self.n("GeometryNodeInputNamedAttribute", data_type=dtype)
        a.inputs["Name"].default_value = name
        return a.outputs[0]

    def scatter(self, method, inputs, geo=None):
        d = self.n("GeometryNodeDistributePointsOnFaces", inputs, distribute_method=method)
        self.t.link(geo or self.geo, d.inputs["Mesh"])
        return d

    def points(self, d):
        """Makes the scattered points the output, with their normals and rotations."""
        self.t.link(d.outputs["Points"], self.t.gout.inputs[0])
        self.t.output("N", d.outputs["Normal"], "NodeSocketVector")
        self.t.output("R", d.outputs["Rotation"], "NodeSocketRotation")
        self.t.attach(self.ob)


def random_cases():
    for name, density, seed in (("RandomS0", 12.0, 0), ("RandomS7", 30.0, 7), ("RandomSNeg", 5.5, -3), ("RandomSBig", 21.0, 123456)):
        me = attributed(gnlib.test_mesh(name))
        if name == "RandomS7":
            gnlib.set_attribute(me, "radius", "FLOAT", "POINT", [0.1 * (i + 1) for i in range(len(me.vertices))])
        c = Case(name, me)
        c.points(c.scatter("RANDOM", {"Density": density, "Seed": seed}))
    c = Case("RandomField", fields_mesh("RandomField"))
    c.points(c.scatter("RANDOM", {"Density": c.attr("d"), "Selection": c.attr("s", "BOOLEAN"), "Seed": 4}))
    c = Case("RandomFaceSelection", fields_mesh("RandomFaceSelection"))
    c.points(c.scatter("RANDOM", {"Density": 25.0, "Selection": c.attr("fs", "BOOLEAN"), "Seed": 9}))


def poisson_cases():
    for name, dmin, dmax, factor, seed in (("PoissonS0", 0.1, 40.0, 1.0, 0), ("PoissonS5", 0.2, 60.0, 0.7, 5), ("PoissonDense", 0.05, 150.0, 1.0, 11)):
        c = Case(name, attributed(gnlib.test_mesh(name)))
        c.points(c.scatter("POISSON", {"Distance Min": dmin, "Density Max": dmax, "Density Factor": factor, "Seed": seed}))
    c = Case("PoissonField", fields_mesh("PoissonField"))
    c.points(c.scatter("POISSON", {"Distance Min": 0.08, "Density Max": 50.0, "Density Factor": c.attr("u"), "Selection": c.attr("s", "BOOLEAN"), "Seed": 2}))


def surface_cases():
    c = Case("Smooth", bumpy("Smooth"))
    c.points(c.scatter("RANDOM", {"Density": 10.0, "Seed": 1}))
    c = Case("PlaneUp", plane("PlaneUp"))
    c.points(c.scatter("RANDOM", {"Density": 6.0, "Seed": 3}))
    c = Case("PlaneDown", plane("PlaneDown", up=False))
    c.points(c.scatter("POISSON", {"Distance Min": 0.15, "Density Max": 20.0, "Seed": 3}))


def instance_cases():
    # Points scattered on the test mesh place cones turned by Rotation and scaled by a random value per point, which reads the points' ids. The mesh has no face within a degree of level: there the rotation about Z turns on the last bits of the normal, which kiln computes with float rounding of its own.
    c = Case("OnPoints", gnlib.test_mesh("OnPoints"))
    d = c.scatter("RANDOM", {"Density": 6.0, "Seed": 6})
    cone = c.n("GeometryNodeMeshCone", {"Vertices": 6, "Depth": 0.3, "Radius Bottom": 0.08})
    rnd = c.n("FunctionNodeRandomValue", {"Min": 0.5, "Max": 1.5, "Seed": 2}, data_type="FLOAT")
    iop = c.n("GeometryNodeInstanceOnPoints", {"Rotation": d.outputs["Rotation"], "Scale": rnd.outputs[0]})
    c.t.link(d.outputs["Points"], iop.inputs["Points"])
    c.t.link(cone.outputs["Mesh"], iop.inputs["Instance"])
    c.t.link(iop.outputs["Instances"], c.t.gout.inputs[0])
    c.t.attach(c.ob)
    # A mesh inside an instance is scattered there; curves and point clouds beside it are left out.
    c = Case("Mixed", gnlib.test_mesh("Mixed"))
    gi = c.n("GeometryNodeGeometryToInstance")
    c.t.link(c.n("GeometryNodeMeshGrid", {"Vertices X": 3, "Vertices Y": 3}).outputs[0], gi.inputs[0])
    mtp = c.n("GeometryNodeMeshToPoints")
    c.t.link(c.geo, mtp.inputs[0])
    j = c.n("GeometryNodeJoinGeometry")
    for s in (gi.outputs[0], c.n("GeometryNodeCurvePrimitiveCircle").outputs[0], mtp.outputs[0], c.geo):
        c.t.link(s, j.inputs[0])
    c.points(c.scatter("RANDOM", {"Density": 8.0, "Seed": 2}, geo=j.outputs[0]))


random_cases()
poisson_cases()
surface_cases()
instance_cases()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "distribute_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "distribute_b52.json"))
