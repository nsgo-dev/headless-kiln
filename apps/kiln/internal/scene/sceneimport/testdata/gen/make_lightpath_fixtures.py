# Builds testdata/lightpath_b52.blend, quads whose materials read the Light Path, Camera Data, Raycast and Script nodes, and a grid whose Vertex Weight Edit modifier masks by a legacy texture that uses texture nodes, and lightpath_b52.json, the emission Cycles bakes for the Light Path material, so kiln's reading of the node can be held to Blender's:
#
#   timeout 300 Blender -b --factory-startup --disable-autoexec --python make_lightpath_fixtures.py -- <testdata dir>
import bpy
import json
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
sc.render.engine = "CYCLES"
sc.cycles.samples = 1
sc.cycles.device = "CPU"


def quad(name, x):
    me = bpy.data.meshes.new(name)
    me.from_pydata([(x, 0, 0), (x + 1, 0, 0), (x + 1, 1, 0), (x, 1, 0)], [], [(0, 1, 2, 3)])
    me.uv_layers.new(name="UVMap").data.foreach_set("uv", [0, 0, 1, 0, 1, 1, 0, 1])
    mat = bpy.data.materials.new(name)
    mat.use_nodes = True
    me.materials.append(mat)
    ob = bpy.data.objects.new(name, me)
    sc.collection.objects.link(ob)
    return ob, mat.node_tree


# Light Path: an emission of Is Camera Ray in red, half the Ray Length in green and Is Shadow Ray plus the Ray Depth in blue.
ob, nt = quad("light_path", 0)
for n in list(nt.nodes):
    if n.type != "OUTPUT_MATERIAL":
        nt.nodes.remove(n)
lp, em, comb = nt.nodes.new("ShaderNodeLightPath"), nt.nodes.new("ShaderNodeEmission"), nt.nodes.new("ShaderNodeCombineColor")
half, add = nt.nodes.new("ShaderNodeMath"), nt.nodes.new("ShaderNodeMath")
half.operation, half.inputs[1].default_value = "MULTIPLY", 0.5
nt.links.new(lp.outputs["Ray Length"], half.inputs[0])
nt.links.new(lp.outputs["Is Shadow Ray"], add.inputs[0])
nt.links.new(lp.outputs["Ray Depth"], add.inputs[1])
nt.links.new(lp.outputs["Is Camera Ray"], comb.inputs[0])
nt.links.new(half.outputs[0], comb.inputs[1])
nt.links.new(add.outputs[0], comb.inputs[2])
nt.links.new(comb.outputs[0], em.inputs["Color"])
nt.links.new(em.outputs[0], nt.nodes["Material Output"].inputs["Surface"])
img = bpy.data.images.new("bake", 4, 4, float_buffer=True)
tex = nt.nodes.new("ShaderNodeTexImage")
tex.image = img
nt.nodes.active = tex
bpy.context.view_layer.objects.active = ob
ob.select_set(True)
bpy.ops.object.bake(type="EMIT")
baked = [round(v, 6) for v in img.pixels[0:3]]
nt.nodes.remove(tex)
bpy.data.images.remove(img)
ob.select_set(False)

# Camera Data, Raycast and Script into the roughness, each named.
# The Script node runs an internal OSL script, whose output socket Blender makes when the script is set.
sc.cycles.shading_system = True
osl = bpy.data.texts.new("probe.osl")
osl.write("shader probe(output float Fac = 0.5) {}\n")
for i, (kind, out) in enumerate((("ShaderNodeCameraData", "View Distance"), ("ShaderNodeRaycast", "Hit Distance"), ("ShaderNodeScript", "Fac"))):
    ob, nt = quad(kind.removeprefix("ShaderNode").lower(), 2 + i * 2)
    n = nt.nodes.new(kind)
    n.name = "probe " + kind.removeprefix("ShaderNode")
    if kind == "ShaderNodeScript":
        n.mode, n.script = "INTERNAL", osl
    nt.links.new(n.outputs[out], nt.nodes["Principled BSDF"].inputs["Roughness"])

# A grid whose Vertex Weight Edit modifier masks by a Clouds texture that uses texture nodes.
bpy.ops.mesh.primitive_grid_add(x_subdivisions=4, y_subdivisions=4, location=(0, -3, 0))
grid = bpy.context.object
grid.name = "weights"
vg = grid.vertex_groups.new(name="g")
vg.add(range(len(grid.data.vertices)), 0.0, "REPLACE")
tex = bpy.data.textures.new("noded", "CLOUDS")
tex.use_nodes = True
md = grid.modifiers.new("edit", "VERTEX_WEIGHT_EDIT")
md.vertex_group, md.mask_texture, md.falloff_type, md.invert_falloff = "g", tex, "LINEAR", True

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "lightpath_b52.blend"), compress=True)
with open(os.path.join(OUT, "lightpath_b52.json"), "w") as f:
    json.dump({"blender": bpy.app.version_string, "light_path_emission": baked}, f)
