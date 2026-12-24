# Builds the baked simulation fixtures under testdata/ with the Blender that runs it, so they can be made again:
#
#   timeout 300 Blender -b --factory-startup --python make_fixtures.py -- <testdata dir> <suffix> [only=<scene>,...]
#
# <suffix> names the Blender the files come from (b52), and only= remakes just the scenes it names (cloth, clothdisk, soft, fluid, rigid, joints, fields, blowup). Each scene is baked, saved on frame 12 (the fluid scene on frame 3) and written with <name>_<suffix>.json beside it: the evaluated mesh's vertices in object space at the frames FRAMES lists (the fluid scene's at frames 0 to 6), as Blender shows them, and whether its faces are shaded smooth. The fluid scene keeps only its liquid mesh caches, in fluid_<suffix>_<domain>/mesh. The rigid scene, a baked pile, writes instead each body's world matrix, row by row, at the frames FRAMES lists; the joints scene, bodies of every shape joined by constraints of every kind and not baked, writes no .json. The fields scene, force fields of every type beside a soft body, a rigid body world and an unbaked liquid domain with its flows and effectors, writes each field's settings and world matrix. The blowup scene, two bodies held by constraints of every kind and pushed by fields until Bullet gives them positions that are not numbers, bakes 100 frames in memory and writes each body's world matrix at frames 1, 2, 5, 12, 40 and the last frame before the first body blows up, under frames, and the first frame each body is not a number, under blowup.
import bpy
import json
import math
import os
import shutil
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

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


def rigid_body(ob, **settings):
    bpy.context.view_layer.objects.active = ob
    ob.select_set(True)
    bpy.ops.rigidbody.object_add()
    for k, v in settings.items():
        setattr(ob.rigid_body, k, v)
    return ob


def scene_rigid():
    reset()
    sc = bpy.context.scene
    bpy.ops.mesh.primitive_plane_add(size=6)
    ground = bpy.context.object
    ground.name = "Ground"
    rigid_body(ground, type="PASSIVE")
    bodies = []
    # A pile of bodies of different shapes, turned and one scaled unevenly, falling onto the ground and each other.
    for name, add, loc, rot, scale, shape in [
        ("Crate", bpy.ops.mesh.primitive_cube_add, (0, 0, 0.7), (0.3, 0.1, 0.2), (0.6, 0.5, 0.4), "BOX"),
        ("Ball", bpy.ops.mesh.primitive_uv_sphere_add, (0.1, 0.05, 1.8), (0, 0, 0), (0.35, 0.35, 0.35), "SPHERE"),
        ("Can", bpy.ops.mesh.primitive_cylinder_add, (-0.1, 0.1, 2.8), (0.5, 0.2, 0), (0.3, 0.3, 0.4), "CYLINDER"),
        ("Rock", bpy.ops.mesh.primitive_ico_sphere_add, (0.2, -0.1, 3.8), (0.1, 0.7, 0.3), (0.4, 0.35, 0.38), "CONVEX_HULL"),
    ]:
        add(location=loc, rotation=rot)
        ob = bpy.context.object
        ob.name = name
        ob.scale = scale
        bodies.append(rigid_body(ob, collision_shape=shape))
    pc = sc.rigidbody_world.point_cache
    pc.frame_start, pc.frame_end = 1, 16
    bpy.ops.ptcache.bake_all(bake=True)
    assert pc.is_baked, pc.info
    out = {}
    for f in FRAMES:
        sc.frame_set(f)
        out[str(f)] = {ob.name: [v for row in ob.matrix_world for v in row] for ob in bodies + [ground]}
    sc.frame_set(12)
    path = os.path.join(OUT, f"rigid_{SUFFIX}.blend")
    bpy.ops.wm.save_as_mainfile(filepath=path)
    with open(path[:-6] + ".json", "w") as fp:
        json.dump(out, fp)


