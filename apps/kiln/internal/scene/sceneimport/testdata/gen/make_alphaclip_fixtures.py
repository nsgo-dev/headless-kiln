# Builds testdata/alphaclip_b52.blend, quads whose materials clip, blend or keep their alpha with the node setups Blender 4.2 and later use in place of the Alpha Clip blend mode, and alphaclip_b52.glb, Blender's glTF export of it, so kiln's alpha modes and cutoffs can be held to the exporter's:
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_alphaclip_fixtures.py -- <testdata dir>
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

# An 8x8 image whose alpha ramps across it and whose colour ramps up it, packed into the file.
W = 8
img = bpy.data.images.new("ramp", W, W, alpha=True)
img.pixels = [c for y in range(W) for x in range(W) for c in (y / (W - 1), 0.5, 1 - y / (W - 1), (x + 0.5) / W)]
img.pack()


def material(name):
    mat = bpy.data.materials.new(name)
    mat.use_nodes = True
    nt = mat.node_tree
    bsdf = nt.nodes["Principled BSDF"]
    return mat, nt, bsdf


def textured(name):
    mat, nt, bsdf = material(name)
    tex = nt.nodes.new("ShaderNodeTexImage")
    tex.image = img
    tex.interpolation = "Closest"
    nt.links.new(tex.outputs["Color"], bsdf.inputs["Base Color"])
    return mat, nt, bsdf, tex


def math(nt, op, a=None, b=None):
    n = nt.nodes.new("ShaderNodeMath")
    n.operation = op
    for i, v in enumerate((a, b)):
        if isinstance(v, bpy.types.NodeSocket):
            nt.links.new(v, n.inputs[i])
        elif v is not None:
            n.inputs[i].default_value = v
    return n


mats = []

# Alpha -> Round -> Alpha: a cutoff of 0.5.
mat, nt, bsdf, tex = textured("round")
nt.links.new(math(nt, "ROUND", tex.outputs["Alpha"]).outputs[0], bsdf.inputs["Alpha"])
mats.append(mat)

# Alpha -> (alpha < 0.3) -> 1 - x -> Alpha, with an emission the clip must not dim.
mat, nt, bsdf, tex = textured("less_than")
bsdf.inputs["Emission Color"].default_value = (1, 0.5, 0.25, 1)
bsdf.inputs["Emission Strength"].default_value = 1
lt = math(nt, "LESS_THAN", tex.outputs["Alpha"], 0.3)
nt.links.new(math(nt, "SUBTRACT", 1.0, lt.outputs[0]).outputs[0], bsdf.inputs["Alpha"])
mats.append(mat)

# 1 - (cutoff > alpha), the cutoff from a Value node.
mat, nt, bsdf, tex = textured("greater_value")
val = nt.nodes.new("ShaderNodeValue")
val.outputs[0].default_value = 0.65
gt = math(nt, "GREATER_THAN", val.outputs[0], tex.outputs["Alpha"])
nt.links.new(math(nt, "SUBTRACT", 1.0, gt.outputs[0]).outputs[0], bsdf.inputs["Alpha"])
mats.append(mat)

# The legacy alpha > 0.4, through a reroute.
mat, nt, bsdf, tex = textured("legacy_greater")
rr = nt.nodes.new("NodeReroute")
nt.links.new(math(nt, "GREATER_THAN", tex.outputs["Alpha"], 0.4).outputs[0], rr.inputs[0])
nt.links.new(rr.outputs[0], bsdf.inputs["Alpha"])
mats.append(mat)

# The legacy 0.2 < alpha.
mat, nt, bsdf, tex = textured("legacy_less")
nt.links.new(math(nt, "LESS_THAN", 0.2, tex.outputs["Alpha"]).outputs[0], bsdf.inputs["Alpha"])
mats.append(mat)

# Round inside a node group, its alpha from the group's input.
grp = bpy.data.node_groups.new("clip", "ShaderNodeTree")
grp.interface.new_socket("Alpha", in_out="INPUT", socket_type="NodeSocketFloat")
grp.interface.new_socket("Alpha", in_out="OUTPUT", socket_type="NodeSocketFloat")
gi, go = grp.nodes.new("NodeGroupInput"), grp.nodes.new("NodeGroupOutput")
grp.links.new(math(grp, "ROUND", gi.outputs[0]).outputs[0], go.inputs[0])
mat, nt, bsdf, tex = textured("group_round")
gn = nt.nodes.new("ShaderNodeGroup")
gn.node_tree = grp
nt.links.new(tex.outputs["Alpha"], gn.inputs[0])
nt.links.new(gn.outputs[0], bsdf.inputs["Alpha"])
mats.append(mat)

# A constant alpha rounded, which the exporter's inlined nodes fold: 0.3 to zero, cut out, and 0.7 to one, opaque.
for name, a in (("round_low", 0.3), ("round_high", 0.7)):
    mat, nt, bsdf = material(name)
    bsdf.inputs["Base Color"].default_value = (0.2, 0.6, 0.3, 1)
    nt.links.new(math(nt, "ROUND", a).outputs[0], bsdf.inputs["Alpha"])
    mats.append(mat)

# A texture's alpha with no clip blends.
mat, nt, bsdf, tex = textured("blended")
nt.links.new(tex.outputs["Alpha"], bsdf.inputs["Alpha"])
mats.append(mat)

# 0.9 - alpha is no clip.
mat, nt, bsdf, tex = textured("not_clip")
nt.links.new(math(nt, "SUBTRACT", 0.9, tex.outputs["Alpha"]).outputs[0], bsdf.inputs["Alpha"])
mats.append(mat)

# An alpha of zero throughout is cut out.
mat, nt, bsdf = material("zero")
bsdf.inputs["Alpha"].default_value = 0
mats.append(mat)

# An alpha of one is opaque.
mat, nt, bsdf = material("opaque")
mats.append(mat)

for i, mat in enumerate(mats):
    me = bpy.data.meshes.new(mat.name)
    x = 2.5 * i
    me.from_pydata([(x, 0, 0), (x + 2, 0, 0), (x + 2, 2, 0), (x, 2, 0)], [], [(0, 1, 2, 3)])
    me.uv_layers.new(name="UVMap")
    me.uv_layers[0].data.foreach_set("uv", [0, 0, 1, 0, 1, 1, 0, 1])
    me.materials.append(mat)
    ob = bpy.data.objects.new(mat.name, me)
    sc.collection.objects.link(ob)

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "alphaclip_b52.blend"), compress=True)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "alphaclip_b52.glb"), export_format="GLB")
