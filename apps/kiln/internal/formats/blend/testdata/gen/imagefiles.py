"""Writes one picture in each image format kiln decodes beyond PNG and JPEG, for the fixtures that sample them: BMP, TGA (raw and run-length encoded), TIFF (8-bit and 16-bit), lossless WebP, and the float formats OpenEXR (32-bit, ZIP) and Radiance HDR, saved by Blender, and an uncompressed DDS and a Photoshop document of its merged composite alone written byte by byte from their specifications."""
import os
import struct

import bpy

# The formats by file name suffix: Blender's file format, colour depth and colour mode, and whether its source is a float image.
SAVED = {
    "bmp": ("BMP", "8", "RGB", False),
    "raw.tga": ("TARGA_RAW", "8", "RGBA", False),
    "rle.tga": ("TARGA", "8", "RGBA", False),
    "tif": ("TIFF", "8", "RGBA", False),
    "16.tif": ("TIFF", "16", "RGBA", True),
    "webp": ("WEBP", "8", "RGBA", False),
}
# The float formats, whose pictures keep values beyond 0 and 1 (and, in OpenEXR, below 0).
FLOAT = {
    "exr": ("OPEN_EXR", "32", "RGBA", True),
    "hdr": ("HDR", "32", "RGB", True),
}


def write_all(directory, stem, w, h, pixels, formats=None):
    """Writes the picture of w x h pixels, top row first, each four channels (from 0 to 1 but in FLOAT), as directory/stem.<suffix> in each of formats (SAVED, a DDS and a PSD by default); returns the paths by suffix."""
    os.makedirs(directory, exist_ok=True)
    sc = bpy.context.scene
    view, look, dither = sc.view_settings.view_transform, sc.view_settings.look, sc.render.dither_intensity
    # Saved as they are: no view transform, look or dither noise.
    sc.view_settings.view_transform, sc.view_settings.look, sc.render.dither_intensity = "Standard", "None", 0
    out = {}
    for suffix, (fmt, depth, mode, is_float) in (formats or SAVED).items():
        src = bpy.data.images.new("%s_%s" % (stem, suffix), w, h, alpha=True, float_buffer=is_float)
        src.pixels = [c for y in reversed(range(h)) for x in range(w) for c in pixels[y * w + x]]
        s = sc.render.image_settings
        s.file_format, s.color_mode = fmt, mode
        if fmt in ("TIFF", "OPEN_EXR"):
            s.color_depth = depth
        if fmt == "OPEN_EXR":
            s.exr_codec = "ZIP"
        if fmt == "WEBP":
            # Quality 100 writes lossless WebP.
            s.quality = 100
        path = os.path.join(directory, "%s.%s" % (stem, suffix))
        src.save_render(path, scene=sc)
        bpy.data.images.remove(src)
        out[suffix] = path
    sc.view_settings.view_transform, sc.view_settings.look, sc.render.dither_intensity = view, look, dither
    if formats is not None:
        return out
    px = [[tuple(round(255 * c) for c in pixels[y * w + x]) for x in range(w)] for y in range(h)]
    # An uncompressed 32-bit DDS: DDS_HEADER with DDPF_RGB | DDPF_ALPHAPIXELS and the masks of B, G, R, A bytes in memory.
    pf = struct.pack("<II4sIIIII", 32, 0x41, b"\0\0\0\0", 32, 0x00FF0000, 0x0000FF00, 0x000000FF, 0xFF000000)
    hdr = struct.pack("<IIIIIII", 124, 0x100F, h, w, w * 4, 0, 0) + b"\0" * 44 + pf + struct.pack("<IIIII", 0x1000, 0, 0, 0, 0)
    out["dds"] = os.path.join(directory, stem + ".dds")
    with open(out["dds"], "wb") as f:
        f.write(b"DDS " + hdr + bytes(c for row in px for (r, g, b, a) in row for c in (b, g, r, a)))
    # A PSD of the merged composite alone: no colour mode data, image resources or layers, and the raw planes of red, green, blue and alpha.
    psd = b"8BPS" + struct.pack(">H6xHIIHH", 1, 4, h, w, 8, 3) + struct.pack(">III", 0, 0, 0) + struct.pack(">H", 0)
    psd += bytes(row[x][ch] for ch in range(4) for row in px for x in range(w))
    out["psd"] = os.path.join(directory, stem + ".psd")
    with open(out["psd"], "wb") as f:
        f.write(psd)
    return out
