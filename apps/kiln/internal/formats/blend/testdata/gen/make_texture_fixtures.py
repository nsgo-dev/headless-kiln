# Builds testdata/deform/texture/texture_<suffix>.blend, objects whose Displace, Wave and Warp modifiers sample legacy textures: every procedural type, image textures over packed 8-bit and 16-bit PNG files in each alpha mode and in colour spaces of other primaries and transfer functions and the other formats kiln decodes (imagefiles.py), OpenEXR and Radiance HDR among them, tiled (UDIM) images across their tiles, an image sequence beside the .blend (textures/) at scene frame 5, generated images, a missing file and no image, with the Image texture's sampling settings, through every texture coordinate mode (Local, Global, Object, a bone, UV by name and the active UV map) and every Displace direction in local and global space; and texture_<suffix>.json, where Blender moves every vertex of each mesh object, in the object's own space and vertex order.
#
#   timeout 300 Blender -b --factory-startup --disable-autoexec --python make_texture_fixtures.py -- <testdata dir>/deform/texture <suffix>
import bmesh
import bpy
import json
import math
import os
import random
import struct
import sys
import tempfile
import zlib

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402
import imagefiles  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
rng = random.Random(23)
TMP = tempfile.mkdtemp()


def link(ob):
    scene.collection.objects.link(ob)
    return ob


def grid(name, n=11, size=1.3):
    """A bumpy n x n grid from -size to size, its vertices jittered off any pixel boundary, with the grid's UV map (UVMap, rendered) and a jittered one (Jitter, active)."""
    bm = bmesh.new()
    bm.loops.layers.uv.new("UVMap")
    bmesh.ops.create_grid(bm, x_segments=n, y_segments=n, size=size, calc_uvs=True)
    step = 2 * size / n
    for v in bm.verts:
        v.co.x += rng.uniform(-0.3, 0.3) * step
        v.co.y += rng.uniform(-0.3, 0.3) * step
        v.co.z = 0.15 * math.sin(2 * v.co.x) * math.cos(1.5 * v.co.y)
    me = bpy.data.meshes.new(name + "Mesh")
    bm.to_mesh(me)
    bm.free()
    jitter = me.uv_layers.new(name="Jitter")
    for l in jitter.data:
        l.uv = (rng.uniform(-0.1, 1.1), rng.uniform(-0.1, 1.1))
    me.uv_layers.active = jitter
    me.uv_layers["UVMap"].active_render = True
    for p in me.polygons:
        p.use_smooth = True
    return me


placed = [0]


def textured(name, kind, tex, **props):
    """An object of its own grid whose modifier of kind samples tex, with the settings props, placed on a row, turned and scaled so global coordinates and directions differ from local ones."""
    k = placed[0]
    placed[0] += 1
    ob = link(bpy.data.objects.new(name, grid(name)))
    ob.location = (3.5 * (k % 10), 3.5 * (k // 10), 0.2 * (k % 3))
    ob.rotation_euler = (0.2, -0.1, 0.3)
    ob.scale = (1.1, 0.9, 1.2)
    m = ob.modifiers.new(kind.title(), kind)
    m.texture = tex
    for key, val in props.items():
        setattr(m, key, val)
    return ob


def displaced(name, tex, **props):
    """An object displaced by tex: strength 0.6 about a midlevel of 0.4 along the normals unless props say otherwise."""
    props = {"strength": 0.6, "mid_level": 0.4, "direction": "NORMAL", **props}
    return textured(name, "DISPLACE", tex, **props)


def texture(name, kind, **props):
    tex = bpy.data.textures.new(name, kind)
    for key, val in props.items():
        setattr(tex, key, val)
    return tex


def write_png(path, w, h, pixels, depth=8, ctype=6):
    """Writes a PNG file of w x h pixels, top row first, each a tuple of channels from 0 to 1, as they are, without the colour management Blender's own saving applies."""
    chans = {0: 1, 2: 3, 4: 2, 6: 4}[ctype]
    top = (1 << depth) - 1
    raw = b""
    for y in range(h):
        raw += b"\0"
        for x in range(w):
            for c in pixels[y * w + x][:chans]:
                v = int(round(c * top))
                raw += bytes([v]) if depth == 8 else struct.pack(">H", v)

    def chunk(t, d):
        return struct.pack(">I", len(d)) + t + d + struct.pack(">I", zlib.crc32(t + d) & 0xFFFFFFFF)

    with open(path, "wb") as f:
        f.write(b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, depth, ctype, 0, 0, 0)) + chunk(b"IDAT", zlib.compress(raw)) + chunk(b"IEND", b""))


