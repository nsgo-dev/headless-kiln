# Builds testdata/nodereads/readmesh_b52.blend, meshes whose modifiers read an object whose mesh data its action keys over the scene's frames 1 to 6: the triangle Keyed, with a keyed vertex, the triangle Level, with a keyed attribute h, and the tetrahedron Cutter, with a keyed tip. By reading them, these change: Geometry, Keyed's geometry; Attribute, Level's geometry raised by h; Chained, the geometry of Made, whose own nodes give it Keyed's; Cut, a cube a Boolean cuts Cutter from; Cuts, one a Boolean cuts a collection's objects from, Cutter and Drill, which its own action moves; Capped, an array ending with Keyed; Wrapped, a grid shrinkwrapped onto Keyed; Bound, a triangle a Surface Deform binds to Keyed; Stepped, which a simulation zone moves at each step by a tenth of where Keyed's keyed vertex then is; Grown, which one moves so by its own keyed vertex; and Follower, Grown's geometry. Place, moved by Keyed's location alone, does not. Wire, whose nodes move it by the location of the empty Handle its action moves, Hooked, a hook to Handle moves, and Repeated, an array whose count is keyed, are loose edges that change, and Still ones that do not. The file is saved at frame 4. readmesh_b52.json records each mesh's vertices, in its own space, as Blender evaluates them at every frame of the range and at frame 0, where Blender's glTF exporter poses the scene.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_readmesh_fixtures.py -- <testdata dir>/nodereads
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
scene.frame_start, scene.frame_end = 1, 6


def add(name, data, loc=(0, 0, 0)):
    o = bpy.data.objects.new(name, data)
    o.location = loc
    scene.collection.objects.link(o)
    return o


def mesh(name, verts, faces, edges=(), loc=(0, 0, 0)):
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, edges, faces)
    return add(name, me, loc)


def triangle(name, loc=(0, 0, 0)):
    return mesh(name, [(0, 0, 0), (1, 0, 0), (0.2, 1, 0.3)], [(0, 1, 2)], loc=loc)


def wire(name):
    return mesh(name, [(0, 0, 0), (1, 0, 0), (0.2, 1, 0.3)], [], [(0, 1), (1, 2)])


def cube(name):
    return mesh(name, [(x, y, z) for z in (-1, 1) for y in (-1, 1) for x in (-1, 1)], [(0, 2, 3, 1), (4, 5, 7, 6), (0, 1, 5, 4), (2, 6, 7, 3), (0, 4, 6, 2), (1, 3, 7, 5)])


def drill(name, x, y, up=False):
    """A tetrahedron with its base above a cube's top, or below its bottom when it points up, and its tip, vertex 3, inside the cube."""
    s = -1 if up else 1
    return mesh(name, [(x - 0.3, y - 0.3, 1.5 * s), (x + 0.4, y - 0.2, 1.5 * s), (x, y + 0.4, 1.5 * s), (x, y, 0.4 * s)], [(0, 2, 1), (0, 1, 3), (1, 2, 3), (2, 0, 3)] if up else [(0, 1, 2), (0, 3, 1), (1, 3, 2), (2, 3, 0)])


def key(owner, path, to):
    """Keys path of the ID owner from what it is to to, linearly."""
    owner.keyframe_insert(path, frame=1)
    of, _, prop = path.rpartition(".")
    setattr(owner.path_resolve(of) if of else owner, prop, to)
    owner.keyframe_insert(path, frame=6)
    for layer in owner.animation_data.action.layers:
        for strip in layer.strips:
            for bag in strip.channelbags:
                for fc in bag.fcurves:
                    for kp in fc.keyframe_points:
                        kp.interpolation = "LINEAR"


def nodes(o, build):
    t = bpy.data.node_groups.new(o.name, "GeometryNodeTree")
    t.interface.new_socket("Geometry", in_out="INPUT", socket_type="NodeSocketGeometry")
    t.interface.new_socket("Geometry", in_out="OUTPUT", socket_type="NodeSocketGeometry")
    gi, go = t.nodes.new("NodeGroupInput"), t.nodes.new("NodeGroupOutput")
    t.links.new(build(t, gi), go.inputs[0])
    o.modifiers.new("Nodes", "NODES").node_group = t
    return o


def info(t, source):
    n = t.nodes.new("GeometryNodeObjectInfo")
    n.inputs["Object"].default_value = source
    return n


def geometry(source):
    return lambda t, gi: info(t, source).outputs["Geometry"]


def offset(t, geo, by):
    p = t.nodes.new("GeometryNodeSetPosition")
    t.links.new(geo, p.inputs["Geometry"])
    t.links.new(by, p.inputs["Offset"])
    return p.outputs[0]


def moved(source):
    return lambda t, gi: offset(t, gi.outputs["Geometry"], info(t, source).outputs["Location"])


