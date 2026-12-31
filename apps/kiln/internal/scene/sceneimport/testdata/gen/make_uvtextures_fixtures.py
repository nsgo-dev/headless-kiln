# Builds testdata/uv/uvtextures_b52.blend, bent grids with a render UV map, UVMap, and others, whose materials sample their images on them: second, colour, normal and a packed occlusion, roughness and metalness image on the second map, Tile; swapped, the same material on a grid whose render map is Tile; scaled, a colour and a normal on Tile through one Mapping; both, a colour on the render map beside a normal and an emission on Tile through a Mapping of their own; named, a colour on the render map by its name; attribute, a colour on Tile through an Attribute node; tangents, a normal map on Tile whose tangents come from the render map; part, a colour on Tile beside a noise as roughness; third, a colour on a third map; coat, a colour on Tile under a coat to bake; mirrored, a normal map on Tile through a Mapping that mirrors it; brushed, one under anisotropic highlights; and repeated, a colour on the render map through a Mapping that repeats it, an emission on Tile and a roughness to bake; and uvtextures_b52.glb, Blender's glTF export of it, so the images and UV maps kiln writes can be held to the exporter's:
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_uvtextures_fixtures.py -- <testdata/uv dir>
import bpy
import math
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
sc = bpy.context.scene


def image(name, fn, colorspace="Non-Color"):
    img = bpy.data.images.new(name, 16, 16)
    img.colorspace_settings.name = colorspace
    img.pixels = [v for y in range(16) for x in range(16) for v in (*fn(x / 15, y / 15), 1)]
    img.pack()
    return img


COLOR = image("color", lambda x, y: (0.2 + 0.6 * x, 0.3 + 0.4 * y, 0.5 * x), "sRGB")
GLOW = image("glow", lambda x, y: (0.6 * y, 0.1, 0.4 * x), "sRGB")
ORM = image("orm", lambda x, y: (0.5 + 0.5 * x, 0.2 + 0.6 * y, 1 if x > 0.5 else 0))
NORMAL = image("normal", lambda x, y: (0.35 + 0.3 * x, 0.4 + 0.2 * y, 0.95))

MAPS = {
    "UVMap": lambda x, y: (0.05 + 0.4 * x, 0.1 + 0.8 * y),
    # Turned and three times as dense as the render map.
    "Tile": lambda x, y: (1.2 * x - 0.9 * y + 0.7, 0.9 * x + 1.2 * y - 0.3),
    "Third": lambda x, y: (y, 1 - x),
}

GROUP = bpy.data.node_groups.new("glTF Material Output", "ShaderNodeTree")
GROUP.interface.new_socket("Occlusion", in_out="INPUT", socket_type="NodeSocketFloat").default_value = 1
GROUP.nodes.new("NodeGroupInput")


def grid(name, mat, maps):
    n = 4
    me = bpy.data.meshes.new(name)
    at = [(i / n, j / n) for j in range(n + 1) for i in range(n + 1)]
    faces = [(k, k + 1, k + n + 2, k + n + 1) for j in range(n) for i in range(n) for k in [j * (n + 1) + i]]
    me.from_pydata([(x, y, 0.1 * math.sin(3 * x)) for x, y in at], [], faces)
    me.shade_smooth()
    for m in maps:
        for l, d in zip(me.loops, me.uv_layers.new(name=m).data):
            d.uv = MAPS[m](*at[l.vertex_index])
    me.uv_layers[0].active_render = True
    me.materials.append(mat)
    ob = bpy.data.objects.new(name, me)
    ob.location.x = 1.2 * len(sc.collection.objects)
    sc.collection.objects.link(ob)


class Mat:
    def __init__(self, name):
        self.m = bpy.data.materials.new(name)
        self.m.use_nodes = True
        self.nt = self.m.node_tree
        self.b = self.nt.nodes["Principled BSDF"]

    def n(self, kind, **props):
        n = self.nt.nodes.new(kind)
        for k, v in props.items():
            setattr(n, k, v)
        return n

    def l(self, a, b):
        self.nt.links.new(a, b)

    def uv(self, name, scale=None):
        o = self.n("ShaderNodeUVMap", uv_map=name).outputs[0]
        if scale is None:
            return o
        m = self.n("ShaderNodeMapping")
        m.inputs["Scale"].default_value = scale
        self.l(o, m.inputs["Vector"])
        return m.outputs[0]

    def tex(self, img, vector=None):
        t = self.n("ShaderNodeTexImage", image=img)
        if vector:
            self.l(vector, t.inputs[0])
        return t.outputs[0]

    def normal(self, vector, tangents):
        nm = self.n("ShaderNodeNormalMap", uv_map=tangents)
        self.l(self.tex(NORMAL, vector), nm.inputs["Color"])
        self.l(nm.outputs[0], self.b.inputs["Normal"])


