# Builds testdata/deform/time/timemod7_<suffix>.blend, meshes whose Geometry Nodes modifiers change over the scene's frames 1 to 12 through the inputs their actions key or their drivers set: Lifted, a grid whose group moves it by its Offset vector input times its Amount float input, both keyed, unless its Flip boolean input, which a driver sets to 2.1 before frame 7 and to 0.6 from it, switches the offset to its opposite; and Split, a grid whose group subdivides it by its Level integer input, which a driver sets to the frame over 5, so its vertex count changes. timemod7_<suffix>.json records each mesh's vertices, in its own space, as Blender evaluates them at every frame of the range.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_timemod7_fixtures.py -- <testdata dir>/deform/time <suffix>
import bpy
import json
import os
import random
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
rng = random.Random(5)


def grid(name, x, n=3):
    """A bumpy n by n grid of quads, one unit wide, at x."""
    me = bpy.data.meshes.new(name)
    vs = [(i / n, j / n, rng.uniform(-0.1, 0.1)) for j in range(n + 1) for i in range(n + 1)]
    fs = [(j * (n + 1) + i, j * (n + 1) + i + 1, (j + 1) * (n + 1) + i + 1, (j + 1) * (n + 1) + i) for j in range(n) for i in range(n)]
    me.from_pydata(vs, [], fs)
    o = bpy.data.objects.new(name, me)
    o.location.x = x
    scene.collection.objects.link(o)
    return o


def group(name, inputs):
    """A node group with a geometry input and output and the inputs (name, socket type), returning it, its nodes, its links, its Group Input and Group Output and the identifiers of the inputs by name."""
    t = bpy.data.node_groups.new(name, "GeometryNodeTree")
    t.interface.new_socket("Geometry", in_out="INPUT", socket_type="NodeSocketGeometry")
    t.interface.new_socket("Geometry", in_out="OUTPUT", socket_type="NodeSocketGeometry")
    ids = {}
    for n, typ in inputs:
        ids[n] = t.interface.new_socket(n, in_out="INPUT", socket_type=typ).identifier
    gi, go = t.nodes.new("NodeGroupInput"), t.nodes.new("NodeGroupOutput")
    return t, t.nodes, t.links, gi, go, ids


def inp(ident):
    """The path, relative to its object, of the value of the modifier GeometryNodes gives the input ident of its group, as Blender 5.2 keys it."""
    return 'modifiers["GeometryNodes"].properties.inputs.%s.value' % ident


lifted = grid("Lifted", 0)
t, nodes, links, gi, go, ids = group("Lift", [("Offset", "NodeSocketVector"), ("Amount", "NodeSocketFloat"), ("Flip", "NodeSocketBool")])
scale = nodes.new("ShaderNodeVectorMath")
scale.operation = "SCALE"
links.new(gi.outputs["Offset"], scale.inputs[0])
links.new(gi.outputs["Amount"], scale.inputs["Scale"])
neg = nodes.new("ShaderNodeVectorMath")
neg.operation = "SCALE"
neg.inputs["Scale"].default_value = -1
links.new(scale.outputs[0], neg.inputs[0])
sw = nodes.new("GeometryNodeSwitch")
sw.input_type = "VECTOR"
links.new(gi.outputs["Flip"], sw.inputs["Switch"])
links.new(scale.outputs[0], sw.inputs["False"])
links.new(neg.outputs[0], sw.inputs["True"])
sp = nodes.new("GeometryNodeSetPosition")
links.new(gi.outputs["Geometry"], sp.inputs["Geometry"])
links.new(sw.outputs[0], sp.inputs["Offset"])
links.new(sp.outputs[0], go.inputs[0])
md = lifted.modifiers.new("GeometryNodes", "NODES")
md.node_group = t
for f, off, amount in [(1, (0.0, 0.0, 0.2), 0.5), (12, (0.3, -0.2, 1.0), 2.0)]:
    getattr(md.properties.inputs, ids["Offset"]).value = off
    getattr(md.properties.inputs, ids["Amount"]).value = amount
    lifted.keyframe_insert(inp(ids["Offset"]), frame=f)
    lifted.keyframe_insert(inp(ids["Amount"]), frame=f)
for layer in lifted.animation_data.action.layers:
    for strip in layer.strips:
        for bag in strip.channelbags:
            for fc in bag.fcurves:
                for kp in fc.keyframe_points:
                    kp.interpolation = "LINEAR"
dr = lifted.driver_add(inp(ids["Flip"])).driver
dr.type, dr.expression = "SCRIPTED", "(frame < 7) * 1.5 + 0.6"

split = grid("Split", 3, n=2)
t, nodes, links, gi, go, ids = group("Split", [("Level", "NodeSocketInt")])
sub = nodes.new("GeometryNodeSubdivideMesh")
links.new(gi.outputs["Geometry"], sub.inputs["Mesh"])
links.new(gi.outputs["Level"], sub.inputs["Level"])
links.new(sub.outputs[0], go.inputs[0])
md = split.modifiers.new("GeometryNodes", "NODES")
md.node_group = t
dr = split.driver_add(inp(ids["Level"])).driver
dr.type, dr.expression = "SCRIPTED", "frame / 5"

objects = (lifted, split)
truth = {}
for f in range(scene.frame_start, scene.frame_end + 1):
    scene.frame_set(f)
    dg = bpy.context.evaluated_depsgraph_get()
    frame = {}
    for o in objects:
        ev = o.evaluated_get(dg)
        me = ev.to_mesh()
        frame[o.name] = [[round(c, 6) for c in v.co] for v in me.vertices]
        ev.to_mesh_clear()
    truth[str(f)] = frame

scene.frame_set(1)
os.makedirs(OUT, exist_ok=True)
with open(os.path.join(OUT, "timemod7_%s.json" % SUFFIX), "w") as fp:
    json.dump(truth, fp, separators=(",", ":"), sort_keys=True)
    fp.write("\n")
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "timemod7_%s.blend" % SUFFIX), compress=True, relative_remap=False)