def scene_joints():
    reset()
    sc = bpy.context.scene
    bpy.ops.mesh.primitive_plane_add(size=10)
    rigid_body(bpy.context.object, type="PASSIVE").name = "Ground"
    shapes = ["BOX", "SPHERE", "CAPSULE", "CYLINDER", "CONE", "CONVEX_HULL", "MESH", "COMPOUND"]
    for i, shape in enumerate(shapes):
        bpy.ops.mesh.primitive_cube_add(size=0.5, location=(1.5 * i, 0, 1), rotation=(0, 0, 0.2 * i))
        ob = bpy.context.object
        ob.name = shape.title().replace("_", "")
        ob.scale = (1, 1.5, 0.75)
        rigid_body(ob, collision_shape=shape, mass=1 + i, friction=0.7, restitution=0.3, linear_damping=0.2, angular_damping=0.3)
    sc.objects["Box"].rigid_body.use_deactivation = True
    sc.objects["Sphere"].rigid_body.use_margin = True
    sc.objects["Sphere"].rigid_body.collision_margin = 0.1
    sc.objects["Capsule"].rigid_body.collision_collections[2] = True
    sc.objects["Cylinder"].rigid_body.mesh_source = "FINAL"
    bpy.ops.mesh.primitive_cube_add(size=0.5, location=(0, 2, 1))
    kin = bpy.context.object
    kin.name = "Pusher"
    rigid_body(kin, type="PASSIVE", kinematic=True)
    order = ["Box", "Sphere", "Capsule", "Cylinder", "Cone", "ConvexHull", "Mesh", "Compound"]
    for i, (kind, setup) in enumerate([
        ("FIXED", {}),
        ("POINT", {"disable_collisions": False}),
        ("HINGE", {"use_limit_ang_z": True, "limit_ang_z_lower": -0.5, "limit_ang_z_upper": 0.75}),
        ("SLIDER", {"use_limit_lin_x": True, "limit_lin_x_lower": -0.25, "limit_lin_x_upper": 0.5}),
        ("PISTON", {"use_limit_lin_x": True, "limit_lin_x_lower": 0, "limit_lin_x_upper": 0.4, "use_limit_ang_x": True, "limit_ang_x_lower": -0.3, "limit_ang_x_upper": 0.3}),
        ("GENERIC", {"use_limit_lin_x": True, "use_limit_lin_y": True, "limit_lin_y_lower": -0.1, "limit_lin_y_upper": 0.2, "use_limit_ang_z": True, "limit_ang_z_lower": -1, "limit_ang_z_upper": 1}),
        ("GENERIC_SPRING", {"use_spring_x": True, "spring_stiffness_x": 40, "spring_damping_x": 0.5, "use_spring_ang_y": True, "spring_stiffness_ang_y": 20, "spring_damping_ang_y": 0.25}),
        ("MOTOR", {"use_motor_ang": True, "motor_ang_target_velocity": 2, "motor_ang_max_impulse": 3, "use_breaking": True, "breaking_threshold": 50}),
    ]):
        a = sc.objects[order[i]]
        b = sc.objects[order[(i + 1) % len(order)]] if kind != "FIXED" else sc.objects["Pusher"]
        bpy.ops.object.empty_add(location=(a.location + b.location) / 2, rotation=(0.4, 0.1 * i, 0.3))
        e = bpy.context.object
        e.name = "Joint" + kind.title().replace("_", "")
        bpy.ops.rigidbody.constraint_add()
        c = e.rigid_body_constraint
        c.type = kind
        c.object1, c.object2 = a, b
        for k, v in setup.items():
            setattr(c, k, v)
    # A child of the compound body adds its own shape to it.
    bpy.ops.mesh.primitive_uv_sphere_add(radius=0.2, location=(1.5 * 7, 0, 1.5))
    part = bpy.context.object
    part.name = "CompoundPart"
    rigid_body(part, collision_shape="SPHERE")
    part.parent = sc.objects["Compound"]
    part.matrix_parent_inverse = sc.objects["Compound"].matrix_world.inverted()
    bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, f"joints_{SUFFIX}.blend"))


