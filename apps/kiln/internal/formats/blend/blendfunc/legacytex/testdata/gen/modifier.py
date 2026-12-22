"""Golden values of textures as the Displace modifier samples them (BKE_texture_get_value, which the Displace, Wave and Warp modifiers share): every Image texture setting on small generated images, and colour procedural textures, whose intensity the modifier path replaces with their RGB average.

Writes modifier_image.json and modifier_procedural.json. The modifier displaces loose vertices placed at the sample points, with strength 1 and midlevel 0 in local space: direction RGB_TO_XYZ records the colour, direction X the intensity.
"""

import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import bpy  # noqa: E402
from lharness import N, Suite  # noqa: E402

images = Suite("modifier_image", seed=5)
procedural = Suite("modifier_procedural", seed=5)
pts = images.points("p", -1.6, 1.6)
assert procedural.points("p", -1.6, 1.6) == pts
s = images
for ob in list(bpy.data.objects):
    bpy.data.objects.remove(ob)
me = bpy.data.meshes.new("pts")
me.vertices.add(N)
me.vertices.foreach_set("co", [c for p in pts for c in p])
ob = bpy.data.objects.new("pts", me)
bpy.context.scene.collection.objects.link(ob)
mod = ob.modifiers.new("disp", "DISPLACE")
mod.strength, mod.mid_level, mod.texture_coords, mod.space = 1.0, 0.0, "LOCAL", "LOCAL"


def displaced(direction):
    mod.direction = direction
    dg = bpy.context.evaluated_depsgraph_get()
    ob.update_tag()
    dg.update()
    ev = ob.evaluated_get(dg).data
    co = [0.0] * (3 * N)
    ev.vertices.foreach_get("co", co)
    return [co[i] - me.vertices[i // 3].co[i % 3] for i in range(3 * N)]


# Images: W x H RGBA pixels, alpha below 1 on some.
W, H = 5, 3
pix = []
for y in range(H):
    for x in range(W):
        pix += [0.1 + 0.2 * x, 0.15 + 0.3 * y, ((x * 7 + y * 3) % 5) / 4.0, 1.0 if (x + y) % 3 else 0.45]
fimg = bpy.data.images.new("float", W, H, alpha=True, float_buffer=True)
fimg.pixels = pix
bimg = bpy.data.images.new("byte", W, H, alpha=True, float_buffer=False)
bimg.pixels = pix
images.inputs["image"] = __import__("lharness").b64(pix)

ENUM = {"extension": {"EXTEND": 1, "CLIP": 2, "REPEAT": 3, "CLIP_CUBE": 4, "CHECKER": 5}, "cloud_type": {"GRAYSCALE": 0, "COLOR": 1},
        "noise_basis": {"BLENDER_ORIGINAL": 0, "ORIGINAL_PERLIN": 1}}


def case(name, ttype, img=None, **props):
    tex = bpy.data.textures.new(name, ttype)
    if img is not None:
        tex.image = img
    for k, v in props.items():
        setattr(tex, k, v)
    mod.texture = tex
    rgb = displaced("RGB_TO_XYZ")
    tin = displaced("X")[0::3]
    params = {k: ENUM[k][getattr(tex, k)] if k in ENUM else getattr(tex, k) for k in props}
    params["type"] = ttype
    if img is not None:
        params["image"] = img.name
    s.case(name, params, {"tin": tin, "rgb": rgb})


for ext in ("EXTEND", "CLIP", "REPEAT", "CLIP_CUBE", "CHECKER"):
    case("image/nearest/" + ext.lower(), "IMAGE", fimg, use_interpolation=False, extension=ext)
    case("image/interp/" + ext.lower(), "IMAGE", fimg, use_interpolation=True, extension=ext, filter_size=1.3)
case("image/byte", "IMAGE", bimg, use_interpolation=False, extension="REPEAT")
case("image/byte/interp", "IMAGE", bimg, use_interpolation=True, extension="EXTEND")
case("image/repeat", "IMAGE", fimg, extension="REPEAT", repeat_x=3, repeat_y=2, use_mirror_x=True)
case("image/repeat/interp", "IMAGE", fimg, use_interpolation=True, extension="REPEAT", repeat_x=2, repeat_y=3, use_mirror_y=True, filter_size=0.7)
case("image/crop", "IMAGE", fimg, extension="EXTEND", crop_min_x=0.2, crop_max_x=0.9, crop_min_y=-0.3, crop_max_y=0.6)
case("image/checker", "IMAGE", fimg, extension="CHECKER", use_checker_odd=False, use_checker_even=True, checker_distance=0.3)
case("image/checker/both", "IMAGE", fimg, extension="CHECKER", use_checker_odd=True, use_checker_even=True, checker_distance=0.1, use_interpolation=True)
case("image/flip", "IMAGE", fimg, use_flip_axis=True, extension="CLIP")
case("image/flip/repeat/crop", "IMAGE", fimg, use_flip_axis=True, extension="REPEAT", repeat_x=2, use_mirror_x=True, crop_min_y=0.1, crop_max_y=0.7)
case("image/noalpha", "IMAGE", fimg, use_alpha=False, extension="REPEAT")
case("image/calcalpha", "IMAGE", fimg, use_calculate_alpha=True, extension="REPEAT")
case("image/invertalpha", "IMAGE", fimg, invert_alpha=True, extension="REPEAT", use_interpolation=True)
case("image/adjust", "IMAGE", fimg, extension="REPEAT", intensity=1.2, contrast=1.3, saturation=1.4, factor_green=0.8)
s = procedural
case("clouds/color", "CLOUDS", cloud_type="COLOR", noise_basis="ORIGINAL_PERLIN", noise_scale=0.4)
case("clouds/gray", "CLOUDS", noise_basis="ORIGINAL_PERLIN", noise_scale=0.4)
case("magic", "MAGIC", noise_depth=2, turbulence=4.0)
images.write()
procedural.write()
