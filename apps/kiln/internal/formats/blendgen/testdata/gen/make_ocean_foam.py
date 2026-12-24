# Builds testdata/oceanfoam_b52.blend, meshes run through the Ocean modifier with its foam layer on, and oceanfoam_b52.json.gz, each such mesh as Blender evaluates it: its settings, its positions, every vertex's foam byte and the colour attributes it carries, so blendgen's foam rule can be held to Blender's, recomputed from Blender's own surface; and the objects whose settings kiln does not evaluate.
#
# Every generated grid has an odd number of cells a side, so its wavenumbers have no Nyquist row, and the wind blows along the grid's Y axis with some alignment, so no wave runs along X: on the rows of the grid's halved spectrum Blender keeps only the real part of, the wavenumbers along X, its height and Jacobian could not be told apart.
#
#   timeout 300 Blender -b --factory-startup --python make_ocean_foam.py -- <blendgen testdata dir>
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

OUT = os.path.abspath(sys.argv[sys.argv.index("--") + 1])
bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
row = [0]
golden = {"unsupported": []}
cases = []


def obj(name, unsupported=False, colour=None, grid=False, **settings):
    """An object with an Ocean modifier of the settings given over a 2 m plane, or a 10 m grid of 4 by 4 faces, carrying a byte colour of the name colour on its corners if given."""
    if grid:
        bpy.ops.mesh.primitive_grid_add(x_subdivisions=4, y_subdivisions=4, size=10)
    else:
        bpy.ops.mesh.primitive_plane_add(size=2)
    ob = bpy.context.active_object
    ob.name = ob.data.name = name
    ob.location = (row[0] * 120, 0, 0)
    row[0] += 1
    if colour is not None:
        col = ob.data.color_attributes.new(colour, "BYTE_COLOR", "CORNER")
        for i, d in enumerate(col.data):
            d.color = ((i % 7) / 7, 0.5, 1 - (i % 5) / 5, 1)
    md = ob.modifiers.new("Ocean", "OCEAN")
    md.use_foam = True
    md.wave_direction, md.wave_alignment = math.pi / 2, 2
    for k, v in settings.items():
        setattr(md, k, v)
    if unsupported:
        golden["unsupported"].append(name)
    else:
        cases.append(ob)
    return ob


obj("FoamGrid", viewport_resolution=5, choppiness=1.0, wave_scale=1.5, foam_coverage=0.3, time=2.5, random_seed=3, foam_layer_name="foam")
obj("FoamClamp", viewport_resolution=3, choppiness=2.0, foam_coverage=0.0, time=7, wave_alignment=1, foam_layer_name="foam")
obj("FoamSaturate", viewport_resolution=5, spectrum="PIERSON_MOSKOWITZ", choppiness=1.0, foam_coverage=0.6, time=1, foam_layer_name="whitecaps")
obj("FoamTiles", viewport_resolution=3, repeat_x=2, repeat_y=3, wave_direction=-math.pi / 2, wave_alignment=3, choppiness=1.5, size=1.7, foam_coverage=0.1, time=2.25, random_seed=5, colour="foam", foam_layer_name="foam")
obj("FoamFlat", grid=True, geometry_mode="DISPLACE", choppiness=0.0, foam_coverage=0.42, colour="Attribute", foam_layer_name="")
obj("SprayOn", unsupported=True, viewport_resolution=3, use_spray=True)

deps = bpy.context.evaluated_depsgraph_get()
for ob in cases:
    md = ob.modifiers["Ocean"]
    me = ob.evaluated_get(deps).to_mesh()
    foamname = md.foam_layer_name or "Attribute"
    layers = [a for a in me.color_attributes if a.name.split(".")[0] == foamname.split(".")[0]]
    layer = layers[-1]
    foam = [None] * len(me.vertices)
    for lp in me.loops:
        c = layer.data[lp.index].color_srgb
        b = round(c[0] * 255)
        # The foam is grey, opaque and the same at every corner of a vertex.
        assert round(c[1] * 255) == b and round(c[2] * 255) == b and round(c[3] * 255) == 255
        assert foam[lp.vertex_index] in (None, b)
        foam[lp.vertex_index] = b
    golden[ob.name] = {
        "Mode": md.geometry_mode, "N": md.viewport_resolution ** 2, "RepeatX": md.repeat_x, "RepeatY": md.repeat_y,
        "SpatialSize": md.spatial_size, "Size": md.size, "Choppiness": md.choppiness, "Coverage": md.foam_coverage,
        "Positions": [list(v.co) for v in me.vertices],
        "Foam": foam, "FoamLayer": layer.name,
        "Colors": [[a.name, a.domain, a.data_type] for a in me.color_attributes],
    }
    ob.evaluated_get(deps).to_mesh_clear()

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "oceanfoam_b52.blend"), compress=True)
with open(os.path.join(OUT, "oceanfoam_b52.json.gz"), "wb") as f:
    f.write(gzip.compress(json.dumps(golden, separators=(",", ":"), sort_keys=True).encode(), mtime=0))
print("wrote", len(cases), "cases")
