# Builds testdata/formats/: ramp images in the formats kiln reads beyond PNG and JPEG (TGA raw and run-length encoded, DPX, Cineon, IRIS and AVIF written by Blender, and an uncompressed DDS, a PSD with its merged composite and DPX, Cineon and IRIS in layouts Blender does not write, written here byte by byte from their specifications), formats_b52.blend, a quad for each whose material draws the image as its base colour and alpha, formats_b52.glb, Blender's glTF export of it, and formats_b52_pixels.json, the pixels Blender reads from the DPX, Cineon, IRIS and AVIF files:
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_formats_fixtures.py -- <testdata dir>
import bpy
import json
import os
import struct
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

OUT = os.path.join(sys.argv[sys.argv.index("--") + 1 :][0], "formats")
os.makedirs(OUT, exist_ok=True)

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
sc = bpy.context.scene

# The ramp, rows top down as the files store them: red across, green down, blue fixed, and alpha (where the format keeps it) falling across.
W, H = 8, 4


def texel(x, y):
    return (round(255 * x / (W - 1)), round(255 * y / (H - 1)), 96, 255 - 28 * x)


rows = [[texel(x, y) for x in range(W)] for y in range(H)]


def write(name, data):
    with open(os.path.join(OUT, name), "wb") as f:
        f.write(data)


# An uncompressed 32-bit DDS: DDS_HEADER with DDPF_RGB | DDPF_ALPHAPIXELS and the masks of B, G, R, A bytes in memory.
pf = struct.pack("<II4sIIIII", 32, 0x41, b"\0\0\0\0", 32, 0x00FF0000, 0x0000FF00, 0x000000FF, 0xFF000000)
hdr = struct.pack("<IIIIIII", 124, 0x100F, H, W, W * 4, 0, 0) + b"\0" * 44 + pf + struct.pack("<IIIII", 0x1000, 0, 0, 0, 0)
write("dds_ramp.dds", b"DDS " + hdr + bytes(c for row in rows for (r, g, b, a) in row for c in (b, g, r, a)))

# A PSD of the merged composite alone: no colour mode data, image resources or layers, and the raw planes of red, green, blue and alpha.
psd = b"8BPS" + struct.pack(">H6xHIIHH", 1, 4, H, W, 8, 3) + struct.pack(">III", 0, 0, 0) + struct.pack(">H", 0)
psd += bytes(row[x][ch] for ch in range(4) for row in rows for x in range(W))
write("psd_ramp.psd", psd)

# The TGAs, saved by Blender from the ramp, whose pixels run bottom up.
src = bpy.data.images.new("ramp_src", W, H, alpha=True)
src.pixels = [c / 255 for y in reversed(range(H)) for x in range(W) for c in rows[y][x]]
for name, fmt in (("ramp_raw.tga", "TARGA_RAW"), ("ramp_rle.tga", "TARGA")):
    src.filepath_raw = os.path.join(OUT, name)
    src.file_format = fmt
    src.save()
bpy.data.images.remove(src)

# DPX, Cineon, IRIS and AVIF files Blender writes from the ramp, through the render settings that pick their bit depth and channels.
sc.view_settings.view_transform = "Standard"
src = bpy.data.images.new("ramp_src", W, H, alpha=True)
src.pixels = [c / 255 for y in reversed(range(H)) for x in range(W) for c in rows[y][x]]
for name, fmt, mode, depth in (
    ("ramp8.dpx", "DPX", "RGBA", "8"),
    ("ramp10.dpx", "DPX", "RGB", "10"),
    ("ramp12.dpx", "DPX", "RGBA", "12"),
    ("ramp_bw10.dpx", "DPX", "BW", "10"),
    ("ramp.cin", "CINEON", "RGB", None),
    ("ramp.rgb", "IRIS", "RGBA", None),
    ("ramp.avif", "AVIF", "RGBA", "8"),
    ("ramp10.avif", "AVIF", "RGBA", "10"),
    ("ramp12.avif", "AVIF", "RGB", "12"),
    ("ramp_bw.avif", "AVIF", "BW", "8"),
):
    s = sc.render.image_settings
    s.file_format, s.color_mode = fmt, mode
    if depth:
        s.color_depth = depth
    path = os.path.join(OUT, name)
    src.save_render(path, scene=sc)
    if fmt == "DPX":
        # DPX keeps the path it was saved to in its header's file name; keep the base name alone.
        with open(path, "r+b") as f:
            f.seek(36)
            f.write(name.encode().ljust(100, b"\0"))
bpy.data.images.remove(src)


# Files written here byte by byte from their specifications, in layouts Blender does not write: a big-endian DPX of 10-bit RGB filled by method B (two spare bits at the top of each word), a little-endian DPX of 16-bit luma, a Cineon whose largest code is a density of 1.0 rather than 2.048, and an uncompressed IRIS of 16-bit grey and alpha.
def dpx(name, order, desc, bits, packing, codes):
    hdr = bytearray(2048)
    struct.pack_into(order + "4sI8sI", hdr, 0, b"SDPX" if order == ">" else b"XPDS", 2048, b"V2.0", 2048 + len(codes))
    struct.pack_into(order + "HHII", hdr, 768, 0, 1, W, H)
    struct.pack_into(order + "IIfIfBBBBHHIII", hdr, 780, 0, 0, 0.0, (1 << bits) - 1, 0.0, desc, 2, 2, bits, packing, 0, 2048, 0, 0)
    write(name, bytes(hdr) + codes)


