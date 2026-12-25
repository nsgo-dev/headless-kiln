# Builds testdata/boolean_<suffix>.blend, meshes run through the Boolean modifier with different operands and settings, and boolean_<suffix>.json.gz, each such mesh as Blender evaluates it: its vertex, edge and face counts, bounds and volume, material slots, and per vertex, face, corner and seam edge the values blendgen carries, keyed by position and by the "ff" face attribute that names each source face, since kiln does not keep Blender's element order.
#
#   timeout 300 Blender -b --factory-startup --python make_boolean.py -- <blendgen testdata dir> <suffix>
import bpy
import bmesh
import gzip
import json
import math
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = os.path.abspath(args[0]), args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
mats = {n: bpy.data.materials.new(n) for n in ("A0", "A1", "A2", "B0", "B1", "C0")}
mats["-"] = None
hidden = bpy.data.collections.new("Operands")
scene.collection.children.link(hidden)


def decorate(me, base, slots, groups):
    """Gives every element of me values to follow: a face attribute ff numbering the faces from base, point, corner and colour values, a vertex group weight, seams, flat faces and material indices over slots."""
    for n in slots:
        me.materials.append(mats[n])
    ff = me.attributes.new("ff", "FLOAT", "FACE")
    for i, d in enumerate(ff.data):
        d.value = base + i
    f = me.attributes.new("f", "FLOAT", "POINT")
    for i, d in enumerate(f.data):
        d.value = base + 0.5 * i
    fc = me.attributes.new("fc", "FLOAT", "CORNER")
    for i, d in enumerate(fc.data):
        d.value = base + 0.25 * i
    col = me.color_attributes.new("Col", "FLOAT_COLOR", "CORNER")
    for i, d in enumerate(col.data):
        d.color = (math.sin(i) * 0.5 + 0.5, (i % 7) / 7, (base % 13) / 13, 1)
    for p in me.polygons:
        p.material_index = p.index % max(1, len(slots))
        p.use_smooth = p.index % 3 == 0
    for e in me.edges:
        e.use_seam = e.index % 4 == 1
    return groups


def add_mesh(name, maker, base, slots, loc=(0, 0, 0), rot=(0, 0, 0), scale=(1, 1, 1), groups=("G",), coll=None):
    maker()
    o = bpy.context.active_object
    o.name = o.data.name = name
    o.location, o.rotation_euler, o.scale = loc, rot, scale
    decorate(o.data, base, slots, groups)
    for g in groups:
        vg = o.vertex_groups.new(name=g)
        for v in o.data.vertices:
            vg.add([v.index], ((base + v.index) % 17) / 17, "REPLACE")
    if coll is not None:
        for c in o.users_collection:
            c.objects.unlink(o)
        coll.objects.link(o)
    return o


cube = lambda size=2: (lambda: bpy.ops.mesh.primitive_cube_add(size=size))
sphere = lambda: bpy.ops.mesh.primitive_uv_sphere_add(radius=0.7, segments=12, ring_count=7)
cylinder = lambda: bpy.ops.mesh.primitive_cylinder_add(radius=0.3, depth=3, vertices=10)

cases = []


def case(name, operand, op="DIFFERENCE", a_loc=(0, 0, 0), a_rot=(0, 0, 0), a_slots=("A0", "A1"), **kw):
    a = add_mesh(name, cube(), 100, a_slots, loc=a_loc, rot=a_rot)
    m = a.modifiers.new("Boolean", "BOOLEAN")
    m.operation = op
    m.solver = kw.get("solver", "EXACT")
    m.material_mode = kw.get("material_mode", "INDEX")
    if isinstance(operand, bpy.types.Collection):
        m.operand_type = "COLLECTION"
        m.collection = operand
    else:
        m.object = operand
    cases.append(a)
    return a


def cutter(name, maker, base, loc, rot=(0, 0, 0), scale=(1, 1, 1), slots=("B0", "B1"), groups=("G", "Bonly"), coll=hidden):
    return add_mesh(name, maker, base, slots, loc=loc, rot=rot, scale=scale, groups=groups, coll=coll)


box = cutter("CutBox", cube(1), 1000, (0.6, 0.4, 0.3), rot=(0.3, 0.2, 0.1), slots=("B0", "B1", "A0"))
for op in ("DIFFERENCE", "UNION", "INTERSECT"):
    case("Box" + op.title(), box, op)
