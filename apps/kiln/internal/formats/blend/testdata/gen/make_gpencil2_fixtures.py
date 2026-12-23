# Builds testdata/gpencil/gpencil2_<suffix>.blend with Blender 4.2 or earlier, a legacy (v2) Grease Pencil object with layers keyed over three frames, a hidden layer, layer opacity, tint, thickness change, transform and pass index, a layer in Multiply blend mode masked by two layers (one inverted, one hidden), layers parented to an empty and to a bone, strokes with varying pressure, strength and vertex colour, a cyclic filled stroke with its own fill colour, a stroke material and a fill material, a vertex group, a thickness scale and 3D stroke order, and a second object sharing the data with a modifier and a visual effect; and gpencil2_<suffix>.json, what Blender 4.2 evaluates for every layer, frame, stroke and point of the first object.
#
# Run with Blender 5.2 afterwards, it opens that file, which Blender converts to the Grease Pencil of 4.3 and later, and writes gpencil2_<suffix>_v3.json, what the conversion gives: every layer, key, stroke and point as gpencil_<suffix>.json records them (testdata/gen/make_gpencil_fixtures.py), the layers' adjustments and parents, the modifiers the conversion adds, the strokes Blender evaluates for each layer at frame 1 after them, and where each point of four layers, the parented ones among them, is in the world with the armature in rest pose and posed, read back from the object converted to a mesh. kiln reads a legacy file to match the conversion.
#
#   timeout 120 Blender-4.2 -b --factory-startup --python make_gpencil2_fixtures.py -- <testdata dir> b42
#   timeout 120 Blender-5.2 -b --factory-startup --python make_gpencil2_fixtures.py -- <testdata dir> b42
import bpy
import json
import math
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]
DST = os.path.join(OUT, "gpencil")
BLEND = os.path.join(DST, f"gpencil2_{SUFFIX}.blend")


def write(path, golden):
    with open(path, "w") as f:
        json.dump(golden, f, indent=1)
        f.write("\n")


