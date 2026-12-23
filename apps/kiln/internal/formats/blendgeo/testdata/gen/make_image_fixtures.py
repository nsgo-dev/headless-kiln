# Builds testdata/images/image_b52.blend, a grid whose Geometry Nodes modifier samples packed images, 8- and 16-bit and in every colour and alpha mode it tests and in the other formats kiln decodes (imagefiles.py), OpenEXR and Radiance HDR among them, tiled (UDIM) images, an image whose file is missing, and an image sequence beside the .blend with Image Texture at every interpolation and extension, reads them with Image Info, and picks them with the Image input and the Image socket; and image_b52.json, the attributes Blender evaluates.
#
#   timeout 300 Blender -b --factory-startup --disable-autoexec --python make_image_fixtures.py -- <testdata dir>/images
import os
import struct
import sys
import zlib

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import imagefiles  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
os.makedirs(OUT, exist_ok=True)
gnlib.reset()
W, H = 5, 3


def write_png16(path):
    """A W by H 16-bit RGBA PNG whose channels vary in all their bits, which Blender reads into a float buffer."""
    rows = b""
    for y in range(H):
        rows += b"\0"
        for x in range(W):
            i = (H - 1 - y) * W + x
            for c in ((i * 13627) % 65536, (i * 25931 + 10240) % 65536, (i * 4391 + 51200) % 65536, 65535 - i * 3851):
                rows += struct.pack(">H", c)

    def chunk(kind, data):
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))

    with open(path, "wb") as f:
        f.write(b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", W, H, 16, 6, 0, 0, 0)) + chunk(b"IDAT", zlib.compress(rows)) + chunk(b"IEND", b""))


def make_image(name, colorspace, alpha_mode="STRAIGHT", depth="8", alpha=True):
    """A W by H PNG with varied colours and, unless alpha is false, alphas, of depth bits a channel, packed into the .blend."""
    path = os.path.join(OUT, name + ".png")
    if depth == "16":
        write_png16(path)
        return load_packed(path, colorspace, alpha_mode)
    img = bpy.data.images.new(name, W, H, alpha=alpha)
    px = []
    for y in range(H):
        for x in range(W):
            i = y * W + x
            px += [((i * 53) % 256) / 255, ((i * 101 + 40) % 256) / 255, ((i * 17 + 200) % 256) / 255, (255 - i * 15) / 255]
    img.pixels = px
    img.filepath_raw = path
    img.file_format = "PNG"
    img.save()
    bpy.data.images.remove(img)
    return load_packed(path, colorspace, alpha_mode)


def load_packed(path, colorspace, alpha_mode):
    """Loads the PNG at path, packs it into the .blend and deletes the file."""
    img = bpy.data.images.load(path)
    img.pack()
    os.remove(path)
    img.colorspace_settings.name = colorspace
    img.alpha_mode = alpha_mode
    return img


srgb = make_image("Swatch", "sRGB")
data = make_image("Data", "Non-Color")
premul = make_image("Premul", "sRGB", "PREMUL")
deep = make_image("Deep", "sRGB", depth="16")
packed = make_image("Packed", "sRGB", "CHANNEL_PACKED")
opaque = make_image("Opaque", "sRGB", "NONE")
rgb = make_image("Rgb", "sRGB", alpha=False)

# The picture in each other format kiln decodes (imagefiles), packed, each read as straight sRGB.
formats = {}
for suffix, path in imagefiles.write_all(os.path.join(OUT, "tmp"), "formats", W, H, [((i * 53) % 256 / 255, (i * 101 + 40) % 256 / 255, (i * 17 + 200) % 256 / 255, (255 - i * 15) / 255) for i in range(W * H)]).items():
    img = bpy.data.images.load(path)
    img.pack()
    os.remove(path)
    img.name = "Format" + "".join(p.title() for p in reversed(suffix.split(".")))
    formats[img.name] = img
# A float picture beyond 0 and 1, below 0 in places, with alphas below 1, as OpenEXR and Radiance HDR files (imagefiles.FLOAT), packed.
fpix = [(-0.6 + 0.5 * (i % W), 2.4 - 0.7 * (i // W), 0.3 * (i % 4), 1.0 if i % 3 else 0.4 + 0.03 * i) for i in range(W * H)]
for suffix, path in imagefiles.write_all(os.path.join(OUT, "tmp"), "float", W, H, fpix, imagefiles.FLOAT).items():
    img = bpy.data.images.load(path)
    img.pack()
    os.remove(path)
    img.name = "Float" + suffix.title()
    formats[img.name] = img
os.rmdir(os.path.join(OUT, "tmp"))
# Tiled (UDIM) images, packed, one with tile 1001 and one without, each tile a solid colour of its own.
def make_tiled(name, tiles):
    for k, n in enumerate(tiles):
        img = bpy.data.images.new("%s%d" % (name, n), 2, 2, alpha=True)
        img.pixels = [0.2 + 0.3 * k, 0.7 - 0.2 * k, 0.1 * (n % 7), 0.9] * 4
        img.filepath_raw = os.path.join(OUT, "%s.%d.png" % (name, n))
        img.file_format = "PNG"
        img.save()
        bpy.data.images.remove(img)
    img = bpy.data.images.load(os.path.join(OUT, "%s.%d.png" % (name, tiles[0])))
    img.source = "TILED"
    img.filepath = os.path.join(OUT, "%s.<UDIM>.png" % name)
    img.reload()
    assert sorted(t.number for t in img.tiles) == sorted(tiles)
    img.pack()
    for n in tiles:
        os.remove(os.path.join(OUT, "%s.%d.png" % (name, n)))
    img.name = name
    return img


tiles = make_tiled("Tiles", [1001, 1002, 1011])
tiles_late = make_tiled("TilesLate", [1002, 1011])

# An image whose file is not there, which Blender samples as zero.
missing = make_image("Missing", "sRGB")
missing.unpack(method="REMOVE")
missing.filepath = "//files/missing.png"
missing.reload()

# An image sequence of three solid frames beside the .blend, frame f red f/10.
os.makedirs(os.path.join(OUT, "files"), exist_ok=True)
for f in (1, 2, 3):
    img = bpy.data.images.new("Frame%d" % f, 2, 2, alpha=True)
    img.pixels = [f / 10, 0.5, 0.25, 1] * 4
    img.filepath_raw = os.path.join(OUT, "files", "seq_%04d.png" % f)
    img.file_format = "PNG"
    img.save()
    bpy.data.images.remove(img)
seq = bpy.data.images.load(os.path.join(OUT, "files", "seq_0001.png"))
seq.source = "SEQUENCE"

me = gnlib.grid_mesh("Images")
uvs = []
for i in range(64):
    u = -0.4 + 1.8 * ((i * 37) % 64) / 63
    v = -0.4 + 1.8 * ((i * 11) % 64) / 63
    uvs.append((u, v, 0.0))
gnlib.set_attribute(me, "uv0", "FLOAT_VECTOR", "POINT", uvs)
ob = gnlib.add_object("Images", me)
t = gnlib.Tree("Images")
picture = t.t.interface.new_socket("Picture", in_out="INPUT", socket_type="NodeSocketImage")
uv = t.node("GeometryNodeInputNamedAttribute", data_type="FLOAT_VECTOR")
uv.inputs["Name"].default_value = "uv0"


def image_input(img):
    n = t.node("GeometryNodeInputImage")
    n.image = img
    return n.outputs[0]


def texture(name, img, interp="Linear", ext="REPEAT", vector=True, frame=None):
    n = t.node("GeometryNodeImageTexture", interpolation=interp, extension=ext)
    if isinstance(img, bpy.types.NodeSocket):
        t.link(img, n.inputs["Image"])
    else:
        n.inputs["Image"].default_value = img
    if vector:
        t.link(uv.outputs["Attribute"], n.inputs["Vector"])
    if frame is not None:
        n.inputs["Frame"].default_value = frame
    t.output(name + "_c", n.outputs["Color"], "NodeSocketColor")
    t.output(name + "_a", n.outputs["Alpha"], "NodeSocketFloat")


for interp in ("Linear", "Closest", "Cubic"):
    for ext in ("REPEAT", "EXTEND", "CLIP", "MIRROR"):
        texture("%s_%s" % (interp.lower(), ext.lower()), srgb, interp, ext)
texture("data", data)
texture("data_cubic", data, "Cubic", "EXTEND")
texture("premul", premul)
texture("deep", deep)
texture("deep_closest", deep, "Closest")
texture("packed", packed)
texture("opaque", opaque)
texture("rgb", rgb)
for f in (0, 1, 3, 4):
    texture("seq%d" % f, seq, "Closest", frame=f)
texture("input", image_input(srgb), "Closest")
texture("socket", t.gin.outputs["Picture"])
texture("position", srgb, vector=False)
texture("frame", srgb, frame=3)
texture("none", None)
texture("missing", missing)
texture("tiles", tiles, "Closest")
texture("tiles_clip", tiles, "Closest", "CLIP")
texture("tiles_late", tiles_late, "Closest")
for name, img in formats.items():
    texture(name.lower(), img, "Closest")
for name, img, frame in (("info", image_input(srgb), 0), ("info_none", None, 0), ("info_seq", seq, 2), ("info_seq0", seq, 0), ("info_opaque", opaque, 0), ("info_rgb", rgb, 0), ("info_exr", formats["FloatExr"], 0), ("info_hdr", formats["FloatHdr"], 0), ("info_tiles", tiles_late, 0)):
    n = t.node("GeometryNodeImageInfo")
    n.inputs["Frame"].default_value = frame
    if isinstance(img, bpy.types.NodeSocket):
        t.link(img, n.inputs["Image"])
    elif img is not None:
        n.inputs["Image"].default_value = img
    for o, st in (("Width", "NodeSocketInt"), ("Height", "NodeSocketInt"), ("Has Alpha", "NodeSocketBool"), ("Frame Count", "NodeSocketInt"), ("FPS", "NodeSocketFloat")):
        t.output("%s_%s" % (name, o.lower().replace(" ", "_")), n.outputs[o], st)
md = t.attach(ob)
getattr(md.properties.inputs, picture.identifier).value = data
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "image_b52.blend"), compress=True)
bpy.ops.file.make_paths_relative()
bpy.ops.wm.save_mainfile(compress=True)
gnlib.record(os.path.join(OUT, "image_b52.json"))
