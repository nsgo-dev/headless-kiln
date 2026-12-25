# Builds testdata/nodereads/nodereads_b52.blend, meshes whose Geometry Nodes modifiers read objects that change over the scene's frames 1 to 12: the mesh Mover and the empty Handle their actions move, the curve Hooked, whose end a hook to Handle moves, the mesh Made, whose own nodes move it by Handle's location, and the still mesh Rock. By reading them, these change: Relative, Mover's geometry in its own space; Input, moved by Handle's location, an input of the modifier; Nested, the same through a node group; Picked, the same through a Switch; Gathered, a collection that holds Mover; Followed, a strip along Hooked's curve; Chained, Made's geometry; and Walker and Itself, which their own actions move, Rock's geometry in Walker's space and moved by its own location. These do not: Place, Mover's geometry in Mover's own space; Pacer, which its action moves, Rock's geometry in Rock's own space; Unused, whose Object Info reads Mover but goes nowhere; and Muted, whose link from it is muted. The file is saved at frame 5. nodereads_b52.json records each mesh's vertices, in its own space, as Blender evaluates them at every frame of the range and at frame 0, where Blender's glTF exporter poses the scene.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_nodereads_fixtures.py -- <testdata dir>/nodereads
import bpy
import json
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

blendscrub.install()

