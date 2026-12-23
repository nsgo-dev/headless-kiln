# Builds testdata/stage_b52.blend, a scene whose world, colour management, render settings, lights, cameras, light probes and speakers kiln import stages into a scene file, and stage_b52.json, the values Blender's Python API gives for each of them, so the staging can be held to Blender's:
#
#   timeout 120 Blender -b --factory-startup --python make_stage_fixtures.py -- <testdata dir>
import bpy
import json
import math
import os
import struct
import sys
import wave

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

OUT = sys.argv[sys.argv.index("--") + 1 :][0]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
sc = bpy.context.scene
sc.render.engine = "CYCLES"


def link(ob, col=None):
    (col or sc.collection).objects.link(ob)
    return ob


def mesh(name, verts, faces, loc):
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, [], faces)
    return link_at(bpy.data.objects.new(name, me), loc)


def link_at(ob, loc, rot=(0, 0, 0), scale=(1, 1, 1), col=None):
    ob.location, ob.rotation_euler, ob.scale = loc, rot, scale
    return link(ob, col)


def cube(name, loc, s=0.5):
    v = [(x * s, y * s, z * s) for x in (-1, 1) for y in (-1, 1) for z in (-1, 1)]
    f = [(0, 1, 3, 2), (4, 6, 7, 5), (0, 4, 5, 1), (2, 3, 7, 6), (0, 2, 6, 4), (1, 5, 7, 3)]
    return mesh(name, v, f, loc)


# ---- render settings and colour management ----
sc.render.fps, sc.render.fps_base = 30, 1.001
sc.frame_start, sc.frame_end, sc.frame_current = 10, 70, 10
sc.render.resolution_x, sc.render.resolution_y, sc.render.resolution_percentage = 1280, 720, 50
sc.render.pixel_aspect_x, sc.render.pixel_aspect_y = 1.1, 1.0
sc.unit_settings.scale_length = 0.5
sc.view_settings.view_transform = "AgX"
sc.view_settings.look = "AgX - Punchy"
sc.view_settings.exposure = 0.5
sc.view_settings.gamma = 1.2
sc.audio_distance_model = "EXPONENT_CLAMPED"
sc.view_layers[0].use_pass_mist = True

# ---- world: a gradient sky with a uniform volume and mist ----
w = bpy.data.worlds.new("Hazy")
sc.world = w
w.use_nodes = True
nt = w.node_tree
bg = nt.nodes["Background"]
grad = nt.nodes.new("ShaderNodeTexGradient")
ramp = nt.nodes.new("ShaderNodeValToRGB")
ramp.color_ramp.elements[0].color = (0.05, 0.08, 0.15, 1)
ramp.color_ramp.elements[1].color = (0.6, 0.7, 0.9, 1)
coord = nt.nodes.new("ShaderNodeTexCoord")
sep = nt.nodes.new("ShaderNodeMapping")
sep.inputs["Rotation"].default_value = (0, -math.pi / 2, 0)
nt.links.new(coord.outputs["Generated"], sep.inputs["Vector"])
nt.links.new(sep.outputs["Vector"], grad.inputs["Vector"])
nt.links.new(grad.outputs["Fac"], ramp.inputs["Fac"])
nt.links.new(ramp.outputs["Color"], bg.inputs["Color"])
bg.inputs["Strength"].default_value = 0.8
vol = nt.nodes.new("ShaderNodeVolumePrincipled")
vol.inputs["Color"].default_value = (0.7, 0.75, 0.8, 1)
vol.inputs["Density"].default_value = 0.02
nt.links.new(vol.outputs["Volume"], nt.nodes["World Output"].inputs["Volume"])
w.mist_settings.start, w.mist_settings.depth = 4, 30
w.mist_settings.falloff = "LINEAR"
w.mist_settings.intensity = 0.1

# ---- geometry ----
mesh("Floor", [(-6, -6, 0), (6, -6, 0), (6, 6, 0), (-6, 6, 0)], [(0, 1, 2, 3)], (0, 0, 0))
cube("Lit", (-1.5, 0, 0.5))
cube("Shade", (1.5, 0, 0.5))

# ---- light linking collections ----
spot_only = bpy.data.collections.new("SpotOnly")
spot_only.objects.link(bpy.data.objects["Lit"])
no_shadow = bpy.data.collections.new("NoShadow")
no_shadow.objects.link(bpy.data.objects["Shade"])
for c in (spot_only, no_shadow):
    for co in c.collection_objects:
        co.light_linking.link_state = "INCLUDE" if c is spot_only else "EXCLUDE"