# An 8 x 6 picture of varied colours and alphas, a few pixels transparent, one fully.
W, H = 8, 6
PIX = []
for y in range(H):
    for x in range(W):
        a = 1.0 if (x + 2 * y) % 3 else (0.5 if x != 3 else 0.0)
        PIX.append((0.05 + 0.11 * x, 0.1 + 0.15 * y, ((3 * x + 5 * y) % 7) / 6.0, a))


def packed(name, depth=8, ctype=6, colorspace="sRGB", alpha="STRAIGHT"):
    """A PNG of PIX loaded and packed into the file with the colour space and alpha mode given, named by a path beside the .blend."""
    path = os.path.join(TMP, name + ".png")
    write_png(path, W, H, PIX, depth, ctype)
    img = bpy.data.images.load(path, check_existing=False)
    img.name = name
    img.colorspace_settings.name = colorspace
    img.alpha_mode = alpha
    img.pack()
    img.filepath = "//textures/%s.png" % name
    return img


def image_tex(name, img, **props):
    props.setdefault("use_interpolation", False)
    props.setdefault("extension", "EXTEND")
    tex = texture(name, "IMAGE", **props)
    tex.image = img
    return tex


def build_procedural():
    displaced("DispCloudsRGB", texture("CloudsColor", "CLOUDS", cloud_type="COLOR", noise_scale=0.5), direction="RGB_TO_XYZ")
    displaced("DispCloudsRGBGlobal", texture("CloudsColor2", "CLOUDS", cloud_type="COLOR", noise_scale=0.7, noise_basis="ORIGINAL_PERLIN"), direction="RGB_TO_XYZ", space="GLOBAL", texture_coords="GLOBAL")
    displaced("DispMarbleX", texture("Marble", "MARBLE", noise_scale=0.6, turbulence=3.0), direction="X", strength=-0.4)
    displaced("DispWoodYGlobal", texture("Wood", "WOOD", wood_type="RINGNOISE", noise_scale=0.4), direction="Y", space="GLOBAL")
    displaced("DispWoodZ", texture("Wood2", "WOOD", wood_type="BANDS", noise_basis_2="SAW"), direction="Z", mid_level=0.0)
    displaced("DispVoronoi", texture("Voronoi", "VORONOI", noise_scale=0.5, distance_metric="MANHATTAN", color_mode="POSITION"), direction="RGB_TO_XYZ", mid_level=0.5)
    displaced("DispMusgrave", texture("Musgrave", "MUSGRAVE", musgrave_type="RIDGED_MULTIFRACTAL", noise_scale=0.8, octaves=3.0))
    displaced("DispMagic", texture("Magic", "MAGIC", noise_depth=3, turbulence=3.0), direction="RGB_TO_XYZ", space="GLOBAL")
    displaced("DispDistorted", texture("Distorted", "DISTORTED_NOISE", noise_scale=0.6, distortion=1.5, noise_distortion="VORONOI_F1"))
    displaced("DispStucci", texture("Stucci", "STUCCI", stucci_type="WALL_OUT", noise_scale=0.3), direction="Z", space="GLOBAL")
    ramp = texture("BlendRamp", "BLEND", progression="RADIAL", use_color_ramp=True)
    els = ramp.color_ramp.elements
    els[0].color, els[1].color = (0.9, 0.1, 0.3, 1.0), (0.1, 0.8, 0.6, 1.0)
    els.new(0.4).color = (0.2, 0.2, 0.9, 1.0)
    displaced("DispBlendRamp", ramp, direction="RGB_TO_XYZ")
    displaced("DispClamped", texture("Clamped", "CLOUDS", contrast=2.5, intensity=1.3, use_clamp=True))
    displaced("DispNoTexture", None, direction="X")


