"""Golden reads of the Mesh Cache modifier in Custom play mode: which cache frames, and how mixed, Blender reads for an evaluation frame.

A one-vertex PC2 cache holds three frames whose x coordinates are 0, 10 and 100, so the evaluated x tells the two frames read and the blend between them. The PC2 file is written by its published layout: the "POINTCACHE2" header, version, point count, start frame, sample rate and sample count, then float32 x, y, z per point per sample.

Run: Blender --background --factory-startup --python mesh_cache.py (writes ../mesh_cache.json)."""

import json
import os
import struct
import tempfile

import bpy

XS = [0.0, 10.0, 100.0]
FRAMES = [-3.0, -0.4, 0.0, 0.2, 0.4, 0.49, 0.5, 0.51, 0.99, 0.9999, 0.99995, 0.99999, 1.0, 1.00001, 1.00005, 1.00009, 1.00011, 1.0001, 1.0002, 1.25, 1.5, 1.75, 1.9999, 2.0, 2.3, 2.5, 3.0, 9.0]

tmp = tempfile.mkdtemp()
pc2 = os.path.join(tmp, "probe.pc2")
with open(pc2, "wb") as fh:
    fh.write(b"POINTCACHE2\0")
    fh.write(struct.pack("<iiffi", 1, 1, 0.0, 1.0, len(XS)))
    for x in XS:
        fh.write(struct.pack("<fff", x, 0.0, 0.0))

for ob in list(bpy.data.objects):
    bpy.data.objects.remove(ob)
me = bpy.data.meshes.new("m")
me.from_pydata([(0.0, 0.0, 0.0)], [], [])
ob = bpy.data.objects.new("m", me)
bpy.context.scene.collection.objects.link(ob)
md = ob.modifiers.new("c", 'MESH_CACHE')
md.cache_format = 'PC2'
md.filepath = pc2
md.play_mode = 'CUSTOM'
md.time_mode = 'FRAME'
md.forward_axis = 'POS_Y'
md.up_axis = 'POS_Z'

out = {"xs": XS, "frames": FRAMES, "read": {}}
for interp in ('NONE', 'LINEAR'):
    md.interpolation = interp
    row = []
    for f in FRAMES:
        md.eval_frame = f
        bpy.context.view_layer.update()
        ev = ob.evaluated_get(bpy.context.evaluated_depsgraph_get())
        row.append(round(ev.data.vertices[0].co.x, 6))
    out["read"][interp.lower()] = row
os.remove(pc2)
os.rmdir(tmp)

path = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "mesh_cache.json")
with open(path, "w") as fh:
    json.dump(out, fh, separators=(",", ":"))
    fh.write("\n")
print("wrote", path)
