# Builds testdata/lineart_<suffix>.blend, a scene of a few meshes (a cube, a low UV sphere behind it, a cylinder through the cube, a two-material box, a ground plane with marked edges and a loose wire, the cylinder in a collection with an intersection mask and the box's top faces with a material mask bit) seen by a perspective camera, a point lamp and a sun, and one Grease Pencil object per Line Art setting, and lineart_<suffix>.json, the strokes Blender's Line Art makes for each object at frame 1, so blendgpmod's Line Art can be held to Blender's.
#
#   timeout 300 Blender -b --factory-startup --python make_lineart_fixture.py -- <testdata dir> <suffix> [occlusion]
#
# With occlusion it builds lineart_occlusion_<suffix> instead, the same scene with the sphere's material and the box's red faces hiding nothing, the box's blue faces hiding by two levels and the cylinder's by three.
import bpy
import bmesh
import json
import math
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]
OCCLUSION = args[2:] == ["occlusion"]
NAME = "lineart_occlusion" if OCCLUSION else "lineart"

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
scene.render.resolution_x, scene.render.resolution_y = 640, 360
cam = bpy.data.objects.new("Camera", bpy.data.cameras.new("Camera"))
scene.collection.objects.link(cam)
scene.camera = cam
# Off-grid positions keep the camera out of the planes that bisect the meshes\' edges, where whether an edge is a contour is a tie.
cam.location = (6.13, -7.71, 4.87)
cam.rotation_euler = (math.radians(62.3), 0, math.radians(37.9))
ortho = bpy.data.objects.new("Ortho", bpy.data.cameras.new("Ortho"))
ortho.data.type = "ORTHO"
ortho.data.ortho_scale = 9
scene.collection.objects.link(ortho)
ortho.location = (-7.07, -6.11, 6.23)
ortho.rotation_euler = (math.radians(55.4), 0, math.radians(-49.3))

src = bpy.data.collections.new("Source")
scene.collection.children.link(src)


def add(op, name, **kw):
    op(**kw)
    o = bpy.context.active_object
    o.name = name
    for c in o.users_collection:
        c.objects.unlink(o)
    src.objects.link(o)
    return o


def material(name, color):
    m = bpy.data.materials.new(name)
    m.diffuse_color = color
    return m


add(bpy.ops.mesh.primitive_cube_add, "Cube", size=2, location=(0, 0, 1))
add(bpy.ops.mesh.primitive_uv_sphere_add, "Sphere", segments=16, ring_count=8, radius=1, location=(-1.2, 1.8, 1))
cyl = add(bpy.ops.mesh.primitive_cylinder_add, "Cylinder", vertices=12, radius=0.5, depth=3, location=(0.8, 0, 1), rotation=(0, math.radians(90), 0))
# The cylinder's own collection gives the lines where it crosses other meshes an intersection mask bit.
masked = bpy.data.collections.new("Masked")
src.children.link(masked)
src.objects.unlink(cyl)
masked.objects.link(cyl)
masked.lineart_use_intersection_mask = True
masked.lineart_intersection_mask[0] = True
box = add(bpy.ops.mesh.primitive_cube_add, "Box", size=1, location=(2.2, 2.0, 0.5), rotation=(0, 0, math.radians(20)))
box.data.materials.append(material("Red", (0.8, 0.1, 0.1, 1)))
box.data.materials.append(material("Blue", (0.1, 0.1, 0.8, 1)))
# Red sets a material mask bit, which the lines on its faces and behind them take on.
box.data.materials["Red"].lineart.use_material_mask = True
box.data.materials["Red"].lineart.use_material_mask_bits[0] = True
for i, p in enumerate(box.data.polygons):
    p.material_index = 1 if p.normal.z > 0.5 or p.normal.x > 0.5 else 0
ground = add(bpy.ops.mesh.primitive_grid_add, "Ground", x_subdivisions=4, y_subdivisions=4, size=7, location=(0, 0, 0))
bm = bmesh.new()
bm.from_mesh(ground.data)
bm.edges.ensure_lookup_table()
for e in bm.edges:
    a, b = e.verts[0].co, e.verts[1].co
    e.select = abs(a.x - b.x) < 1e-6 and abs(a.x - 0.0) < 1e-6
bm.to_mesh(ground.data)
bm.free()
# Blender 4.x and later keep freestyle edge marks as the edge attribute freestyle_edge.
mark = ground.data.attributes.new("freestyle_edge", "BOOLEAN", "EDGE")
for e in ground.data.edges:
    mark.data[e.index].value = e.select
wire = bpy.data.meshes.new("Wire")
wire.from_pydata([(-2.5, -1.5, 0.3), (-2.0, -2.0, 1.6), (-1.2, -2.6, 0.8)], [(0, 1), (1, 2)], [])
wo = bpy.data.objects.new("Wire", wire)
src.objects.link(wo)