def build_coords():
    clouds = texture("CoordClouds", "CLOUDS", noise_scale=0.6, cloud_type="COLOR")
    displaced("DispCoordLocal", clouds, texture_coords="LOCAL")
    displaced("DispCoordGlobal", clouds, texture_coords="GLOBAL")
    mapper = link(bpy.data.objects.new("TexMapper", None))
    mapper.location, mapper.rotation_euler, mapper.scale = (1.0, -0.5, 0.3), (0.4, 0.2, -0.6), (0.8, 1.3, 1.1)
    displaced("DispCoordObject", clouds, texture_coords="OBJECT", texture_coords_object=mapper)
    displaced("DispCoordObjectNone", clouds, texture_coords="OBJECT")
    arm = bpy.data.armatures.new("TexRig")
    rig = link(bpy.data.objects.new("TexRig", arm))
    rig.location = (-3, 2, 0)
    bpy.context.view_layer.objects.active = rig
    bpy.ops.object.mode_set(mode="EDIT")
    root = arm.edit_bones.new("Root")
    root.head, root.tail = (0, 0, 0), (0, 1, 0)
    tip = arm.edit_bones.new("Tip")
    tip.head, tip.tail, tip.parent = (0, 1, 0), (0.5, 2, 0.3), root
    bpy.ops.object.mode_set(mode="OBJECT")
    rig.pose.bones["Root"].rotation_mode = "XYZ"
    rig.pose.bones["Root"].rotation_euler = (0.3, 0.0, 0.5)
    rig.pose.bones["Tip"].location = (0.2, 0.1, -0.3)
    displaced("DispCoordBone", clouds, texture_coords="OBJECT", texture_coords_object=rig, texture_coords_bone="Tip")
    displaced("DispCoordUVNamed", clouds, texture_coords="UV", uv_layer="UVMap", direction="RGB_TO_XYZ")
    displaced("DispCoordUVActive", clouds, texture_coords="UV", direction="RGB_TO_XYZ")
    ob = displaced("DispGroupInvert", clouds, vertex_group="Fade", invert_vertex_group=True, direction="Z", space="GLOBAL")
    g = ob.vertex_groups.new(name="Fade")
    for v in ob.data.vertices:
        g.add([v.index], round(min(max((v.co.x + 1.3) / 2.6, 0), 1), 3), "REPLACE")


