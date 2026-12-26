# Builds testdata/nodereads/readrest_b52.blend, meshes the armature Rig deforms whose other modifiers read objects it deforms too, over the scene's frames 1 to 6: Rig moves and its bone Bone moves and turns. What they read are the tetrahedra Worn, which Rig deforms, and Loose, the same without a parent; Foreign, which the armature Other deforms with a bone of its own; Kid, a child of the object Rig; Carried, a child of Rig's bone, and Grandkid, a child of an empty that is one; Hung, a child of Rig's bone Hook, which does not deform, with a vertex group named Bone; Pin, Hung Pin and Worn Pin, boxes that Rig leaves, that its bone Second carries and that its bone Slight deforms; Near, another beside the bone; Tagged, which has that group too and nothing that moves it; Followed, which a Child Of constraint has follow the bone, and Both, which is its child and deformed by Rig as well, whose readers are not recorded; and the readers "Chain", a triangle whose Object Info joins Worn to it, and "Chain After", whose Armature modifier comes before that. "After <kind> <object>" has the Armature modifier before the one that reads the object, "Before <kind> <object>" after it, "Enveloped <kind> <object>" is as the first with the bones' envelopes in place of the vertex groups, "Between <kind> <object>" with one half of the cube moved by Slight and the other by Second, "Half <kind> <object>" with the other by nothing, and "Plain <kind> <object>" has none, the kind being Boolean, a cube cut by the object, which Slight moves where a pin cuts it, Float and Manifold, one cut by those solvers, Carve, Carve Float and Carve Manifold, one a Mesh Boolean node cuts, Masked, one cut whose cut's vertices a Mask takes away as they are in no vertex group, Kept, one a Mask takes the object's own vertices from by a group of theirs, Stud, one cut with a cone joined to it first whose tip lies on its side, Cap, an array without an offset it ends, Join, a triangle its Object Info's geometry is joined to, Copied, a triangle a Data Transfer copies all of the object's vertex groups to, Listed, one joined as Join's is where the result lists no more attributes than in Blender, or a triangle that a Shrinkwrap puts on the object's nearest vertices (Nearest), a Surface Deform binds to its surface (Surface) or a Mesh Deform to it as a cage (Cage), each bound at frame 2; "Baked Join Loose" has a Displace between the two, which kiln deforms the posed mesh with. All of them but the last and Plain are children of Rig. The file is saved at frame 4. readrest_b52.json records each reader's vertices, in the world, as Blender evaluates them at every frame of the range, leaving out those of no face.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_readrest_fixtures.py -- <testdata dir>/nodereads
import bpy
import json
import os
import sys
from mathutils import Matrix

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


def add(name, data=None):
    o = bpy.data.objects.new(name, data)
    scene.collection.objects.link(o)
    return o


def mesh(name, verts, faces, group="Bone"):
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, [], faces)
    o = add(name, me)
    if group:
        o.vertex_groups.new(name=group).add(range(len(verts)), 1, "REPLACE")
    return o


def linear(owner):
    for layer in owner.animation_data.action.layers:
        for strip in layer.strips:
            for bag in strip.channelbags:
                for fc in bag.fcurves:
                    for kp in fc.keyframe_points:
                        kp.interpolation = "LINEAR"


def armature(name, bone, loc, rot, o=None):
    """An armature, o or a new one, with a bone that moves by loc and turns by rot from its pose at frame 1, half as far, to frame 6."""
    o = o or add(name, bpy.data.armatures.new(name))
    bpy.context.view_layer.objects.active = o
    bpy.ops.object.mode_set(mode="EDIT")
    b = o.data.edit_bones.new(bone)
    b.head, b.tail = (0.1, 0, -0.5), (0.1, 0.2, 0.7)
    b.use_deform = bone != "Hook"
    bpy.ops.object.mode_set(mode="OBJECT")
    p = o.pose.bones[bone]
    p.rotation_mode = "XYZ"
    for frame, by in ((1, 0.5), (6, 1)):
        p.location, p.rotation_euler = [c * by for c in loc], [c * by for c in rot]
        p.keyframe_insert("location", frame=frame)
        p.keyframe_insert("rotation_euler", frame=frame)
    linear(o)
    return o


