# Builds testdata/nodereads/readshape_b52.blend, meshes whose modifiers read a tetrahedron that its shape keys or its Armature modifier shape, over the scene's frames 1 to 6. The tetrahedra are: Mixed, with keys at still values, one scaled by a vertex group, one relative to another and one muted; Keyed, a key's value keyed; Driven, one driven by the location of the empty Handle; Absolute, absolute keys whose evaluation time is keyed; Pinned, showing its active key alone; Posed, by the bones of the still, posed armature Still; Rigged, by those of the armature Rig, one keyed and one half constrained to the triangle "Reads Rigged"; Enveloped, by Rig's bones' envelopes; Masked, by Rig's within a vertex group; Dressed, a keyed shape key, then an Array, Rig's bones and a Displace; Limited, by the armature Resting in Rest Position; Rested, with a key at a still value and Still's bones, which adds its rest_position attribute, by which its reader moves it; Bent, by the armature Bendy, whose first bone is a B-Bone with a keyed curve; Kept, by Still's bones, preserving volume, whose reader is not recorded; and Stepping, whose shape key is keyed and whose simulation zone moves it at each step by a tenth of its first vertex's place. "Reads <tetrahedron>" is a triangle whose Object Info node gives it that one's geometry, "Cut <tetrahedron>" a cube a Boolean cuts it from and "Cap <tetrahedron>" an array it ends; "Reads Reads Rigged" reads a reader. The file is saved at frame 4. readshape_b52.json records each reader's vertices, in its own space, as Blender evaluates them at every frame of the range and at frame 0, where Blender's glTF exporter poses the scene.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_readshape_fixtures.py -- <testdata dir>/nodereads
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


def add(name, data=None):
    o = bpy.data.objects.new(name, data)
    scene.collection.objects.link(o)
    return o


def mesh(name, verts, faces):
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, [], faces)
    return add(name, me)


def tetrahedron(name):
    """A tetrahedron with its base above the top of a cube's and its tip, vertex 3, inside the cube."""
    o = mesh(name, [(-0.7, -0.7, 1.5), (0, -0.6, 1.5), (-0.4, 0, 1.5), (-0.4, -0.4, 0.4)], [(0, 1, 2), (0, 3, 1), (1, 3, 2), (2, 3, 0)])
    o.vertex_groups.new(name="Low").add([3], 0.5, "REPLACE")
    o.vertex_groups["Low"].add([1], 1, "REPLACE")
    o.vertex_groups.new(name="Bone").add([0, 1, 3], 0.75, "REPLACE")
    o.vertex_groups.new(name="Tip").add([2, 3], 0.5, "REPLACE")
    return o


def linear(owner):
    for layer in owner.animation_data.action.layers:
        for strip in layer.strips:
            for bag in strip.channelbags:
                for fc in bag.fcurves:
                    for kp in fc.keyframe_points:
                        kp.interpolation = "LINEAR"


def key(owner, path, target, prop, to):
    """Keys path of the ID owner, target's prop, from what it is to to, linearly."""
    owner.keyframe_insert(path, frame=1)
    setattr(target, prop, to)
    owner.keyframe_insert(path, frame=6)
    linear(owner)


def shape(o, name, value, **moves):
    """Adds to o a shape key at value that moves the vertices v0 to v3 by moves."""
    if not o.data.shape_keys:
        o.shape_key_add(name="Basis")
    k = o.shape_key_add(name=name, from_mix=False)
    for v, by in moves.items():
        co = k.data[int(v[1:])].co
        k.data[int(v[1:])].co = [a + b for a, b in zip(co, by)]
    k.value = value
    return k


def armature(name):
    o = add(name, bpy.data.armatures.new(name))
    o.location = (0.2, 0, 0)
    bpy.context.view_layer.objects.active = o
    bpy.ops.object.mode_set(mode="EDIT")
    for bone, head, tail in (("Bone", (0, 0, 0), (0, 0, 1)), ("Tip", (0, 0, 1), (0, 0.3, 1.8))):
        b = o.data.edit_bones.new(bone)
        b.head, b.tail = head, tail
        b.envelope_distance, b.head_radius, b.tail_radius = 1.2, 0.3, 0.3
    bpy.ops.object.mode_set(mode="OBJECT")
    for b in o.pose.bones:
        b.rotation_mode = "XYZ"
    return o


def rigged(o, arm, **settings):
    md = o.modifiers.new("Armature", "ARMATURE")
    md.object = arm
    for k, v in settings.items():
        setattr(md, k, v)
    return o


