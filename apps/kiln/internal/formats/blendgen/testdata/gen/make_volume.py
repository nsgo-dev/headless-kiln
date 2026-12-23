# Builds testdata/volume_b52.blend, volume objects made by Mesh to Volume modifiers and meshed again by Volume to Mesh modifiers, a volume reading testdata/cloud.vdb, which this script writes with the OpenVDB module Blender bundles, and a Volume Displace modifier; and volume_b52.json, what Blender 5.2 evaluates for each Volume to Mesh object: its vertex and face counts, enclosed volume, area and bounds in the object's space, and whether it is smooth:
#
#   timeout 300 Blender -b --factory-startup --python make_volume.py -- <testdata dir>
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

# A cloud read from an OpenVDB file beside the .blend, and meshed.
n, vs = 12, 0.1
c = (n - 1) / 2
idx = np.indices((n, n, n), dtype=np.float32)
r = np.sqrt(((idx - c) ** 2).sum(axis=0)) / c
grid = openvdb.FloatGrid()
grid.copyFromArray(np.clip(1 - r, 0, 1).astype(np.float32))
grid.name = "density"
grid.gridClass = openvdb.GridClass.FOG_VOLUME
grid.transform = openvdb.createLinearTransform(voxelSize=vs)
openvdb.write(os.path.join(OUT, "cloud.vdb"), grids=[grid])
cloud = link(bpy.data.objects.new("Cloud", bpy.data.volumes.new("Cloud")))
cloud.data.filepath = "//cloud.vdb"
cloud.location = (-4, 0, 0)
meshed("MeshCloud", cloud)

# A displaced sphere.
vol = volume("VolDisplaced", sphere, loc=(0, -4, 0))
disp = vol.modifiers.new("Volume Displace", "VOLUME_DISPLACE")
disp.texture = bpy.data.textures.new("Noise", "CLOUDS")
disp.strength = 0.3
meshed("MeshDisplaced", vol, loc=(0, -4, 0))

path = os.path.join(OUT, "volume_b52.blend")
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
