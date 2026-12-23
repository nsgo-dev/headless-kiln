# Builds testdata/formats/: ramp images in the formats kiln reads beyond PNG and JPEG (TGA raw and run-length encoded, written by Blender, and an uncompressed DDS and a PSD with its merged composite, written here byte by byte from their specifications), formats_b52.blend, a quad for each whose material draws the image as its base colour and alpha, and formats_b52.glb, Blender's glTF export of it, whose PNGs hold the pixels Blender reads from each file:
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_formats_fixtures.py -- <testdata dir>
import bpy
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

for i, name in enumerate(("ramp_raw.tga", "ramp_rle.tga", "dds_ramp.dds", "psd_ramp.psd")):
    img = bpy.data.images.load(os.path.join(OUT, name))
    print("loaded", name, tuple(img.size), img.channels, img.depth)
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

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "formats_b52.blend"), compress=True, relative_remap=True)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "formats_b52.glb"), export_format="GLB")
