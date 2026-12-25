# Builds testdata/nodereads/posedreads_b52.blend, triangles whose modifiers read objects that are elsewhere at frame 0, where Blender's glTF exporter poses the scene, than at frame 4, where the file is saved: Mover, which its action moves from frame -3 on; Constrained, an empty a Copy Location constraint puts at Mover; Child, Mover's child; Rig, an armature whose bone its action moves; BoneChild, the bone's child; and BoneFollower, an empty constrained to the bone. Geometry Nodes move the triangle "By <object>" by the object's location; hooks move the first vertex of "Hook Mover", to Mover, "Hook Bone", to the bone, and Skinned, to the bone and with an Armature modifier after the hook; Walker, which its own action moves, has nodes and a hook to Mover. posedreads_b52.json records the vertices, in each mesh's own space, that Blender's exporter writes, under "rest" with its default settings and under "current" with the current frame's.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_posedreads_fixtures.py -- <testdata dir>/nodereads
import bpy
import json
import os
import struct
import sys
import tempfile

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


def add(name, data=None, loc=(0, 0, 0)):
    o = bpy.data.objects.new(name, data)
    o.location = loc
    scene.collection.objects.link(o)
    return o


def triangle(name):
    me = bpy.data.meshes.new(name)
    me.from_pydata([(0, 0, 0), (1, 0, 0), (0.2, 1, 0.3)], [], [(0, 1, 2)])
    return add(name, me)


def move(owner, to):
    """Keys the location of owner, an object or a pose bone, from the origin to to, linearly."""
    owner.keyframe_insert("location", frame=-3)
    owner.location = to
    owner.keyframe_insert("location", frame=6)
    for layer in owner.id_data.animation_data.action.layers:
        for strip in layer.strips:
            for bag in strip.channelbags:
                for fc in bag.fcurves:
                    for kp in fc.keyframe_points:
                        kp.interpolation = "LINEAR"


def constrained(name, target, bone=""):
    o = add(name)
    c = o.constraints.new("COPY_LOCATION")
    c.target, c.subtarget = target, bone
    return o


def nodes(o, source):
    t = bpy.data.node_groups.new(o.name, "GeometryNodeTree")
    t.interface.new_socket("Geometry", in_out="INPUT", socket_type="NodeSocketGeometry")
    t.interface.new_socket("Geometry", in_out="OUTPUT", socket_type="NodeSocketGeometry")
    gi, go = t.nodes.new("NodeGroupInput"), t.nodes.new("NodeGroupOutput")
    n, p = t.nodes.new("GeometryNodeObjectInfo"), t.nodes.new("GeometryNodeSetPosition")
    n.inputs["Object"].default_value = source
    t.links.new(gi.outputs[0], p.inputs["Geometry"])
    t.links.new(n.outputs["Location"], p.inputs["Offset"])
    t.links.new(p.outputs[0], go.inputs[0])
    o.modifiers.new("Nodes", "NODES").node_group = t
    return o


def hook(o, target, bone=""):
    md = o.modifiers.new("Hook", "HOOK")
    md.object, md.subtarget = target, bone
    md.vertex_indices_set([0])
    md.matrix_inverse.identity()
    return o


mover = add("Mover")
move(mover, (1, 9, 0))
child = add("Child", loc=(0, 0, 1))
child.parent = mover
arm = bpy.data.armatures.new("Rig")
rig = add("Rig", arm)
bpy.context.view_layer.objects.active = rig
bpy.ops.object.mode_set(mode="EDIT")
eb = arm.edit_bones.new("Bone")
eb.head, eb.tail = (0, 0, 0), (0, 0, 1)
bpy.ops.object.mode_set(mode="OBJECT")
move(rig.pose.bones["Bone"], (9, 0, 2))
bone_child = add("BoneChild")
bone_child.parent, bone_child.parent_type, bone_child.parent_bone = rig, "BONE", "Bone"
for source in (mover, constrained("Constrained", mover), child, bone_child, constrained("BoneFollower", rig, "Bone")):
    nodes(triangle("By " + source.name), source)
hook(triangle("Hook Mover"), mover)
hook(triangle("Hook Bone"), rig, "Bone")
skinned = hook(triangle("Skinned"), rig, "Bone")
skinned.vertex_groups.new(name="Bone").add([0, 1, 2], 1, "REPLACE")
skinned.modifiers.new("Armature", "ARMATURE").object = rig
walker = hook(nodes(triangle("Walker"), mover), mover)
move(walker, (0, 0, 9))


def exported(**settings):
    """The vertices of each mesh node the exporter writes, turned back to Blender's axes."""
    scene.frame_set(4)
    with tempfile.TemporaryDirectory() as d:
        path = os.path.join(d, "posed.glb")
        bpy.ops.export_scene.gltf(filepath=path, export_apply=True, **settings)
        with open(path, "rb") as fp:
            data = fp.read()
    n = struct.unpack_from("<I", data, 12)[0]
    doc, buf = json.loads(data[20:20 + n]), data[28 + n:]
    out = {}
    for node in doc["nodes"]:
        if "mesh" not in node:
            continue
        a = doc["accessors"][doc["meshes"][node["mesh"]]["primitives"][0]["attributes"]["POSITION"]]
        at = doc["bufferViews"][a["bufferView"]].get("byteOffset", 0) + a.get("byteOffset", 0)
        ps = struct.unpack_from("<%df" % (3 * a["count"]), buf, at)
        out[node["name"]] = [[round(ps[i], 6), round(-ps[i + 2], 6), round(ps[i + 1], 6)] for i in range(0, len(ps), 3)]
    return out


truth = {"rest": exported(), "current": exported(export_current_frame=True)}
print("@", truth)
scene.frame_set(4)
os.makedirs(OUT, exist_ok=True)
with open(os.path.join(OUT, "posedreads_b52.json"), "w") as fp:
    json.dump(truth, fp, separators=(",", ":"), sort_keys=True)
    fp.write("\n")
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "posedreads_b52.blend"), compress=True, relative_remap=False)