def ten(v, x):
    """A 10-bit code from byte v, its low bits varying across."""
    return v * 4 + x % 4


words = b""
for y in range(H):
    for x in range(W):
        r, g, b, _ = rows[y][x]
        words += struct.pack(">I", ten(r, x) << 20 | ten(g, x) << 10 | ten(b, x))
dpx("dpx_be10b.dpx", ">", 50, 10, 2, words)
dpx("dpx_luma16.dpx", "<", 6, 16, 0, b"".join(struct.pack("<H", rows[y][x][0] * 257 ^ x * 3) for y in range(H) for x in range(W)))

cin = bytearray(2048)
struct.pack_into(">IIIIII8s", cin, 0, 0x802A5FD7, 2048, 1024, 1024, 0, 2048 + 4 * W * H, b"V4.5")
struct.pack_into(">BB", cin, 192, 0, 3)
for ch in range(3):
    struct.pack_into(">BBBBIIffff", cin, 196 + 28 * ch, 0, ch + 1, 10, 0, W, H, 0.0, 0.0, 1023.0, 1.0)
struct.pack_into(">BB", cin, 680, 0, 5)
# Codes from black (95) to beyond white (685), which Blender clamps.
cin_codes = b"".join(struct.pack(">I", (95 + ten(r, x) * 600 // 1023) << 22 | (40 + ten(g, x) * 700 // 1023) << 12 | (300 + ten(b, x) // 2) << 2) for row in rows for x, (r, g, b, _) in enumerate(row))
write("cin_q1.cin", bytes(cin) + cin_codes)

sgi = bytearray(512)
struct.pack_into(">hBBHHHH", sgi, 0, 474, 0, 2, 3, W, H, 2)
struct.pack_into(">II", sgi, 12, 0, 65535)
# Channel by channel, the rows from the bottom.
sgi += b"".join(struct.pack(">H", (rows[y][x][1] if ch == 0 else rows[y][x][3]) * 257 ^ x) for ch in range(2) for y in reversed(range(H)) for x in range(W))
write("iris16.sgi", bytes(sgi))

# The pixels Blender reads from the DPX, Cineon, IRIS and AVIF files, rows top down, against which the test holds kiln's textures, since Blender's glTF exporter writes a linear image's values without encoding them as sRGB and divides the alpha Blender multiplies into a float image out after the encoding.
decoded = {}
names = ("ramp_raw.tga", "ramp_rle.tga", "dds_ramp.dds", "psd_ramp.psd", "ramp8.dpx", "ramp10.dpx", "ramp12.dpx", "ramp_bw10.dpx", "dpx_be10b.dpx", "dpx_luma16.dpx", "ramp.cin", "cin_q1.cin", "ramp.rgb", "iris16.sgi", "ramp.avif", "ramp10.avif", "ramp12.avif", "ramp_bw.avif")
for i, name in enumerate(names):
    img = bpy.data.images.load(os.path.join(OUT, name))
    print("loaded", name, tuple(img.size), img.channels, img.depth)
    if name.endswith((".dpx", ".cin", ".rgb", ".sgi", ".avif")):
        px = list(img.pixels)
        decoded[name] = {"float": img.is_float, "linear": img.colorspace_settings.name != "sRGB", "premul": img.alpha_mode == "PREMUL", "pixels": [round(v, 6) for y in reversed(range(H)) for v in px[4 * W * y : 4 * W * (y + 1)]]}
    mat = bpy.data.materials.new(name.replace(".", "_"))
    mat.use_nodes = True
    nt = mat.node_tree
    tex = nt.nodes.new("ShaderNodeTexImage")
    tex.image = img
    tex.interpolation = "Closest"
    nt.links.new(tex.outputs["Color"], nt.nodes["Principled BSDF"].inputs["Base Color"])
    nt.links.new(tex.outputs["Alpha"], nt.nodes["Principled BSDF"].inputs["Alpha"])
    me = bpy.data.meshes.new(mat.name)
    x = 2.5 * i
    me.from_pydata([(x, 0, 0), (x + 2, 0, 0), (x + 2, 1, 0), (x, 1, 0)], [], [(0, 1, 2, 3)])
    me.uv_layers.new(name="UVMap").data.foreach_set("uv", [0, 0, 1, 0, 1, 1, 0, 1])
    me.materials.append(mat)
    sc.collection.objects.link(bpy.data.objects.new(mat.name, me))

with open(os.path.join(OUT, "formats_b52_pixels.json"), "w") as f:
    json.dump(decoded, f, separators=(",", ":"))
    f.write("\n")
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "formats_b52.blend"), compress=True, relative_remap=True)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "formats_b52.glb"), export_format="GLB")
