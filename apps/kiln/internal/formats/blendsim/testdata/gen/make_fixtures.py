# Builds the baked simulation fixtures under testdata/ with the Blender that runs it, so they can be made again:
#
#   timeout 300 Blender -b --factory-startup --python make_fixtures.py -- <testdata dir> <suffix> [only=<scene>,...]
#
# <suffix> names the Blender the files come from (b52), and only= remakes just the scenes it names (cloth, clothdisk, soft, fluid). Each scene is baked, saved on frame 12 (the fluid scene on frame 3) and written with <name>_<suffix>.json beside it: the evaluated mesh's vertices in object space at the frames FRAMES lists (the fluid scene's at frames 0 to 6), as Blender shows them, and whether its faces are shaded smooth. The fluid scene keeps only its liquid mesh caches, in fluid_<suffix>_<domain>/mesh.
import bpy
import json
import math
import os
import shutil
import sys

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = os.path.abspath(args[0]), args[1]
ONLY = [s for a in args[2:] if a.startswith("only=") for s in a[5:].split(",")]
FRAMES = [0, 1, 5, 12, 16, 20]


def reset():
    bpy.ops.wm.read_factory_settings(use_empty=True)
    bpy.context.preferences.filepaths.save_version = 0
    sc = bpy.context.scene
    sc.frame_start, sc.frame_end = 1, 16
    return sc


def bake(pc):
    with bpy.context.temp_override(point_cache=pc):
        bpy.ops.ptcache.bake(bake=True)
    assert pc.is_baked, pc.info


def save(name, objects, frames=FRAMES, saved=12):
    path = os.path.join(OUT, f"{name}_{SUFFIX}.blend")
    sc = bpy.context.scene
    out = {}
    for f in frames:
        sc.frame_set(f)
        dg = bpy.context.evaluated_depsgraph_get()
        out[str(f)] = {}
        for ob in objects:
            me = ob.evaluated_get(dg).to_mesh()
            out[str(f)][ob.name] = [[round(c, 7) for c in v.co] for v in me.vertices]
            out[str(f)][ob.name + ".smooth"] = [p.use_smooth for p in me.polygons]
    sc.frame_set(saved)
    bpy.ops.wm.save_as_mainfile(filepath=path)
    with open(path[:-6] + ".json", "w") as fp:
        json.dump(out, fp)


def cloth_object():
    # A pinned 5x5 sheet turned and scaled, so the cache's world positions must be taken back to object space.
    bpy.ops.mesh.primitive_grid_add(x_subdivisions=4, y_subdivisions=4, size=1, location=(0.5, -0.25, 1), rotation=(0, 0, math.radians(30)), scale=(1.5, 1.5, 1.5))
    ob = bpy.context.object
    ob.name = "Sheet"
    vg = ob.vertex_groups.new(name="pin")
    vg.add([0, 4], 1.0, "REPLACE")
    md = ob.modifiers.new("Cloth", "CLOTH")
    md.settings.vertex_group_mass = "pin"
    md.point_cache.frame_start, md.point_cache.frame_end = 1, 16
    return ob, md.point_cache


def scene_cloth():
    reset()
    ob, pc = cloth_object()
    bake(pc)
    save("cloth", [ob])


def scene_clothdisk():
    reset()
    name = f"clothdisk_{SUFFIX}"
    shutil.rmtree(os.path.join(OUT, "blendcache_" + name), ignore_errors=True)
    # A disk cache is written beside the saved file, so the file is saved before the bake.
    bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, name + ".blend"))
    ob, pc = cloth_object()
    pc.use_disk_cache = True
    bake(pc)
    save("clothdisk", [ob])


def scene_soft():
    reset()
    bpy.ops.mesh.primitive_cube_add(size=1, location=(0, 0, 2), rotation=(math.radians(20), 0, 0))
    ob = bpy.context.object
    ob.name = "Jelly"
    md = ob.modifiers.new("Softbody", "SOFT_BODY")
    ob.soft_body.use_goal = False
    md.point_cache.frame_start, md.point_cache.frame_end = 1, 16
    bpy.ops.mesh.primitive_plane_add(size=4)
    ground = bpy.context.object
    ground.modifiers.new("Collision", "COLLISION")
    bake(md.point_cache)
    save("soft", [ob])


def scene_fluid():
    reset()
    path = os.path.join(OUT, f"fluid_{SUFFIX}.blend")
    bpy.ops.wm.save_as_mainfile(filepath=path)
    domains = []
    # Tank is turned, scaled unevenly and its mesh moved off its origin, which places the liquid mesh; Pool caches its mesh as OBJ and is shaded flat.
    for name, loc, rot, scale, shift, fmt, smooth in [
        ("Tank", (1, 2, 3), (0, 0, math.radians(20)), (1.5, 1, 0.75), 0.3, "BOBJECT", True),
        ("Pool", (6, 0, 0), (0, 0, 0), (1, 1, 1), 0, "OBJECT", False),
    ]:
        bpy.ops.mesh.primitive_cube_add(size=2, location=loc, rotation=rot, scale=scale)
        dom = bpy.context.object
        dom.name = name
        for v in dom.data.vertices:
            v.co.x += shift
        for p in dom.data.polygons:
            p.use_smooth = smooth
        md = dom.modifiers.new("Fluid", "FLUID")
        md.fluid_type = "DOMAIN"
        ds = md.domain_settings
        ds.domain_type = "LIQUID"
        ds.resolution_max = 12
        ds.use_mesh = True
        ds.cache_mesh_format = fmt
        ds.cache_type = "ALL"
        ds.cache_frame_start, ds.cache_frame_end = 2, 5
        cache = f"fluid_{SUFFIX}_{name.lower()}"
        shutil.rmtree(os.path.join(OUT, cache), ignore_errors=True)
        ds.cache_directory = "//" + cache
        bpy.ops.mesh.primitive_uv_sphere_add(radius=0.4, location=dom.matrix_world @ dom.data.vertices[0].co.lerp(dom.data.vertices[7].co, 0.5))
        flow = bpy.context.object
        flow.name = name + "Water"
        fm = flow.modifiers.new("Fluid", "FLUID")
        fm.fluid_type = "FLOW"
        fm.flow_settings.flow_type = "LIQUID"
        fm.flow_settings.flow_behavior = "GEOMETRY"
        flow.hide_render = True
        with bpy.context.temp_override(active_object=dom, object=dom):
            bpy.ops.fluid.bake_all()
        for sub in ("config", "data", "guiding", "noise", "particles"):
            shutil.rmtree(os.path.join(OUT, cache, sub), ignore_errors=True)
        domains.append(dom)
    save("fluid", domains, frames=range(0, 7), saved=3)


for name, fn in [("cloth", scene_cloth), ("clothdisk", scene_clothdisk), ("soft", scene_soft), ("fluid", scene_fluid)]:
    if not ONLY or name in ONLY:
        fn()
