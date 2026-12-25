# Builds testdata/tiled_b52.blend, quads whose materials sample their images through Mapping nodes: tiled, a colour, a roughness and a normal map repeated 4 x 4 by one Mapping; turned, a colour moved, turned and scaled unevenly; texture, the same through a Texture mapping, which is inverted; mixed, a colour as it is beside a roughness repeated 4 x 4; and dense, a colour repeated 1000 times along U beside a roughness as it is; and tiled_b52.glb, Blender's glTF export of it, so the images and texture transforms kiln writes can be held to the exporter's:
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_tiled_fixtures.py -- <testdata dir>
import bpy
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
quads = 0


def image(name, fn, colorspace="sRGB"):
    img = bpy.data.images.new(name, 16, 16)
    img.colorspace_settings.name = colorspace
    img.pixels = [v for y in range(16) for x in range(16) for v in (*fn(x / 15, y / 15), 1)]
    img.pack()
    return img


COLOR = image("color", lambda x, y: (0.2 + 0.6 * x, 0.3 + 0.4 * y, 0.5 * x))
ROUGH = image("rough", lambda x, y: (0.2 + 0.4 * x + 0.3 * y,) * 3, "Non-Color")
NORMAL = image("normal", lambda x, y: (0.4 + 0.2 * x, 0.4 + 0.2 * y, 0.95), "Non-Color")


def material(name):
    global quads
    mat = bpy.data.materials.new(name)
    mat.use_nodes = True
    bpy.ops.mesh.primitive_plane_add(size=1, location=(2 * quads, 0, 0))
    quads += 1
    ob = bpy.context.object
    ob.name = ob.data.name = name
    ob.data.materials.append(mat)
    return mat.node_tree, mat.node_tree.nodes["Principled BSDF"]


def mapping(nt, scale, location=(0, 0, 0), turn=0, kind="POINT"):
    uv, m = nt.nodes.new("ShaderNodeTexCoord"), nt.nodes.new("ShaderNodeMapping")
    m.vector_type = kind
    m.inputs["Location"].default_value = location
    m.inputs["Rotation"].default_value = (0, 0, math.radians(turn))
    m.inputs["Scale"].default_value = scale
    nt.links.new(uv.outputs["UV"], m.inputs["Vector"])
    return m.outputs[0]


def texture(nt, img, vector=None):
    n = nt.nodes.new("ShaderNodeTexImage")
    n.image = img
    if vector:
        nt.links.new(vector, n.inputs[0])
    return n.outputs[0]


nt, bsdf = material("tiled")
v = mapping(nt, (4, 4, 1))
nt.links.new(texture(nt, COLOR, v), bsdf.inputs["Base Color"])
nt.links.new(texture(nt, ROUGH, v), bsdf.inputs["Roughness"])
nm = nt.nodes.new("ShaderNodeNormalMap")
nt.links.new(texture(nt, NORMAL, v), nm.inputs["Color"])
nt.links.new(nm.outputs[0], bsdf.inputs["Normal"])

nt, bsdf = material("turned")
nt.links.new(texture(nt, COLOR, mapping(nt, (2, 3, 1), (0.1, 0.2, 0), 30)), bsdf.inputs["Base Color"])

nt, bsdf = material("texture")
nt.links.new(texture(nt, COLOR, mapping(nt, (0.25, 0.25, 1), (0.1, 0.2, 0), 30, "TEXTURE")), bsdf.inputs["Base Color"])

nt, bsdf = material("mixed")
nt.links.new(texture(nt, COLOR), bsdf.inputs["Base Color"])
nt.links.new(texture(nt, ROUGH, mapping(nt, (4, 4, 1))), bsdf.inputs["Roughness"])

nt, bsdf = material("dense")
nt.links.new(texture(nt, COLOR, mapping(nt, (1000, 1, 1))), bsdf.inputs["Base Color"])
nt.links.new(texture(nt, ROUGH), bsdf.inputs["Roughness"])

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "tiled_b52.blend"), compress=True)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "tiled_b52.glb"), export_format="GLB")
