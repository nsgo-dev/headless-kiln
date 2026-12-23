# Builds testdata/volume_b52.blend, volume objects made by Mesh to Volume modifiers and meshed again by Volume to Mesh modifiers, volumes reading OpenVDB files this script writes with the OpenVDB module Blender bundles (testdata/cloud.vdb with a Principled Volume material, a grid packed in the .blend, grids in testdata/vdb whose transforms move, stretch and turn them, and a numbered sequence of them read at the scene's frame), and Volume Displace modifiers on a mesh's volume and on a file's; and volume_b52.json, what Blender 5.2 evaluates for each Volume to Mesh object: its vertex and face counts, enclosed volume, area and bounds in the object's space, and whether it is smooth:
#
#   timeout 300 Blender -b --factory-startup --disable-autoexec --python make_volume.py -- <testdata dir>
import bmesh
import bpy
import json
import math
import os
import sys

import numpy as np
import openvdb
from mathutils import Matrix, Vector

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

OUT = sys.argv[sys.argv.index("--") + 1 :][0]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
sc = bpy.context.scene
# Saved first, so that paths starting // name files beside it from the start.
path = os.path.join(OUT, "volume_b52.blend")
bpy.ops.wm.save_as_mainfile(filepath=path)


def link(ob):
    sc.collection.objects.link(ob)
    return ob


def volume(name, src, loc=(0, 0, 0), rot=(0, 0, 0), scale=(1, 1, 1), **settings):
    ob = link(bpy.data.objects.new(name, bpy.data.volumes.new(name)))
    ob.location, ob.rotation_euler, ob.scale = loc, rot, scale
    if src is not None:
        md = ob.modifiers.new("Mesh to Volume", "MESH_TO_VOLUME")
        md.object = src
        for k, v in settings.items():
            setattr(md, k, v)
    return ob


def meshed(name, vol, loc=(0, 0, 0), **settings):
    ob = link(bpy.data.objects.new(name, bpy.data.meshes.new(name)))
    ob.location = loc
    md = ob.modifiers.new("Volume to Mesh", "VOLUME_TO_MESH")
    md.object = vol
    for k, v in settings.items():
        setattr(md, k, v)
    return ob


os.makedirs(os.path.join(OUT, "vdb"), exist_ok=True)


def ball(n, value=1.0):
    c = (n - 1) / 2
    idx = np.indices((n, n, n), dtype=np.float32)
    r = np.sqrt(((idx - c) ** 2).sum(axis=0)) / c
    return (np.clip(1 - r, 0, 1) * value).astype(np.float32)


def write_vdb(path, arr, xf, ijk=(0, 0, 0)):
    grid = openvdb.FloatGrid()
    grid.copyFromArray(arr, ijk=ijk)
    grid.name = "density"
    grid.gridClass = openvdb.GridClass.FOG_VOLUME
    grid.transform = xf
    openvdb.write(path, grids=[grid])


def file_volume(name, path, loc=(0, 0, 0)):
    ob = link(bpy.data.objects.new(name, bpy.data.volumes.new(name)))
    ob.data.filepath = path
    ob.location = loc
    return ob


# A grid packed in the .blend, packed before any other file is named so that only it is, and its file removed.
write_vdb(os.path.join(OUT, "packed.vdb"), ball(8), openvdb.createLinearTransform(voxelSize=0.15))
packed = file_volume("Packed", "//packed.vdb", loc=(4, -4, 0))
bpy.ops.file.pack_all()
assert packed.data.packed_file is not None
os.remove(os.path.join(OUT, "packed.vdb"))
meshed("MeshPacked", packed, loc=(4, -4, 0), threshold=0.2)

# A sphere with every setting at its default.
bpy.ops.mesh.primitive_ico_sphere_add(subdivisions=3, radius=1.0)
sphere = bpy.context.object
sphere.name = "Sphere"
meshed("MeshSphere", volume("VolSphere", sphere))

# A stretched cube, the volume object turned and scaled, sized by voxel size, and meshed into an object elsewhere, smooth.
bpy.ops.mesh.primitive_cube_add(size=1.5, location=(4, 0, 0), rotation=(0.2, 0.3, 0.1))
cube = bpy.context.object
cube.name = "Cube"
cube.data.transform(Matrix.Diagonal((1, 2, 0.5, 1)))
vol = volume("VolCube", cube, loc=(3.5, 0.2, 0.5), rot=(0, 0, 0.4), scale=(1.5, 1.5, 1.5), resolution_mode="VOXEL_SIZE", voxel_size=0.1, interior_band_width=0.3, density=2)
meshed("MeshCube", vol, loc=(-2, 1, 0), threshold=0.4, use_smooth_shade=True)

# A torus at a finer voxel amount and a thin band, meshed at its own grid, at a voxel size and at a voxel amount.
bpy.ops.mesh.primitive_torus_add(major_radius=1, minor_radius=0.35, location=(0, 4, 0), rotation=(0.5, 0, 0))
torus = bpy.context.object
torus.name = "Torus"
vol = volume("VolTorus", torus, voxel_amount=48, interior_band_width=0.1)
meshed("MeshTorus", vol)
meshed("MeshTorusSize", vol, resolution_mode="VOXEL_SIZE", voxel_size=0.08)
meshed("MeshTorusAmount", vol, resolution_mode="VOXEL_AMOUNT", voxel_amount=24)
meshed("MeshTorusAdaptive", vol, adaptivity=0.4)

