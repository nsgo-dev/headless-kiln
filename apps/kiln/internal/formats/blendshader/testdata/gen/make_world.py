# Builds testdata/world_b52.blend, worlds, lights and materials of the shader nodes glTF has no direct place for, and testdata/world_golden.json.gz, what Cycles renders of each world, with the Blender that runs it, so they can be made again:
#
#   timeout 900 Blender -b --factory-startup --python make_world.py -- <testdata dir>
#
# Each world is kept as its own data-block with a fake user, the scene's world being the first. The golden holds, per world, a render through an equirectangular panoramic camera at the origin turned (90°, 0, -90°), which looks along the directions blendshader's World.Equirect bakes: RGB per pixel, rows top down, one sample through a box filter a hundredth of a pixel wide, so each pixel is the world at its centre. Images are generated here and packed into the file.
import bpy
import gzip
import json
import math
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

ARGS = sys.argv[sys.argv.index("--") + 1 :]
OUT = ARGS[0]
W, H = 64, 32


def reset():
    bpy.ops.wm.read_factory_settings(use_empty=True)
    sc = bpy.context.scene
    sc.render.engine = "CYCLES"
    sc.cycles.device = "CPU"
    sc.cycles.samples = 1
    sc.cycles.use_denoising = False
    sc.cycles.pixel_filter_type = "BOX"
    sc.cycles.filter_width = 0.01
    sc.render.resolution_x, sc.render.resolution_y, sc.render.resolution_percentage = W, H, 100
    sc.render.image_settings.file_format = "OPEN_EXR"
    sc.render.image_settings.color_depth = "32"
    sc.render.film_transparent = False


def node(nt, idname, **props):
    n = nt.nodes.new(idname)
    for k, v in props.items():
        setattr(n, k, v)
    return n


def link(nt, a, b):
    nt.links.new(a, b)


# ---- images ----


def hdr_image():
    """A 64x32 float panorama with values above 1, saved as Radiance HDR and packed."""
    w, h = 64, 32
    img = bpy.data.images.new("panorama", w, h, float_buffer=True)
    px = []
    for y in range(h):
        for x in range(w):
            u, v = (x + 0.5) / w, (y + 0.5) / h
            sun = 6.0 * math.exp(-((u - 0.3) ** 2 + (v - 0.7) ** 2) * 200)
            px.extend((0.2 + 0.8 * v + sun, 0.3 + 0.4 * u + 0.5 * sun, 0.6 * (1 - v) + 0.2 * math.sin(6 * u) ** 2 + 0.2 * sun, 1))
    img.pixels = px
    path = os.path.join(bpy.app.tempdir, "panorama.hdr")
    img.filepath_raw = path
    img.file_format = "HDR"
    img.save()
    img.source = "FILE"
    img.reload()
    img.pack()
    return img


def ldr_image():
    w, h = 16, 16
    img = bpy.data.images.new("ball", w, h)
    px = []
    for y in range(h):
        for x in range(w):
            px.extend((round(x / 15 * 255) / 255, round(y / 15 * 255) / 255, round(((x * 3 + y) % 7) / 6 * 255) / 255, 1))
    img.pixels = px
    img.pack()
    return img


# ---- worlds ----

WORLDS = []


def world(fn):
    WORLDS.append(fn)
    return fn


def new_world(name):
    w = bpy.data.worlds.new(name)
    w.use_fake_user = True
    nt = w.node_tree
    bg = next(n for n in nt.nodes if n.bl_idname == "ShaderNodeBackground")
    return w, nt, bg


@world
def hdri(im):
    w, nt, bg = new_world("hdri")
    tc = node(nt, "ShaderNodeTexCoord")
    mp = node(nt, "ShaderNodeMapping")
    mp.inputs["Rotation"].default_value = (0.0, 0.0, 0.7)
    env = node(nt, "ShaderNodeTexEnvironment", image=im["hdr"])
    link(nt, tc.outputs["Generated"], mp.inputs["Vector"])
    link(nt, mp.outputs["Vector"], env.inputs["Vector"])
    link(nt, env.outputs["Color"], bg.inputs["Color"])
    bg.inputs["Strength"].default_value = 1.5
    return w


