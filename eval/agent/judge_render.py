"""Runs inside Blender for the harness, never for an agent: renders the models of both arms of a comparison with the same light, views and settings, or rewrites a file that neutral.py cannot read as a plain .glb.

    blender -b --factory-startup --disable-autoexec --python-exit-code 1 -P judge_render.py -- render <model> <output prefix> [task text]
    blender -b ... -P judge_render.py -- convert <model> <output.glb>

render writes <prefix>_hero.png (three-quarter view on a floor), <prefix>_views.png (front, right, back / left, top, three-quarter back) and, for up to three clips, those that the task text names first, <prefix>_clip<n>.png (four moments from three-quarter front, and the same four from the side), and prints one line "SHEETS <json>".
"""

import json
import math
import os
import re
import shutil
import struct
import subprocess
import sys
import tempfile

import bpy
import numpy as np
from mathutils import Matrix, Vector

HERO, VIEW, CLIP = (1024, 768), (512, 448), (384, 384)
SIX = [(0, -1, 0.08), (1, 0, 0.08), (0, 1, 0.08), (-1, 0, 0.08), (0, -0.001, 1), (0.75, 1, 0.6)]
FRONT_QUARTER, SIDE = (-0.75, -1, 0.5), (1, -0.15, 0.1)
CLIPS = 3


def unpacked(path, tmp, still):
    """The .glb as this program can read it: KTX2 textures as PNG, and without its animations when still. An importer leaves a model posed by one of its clips, while a viewer, and neutral.py, show the pose that the file's nodes hold."""
    with open(path, "rb") as f:
        data = f.read()
    size = struct.unpack_from("<I", data, 12)[0]
    doc, rest = json.loads(data[20 : 20 + size]), data[20 + size :]
    blob = bytearray(rest[8 : 8 + struct.unpack_from("<I", rest)[0]] if len(rest) >= 8 else b"")
    if still:
        doc.pop("animations", None)
    for i, im in enumerate(doc.get("images", [])):
        view = doc["bufferViews"][im["bufferView"]] if "bufferView" in im else None
        raw = bytes(blob[view.get("byteOffset", 0) :][: view["byteLength"]]) if view else b""
        if raw[:7] != b"\xabKTX 20":
            continue
        src, out = os.path.join(tmp, "t%d.ktx2" % i), os.path.join(tmp, "t%d" % i)
        os.makedirs(out, exist_ok=True)
        with open(src, "wb") as f:
            f.write(raw)
        subprocess.run(["basisu", "-unpack", "-file", src, "-output_path", out], check=True, capture_output=True)
        # One PNG per mip level and target format; the first level of the full RGBA one is the picture.
        names = sorted(n for n in os.listdir(out) if n.endswith(".png") and "_rgb_" not in n and "_a_" not in n)
        with open(os.path.join(out, next((n for n in names if "RGBA32" in n and "_0000" in n), names[0])), "rb") as f:
            png = f.read()
        blob += b"\0" * (-len(blob) % 4)
        doc["bufferViews"].append({"buffer": 0, "byteOffset": len(blob), "byteLength": len(png)})
        blob += png
        im["bufferView"], im["mimeType"] = len(doc["bufferViews"]) - 1, "image/png"
    for t in doc.get("textures", []):
        basis = (t.get("extensions") or {}).pop("KHR_texture_basisu", None)
        if basis:
            t["source"] = basis["source"]
    for key in ("extensionsUsed", "extensionsRequired"):
        if key in doc:
            doc[key] = [x for x in doc[key] if x != "KHR_texture_basisu"]
    if doc.get("buffers") and "uri" not in doc["buffers"][0]:
        doc["buffers"][0]["byteLength"] = len(blob)
    head = json.dumps(doc).encode()
    head, blob = head + b" " * (-len(head) % 4), blob + b"\0" * (-len(blob) % 4)
    out = os.path.join(tmp, "still.glb" if still else "whole.glb")
    with open(out, "wb") as f:
        f.write(struct.pack("<4sIIII", b"glTF", 2, 28 + len(head) + len(blob), len(head), 0x4E4F534A) + head + struct.pack("<II", len(blob), 0x004E4942) + blob)
    return out