# A cloud read from an OpenVDB file beside the .blend, and meshed.
write_vdb(os.path.join(OUT, "cloud.vdb"), ball(12), openvdb.createLinearTransform(voxelSize=0.1))
cloud = link(bpy.data.objects.new("Cloud", bpy.data.volumes.new("Cloud")))
cloud.data.filepath = "//cloud.vdb"
cloud.location = (-4, 0, 0)
meshed("MeshCloud", cloud)

# The cloud's material, a Principled Volume, which kiln import draws as a fog volume.
mat = bpy.data.materials.new("Smoke")
mat.use_nodes = True
nt = mat.node_tree
nt.nodes.clear()
pv = nt.nodes.new("ShaderNodeVolumePrincipled")
pv.inputs["Density"].default_value = 2.0
pv.inputs["Color"].default_value = (0.8, 0.6, 0.4, 1)
pv.inputs["Absorption Color"].default_value = (0.25, 0.25, 0.25, 1)
pv.inputs["Emission Strength"].default_value = 0.5
pv.inputs["Emission Color"].default_value = (1, 0.5, 0.2, 1)
pv.inputs["Anisotropy"].default_value = 0.3
nt.links.new(pv.outputs["Volume"], nt.nodes.new("ShaderNodeOutputMaterial").inputs["Volume"])
cloud.data.materials.append(mat)

# The cloud pushed by a linear Blend texture, which reaches past 1 across the grid.
disp = file_volume("CloudDisplaced", "//cloud.vdb", loc=(-4, 4, 0))
md = disp.modifiers.new("Volume Displace", "VOLUME_DISPLACE")
md.texture = bpy.data.textures.new("Ramp", "BLEND")
md.strength = 0.15
meshed("MeshCloudDisplaced", disp, loc=(-4, 4, 0), threshold=0.2)

# Grids whose transforms move them off the voxel lattice, stretch them unevenly and turn them, meshed as they are and, the moved one, at a voxel size.
moved = openvdb.createLinearTransform(voxelSize=0.1)
moved.postTranslate((0.03, -0.27, 0.5))
write_vdb(os.path.join(OUT, "vdb", "offset.vdb"), ball(6), moved, ijk=(-2, 1, 3))
write_vdb(os.path.join(OUT, "vdb", "uneven.vdb"), ball(6), openvdb.createLinearTransform([[0.1, 0, 0, 0], [0, 0.2, 0, 0], [0, 0, 0.05, 0], [0.3, 0.1, -0.2, 1]]), ijk=(-2, 1, 3))
ca, sa = math.cos(0.5) * 0.1, math.sin(0.5) * 0.1
write_vdb(os.path.join(OUT, "vdb", "turned.vdb"), ball(6), openvdb.createLinearTransform([[ca, sa, 0, 0], [-sa, ca, 0, 0], [0, 0, 0.1, 0], [0.2, 0, 0.1, 1]]), ijk=(-2, 1, 3))
for name in ("offset", "uneven", "turned"):
    ob = file_volume(name.capitalize(), "//vdb/%s.vdb" % name, loc=(8, 0, 0))
    meshed("Mesh" + name.capitalize(), ob, loc=(8, 0, 0), threshold=0.3)
meshed("MeshOffsetSize", sc.objects["Offset"], loc=(8, 0, 0), threshold=0.3, resolution_mode="VOXEL_SIZE", voxel_size=0.07)

# A sequence of three files, repeated from frame 1, read at frame 5: its second file.
for i, n in enumerate((6, 8, 10)):
    write_vdb(os.path.join(OUT, "vdb", "seq_%04d.vdb" % (i + 1)), ball(n), openvdb.createLinearTransform(voxelSize=0.1))
seq = file_volume("Seq", "//vdb/seq_0001.vdb", loc=(8, 4, 0))
seq.data.is_sequence = True
seq.data.frame_start = 1
seq.data.frame_duration = 3
seq.data.sequence_mode = "REPEAT"
meshed("MeshSeq", seq, loc=(8, 4, 0), threshold=0.2)
sc.frame_set(5)

# A displaced sphere.
vol = volume("VolDisplaced", sphere, loc=(0, -4, 0))
disp = vol.modifiers.new("Volume Displace", "VOLUME_DISPLACE")
disp.texture = bpy.data.textures.new("Noise", "CLOUDS")
disp.strength = 0.3
meshed("MeshDisplaced", vol, loc=(0, -4, 0))

bpy.ops.wm.save_as_mainfile(filepath=path, compress=True, relative_remap=True)

dg = bpy.context.evaluated_depsgraph_get()
rec = {}
for ob in sc.objects:
    if not any(md.type == "VOLUME_TO_MESH" for md in ob.modifiers):
        continue
    me = ob.evaluated_get(dg).to_mesh()
    bm = bmesh.new()
    bm.from_mesh(me)
    ps = [v.co for v in bm.verts]
    r = {"vertices": len(bm.verts), "faces": len(bm.faces), "quads": sum(len(f.verts) == 4 for f in bm.faces), "volume": bm.calc_volume(), "area": sum(f.calc_area() for f in bm.faces), "smooth": bool(me.polygons) and me.polygons[0].use_smooth}
    if ps:
        r["min"] = [min(p[i] for p in ps) for i in range(3)]
        r["max"] = [max(p[i] for p in ps) for i in range(3)]
    rec[ob.name] = r
    bm.free()
with open(os.path.join(OUT, "volume_b52.json"), "w") as f:
    json.dump(rec, f, indent=1, sort_keys=True)