@world
def mirror_ball(im):
    w, nt, bg = new_world("mirror_ball")
    env = node(nt, "ShaderNodeTexEnvironment", image=im["ldr"], projection="MIRROR_BALL", interpolation="Closest")
    link(nt, env.outputs["Color"], bg.inputs["Color"])
    return w


@world
def sky_multiple(im):
    w, nt, bg = new_world("sky_multiple")
    sky = node(nt, "ShaderNodeTexSky", sky_type="MULTIPLE_SCATTERING", sun_elevation=0.3, sun_rotation=1.0, sun_size=0.08)
    link(nt, sky.outputs["Color"], bg.inputs["Color"])
    return w


@world
def sky_single(im):
    w, nt, bg = new_world("sky_single")
    sky = node(nt, "ShaderNodeTexSky", sky_type="SINGLE_SCATTERING", sun_disc=False, sun_elevation=0.1, sun_rotation=-2.0, altitude=2000.0, air_density=1.5, aerosol_density=0.5, ozone_density=2.0)
    link(nt, sky.outputs["Color"], bg.inputs["Color"])
    bg.inputs["Strength"].default_value = 0.5
    return w


@world
def sky_preetham(im):
    w, nt, bg = new_world("sky_preetham")
    sky = node(nt, "ShaderNodeTexSky", sky_type="PREETHAM", turbidity=3.0, sun_direction=(0.3, 0.5, 0.6))
    link(nt, sky.outputs["Color"], bg.inputs["Color"])
    return w


@world
def sky_hosek(im):
    w, nt, bg = new_world("sky_hosek")
    sky = node(nt, "ShaderNodeTexSky", sky_type="HOSEK_WILKIE", turbidity=4.0, ground_albedo=0.5, sun_direction=(-0.4, 0.2, 0.5))
    link(nt, sky.outputs["Color"], bg.inputs["Color"])
    return w


@world
def gradient(im):
    """The coordinates a world point gives: a ramp over Generated's Z, the incoming direction and the normal, and an emission added."""
    w, nt, bg = new_world("gradient")
    tc = node(nt, "ShaderNodeTexCoord")
    sep = node(nt, "ShaderNodeSeparateXYZ")
    link(nt, tc.outputs["Generated"], sep.inputs["Vector"])
    ramp = node(nt, "ShaderNodeValToRGB")
    ramp.color_ramp.elements[0].position, ramp.color_ramp.elements[0].color = 0.3, (0.1, 0.2, 0.05, 1)
    ramp.color_ramp.elements[1].position, ramp.color_ramp.elements[1].color = 0.7, (0.6, 0.7, 1.0, 1)
    mr = node(nt, "ShaderNodeMapRange")
    mr.inputs["From Min"].default_value, mr.inputs["From Max"].default_value = -1.0, 1.0
    link(nt, sep.outputs["Z"], mr.inputs["Value"])
    link(nt, mr.outputs["Result"], ramp.inputs["Fac"])
    geo = node(nt, "ShaderNodeNewGeometry")
    ab = node(nt, "ShaderNodeVectorMath", operation="ABSOLUTE")
    link(nt, geo.outputs["Incoming"], ab.inputs[0])
    mix = node(nt, "ShaderNodeMix", data_type="RGBA", blend_type="ADD")
    mix.inputs["Factor"].default_value = 0.3
    link(nt, ramp.outputs["Color"], mix.inputs["A"])
    link(nt, ab.outputs["Vector"], mix.inputs["B"])
    link(nt, mix.outputs["Result"], bg.inputs["Color"])
    em = node(nt, "ShaderNodeEmission")
    nrm = node(nt, "ShaderNodeVectorMath", operation="MULTIPLY_ADD")
    nrm.inputs[1].default_value, nrm.inputs[2].default_value = (0.25, 0.25, 0.25), (0.25, 0.25, 0.25)
    link(nt, tc.outputs["Normal"], nrm.inputs[0])
    link(nt, nrm.outputs["Vector"], em.inputs["Color"])
    add = node(nt, "ShaderNodeAddShader")
    out = next(n for n in nt.nodes if n.bl_idname == "ShaderNodeOutputWorld")
    link(nt, bg.outputs["Background"], add.inputs[0])
    link(nt, em.outputs["Emission"], add.inputs[1])
    link(nt, add.outputs["Shader"], out.inputs["Surface"])
    return w


