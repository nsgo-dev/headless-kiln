# Builds testdata/curve/fill_b52.blend, objects whose Geometry Nodes modifiers fill curves with Fill Curve: a concave outline either way round and off its plane, an outline with a hole wound either way under each fill rule, two outlines kept apart by group ID, an open curve, and N-gons of outlines with and without holes, one hole, two holes, a hole near a corner, a long thin hole and a hole wound the same way under Non-Zero; and fill_b52.json, the whole geometry set Blender evaluates for each. The outlines' points are irregular, so no four lie on a circle and the triangulation has no ties.
#
#   timeout 300 Blender -b --factory-startup --python make_fill_fixtures.py -- <testdata dir>/curve
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
from curvelib import index, math, node, obj  # noqa: E402

CONCAVE = [(0, 0, 0), (3.1, -0.2, 0.3), (3.7, 1.3, 0.1), (2.2, 1.1, -0.2), (2.6, 2.9, 0), (0.9, 2.3, 0.4), (-0.4, 3.1, 0), (0.3, 1.4, 0.2)]
OUTER = [(-2.1, -1.9, 0), (2.3, -2.2, 0), (2.6, 1.7, 0), (0.2, 2.9, 0), (-2.4, 2.1, 0)]
HOLE = [(-0.7, -0.6, 0), (0.9, -0.8, 0), (1.1, 0.7, 0), (-0.3, 1.2, 0)]
HOLE2 = [(1.2, 1.3, 0), (1.9, 1.1, 0), (1.7, 2.0, 0)]
HOLE3 = [(-1.6, -1.2, 0), (-0.9, -1.4, 0), (-1.1, -0.5, 0), (-1.8, 0.1, 0)]
WIDE = [(-3.1, -1.0, 0), (4.2, -1.3, 0), (4.5, 1.1, 0), (1.3, 1.6, 0), (-2.9, 1.2, 0)]
SLOT = [(-1.9, -0.4, 0), (2.8, -0.6, 0), (3.1, 0.3, 0), (-2.2, 0.5, 0)]
APART = [(5.1, 0.2, 0), (7.3, -0.1, 0), (6.4, 2.2, 0)]
OPEN = [(0, 0, 0), (2.2, 0.3, 0), (2.9, 2.1, 0), (0.7, 2.7, 0), (-0.5, 1.6, 0)]


def outlines(name, loops, closed=True):
    verts, edges = [], []
    for loop in loops:
        k = len(loop) if closed else len(loop) - 1
        edges += [(len(verts) + i, len(verts) + (i + 1) % len(loop)) for i in range(k)]
        verts += loop
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, edges, [])
    me.update()
    return gnlib.add_object(name, me, (0, -20, 0))


def rev(loop):
    return list(reversed(loop))


sources = {
    "Concave": outlines("Concave", [CONCAVE]),
    "ConcaveCW": outlines("ConcaveCW", [rev(CONCAVE)]),
    "Holed": outlines("Holed", [OUTER, rev(HOLE)]),
    "HoledSame": outlines("HoledSame", [OUTER, HOLE]),
    "TwoHoles": outlines("TwoHoles", [OUTER, rev(HOLE), rev(HOLE2)]),
    "Corner": outlines("Corner", [OUTER, rev(HOLE3)]),
    "Slot": outlines("Slot", [WIDE, rev(SLOT)]),
    "Apart": outlines("Apart", [OUTER, APART]),
    "Open": outlines("Open", [OPEN], closed=False),
}


def curves(src):
    def build(t):
        n = t.node("GeometryNodeObjectInfo")
        n.inputs["Object"].default_value = sources[src]
        return node(t, n.outputs["Geometry"], "GeometryNodeMeshToCurve")
    return build


def fill(src, mode="Triangles", rule=None, groups=False):
    def build(t):
        n = t.node("GeometryNodeFillCurve")
        t.link(curves(src)(t), n.inputs[0])
        n.inputs["Mode"].default_value = mode
        if rule:
            n.inputs["Fill Rule"].default_value = rule
        if groups:
            t.link(math(t, "GREATER_THAN", index(t), 0.5), n.inputs["Group ID"])
        return n.outputs[0]
    return build


cases = {
    "FillConcave": fill("Concave"),
    "FillConcaveCW": fill("ConcaveCW"),
    "FillHoled": fill("Holed"),
    "FillHoledNonZero": fill("Holed", rule="Non-Zero"),
    "FillHoledSame": fill("HoledSame"),
    "FillHoledSameNonZero": fill("HoledSame", rule="Non-Zero"),
    "FillApart": fill("Apart"),
    "FillApartGroups": fill("Apart", groups=True),
    "FillOpen": fill("Open"),
    "FillTwoHoles": fill("TwoHoles"),
    "FillCorner": fill("Corner"),
    "FillSlot": fill("Slot"),
    "FillHoledNgon": fill("Holed", mode="N-gons"),
    "FillHoledSameNgon": fill("HoledSame", mode="N-gons", rule="Non-Zero"),
    "FillTwoHolesNgon": fill("TwoHoles", mode="N-gons"),
    "FillCornerNgon": fill("Corner", mode="N-gons"),
    "FillSlotNgon": fill("Slot", mode="N-gons"),
    "FillConcaveNgon": fill("Concave", mode="N-gons"),
    "FillApartNgon": fill("Apart", mode="N-gons"),
}
for name, build in cases.items():
    obj(name, build)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "fill_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "fill_b52.json"))
