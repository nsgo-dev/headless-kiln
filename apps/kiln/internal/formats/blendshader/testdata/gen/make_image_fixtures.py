# Builds testdata/images, the fixtures of the images a .blend's materials sample, with the Blender that runs it, so they can be made again:
#
#   timeout 900 Blender -b --factory-startup --python make_image_fixtures.py -- <testdata/images dir>
#
# images_b52.blend has one object per case, each with a material whose Image Texture feeds a Principled BSDF: a two-tile UDIM image read from udim.1001.png and udim.1002.png, a three-frame image sequence read from seq.001.png to seq.003.png at scene frame 5 through a cycling and a held image user, a blank, UV grid and colour grid image Blender generates, in bytes and in float, a Non-Color normal map, one packed image read in each of several colour spaces, one with each alpha mode, and a movie, which kiln reports. saved/ holds the pictures Blender saves of its byte generated images; images_b52.glb is Blender's glTF export of the file; golden.json.gz holds, for each case, Cycles' EMIT bakes of a copy of the material whose output is an emission of what feeds each linked Principled input (and a tangent-space NORMAL bake for the normal map), rows bottom up, and the pixels of each float generated image as Blender's Python API gives them.
#
# Only Blender's Python API and what it gives back are used, so the fixtures record what Blender does without reference to its source code.
import bpy
import gzip
import json
import math
import os
import sys
import tempfile

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

ARGS = sys.argv[sys.argv.index("--") + 1 :]
OUT = os.path.abspath(ARGS[0])
TMP = tempfile.mkdtemp()


def reset():
    bpy.ops.wm.read_factory_settings(use_empty=True)
    sc = bpy.context.scene
    sc.render.engine = "CYCLES"
    sc.cycles.device = "CPU"
    sc.cycles.samples = 1
    sc.render.bake.margin = 0
    # Clearing fills the target opaque, so the target starts transparent and stays so where the bake leaves it.
    sc.render.bake.use_clear = False
    sc.frame_start, sc.frame_end = 1, 250


def q(v):
    return round(min(max(v, 0.0), 1.0) * 255) / 255


def write_png(path, w, h, fn, alpha=False):
    """Saves a byte PNG of fn's pixels at path, rows bottom up as Blender stores them."""
    img = bpy.data.images.new(os.path.basename(path), w, h, alpha=alpha)
    px = []
    for y in range(h):
        for x in range(w):
            px.extend(fn(x, y))
    img.pixels = px
    img.filepath_raw = path
    img.file_format = "PNG"
    img.save()
    bpy.data.images.remove(img)


def packed(name, path, colorspace, alpha_mode="STRAIGHT"):
    img = bpy.data.images.load(path, check_existing=False)
    img.name = name
    img.colorspace_settings.name = colorspace
    img.alpha_mode = alpha_mode
    img.pack()
    return img


def plane(name, loc, uvs=None):
    """A square of side 1 at loc, its UVs the unit square unless uvs gives each face's four corners."""
    faces = uvs or [[(0, 0), (1, 0), (1, 1), (0, 1)]]
    verts, polys = [], []
    for i, f in enumerate(faces):
        x0 = i * 1.2
        verts += [(x0, 0, 0), (x0 + 1, 0, 0), (x0 + 1, 1, 0), (x0, 1, 0)]
        polys.append([4 * i, 4 * i + 1, 4 * i + 2, 4 * i + 3])
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, [], polys)
    uv = me.uv_layers.new(name="UVMap")
    for p in me.polygons:
        for k, li in enumerate(p.loop_indices):
            uv.data[li].uv = faces[p.index][k]
    ob = bpy.data.objects.new(name, me)
    ob.location = loc
    bpy.context.scene.collection.objects.link(ob)
    return ob