OUT = sys.argv[sys.argv.index("--") + 1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
scene.render.fps = 24
scene.frame_start, scene.frame_end = 1, 12


def add(name, data, loc=(0, 0, 0)):
    o = bpy.data.objects.new(name, data)
    o.location = loc
    scene.collection.objects.link(o)
    return o


def triangle(name, loc=(0, 0, 0)):
    me = bpy.data.meshes.new(name)
    me.from_pydata([(0, 0, 0), (1, 0, 0), (0.2, 1, 0.3)], [], [(0, 1, 2)])
    return add(name, me, loc)


def move(o, to, turn=0.0):
    """Keys o's location, and its turn about Z, from where it is to to, linearly."""
    o.keyframe_insert("location", frame=1)
    o.keyframe_insert("rotation_euler", frame=1)
    o.location, o.rotation_euler.z = to, turn
    o.keyframe_insert("location", frame=12)
    o.keyframe_insert("rotation_euler", frame=12)
    for layer in o.animation_data.action.layers:
        for strip in layer.strips:
            for bag in strip.channelbags:
                for fc in bag.fcurves:
                    for kp in fc.keyframe_points:
                        kp.interpolation = "LINEAR"


mover = triangle("Mover", (1, 2, 0))
move(mover, (3, 1, 2), 0.8)
handle = add("Handle", None, (0.5, 0, 0))
move(handle, (0.5, 1.5, -1))
rock = triangle("Rock", (-1, 0, 1))
cu = bpy.data.curves.new("Hooked", "CURVE")
cu.dimensions = "3D"
sp = cu.splines.new("POLY")
sp.points.add(2)
for p, co in zip(sp.points, ((0, 0, 0), (0, 1, 0), (1, 1, 1))):
    p.co = (*co, 1)
hooked = add("Hooked", cu)
md = hooked.modifiers.new("Hook", "HOOK")
md.object = handle
md.vertex_indices_set([2])
box = bpy.data.collections.new("Box")
scene.collection.children.link(box)
box.objects.link(mover)


def tree(name, build):
    """A node group from the geometry and an object to the geometry build returns, given the tree and its Group Input node."""
    t = bpy.data.node_groups.new(name, "GeometryNodeTree")
    t.interface.new_socket("Geometry", in_out="INPUT", socket_type="NodeSocketGeometry")
    t.interface.new_socket("Object", in_out="INPUT", socket_type="NodeSocketObject")
    t.interface.new_socket("Geometry", in_out="OUTPUT", socket_type="NodeSocketGeometry")
    gi, go = t.nodes.new("NodeGroupInput"), t.nodes.new("NodeGroupOutput")
    t.links.new(build(t, gi), go.inputs[0])
    return t


def nodes(o, build, value=None):
    md = o.modifiers.new("Nodes", "NODES")
    md.node_group = tree(o.name, build)
    if value:
        ident = next(i.identifier for i in md.node_group.interface.items_tree if i.name == "Object")
        getattr(md.properties.inputs, ident).value = value
    return o


def info(t, source, relative=False):
    """An Object Info node of source, an object or an output socket."""
    n = t.nodes.new("GeometryNodeObjectInfo")
    n.transform_space = "RELATIVE" if relative else "ORIGINAL"
    if isinstance(source, bpy.types.Object):
        n.inputs["Object"].default_value = source
    else:
        t.links.new(source, n.inputs["Object"])
    return n


def geometry(source, relative=False):
    return lambda t, gi: info(t, source, relative).outputs["Geometry"]


def moved(source):
    """The geometry moved by the location of source, an object, or of the object source returns the socket of, given the tree and its Group Input node."""
    def build(t, gi):
        n = info(t, source if isinstance(source, bpy.types.Object) else source(t, gi))
        p = t.nodes.new("GeometryNodeSetPosition")
        t.links.new(gi.outputs["Geometry"], p.inputs["Geometry"])
        t.links.new(n.outputs["Location"], p.inputs["Offset"])
        return p.outputs[0]
    return build


def itself(t, gi):
    return t.nodes.new("GeometryNodeSelfObject").outputs[0]


def picked(t, gi):
    n = t.nodes.new("GeometryNodeSwitch")
    n.input_type = "OBJECT"
    n.inputs["Switch"].default_value = True
    n.inputs["False"].default_value = rock
    n.inputs["True"].default_value = handle
    return n.outputs[0]


def gathered(t, gi):
    n = t.nodes.new("GeometryNodeCollectionInfo")
    n.inputs["Collection"].default_value = box
    r = t.nodes.new("GeometryNodeRealizeInstances")
    t.links.new(n.outputs[0], r.inputs["Geometry"])
    return r.outputs[0]


def followed(t, gi):
    n = t.nodes.new("GeometryNodeCurveToMesh")
    t.links.new(info(t, hooked).outputs["Geometry"], n.inputs["Curve"])
    line = t.nodes.new("GeometryNodeCurvePrimitiveLine")
    line.inputs["End"].default_value = (0.2, 0, 0)
    t.links.new(line.outputs[0], n.inputs["Profile Curve"])
    return n.outputs[0]


inner = tree("By Object", moved(lambda t, gi: gi.outputs["Object"]))


def nested(t, gi):
    n = t.nodes.new("GeometryNodeGroup")
    n.node_tree = inner
    t.links.new(gi.outputs["Geometry"], n.inputs["Geometry"])
    n.inputs["Object"].default_value = handle
    return n.outputs[0]


def unused(t, gi):
    info(t, mover, True)
    return gi.outputs["Geometry"]


def muted(t, gi):
    n = t.nodes.new("GeometryNodeJoinGeometry")
    t.links.new(gi.outputs["Geometry"], n.inputs[0])
    t.links.new(info(t, mover, True).outputs["Geometry"], n.inputs[0]).is_muted = True
    return n.outputs[0]


made = nodes(triangle("Made"), moved(handle))
walker, own, pacer = triangle("Walker", (4, 0, 0)), triangle("Itself", (0, 4, 0)), triangle("Pacer", (0, 0, 4))
for o in (walker, own, pacer):
    move(o, (5, 5, 1), 0.5)
objects = (
    nodes(triangle("Relative", (0, 1, 0)), geometry(mover, True)),
    nodes(triangle("Input"), moved(lambda t, gi: gi.outputs["Object"]), handle),
    nodes(triangle("Nested"), nested),
    nodes(triangle("Picked"), moved(picked)),
    nodes(triangle("Gathered"), gathered),
    nodes(triangle("Followed"), followed),
    nodes(triangle("Chained"), geometry(made)),
    nodes(walker, geometry(rock, True)),
    nodes(own, moved(itself)),
    nodes(triangle("Place"), geometry(mover)),
    nodes(pacer, geometry(rock)),
    nodes(triangle("Unused"), unused),
    nodes(triangle("Muted"), muted),
)
truth = {}
for f in [0, *range(scene.frame_start, scene.frame_end + 1)]:
    scene.frame_set(f)
    dg = bpy.context.evaluated_depsgraph_get()
    frame = {}
    for o in objects:
        ev = o.evaluated_get(dg)
        m = ev.to_mesh()
        frame[o.name] = [[round(c, 6) for c in v.co] for v in m.vertices]
        ev.to_mesh_clear()
    truth[str(f)] = frame

scene.frame_set(5)
os.makedirs(OUT, exist_ok=True)
with open(os.path.join(OUT, "nodereads_b52.json"), "w") as fp:
    json.dump(truth, fp, separators=(",", ":"), sort_keys=True)
    fp.write("\n")
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "nodereads_b52.blend"), compress=True, relative_remap=False)