def light(name, kind, loc, rot=(0, 0, 0), scale=(1, 1, 1), **props):
    ld = bpy.data.lights.new(name, kind)
    for k, v in props.items():
        setattr(ld, k, v)
    return link_at(bpy.data.objects.new(name, ld), loc, rot, scale)


light("Sun", "SUN", (0, 0, 10), (0.4, 0.2, 0.3), energy=3, angle=math.radians(2), use_temperature=True, temperature=5500, exposure=0.5)
light("Point", "POINT", (2, -3, 3), energy=500, color=(1, 0.8, 0.6), shadow_soft_size=0.2, use_shadow=False)
spot = light("Spot", "SPOT", (-1.5, -3, 4), (0.7, 0, 0), energy=800, spot_size=math.radians(50), spot_blend=0.3, shadow_soft_size=0)
spot.light_linking.receiver_collection = spot_only
blocked = light("Blocked", "POINT", (1.5, 2, 3), energy=300, shadow_soft_size=0)
blocked.light_linking.blocker_collection = no_shadow
light("AreaSquare", "AREA", (0, 4, 3), (-0.8, 0, 0), energy=200, shape="SQUARE", size=1)
light("AreaRect", "AREA", (-4, 0, 3), (0, -0.8, 0), (1.5, 1, 1), energy=150, shape="RECTANGLE", size=2, size_y=0.5, spread=math.radians(60))
light("AreaDisk", "AREA", (4, 0, 3), (0, 0.8, 0), energy=120, shape="DISK", size=1.5)
light("AreaEllipse", "AREA", (0, -4, 3), (0.8, 0, 0.3), energy=100, shape="ELLIPSE", size=2, size_y=1)

# ---- cameras ----
cd = bpy.data.cameras.new("Camera")
cd.lens, cd.sensor_width, cd.sensor_height, cd.sensor_fit = 35, 36, 24, "HORIZONTAL"
cd.shift_x, cd.shift_y = 0.1, -0.05
cd.clip_start, cd.clip_end = 0.05, 200
cd.dof.use_dof = True
cd.dof.focus_object = bpy.data.objects["Shade"]
cd.dof.aperture_fstop = 2.8
cd.dof.aperture_blades = 6
cam = link_at(bpy.data.objects.new("Camera", cd), (6, -7, 4), (math.radians(68), 0, math.radians(42)))
sc.camera = cam
od = bpy.data.cameras.new("Ortho")
od.type, od.ortho_scale, od.sensor_fit = "ORTHO", 7, "VERTICAL"
od.clip_start, od.clip_end = 0.1, 50
od.dof.use_dof = True
od.dof.focus_distance = 8
od.dof.aperture_fstop = 4
link_at(bpy.data.objects.new("Ortho", od), (0, -10, 2), (math.radians(90), 0, 0))
pd = bpy.data.cameras.new("Pano")
pd.type = "PANO"
link_at(bpy.data.objects.new("Pano", pd), (0, 0, 2))

# ---- light probes ----


def probe(name, kind, loc, scale=(1, 1, 1), **props):
    pd = bpy.data.lightprobes.new(name, kind)
    for k, v in props.items():
        setattr(pd, k, v)
    return link_at(bpy.data.objects.new(name, pd), loc, (0, 0, 0.3), scale)


probe("SphereProbe", "SPHERE", (0, 0, 1.5), influence_type="ELIPSOID", influence_distance=3, falloff=0.2, clip_start=0.1, clip_end=40)
probe("BoxProbe", "SPHERE", (3, 3, 1), (1, 2, 1), influence_type="BOX", influence_distance=2, falloff=0.5, clip_start=0.2, clip_end=30)
probe("VolumeProbe", "VOLUME", (0, 0, 1.5), (3, 2, 1), resolution_x=4, resolution_y=3, resolution_z=2, intensity=1.5)
probe("PlaneProbe", "PLANE", (0, 0, 0.01))

# ---- speakers ----
wav = os.path.join(bpy.app.tempdir, "tone.wav")
with wave.open(wav, "wb") as f:
    f.setnchannels(1)
    f.setsampwidth(2)
    f.setframerate(8000)
    f.writeframes(b"".join(struct.pack("<h", int(8000 * math.sin(2 * math.pi * 440 * i / 8000))) for i in range(800)))
snd = bpy.data.sounds.load(wav)
snd.pack()
# The packed sound keeps a path beside the .blend, not the temporary one it was made at.
snd.filepath = "//tone.wav"


