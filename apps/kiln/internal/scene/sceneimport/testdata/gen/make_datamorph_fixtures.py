# Builds testdata/datamorph_b52.blend, meshes whose UV maps and colours change over the scene's frames 1 to 6, and datamorph_b52.json, each mesh's corners as Blender evaluates them at every frame: the corner's vertex, its position in the object's space, its UV in each UV map, in the maps' order, and the colour its material reads, linear. Keyed is a grid whose mesh action keys, as AnimAll does, a corner of its render UV map as uv_layers["UVMap"].data[i].uv, a corner of its second map as attributes["Second"].data[i].vector and a corner of its float colour as attributes["Col"].data[i].color, each at a vertex other faces share; Bytes is a quad whose byte point colour is keyed as color_attributes["PCol"].data[i].color and attributes["PCol"].data[i].color_srgb; Warped is a grid under a UV Warp modifier whose offset and rotation the object's action keys. The file is saved at frame 3.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_datamorph_fixtures.py -- <testdata dir>
import bpy
import json
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

OUT = sys.argv[sys.argv.index("--") + 1 :][0]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
scene.render.fps = 24
scene.frame_start, scene.frame_end = 1, 6


def material(name, attr):
    """A material named name whose base colour is the colour attribute attr."""
    mat = bpy.data.materials.new(name)
    mat.use_nodes = True
    nt = mat.node_tree
    bsdf = nt.nodes["Principled BSDF"]
    col = nt.nodes.new("ShaderNodeVertexColor")
    col.layer_name = attr
    nt.links.new(col.outputs["Color"], bsdf.inputs["Base Color"])
    return mat


def mesh_object(name, x, vs, fs, mat=None):
    """An object named name at x whose mesh, also named name, has vertices vs and faces fs and material mat."""
    me = bpy.data.meshes.new(name)
    me.from_pydata(vs, [], fs)
    if mat is not None:
        me.materials.append(mat)
    o = bpy.data.objects.new(name, me)
    o.location.x = x
    scene.collection.objects.link(o)
    return o, me


def uv_map(me, name, uv):
    """Gives mesh me a UV map named name whose corner at vertex v is uv(v's position)."""
    layer = me.uv_layers.new(name=name)
    for loop in me.loops:
        layer.data[loop.index].uv = uv(me.vertices[loop.vertex_index].co)


def linear(idb):
    """Makes every key of the action of ID idb linear."""
    for layer in idb.animation_data.action.layers:
        for strip in layer.strips:
            for bag in strip.channelbags:
                for fc in bag.fcurves:
                    for kp in fc.keyframe_points:
                        kp.interpolation = "LINEAR"


n = 2
grid = [(i / n, j / n, 0.0) for j in range(n + 1) for i in range(n + 1)]
quads = [(j * (n + 1) + i, j * (n + 1) + i + 1, (j + 1) * (n + 1) + i + 1, (j + 1) * (n + 1) + i) for j in range(n) for i in range(n)]

keyed, me = mesh_object("Keyed", 0, grid, quads, material("Painted", "Col"))
uv_map(me, "UVMap", lambda p: (p.x, p.y))
uv_map(me, "Second", lambda p: (p.y, 0.5 * p.x))
col = me.color_attributes.new("Col", "FLOAT_COLOR", "CORNER")
for loop in me.loops:
    p = me.vertices[loop.vertex_index].co
    col.data[loop.index].color = (p.x, p.y, 0.25, 1.0)
# Corner 2 is face 0's at vertex 4, corner 5 face 1's at vertex 2 and corner 6 face 1's at vertex 5, each of which another face shares.
for f, t in [(1, 0.0), (6, 1.0)]:
    me.uv_layers["UVMap"].data[2].uv = (0.5 + 0.3 * t, 0.5 - 0.2 * t)
    me.keyframe_insert('uv_layers["UVMap"].data[2].uv', frame=f)
    me.attributes["Second"].data[5].vector = (0.4 * t, 0.5 + 0.25 * t)
    me.keyframe_insert('attributes["Second"].data[5].vector', frame=f)
    me.attributes["Col"].data[6].color = (1.0 - t, 0.5 + 0.5 * t, 0.25 + t, 1.0 - 0.5 * t)
    me.keyframe_insert('attributes["Col"].data[6].color', frame=f)
linear(me)

bytes_, me = mesh_object("Bytes", 2, [(0, 0, 0), (1, 0, 0), (1, 1, 0), (0, 1, 0)], [(0, 1, 2, 3)], material("Bytes", "PCol"))
pcol = me.color_attributes.new("PCol", "BYTE_COLOR", "POINT")
for i, c in enumerate([(0.2, 0.4, 0.6, 1.0), (1.0, 0.2, 0.0, 1.0), (0.5, 0.5, 0.5, 1.0), (0.0, 0.3, 0.9, 1.0)]):
    pcol.data[i].color = c
for f, t in [(1, 0.0), (6, 1.0)]:
    me.color_attributes["PCol"].data[1].color = (1.0 - 0.9 * t, 0.2 + 0.7 * t, 0.4 * t, 1.0 - 0.5 * t)
    me.keyframe_insert('color_attributes["PCol"].data[1].color', frame=f)
    me.attributes["PCol"].data[2].color_srgb = (0.5 + 0.5 * t, 0.5 - 0.5 * t, 0.5 - 0.25 * t, 1.0)
    me.keyframe_insert('attributes["PCol"].data[2].color_srgb', frame=f)
linear(me)

warped, me = mesh_object("Warped", 4, grid, quads)
uv_map(me, "UVMap", lambda p: (p.x, p.y))
md = warped.modifiers.new("UVWarp", "UV_WARP")
md.uv_layer = "UVMap"
md.center = (0.5, 0.5)
for f, t in [(1, 0.0), (6, 1.0)]:
    md.offset = (0.5 * t, 0.25 * t)
    md.rotation = 0.5 * t
    warped.keyframe_insert('modifiers["UVWarp"].offset', frame=f)
    warped.keyframe_insert('modifiers["UVWarp"].rotation', frame=f)
linear(warped)

objects = {"Keyed": (keyed, "Col"), "Bytes": (bytes_, "PCol"), "Warped": (warped, None)}
truth = {}
for f in range(scene.frame_start, scene.frame_end + 1):
    scene.frame_set(f)
    dg = bpy.context.evaluated_depsgraph_get()
    frame = {}
    for name, (o, cname) in objects.items():
        ev = o.evaluated_get(dg)
        m = ev.to_mesh()
        corners = []
        for loop in m.loops:
            v = loop.vertex_index
            c = {"v": v, "p": [round(x, 6) for x in m.vertices[v].co], "uv": [[round(x, 6) for x in layer.data[loop.index].uv] for layer in m.uv_layers]}
            if cname is not None:
                a = m.color_attributes[cname]
                c["c"] = [round(x, 6) for x in a.data[loop.index if a.domain == "CORNER" else v].color]
            corners.append(c)
        frame[name] = corners
        ev.to_mesh_clear()
    truth[str(f)] = frame

scene.frame_set(3)
os.makedirs(OUT, exist_ok=True)
with open(os.path.join(OUT, "datamorph_b52.json"), "w") as fp:
    json.dump(truth, fp, separators=(",", ":"), sort_keys=True)
    fp.write("\n")
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "datamorph_b52.blend"), compress=True, relative_remap=False)
