# Builds testdata/mesh/uvunwrap_b52.blend, objects whose Geometry Nodes modifiers store UV Unwrap's UVs on their corners as uv, by each method it evaluates, with seams, a selection, closed and tube-shaped islands and Fill Holes on and off; and uvunwrap_b52.json, the whole geometry set Blender evaluates for each.
#
#   timeout 300 Blender -b --factory-startup --disable-autoexec --python make_uvunwrap_fixtures.py -- <testdata dir>/mesh
import math
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
row = [0]


def wavy_grid(name, n=7):
    """An n by n grid of quads over [-1, 1]^2, bent into a saddle with a ripple so it does not flatten without distortion."""
    me = bpy.data.meshes.new(name)
    verts = []
    for y in range(n):
        for x in range(n):
            u, v = 2 * x / (n - 1) - 1, 2 * y / (n - 1) - 1
            verts.append((u, v, 0.35 * u * v + 0.08 * math.sin(3 * u + 2 * v)))
    faces = [(y * n + x, y * n + x + 1, (y + 1) * n + x + 1, (y + 1) * n + x) for y in range(n - 1) for x in range(n - 1)]
    me.from_pydata(verts, [], faces)
    me.update()
    return me


def dome(name, rings=5, segs=12):
    """An open dome of triangles round its pole and quads below, down to a rim at the equator."""
    me = bpy.data.meshes.new(name)
    verts = [(0, 0, 1)]
    for r in range(1, rings + 1):
        phi = 0.5 * math.pi * r / rings
        for s in range(segs):
            th = 2 * math.pi * s / segs
            verts.append((math.sin(phi) * math.cos(th), math.sin(phi) * math.sin(th), math.cos(phi) * (1 + 0.1 * math.sin(3 * th))))
    ix = lambda r, s: 0 if r == 0 else 1 + (r - 1) * segs + s % segs  # noqa: E731
    faces = [(0, ix(1, s), ix(1, s + 1)) for s in range(segs)]
    faces += [(ix(r, s), ix(r + 1, s), ix(r + 1, s + 1), ix(r, s + 1)) for r in range(1, rings) for s in range(segs)]
    me.from_pydata(verts, [], faces)
    me.update()
    return me


def tube(name, segs=12, r1=1.0, r2=0.6):
    """An open tapered tube of quads in three bands, without caps: an island with two boundary loops."""
    me = bpy.data.meshes.new(name)
    verts = []
    for b in range(4):
        r = r1 + (r2 - r1) * b / 3
        for s in range(segs):
            th = 2 * math.pi * s / segs
            verts.append((r * math.cos(th), r * math.sin(th), 0.6 * b))
    faces = [(b * segs + s, b * segs + (s + 1) % segs, (b + 1) * segs + (s + 1) % segs, (b + 1) * segs + s) for b in range(3) for s in range(segs)]
    me.from_pydata(verts, [], faces)
    me.update()
    return me


def cube(name):
    me = bpy.data.meshes.new(name)
    verts = [(x, y, z) for z in (-1, 1) for y in (-1, 1) for x in (-1, 1)]
    faces = [(0, 2, 3, 1), (4, 5, 7, 6), (0, 1, 5, 4), (2, 6, 7, 3), (0, 4, 6, 2), (1, 3, 7, 5)]
    me.from_pydata(verts, [], faces)
    me.update()
    return me


def edge_flags(me, pred):
    """A boolean edge attribute seam, true on the edges whose end points pred accepts."""
    gnlib.set_attribute(me, "seam", "BOOLEAN", "EDGE", [bool(pred(me.vertices[e.vertices[0]].co, me.vertices[e.vertices[1]].co)) for e in me.edges])
    return me


def case(name, me, method="Angle Based", margin=0.001, fill=True, seam=False, sel=None):
    """An object on mesh me storing, on its corners as uv, UV Unwrap's UVs by method, cut along the seam edge attribute when seam is set and unwrapping the faces sel accepts by their centre."""
    ob = gnlib.add_object(name, me, (row[0] * 4, 0, 0))
    row[0] += 1
    t = gnlib.Tree(name)
    n = t.node("GeometryNodeUVUnwrap")
    n.inputs["Method"].default_value = method
    n.inputs["Margin"].default_value = margin
    n.inputs["Fill Holes"].default_value = fill
    if seam:
        a = t.node("GeometryNodeInputNamedAttribute", data_type="BOOLEAN")
        a.inputs["Name"].default_value = "seam"
        t.link(a.outputs[0], n.inputs["Seam"])
    if sel:
        gnlib.set_attribute(me, "sel", "BOOLEAN", "FACE", [bool(sel(p.center)) for p in me.polygons])
        a = t.node("GeometryNodeInputNamedAttribute", data_type="BOOLEAN")
        a.inputs["Name"].default_value = "sel"
        t.link(a.outputs[0], n.inputs["Selection"])
    t.output("uv", n.outputs[0], "NodeSocketVector", "CORNER")
    t.attach(ob)


def cases():
    case("UnwrapGridAngle", wavy_grid("UnwrapGridAngle"))
    case("UnwrapGridConformal", wavy_grid("UnwrapGridConformal"), method="Conformal")
    case("UnwrapGridMargin", wavy_grid("UnwrapGridMargin"), margin=0.2)
    case("UnwrapDomeAngle", dome("UnwrapDomeAngle"))
    case("UnwrapDomeConformal", dome("UnwrapDomeConformal"), method="Conformal")
    # A seam across the middle and one that stops short, a slit the island opens along.
    case("UnwrapSeams", edge_flags(wavy_grid("UnwrapSeams"), lambda a, b: (abs(a.x) < 1e-4 and abs(b.x) < 1e-4) or (abs(a.y - 1 / 3) < 1e-4 and abs(b.y - 1 / 3) < 1e-4 and a.x > 0.3 and b.x > 0.3)), seam=True)
    case("UnwrapSelection", wavy_grid("UnwrapSelection"), sel=lambda c: c.x + 0.5 * c.y < 0.2)
    case("UnwrapCubeClosed", cube("UnwrapCubeClosed"))
    case("UnwrapCubeSeams", edge_flags(cube("UnwrapCubeSeams"), lambda a, b: (a.z > 0 and b.z > 0 and (a.y > 0 or b.y > 0)) or (a.z < 0 and b.z < 0 and (a.y > 0 or b.y > 0)) or (a.x == b.x and a.y == b.y and a.y > 0 and a.x > 0)), seam=True)
    case("UnwrapTubeFill", tube("UnwrapTubeFill"))
    case("UnwrapTubeNoFill", tube("UnwrapTubeNoFill"), fill=False)
    case("UnwrapTubeSeam", edge_flags(tube("UnwrapTubeSeam"), lambda a, b: a.y == 0 and b.y == 0 and a.x > 0 and b.x > 0), seam=True)


cases()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "uvunwrap_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "uvunwrap_b52.json"))
