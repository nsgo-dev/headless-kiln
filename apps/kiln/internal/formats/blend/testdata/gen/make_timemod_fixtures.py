# Builds testdata/deform/time/timemod_<suffix>.blend, meshes whose modifier stacks change over the scene's frames 1 to 12: Wavy, a grid under a Wave modifier; Hooked, a grid under a Hook to the empty Handle, which its action moves and turns; Caged, a grid under a Lattice modifier whose lattice Cage its action turns and scales; Carried, a grid its own action moves, under a Hook to the still empty Anchor; Cached, a grid under a Mesh Cache modifier playing timemod_<suffix>.pc2, which the script writes; Abc, a grid read from timemod_<suffix>.abc, an Alembic export of a grid whose shape key the script animates, by a Mesh Sequence Cache modifier; Timed, a grid whose Geometry Nodes modifier lifts it by the Scene Time node's frame; Simmed, a grid whose Geometry Nodes simulation zone lifts it a little more each frame; and Still, a grid under a Wave modifier whose speed is 0, and Held, a grid under a Mesh Cache modifier in Custom play mode, neither of which changes. timemod_<suffix>.json records each mesh's vertices, in its own space, as Blender evaluates them at every frame of the range.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_timemod_fixtures.py -- <testdata dir>/deform/time <suffix>
import bpy
import json
import os
import struct
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import blendscrub  # noqa: E402

blendscrub.install()

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
scene.render.fps = 24
scene.frame_start, scene.frame_end = 1, 12


def grid(name, x, n=5):
    """A flat n by n grid of quads, one unit wide, at x."""
    me = bpy.data.meshes.new(name)
    vs = [(i / n, j / n, 0) for j in range(n + 1) for i in range(n + 1)]
    fs = [(j * (n + 1) + i, j * (n + 1) + i + 1, (j + 1) * (n + 1) + i + 1, (j + 1) * (n + 1) + i) for j in range(n) for i in range(n)]
    me.from_pydata(vs, [], fs)
    o = bpy.data.objects.new(name, me)
    o.location.x = x
    scene.collection.objects.link(o)
    return o


def empty(name, loc):
    e = bpy.data.objects.new(name, None)
    e.location = loc
    scene.collection.objects.link(e)
    return e


def key(o, path, frames):
    """Keys o's path at each (frame, value) of frames."""
    for f, v in frames:
        setattr(o, path, v)
        o.keyframe_insert(path, frame=f)


wavy = grid("Wavy", 0)
w = wavy.modifiers.new("Wave", "WAVE")
w.height, w.width, w.narrowness, w.speed = 0.3, 0.6, 1.5, 0.08
w.start_position_x, w.start_position_y = 0.5, 0.5

hooked = grid("Hooked", 2)
handle = empty("Handle", (3, 1, 0))
group = hooked.vertex_groups.new(name="Tip")
group.add([v.index for v in hooked.data.vertices if v.co.x > 0.7], 1.0, "REPLACE")
h = hooked.modifiers.new("Hook", "HOOK")
h.object, h.vertex_group = handle, "Tip"
key(handle, "location", [(1, (3, 1, 0)), (6, (3.2, 1.1, 0.6)), (12, (2.9, 1, -0.3))])
key(handle, "rotation_euler", [(1, (0, 0, 0)), (12, (0.4, 0, 0.7))])

caged = grid("Caged", 4)
lat = bpy.data.lattices.new("Cage")
lat.points_u = lat.points_v = lat.points_w = 2
cage = bpy.data.objects.new("Cage", lat)
cage.location = (4.5, 0.5, 0)
scene.collection.objects.link(cage)
lm = caged.modifiers.new("Lattice", "LATTICE")
lm.object = cage
lat.points[0].co_deform.z += 0.4
key(cage, "rotation_euler", [(1, (0, 0, 0)), (12, (0, 0.5, 0.3))])
key(cage, "scale", [(1, (1, 1, 1)), (7, (1.4, 1, 0.8)), (12, (1, 1, 1))])

carried = grid("Carried", 6)
anchor = empty("Anchor", (6.5, 0.5, 0.5))
cg = carried.vertex_groups.new(name="All")
cg.add([v.index for v in carried.data.vertices], 1.0, "REPLACE")
ch = carried.modifiers.new("Hook", "HOOK")
ch.object, ch.vertex_group, ch.falloff_type, ch.falloff_radius = anchor, "All", "SMOOTH", 1.2
key(carried, "location", [(1, (6, 0, 0)), (12, (6.4, 0.3, 0.2))])

still = grid("Still", 8)
sw = still.modifiers.new("Wave", "WAVE")
sw.height, sw.speed = 0.2, 0