def tetrahedron(name, group="Bone"):
    """A tetrahedron with its base above the top of a cube's and its tip, vertex 3, inside the cube."""
    return mesh(name, [(-0.7, -0.7, 1.5), (0, -0.6, 1.5), (-0.4, 0, 1.5), (-0.4, -0.4, 0.4)], [(0, 1, 2), (0, 3, 1), (1, 3, 2), (2, 3, 0)], group)


def deform(o, arm):
    o.modifiers.new("Armature", "ARMATURE").object = arm


def boolean(o, source, solver="EXACT"):
    md = o.modifiers.new("Boolean", "BOOLEAN")
    md.object, md.solver = source, solver


def masked(o, source):
    boolean(o, source)
    o.modifiers.new("Mask", "MASK").vertex_group = "Bone"


def kept(o, source):
    carve(o, source, "MANIFOLD")
    o.vertex_groups.new(name="Tip")
    md = o.modifiers.new("Mask", "MASK")
    md.vertex_group, md.invert_vertex_group = "Tip", True


def tree(o):
    """A Geometry Nodes modifier on o, its node tree and the input's and output's geometry sockets."""
    t = bpy.data.node_groups.new(o.name, "GeometryNodeTree")
    t.interface.new_socket("Geometry", in_out="INPUT", socket_type="NodeSocketGeometry")
    t.interface.new_socket("Geometry", in_out="OUTPUT", socket_type="NodeSocketGeometry")
    o.modifiers.new("Nodes", "NODES").node_group = t
    return t, t.nodes.new("NodeGroupInput").outputs[0], t.nodes.new("NodeGroupOutput").inputs[0]


def info(t, source):
    n = t.nodes.new("GeometryNodeObjectInfo")
    n.inputs["Object"].default_value = source
    n.transform_space = "RELATIVE"
    return n.outputs["Geometry"]


def carve(o, source, solver="EXACT"):
    t, gi, go = tree(o)
    n = t.nodes.new("GeometryNodeMeshBoolean")
    n.operation, n.solver = "DIFFERENCE", solver
    t.links.new(gi, n.inputs["Mesh 1"])
    t.links.new(info(t, source), n.inputs["Mesh 2"])
    t.links.new(n.outputs["Mesh"], go)


def stud(o, source):
    t, gi, go = tree(o)
    c, move, j = t.nodes.new("GeometryNodeMeshCone"), t.nodes.new("GeometryNodeTransform"), t.nodes.new("GeometryNodeJoinGeometry")
    c.inputs["Vertices"].default_value = 4
    c.inputs["Radius Top"].default_value, c.inputs["Radius Bottom"].default_value, c.inputs["Depth"].default_value = 0.2, 0, 0.3
    move.inputs["Translation"].default_value, move.inputs["Rotation"].default_value = (-1, 0.4, 0.2), (0, -1.5707963, 0)
    t.links.new(c.outputs["Mesh"], move.inputs["Geometry"])
    t.links.new(move.outputs[0], j.inputs[0])
    t.links.new(gi, j.inputs[0])
    t.links.new(j.outputs[0], go)
    boolean(o, source)