def speaker(name, loc, rot, sound, **props):
    sd = bpy.data.speakers.new(name)
    sd.sound = sound
    for k, v in props.items():
        setattr(sd, k, v)
    return link_at(bpy.data.objects.new(name, sd), loc, rot)


speaker("Speaker", (-3, 3, 1), (math.radians(90), 0, math.radians(-135)), snd, volume=0.8, pitch=1.2, distance_reference=2, distance_max=50, attenuation=1.5, cone_angle_outer=120, cone_angle_inner=60, cone_volume_outer=0.3)
speaker("Quiet", (3, -3, 1), (0, 0, 0), snd, muted=True)

# Loading the sound points the workspaces' file browsers at the home directory; they are pointed back at the file's own.
for screen in bpy.data.screens:
    for area in screen.areas:
        for space in area.spaces:
            if space.type == "FILE_BROWSER" and space.params:
                space.params.directory = b"//"
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "stage_b52.blend"), compress=True)


# ---- what Blender's API gives ----
def mat(ob):
    return [v for col in ob.matrix_world.transposed() for v in col]


def vals(data, names):
    out = {}
    for n in names:
        if not hasattr(data, n):
            continue
        v = getattr(data, n)
        if hasattr(v, "name") and not isinstance(v, str):
            v = v.name
        elif hasattr(v, "__len__") and not isinstance(v, str):
            v = list(v)
        out[n] = v
    return out


rec = {
    "scene": {
        "fps": sc.render.fps, "fps_base": sc.render.fps_base, "frame_start": sc.frame_start, "frame_end": sc.frame_end,
        "resolution": [sc.render.resolution_x, sc.render.resolution_y, sc.render.resolution_percentage],
        "pixel_aspect": [sc.render.pixel_aspect_x, sc.render.pixel_aspect_y], "scale_length": sc.unit_settings.scale_length,
        "view_transform": sc.view_settings.view_transform, "look": sc.view_settings.look, "exposure": sc.view_settings.exposure,
        "gamma": sc.view_settings.gamma, "audio_distance_model": sc.audio_distance_model,
        "mist": vals(w.mist_settings, ["start", "depth", "falloff", "intensity"]), "camera": sc.camera.name,
    },
    "lights": {},
    "cameras": {},
    "probes": {},
    "speakers": {},
    "meshes": {},
    "world": {"volume_density": vol.inputs["Density"].default_value},
}
for ob in sc.objects:
    d = ob.data
    if ob.type == "MESH":
        rec["meshes"][ob.name] = {"matrix": mat(ob)}
    elif ob.type == "LIGHT":
        r = vals(d, ["type", "color", "energy", "exposure", "use_temperature", "temperature", "temperature_color", "use_shadow", "shadow_soft_size", "normalize"])
        r.update(vals(d, {"SUN": ["angle"], "SPOT": ["spot_size", "spot_blend"], "AREA": ["shape", "size", "size_y", "spread"], "POINT": []}[d.type]))
        ll = ob.light_linking
        r["receiver"] = ll.receiver_collection.name if ll.receiver_collection else None
        r["blocker"] = ll.blocker_collection.name if ll.blocker_collection else None
        r["matrix"] = mat(ob)
        rec["lights"][ob.name] = r
    elif ob.type == "CAMERA":
        r = vals(d, ["type", "lens", "sensor_width", "sensor_height", "sensor_fit", "shift_x", "shift_y", "clip_start", "clip_end", "ortho_scale"])
        r["dof"] = vals(d.dof, ["use_dof", "focus_object", "focus_distance", "aperture_fstop", "aperture_blades"])
        r["matrix"] = mat(ob)
        rec["cameras"][ob.name] = r
    elif ob.type == "LIGHT_PROBE":
        r = vals(d, ["type", "influence_type", "influence_distance", "falloff", "clip_start", "clip_end", "intensity", "resolution_x", "resolution_y", "resolution_z"])
        r["matrix"] = mat(ob)
        rec["probes"][ob.name] = r
    elif ob.type == "SPEAKER":
        r = vals(d, ["muted", "volume", "pitch", "volume_min", "volume_max", "distance_reference", "distance_max", "attenuation", "cone_angle_outer", "cone_angle_inner", "cone_volume_outer"])
        r["sound"] = d.sound.filepath
        r["packed"] = len(d.sound.packed_file.data) if d.sound.packed_file else 0
        r["matrix"] = mat(ob)
        rec["speakers"][ob.name] = r
with open(os.path.join(OUT, "stage_b52.json"), "w") as f:
    json.dump(rec, f, indent=1, sort_keys=True)