M = Mat("second")
M.l(M.tex(COLOR, M.uv("Tile")), M.b.inputs["Base Color"])
sep = M.n("ShaderNodeSeparateColor")
M.l(M.tex(ORM, M.uv("Tile")), sep.inputs[0])
out = M.n("ShaderNodeGroup", node_tree=GROUP)
M.l(sep.outputs[0], out.inputs["Occlusion"])
M.l(sep.outputs[1], M.b.inputs["Roughness"])
M.l(sep.outputs[2], M.b.inputs["Metallic"])
M.normal(M.uv("Tile"), "Tile")
grid("second", M.m, ["UVMap", "Tile"])
grid("swapped", M.m, ["Tile", "UVMap"])

M = Mat("scaled")
tile = M.uv("Tile", (2, 0.5, 1))
M.l(M.tex(COLOR, tile), M.b.inputs["Base Color"])
M.normal(tile, "Tile")
grid("scaled", M.m, ["UVMap", "Tile"])

M = Mat("both")
M.l(M.tex(COLOR), M.b.inputs["Base Color"])
M.l(M.tex(GLOW, M.uv("Tile", (2, 2, 1))), M.b.inputs["Emission Color"])
M.b.inputs["Emission Strength"].default_value = 1
M.normal(M.uv("Tile"), "Tile")
grid("both", M.m, ["UVMap", "Tile"])

M = Mat("named")
M.l(M.tex(COLOR, M.uv("UVMap")), M.b.inputs["Base Color"])
grid("named", M.m, ["UVMap", "Tile"])

M = Mat("attribute")
M.l(M.tex(COLOR, M.n("ShaderNodeAttribute", attribute_name="Tile").outputs["Vector"]), M.b.inputs["Base Color"])
grid("attribute", M.m, ["UVMap", "Tile"])

M = Mat("tangents")
M.normal(M.uv("Tile"), "")
grid("tangents", M.m, ["UVMap", "Tile"])

M = Mat("part")
M.l(M.tex(COLOR, M.uv("Tile")), M.b.inputs["Base Color"])
M.l(M.n("ShaderNodeTexNoise").outputs[0], M.b.inputs["Roughness"])
grid("part", M.m, ["UVMap", "Tile"])

M = Mat("third")
M.l(M.tex(COLOR, M.uv("Third")), M.b.inputs["Base Color"])
grid("third", M.m, ["UVMap", "Tile", "Third"])

M = Mat("coat")
M.l(M.tex(COLOR, M.uv("Tile")), M.b.inputs["Base Color"])
M.b.inputs["Coat Roughness"].default_value = 0.1
M.l(M.n("ShaderNodeTexWave").outputs["Fac"], M.b.inputs["Coat Weight"])
grid("coat", M.m, ["UVMap", "Tile"])

M = Mat("mirrored")
M.l(M.tex(COLOR, M.uv("Tile")), M.b.inputs["Base Color"])
M.normal(M.uv("Tile", (-1, 1, 1)), "Tile")
grid("mirrored", M.m, ["UVMap", "Tile"])

M = Mat("brushed")
M.l(M.tex(COLOR, M.uv("Tile")), M.b.inputs["Base Color"])
M.normal(M.uv("Tile"), "Tile")
M.b.inputs["Anisotropic"].default_value = 0.6
grid("brushed", M.m, ["UVMap", "Tile"])

M = Mat("repeated")
M.l(M.tex(COLOR, M.uv("", (8, 8, 1))), M.b.inputs["Base Color"])
M.l(M.tex(GLOW, M.uv("Tile")), M.b.inputs["Emission Color"])
M.b.inputs["Emission Strength"].default_value = 1
M.l(M.n("ShaderNodeTexWave").outputs["Fac"], M.b.inputs["Roughness"])
grid("repeated", M.m, ["UVMap", "Tile"])

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "uvtextures_b52.blend"), compress=True)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "uvtextures_b52.glb"), export_format="GLB")