case("BoxTransfer", box, material_mode="TRANSFER")
case("BoxOneSlot", box, a_slots=("A0",))
case("BoxMoved", box, a_loc=(0.1, -0.2, 0.15), a_rot=(0.05, 0.1, -0.2))
case("BoxManifold", box, solver="MANIFOLD")
tunnel = cutter("CutTunnel", cylinder, 2000, (0.1, -0.1, 0.05), rot=(math.pi / 2, 0, 0.2))
case("Tunnel", tunnel)
case("TunnelUnion", tunnel, "UNION")
ball = cutter("CutBall", sphere, 3000, (0.8, 0.7, 0.75), slots=("C0",))
case("Ball", ball)
case("BallIntersect", ball, "INTERSECT", material_mode="TRANSFER")
mirrored = cutter("CutMirrored", cube(1), 4000, (-0.7, 0.5, -0.6), rot=(0.2, 0.4, 0.3), scale=(-1, 0.8, 1.1))
case("Mirrored", mirrored)
smooth = cutter("CutSmooth", cube(1), 5000, (-0.6, -0.7, 0.65), rot=(0.4, 0.1, 0.5))
smooth.modifiers.new("Subdivision", "SUBSURF").levels = 1
case("OperandModifiers", smooth)
group = bpy.data.collections.new("Cutters")
hidden.children.link(group)
child = bpy.data.collections.new("MoreCutters")
group.children.link(child)
cutter("CutA", cube(1), 6000, (0.9, -0.5, 0.0), rot=(0.1, 0.3, 0.2), coll=group)
cutter("CutB", sphere, 7000, (-0.9, 0.6, 0.4), coll=group)
cutter("CutC", cube(0.8), 8000, (0.0, 0.2, 1.0), rot=(0.6, 0.2, 0.1), coll=child)
case("Collection", group)
case("CollectionUnion", group, "UNION", material_mode="TRANSFER")
# Index Based gives a face the target's slot that holds its material, or that is empty as its own is, before its own slot's index; a slot linked to the object holds the object's material, or none.
second = cutter("CutSecond", cube(1), 9000, (0.6, 0.4, 0.3), rot=(0.3, 0.2, 0.1), slots=("A1",))
for name, solver in (("Second", "EXACT"), ("SecondFloat", "FLOAT"), ("SecondManifold", "MANIFOLD")):
    case(name, second, solver=solver)
swapped = cutter("CutSwapped", cube(1), 10000, (0.6, 0.4, 0.3), rot=(0.3, 0.2, 0.1), slots=("A1", "A0"))
case("Swapped", swapped)
empty = cutter("CutEmpty", cube(1), 11000, (0.6, 0.4, 0.3), rot=(0.3, 0.2, 0.1), slots=("-", "C0"))
case("EmptySlot", empty, a_slots=("A0", "-"))
linked = case("LinkedEmptySlot", second)
linked.material_slots[1].link = "OBJECT"
linked.material_slots[1].material = None
linked = case("LinkedSlot", second)
linked.material_slots[0].link = "OBJECT"
linked.material_slots[0].material = mats["A1"]
hidden.hide_viewport = False

bpy.context.view_layer.update()
dg = bpy.context.evaluated_depsgraph_get()
r = lambda x: round(x, 6)
golden = {}


def slots(a, ev):
    """The names of the materials object a is drawn with, its evaluated copy being ev. A slot linked to the object draws the object's own material, or none, where Python's evaluated slot gives the mesh's instead of none."""
    own = [s.material if s.link == "OBJECT" else None for s in a.material_slots]
    linked = [s.link == "OBJECT" for s in a.material_slots]
    mats = [own[i] if i < len(own) and linked[i] else s.material for i, s in enumerate(ev.material_slots)]
    return [m.name if m else "" for m in mats]


for a in cases:
    ev = a.evaluated_get(dg)
    me = ev.to_mesh()
    bm = bmesh.new()
    bm.from_mesh(me)
    volume = bm.calc_volume(signed=True)
    bm.free()
    ff, f, fc = me.attributes["ff"].data, me.attributes["f"].data, me.attributes["fc"].data
    col = me.color_attributes["Col"].data
    uv = me.uv_layers[0].data
    groups = [g.name for g in ev.vertex_groups]
    co = [tuple(v.co) for v in me.vertices]
    golden[a.name] = {
        "Vertices": len(me.vertices), "Edges": len(me.edges), "Faces": len(me.polygons),
        "Volume": volume,
        "Lo": [min(p[k] for p in co) for k in range(3)] if co else [],
        "Hi": [max(p[k] for p in co) for k in range(3)] if co else [],
        "Slots": slots(a, ev),
        "Verts": [[r(x) for x in v.co] + [r(f[v.index].value), r(sum(g.weight for g in v.groups if g.group == groups.index("G")))] for v in me.vertices],
        "Faces2": [[r(ff[p.index].value), p.material_index, 0 if p.use_smooth else 1] for p in me.polygons],
        "Corners": [[r(ff[p.index].value)] + [r(x) for x in co[me.loops[l].vertex_index]] + [r(uv[l].uv[0]), r(uv[l].uv[1]), r(fc[l].value)] + [r(x) for x in col[l].color] for p in me.polygons for l in p.loop_indices],
        "Seams": [[r(x) for x in co[e.vertices[0]] + co[e.vertices[1]]] for e in me.edges if e.use_seam],
    }
    ev.to_mesh_clear()

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "boolean_%s.blend" % SUFFIX), compress=True)
with gzip.open(os.path.join(OUT, "boolean_%s.json.gz" % SUFFIX), "wt", compresslevel=9) as fh:
    json.dump(golden, fh, separators=(",", ":"), sort_keys=True)
print("wrote", len(golden), "cases")
