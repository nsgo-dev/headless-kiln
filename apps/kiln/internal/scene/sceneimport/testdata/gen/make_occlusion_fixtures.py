# Builds testdata/occlusion_b52.blend, quads whose materials feed the Occlusion input of the glTF Material Output group: packed, the red of an image whose green and blue are the roughness and metalness; apart, an image of its own at a strength of 0.6, the factor of a Mix with white; reversed, the same with the Mix's inputs the other way round in a group named glTF Settings, as older files call it; green, the green of an image, which has to move to the red; and muted, whose group is muted; and occlusion_b52.glb, Blender's glTF export of it, so the occlusion kiln writes can be held to the exporter's. A sixth, flat, has an occlusion of 0.5 all over, which glTF cannot hold:
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_occlusion_fixtures.py -- <testdata dir>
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


def image(name, fn, colorspace="Non-Color"):
    img = bpy.data.images.new(name, 16, 16)
    img.colorspace_settings.name = colorspace
    img.pixels = [v for y in range(16) for x in range(16) for v in (*fn(x / 15, y / 15), 1)]
    img.pack()
    return img


ORM = image("orm", lambda x, y: (0.3 + 0.7 * x, 0.4 + 0.4 * y, 1 if x > 0.5 else 0))
AO = image("ao", lambda x, y: (0.2 + 0.8 * y,) * 3)
DETAIL = image("detail", lambda x, y: (1, 0.1 + 0.8 * x, 0))


def output_group(name):
    g = bpy.data.node_groups.new(name, "ShaderNodeTree")
    g.interface.new_socket("Occlusion", in_out="INPUT", socket_type="NodeSocketFloat")
    g.nodes.new("NodeGroupInput")
    return g


OUTPUT, SETTINGS = output_group("glTF Material Output"), output_group("glTF Settings")
quads = 0


def material(name, group=OUTPUT):
    global quads
    mat = bpy.data.materials.new(name)
    mat.use_nodes = True
    bpy.ops.mesh.primitive_plane_add(size=1, location=(2 * quads, 0, 0))
    quads += 1
    ob = bpy.context.object
    ob.name = ob.data.name = name
    ob.data.materials.append(mat)
    nt = mat.node_tree
    g = nt.nodes.new("ShaderNodeGroup")
    g.node_tree = group
    return nt, nt.nodes["Principled BSDF"], g


def texture(nt, img):
    n = nt.nodes.new("ShaderNodeTexImage")
    n.image = img
    return n.outputs[0]


def separate(nt, img):
    n = nt.nodes.new("ShaderNodeSeparateColor")
    nt.links.new(texture(nt, img), n.inputs[0])
    return n.outputs


def mix(nt, factor, white):
    """A Mix of colours whose input white (6 or 7) is white; returns its other input and its output."""
    n = nt.nodes.new("ShaderNodeMix")
    n.data_type = "RGBA"
    n.inputs[0].default_value = factor
    n.inputs[white].default_value = (1, 1, 1, 1)
    return n.inputs[13 - white], n.outputs[2]


nt, bsdf, out = material("packed")
rgb = separate(nt, ORM)
nt.links.new(rgb[0], out.inputs[0])
nt.links.new(rgb[1], bsdf.inputs["Roughness"])
nt.links.new(rgb[2], bsdf.inputs["Metallic"])

nt, bsdf, out = material("apart")
a, o = mix(nt, 0.6, 6)
nt.links.new(texture(nt, AO), a)
nt.links.new(o, out.inputs[0])

nt, bsdf, out = material("reversed", SETTINGS)
a, o = mix(nt, 0.3, 7)
nt.links.new(texture(nt, AO), a)
nt.links.new(o, out.inputs[0])

nt, bsdf, out = material("green")
nt.links.new(separate(nt, DETAIL)[1], out.inputs[0])

nt, bsdf, out = material("muted")
nt.links.new(texture(nt, AO), out.inputs[0])
out.mute = True

nt, bsdf, out = material("flat")
n = nt.nodes.new("ShaderNodeValue")
n.outputs[0].default_value = 0.5
nt.links.new(n.outputs[0], out.inputs[0])

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "occlusion_b52.blend"), compress=True)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "occlusion_b52.glb"), export_format="GLB")