# ---- lights ----


def light(name, kind, color, energy, build):
    ld = bpy.data.lights.new(name, kind)
    ld.color, ld.energy = color, energy
    ob = bpy.data.objects.new(name, ld)
    bpy.context.scene.collection.objects.link(ob)
    ld.use_nodes = True
    nt = ld.node_tree
    em = next(n for n in nt.nodes if n.bl_idname == "ShaderNodeEmission")
    build(nt, em)
    return ob


def lights():
    def colored(nt, em):
        em.inputs["Color"].default_value = (1.0, 0.5, 0.25, 1)
        em.inputs["Strength"].default_value = 2.5

    def falloff(nt, em):
        f = node(nt, "ShaderNodeLightFalloff")
        f.inputs["Strength"].default_value = 50.0
        link(nt, f.outputs["Linear"], em.inputs["Strength"])

    def ies(nt, em):
        t = node(nt, "ShaderNodeTexIES", mode="EXTERNAL", filepath="//profile.ies")
        t.inputs["Strength"].default_value = 3.0
        link(nt, t.outputs["Factor"], em.inputs["Strength"])

    light("lamp_colored", "POINT", (1.0, 0.9, 0.8), 100.0, colored)
    light("lamp_falloff", "SPOT", (1.0, 1.0, 1.0), 20.0, falloff)
    light("lamp_ies", "POINT", (1.0, 1.0, 1.0), 10.0, ies)


# ---- materials ----


def obj(name, x, kind="plane"):
    if kind == "cube":
        bpy.ops.mesh.primitive_cube_add(size=2, location=(x, 4, 0))
    else:
        bpy.ops.mesh.primitive_plane_add(size=2, location=(x, 4, 0))
    ob = bpy.context.object
    ob.name = name
    mat = bpy.data.materials.new(name)
    ob.data.materials.append(mat)
    nt = mat.node_tree
    for n in list(nt.nodes):
        if n.bl_idname != "ShaderNodeOutputMaterial":
            nt.nodes.remove(n)
    out = next(n for n in nt.nodes if n.bl_idname == "ShaderNodeOutputMaterial")
    return ob, mat, nt, out


def mix(nt, fac, a, b):
    m = node(nt, "ShaderNodeMixShader")
    m.inputs["Fac"].default_value = fac
    link(nt, a, m.inputs[1])
    link(nt, b, m.inputs[2])
    return m.outputs["Shader"]


def diffuse(nt, color):
    d = node(nt, "ShaderNodeBsdfDiffuse")
    d.inputs["Color"].default_value = color
    return d.outputs["BSDF"]