def build_images():
    b8 = packed("Rgba8")
    displaced("DispImage8", image_tex("Image8", b8), direction="RGB_TO_XYZ")
    displaced("DispImage8Premul", image_tex("Image8Premul", packed("Rgba8Premul", alpha="PREMUL")), direction="RGB_TO_XYZ")
    displaced("DispImage8Packed", image_tex("Image8Packed", packed("Rgba8Packed", alpha="CHANNEL_PACKED")), direction="RGB_TO_XYZ")
    displaced("DispImage8None", image_tex("Image8None", packed("Rgba8None", alpha="NONE")), direction="RGB_TO_XYZ")
    displaced("DispImage8DataNone", image_tex("Image8DataNone", packed("Rgba8DataNone", colorspace="Non-Color", alpha="NONE")), direction="RGB_TO_XYZ")
    displaced("DispImage8Data", image_tex("Image8Data", packed("Rgba8Data", colorspace="Non-Color", alpha="PREMUL")), direction="X")
    displaced("DispImageRGB8", image_tex("ImageRGB8", packed("Rgb8", ctype=2)), direction="RGB_TO_XYZ")
    displaced("DispImageGray", image_tex("ImageGray", packed("Gray8", ctype=0)), direction="Z")
    displaced("DispImageGrayAlpha", image_tex("ImageGrayAlpha", packed("GrayAlpha8", ctype=4)), direction="Z")
    displaced("DispImage16", image_tex("Image16", packed("Rgba16", depth=16)), direction="RGB_TO_XYZ")
    displaced("DispImage16Premul", image_tex("Image16Premul", packed("Rgba16Premul", depth=16, alpha="PREMUL")), direction="RGB_TO_XYZ")
    displaced("DispImage16Packed", image_tex("Image16Packed", packed("Rgba16Packed", depth=16, alpha="CHANNEL_PACKED")), direction="RGB_TO_XYZ")
    displaced("DispImage16None", image_tex("Image16None", packed("Rgba16None", depth=16, alpha="NONE")), direction="RGB_TO_XYZ")
    displaced("DispImage16Data", image_tex("Image16Data", packed("Rgba16Data", depth=16, colorspace="Non-Color")), direction="RGB_TO_XYZ")
    displaced("DispImage16Linear", image_tex("Image16Linear", packed("Rgba16Linear", depth=16, colorspace="Linear Rec.709")), direction="RGB_TO_XYZ")
    # The Image texture's own settings, over the 8-bit picture.
    displaced("DispImageInterp", image_tex("ImageInterp", b8, use_interpolation=True, filter_size=1.4), direction="RGB_TO_XYZ")
    displaced("DispImageClip", image_tex("ImageClip", b8, extension="CLIP"), direction="X")
    displaced("DispImageRepeat", image_tex("ImageRepeat", b8, extension="REPEAT", repeat_x=2, repeat_y=3, use_mirror_x=True), direction="RGB_TO_XYZ")
    displaced("DispImageChecker", image_tex("ImageChecker", b8, extension="CHECKER", use_checker_odd=False, use_checker_even=True, checker_distance=0.2), direction="RGB_TO_XYZ")
    displaced("DispImageCrop", image_tex("ImageCrop", b8, crop_min_x=0.2, crop_max_x=0.8, crop_min_y=-0.2, crop_max_y=0.7), direction="RGB_TO_XYZ")
    displaced("DispImageFlip", image_tex("ImageFlip", b8, use_flip_axis=True, extension="CLIP_CUBE"), direction="RGB_TO_XYZ")
    displaced("DispImageCalcAlpha", image_tex("ImageCalcAlpha", b8, use_calculate_alpha=True, invert_alpha=True, use_interpolation=True), direction="X")
    displaced("DispImageNoAlpha", image_tex("ImageNoAlpha", b8, use_alpha=False, intensity=1.2, contrast=0.8, saturation=1.5), direction="RGB_TO_XYZ")
    displaced("DispImageUV", image_tex("ImageUV", b8, extension="REPEAT"), texture_coords="UV", uv_layer="Jitter", direction="RGB_TO_XYZ", space="GLOBAL")
    # Generated images, a file that is not there and no image at all.
    gen = bpy.data.images.new("GenByte", 6, 4, alpha=True, float_buffer=False)
    gen.generated_color = (0.6, 0.3, 0.1, 0.5)
    displaced("DispGenByte", image_tex("GenByte", gen), direction="RGB_TO_XYZ")
    gen = bpy.data.images.new("GenFloat", 6, 4, alpha=True, float_buffer=True)
    gen.generated_color = (0.6, 0.3, 0.1, 0.5)
    displaced("DispGenFloat", image_tex("GenFloat", gen), direction="RGB_TO_XYZ")
    gen = bpy.data.images.new("GenGrid", 64, 64, alpha=True, float_buffer=False)
    gen.generated_type = "UV_GRID"
    displaced("DispGenGrid", image_tex("GenGrid", gen), direction="Z")
    missing = bpy.data.images.load(os.path.join(TMP, "Rgba8.png"), check_existing=False)
    missing.name = "Missing"
    missing.filepath = "//textures/missing.png"
    missing.reload()
    displaced("DispImageMissing", image_tex("ImageMissing", missing), direction="RGB_TO_XYZ")
    displaced("DispImageNone", texture("ImageNone", "IMAGE"), direction="X")


def build_formats():
    """The picture in each other format kiln decodes (imagefiles), packed."""
    for suffix, path in imagefiles.write_all(TMP, "Formats", W, H, PIX).items():
        img = bpy.data.images.load(path, check_existing=False)
        name = "Format" + "".join(p.title() for p in reversed(suffix.split(".")))
        img.name = name
        img.pack()
        img.filepath = "//textures/formats.%s" % suffix
        displaced("Disp" + name, image_tex(name, img), direction="RGB_TO_XYZ")


# A float picture beyond 0 and 1, below 0 in places, with alphas from 0.35 to 1.
FPIX = [(-0.6 + 0.4 * x, 2.4 - 0.45 * y, 0.3 * ((x * y) % 5), 1.0 if (x + y) % 4 else 0.35 + 0.05 * x) for y in range(H) for x in range(W)]


def build_float():
    """The float picture as OpenEXR and Radiance HDR files (imagefiles.FLOAT), packed, OpenEXR also with straight alpha."""
    for suffix, path in imagefiles.write_all(TMP, "Float", W, H, FPIX, imagefiles.FLOAT).items():
        for alpha in ("", "Straight"):
            if alpha and suffix != "exr":
                continue
            img = bpy.data.images.load(path, check_existing=False)
            name = "Float" + suffix.title() + alpha
            img.name = name
            if alpha:
                img.alpha_mode = "STRAIGHT"
            img.pack()
            img.filepath = "//textures/float.%s" % suffix
            displaced("Disp" + name, image_tex(name, img), direction="RGB_TO_XYZ")


