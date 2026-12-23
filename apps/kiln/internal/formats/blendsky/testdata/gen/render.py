# Renders each sky of cases.json with Cycles through an equirectangular camera and writes per-pixel ray directions and colours as JSON.
# Usage: Blender -b --factory-startup --python render.py -- cases.json outdir WIDTH HEIGHT
import bpy, json, math, os, sys

argv = sys.argv[sys.argv.index("--") + 1:]
cases = json.load(open(argv[0]))
out = argv[1]
W, H = int(argv[2]), int(argv[3])
os.makedirs(out, exist_ok=True)
TYPES = ["PREETHAM", "HOSEK_WILKIE", "SINGLE_SCATTERING", "MULTIPLE_SCATTERING"]

bpy.ops.wm.read_factory_settings(use_empty=True)
scene = bpy.context.scene
scene.render.engine = "CYCLES"
c = scene.cycles
c.device = "CPU"
c.samples = 1
c.use_adaptive_sampling = False
c.use_denoising = False
c.pixel_filter_type = "BOX"
c.filter_width = 0.01
c.seed = 0
c.sample_clamp_direct = 0
c.sample_clamp_indirect = 0
scene.render.resolution_x = W
scene.render.resolution_y = H
scene.render.resolution_percentage = 100
scene.render.film_transparent = False
scene.view_settings.view_transform = "Standard"
scene.view_settings.look = "None"
scene.view_settings.exposure = 0
scene.view_settings.gamma = 1
c.film_exposure = 1.0
im = scene.render.image_settings
im.file_format = "OPEN_EXR"
im.color_depth = "32"
im.exr_codec = "ZIP"

cam = bpy.data.cameras.new("cam")
cam.type = "PANO"
cam.panorama_type = "EQUIRECTANGULAR"
camobj = bpy.data.objects.new("cam", cam)
scene.collection.objects.link(camobj)
scene.camera = camobj
camobj.location = (0, 0, 0)
camobj.rotation_euler = (math.pi / 2, 0, -math.pi / 2)

world = bpy.data.worlds.new("w")
scene.world = world
world.use_nodes = True
nt = world.node_tree
nt.nodes.clear()
outn = nt.nodes.new("ShaderNodeOutputWorld")
bg = nt.nodes.new("ShaderNodeBackground")
bg.inputs["Strength"].default_value = 1.0
nt.links.new(bg.outputs["Background"], outn.inputs["Surface"])

def render(path):
    scene.render.filepath = path
    bpy.ops.render.render(write_still=True)
    img = bpy.data.images.load(path)
    px = list(img.pixels[:])
    w, h = img.size
    bpy.data.images.remove(img)
    # Blender's rows run bottom to top; store top to bottom.
    rows = []
    for y in range(h - 1, -1, -1):
        for x in range(w):
            o = (y * w + x) * 4
            rows.append(px[o:o + 3])
    return rows

def set_input(node):
    for l in list(nt.links):
        if l.to_node == bg and l.to_socket.name == "Color":
            nt.links.remove(l)
    nt.links.new(node.outputs[0] if node.type != "TEX_COORD" else node.outputs["Generated"], bg.inputs["Color"])

tc = nt.nodes.new("ShaderNodeTexCoord")
set_input(tc)
dirs = render(os.path.join(out, "dir.exr"))
nt.nodes.remove(tc)

results = []
for cs in cases:
    sky = nt.nodes.new("ShaderNodeTexSky")
    sky.sky_type = TYPES[cs["type"]]
    if "sun_direction" in cs: sky.sun_direction = cs["sun_direction"]
    if "turbidity" in cs: sky.turbidity = cs["turbidity"]
    if "ground_albedo" in cs: sky.ground_albedo = cs["ground_albedo"]
    if "sun_disc" in cs: sky.sun_disc = cs["sun_disc"]
    if "sun_size_deg" in cs: sky.sun_size = math.radians(cs["sun_size_deg"])
    if "sun_intensity" in cs: sky.sun_intensity = cs["sun_intensity"]
    if "sun_elevation_deg" in cs: sky.sun_elevation = math.radians(cs["sun_elevation_deg"])
    if "sun_rotation_deg" in cs: sky.sun_rotation = math.radians(cs["sun_rotation_deg"])
    for k in ("altitude", "air_density", "aerosol_density", "ozone_density"):
        if k in cs: setattr(sky, k, cs[k])
    set_input(sky)
    rgb = render(os.path.join(out, cs["name"] + ".exr"))
    stored = dict(type=cs["type"], sun_direction=list(sky.sun_direction), turbidity=sky.turbidity, ground_albedo=sky.ground_albedo,
                  sun_disc=sky.sun_disc, sun_size=sky.sun_size, sun_intensity=sky.sun_intensity, sun_elevation=sky.sun_elevation,
                  sun_rotation=sky.sun_rotation, altitude=sky.altitude, air_density=sky.air_density, aerosol_density=sky.aerosol_density,
                  ozone_density=sky.ozone_density)
    results.append(dict(name=cs["name"], params=stored, rgb=rgb))
    nt.nodes.remove(sky)

json.dump(dict(width=W, height=H, dirs=dirs, cases=results), open(os.path.join(out, "renders.json"), "w"))
print("WROTE", len(results))