def materials():
    x = 0

    def nxt():
        nonlocal x
        x += 3
        return x

    ob, mat, nt, out = obj("sheen_cloth", nxt())
    sh = node(nt, "ShaderNodeBsdfSheen")
    sh.inputs["Color"].default_value = (0.9, 0.4, 0.5, 1)
    sh.inputs["Roughness"].default_value = 0.3
    link(nt, mix(nt, 0.5, diffuse(nt, (0.2, 0.1, 0.4, 1)), sh.outputs["BSDF"]), out.inputs["Surface"])

    ob, mat, nt, out = obj("glass_absorption", nxt(), "cube")
    g = node(nt, "ShaderNodeBsdfGlass")
    g.inputs["IOR"].default_value = 1.5
    g.inputs["Roughness"].default_value = 0.0
    link(nt, g.outputs["BSDF"], out.inputs["Surface"])
    a = node(nt, "ShaderNodeVolumeAbsorption")
    a.inputs["Color"].default_value = (0.8, 0.3, 0.2, 1)
    a.inputs["Density"].default_value = 2.0
    link(nt, a.outputs["Volume"], out.inputs["Volume"])

    ob, mat, nt, out = obj("smoke", nxt(), "cube")
    v = node(nt, "ShaderNodeVolumePrincipled")
    v.inputs["Color"].default_value = (0.6, 0.6, 0.6, 1)
    v.inputs["Density"].default_value = 0.5
    v.inputs["Absorption Color"].default_value = (0.25, 0.25, 0.25, 1)
    link(nt, v.outputs["Volume"], out.inputs["Volume"])

    ob, mat, nt, out = obj("fog", nxt(), "cube")
    s = node(nt, "ShaderNodeVolumeScatter")
    s.inputs["Color"].default_value = (0.5, 0.6, 0.7, 1)
    s.inputs["Density"].default_value = 0.2
    c = node(nt, "ShaderNodeVolumeCoefficients")
    c.inputs["Absorption Coefficients"].default_value = (0.1, 0.2, 0.3)
    c.inputs["Scatter Coefficients"].default_value = (0.0, 0.0, 0.0)
    ad = node(nt, "ShaderNodeAddShader")
    link(nt, s.outputs["Volume"], ad.inputs[0])
    link(nt, c.outputs["Volume"], ad.inputs[1])
    link(nt, ad.outputs["Shader"], out.inputs["Volume"])

    ob, mat, nt, out = obj("translucent", nxt())
    t = node(nt, "ShaderNodeBsdfTranslucent")
    t.inputs["Color"].default_value = (0.3, 0.8, 0.2, 1)
    link(nt, mix(nt, 0.4, diffuse(nt, (0.3, 0.8, 0.2, 1)), t.outputs["BSDF"]), out.inputs["Surface"])

    ob, mat, nt, out = obj("subsurface", nxt())
    ss = node(nt, "ShaderNodeSubsurfaceScattering")
    ss.inputs["Color"].default_value = (0.9, 0.6, 0.5, 1)
    ss.inputs["Scale"].default_value = 0.1
    ss.inputs["Radius"].default_value = (1.0, 0.4, 0.2)
    link(nt, ss.outputs["BSSRDF"], out.inputs["Surface"])

    ob, mat, nt, out = obj("toon", nxt())
    td = node(nt, "ShaderNodeBsdfToon", component="DIFFUSE")
    td.inputs["Color"].default_value = (0.7, 0.2, 0.1, 1)
    tg = node(nt, "ShaderNodeBsdfToon", component="GLOSSY")
    tg.inputs["Color"].default_value = (1.0, 1.0, 1.0, 1)
    tg.inputs["Size"].default_value = 0.2
    link(nt, mix(nt, 0.25, td.outputs["BSDF"], tg.outputs["BSDF"]), out.inputs["Surface"])

    ob, mat, nt, out = obj("hair", nxt())
    hr = node(nt, "ShaderNodeBsdfHair", component="Reflection")
    hr.inputs["Color"].default_value = (0.5, 0.3, 0.1, 1)
    ph = node(nt, "ShaderNodeBsdfHairPrincipled", parametrization="MELANIN")
    link(nt, mix(nt, 0.5, hr.outputs["BSDF"], ph.outputs["BSDF"]), out.inputs["Surface"])

    ob, mat, nt, out = obj("hair_reflectance", nxt())
    ph = node(nt, "ShaderNodeBsdfHairPrincipled", parametrization="COLOR")
    ph.inputs["Color"].default_value = (0.4, 0.2, 0.1, 1)
    link(nt, ph.outputs["BSDF"], out.inputs["Surface"])

    ob, mat, nt, out = obj("eevee_specular", nxt())
    es = node(nt, "ShaderNodeEeveeSpecular")
    es.inputs["Base Color"].default_value = (0.2, 0.4, 0.6, 1)
    es.inputs["Specular"].default_value = (0.04, 0.03, 0.02, 1)
    es.inputs["Roughness"].default_value = 0.35
    es.inputs["Transparency"].default_value = 0.25
    es.inputs["Clear Coat"].default_value = 0.5
    link(nt, es.outputs["BSDF"], out.inputs["Surface"])

    ob, mat, nt, out = obj("holdout", nxt())
    ho = node(nt, "ShaderNodeHoldout")
    link(nt, mix(nt, 0.3, diffuse(nt, (0.5, 0.5, 0.5, 1)), ho.outputs["Holdout"]), out.inputs["Surface"])

    ob, mat, nt, out = obj("ray_portal", nxt())
    rp = node(nt, "ShaderNodeBsdfRayPortal")
    rp.inputs["Color"].default_value = (0.6, 0.6, 0.6, 1)
    link(nt, rp.outputs["BSDF"], out.inputs["Surface"])

    ob, mat, nt, out = obj("shader_to_rgb", nxt())
    s2r = node(nt, "ShaderNodeShaderToRGB")
    link(nt, diffuse(nt, (0.3, 0.5, 0.7, 1)), s2r.inputs["Shader"])
    em = node(nt, "ShaderNodeEmission")
    link(nt, s2r.outputs["Color"], em.inputs["Color"])
    link(nt, em.outputs["Emission"], out.inputs["Surface"])

    ob, mat, nt, out = obj("info", nxt())
    p = node(nt, "ShaderNodeBsdfPrincipled")
    link(nt, p.outputs["BSDF"], out.inputs["Surface"])
    hi, pi, vi, pa = node(nt, "ShaderNodeHairInfo"), node(nt, "ShaderNodePointInfo"), node(nt, "ShaderNodeVolumeInfo"), node(nt, "ShaderNodeParticleInfo")
    link(nt, hi.outputs["Random"], p.inputs["Metallic"])
    link(nt, pi.outputs["Radius"], p.inputs["Roughness"])
    link(nt, vi.outputs["Color"], p.inputs["Emission Color"])
    link(nt, pa.outputs["Random"], p.inputs["Alpha"])