def scene_fields():
    reset()
    sc = bpy.context.scene
    fields = []
    # One field of every type kiln takes, and a magnetic one it leaves out, turned and placed apart, with the settings each type reads.
    for kind, loc, rot, setup in [
        ("WIND", (0, -3, 1), (math.radians(90), 0, 0), {"strength": 2, "flow": 0.5, "noise": 0.2, "seed": 7, "falloff_type": "SPHERE", "falloff_power": 1.5, "use_max_distance": True, "distance_max": 4}),
        ("VORTEX", (3, 0, 0), (0, 0, 0), {"strength": -1.5, "falloff_type": "TUBE", "use_min_distance": True, "distance_min": 0.5}),
        ("TURBULENCE", (0, 3, 0), (0, math.radians(30), 0), {"strength": 3, "size": 0.8, "seed": 3}),
        ("DRAG", (0, 0, 0), (0, 0, 0), {"linear_drag": 0.4, "quadratic_drag": 0.1}),
        ("HARMONIC", (-3, 0, 2), (0, 0, 0), {"strength": 5, "harmonic_damping": 0.3}),
        ("FORCE", (0, 0, 4), (math.radians(180), 0, 0), {"strength": 1.25, "shape": "PLANE", "z_direction": "POSITIVE"}),
        ("MAGNET", (5, 5, 0), (0, 0, 0), {"strength": 1}),
    ]:
        bpy.ops.object.effector_add(type=kind, location=loc, rotation=rot)
        ob = bpy.context.object
        ob.name = kind.title() + "Field"
        for k, v in setup.items():
            setattr(ob.field, k, v)
        fields.append(ob)
    # A soft body weighs wind at half, and a collision floor lies under it.
    bpy.ops.mesh.primitive_ico_sphere_add(radius=0.5, location=(0, 0, 2))
    jelly = bpy.context.object
    jelly.name = "Jelly"
    jelly.modifiers.new("Softbody", "SOFT_BODY")
    jelly.soft_body.effector_weights.wind = 0.5
    bpy.ops.mesh.primitive_plane_add(size=4)
    floor = bpy.context.object
    floor.name = "Floor"
    floor.modifiers.new("Collision", "COLLISION")
    floor.collision.friction_factor = 0.4
    # A rigid body world weighs every field and gravity down.
    bpy.ops.rigidbody.world_add()
    sc.rigidbody_world.effector_weights.all = 0.8
    sc.rigidbody_world.effector_weights.gravity = 0.5
    bpy.ops.mesh.primitive_cube_add(size=0.5, location=(2, 2, 3))
    rigid_body(bpy.context.object).name = "Crate"
    # A liquid domain holds a Geometry flow and an Inflow, both with an initial velocity, an Outflow, a collision effector and a guide.
    bpy.ops.mesh.primitive_cube_add(size=2, location=(-6, 0, 1))
    tank = bpy.context.object
    tank.name = "Tank"
    md = tank.modifiers.new("Fluid", "FLUID")
    md.fluid_type = "DOMAIN"
    ds = md.domain_settings
    ds.domain_type = "LIQUID"
    ds.resolution_max = 16
    ds.use_viscosity = True
    ds.viscosity_base, ds.viscosity_exponent = 1.5, 3
    ds.cache_frame_start, ds.cache_frame_end = 1, 24
    for name, add, loc, setup in [
        ("Water", "sphere", (-6.2, 0, 0.6), {"fluid_type": "FLOW", "flow_type": "LIQUID", "flow_behavior": "GEOMETRY", "use_initial_velocity": True, "velocity_coord": (1, 0, 0.5)}),
        ("Tap", "sphere", (-5.4, 0.4, 1.6), {"fluid_type": "FLOW", "flow_type": "LIQUID", "flow_behavior": "INFLOW", "use_initial_velocity": True, "velocity_coord": (1, 0, 0.5)}),
        ("Drain", "cube", (-5.4, -0.5, 0.3), {"fluid_type": "FLOW", "flow_type": "LIQUID", "flow_behavior": "OUTFLOW"}),
        ("Rock", "cube", (-6.5, 0.5, 0.4), {"fluid_type": "EFFECTOR", "effector_type": "COLLISION"}),
        ("Guide", "cube", (-6.5, -0.5, 1.5), {"fluid_type": "EFFECTOR", "effector_type": "GUIDE"}),
    ]:
        if add == "sphere":
            bpy.ops.mesh.primitive_uv_sphere_add(radius=0.25, location=loc)
        else:
            bpy.ops.mesh.primitive_cube_add(size=0.4, location=loc)
        ob = bpy.context.object
        ob.name = name
        fm = ob.modifiers.new("Fluid", "FLUID")
        fm.fluid_type = setup.pop("fluid_type")
        settings = fm.flow_settings if fm.fluid_type == "FLOW" else fm.effector_settings
        for k, v in setup.items():
            setattr(settings, k, v)
    bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, f"fields_{SUFFIX}.blend"))
    # Each field's settings as Blender's Python reads them, and its world matrix row by row.
    keys = ["type", "shape", "strength", "flow", "noise", "seed", "size", "linear_drag", "quadratic_drag", "harmonic_damping", "falloff_type", "falloff_power", "use_max_distance", "distance_max", "use_min_distance", "distance_min", "z_direction"]
    out = {ob.name: {**{k: getattr(ob.field, k) for k in keys}, "matrix": [list(r) for r in ob.matrix_world]} for ob in fields}
    with open(os.path.join(OUT, f"fields_{SUFFIX}.json"), "w") as fp:
        json.dump(out, fp)