def tile_picture(k):
    """PIX recoloured for tile k, so each tile of a tiled image differs."""
    return [((r + 0.3 * k) % 1.0, (g + 0.17 * k) % 1.0, (b + 0.41 * k) % 1.0, a) for (r, g, b, a) in PIX]


def tiled(name, tiles):
    """A tiled (UDIM) image of the given tiles, each a picture of its own, packed."""
    for i, n in enumerate(tiles):
        write_png(os.path.join(TMP, "%s.%d.png" % (name, n)), W, H, tile_picture(i + 1))
    img = bpy.data.images.load(os.path.join(TMP, "%s.%d.png" % (name, tiles[0])), check_existing=False)
    img.source = "TILED"
    img.filepath = os.path.join(TMP, "%s.<UDIM>.png" % name)
    img.reload()
    img.name = name
    assert sorted(t.number for t in img.tiles) == sorted(tiles), [t.number for t in img.tiles]
    img.pack()
    img.filepath = "//textures/%s.<UDIM>.png" % name
    return img


def wide(ob):
    """Gives ob's mesh a UV map Wide that spreads the grid's from -0.5 to 2.5, over the tiles of a tiled image and past them."""
    me = ob.data
    w = me.uv_layers.new(name="Wide")
    for i, l in enumerate(me.uv_layers["UVMap"].data):
        w.data[i].uv = (3 * l.uv[0] - 0.5, 3 * l.uv[1] - 0.5)
    return ob


def build_tiles():
    """Tiled images sampled by UV across their tiles with each extension, one without tile 1001."""
    img = tiled("Tiles", [1001, 1002, 1011, 1012])
    for ext in ("EXTEND", "CLIP", "REPEAT", "CHECKER"):
        wide(displaced("DispTiles" + ext.title(), image_tex("Tiles" + ext.title(), img, extension=ext), texture_coords="UV", uv_layer="Wide", direction="RGB_TO_XYZ"))
    wide(displaced("DispTilesInterp", image_tex("TilesInterp", img, use_interpolation=True, extension="REPEAT"), texture_coords="UV", uv_layer="Wide", direction="RGB_TO_XYZ"))
    wide(displaced("DispTilesCrop", image_tex("TilesCrop", img, crop_min_x=0.5, crop_max_x=1.5), texture_coords="UV", uv_layer="Wide", direction="RGB_TO_XYZ"))
    displaced("DispTilesLocal", image_tex("TilesLocal", img), direction="RGB_TO_XYZ")
    no1001 = tiled("TilesNo1001", [1002, 1011])
    wide(displaced("DispTilesNo1001", image_tex("TilesNo1001", no1001), texture_coords="UV", uv_layer="Wide", direction="RGB_TO_XYZ"))


# The scene frame the fixture is evaluated at, which picks the frames of its image sequences.
FRAME = 5


def build_sequence():
    """An image sequence beside the .blend (textures/seq_0001.png to seq_0004.png), shown through Image textures of different frame settings at FRAME, one showing a frame that has no file."""
    seq_dir = os.path.join(OUT, "textures")
    os.makedirs(seq_dir, exist_ok=True)
    for f in range(1, 5):
        write_png(os.path.join(seq_dir, "seq_%04d.png" % f), W, H, tile_picture(f))
    img = bpy.data.images.load(os.path.join(seq_dir, "seq_0001.png"), check_existing=False)
    img.source = "SEQUENCE"
    img.name = "Sequence"
    img.filepath = "//textures/seq_0001.png"
    for name, duration, start, offset, cyclic in (("Held", 3, 1, 0, False), ("Cyclic", 3, 2, 1, True), ("Offset", 4, 1, -1, False), ("Late", 4, 4, 5, False)):
        tex = image_tex("Seq" + name, img)
        u = tex.image_user
        u.frame_duration, u.frame_start, u.frame_offset, u.use_cyclic = duration, start, offset, cyclic
        displaced("DispSeq" + name, tex, direction="RGB_TO_XYZ")