def render(w):
    sc = bpy.context.scene
    sc.world = w
    sc.render.filepath = os.path.join(bpy.app.tempdir, w.name + ".exr")
    bpy.ops.render.render(write_still=True)
    img = bpy.data.images.load(sc.render.filepath)
    px = list(img.pixels)
    bpy.data.images.remove(img)
    rows = []
    # Image rows run bottom up; the golden's run top down.
    for y in range(H):
        for x in range(W):
            i = ((H - 1 - y) * W + x) * 4
            rows.append([round(v, 6) for v in px[i : i + 3]])
    return rows


def main():
    reset()
    im = {"hdr": hdr_image(), "ldr": ldr_image()}
    worlds = [fn(im) for fn in WORLDS]
    lights()
    materials()
    cam = bpy.data.cameras.new("panorama")
    cam.type = "PANO"
    cam.panorama_type = "EQUIRECTANGULAR"
    ob = bpy.data.objects.new("panorama", cam)
    ob.rotation_euler = (math.pi / 2, 0, -math.pi / 2)
    bpy.context.scene.collection.objects.link(ob)
    bpy.context.scene.camera = ob
    golden = {"blender": bpy.app.version_string, "width": W, "height": H, "worlds": []}
    # The materials and lights are not part of the renders.
    for o in bpy.context.scene.objects:
        if o.type != "CAMERA":
            o.hide_render = True
    for w in worlds:
        golden["worlds"].append({"world": w.name, "pixels": render(w)})
    bpy.context.scene.world = worlds[0]
    for o in bpy.context.scene.objects:
        o.hide_render = False
    bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "world_b52.blend"), compress=True)
    with gzip.open(os.path.join(OUT, "world_golden.json.gz"), "wt") as f:
        json.dump(golden, f, separators=(",", ":"))


main()
