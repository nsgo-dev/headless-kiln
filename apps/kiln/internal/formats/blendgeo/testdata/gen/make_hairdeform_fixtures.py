# Builds testdata/curve/hairdeform_b52.blend, hair groomed on surface meshes whose Deform Curves on Surface modifiers move it with the surface: a flat-shaded surface bent by a shape key, a smooth one by a shape key, a vertex-group-masked key and a key relative to another, one posed by an armature whose pose is animated, and one without the rest position attribute, which the node needs, so its hair stays; the hair's roots are at UVs inside faces, on edges, on vertices and outside the UV map; and hairdeform_b52.json, the curves Blender evaluates for each.
#
#   timeout 300 Blender -b --factory-startup --python make_hairdeform_fixtures.py -- <testdata dir>/curve
import math
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402
from mathutils import Vector  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
sc = bpy.context.scene
row = [0]

# UVs inside faces, on an edge, on a vertex, on the corner of the map and outside it.
UVS = [(0.13, 0.27), (0.81, 0.33), (0.66, 0.9), (0.05, 0.95), (0.4, 0.1), (0.25, 0.4), (0.5, 0.6), (0.6, 0.6), (0.125, 0.125), (1.0, 1.0), (1.5, 0.5), (0.3125, 0.3125)]


def surface(name, smooth, rest=True):
    """A wavy 5x5 grid with a UV map, moved and turned."""
    bpy.ops.mesh.primitive_grid_add(x_subdivisions=4, y_subdivisions=4, size=2)
    ob = bpy.context.object
    ob.name = ob.data.name = name
    ob.location = (row[0] * 4 + 0.3, -0.2, 0.1)
    ob.rotation_euler = (0.1, 0.2, 0.3)
    row[0] += 1
    for v in ob.data.vertices:
        v.co.z = 0.1 * math.sin(2 * v.co.x) * math.cos(v.co.y)
    for p in ob.data.polygons:
        p.use_smooth = smooth
    ob.add_rest_position_attribute = rest
    return ob


def on_surface(surf, uv):
    """The point at uv on the surface's rest mesh and its face normal there, in world space; the mesh's centre for a uv outside the map."""
    me = surf.data
    me.calc_loop_triangles()
    uvs = me.uv_layers["UVMap"].data
    for t in me.loop_triangles:
        a, b, c = (Vector(uvs[i].uv) for i in t.loops)
        d = (b - a).cross(c - a)
        if abs(d) < 1e-12:
            continue
        u = (b - Vector(uv)).cross(c - Vector(uv)) / d
        v = (c - Vector(uv)).cross(a - Vector(uv)) / d
        w = 1 - u - v
        if min(u, v, w) >= -1e-6:
            p = sum((me.vertices[i].co * k for i, k in zip(t.vertices, (u, v, w))), Vector())
            return surf.matrix_world @ p, (surf.matrix_world.to_3x3() @ t.normal).normalized()
    return surf.matrix_world.translation.copy(), Vector((0, 0, 1))


def hair(name, surf):
    """Hair of four-point curves rooted on surf at UVS, growing along its normal and bending, with a Deform Curves on Surface modifier."""
    c = bpy.data.hair_curves.new(name)
    c.add_curves([4] * len(UVS))
    ob = bpy.data.objects.new(name, c)
    sc.collection.objects.link(ob)
    ob.location = surf.location + Vector((0.1, 0.2, -0.1))
    ob.rotation_euler = (0.0, -0.1, 0.25)
    c.surface = surf
    c.surface_uv_map = "UVMap"
    bpy.context.view_layer.update()
    inv = ob.matrix_world.inverted()
    a = c.attributes.new("surface_uv_coordinate", "FLOAT2", "CURVE")
    a.data.foreach_set("vector", [x for uv in UVS for x in uv])
    n = 0
    for k, uv in enumerate(UVS):
        root, nor = on_surface(surf, uv)
        side = nor.cross(Vector((1, 0, 0))).normalized()
        for i in range(4):
            c.points[n].position = inv @ (root + nor * (0.15 * i) + side * (0.02 * i * i + 0.01 * k))
            n += 1
    t = gnlib.Tree(name)
    d = t.node("GeometryNodeDeformCurvesOnSurface")
    t.link(t.gin.outputs[0], d.inputs[0])
    t.link(d.outputs[0], t.gout.inputs[0])
    t.attach(ob)
    return ob


