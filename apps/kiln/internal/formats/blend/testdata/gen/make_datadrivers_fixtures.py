# Builds testdata/deform/datadrivers_<suffix>.blend, saved with other values than its drivers give, lights, a camera and a material whose data drivers read an empty, Knob, at x 0.5, y 2 and z 3: a point light's power and colour, a spot's size and blend, a camera's focal length and clip range, and a Principled BSDF's base colour, metallic, roughness and emission strength, by scripted expressions, sums, averages and minimums; and datadrivers_<suffix>.glb, Blender's glTF export of it, whose lights, camera and material kiln's are compared with.
#
#   timeout 120 Blender -b --factory-startup --python make_datadrivers_fixtures.py -- <testdata dir>/deform <suffix>
import bpy
import os
import sys

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene

knob = bpy.data.objects.new("Knob", None)
scene.collection.objects.link(knob)
knob.location = (0.5, 2, 3)


def drive(owner, path, expr=None, kind="SCRIPTED", axes=("X",), index=-1):
    fc = owner.driver_add(path, index) if index >= 0 else owner.driver_add(path)
    d = fc.driver
    d.type = kind
    for i, axis in enumerate(axes):
        v = d.variables.new()
        v.name = "v%d" % i
        v.type = "TRANSFORMS"
        v.targets[0].id = knob
        v.targets[0].transform_type = "LOC_" + axis
    if expr:
        d.expression = expr
    return fc


def obj(name, data, loc):
    ob = bpy.data.objects.new(name, data)
    scene.collection.objects.link(ob)
    ob.location = loc
    return ob


lamp = bpy.data.lights.new("Lamp", "POINT")
drive(lamp, "energy", "v0 * 100 + 50")
drive(lamp, "color", "v0", index=0)
drive(lamp, "color", kind="AVERAGE", axes=("X", "Y"), index=1)
obj("Lamp", lamp, (0, 0, 2))
spot = bpy.data.lights.new("Spot", "SPOT")
drive(spot, "spot_size", "v0 * 2")
drive(spot, "spot_blend", kind="MIN", axes=("X", "Y"))
obj("Spot", spot, (2, 0, 2))
cam = bpy.data.cameras.new("Cam")
drive(cam, "lens", kind="SUM", axes=("Y", "Z"))
drive(cam, "clip_start", "v0 / 5")
drive(cam, "clip_end", "v0 * 20")
scene.camera = obj("Cam", cam, (0, -6, 1))
bpy.ops.mesh.primitive_cube_add(size=1)
mat = bpy.data.materials.new("Mat")
mat.use_nodes = True
bpy.context.object.data.materials.append(mat)
p = mat.node_tree.nodes["Principled BSDF"]
p.inputs["Emission Color"].default_value = (1, 0.5, 0.25, 1)
nt = mat.node_tree
drive(nt, 'nodes["Principled BSDF"].inputs[0].default_value', "v0 * 0.5", index=2)
drive(nt, 'nodes["Principled BSDF"].inputs[1].default_value', "v0")
drive(nt, 'nodes["Principled BSDF"].inputs[2].default_value', "v0 / 10", axes=("Y",))
drive(nt, 'nodes["Principled BSDF"].inputs[29].default_value', "v0 + v1", axes=("X", "Y"))

# The saved values are not the driven ones, so only evaluating the drivers gives Blender's export.
lamp.energy, lamp.color, spot.spot_size, spot.spot_blend = 1, (1, 1, 1), 0.3, 0.9
cam.lens, cam.clip_start, cam.clip_end = 50, 1, 2
p.inputs[0].default_value = (0.8, 0.8, 0.8, 1)
p.inputs[1].default_value, p.inputs[2].default_value, p.inputs[29].default_value = 0, 0.9, 0
os.makedirs(OUT, exist_ok=True)
bpy.data.libraries.write(os.path.join(OUT, "datadrivers_%s.blend" % SUFFIX), {scene}, path_remap="NONE", compress=False)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "datadrivers_%s.glb" % SUFFIX), export_format="GLB", export_cameras=True, export_lights=True, export_animations=False)