def load(path, tmp, still=False):
    bpy.ops.wm.read_factory_settings(use_empty=True)
    bpy.context.scene.render.fps = 30
    ext = os.path.splitext(path)[1].lower()
    if ext in (".glb", ".gltf"):
        bpy.ops.import_scene.gltf(filepath=unpacked(path, tmp, still) if ext == ".glb" else path, disable_bone_shape=True)
    elif ext == ".stl":
        bpy.ops.wm.stl_import(filepath=path)
    elif ext == ".obj":
        bpy.ops.wm.obj_import(filepath=path)
    elif ext == ".fbx":
        # Not wm.fbx_import: it reads a material's metalness only from a file that names Blender as its creator, so another exporter's chrome came out white.
        bpy.ops.import_scene.fbx(filepath=path)
    else:
        raise SystemExit("no importer for " + path)
    for o in list(bpy.data.objects):
        if o.type in ("LIGHT", "CAMERA"):
            bpy.data.objects.remove(o)
    for o in bpy.data.objects:
        if o.type == "MESH" and not o.data.materials:
            o.data.materials.append(None)
    bpy.context.view_layer.update()
    print("LOADED", flush=True)


def as_filed():
    """The pose that the file holds: (object, bone or shape key) to its transform or weight, an object being its name, type and data. With clips in the scene the importer has left the bones posed by one of them, so they count as unposed."""
    out = {}
    for o in bpy.data.objects:
        key = (o.name, o.type, o.data.name if o.data else None)
        out[key, None] = o.matrix_basis.copy()
        for p in o.pose.bones if o.type == "ARMATURE" else ():
            out[key, p.name] = Matrix() if bpy.data.actions else p.matrix_basis.copy()
        for k in o.data.shape_keys.key_blocks if o.type == "MESH" and o.data.shape_keys else ():
            out[key, k.name] = k.value
    return out


def filed_object(key):
    """The object that as_filed saw as key. The importer names the objects of a file with clips and of the same file without them differently when a node, a mesh and a skin share a name, so an object of the same type and data stands in for a name that is now another's."""
    name, kind, data = key
    same = [o for o in bpy.data.objects if o.type == kind and (o.data.name if o.data else None) == data]
    return next((o for o in same if o.name == name), same[0] if data and same else None)


def cull_backs():
    """Leave out what an engine leaves out: the back of a face whose material is single-sided, which is glTF's default. Cycles draws it, so an inside-out part would look sound. Light in turn is stopped by backs alone, as in a shadow map: a closed part casts the same shadow, and an inside-out one shows its lit inside instead of a black hole. FBX does not say which materials are single-sided and stays as it is."""
    plain = None
    for o in bpy.data.objects:
        for slot in o.material_slots if o.type == "MESH" else ():
            if slot.material is None:
                if plain is None:
                    plain = bpy.data.materials.new("judge_plain")
                    plain.use_backface_culling = True
                    plain.node_tree.nodes["Principled BSDF"].inputs["Roughness"].default_value = 0.7
                slot.material = plain
    for m in bpy.data.materials:
        out = m.node_tree.get_output_node("CYCLES") if m.node_tree else None
        if not m.use_backface_culling or not out or not out.inputs["Surface"].is_linked:
            continue
        nt = m.node_tree
        path, geo, front, seen, light, either, mix, clear = (nt.nodes.new("ShaderNode" + t) for t in ("LightPath", "NewGeometry", "Math", "Math", "Math", "Math", "MixShader", "BsdfTransparent"))
        front.operation, seen.operation, light.operation, either.operation = "SUBTRACT", "MULTIPLY", "MULTIPLY", "ADD"
        front.inputs[0].default_value = 1
        for a, b in (
            (geo.outputs["Backfacing"], front.inputs[1]),
            (path.outputs["Is Camera Ray"], seen.inputs[0]), (geo.outputs["Backfacing"], seen.inputs[1]),
            (path.outputs["Is Shadow Ray"], light.inputs[0]), (front.outputs[0], light.inputs[1]),
            (seen.outputs[0], either.inputs[0]), (light.outputs[0], either.inputs[1]), (either.outputs[0], mix.inputs[0]),
            (out.inputs["Surface"].links[0].from_socket, mix.inputs[1]), (clear.outputs[0], mix.inputs[2]), (mix.outputs[0], out.inputs["Surface"]),
        ):  # fmt: skip
            nt.links.new(a, b)