def material(ob, name, img, interpolation="Linear", alpha=False, emission=False, normal=False):
    mat = bpy.data.materials.new(name)
    ob.data.materials.append(mat)
    nt = mat.node_tree
    p = next(n for n in nt.nodes if n.bl_idname == "ShaderNodeBsdfPrincipled")
    t = nt.nodes.new("ShaderNodeTexImage")
    t.image = img
    t.interpolation = interpolation
    if normal:
        nm = nt.nodes.new("ShaderNodeNormalMap")
        nt.links.new(t.outputs["Color"], nm.inputs["Color"])
        nt.links.new(nm.outputs["Normal"], p.inputs["Normal"])
    else:
        nt.links.new(t.outputs["Color"], p.inputs["Base Color"])
    if emission:
        nt.links.new(t.outputs["Color"], p.inputs["Emission Color"])
        p.inputs["Emission Strength"].default_value = 1.0
    if alpha:
        nt.links.new(t.outputs["Alpha"], p.inputs["Alpha"])
    return mat, t


def build():
    reset()
    cases = []
    x = 0

    def add(name, img, size, uvs=None, **kw):
        nonlocal x
        ob = plane(name, (x * 3, 0, 0), uvs)
        x += 1
        mat, t = material(ob, name, img, **kw)
        cases.append({"object": ob, "material": mat, "node": t, "size": size, "normal": kw.get("normal", False)})
        return t

    # A UDIM image of two tiles read from files beside the .blend, one face in each tile.
    write_png(os.path.join(OUT, "udim.1001.png"), 16, 16, lambda x, y: (q(x / 15), q(y / 15), q(0.2), 1))
    write_png(os.path.join(OUT, "udim.1002.png"), 16, 16, lambda x, y: (q(0.1), q(1 - x / 15), q(y / 15), 1))
    udim = bpy.data.images.load(os.path.join(OUT, "udim.1001.png"))
    udim.name = "udim"
    # Made tiled, the image finds its other tile beside the first and reads them all from udim.<UDIM>.png.
    udim.source = "TILED"
    add("udim", udim, (32, 32), uvs=[[(0.05, 0.05), (0.45, 0.05), (0.45, 0.95), (0.05, 0.95)], [(1.55, 0.05), (1.95, 0.05), (1.95, 0.95), (1.55, 0.95)]])

    # A sequence of three frames read from files beside the .blend, shown at scene frame 5 by a user that cycles from frame 1 and one that holds its last frame.
    for f in (1, 2, 3):
        write_png(os.path.join(OUT, "seq.%03d.png" % f), 8, 8, lambda x, y, f=f: (q(f / 4), q(x / 7), q(y / 7), 1))
    seq = bpy.data.images.load(os.path.join(OUT, "seq.001.png"))
    seq.name = "seq"
    seq.source = "SEQUENCE"
    for name, cyclic in (("seq_cyclic", True), ("seq_held", False)):
        t = add(name, seq, (8, 8))
        iu = t.image_user
        iu.frame_duration, iu.frame_start, iu.frame_offset, iu.use_cyclic = 3, 1, 0, cyclic
        iu.use_auto_refresh = True

    # Generated images, each baked at its own size and sampled at its pixels' centres.
    gens = []
    for name, kind, w, h, fl in (
        ("gen_blank", "BLANK", 16, 8, False),
        ("gen_uv", "UV_GRID", 100, 70, False),
        ("gen_color", "COLOR_GRID", 256, 128, False),
        ("gen_blank_f", "BLANK", 16, 8, True),
        ("gen_uv_f", "UV_GRID", 64, 48, True),
        ("gen_color_f", "COLOR_GRID", 128, 64, True),
    ):
        img = bpy.data.images.new(name, w, h, alpha=True, float_buffer=fl)
        img.generated_type = kind
        if kind == "BLANK":
            img.generated_color = (0.9, 0.3, 0.1, 1)
        add(name, img, (w, h), interpolation="Closest")
        gens.append(img)

    # A Non-Color normal map, which also feeds the emission so its colour is checked as data.
    def nrm(x, y):
        a, b = 0.6 * math.sin(2 * math.pi * x / 8), 0.6 * math.cos(2 * math.pi * y / 8)
        z = math.sqrt(max(1 - a * a - b * b, 0))
        return (q(a * 0.5 + 0.5), q(b * 0.5 + 0.5), q(z * 0.5 + 0.5), 1)

    write_png(os.path.join(TMP, "normal.png"), 8, 8, nrm)
    add("normal_map", packed("normal_map", os.path.join(TMP, "normal.png"), "Non-Color"), (8, 8), interpolation="Closest", emission=True, normal=True)

    # One picture read in each colour space.
    write_png(os.path.join(TMP, "probe.png"), 8, 8, lambda x, y: (q(x / 7), q(y / 7), q(((x * 3 + y) % 8) / 7), 1))
    for name, cs in (
        ("cs_srgb", "sRGB"),
        ("cs_noncolor", "Non-Color"),
        ("cs_linear", "Linear Rec.709"),
        ("cs_rec2020", "Linear Rec.2020"),
        ("cs_acescg", "ACEScg"),
        ("cs_aces", "ACES2065-1"),
        ("cs_p3", "Display P3"),
        ("cs_gamma22", "Gamma 2.2 Encoded Rec.709"),
        ("cs_rec1886", "Rec.1886"),
        ("cs_xyz", "Linear CIE-XYZ D65"),
        ("cs_agx_log", "AgX Log"),
    ):
        add(name, packed(name, os.path.join(TMP, "probe.png"), cs), (8, 8), interpolation="Closest")

    # One picture with varying alpha read with each alpha mode, its alpha feeding the Principled Alpha.
    write_png(os.path.join(TMP, "alpha.png"), 8, 8, lambda x, y: (q(x / 7), q(0.5), q(y / 7), q(((x + 8 * y) % 16) / 15)), alpha=True)
    for name, mode, cs in (
        ("alpha_straight", "STRAIGHT", "sRGB"),
        ("alpha_premul", "PREMUL", "sRGB"),
        ("alpha_packed", "CHANNEL_PACKED", "sRGB"),
        ("alpha_none", "NONE", "sRGB"),
        ("alpha_acescg", "STRAIGHT", "ACEScg"),
    ):
        add(name, packed(name, os.path.join(TMP, "alpha.png"), cs, mode), (8, 8), interpolation="Closest", alpha=True)

    # A movie, which kiln does not decode.
    movie = bpy.data.images.new("movie", 4, 4)
    movie.source = "MOVIE"
    movie.filepath = "//clip.mp4"
    add("movie", movie, (4, 4))

    bpy.context.scene.frame_set(5)
    return cases, gens


