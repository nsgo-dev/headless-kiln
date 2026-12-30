"""Runs inside Blender for the harness, never for an agent: renders the models of both arms of a comparison with the same light, views and settings, or rewrites a file that neutral.py cannot read as a plain .glb.

    blender -b --factory-startup --disable-autoexec --python-exit-code 1 -P judge_render.py -- render <model> <output prefix>
    blender -b ... -P judge_render.py -- convert <model> <output.glb>

render writes <prefix>_hero.png (three-quarter view on a floor), <prefix>_views.png (front, right, back / left, top, three-quarter back) and, for each of the first three clips, <prefix>_clip<n>.png (four moments from three-quarter front, and the same four from the side), and prints one line "SHEETS <json>".
"""

import json
import math
import os
import shutil
import sys
import tempfile

import bpy
import numpy as np
from mathutils import Matrix, Vector

HERO, VIEW, CLIP = (1024, 768), (512, 448), (384, 384)
SIX = [(0, -1, 0.08), (1, 0, 0.08), (0, 1, 0.08), (-1, 0, 0.08), (0, -0.001, 1), (0.75, 1, 0.6)]
FRONT_QUARTER, SIDE = (-0.75, -1, 0.5), (1, -0.15, 0.1)
CLIPS = 3


def load(path):
    bpy.ops.wm.read_factory_settings(use_empty=True)
    bpy.context.scene.render.fps = 30
    ext = os.path.splitext(path)[1].lower()
    if ext in (".glb", ".gltf"):
        bpy.ops.import_scene.gltf(filepath=path, disable_bone_shape=True)
    elif ext == ".stl":
        bpy.ops.wm.stl_import(filepath=path)
    elif ext == ".obj":
        bpy.ops.wm.obj_import(filepath=path)
    elif ext == ".fbx":
        bpy.ops.wm.fbx_import(filepath=path)
    else:
        raise SystemExit("no importer for " + path)
    for o in list(bpy.data.objects):
        if o.type in ("LIGHT", "CAMERA"):
            bpy.data.objects.remove(o)
    for o in bpy.data.objects:
        if o.type == "MESH" and not o.data.materials:
            o.data.materials.append(None)
    bpy.context.view_layer.update()


def animated():
    for o in bpy.data.objects:
        for owner in (o, getattr(o.data, "shape_keys", None) if o.type == "MESH" else None):
            if owner and owner.animation_data:
                yield owner


def clips():
    """Clip name to a list of (owner, action, slot): NLA tracks named after the glTF animation, or an FBX's actions."""
    out = {}
    for owner in animated():
        for t in owner.animation_data.nla_tracks:
            for s in t.strips:
                out.setdefault(t.name, []).append((owner, s.action, s.action_slot))
    if not out:
        for act in bpy.data.actions:
            for owner in animated():
                slot = next((s for s in act.slots if s.target_id_type in ("UNSPECIFIED", owner.id_type) and (owner.animation_data.action != act or s == owner.animation_data.action_slot)), None)
                if slot:
                    out.setdefault(act.name, []).append((owner, act, slot))
    return out


def rest():
    for owner in animated():
        ad = owner.animation_data
        ad.action = None
        for t in ad.nla_tracks:
            t.mute = True
    for o in bpy.data.objects:
        if o.type == "ARMATURE":
            for p in o.pose.bones:
                p.matrix_basis = Matrix()
    bpy.context.scene.frame_set(0)


def play(parts):
    rest()
    for owner, act, slot in parts:
        owner.animation_data.action = act
        owner.animation_data.action_slot = slot


def bounds():
    dg = bpy.context.evaluated_depsgraph_get()
    lo, hi = np.full(3, np.inf), np.full(3, -np.inf)
    for inst in dg.object_instances:
        o = inst.object
        if o.type != "MESH" or not len(o.data.vertices) or o.name.startswith("judge_"):
            continue
        co = np.empty(len(o.data.vertices) * 3, np.float32)
        o.data.vertices.foreach_get("co", co)
        w = np.array(inst.matrix_world)
        p = co.reshape(-1, 3) @ w[:3, :3].T + w[:3, 3]
        p = p[np.isfinite(p).all(1)]
        if len(p):
            lo, hi = np.minimum(lo, p.min(0)), np.maximum(hi, p.max(0))
    if not np.isfinite(lo).all():
        raise SystemExit("nothing to render")
    return lo, hi