def raised(t, gi):
    n = t.nodes.new("GeometryNodeInputNamedAttribute")
    n.inputs["Name"].default_value = "h"
    c = t.nodes.new("ShaderNodeCombineXYZ")
    t.links.new(n.outputs["Attribute"], c.inputs["Z"])
    return offset(t, info(t, level).outputs["Geometry"], c.outputs[0])


def stepped(source):
    """The geometry a simulation zone moves at each step by a tenth of the position of vertex 2 of the geometry source returns the socket of, given the tree and its Group Input node."""
    def build(t, gi):
        zi, zo = t.nodes.new("GeometryNodeSimulationInput"), t.nodes.new("GeometryNodeSimulationOutput")
        zi.pair_with_output(zo)
        at = t.nodes.new("GeometryNodeSampleIndex")
        at.data_type = "FLOAT_VECTOR"
        at.inputs["Index"].default_value = 2
        t.links.new(source(t, gi), at.inputs["Geometry"])
        t.links.new(t.nodes.new("GeometryNodeInputPosition").outputs[0], at.inputs["Value"])
        by = t.nodes.new("ShaderNodeVectorMath")
        by.operation = "SCALE"
        by.inputs["Scale"].default_value = 0.1
        t.links.new(at.outputs["Value"], by.inputs[0])
        t.links.new(gi.outputs["Geometry"], zi.inputs["Geometry"])
        t.links.new(offset(t, zi.outputs["Geometry"], by.outputs[0]), zo.inputs["Geometry"])
        return zo.outputs["Geometry"]
    return build


def modifier(o, kind, **settings):
    md = o.modifiers.new(kind.title(), kind)
    for k, v in settings.items():
        setattr(md, k, v)
    return o


keyed = triangle("Keyed")
bound = triangle("Bound", (0.1, 0.1, 0.2))
bound.scale = (0.5, 0.5, 0.5)
modifier(bound, "SURFACE_DEFORM", target=keyed)
with bpy.context.temp_override(object=bound, active_object=bound):
    bpy.ops.object.surfacedeform_bind(modifier=bound.modifiers[0].name)
assert bound.modifiers[0].is_bound
key(keyed.data, "vertices[2].co", (0, 2.5, 1))
level = triangle("Level")
level.data.attributes.new("h", "FLOAT", "POINT")
key(level.data, 'attributes["h"].data[2].value', 2)
cutter = drill("Cutter", -0.4, -0.4)
key(cutter.data, "vertices[3].co", (-0.2, -0.5, -0.6))
moving = drill("Drill", 0.4, 0.4, up=True)
key(moving, "location", (0.1, 0.1, 0.2))
handle = add("Handle", None)
key(handle, "location", (0, 0.5, 2))
box = bpy.data.collections.new("Box")
scene.collection.children.link(box)
box.objects.link(cutter)
box.objects.link(moving)
made = nodes(triangle("Made"), geometry(keyed))
hooked = modifier(wire("Hooked"), "HOOK", object=handle)
hooked.modifiers[0].vertex_indices_set([0])
repeated = modifier(wire("Repeated"), "ARRAY", count=1)
key(repeated, 'modifiers["Array"].count', 4)
grown = nodes(triangle("Grown"), stepped(lambda t, gi: gi.outputs["Geometry"]))
key(grown.data, "vertices[2].co", (-0.5, 1, 2))
grid = mesh("Wrapped", [(x / 2, y / 2, 2) for y in range(3) for x in range(3)], [(0, 1, 4, 3), (1, 2, 5, 4), (3, 4, 7, 6), (4, 5, 8, 7)])
objects = (
    nodes(triangle("Geometry"), geometry(keyed)),
    nodes(triangle("Attribute"), raised),
    nodes(triangle("Chained"), geometry(made)),
    modifier(cube("Cut"), "BOOLEAN", object=cutter, solver="EXACT"),
    modifier(cube("Cuts"), "BOOLEAN", operand_type="COLLECTION", collection=box, solver="EXACT"),
    modifier(triangle("Capped"), "ARRAY", count=2, end_cap=keyed),
    modifier(grid, "SHRINKWRAP", target=keyed),
    bound,
    nodes(triangle("Stepped"), stepped(lambda t, gi: info(t, keyed).outputs["Geometry"])),
    grown,
    nodes(triangle("Follower"), geometry(grown)),
    nodes(triangle("Place"), moved(keyed)),
    nodes(wire("Wire"), moved(handle)),
    hooked,
    repeated,
    nodes(wire("Still"), moved(keyed)),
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
for o in objects:
    print("@", o.name, len(truth["1"][o.name]), len(truth["6"][o.name]), truth["1"][o.name] != truth["6"][o.name])

scene.frame_set(4)
os.makedirs(OUT, exist_ok=True)
with open(os.path.join(OUT, "readmesh_b52.json"), "w") as fp:
    json.dump(truth, fp, separators=(",", ":"), sort_keys=True)
    fp.write("\n")
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "readmesh_b52.blend"), compress=True, relative_remap=False)