def bake(ob, mat, w, h, kind="EMIT", uv=""):
    ob.data.materials[0] = mat
    img = bpy.data.images.new("bake_" + mat.name, w, h, float_buffer=True, alpha=True)
    img.colorspace_settings.name = "Non-Color"
    img.generated_color = (0, 0, 0, 0)
    t = mat.node_tree.nodes.new("ShaderNodeTexImage")
    t.image = img
    for n in mat.node_tree.nodes:
        n.select = False
    t.select = True
    mat.node_tree.nodes.active = t
    for o in bpy.context.scene.objects:
        o.select_set(o == ob)
    bpy.context.view_layer.objects.active = ob
    if kind == "NORMAL":
        bpy.ops.object.bake(type="NORMAL", normal_space="TANGENT", margin=0, use_clear=False, uv_layer=uv)
    else:
        bpy.ops.object.bake(type=kind, margin=0, use_clear=False, uv_layer=uv)
    px = list(img.pixels)
    mat.node_tree.nodes.remove(t)
    bpy.data.images.remove(img)
    return [None if px[i * 4 + 3] < 0.5 else [round(v, 5) for v in px[i * 4 : i * 4 + 3]] for i in range(w * h)]


def routed(mat, sock):
    """A copy of mat whose output is an emission of what feeds the Principled input sock."""
    cp = mat.copy()
    nt = cp.node_tree
    p = next(n for n in nt.nodes if n.bl_idname == "ShaderNodeBsdfPrincipled")
    em = nt.nodes.new("ShaderNodeEmission")
    em.inputs["Strength"].default_value = 1.0
    nt.links.new(p.inputs[sock].links[0].from_socket, em.inputs["Color"])
    t = next(n for n in nt.nodes if n.bl_idname == "ShaderNodeTexImage")
    if t.outputs["Alpha"].is_linked:
        # Cycles unassociates an image's colour only while its alpha is used, as it is in the material; a strength of max(alpha, 1), always 1, keeps it used.
        mx = nt.nodes.new("ShaderNodeMath")
        mx.operation = "MAXIMUM"
        mx.inputs[1].default_value = 1.0
        nt.links.new(t.outputs["Alpha"], mx.inputs[0])
        nt.links.new(mx.outputs["Value"], em.inputs["Strength"])
    out =next(n for n in nt.nodes if n.bl_idname == "ShaderNodeOutputMaterial")
    nt.links.new(em.outputs["Emission"], out.inputs["Surface"])
    return cp