def studio():
    sc = bpy.context.scene
    sc.render.engine = "CYCLES"
    sc.cycles.samples, sc.cycles.use_denoising, sc.cycles.seed = 32, True, 1
    try:
        prefs = bpy.context.preferences.addons["cycles"].preferences
        prefs.compute_device_type = "METAL" if sys.platform == "darwin" else "OPTIX"
        prefs.get_devices()
        for d in prefs.devices:
            d.use = d.type != "CPU"
        sc.cycles.device = "GPU" if any(d.use for d in prefs.devices) else "CPU"
    except (TypeError, KeyError):
        sc.cycles.device = "CPU"
    sc.view_settings.view_transform = "Standard"
    sc.render.image_settings.file_format = "PNG"
    sc.render.resolution_percentage = 100
    w = bpy.data.worlds.new("judge_world")
    sc.world = w
    nt = w.node_tree
    nt.nodes.clear()
    new = nt.nodes.new
    out, mix, path, sky, plain, ramp, sep, tex, half = (new("ShaderNode" + t) for t in ("OutputWorld", "MixShader", "LightPath", "Background", "Background", "ValToRGB", "SeparateXYZ", "TexCoord", "MapRange"))
    half.inputs["From Min"].default_value = -1
    # A bright band above the horizon gives metal and glaze something to reflect from every side.
    ramp.color_ramp.elements[0].position, ramp.color_ramp.elements[0].color = 0.40, (0.10, 0.10, 0.11, 1)
    ramp.color_ramp.elements[1].position, ramp.color_ramp.elements[1].color = 1.0, (0.55, 0.58, 0.65, 1)
    for at, c in ((0.55, (0.35, 0.36, 0.38, 1)), (0.66, (1.5, 1.5, 1.5, 1)), (0.76, (1.5, 1.5, 1.5, 1)), (0.84, (0.5, 0.52, 0.56, 1))):
        ramp.color_ramp.elements.new(at).color = c
    plain.inputs["Color"].default_value = (0.42, 0.43, 0.45, 1)
    sky.inputs["Strength"].default_value = 0.75
    for a, b in ((tex.outputs["Generated"], sep.inputs[0]), (sep.outputs["Z"], half.inputs["Value"]), (half.outputs[0], ramp.inputs[0]), (ramp.outputs[0], sky.inputs[0]), (path.outputs["Is Camera Ray"], mix.inputs[0]), (sky.outputs[0], mix.inputs[1]), (plain.outputs[0], mix.inputs[2]), (mix.outputs[0], out.inputs[0])):
        nt.links.new(a, b)
    for name, direction, energy in (("judge_key", (-0.7, -0.9, 1.1), 2.2), ("judge_fill", (0.9, -0.5, 0.5), 0.7), ("judge_rim", (0.5, 1, 0.8), 1.2)):
        li = bpy.data.lights.new(name, "SUN")
        li.energy, li.angle = energy, 0.12
        ob = bpy.data.objects.new(name, li)
        ob.rotation_mode, ob.rotation_quaternion = "QUATERNION", Vector(direction).to_track_quat("Z", "Y")
        sc.collection.objects.link(ob)
    cam = bpy.data.objects.new("judge_cam", bpy.data.cameras.new("judge_cam"))
    sc.collection.objects.link(cam)
    sc.camera = cam


def floor(lo, hi):
    size = float(np.linalg.norm(hi - lo))
    me = bpy.data.meshes.new("judge_floor")
    x, y, z, r = (lo[0] + hi[0]) / 2, (lo[1] + hi[1]) / 2, lo[2] - size * 5e-4, size * 20
    me.from_pydata([(x - r, y - r, z), (x + r, y - r, z), (x + r, y + r, z), (x - r, y + r, z)], [], [(0, 1, 2, 3)])
    m = bpy.data.materials.new("judge_floor")
    b = m.node_tree.nodes["Principled BSDF"].inputs
    b["Base Color"].default_value, b["Roughness"].default_value, b["Specular IOR Level"].default_value = (0.35, 0.36, 0.38, 1), 1.0, 0.0
    me.materials.append(m)
    ob = bpy.data.objects.new("judge_floor", me)
    bpy.context.scene.collection.objects.link(ob)
    return ob