def build():
    """Builds the legacy Grease Pencil file and its golden with Blender 4.2."""
    blendscrub.install()
    bpy.ops.wm.read_factory_settings(use_empty=True)
    bpy.context.preferences.filepaths.save_version = 0
    scene = bpy.context.scene
    scene.frame_start, scene.frame_end = 1, 9
    view = bpy.context.view_layer

    def gp_material(name, stroke=None, fill=None):
        m = bpy.data.materials.new(name)
        bpy.data.materials.create_gpencil_data(m)
        g = m.grease_pencil
        g.show_stroke = stroke is not None
        if stroke is not None:
            g.color = stroke
        g.show_fill = fill is not None
        if fill is not None:
            g.fill_color = fill
        return m

    ink = gp_material("Ink", stroke=(0.05, 0.1, 0.6, 1))
    paper = gp_material("Paper", stroke=(0.2, 0.2, 0.2, 1), fill=(0.9, 0.6, 0.1, 0.8))

    gpd = bpy.data.grease_pencils.new("Drawing2")
    gpd.materials.append(ink)
    gpd.materials.append(paper)
    gpd.pixel_factor = 1.5
    gpd.stroke_depth_order = "3D"

    def stroke(frame, points, material=0, cyclic=False, width=20, pressure=1.0, strength=1.0, colors=None, fill=None):
        s = frame.strokes.new()
        s.points.add(len(points))
        s.material_index = material
        s.use_cyclic = cyclic
        s.line_width = width
        if fill is not None:
            s.vertex_color_fill = fill
        for i, p in enumerate(s.points):
            p.co = points[i]
            p.pressure = pressure(i) if callable(pressure) else pressure
            p.strength = strength(i) if callable(strength) else strength
            if colors:
                p.vertex_color = colors[i % len(colors)]
        return s

    def wave(n, y=0.0, amp=0.2, phase=0.0, z=0.0):
        return [(-1 + 2 * i / (n - 1), y + amp * math.sin(3 * i / (n - 1) * math.pi + phase), z) for i in range(n)]

    lines = gpd.layers.new("Lines")
    for k, fn in enumerate((1, 5, 9)):
        f = lines.frames.new(fn)
        stroke(f, wave(8, y=0.5, phase=k), width=24, pressure=lambda i: 0.4 + 0.08 * i, strength=lambda i: 1 - 0.08 * i)
        stroke(f, wave(5, y=-0.3, amp=0.1, phase=-k, z=0.05 * k), width=10, colors=[(1, 0, 0, 0.5), (0, 1, 0, 1)])
    lines.opacity = 0.75
    lines.tint_color = (0.9, 0.2, 0.1)
    lines.tint_factor = 0.3
    lines.line_change = 7
    lines.pass_index = 4

    shapes = gpd.layers.new("Shapes")
    shapes.location = (0.5, 0, 0.25)
    shapes.rotation = (0, 0, math.radians(30))
    shapes.scale = (1, 1.5, 1)
    for k, fn in enumerate((1, 9)):
        f = shapes.frames.new(fn)
        sq = [(-0.4, -0.4, 0), (0.4, -0.4, 0), (0.4 + 0.1 * k, 0.4, 0), (-0.4, 0.4, 0)]
        stroke(f, sq, material=1, cyclic=True, fill=(0.1, 0.7, 0.3, 0.5) if k else None)

    hidden = gpd.layers.new("Hidden")
    hidden.hide = True
    stroke(hidden.frames.new(1), wave(3))

    masked = gpd.layers.new("Masked")
    stroke(masked.frames.new(1), wave(4, y=0.9))
    masked.blend_mode = "MULTIPLY"
    masked.use_mask_layer = True
    masked.mask_layers.add(lines)
    masked.mask_layers.add(shapes)
    masked.mask_layers[0].invert = True
    masked.mask_layers[1].hide = True

    on_empty = gpd.layers.new("OnEmpty")
    stroke(on_empty.frames.new(1), wave(5, y=0.3))
    on_empty.location = (0.2, 0.1, 0.0)

    on_bone = gpd.layers.new("OnBone")
    stroke(on_bone.frames.new(1), wave(5, y=-0.6, z=0.2))

    ob = bpy.data.objects.new("Drawing2", gpd)
    ob.location = (0, 0, 1)
    ob.rotation_euler = (0.2, 0, 0.4)
    scene.collection.objects.link(ob)
    ob.vertex_groups.new(name="Tip")

    handle = bpy.data.objects.new("Handle", None)
    handle.location = (1.0, 0.5, 0.2)
    handle.rotation_euler = (0.0, 0.3, 0.0)
    scene.collection.objects.link(handle)
    arm = bpy.data.armatures.new("Rig")
    rig = bpy.data.objects.new("Rig", arm)
    rig.location = (-1.0, 0.5, 0.0)
    scene.collection.objects.link(rig)
    view.objects.active = rig
    bpy.ops.object.mode_set(mode="EDIT")
    root = arm.edit_bones.new("Root")
    root.head, root.tail = (0, 0, 0), (0, 0, 1)
    tip = arm.edit_bones.new("Tip")
    tip.head, tip.tail, tip.roll = (0, 0, 1), (0.5, 0, 1.6), 0.4
    tip.parent = root
    bpy.ops.object.mode_set(mode="OBJECT")
    view.update()
    on_empty.parent = handle
    on_empty.parent_type = "OBJECT"
    on_bone.parent = rig
    on_bone.parent_type = "BONE"
    on_bone.parent_bone = "Tip"
    handle.location = (1.5, 0.0, 0.6)
    rig.pose.bones["Tip"].rotation_mode = "XYZ"
    rig.pose.bones["Tip"].rotation_euler = (0.0, 0.3, 0.5)

    modded = bpy.data.objects.new("Modded2", gpd)
    modded.location = (3, 0, 0)
    scene.collection.objects.link(modded)
    md = modded.grease_pencil_modifiers.new("Thicker", "GP_THICK")
    md.thickness_factor = 2.0
    modded.shader_effects.new("Soft", "FX_BLUR")

    scene.frame_set(1)
    os.makedirs(DST, exist_ok=True)
    bpy.ops.wm.save_as_mainfile(filepath=BLEND, compress=False)

    golden = {"blender": bpy.app.version_string, "pixel_factor": gpd.pixel_factor, "layers": []}
    for layer in ob.evaluated_get(bpy.context.evaluated_depsgraph_get()).data.layers:
        L = {
            "name": layer.info, "hide": layer.hide, "opacity": layer.opacity, "tint_color": list(layer.tint_color), "tint_factor": layer.tint_factor,
            "line_change": layer.line_change, "location": list(layer.location), "rotation": list(layer.rotation), "scale": list(layer.scale),
            "pass_index": layer.pass_index, "blend_mode": layer.blend_mode, "use_mask_layer": layer.use_mask_layer,
            "masks": [{"name": m.name, "invert": m.invert, "hide": m.hide} for m in layer.mask_layers],
            "parent": layer.parent.name if layer.parent else None, "parent_type": layer.parent_type, "parent_bone": layer.parent_bone,
            "matrix_inverse": [list(r) for r in layer.matrix_inverse], "frames": [],
        }
        for f in layer.frames:
            F = {"frame": f.frame_number, "strokes": []}
            for s in f.strokes:
                F["strokes"].append({
                    "line_width": s.line_width, "material": s.material_index, "cyclic": s.use_cyclic, "fill_color": list(s.vertex_color_fill), "time_start": s.time_start,
                    "points": [{"co": list(p.co), "pressure": p.pressure, "strength": p.strength, "color": list(p.vertex_color), "time": p.time} for p in s.points],
                })
            L["frames"].append(F)
        golden["layers"].append(L)
    write(os.path.join(DST, f"gpencil2_{SUFFIX}.json"), golden)


