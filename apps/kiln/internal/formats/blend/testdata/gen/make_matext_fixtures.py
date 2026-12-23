# Builds testdata/deform/actions/matext_<suffix>.blend, a cube whose material's Principled BSDF has its transmission weight, coat weight and roughness, and sheen weight, tint and roughness keyed, which glTF carries in the KHR_materials_transmission, KHR_materials_clearcoat and KHR_materials_sheen extensions, and matext_<suffix>.glb, Blender's glTF export of it with its animation pointers (export_pointer_animation), which kiln's KHR_animation_pointer channels are compared with.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_matext_fixtures.py -- <testdata dir>/deform/actions <suffix>
import bpy
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import blendscrub  # noqa: E402

blendscrub.install()

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
scene.render.fps = 24
scene.frame_start, scene.frame_end = 1, 12

bpy.ops.mesh.primitive_cube_add(size=1, location=(0, 0, 0))
bpy.context.object.name = "Coated"
mat = bpy.data.materials.new("Ext")
mat.use_nodes = True
bpy.context.object.data.materials.append(mat)
p = mat.node_tree.nodes["Principled BSDF"]
p.inputs["Base Color"].default_value = (0.8, 0.3, 0.2, 1)
for frame, vals in {1: {"Transmission Weight": 0.1, "Coat Weight": 0.2, "Coat Roughness": 0.1, "Sheen Weight": 0.3, "Sheen Tint": (1, 0.5, 0.2, 1), "Sheen Roughness": 0.2},
                    12: {"Transmission Weight": 0.8, "Coat Weight": 0.9, "Coat Roughness": 0.6, "Sheen Weight": 1.0, "Sheen Tint": (0.2, 0.6, 1, 1), "Sheen Roughness": 0.7}}.items():
    for name, v in vals.items():
        p.inputs[name].default_value = v
        p.inputs[name].keyframe_insert("default_value", frame=frame)
act = mat.node_tree.animation_data.action
act.name = "ExtAction"
for fc in act.layers[0].strips[0].channelbag(act.slots[0]).fcurves:
    for k in fc.keyframe_points:
        k.interpolation = "LINEAR"

scene.frame_set(1)
os.makedirs(OUT, exist_ok=True)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "matext_%s.glb" % SUFFIX), export_format="GLB", export_animations=True, export_pointer_animation=True, export_animation_mode="SCENE", export_force_sampling=True, export_optimize_animation_size=False)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "matext_%s.blend" % SUFFIX), compress=True, relative_remap=False)
