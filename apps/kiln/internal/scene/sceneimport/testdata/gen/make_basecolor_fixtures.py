# Builds testdata/basecolor_b52.blend, quads whose Principled BSDF takes a constant base colour above 1 from an RGB node, its own socket, a Blackbody, a Light Falloff and an adding Mix node, and basecolor_b52.glb, Blender's glTF export of it, so kiln's clamped base colour factors can be held to the exporter's:
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_basecolor_fixtures.py -- <testdata dir>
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
mats = []


def material(name):
    mat = bpy.data.materials.new(name)
    mat.use_nodes = True
    mats.append(mat)
    return mat.node_tree, mat.node_tree.nodes["Principled BSDF"]


nt, bsdf = material("rgb")
n = nt.nodes.new("ShaderNodeRGB")
n.outputs[0].default_value = (2.0, 0.5, 0.25, 1)
nt.links.new(n.outputs[0], bsdf.inputs["Base Color"])

nt, bsdf = material("socket")
bsdf.inputs["Base Color"].default_value = (1.5, 0.2, 0.1, 1)

# 6500 K, whose green Blender's Blackbody gives just below 1 and red and blue above it.
nt, bsdf = material("blackbody")
n = nt.nodes.new("ShaderNodeBlackbody")
n.inputs["Temperature"].default_value = 6500
nt.links.new(n.outputs[0], bsdf.inputs["Base Color"])

nt, bsdf = material("falloff")
n = nt.nodes.new("ShaderNodeLightFalloff")
n.inputs["Strength"].default_value = 100
nt.links.new(n.outputs["Quadratic"], bsdf.inputs["Base Color"])

nt, bsdf = material("mix_add")
n = nt.nodes.new("ShaderNodeMix")
n.data_type, n.blend_type = "RGBA", "ADD"
n.inputs["Factor"].default_value = 1
n.inputs[6].default_value = (0.8, 0.8, 0.2, 1)
n.inputs[7].default_value = (0.6, 0.1, 0.1, 1)
nt.links.new(n.outputs[2], bsdf.inputs["Base Color"])

# Above 1 beside an emission of its own, which the clamp must leave as it is.
nt, bsdf = material("rgb_emission")
n = nt.nodes.new("ShaderNodeRGB")
n.outputs[0].default_value = (3.0, 1.0, 0.5, 1)
nt.links.new(n.outputs[0], bsdf.inputs["Base Color"])
bsdf.inputs["Emission Color"].default_value = (0.2, 0.3, 0.4, 1)
bsdf.inputs["Emission Strength"].default_value = 1

# Within [0, 1], left as it is and not reported.
nt, bsdf = material("within")
bsdf.inputs["Base Color"].default_value = (1.0, 0.4, 0.0, 1)

for i, mat in enumerate(mats):
    me = bpy.data.meshes.new(mat.name)
    x = 2.5 * i
    me.from_pydata([(x, 0, 0), (x + 2, 0, 0), (x + 2, 2, 0), (x, 2, 0)], [], [(0, 1, 2, 3)])
    me.materials.append(mat)
    sc.collection.objects.link(bpy.data.objects.new(mat.name, me))

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "basecolor_b52.blend"), compress=True)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "basecolor_b52.glb"), export_format="GLB", export_apply=True)