def aim(direction, box, res, margin=1.08):
    """Perspective camera framing the corners of a box from a direction."""
    sc, cam = bpy.context.scene, bpy.data.objects["judge_cam"]
    sc.render.resolution_x, sc.render.resolution_y = res
    lo, hi = box
    d = Vector(direction).normalized()
    q = d.to_track_quat("Z", "Y")
    c = Vector((lo + hi) / 2)
    pts = [q.inverted() @ (Vector((x, y, z)) - c) for x in (lo[0], hi[0]) for y in (lo[1], hi[1]) for z in (lo[2], hi[2])]
    cam.data.sensor_fit, cam.data.angle_y = "VERTICAL", math.radians(24)
    tan_y = math.tan(math.radians(12))
    tan_x = tan_y * res[0] / res[1]
    dist = max(max(abs(p.x) / tan_x, abs(p.y) / tan_y) * margin + p.z for p in pts)
    size = float(np.linalg.norm(hi - lo))
    cam.data.clip_start, cam.data.clip_end = max(dist - size, size * 1e-3), dist + size * 40
    cam.rotation_mode, cam.rotation_quaternion, cam.location = "QUATERNION", q, c + d * dist


def shoot(tmp):
    sc = bpy.context.scene
    sc.render.filepath = os.path.join(tmp, "shot.png")
    bpy.ops.render.render(write_still=True)
    im = bpy.data.images.load(sc.render.filepath)
    im.colorspace_settings.name = "Non-Color"
    a = np.empty(im.size[0] * im.size[1] * 4, np.float32)
    im.pixels.foreach_get(a)
    a = a.reshape(im.size[1], im.size[0], 4)[::-1]
    bpy.data.images.remove(im)
    return a


def write(path, tiles, cols):
    a = np.concatenate([np.concatenate(tiles[i : i + cols], 1) for i in range(0, len(tiles), cols)], 0)
    a[..., 3] = 1
    im = bpy.data.images.new("judge_out", a.shape[1], a.shape[0])
    im.colorspace_settings.name = "Non-Color"
    im.pixels.foreach_set(a[::-1].ravel())
    im.filepath_raw, im.file_format = path, "PNG"
    im.save()
    bpy.data.images.remove(im)


def render(model, prefix):
    load(model)
    found = clips()
    rest()
    studio()
    sc, tmp, out = bpy.context.scene, tempfile.mkdtemp(), {}
    try:
        box = bounds()
        ground = floor(*box)
        aim(FRONT_QUARTER, box, HERO)
        out["hero"] = prefix + "_hero.png"
        write(out["hero"], [shoot(tmp)], 1)
        ground.hide_render = True
        tiles = []
        for d in SIX:
            aim(d, box, VIEW)
            tiles.append(shoot(tmp))
        out["views"] = prefix + "_views.png"
        write(out["views"], tiles, 3)
        sc.cycles.samples = 16
        out["clips"] = []
        for n, (name, parts) in enumerate(list(found.items())[:CLIPS]):
            play(parts)
            a, b = min(p[1].frame_range[0] for p in parts), max(p[1].frame_range[1] for p in parts)
            at, boxes = [a + (b - a) * i / 4 for i in range(4)], []
            for t in at:
                sc.frame_set(int(t), subframe=t % 1)
                boxes.append(bounds())
            box = (np.min([x[0] for x in boxes], 0), np.max([x[1] for x in boxes], 0))
            tiles = []
            for d in (FRONT_QUARTER, SIDE):
                for t in at:
                    sc.frame_set(int(t), subframe=t % 1)
                    aim(d, box, CLIP)
                    tiles.append(shoot(tmp))
            path = "%s_clip%d.png" % (prefix, n + 1)
            write(path, tiles, 4)
            out["clips"].append([name, path])
    finally:
        shutil.rmtree(tmp)
    print("SHEETS " + json.dumps(out), flush=True)


def convert(model, out):
    load(model)
    bpy.ops.export_scene.gltf(filepath=out, export_format="GLB", export_yup=True, export_animation_mode="NLA_TRACKS" if any(o.animation_data.nla_tracks for o in animated()) else "ACTIONS", export_optimize_animation_size=False)


mode, model, target = sys.argv[sys.argv.index("--") + 1 :]
(render if mode == "render" else convert)(os.path.abspath(model), os.path.abspath(target))