# A point cache of 12 frames for a 6 by 6 grid, each frame bending it further.
os.makedirs(OUT, exist_ok=True)
n = 36
with open(os.path.join(OUT, "timemod_%s.pc2" % SUFFIX), "wb") as fh:
    fh.write(b"POINTCACHE2\0" + struct.pack("<iiffi", 1, n, 1.0, 1.0, 12))
    for f in range(12):
        for i in range(n):
            x, y = (i % 6) / 5, (i // 6) / 5
            fh.write(struct.pack("<3f", x, y + 0.02 * f * x, 0.1 * f * x * x))
for name, x, kw in (("Cached", 10, {}), ("Held", 12, {"play_mode": "CUSTOM", "eval_frame": 4.5})):
    o = grid(name, x)
    m = o.modifiers.new("MeshCache", "MESH_CACHE")
    m.cache_format, m.filepath, m.frame_start = "PC2", os.path.join(OUT, "timemod_%s.pc2" % SUFFIX), 1
    for a, v in kw.items():
        setattr(m, a, v)

src = grid("AbcSource", 0)
src.shape_key_add(name="Basis")
bend = src.shape_key_add(name="Bend")
for v in bend.data:
    v.co.z = 0.5 * v.co.x * v.co.y
for f, v in ((1, 0.0), (12, 1.0)):
    bend.value = v
    bend.keyframe_insert("value", frame=f)
bpy.ops.object.select_all(action="DESELECT")
src.select_set(True)
bpy.context.view_layer.objects.active = src
abc = os.path.join(OUT, "timemod_%s.abc" % SUFFIX)
bpy.ops.wm.alembic_export(filepath=abc, start=1, end=12, selected=True)
src_mesh, src_action = src.data, src.data.shape_keys.animation_data.action
bpy.data.objects.remove(src)
bpy.data.meshes.remove(src_mesh)
bpy.data.actions.remove(src_action)
before = set(bpy.data.objects)
bpy.ops.wm.alembic_import(filepath=abc)
imported = [o for o in bpy.data.objects if o not in before and o.type == "MESH"][0]
imported.name = "Abc"
imported.constraints.clear()
imported.location = (14, 0, 0)


def nodes_grid(name, x, build):
    o = grid(name, x)
    tree = bpy.data.node_groups.new(name, "GeometryNodeTree")
    tree.interface.new_socket("Geometry", in_out="INPUT", socket_type="NodeSocketGeometry")
    tree.interface.new_socket("Geometry", in_out="OUTPUT", socket_type="NodeSocketGeometry")
    gin, gout = tree.nodes.new("NodeGroupInput"), tree.nodes.new("NodeGroupOutput")
    build(tree, gin.outputs[0], gout.inputs[0])
    o.modifiers.new("Nodes", "NODES").node_group = tree
    return o


def timed(tree, geo, out):
    t = tree.nodes.new("GeometryNodeInputSceneTime")
    pos = tree.nodes.new("GeometryNodeInputPosition")
    sep = tree.nodes.new("ShaderNodeSeparateXYZ")
    mul = tree.nodes.new("ShaderNodeMath")
    mul.operation = "MULTIPLY"
    scale = tree.nodes.new("ShaderNodeMath")
    scale.operation, scale.inputs[1].default_value = "MULTIPLY", 0.05
    comb = tree.nodes.new("ShaderNodeCombineXYZ")
    sp = tree.nodes.new("GeometryNodeSetPosition")
    tree.links.new(pos.outputs[0], sep.inputs[0])
    tree.links.new(t.outputs["Frame"], scale.inputs[0])
    tree.links.new(scale.outputs[0], mul.inputs[0])
    tree.links.new(sep.outputs["X"], mul.inputs[1])
    tree.links.new(mul.outputs[0], comb.inputs["Z"])
    tree.links.new(geo, sp.inputs["Geometry"])
    tree.links.new(comb.outputs[0], sp.inputs["Offset"])
    tree.links.new(sp.outputs[0], out)


def simmed(tree, geo, out):
    si, so = tree.nodes.new("GeometryNodeSimulationInput"), tree.nodes.new("GeometryNodeSimulationOutput")
    si.pair_with_output(so)
    pos = tree.nodes.new("GeometryNodeInputPosition")
    sep = tree.nodes.new("ShaderNodeSeparateXYZ")
    mul = tree.nodes.new("ShaderNodeMath")
    mul.operation = "MULTIPLY"
    comb = tree.nodes.new("ShaderNodeCombineXYZ")
    sp = tree.nodes.new("GeometryNodeSetPosition")
    tree.links.new(geo, si.inputs["Geometry"])
    tree.links.new(pos.outputs[0], sep.inputs[0])
    tree.links.new(si.outputs["Delta Time"], mul.inputs[0])
    tree.links.new(sep.outputs["Y"], mul.inputs[1])
    tree.links.new(mul.outputs[0], comb.inputs["Z"])
    tree.links.new(si.outputs["Geometry"], sp.inputs["Geometry"])
    tree.links.new(comb.outputs[0], sp.inputs["Offset"])
    tree.links.new(sp.outputs[0], so.inputs["Geometry"])
    tree.links.new(so.outputs["Geometry"], out)


timed_ob = nodes_grid("Timed", 16, timed)
simmed_ob = nodes_grid("Simmed", 18, simmed)

# Bind each hook where its object stands at the first frame.
scene.frame_set(1)
for o, m in ((hooked, h), (carried, ch)):
    rel = o.matrix_world.inverted() @ m.object.matrix_world
    m.matrix_inverse = rel.inverted()
    m.center = rel.translation

truth = {}
for f in range(scene.frame_start, scene.frame_end + 1):
    scene.frame_set(f)
    dg = bpy.context.evaluated_depsgraph_get()
    frame = {}
    for o in (wavy, hooked, caged, carried, still, *(bpy.data.objects[k] for k in ("Cached", "Held", "Abc")), timed_ob, simmed_ob):
        ev = o.evaluated_get(dg)
        me = ev.to_mesh()
        frame[o.name] = [[round(c, 6) for c in v.co] for v in me.vertices]
        ev.to_mesh_clear()
    truth[str(f)] = frame

scene.frame_set(1)
# The caches are named relative to the saved file, once Blender has read them.
for o in bpy.data.objects:
    for m in o.modifiers:
        if m.type == "MESH_CACHE":
            m.filepath = "//timemod_%s.pc2" % SUFFIX
        elif m.type == "MESH_SEQUENCE_CACHE":
            m.cache_file.filepath = "//timemod_%s.abc" % SUFFIX
with open(os.path.join(OUT, "timemod_%s.json" % SUFFIX), "w") as fp:
    json.dump(truth, fp, separators=(",", ":"), sort_keys=True)
    fp.write("\n")
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "timemod_%s.blend" % SUFFIX), compress=True, relative_remap=False)