def backs_seen(lo, hi, n=48):
    """Percent of the surface seen from five sides, all but below, that shows the back of a single-sided face, which neither an engine nor these pictures draw."""
    dg, sc = bpy.context.evaluated_depsgraph_get(), bpy.context.scene
    reach, hits, backs = float(np.linalg.norm(hi - lo)), 0, 0
    for axis, sign in ((0, -1), (0, 1), (1, -1), (1, 1), (2, 1)):
        u, v = (axis + 1) % 3, (axis + 2) % 3
        d = Vector((0, 0, 0))
        d[axis] = -sign
        for i in range(n * n):
            p = Vector((0, 0, 0))
            p[u], p[v] = lo[u] + (hi[u] - lo[u]) * (i % n + 0.5) / n, lo[v] + (hi[v] - lo[v]) * (i // n + 0.5) / n
            p[axis] = (hi if sign > 0 else lo)[axis] + sign * reach * 0.01
            ok, _, normal, face, ob, _ = sc.ray_cast(dg, p, d)
            if ok and ob.data.materials:
                hits += 1
                m = ob.data.materials[min(ob.data.polygons[face].material_index, len(ob.data.materials) - 1)]
                backs += bool(m and m.use_backface_culling and normal.dot(d) > 1e-3)
    return 100 * backs / max(1, hits)


def animated():
    for o in bpy.data.objects:
        for owner in (o, getattr(o.data, "shape_keys", None) if o.type == "MESH" else None):
            if owner and owner.animation_data:
                yield owner


def clips(task=""):
    """Clip name to a list of (owner, action, slot): NLA tracks named after the glTF animation, or an FBX's actions. The clips that the task names come first, then the file's order, or the alphabet for an FBX."""
    out = {}
    for owner in animated():
        for t in owner.animation_data.nla_tracks:
            for s in t.strips:
                out.setdefault(t.name, []).append((owner, s.action, s.action_slot))
    # The importer stacks the tracks in reverse.
    out = dict(reversed(out.items()))
    if not out:
        for act in bpy.data.actions:
            for owner in animated():
                slot = next((s for s in act.slots if s.target_id_type in ("UNSPECIFIED", owner.id_type) and (owner.animation_data.action != act or s == owner.animation_data.action_slot)), None)
                if slot:
                    # The importer calls the clip "walk" of a rig "rig|walk" or "rig|walk|BaseLayer", depending on the exporter.
                    name = [w for w in act.name.split("|") if w != "BaseLayer"][-1]
                    out.setdefault(name, []).append((owner, act, slot))
    return dict(sorted(out.items(), key=lambda kv: not any(w in task.lower() for w in re.findall(r"[a-z]{3,}", kv[0].lower()))))


def rest(filed):
    for owner in animated():
        ad = owner.animation_data
        ad.action = None
        for t in ad.nla_tracks:
            t.mute = True
    for (key, part), value in filed.items():
        o = filed_object(key)
        if o is None:
            continue
        if part is None:
            o.matrix_basis = value
        elif o.type == "ARMATURE":
            o.pose.bones[part].matrix_basis = value
        else:
            o.data.shape_keys.key_blocks[part].value = value
    bpy.context.scene.frame_set(0)


def play(parts, filed):
    rest(filed)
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
    # Cycles draws black what lies behind more see-through layers than this, 8 unless told otherwise; shells of fur, leaf cards and the faces left out below are all such layers, and an engine has no such limit.
    sc.cycles.transparent_max_bounces = 1024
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


def render(model, prefix, task=""):
    tmp, out = tempfile.mkdtemp(), {}
    try:
        load(model, tmp, still=True)
        filed = as_filed()
        rest(filed)
        if not model.lower().endswith(".fbx"):
            cull_backs()
        studio()
        sc = bpy.context.scene
        box = bounds()
        out["backs"] = round(backs_seen(*box), 1)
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
        out["clips"] = []
        load(model, tmp)
        found = list(clips(task).items())[:CLIPS]
        if found:
            if not model.lower().endswith(".fbx"):
                cull_backs()
            studio()
            sc = bpy.context.scene
            sc.cycles.samples = 16
        for n, (name, parts) in enumerate(found):
            play(parts, filed)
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
    tmp = tempfile.mkdtemp()
    try:
        load(model, tmp, still=True)
        filed = as_filed()
        load(model, tmp)
        rest(filed)
    finally:
        shutil.rmtree(tmp)
    bpy.ops.export_scene.gltf(filepath=out, export_format="GLB", export_yup=True, export_animation_mode="NLA_TRACKS" if any(o.animation_data.nla_tracks for o in animated()) else "ACTIONS", export_optimize_animation_size=False, export_rest_position_armature=False)


mode, model, target, *task = sys.argv[sys.argv.index("--") + 1 :]
(render if mode == "render" else convert)(os.path.abspath(model), os.path.abspath(target), *task)