def nodes(o, build):
    t = bpy.data.node_groups.new(o.name, "GeometryNodeTree")
    t.interface.new_socket("Geometry", in_out="INPUT", socket_type="NodeSocketGeometry")
    t.interface.new_socket("Geometry", in_out="OUTPUT", socket_type="NodeSocketGeometry")
    gi, go = t.nodes.new("NodeGroupInput"), t.nodes.new("NodeGroupOutput")
    t.links.new(build(t, gi), go.inputs[0])
    o.modifiers.new("Nodes", "NODES").node_group = t
    return o


def reads(source):
    def build(t, gi):
        n = t.nodes.new("GeometryNodeObjectInfo")
        n.inputs["Object"].default_value = source
        if not source.add_rest_position_attribute:
            return n.outputs["Geometry"]
        a, p = t.nodes.new("GeometryNodeInputNamedAttribute"), t.nodes.new("GeometryNodeSetPosition")
        a.data_type = "FLOAT_VECTOR"
        a.inputs["Name"].default_value = "rest_position"
        t.links.new(n.outputs["Geometry"], p.inputs["Geometry"])
        t.links.new(a.outputs["Attribute"], p.inputs["Offset"])
        return p.outputs[0]
    return nodes(mesh("Reads " + source.name, [(0, 0, 0), (1, 0, 0), (0, 1, 0)], [(0, 1, 2)]), build)


def cut(source):
    o = mesh("Cut " + source.name, [(x, y, z) for z in (-1, 1) for y in (-1, 1) for x in (-1, 1)], [(0, 2, 3, 1), (4, 5, 7, 6), (0, 1, 5, 4), (2, 6, 7, 3), (0, 4, 6, 2), (1, 3, 7, 5)])
    md = o.modifiers.new("Boolean", "BOOLEAN")
    md.object, md.solver = source, "EXACT"
    return o


def capped(source):
    o = mesh("Cap " + source.name, [(0, 0, 0), (1, 0, 0), (0, 1, 0)], [(0, 1, 2)])
    md = o.modifiers.new("Array", "ARRAY")
    md.count, md.end_cap = 2, source
    return o


def stepped(t, gi):
    zi, zo = t.nodes.new("GeometryNodeSimulationInput"), t.nodes.new("GeometryNodeSimulationOutput")
    zi.pair_with_output(zo)
    at = t.nodes.new("GeometryNodeSampleIndex")
    at.data_type = "FLOAT_VECTOR"
    t.links.new(gi.outputs["Geometry"], at.inputs["Geometry"])
    t.links.new(t.nodes.new("GeometryNodeInputPosition").outputs[0], at.inputs["Value"])
    by, p = t.nodes.new("ShaderNodeVectorMath"), t.nodes.new("GeometryNodeSetPosition")
    by.operation = "SCALE"
    by.inputs["Scale"].default_value = 0.1
    t.links.new(at.outputs["Value"], by.inputs[0])
    t.links.new(gi.outputs["Geometry"], zi.inputs["Geometry"])
    t.links.new(zi.outputs["Geometry"], p.inputs["Geometry"])
    t.links.new(by.outputs[0], p.inputs["Offset"])
    t.links.new(p.outputs[0], zo.inputs["Geometry"])
    return zo.outputs["Geometry"]


handle = add("Handle")
key(handle, "location", handle, "location", (0.8, 0, 0))
still, rig, resting = armature("Still"), armature("Rig"), armature("Resting")
for arm in (still, resting):
    arm.pose.bones["Bone"].location = (0.1, 0.2, -0.1)
    arm.pose.bones["Tip"].rotation_euler = (0.3, 0.2, 0.1)
resting.data.pose_position = "REST"
key(rig, 'pose.bones["Bone"].rotation_euler', rig.pose.bones["Bone"], "rotation_euler", (0.2, 0.3, -0.1))

