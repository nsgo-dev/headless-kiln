# Builds testdata/pointcloud_b52.blend, point cloud objects with radii and point attributes of every kind, and pointcloud_b52.json, the values Blender's Python API gives for each point, so kiln can be held to Blender's:
#
#   timeout 120 Blender -b --factory-startup --python make_pointcloud_fixtures.py -- <testdata dir>
import bpy
import json
import math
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

N = 7
cloud = bpy.data.pointclouds.new("Cloud")
cloud.resize(N)
for i, p in enumerate(cloud.points):
    p.co = (math.cos(i) * (1 + 0.1 * i), math.sin(i) * 0.8, 0.25 * i)
    p.radius = 0.05 + 0.02 * i
attrs = cloud.attributes
attrs.new("color", "FLOAT_COLOR", "POINT").data.foreach_set("color", [c for i in range(N) for c in (i / N, 1 - i / N, 0.5, 1 - 0.1 * i)])
attrs.new("tint", "BYTE_COLOR", "POINT").data.foreach_set("color", [c for i in range(N) for c in (0.2, 0.4 + 0.05 * i, 0.8, 1)])
attrs.new("density", "FLOAT", "POINT").data.foreach_set("value", [0.5 * i for i in range(N)])
attrs.new("velocity", "FLOAT_VECTOR", "POINT").data.foreach_set("vector", [c for i in range(N) for c in (i, -i, 0.5)])
attrs.new("uvw", "FLOAT2", "POINT").data.foreach_set("vector", [c for i in range(N) for c in (0.1 * i, 1 - 0.1 * i)])
attrs.new("id", "INT", "POINT").data.foreach_set("value", [100 + i for i in range(N)])
attrs.new("flag", "BOOLEAN", "POINT").data.foreach_set("value", [i % 2 == 0 for i in range(N)])
attrs.new("_kept", "FLOAT", "POINT").data.foreach_set("value", [1.5 * i for i in range(N)])
attrs.new("name", "STRING", "POINT")
mat = bpy.data.materials.new("Glow")
mat.diffuse_color = (0.9, 0.3, 0.1, 1)
cloud.materials.append(mat)
ob = bpy.data.objects.new("Cloud", cloud)
ob.location, ob.rotation_euler, ob.scale = (1, 2, 0.5), (0.3, 0, 0.6), (2, 2, 2)
sc.collection.objects.link(ob)

# A cloud of plain points, its radii Blender's default, parented to an empty.
bare = bpy.data.pointclouds.new("Bare")
bare.resize(3)
for i, p in enumerate(bare.points):
    p.co = (i, 0, 0)
holder = bpy.data.objects.new("Holder", None)
holder.location = (0, -3, 0)
sc.collection.objects.link(holder)
ob2 = bpy.data.objects.new("Bare", bare)
ob2.parent = holder
ob2.location = (0, 0, 1)
sc.collection.objects.link(ob2)

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "pointcloud_b52.blend"), compress=True)


def mat4(o):
    return [v for col in o.matrix_world.transposed() for v in col]


rec = {}
for o in (ob, ob2):
    pc = o.data
    r = {"matrix": mat4(o), "points": [list(p.co) for p in pc.points], "radius": [p.radius for p in pc.points], "attributes": {}}
    for a in pc.attributes:
        if a.name in ("position", "radius") or a.data_type == "STRING":
            continue
        field = {"FLOAT_COLOR": "color", "BYTE_COLOR": "color", "FLOAT_VECTOR": "vector", "FLOAT2": "vector"}.get(a.data_type, "value")
        vals = []
        for d in a.data:
            v = getattr(d, field)
            vals.append(list(v) if hasattr(v, "__len__") else v)
        r["attributes"][a.name] = {"type": a.data_type, "values": vals}
        if a.data_type == "BYTE_COLOR":
            r["attributes"][a.name]["srgb"] = [list(d.color_srgb) for d in a.data]
    rec[o.name] = r
with open(os.path.join(OUT, "pointcloud_b52.json"), "w") as f:
    json.dump(rec, f, indent=1, sort_keys=True)