def main():
    os.makedirs(os.path.join(OUT, "saved"), exist_ok=True)
    cases, gens = build()
    bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "images_b52.blend"), compress=True, relative_remap=True)
    if os.path.exists(os.path.join(OUT, "images_b52.blend1")):
        # Saving over an earlier fixture leaves Blender's backup of it.
        os.remove(os.path.join(OUT, "images_b52.blend1"))
    bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "images_b52.glb"), export_format="GLB")
    golden = {"blender": bpy.app.version_string, "cases": [], "generated": {}}
    for img in gens:
        if img.is_float:
            golden["generated"][img.name] = {"width": img.size[0], "height": img.size[1], "pixels": [round(v, 6) for v in img.pixels]}
    for c in cases:
        ob, mat, (w, h) = c["object"], c["material"], c["size"]
        entries = []
        if ob.name != "movie" and ob.name != "cs_agx_log":
            uv = ""
            if ob.name == "udim":
                # Each face baked where kiln bakes its tile: its UVs moved by its tile's corner into the unit square.
                bk = ob.data.uv_layers.new(name="Bake")
                src = ob.data.uv_layers["UVMap"]
                for li in range(len(ob.data.loops)):
                    u, v = src.data[li].uv
                    bk.data[li].uv = (u - math.floor(u), v - math.floor(v))
                ob.data.uv_layers.active = ob.data.uv_layers["UVMap"]
                ob.data.uv_layers["UVMap"].active_render = True
                uv = "Bake"
            p = next(n for n in mat.node_tree.nodes if n.bl_idname == "ShaderNodeBsdfPrincipled")
            for s in p.inputs:
                if s.is_linked and s.name != "Normal" and s.type != "SHADER":
                    entries.append({"kind": "input", "input": s.name, "type": s.type, "texels": bake(ob, routed(mat, s.name), w, h, uv=uv)})
            if c["normal"]:
                entries.append({"kind": "normal", "texels": bake(ob, mat, w, h, "NORMAL")})
            ob.data.materials[0] = mat
        golden["cases"].append({"object": ob.name, "material": mat.name, "width": w, "height": h, "bakes": entries})
    with gzip.open(os.path.join(OUT, "golden.json.gz"), "wt") as f:
        json.dump(golden, f, separators=(",", ":"))
    # Blender's own pictures of its byte generated images, saved last since saving makes them files.
    for img in gens:
        if not img.is_float:
            img.filepath_raw = os.path.join(OUT, "saved", img.name + ".png")
            img.file_format = "PNG"
            img.save()


main()
