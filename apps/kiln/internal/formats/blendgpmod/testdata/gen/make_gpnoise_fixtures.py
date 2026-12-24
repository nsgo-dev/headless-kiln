# Builds testdata/gpnoise_<suffix>.blend, one Grease Pencil object per Noise modifier setting (position, strength, thickness and UV noise, with Random off, in Step mode and in Keyframe mode, clamped, weighted by a vertex group, limited to a layer and seeded apart), all sharing one drawing of two layers: an open 3D wave with varying radius, opacity and rotation, a cyclic filled square, a straight stroke, a dot, a stroke that turns straight back and, on the second layer, a vertical stroke and a curve, the first layer keyed again at frame 6; and gpnoise_<suffix>.json, the strokes Blender evaluates for each object at frames 1, 3, 4, 6 and 9, layer by layer, so blendgpmod's Noise modifier can be held to Blender's.
#
#   timeout 300 Blender -b --factory-startup --disable-autoexec --python make_gpnoise_fixtures.py -- <testdata dir> <suffix>
import bpy
import json
import math
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]
FRAMES = [1, 3, 4, 6, 9]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
scene.frame_start, scene.frame_end = 1, 9

ink = bpy.data.materials.new("Ink")
bpy.data.materials.create_gpencil_data(ink)
paper = bpy.data.materials.new("Paper")
bpy.data.materials.create_gpencil_data(paper)
paper.grease_pencil.show_fill = True

base = bpy.data.grease_pencils.new("Base")
base.materials.append(ink)
base.materials.append(paper)


def stroke(d, points, material=0, cyclic=False, radius=0.02, opacity=1.0, rotation=0.0):
    d.add_strokes([len(points)])
    s = d.strokes[len(d.strokes) - 1]
    s.material_index, s.cyclic = material, cyclic
    for i, p in enumerate(s.points):
        p.position = points[i]
        p.radius = radius(i) if callable(radius) else radius
        p.opacity = opacity(i) if callable(opacity) else opacity
        p.rotation = rotation(i) if callable(rotation) else rotation


a = base.layers.new("A")
d = a.frames.new(1).drawing
stroke(d, [(-1 + 2 * i / 11, 0.3 * math.sin(i * 0.7), 0.05 * i * i) for i in range(12)], radius=lambda i: 0.01 + 0.003 * i, opacity=lambda i: 1 - 0.05 * i, rotation=lambda i: -1.2 + 0.25 * i)
stroke(d, [(-0.4, -0.4, 0), (0.4, -0.4, 0), (0.5, 0.4, 0), (-0.4, 0.4, 0)], material=1, cyclic=True, opacity=0.9)
stroke(d, [(0.1 * i, 0.2 * i, 0.05 * i) for i in range(4)], radius=0.015)
stroke(d, [(0.3, -0.7, 0.2)], radius=0.04)
stroke(d, [(0, 0.8, 0), (0.3, 0.8, 0), (0.15, 0.8, 0), (0.45, 0.8, 0)])
a.frames.copy(1, 6)
b = base.layers.new("B")
d = b.frames.new(1).drawing
stroke(d, [(0.9, 0.1, 0.1 * i) for i in range(4)])
stroke(d, [(-0.8 + 0.15 * i, 0.6 + 0.1 * math.cos(i), 0.02 * i) for i in range(8)], opacity=0.8)

OBJECTS = []


def obj(name, mod_name="Noise", **props):
    ob = bpy.data.objects.new(name, base)
    scene.collection.objects.link(ob)
    md = ob.modifiers.new(mod_name, "GREASE_PENCIL_NOISE")
    md.factor, md.use_random, md.noise_scale = 0.0, False, 1.0
    for k, v in props.items():
        setattr(md, k, v)
    OBJECTS.append(ob)
    return ob


obj("Position", factor=0.8, noise_scale=0.6, noise_offset=0.3)
obj("Thickness", factor_thickness=0.9)
obj("Strength", factor_strength=0.7, noise_offset=2.5)
obj("UV", factor_uvs=0.8, noise_scale=0.4)
obj("AllStep", factor=0.5, factor_strength=0.4, factor_thickness=0.5, factor_uvs=0.5, noise_scale=0.35, use_random=True, step=3)
obj("AllEveryFrame", factor=0.5, factor_strength=0.4, factor_thickness=0.5, factor_uvs=0.5, use_random=True, step=1)
obj("AllKeyframe", factor=0.5, factor_strength=0.4, factor_thickness=0.5, factor_uvs=0.5, noise_scale=0.7, use_random=True, random_mode="KEYFRAME")
obj("Clamped", factor=3.0, factor_strength=2.0, factor_thickness=2.5, factor_uvs=3.0)
obj("Weighted", factor=0.6, factor_thickness=0.6, factor_uvs=0.6, vertex_group_name="W")
obj("WeightedInverted", factor=0.6, factor_strength=0.6, vertex_group_name="W", invert_vertex_group=True)
obj("LayerA", factor=0.7, factor_thickness=0.4, tree_node_filter="A")
obj("Nöise Ünicode", mod_name="Jitter.001", factor=0.9, seed=2147480000, noise_offset=7.25)

# Vertex groups belong to the Grease Pencil data, so the first object adds them for all; the weights go on the shared drawings' points, numbered across their strokes.
OBJECTS[0].vertex_groups.new(name="W")
for layer in base.layers:
    for fr in layer.frames:
        n = len(fr.drawing.strokes) and sum(len(s.points) for s in fr.drawing.strokes)
        fr.drawing.set_vertex_weights(vertex_group_name="W", indices=list(range(n)), weights=[(i % 5) / 4 for i in range(n)], assign_mode="REPLACE")

golden = {"blender": bpy.app.version_string, "objects": {}}
for ob in OBJECTS:
    frames = []
    for frame in FRAMES:
        scene.frame_set(frame)
        ev = ob.evaluated_get(bpy.context.evaluated_depsgraph_get()).data
        layers = []
        for layer in ev.layers:
            fr = layer.get_frame_at(frame)
            strokes = []
            for s in fr.drawing.strokes if fr else []:
                strokes.append({"fill_opacity": round(s.fill_opacity, 6), "points": [[round(x, 6) for x in (*p.position, p.radius, p.opacity, p.rotation)] for p in s.points]})
            layers.append({"name": layer.name, "strokes": strokes})
        frames.append(layers)
    golden["objects"][ob.name] = frames
scene.frame_set(1)

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, f"gpnoise_{SUFFIX}.blend"), compress=True)
# One line per object and frame keeps the golden file short and its diffs readable.
with open(os.path.join(OUT, f"gpnoise_{SUFFIX}.json"), "w") as f:
    f.write('{"blender": %s, "frames": %s, "objects": {\n' % (json.dumps(golden["blender"]), json.dumps(list(FRAMES))))
    f.write(",\n".join("%s: [\n%s]" % (json.dumps(k), ",\n".join(json.dumps(fr, separators=(",", ":"), ensure_ascii=False) for fr in v)) for k, v in golden["objects"].items()))
    f.write("\n}}\n")
