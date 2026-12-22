"""Golden values of the Wavelength node, which geometry nodes lack: a Cycles emission bake of a 16x16 float image whose pixel (i, j) shows wavelength 350.3 + (i + 16j) * 1.75 nm, from 350 to 797 nm so both ends of the visible range are crossed. The wavelength is computed from the floored pixel index, so it is exact whatever the bake's sub-pixel position."""

import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import bpy  # noqa: E402
from harness import N, Harness, b64, f32  # noqa: E402

h = Harness("wavelength")
SIZE = 16
wl = [f32(f32(350.3) + f32(k * 1.75)) for k in range(N)]
h.set_input("wavelength", "float", wl)

scene = bpy.context.scene
scene.render.engine = "CYCLES"
scene.cycles.device = "CPU"
scene.cycles.samples = 1
scene.render.bake.margin = 0
bpy.ops.mesh.primitive_plane_add(size=2)
plane = bpy.context.active_object
img = bpy.data.images.new("bake", SIZE, SIZE, float_buffer=True)
img.colorspace_settings.name = "Non-Color"
mat = bpy.data.materials.new("wl")
mat.use_nodes = True
nt = mat.node_tree
nt.nodes.clear()
out = nt.nodes.new("ShaderNodeOutputMaterial")
emit = nt.nodes.new("ShaderNodeEmission")
wave = nt.nodes.new("ShaderNodeWavelength")
tex = nt.nodes.new("ShaderNodeTexCoord")
sep = nt.nodes.new("ShaderNodeSeparateXYZ")
nt.links.new(tex.outputs["UV"], sep.inputs[0])


def math(op, a, b):
    n = nt.nodes.new("ShaderNodeMath")
    n.operation = op
    for sock, v in zip(n.inputs, (a, b)):
        if isinstance(v, float):
            sock.default_value = v
        else:
            nt.links.new(v, sock)
    return n.outputs[0]


i = math("FLOOR", math("MULTIPLY", sep.outputs["X"], float(SIZE)), 0.0)
j = math("FLOOR", math("MULTIPLY", sep.outputs["Y"], float(SIZE)), 0.0)
k = math("ADD", i, math("MULTIPLY", j, float(SIZE)))
nt.links.new(math("ADD", math("MULTIPLY", k, 1.75), 350.3), wave.inputs[0])
nt.links.new(wave.outputs[0], emit.inputs["Color"])
emit.inputs["Strength"].default_value = 1.0
nt.links.new(emit.outputs[0], out.inputs["Surface"])
img_node = nt.nodes.new("ShaderNodeTexImage")
img_node.image = img
nt.nodes.active = img_node
plane.data.materials.append(mat)
bpy.ops.object.select_all(action="DESELECT")
plane.select_set(True)
bpy.context.view_layer.objects.active = plane
bpy.ops.object.bake(type="EMIT")
px = list(img.pixels)
color = []
for kk in range(N):
    color += px[4 * kk:4 * kk + 3]
h.case("wavelength", {}, {"color": color})
h.write()