def listed(o, source):
    """Joins source's geometry unless the result has more than the three attributes Blender lists of it."""
    t, gi, go = tree(o)
    j, names, n, more, switch = [t.nodes.new(k) for k in ("GeometryNodeJoinGeometry", "GeometryNodeGetAttributeNames", "GeometryNodeListLength", "FunctionNodeCompare", "GeometryNodeSwitch")]
    n.data_type, more.data_type, more.operation, switch.input_type = "STRING", "INT", "GREATER_THAN", "GEOMETRY"
    a, b = [s for s in more.inputs if s.enabled]
    b.default_value = 3
    t.links.new(info(t, source), j.inputs[0])
    t.links.new(gi, j.inputs[0])
    t.links.new(j.outputs[0], names.inputs["Geometry"])
    t.links.new(names.outputs[0], n.inputs["List"])
    t.links.new(n.outputs[0], a)
    t.links.new(more.outputs[0], switch.inputs["Switch"])
    t.links.new(j.outputs[0], switch.inputs["False"])
    t.links.new(gi, switch.inputs["True"])
    t.links.new(switch.outputs[0], go)


def copied(o, source):
    md = o.modifiers.new("Data Transfer", "DATA_TRANSFER")
    md.object, md.use_vert_data, md.data_types_verts, md.vert_mapping = source, True, {"VGROUP_WEIGHTS"}, "NEAREST"
    md.layers_vgroup_select_src, md.layers_vgroup_select_dst = "ALL", "NAME"


def cap(o, source):
    md = o.modifiers.new("Array", "ARRAY")
    md.count, md.end_cap, md.use_relative_offset = 2, source, False


def nearest(o, source):
    md = o.modifiers.new("Shrinkwrap", "SHRINKWRAP")
    md.target, md.wrap_method = source, "NEAREST_VERTEX"


def bind(o, op):
    bpy.context.view_layer.update()
    with bpy.context.temp_override(object=o, active_object=o):
        op(modifier=o.modifiers[-1].name)
    assert o.modifiers[-1].is_bound, o.name


def surface(o, source):
    o.modifiers.new("Surface Deform", "SURFACE_DEFORM").target = source
    bind(o, bpy.ops.object.surfacedeform_bind)


def cage(o, source):
    md = o.modifiers.new("Mesh Deform", "MESH_DEFORM")
    md.object, md.precision = source, 4
    bind(o, bpy.ops.object.meshdeform_bind)


def join(o, source):
    t = bpy.data.node_groups.new(o.name, "GeometryNodeTree")
    t.interface.new_socket("Geometry", in_out="INPUT", socket_type="NodeSocketGeometry")
    t.interface.new_socket("Geometry", in_out="OUTPUT", socket_type="NodeSocketGeometry")
    gi, go = t.nodes.new("NodeGroupInput"), t.nodes.new("NodeGroupOutput")
    n, j = t.nodes.new("GeometryNodeObjectInfo"), t.nodes.new("GeometryNodeJoinGeometry")
    n.inputs["Object"].default_value = source
    n.transform_space = "RELATIVE"
    t.links.new(n.outputs["Geometry"], j.inputs[0])
    t.links.new(gi.outputs[0], j.inputs[0])
    t.links.new(j.outputs[0], go.inputs[0])
    o.modifiers.new("Nodes", "NODES").node_group = t


CUBE = [(x, y, z) for z in (-1, 1) for y in (-1, 1) for x in (-1, 1)]
INSIDE = [(-0.42, -0.45, 1.2), (-0.3, -0.45, 1.3), (-0.4, -0.3, 1.3)]
CUBE_FACES = [(0, 2, 3, 1), (4, 5, 7, 6), (0, 1, 5, 4), (2, 6, 7, 3), (0, 4, 6, 2), (1, 3, 7, 5)]
CUTS = {"Float": lambda o, s: boolean(o, s, "FLOAT"), "Manifold": lambda o, s: boolean(o, s, "MANIFOLD"), "Carve": carve, "Carve Float": lambda o, s: carve(o, s, "FLOAT"), "Carve Manifold": lambda o, s: carve(o, s, "MANIFOLD"), "Masked": masked, "Kept": kept, "Stud": stud, "Copied": copied, "Listed": listed}
KINDS = {"Boolean": boolean, "Cap": cap, "Join": join, "Nearest": nearest, "Surface": surface, "Cage": cage}