mixed = tetrahedron("Mixed")
shape(mixed, "Low", 0.6, v1=(0, -0.2, 0.3), v3=(0.2, 0, -0.4)).vertex_group = "Low"
second = shape(mixed, "Second", 0.5, v3=(0, 0.2, -0.1), v0=(0, 0, 0.2))
second.relative_key = mixed.data.shape_keys.key_blocks["Low"]
shape(mixed, "Off", 1, v3=(0, 0, -5)).mute = True
keyed = tetrahedron("Keyed")
shape(keyed, "First", 0.3, v0=(0, 0, 0.2))
key(keyed.data.shape_keys, 'key_blocks["Up"].value', shape(keyed, "Up", 0, v3=(0.2, 0, -0.6)), "value", 1)
driven = tetrahedron("Driven")
fc = shape(driven, "Up", 0, v3=(0.2, 0, -0.6)).driver_add("value")
fc.driver.type = "AVERAGE"
var = fc.driver.variables.new()
var.type = "TRANSFORMS"
var.targets[0].id, var.targets[0].transform_type = handle, "LOC_X"
absolute = tetrahedron("Absolute")
shape(absolute, "One", 0, v3=(0.2, 0, -0.4))
shape(absolute, "Two", 0, v3=(-0.1, 0.2, -0.8), v0=(0, 0, 0.3))
sk = absolute.data.shape_keys
sk.use_relative = False
sk.eval_time = 2
key(sk, "eval_time", sk, "eval_time", 18)
pinned = tetrahedron("Pinned")
shape(pinned, "One", 0.4, v3=(0.2, 0, -0.4))
shape(pinned, "Two", 0.2, v3=(0, 0.2, -0.3), v1=(0.1, 0, 0.1)).relative_key = pinned.data.shape_keys.key_blocks["One"]
pinned.active_shape_key_index = 2
pinned.show_only_shape_key = True
dressed = tetrahedron("Dressed")
key_block = shape(dressed, "Up", 0, v3=(0.2, 0, -0.3))
key(dressed.data.shape_keys, 'key_blocks["Up"].value', key_block, "value", 1)
md = dressed.modifiers.new("Array", "ARRAY")
md.count, md.use_relative_offset, md.use_constant_offset, md.constant_offset_displace = 2, False, True, (0, 0, 2)
rigged(dressed, rig)
md = dressed.modifiers.new("Displace", "DISPLACE")
md.direction, md.strength, md.mid_level = "X", 0.1, 0
stepping = tetrahedron("Stepping")
key_block = shape(stepping, "Up", 0, v0=(0.5, 0.2, 0))
key(stepping.data.shape_keys, 'key_blocks["Up"].value', key_block, "value", 1)
nodes(stepping, stepped)
rested = tetrahedron("Rested")
shape(rested, "Up", 0.5, v3=(0.2, 0, -0.6))
rested.add_rest_position_attribute = True
bendy = armature("Bendy")
bendy.data.bones["Bone"].bbone_segments = 4
key(bendy, 'pose.bones["Bone"].bbone_curveinx', bendy.pose.bones["Bone"], "bbone_curveinx", 0.5)
kept = rigged(tetrahedron("Kept"), still, use_deform_preserve_volume=True)
one = tetrahedron("Rigged")
one.location = (0.1, 0, 0)
sources = (
    mixed, keyed, driven, absolute, pinned,
    rigged(tetrahedron("Posed"), still),
    rigged(one, rig),
    rigged(tetrahedron("Enveloped"), rig, use_vertex_groups=False, use_bone_envelopes=True),
    rigged(tetrahedron("Masked"), rig, vertex_group="Low"),
    dressed,
    rigged(tetrahedron("Limited"), resting),
    stepping,
    rigged(rested, still),
    rigged(tetrahedron("Bent"), bendy),
)
readers = [reads(o) for o in sources]
reads(kept)
c = rig.pose.bones["Tip"].constraints.new("COPY_LOCATION")
c.target, c.influence = bpy.data.objects["Reads Rigged"], 0.5
readers += [make(o) for o in (mixed, keyed, sources[5], one) for make in (cut, capped)]
readers.append(reads(bpy.data.objects["Reads Rigged"]))
truth = {}
for f in [0, *range(scene.frame_start, scene.frame_end + 1)]:
    scene.frame_set(f)
    dg = bpy.context.evaluated_depsgraph_get()
    frame = {}
    for o in readers:
        ev = o.evaluated_get(dg)
        m = ev.to_mesh()
        frame[o.name] = [[round(c, 6) for c in v.co] for v in m.vertices]
        ev.to_mesh_clear()
    truth[str(f)] = frame
for o in readers:
    print("@", o.name, [len(truth[str(f)][o.name]) for f in range(7)], truth["1"][o.name] != truth["6"][o.name], truth["1"][o.name][3])

scene.frame_set(4)
os.makedirs(OUT, exist_ok=True)
with open(os.path.join(OUT, "readshape_b52.json"), "w") as fp:
    json.dump(truth, fp, separators=(",", ":"), sort_keys=True)
    fp.write("\n")
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "readshape_b52.blend"), compress=True, relative_remap=False)