def convert():
    """Records what Blender 5.2 converts the legacy file to."""
    bpy.ops.wm.open_mainfile(filepath=BLEND, load_ui=False)
    scene = bpy.context.scene
    view = bpy.context.view_layer
    ob = bpy.data.objects["Drawing2"]
    gp = ob.data
    golden = {"blender": bpy.app.version_string, "depth3d": gp.stroke_depth_order == "3D", "materials": {}, "layers": [], "world": {}}
    for m in gp.materials:
        g = m.grease_pencil
        golden["materials"][m.name] = {"stroke": g.show_stroke, "fill": g.show_fill, "color": list(g.color), "fill_color": list(g.fill_color)}
    golden["vertex_groups"] = [g.name for g in ob.vertex_groups]
    golden["modifiers"] = {o.name: [(md.name, md.type) for md in o.modifiers] for o in bpy.data.objects if o.type == "GREASEPENCIL"}
    for layer in gp.layers:
        L = {
            "name": layer.name, "hide": layer.hide, "opacity": layer.opacity, "translation": list(layer.translation), "rotation": list(layer.rotation), "scale": list(layer.scale),
            "matrix": [list(r) for r in layer.matrix_local], "parent_inverse": [list(r) for r in layer.matrix_parent_inverse],
            "parent": layer.parent.name if layer.parent else None, "parent_bone": layer.parent_bone, "tint_color": list(layer.tint_color), "tint_factor": layer.tint_factor,
            "radius_offset": layer.radius_offset, "pass_index": layer.pass_index, "blend_mode": layer.blend_mode, "use_masks": layer.use_masks,
            "masks": [{"name": m.name, "invert": m.invert, "hide": m.hide} for m in layer.mask_layers], "frames": [],
        }
        for fr in layer.frames:
            d = fr.drawing
            F = {"frame": fr.frame_number, "strokes": []}
            for si, s in enumerate(d.strokes):
                pts = []
                for p in s.points:
                    pts.append({"position": list(p.position), "radius": p.radius, "opacity": p.opacity, "color": list(p.vertex_color), "delta_time": p.delta_time})
                F["strokes"].append({
                    "cyclic": s.cyclic, "material": s.material_index, "fill_color": list(s.fill_color), "fill_opacity": s.fill_opacity,
                    "init_time": s.time_start, "points": pts,
                })
            L["frames"].append(F)
        golden["layers"].append(L)

    # The strokes after the modifiers the conversion adds, as testdata/gen/make_gpmod_fixtures.py in blendgpmod records them.
    evaluated = []
    for layer in ob.evaluated_get(bpy.context.evaluated_depsgraph_get()).data.layers:
        strokes = []
        for s in layer.current_frame().drawing.strokes:
            strokes.append({
                "cyclic": s.cyclic, "material": s.material_index, "fill_color": list(s.fill_color), "fill_opacity": s.fill_opacity,
                "points": [list(p.position) + [p.radius, p.opacity] + list(p.vertex_color) for p in s.points],
            })
        evaluated.append({"name": layer.name, "strokes": strokes})
    golden["objects"] = {"Drawing2": evaluated}

    def world_points(name):
        data = gp.copy()
        for layer in data.layers:
            layer.hide = layer.name != name
        tmp = bpy.data.objects.new("Probe", data)
        tmp.matrix_world = ob.matrix_world
        scene.collection.objects.link(tmp)
        view.update()
        view.objects.active = tmp
        with bpy.context.temp_override(selected_objects=[tmp], selected_editable_objects=[tmp], active_object=tmp, object=tmp):
            bpy.ops.object.convert(target="MESH")
        me = view.objects.active
        pts = [list(me.matrix_world @ v.co) for v in me.data.vertices]
        bpy.data.objects.remove(me)
        return pts

    rig = bpy.data.objects["Rig"]
    for state, position in (("rest", "REST"), ("pose", "POSE")):
        rig.data.pose_position = position
        golden["world"][state] = {name: world_points(name) for name in ("Lines", "Shapes", "OnEmpty", "OnBone")}
    write(os.path.join(DST, f"gpencil2_{SUFFIX}_v3.json"), golden)


if bpy.app.version < (4, 3, 0):
    build()
else:
    convert()