def build_colorspaces():
    """16-bit pictures in colour spaces of other primaries and transfer functions, which Blender takes to scene linear on load, and an OpenEXR one in ACEScg."""
    for cs in ("Linear Rec.2020", "ACEScg", "ACES2065-1", "Display P3", "Gamma 2.2 Encoded Rec.709", "Rec.1886", "Gamma 2.2 Encoded AdobeRGB", "Linear CIE-XYZ D65"):
        name = "Image16" + "".join(c for c in cs.title() if c.isalnum())
        displaced("Disp" + name, image_tex(name, packed(name, depth=16, colorspace=cs)), direction="RGB_TO_XYZ")
    path = imagefiles.write_all(TMP, "FloatCS", W, H, FPIX, {"exr": imagefiles.FLOAT["exr"]})["exr"]
    img = bpy.data.images.load(path, check_existing=False)
    img.name = "FloatExrAcescg"
    img.colorspace_settings.name = "ACEScg"
    img.pack()
    img.filepath = "//textures/float_acescg.exr"
    displaced("DispFloatExrAcescg", image_tex("FloatExrAcescg", img), direction="RGB_TO_XYZ")


def build_wave_warp():
    clouds = texture("WaveClouds", "CLOUDS", noise_scale=0.45, cloud_type="COLOR")
    wave = {"height": 0.5, "width": 1.6, "narrowness": 1.2, "speed": 0.0, "start_position_x": -0.4}
    textured("WaveTexLocal", "WAVE", clouds, **wave)
    textured("WaveTexGlobalNormal", "WAVE", texture("WaveMarble", "MARBLE", noise_scale=0.5), texture_coords="GLOBAL", use_normal=True, **wave)
    mapper = link(bpy.data.objects.new("WaveMapper", None))
    mapper.location, mapper.rotation_euler, mapper.scale = (-0.5, 0.8, 0.0), (0.0, 0.5, 0.9), (1.2, 0.7, 1.0)
    textured("WaveTexObject", "WAVE", clouds, texture_coords="OBJECT", texture_coords_object=mapper, use_cyclic=False, **wave)
    b8 = bpy.data.images["Rgba8"]
    textured("WaveTexImageUV", "WAVE", image_tex("WaveImage", b8, extension="REPEAT"), texture_coords="UV", uv_layer="UVMap", **wave)
    for name, tex, props in (("WarpTexLocal", clouds, {}), ("WarpTexImageUV", image_tex("WarpImage", b8, use_interpolation=True), {"texture_coords": "UV"}), ("WarpTexGlobal", texture("WarpWood", "WOOD", noise_scale=0.3), {"texture_coords": "GLOBAL", "falloff_type": "SMOOTH", "falloff_radius": 2.5})):
        ob = textured(name, "WARP", tex, **props)
        bpy.context.view_layer.update()
        src = link(bpy.data.objects.new(name + "From", None))
        src.location = ob.matrix_world.translation
        dst = link(bpy.data.objects.new(name + "To", None))
        dst.location = ob.matrix_world.translation + __import__("mathutils").Vector((0.3, -0.2, 0.6))
        dst.rotation_euler = (0.2, 0.0, 0.5)
        m = ob.modifiers["Warp"]
        m.object_from, m.object_to, m.strength = src, dst, 0.9


def deformed(ob):
    deps = bpy.context.evaluated_depsgraph_get()
    ev = ob.evaluated_get(deps)
    me = ev.to_mesh()
    out = [[round(x, 6) + 0.0 for x in v.co] for v in me.vertices]
    ev.to_mesh_clear()
    return out


build_procedural()
build_coords()
build_images()
build_formats()
build_wave_warp()
build_float()
build_tiles()
build_sequence()
build_colorspaces()
scene.frame_set(FRAME)
os.makedirs(OUT, exist_ok=True)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "texture_%s.blend" % SUFFIX), compress=True, relative_remap=False)
# The sequence's frames are found relative to the saved .blend, so Blender's result is read from the saved file.
bpy.ops.wm.open_mainfile(filepath=os.path.join(OUT, "texture_%s.blend" % SUFFIX), load_ui=False)
truth = {"blender": bpy.app.version_string, "deformed": {ob.name: deformed(ob) for ob in bpy.context.scene.objects if ob.type == "MESH"}}
with open(os.path.join(OUT, "texture_%s.json" % SUFFIX), "w") as f:
    json.dump(truth, f, separators=(",", ":"))
    f.write("\n")