if OCCLUSION:
    for o, name, levels in ((bpy.data.objects["Sphere"], "Glass", 0), (cyl, "Thick", 3)):
        o.data.materials.append(material(name, (0.5, 0.5, 0.5, 1)))
        o.data.materials[name].lineart.mat_occlusion = levels
    box.data.materials["Red"].lineart.mat_occlusion = 0
    box.data.materials["Blue"].lineart.mat_occlusion = 2

lamp = bpy.data.objects.new("Lamp", bpy.data.lights.new("Lamp", "POINT"))
lamp.location = (1.7, -3.1, 3.9)
scene.collection.objects.link(lamp)
sun = bpy.data.objects.new("Sun", bpy.data.lights.new("Sun", "SUN"))
sun.rotation_euler = (math.radians(40), 0, math.radians(30))
scene.collection.objects.link(sun)

ink = bpy.data.materials.new("Ink")
bpy.data.materials.create_gpencil_data(ink)
paper = bpy.data.materials.new("Paper")
bpy.data.materials.create_gpencil_data(paper)
ink.grease_pencil.show_stroke = True
paper.grease_pencil.show_stroke = True
OBJECTS = []


def lineart(name, **props):
    gp = bpy.data.grease_pencils.new(name)
    gp.layers.new("Lines")
    if name == "Styled":
        gp.materials.append(paper)
    gp.materials.append(ink)
    ob = bpy.data.objects.new(name, gp)
    scene.collection.objects.link(ob)
    m = ob.modifiers.new("Line Art", "LINEART")
    m.source_type = "COLLECTION"
    m.source_collection = src
    m.target_layer = "Lines"
    m.target_material = ink
    for k, v in props.items():
        if k in ("source_object", "source_camera", "light_contour_object"):
            v = bpy.data.objects[v]
        if k in ("use_material_mask_bits", "use_intersection_mask"):
            for i in range(8):
                getattr(m, k)[i] = bool(v >> i & 1)
            continue
        setattr(m, k, v)
    OBJECTS.append(ob)


ONLY = dict(use_contour=False, use_crease=False, use_material=False, use_edge_mark=False, use_intersection=False, use_loose=False)
lineart("Default")
lineart("Contour", **{**ONLY, "use_contour": True})
lineart("Crease", **{**ONLY, "use_crease": True})
lineart("CreaseWide", **{**ONLY, "use_crease": True, "crease_threshold": math.radians(100)})
lineart("Material", **{**ONLY, "use_material": True})
lineart("EdgeMark", **{**ONLY, "use_edge_mark": True})
lineart("Loose", **{**ONLY, "use_loose": True})
lineart("Intersection", **{**ONLY, "use_intersection": True})
lineart("Hidden", use_multiple_levels=True, level_start=0, level_end=3)
lineart("OnlyHidden", use_multiple_levels=True, level_start=1, level_end=2)
lineart("Object", source_type="OBJECT", source_object="Cube")
lineart("Scene", source_type="SCENE")
lineart("OrthoCamera", use_custom_camera=True, source_camera="Ortho")
lineart("Styled", radius=0.01, opacity=0.6, stroke_depth_offset=0.2)
lineart("LightPoint", **{**ONLY, "use_light_contour": True, "light_contour_object": "Lamp"})
lineart("LightSun", **{**ONLY, "use_light_contour": True, "light_contour_object": "Sun"})
lineart("IntersectionMask", **{**ONLY, "use_intersection": True, "use_intersection_mask": 3})
lineart("IntersectionNone", **{**ONLY, "use_intersection": True, "use_intersection_mask": 2})
lineart("IntersectionMatch", **{**ONLY, "use_intersection": True, "use_intersection_mask": 0, "use_intersection_match": True})
lineart("MaterialMask", use_material_mask=True, use_material_mask_bits=1)
lineart("MaterialMaskNone", use_material_mask=True, use_material_mask_match=True, use_material_mask_bits=0)
lineart("MaterialMaskBehind", use_material_mask=True, use_material_mask_bits=1, use_multiple_levels=True, level_start=1, level_end=1)

golden = {"blender": bpy.app.version_string, "objects": {}}
scene.frame_set(1)
dg = bpy.context.evaluated_depsgraph_get()
for ob in OBJECTS:
    ev = ob.evaluated_get(dg).data
    strokes = []
    fr = ev.layers[0].current_frame()
    if fr:
        for s in fr.drawing.strokes:
            strokes.append({"cyclic": s.cyclic, "material": s.material_index, "points": [[round(x, 5) for x in (*p.position, p.radius, p.opacity)] for p in s.points]})
    golden["objects"][ob.name] = strokes

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, f"{NAME}_{SUFFIX}.blend"), compress=True)
with open(os.path.join(OUT, f"{NAME}_{SUFFIX}.json"), "w") as f:
    f.write('{"blender": %s, "objects": {\n' % json.dumps(golden["blender"]))
    f.write(",\n".join("%s: %s" % (json.dumps(k), json.dumps(v, separators=(",", ":"))) for k, v in golden["objects"].items()))
    f.write("\n}}\n")
