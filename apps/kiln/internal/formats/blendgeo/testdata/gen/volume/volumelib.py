"""Shared helpers for the volume fixture generators: a Case is an object whose tree ends in geometry it builds up, a Volume Cube and its density grid, density fields that vary over a cube, and Field to Grid."""

import random

import gnlib
import bpy

row = [0]


class Case:
    """An object whose tree ends in the geometry geo it is given, with attributes stored on it."""

    def __init__(self, name, pts=None):
        self.name = name
        self.t = gnlib.Tree(name)
        if pts is None:
            me = gnlib.grid_mesh(name + "Mesh", 2)
        else:
            me = bpy.data.meshes.new(name + "Mesh")
            me.from_pydata(pts, [], [])
            me.update()
        self.ob = gnlib.add_object(name, me, (0, row[0] * 4.0, 0))
        row[0] += 1
        self.geo = self.t.gin.outputs[0]

    def n(self, idname, inputs=None, **props):
        nd = self.t.node(idname, **props)
        for k, v in (inputs or {}).items():
            if isinstance(v, bpy.types.NodeSocket):
                self.t.link(v, nd.inputs[k])
            else:
                nd.inputs[k].default_value = v
        return nd

    def store(self, name, socket, dt, domain="POINT"):
        s = self.n("GeometryNodeStoreNamedAttribute", {"Geometry": self.geo, "Name": name, "Value": socket}, data_type=dt, domain=domain)
        self.geo = s.outputs[0]

    def points(self, grid, dt="FLOAT", info=True):
        """Makes the geometry the points of grid, each with its value, index, tile flag and extent, and the grid's transform and background."""
        gp = self.n("GeometryNodeGridToPoints", {"Grid": grid}, data_type=dt)
        self.geo = gp.outputs["Points"]
        for out, sdt in (("Value", {"FLOAT": "FLOAT", "INT": "INT", "BOOLEAN": "BOOLEAN", "VECTOR": "FLOAT_VECTOR"}[dt]), ("X", "INT"), ("Y", "INT"), ("Z", "INT"), ("Is Tile", "BOOLEAN"), ("Extent", "INT")):
            self.store(out.lower().replace(" ", "_"), gp.outputs[out], sdt)
        if info:
            gi = self.n("GeometryNodeGridInfo", {"Grid": grid}, data_type=dt)
            self.store("transform", gi.outputs["Transform"], "FLOAT4X4")
            self.store("background", gi.outputs["Background Value"], {"FLOAT": "FLOAT", "INT": "INT", "BOOLEAN": "BOOLEAN", "VECTOR": "FLOAT_VECTOR"}[dt])

    def done(self):
        self.t.link(self.geo, self.t.gout.inputs[0])
        self.t.attach(self.ob)


def cube(c, res, lo=(-1, -1, -1), hi=(1, 1, 1), density=0.7, background=0.0):
    """A Volume Cube node of resolution res over lo to hi, and its density grid."""
    vc = c.n("GeometryNodeVolumeCube", {"Density": density, "Background": background, "Min": lo, "Max": hi, "Resolution X": res[0], "Resolution Y": res[1], "Resolution Z": res[2]})
    g = c.n("GeometryNodeGetNamedGrid", {"Volume": vc.outputs[0], "Name": "density"})
    return vc, g.outputs["Grid"]


def field(c):
    """A density field that varies over the cube: 0.3x - 0.2y + 0.5z + xy."""
    pos = c.n("GeometryNodeInputPosition").outputs[0]
    dot = c.n("ShaderNodeVectorMath", {0: pos, 1: (0.3, -0.2, 0.5)}, operation="DOT_PRODUCT").outputs["Value"]
    sep = c.n("ShaderNodeSeparateXYZ", {0: pos})
    xy = c.n("ShaderNodeMath", {0: sep.outputs[0], 1: sep.outputs[1]}, operation="MULTIPLY").outputs[0]
    return c.n("ShaderNodeMath", {0: dot, 1: xy}, operation="ADD").outputs[0]


def steps(c):
    """A density field of whole steps along X, round(x) / 4 + 1/4, which is the background 0.25 on the middle third of the cube."""
    sep = c.n("ShaderNodeSeparateXYZ", {0: c.n("GeometryNodeInputPosition").outputs[0]})
    r = c.n("ShaderNodeMath", {0: sep.outputs[0]}, operation="ROUND").outputs[0]
    return c.n("ShaderNodeMath", {0: r, 1: 0.25, 2: 0.25}, operation="MULTIPLY_ADD").outputs[0]


def to_grid(c, topology, items, dt_topology="FLOAT"):
    """A Field to Grid node over topology with items, each (name, data type, field socket or value), and its output sockets by name."""
    ftg = c.n("GeometryNodeFieldToGrid", data_type=dt_topology)
    c.t.link(topology, ftg.inputs["Topology"])
    for name, dt, src in items:
        ftg.grid_items.new(dt, name)
        if isinstance(src, bpy.types.NodeSocket):
            c.t.link(src, ftg.inputs[name])
        else:
            ftg.inputs[name].default_value = src
    return {name: ftg.outputs[name] for name, _, _ in items}