rig = armature("Rig", "Bone", (0.3, 0.4, -0.2), (0.4, 0.3, -0.2))
armature("Rig", "Hook", (-0.3, 0.2, 0.4), (0.3, -0.2, 0.5), rig)
armature("Rig", "Slight", (0.05, 0.08, -0.05), (0.06, 0.05, -0.08), rig)
armature("Rig", "Second", (-0.06, 0.05, 0.05), (-0.05, 0.08, 0.05), rig)
rig.data.bones["Slight"].envelope_weight = rig.data.bones["Second"].envelope_weight = 0
rig.location = (0.2, 0.1, 0)
rig.keyframe_insert("location", frame=1)
rig.location = (0.6, 0.1, 0.3)
rig.keyframe_insert("location", frame=6)
linear(rig)
other = armature("Other", "Foreign Bone", (-0.2, 0.1, 0.3), (0.1, -0.4, 0.2))


def pin(name, group=None):
    """A box that ends inside a cube and comes out of its top."""
    return mesh(name, [(0.4 + x * 0.1, y * 0.1, 1.2 + z * 1.8) for x, y, z in CUBE], CUBE_FACES, group)


def reader(order, kind, source):
    name = "%s %s %s" % (order, kind, source.name)
    if kind in ("Float", "Manifold", "Masked", "Kept", "Stud") or kind.startswith(("Boolean", "Carve")):
        o = mesh(name, CUBE, CUBE_FACES, "Slight" if "Pin" in source.name else "Bone")
    else:
        # A Mesh Deform's within the cage.
        o = mesh(name, INSIDE if kind == "Cage" else [(0, 0, 0), (1, 0, 0), (0, 1, 0)], [(0, 1, 2)])
    if order == "Between":
        # Slight moves the side at x = -1 and Second that at x = 1.
        o.vertex_groups["Slight"].remove([v for v, p in enumerate(CUBE) if p[0] > 0])
        o.vertex_groups.new(name="Second").add([v for v, p in enumerate(CUBE) if p[0] > 0], 1, "REPLACE")
    if order == "Half":
        o.vertex_groups["Slight"].remove([v for v, p in enumerate(CUBE) if p[0] > 0])
    if order not in ("Plain", "Baked"):
        o.parent = rig
    if order in ("After", "Baked", "Enveloped", "Between", "Half"):
        deform(o, rig)
    if order == "Enveloped":
        o.modifiers[-1].use_vertex_groups, o.modifiers[-1].use_bone_envelopes = False, True
    if order == "Baked":
        md = o.modifiers.new("Displace", "DISPLACE")
        md.direction, md.strength, md.mid_level = "X", 0.1, 0
    {**KINDS, **CUTS}[kind](o, source)
    if order == "Before":
        deform(o, rig)
    return o


worn = tetrahedron("Worn")
worn.parent = rig
deform(worn, rig)
loose = tetrahedron("Loose")
deform(loose, rig)
foreign = tetrahedron("Foreign", "Foreign Bone")
deform(foreign, other)
kid = tetrahedron("Kid", None)
kid.parent = rig
carried = tetrahedron("Carried", "Tip")
carried.parent, carried.parent_type, carried.parent_bone = rig, "BONE", "Bone"
holder = add("Holder")
holder.parent, holder.parent_type, holder.parent_bone, holder.location = rig, "BONE", "Bone", (0.1, -0.2, 0)
grandkid = tetrahedron("Grandkid", None)
grandkid.parent = holder
hung = tetrahedron("Hung")
hung.parent, hung.parent_type, hung.parent_bone = rig, "BONE", "Hook"
near = mesh("Near", [(0.1, 0, 0), (0.2, 0, 0), (0.1, 0.1, 0), (0.1, 0, 0.1)], [(0, 1, 2), (0, 3, 1), (1, 3, 2), (2, 3, 0)], None)
near.parent, near.parent_type, near.parent_bone = rig, "BONE", "Hook"
tagged = tetrahedron("Tagged")
both = tetrahedron("Both")
both.parent, both.parent_type, both.parent_bone = rig, "BONE", "Bone"
deform(both, rig)
followed = tetrahedron("Followed", None)
c = followed.constraints.new("CHILD_OF")
c.target, c.subtarget = rig, "Bone"
chain = mesh("Chain", [(0, 0, 2), (1, 0, 2), (0, 1, 2)], [(0, 1, 2)], None)
chain.parent = rig
join(chain, worn)
chained = mesh("Chain After", [(0, 0, 2), (1, 0, 2), (0, 1, 2)], [(0, 1, 2)])
chained.parent = rig
deform(chained, rig)
join(chained, worn)