def scene_blowup():
    reset()
    sc = bpy.context.scene
    bpy.ops.mesh.primitive_plane_add(size=20, location=(8, 6, 0))
    rigid_body(bpy.context.object, type="PASSIVE").name = "Ground"
    bodies = []
    for i, (name, shape) in enumerate([("Box", "BOX"), ("Ball", "SPHERE")]):
        bpy.ops.mesh.primitive_cube_add(size=0.5, location=(2 * i, 6, 3))
        ob = bpy.context.object
        ob.name = name
        bodies.append(rigid_body(ob, collision_shape=shape))
    # Constraints of every kind holding the same two bodies, pushed by a drag and a vortex field, fight until Bullet's solver gives the bodies positions that are not numbers, which the cache keeps.
    for i, kind in enumerate(["FIXED", "POINT", "HINGE", "SLIDER", "PISTON", "GENERIC", "GENERIC_SPRING", "MOTOR"]):
        e = bpy.data.objects.new("Joint" + kind.title().replace("_", ""), None)
        sc.collection.objects.link(e)
        e.location = (2 * i, 10, 3)
        with bpy.context.temp_override(object=e, active_object=e):
            bpy.ops.rigidbody.constraint_add(type=kind)
        e.rigid_body_constraint.object1, e.rigid_body_constraint.object2 = bodies
    for i, kind in enumerate(["DRAG", "VORTEX"]):
        e = bpy.data.objects.new(kind.title() + "Field", None)
        sc.collection.objects.link(e)
        e.location = (2 * i, 22, 0)
        with bpy.context.temp_override(object=e, active_object=e):
            bpy.ops.object.forcefield_toggle()
        e.field.type = kind
    pc = sc.rigidbody_world.point_cache
    pc.frame_start, pc.frame_end = 1, 100
    bpy.ops.ptcache.bake_all(bake=True)
    assert pc.is_baked and not pc.use_disk_cache, pc.info
    blowup = {}
    for f in range(1, 101):
        sc.frame_set(f)
        for ob in bodies:
            if ob.name not in blowup and any(math.isnan(v) for row in ob.matrix_world for v in row):
                blowup[ob.name] = f
    assert len(blowup) == len(bodies), blowup
    frames = {}
    for f in (1, 2, 5, 12, 40, min(blowup.values()) - 1):
        sc.frame_set(f)
        frames[str(f)] = {ob.name: [v for row in ob.matrix_world for v in row] for ob in bodies}
    sc.frame_set(12)
    path = os.path.join(OUT, f"blowup_{SUFFIX}.blend")
    bpy.ops.wm.save_as_mainfile(filepath=path)
    with open(path[:-6] + ".json", "w") as fp:
        json.dump({"frames": frames, "blowup": blowup}, fp)


for name, fn in [("cloth", scene_cloth), ("clothdisk", scene_clothdisk), ("soft", scene_soft), ("fluid", scene_fluid), ("rigid", scene_rigid), ("joints", scene_joints), ("fields", scene_fields), ("blowup", scene_blowup)]:
    if not ONLY or name in ONLY:
        fn()
