# Builds testdata/meshnames_b52.blend, objects whose data has a name of its own, and meshnames_b52.glb, Blender's glTF export of it with modifiers applied, which names each node after its object and each mesh after the object's data, so kiln's node and mesh names can be held to the exporter's:
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_meshnames_fixtures.py -- <testdata dir>
import bpy
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

OUT = sys.argv[sys.argv.index("--") + 1 :][0]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
sc = bpy.context.scene


def mesh(name, z):
    me = bpy.data.meshes.new(name)
    me.from_pydata([(0, 0, z), (1, 0, z), (1, 1, z), (0, 1, z)], [], [(0, 1, 2, 3)])
    return me


def place(name, data, x):
    ob = bpy.data.objects.new(name, data)
    ob.location = (x, 0, 0)
    sc.collection.objects.link(ob)
    return ob


place("Plain_Object", mesh("Plain", 0), 0)
# Two objects drawing one mesh, and one with the same shape under another name.
twin = mesh("Twin", 0.5)
place("Twin_Left", twin, 2)
place("Twin_Right", twin, 4)
place("Copy_Object", mesh("Copy", 0.5), 6)
# A mesh a modifier changes, beside one that shares its data without the modifier.
shared = mesh("Shared", 1)
place("Shared_Raw", shared, 8)
place("Shared_Array", shared, 10).modifiers.new("Array", "ARRAY").count = 2
keyed = place("Keyed_Object", mesh("Keyed", 0), 12)
keyed.shape_key_add(name="Basis")
keyed.shape_key_add(name="Up").data[0].co.z = 1
text = bpy.data.curves.new("Words", "FONT")
text.body = "I"
place("Words_Object", text, 14)
tube = bpy.data.curves.new("Tube", "CURVE")
tube.dimensions, tube.bevel_depth, tube.bevel_resolution = "3D", 0.1, 0
line = tube.splines.new("POLY")
line.points.add(1)
line.points[1].co = (0, 0, 1, 1)
place("Tube_Object", tube, 16)
# A skinned mesh.
arm = bpy.data.armatures.new("Bones")
rig = place("Rig", arm, 18)
bpy.context.view_layer.objects.active = rig
bpy.ops.object.mode_set(mode="EDIT")
arm.edit_bones.new("Root").tail = (0, 0, 1)
bpy.ops.object.mode_set(mode="OBJECT")
skinned = place("Skin_Object", mesh("Skin", 0), 0)
skinned.parent = rig
skinned.vertex_groups.new(name="Root").add([0, 1, 2, 3], 1, "REPLACE")
skinned.modifiers.new("Armature", "ARMATURE").object = rig

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "meshnames_b52.blend"), compress=True)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "meshnames_b52.glb"), export_format="GLB", export_apply=True)
