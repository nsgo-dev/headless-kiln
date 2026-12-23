# Builds testdata/inst/extras_<suffix>.blend, a file whose objects, meshes, materials, cameras, lights, bones, actions and scene carry custom properties of every kind: numbers, booleans, strings, arrays, groups, ID pointers, lists of groups and bytes, an add-on's property, kept among the system properties, and the cycles group, which Blender's exporter leaves out. Its objects are the mesh Props, of two shape keys, keyed by the action PropsAction, the curve Wavy, the camera Cam, the point light Lamp, the armature Rig, whose bone Root skins the mesh Skinned, and the empty Copier, which instances the collection Kit, holding the mesh Part, that the scene does not hold itself. extras_<suffix>.glb is Blender's glTF export of it with Custom Properties on, and cameras and lights, as kiln writes them, whose extras kiln's are compared with.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_extras_fixtures.py -- <testdata dir>/inst <suffix>
import bpy
import bmesh
import os
import sys

sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

blendscrub.install()

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
scene.frame_start, scene.frame_end = 1, 5

# An add-on's property, which Blender keeps among an ID's system properties.
bpy.types.Object.kiln_weight = bpy.props.FloatProperty(default=0.5)


def cube(name, size=1.0):
    me = bpy.data.meshes.new(name + "Mesh")
    bm = bmesh.new()
    bmesh.ops.create_cube(bm, size=size)
    bm.to_mesh(me)
    bm.free()
    return bpy.data.objects.new(name, me)


mat = bpy.data.materials.new("PropsMat")
mat["shininess"] = 0.25
mat["tags"] = "metal"

props = cube("Props")
props.data.materials.append(mat)
scene.collection.objects.link(props)
props["i"] = 3
props["f"] = 0.1
props["b"] = True
props["s"] = "hi"
props["ia"] = [1, 2, 3]
props["fa"] = [0.5, 0.25]
props["ba"] = [True, False]
props["g"] = {"x": 1, "y": [1.5, 2.5], "ob": props}
props["obp"] = props
props["lst"] = [{"k": 1}, {"k": 2}]
props["raw"] = b"\x00\x01"
props.kiln_weight = 0.1
props["cycles"] = {"skip": 1}
props.data["m"] = 5
props.data["ms"] = "mesh"
props.shape_key_add(name="Basis")
props.shape_key_add(name="Grow").value = 0.25

props.keyframe_insert("location", frame=1)
props.location = (0, 2, 0)
props.keyframe_insert("location", frame=5)
act = props.animation_data.action
act.name = "PropsAction"
act["take"] = 7

cu = bpy.data.curves.new("WavyCurve", "CURVE")
sp = cu.splines.new("POLY")
sp.points.add(2)
for p, co in zip(sp.points, ((0, 0, 0, 1), (1, 0, 0, 1), (1, 1, 0, 1))):
    p.co = co
cu.bevel_depth = 0.1
cu["c"] = 2
wavy = bpy.data.objects.new("Wavy", cu)
wavy.location = (4, 0, 0)
wavy["w"] = "curve object"
scene.collection.objects.link(wavy)

cam = bpy.data.objects.new("Cam", bpy.data.cameras.new("CamData"))
cam.data["lens_note"] = "wide"
cam["co"] = 1
cam.location = (0, -6, 2)
scene.collection.objects.link(cam)

lamp_data = bpy.data.lights.new("LampData", "POINT")
lamp_data["watts"] = 60
lamp = bpy.data.objects.new("Lamp", lamp_data)
lamp.location = (2, 2, 3)
scene.collection.objects.link(lamp)
props["idp"] = lamp_data

arm = bpy.data.armatures.new("RigData")
rig = bpy.data.objects.new("Rig", arm)
rig.location = (-4, 0, 0)
scene.collection.objects.link(rig)
bpy.context.view_layer.objects.active = rig
bpy.ops.object.mode_set(mode="EDIT")
eb = arm.edit_bones.new("Root")
eb.head, eb.tail = (0, 0, 0), (0, 0, 1)
bpy.ops.object.mode_set(mode="OBJECT")
arm.bones["Root"]["bone_prop"] = 4
rig.pose.bones["Root"]["pose_prop"] = 5
rig["r"] = 1
skinned = cube("Skinned", 0.5)
skinned.parent = rig
scene.collection.objects.link(skinned)
vg = skinned.vertex_groups.new(name="Root")
vg.add(list(range(len(skinned.data.vertices))), 1.0, "REPLACE")
skinned.modifiers.new("Armature", "ARMATURE").object = rig

kit = bpy.data.collections.new("Kit")
part = cube("Part", 0.3)
part["p"] = "part"
kit.objects.link(part)
copier = bpy.data.objects.new("Copier", None)
copier.instance_type = "COLLECTION"
copier.instance_collection = kit
copier.location = (0, 4, 0)
copier["e"] = 2
scene.collection.objects.link(copier)

scene["sp"] = "scene prop"

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "extras_%s.blend" % SUFFIX), compress=True)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "extras_%s.glb" % SUFFIX), export_format="GLB", export_extras=True, export_cameras=True, export_lights=True)