def bend(surf, value):
    surf.shape_key_add(name="Basis")
    k = surf.shape_key_add(name="Bend")
    for i, v in enumerate(surf.data.vertices):
        x, y, z = v.co
        k.data[i].co = (x + 0.2 * y * y, y + 0.1 * x, z + 0.4 * x * x - 0.2 * y)
    k.value = value
    return k


s = surface("KeyFlat", False)
bend(s, 1.0)
hair("HairKeyFlat", s)

s = surface("KeySmooth", True)
bend(s, 0.7)
g = s.vertex_groups.new(name="Mask")
for v in s.data.vertices:
    g.add([v.index], max(0, min(1, v.co.y + 0.5)), "REPLACE")
lift = s.shape_key_add(name="Lift")
for i, v in enumerate(s.data.vertices):
    lift.data[i].co = v.co + Vector((0, 0, 0.3))
lift.vertex_group = "Mask"
lift.value = 0.5
twist = s.shape_key_add(name="Twist")
twist.relative_key = s.data.shape_keys.key_blocks["Bend"]
for i, v in enumerate(s.data.shape_keys.key_blocks["Bend"].data):
    x, y, z = v.co
    twist.data[i].co = (x - 0.15 * y, y + 0.15 * x, z)
twist.value = 0.6
muted = s.shape_key_add(name="Muted")
for i, v in enumerate(s.data.vertices):
    muted.data[i].co = v.co * 3
muted.value = 1.0
muted.mute = True
hair("HairKeySmooth", s)

s = surface("Posed", True)
bend(s, 0.4)
ad = bpy.data.armatures.new("Rig")
rig = bpy.data.objects.new("Rig", ad)
sc.collection.objects.link(rig)
rig.location = s.location + Vector((0.2, 0.1, 0))
rig.rotation_euler = (0, 0, 0.3)
bpy.context.view_layer.objects.active = rig
bpy.ops.object.mode_set(mode="EDIT")
ba = ad.edit_bones.new("A")
ba.head, ba.tail = (-1, 0, 0), (0, 0, 0)
bb = ad.edit_bones.new("B")
bb.head, bb.tail, bb.parent, bb.use_connect = (0, 0, 0), (1, 0, 0), ba, True
bpy.ops.object.mode_set(mode="OBJECT")
ga, gb, gx = (s.vertex_groups.new(name=n) for n in ("A", "B", "X"))
for v in s.data.vertices:
    w = min(1, max(0, (v.co.x + 0.6) / 1.2))
    ga.add([v.index], 0.8 * (1 - w), "REPLACE")
    gb.add([v.index], w, "REPLACE")
    gx.add([v.index], 0.5, "REPLACE")
s.modifiers.new("Armature", "ARMATURE").object = rig
for name, frames in {"A": [(1, (0, 0, 0)), (11, (0.2, 0, -0.4))], "B": [(1, (0, 0, 0)), (11, (0.6, 0.4, 1.2))]}.items():
    pb = rig.pose.bones[name]
    pb.rotation_mode = "XYZ"
    for f, r in frames:
        pb.rotation_euler = r
        pb.keyframe_insert("rotation_euler", frame=f)
sc.frame_set(6)
hair("HairPosed", s)

s = surface("NoRest", True, rest=False)
bend(s, 1.0)
hair("HairNoRest", s)

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "hairdeform_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "hairdeform_b52.json"), types=("CURVES",))