scene.frame_set(2)
readers = [chain, chained]
readers += [reader("After", kind, worn) for kind in KINDS if kind != "Cage"] + [reader("Before", kind, worn) for kind in KINDS if kind != "Boolean"]
readers += [reader("Plain", "Join", worn), reader("Baked", "Join", loose), reader("After", "Join", foreign), reader("After", "Join", kid), reader("After", "Join", chain), reader("After", "Join", chained)]
readers += [reader("After", "Join", o) for o in (carried, grandkid)] + [reader("After", "Boolean", carried), reader("After", "Cap", carried), reader("Before", "Join", carried)]
readers += [reader("After", kind, hung) for kind in ("Join", "Cap")] + [reader("After", "Join", tagged), reader("Enveloped", "Join", near)]
# The Manifold solver adds a vertex inside a face that Worn cuts at frames 1 and 2 alone.
readers += [reader("After", kind, o) for kind in CUTS for o in (worn, carried) if kind.startswith(("Float", "Carve", "Manifold")) and (o == carried or "Manifold" not in kind)]
readers += [reader("After", kind, worn) for kind in ("Masked", "Stud")] + [reader("After", "Kept", carried)] + [reader("After", kind, hung) for kind in ("Copied", "Listed")]
pinned = pin("Pin")
pinned.parent = rig
hung_pin = pin("Hung Pin", "Slight")
hung_pin.parent, hung_pin.parent_type, hung_pin.parent_bone = rig, "BONE", "Second"
b = rig.data.bones["Second"]
hung_pin.matrix_parent_inverse = (b.matrix_local @ Matrix.Translation((0, b.length, 0))).inverted()
worn_pin = pin("Worn Pin", "Slight")
worn_pin.parent = rig
deform(worn_pin, rig)
readers += [reader("After", kind, o) for kind in ("Boolean", "Carve") for o in (pinned, hung_pin)] + [reader(order, "Boolean", worn_pin) for order in ("After", "Between", "Half")] + [reader("Enveloped", "Boolean", worn)]
for kind, o in (("Join", followed), ("Join", both)):
    reader("After", kind, o)
truth = {}
for f in range(scene.frame_start, scene.frame_end + 1):
    scene.frame_set(f)
    dg = bpy.context.evaluated_depsgraph_get()
    frame = {}
    for o in readers:
        ev = o.evaluated_get(dg)
        m = ev.to_mesh()
        drawn = {v for p in m.polygons for v in p.vertices}
        ps = [ev.matrix_world @ v.co for v in m.vertices if v.index in drawn]
        frame[o.name] = [[round(c, 6) for c in p] for p in ps]
        ev.to_mesh_clear()
    truth[str(f)] = frame
for o in readers:
    print("@", o.name, [len(truth[f][o.name]) for f in truth], truth["1"][o.name][0], truth["6"][o.name][0])

scene.frame_set(4)
os.makedirs(OUT, exist_ok=True)
with open(os.path.join(OUT, "readrest_b52.json"), "w") as fp:
    json.dump(truth, fp, separators=(",", ":"), sort_keys=True)
    fp.write("\n")
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "readrest_b52.blend"), compress=True, relative_remap=False)
