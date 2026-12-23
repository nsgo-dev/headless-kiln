# Builds testdata/inst/inst_<suffix>.blend, objects instanced on a mesh's vertices and faces (with and without alignment to the vertex normals and the faces' scale, and with the instancing object hidden) and objects parented to a vertex, to three vertices and, relatively, to a posed bone; inst_<suffix>.json, the world matrix Blender evaluates for each object and each instance; and inst_<suffix>.glb, Blender's glTF export of the file, so the reader and the importer can be held to both.
#
#   timeout 120 Blender -b --factory-startup --python make_instance_fixtures.py -- <testdata dir>/inst <suffix>
import bmesh
import bpy
import json
import math
import os
import sys

from mathutils import Matrix, Vector

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene


def link(ob):
    scene.collection.objects.link(ob)
    return ob


def mesh_object(name, verts, faces, loc=(0, 0, 0), rot=(0, 0, 0), scale=(1, 1, 1)):
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, [], faces)
    me.update()
    ob = link(bpy.data.objects.new(name, me))
    ob.location, ob.rotation_euler, ob.scale = loc, rot, scale
    return ob


def cone(name, loc=(0, 0, 0), rot=(0, 0, 0), scale=(1, 1, 1)):
    # A small asymmetric pyramid, so a wrong rotation shows.
    return mesh_object(name, [(0, 0, 0.6), (0.2, 0, 0), (0, 0.1, 0), (-0.1, -0.1, 0)], [(0, 1, 2), (0, 2, 3), (0, 3, 1), (1, 3, 2)], loc, rot, scale)


def parent(child, par, kind="OBJECT"):
    child.parent = par
    child.parent_type = kind


# Vertices of an uneven surface, so the vertex normals point different ways.
VERTS = [(0, 0, 0), (2, 0, 0.5), (2, 2, 0), (0, 2, 1), (1, 1, 1.2)]
FACES = [(0, 1, 4), (1, 2, 4), (2, 3, 4), (3, 0, 4)]

verts = mesh_object("Verts", VERTS, FACES, loc=(0, 0, 0), rot=(0.1, 0.2, 0.3), scale=(1, 1.5, 1))
verts.instance_type = "VERTS"
c = cone("VertsChild", loc=(0.3, 0.1, 0.2), rot=(0.4, 0, 0.2), scale=(1, 2, 1))
parent(c, verts)

aligned = mesh_object("Aligned", VERTS, FACES, loc=(5, 0, 0), rot=(0, 0, 0.5))
aligned.instance_type = "VERTS"
aligned.use_instance_vertices_rotation = True
c = cone("AlignedChild", loc=(5.2, 0, 0.3), rot=(0, 0.3, 0))
parent(c, aligned)
# A second child with other tracking axes.
c = cone("AlignedTrack", loc=(5, 0.4, 0), rot=(0.2, 0, 0))
c.track_axis, c.up_axis = "NEG_X", "Y"
parent(c, aligned)

FVERTS = [(0, 0, 0), (2, 0, 0), (2, 1, 0.3), (0, 1, 0), (3, 0, 0), (4, 0, 1), (3.5, 1.5, 0.5), (0, 3, 0), (1, 3, 0), (1, 3.2, 1), (0, 3, 1)]
FFACES = [(0, 1, 2, 3), (4, 5, 6), (7, 8, 9, 10)]
faces = mesh_object("Faces", FVERTS, FFACES, loc=(0, 6, 0), rot=(0, 0.2, 0))
faces.instance_type = "FACES"
faces.use_instance_faces_scale = True
faces.instance_faces_scale = 0.5
c = cone("FacesChild", loc=(0.2, 6.1, 0.4), rot=(0.1, 0.2, 0.3))
parent(c, faces)

plain = mesh_object("FacesPlain", FVERTS, FFACES, loc=(6, 6, 0))
plain.instance_type = "FACES"
# The instancing object itself is hidden in renders, so only its copies are drawn.
plain.show_instancer_for_render = False
c = cone("PlainChild", loc=(6, 6, 0))
parent(c, plain)

# Vertex parents: the child follows one vertex, or three.
vp = mesh_object("VParent", VERTS, FACES, loc=(0, -6, 0), rot=(0.3, 0.1, 0.6), scale=(1.5, 1.5, 1.5))
c = cone("OnVertex", loc=(0.5, 0.2, 0.1), rot=(0.5, 0, 0))
parent(c, vp, "VERTEX")
c.parent_vertices = (2, 0, 0)
c = cone("OnTriangle", loc=(0.1, 0.3, 0.2), rot=(0, 0.4, 0.2))
parent(c, vp, "VERTEX_3")
c.parent_vertices = (1, 2, 4)
# A parent inverse, as Ctrl+P sets one.
c.matrix_parent_inverse = Matrix.Translation((0.2, -0.1, 0.3)) @ Matrix.Rotation(0.3, 4, "Z")

# A bone parent, relative and not, under a posed bone.
arm_data = bpy.data.armatures.new("Rig")
arm = link(bpy.data.objects.new("Rig", arm_data))
arm.location = (6, -6, 0)
bpy.context.view_layer.objects.active = arm
bpy.ops.object.mode_set(mode="EDIT")
b = arm_data.edit_bones.new("Bone")
b.head, b.tail, b.roll = (0, 0, 0), (0, 0.5, 1), 0.3
bpy.ops.object.mode_set(mode="OBJECT")
arm_data.bones["Bone"].use_relative_parent = True
pb = arm.pose.bones["Bone"]
pb.rotation_mode = "XYZ"
pb.rotation_euler = (0.4, 0.2, 0.1)
pb.location = (0.1, 0.2, 0)
c = cone("BoneRelative", loc=(0.3, 0.2, 0.5))
c.parent = arm
c.parent_type = "BONE"
c.parent_bone = "Bone"

bpy.context.view_layer.update()
dg = bpy.context.evaluated_depsgraph_get()


def mat(m):
    return [round(m[r][c], 6) for c in range(4) for r in range(4)]


out = {"blender": bpy.app.version_string, "objects": {}, "instances": {}}
for ob in scene.objects:
    out["objects"][ob.name] = {"world": mat(ob.matrix_world), "parent_type": ob.parent_type, "show_instancer": ob.show_instancer_for_render}
for inst in dg.object_instances:
    if inst.is_instance and inst.parent is not None:
        out["instances"].setdefault(inst.parent.original.name, []).append({"object": inst.object.original.name, "world": mat(inst.matrix_world)})
for v in out["instances"].values():
    v.sort(key=lambda i: (i["object"], i["world"]))
# rest_world is each object's world matrix with the armature in rest pose, as the reader and Blender's glTF exporter leave it.
arm_data.pose_position = "REST"
bpy.context.view_layer.update()
for ob in scene.objects:
    out["objects"][ob.name]["rest_world"] = mat(ob.matrix_world)
arm_data.pose_position = "POSE"
bpy.context.view_layer.update()

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "inst_%s.blend" % SUFFIX), compress=True)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "inst_%s.glb" % SUFFIX), export_format="GLB", export_apply=False)
with open(os.path.join(OUT, "inst_%s.json" % SUFFIX), "w") as f:
    json.dump(out, f, separators=(",", ":"))
