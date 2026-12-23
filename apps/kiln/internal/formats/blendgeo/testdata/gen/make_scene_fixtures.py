# Builds testdata/context/scene_b52.blend, a grid whose Geometry Nodes modifier reads the scene: Active Camera and Camera Info on perspective and orthographic cameras of each sensor fit, shifted, on an object that is no camera and on none; Collection Children of a nested collection, recursive or not, each object stored by its location and each collection by its own children; and Bone Info on a posed armature, its root bone animated, in both transform spaces, bones that do not exist among them; and scene_b52.json, the attributes Blender evaluates.
#
#   timeout 300 Blender -b --factory-startup --python make_scene_fixtures.py -- <testdata dir>/context
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
os.makedirs(OUT, exist_ok=True)
gnlib.reset()
sc = bpy.context.scene
sc.render.resolution_x, sc.render.resolution_y = 1920, 1080
sc.render.pixel_aspect_x = 1.5


def camera(name, **props):
    c = bpy.data.cameras.new(name)
    for k, v in props.items():
        if k == "focus":
            c.dof.focus_distance = v
        else:
            setattr(c, k, v)
    o = bpy.data.objects.new(name, c)
    sc.collection.objects.link(o)
    return o


cams = [
    camera("Persp", lens=35, sensor_width=36, sensor_height=20, shift_x=0.1, shift_y=-0.2, clip_start=0.5, clip_end=200, focus=7),
    camera("PerspH", lens=80, sensor_fit="HORIZONTAL", sensor_width=30, sensor_height=40, shift_x=-0.3, shift_y=0.15),
    camera("PerspV", lens=24, sensor_fit="VERTICAL", sensor_width=30, sensor_height=18, shift_x=0.25, shift_y=0.05, clip_start=0.01, clip_end=1000),
    camera("Ortho", type="ORTHO", ortho_scale=4, sensor_fit="VERTICAL", shift_x=0.2, shift_y=-0.1, clip_start=0.2, clip_end=50),
    camera("OrthoAuto", type="ORTHO", ortho_scale=9, shift_x=-0.05, shift_y=0.3),
]
sc.camera = cams[0]

# Root holds A and B and the collections Inner, which holds C and the collection Deep with D, and Side with E; B is in Side as well.
def collection(name, parent, *objects):
    c = bpy.data.collections.new(name)
    parent.children.link(c)
    for o in objects:
        c.objects.link(o)
    return c


def empty(name, loc):
    o = bpy.data.objects.new(name, None)
    o.location = loc
    return o


A, B, C, D, E = (empty(n, (i + 1, -i, 0.5 * i)) for i, n in enumerate("ABCDE"))
root = collection("Root", sc.collection, A, B)
inner = collection("Inner", root, C)
collection("Deep", inner, D)
collection("Side", root, E, B)

# An armature, moved, of a root bone and a child posed by location, rotation and scale.
arm = bpy.data.armatures.new("Rig")
rig = bpy.data.objects.new("Rig", arm)
sc.collection.objects.link(rig)
rig.location = (0.5, -1, 2)
rig.rotation_euler = (0, 0, 0.4)
bpy.context.view_layer.objects.active = rig
bpy.ops.object.mode_set(mode="EDIT")
root_bone = arm.edit_bones.new("Root")
root_bone.head, root_bone.tail, root_bone.roll = (0, 0, 0), (0, 0, 1.5), 0.2
child = arm.edit_bones.new("Child")
child.head, child.tail, child.roll = (0, 0.2, 1.5), (0.4, 0.5, 2.6), -0.3
child.parent = root_bone
bpy.ops.object.mode_set(mode="OBJECT")
pb = rig.pose.bones
pb["Root"].rotation_mode = "XYZ"
pb["Root"].rotation_euler = (0.3, 0, 0.1)
pb["Child"].location = (0.1, 0.2, -0.1)
pb["Child"].rotation_quaternion = (0.9, 0.1, 0.3, -0.2)
pb["Child"].scale = (1.2, 0.9, 1.1)
# The root's rotation is animated, read at frame 5 between its keys.
pb["Root"].keyframe_insert("rotation_euler", frame=1)
pb["Root"].rotation_euler = (0.7, 0.2, -0.3)
pb["Root"].keyframe_insert("rotation_euler", frame=9)

me = gnlib.grid_mesh("Scene")
ob = gnlib.add_object("Scene", me)
ob.location = (-1, 0.5, 0.25)
ob.rotation_euler = (0.2, 0, -0.3)
t = gnlib.Tree("Scene")


def out(name, socket):
    st = {"INT": "NodeSocketInt", "BOOLEAN": "NodeSocketBool", "VALUE": "NodeSocketFloat", "VECTOR": "NodeSocketVector", "MATRIX": "NodeSocketMatrix"}[socket.type]
    t.output(name, socket, st)


active = t.node("GeometryNodeInputActiveCamera")
for name, src in [("active", active.outputs[0])] + [(c.name.lower(), c) for c in cams[1:]] + [("notcam", A), ("nocam", None)]:
    n = t.node("GeometryNodeCameraInfo")
    if isinstance(src, bpy.types.NodeSocket):
        t.link(src, n.inputs[0])
    elif src is not None:
        n.inputs[0].default_value = src
    for o in n.outputs:
        out("%s_%s" % (name, o.name.replace(" ", "_").lower()), o)


def object_location(obj_socket):
    info = t.node("GeometryNodeObjectInfo")
    t.link(obj_socket, info.inputs[0])
    return info.outputs["Location"]


for rec in (False, True):
    cc = t.node("GeometryNodeCollectionChildren")
    cc.inputs["Collection"].default_value = root
    cc.inputs["Recursive"].default_value = rec
    tag = "rec" if rec else "flat"
    for k, o in enumerate(cc.outputs):
        n = t.node("GeometryNodeListLength", data_type="OBJECT" if o.name == "Objects" else "COLLECTION")
        t.link(o, n.inputs[0])
        out("%s_%s_len" % (tag, o.name.lower()), n.outputs[0])
    for i in range(6):
        g = t.node("GeometryNodeListGetItem", socket_type="OBJECT")
        t.link(cc.outputs["Objects"], g.inputs[0])
        g.inputs["Index"].default_value = i
        out("%s_object%d" % (tag, i), object_location(g.outputs[0]))
    for i in range(4):
        g = t.node("GeometryNodeListGetItem", socket_type="COLLECTION")
        t.link(cc.outputs["Collections"], g.inputs[0])
        g.inputs["Index"].default_value = i
        sub = t.node("GeometryNodeCollectionChildren")
        t.link(g.outputs[0], sub.inputs[0])
        n = t.node("GeometryNodeListLength", data_type="OBJECT")
        t.link(sub.outputs["Objects"], n.inputs[0])
        out("%s_collection%d_objects" % (tag, i), n.outputs[0])

for space in ("ORIGINAL", "RELATIVE"):
    for bone in ("Root", "Child", "Missing"):
        n = t.node("GeometryNodeBoneInfo", transform_space=space)
        n.inputs["Armature"].default_value = rig
        n.inputs["Bone Name"].default_value = bone
        for o in n.outputs:
            out("bone_%s_%s_%s" % (space.lower(), bone.lower(), o.name.replace(" ", "_").lower()), o)
n = t.node("GeometryNodeBoneInfo")
n.inputs["Armature"].default_value = A
n.inputs["Bone Name"].default_value = "Root"
out("bone_notarmature_exists", n.outputs["Exists"])
t.attach(ob)
sc.frame_set(5)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "scene_b52.blend"), compress=True)
gnlib.record(os.path.join(OUT, "scene_b52.json"))
