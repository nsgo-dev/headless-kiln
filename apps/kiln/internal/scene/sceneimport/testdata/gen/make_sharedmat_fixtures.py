# Builds testdata/sharedmat_b52.blend, a material of a base colour, a packed roughness and metalness and a normal map on twenty linked duplicates of a crate and, a copy of it, on twelve pieces that each use a part of one trim sheet, and a material coloured by object-space height on two linked duplicates and on a cube of another height; and sharedmat_b52.glb, Blender's glTF export of it, so the materials and images kiln writes can be counted against the exporter's:
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_sharedmat_fixtures.py -- <testdata dir>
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


def image(name, fn, colorspace="sRGB"):
    img = bpy.data.images.new(name, 16, 16)
    img.colorspace_settings.name = colorspace
    img.pixels = [v for y in range(16) for x in range(16) for v in (*fn(x / 15, y / 15), 1)]
    img.pack()
    return img


COLOR = image("color", lambda x, y: (0.2 + 0.6 * x, 0.3 + 0.4 * y, 0.5 * x))
ORM = image("orm", lambda x, y: (0.5 + 0.5 * x, 0.3 + 0.5 * y, 1 if x > 0.5 else 0), "Non-Color")
NORMAL = image("normal", lambda x, y: (0.4 + 0.2 * x, 0.4 + 0.2 * y, 0.95), "Non-Color")


def pbr(name):
    mat = bpy.data.materials.new(name)
    mat.use_nodes = True
    nt = mat.node_tree
    b = nt.nodes["Principled BSDF"]
    tex = {}
    for img in (COLOR, ORM, NORMAL):
        tex[img.name] = nt.nodes.new("ShaderNodeTexImage")
        tex[img.name].image = img
    sep, nm = nt.nodes.new("ShaderNodeSeparateColor"), nt.nodes.new("ShaderNodeNormalMap")
    nt.links.new(tex["color"].outputs[0], b.inputs["Base Color"])
    nt.links.new(tex["orm"].outputs[0], sep.inputs[0])
    nt.links.new(sep.outputs[1], b.inputs["Roughness"])
    nt.links.new(sep.outputs[2], b.inputs["Metallic"])
    nt.links.new(tex["normal"].outputs[0], nm.inputs["Color"])
    nt.links.new(nm.outputs[0], b.inputs["Normal"])
    return mat


def height(name):
    mat = bpy.data.materials.new(name)
    mat.use_nodes = True
    nt = mat.node_tree
    tc, sep = nt.nodes.new("ShaderNodeTexCoord"), nt.nodes.new("ShaderNodeSeparateXYZ")
    nt.links.new(tc.outputs["Object"], sep.inputs[0])
    nt.links.new(sep.outputs[2], nt.nodes["Principled BSDF"].inputs["Base Color"])
    return mat


CUBE = [(x, y, z) for z in (0, 1) for x, y in ((0, 0), (1, 0), (1, 1), (0, 1))]
SIDES = [(3, 2, 1, 0), (4, 5, 6, 7), (0, 1, 5, 4), (1, 2, 6, 5), (2, 3, 7, 6), (3, 0, 4, 7)]
SQUARE = [(0, 0), (1, 0), (1, 1), (0, 1)]


def cube(name, mat, z=1.0, corner=(0, 0), size=1.0):
    me = bpy.data.meshes.new(name)
    me.from_pydata([(x, y, h * z) for x, y, h in CUBE], [], SIDES)
    uv = me.uv_layers.new(name="UVMap").data
    for i, l in enumerate(uv):
        # Each side its own cell of a 3 by 2 grid.
        u, v = SQUARE[i % 4]
        u, v = (i // 4 % 3 + u) / 3, (i // 12 + v) / 2
        l.uv = (corner[0] + size * u, corner[1] + size * v)
    me.materials.append(mat)
    return me


COUNT = [0]


def place(name, me):
    ob = bpy.data.objects.new(name, me)
    ob.location = (1.5 * (COUNT[0] % 8), 1.5 * (COUNT[0] // 8), 0)
    COUNT[0] += 1
    sc.collection.objects.link(ob)


crate, trim, grime = pbr("crate"), pbr("trim"), height("grime")
me = cube("crate", crate)
for i in range(20):
    place(f"crate.{i:02}", me)
for i in range(12):
    place(f"trim.{i:02}", cube(f"trim.{i:02}", trim, corner=(0.04 * i, 0.03 * i), size=0.5))
me = cube("grime", grime)
place("grime.a", me)
place("grime.b", me)
place("grime.half", cube("grime.half", grime, z=0.5))

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "sharedmat_b52.blend"), compress=True)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "sharedmat_b52.glb"), export_format="GLB", export_apply=True)
