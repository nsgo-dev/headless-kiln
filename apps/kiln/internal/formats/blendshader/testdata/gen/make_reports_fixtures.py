# Builds testdata/reports_b52.blend, materials whose bakes lose something and materials like them whose bakes lose nothing, so what kiln reports of each can be checked:
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_reports_fixtures.py -- <testdata dir>
#
# leaf, rust and screen mix or add shaders without normals by an image; bent mixes two whose normals an image gives, which are lost without a mesh to put them in tangent space on. grime_stacked and grime_apart are a cube coloured by its object-space height, all its faces over one UV square and each over its own, grime_mirrored a pair of quads of the same heights sharing UVs, and grime_tiled a quad whose UVs run over two repeats of the square.
import bpy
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


def image(name, fn, colorspace="sRGB"):
    img = bpy.data.images.new(name, 16, 16, alpha=True)
    img.colorspace_settings.name = colorspace
    img.pixels = [v for y in range(16) for x in range(16) for v in fn(x / 15, y / 15)]
    img.pack()
    return img


LEAF = image("leaf", lambda x, y: (0.1 + 0.3 * x, 0.4 + 0.3 * y, 0.05, 1 if abs(x - 0.5) + abs(y - 0.5) < 0.4 else 0))
MASK = image("mask", lambda x, y: (1 if x > 0.5 else 0,) * 3 + (1,), "Non-Color")


class Mat:
    def __init__(self, name, **inputs):
        self.m = bpy.data.materials.new(name)
        self.m.use_nodes = True
        self.nt = self.m.node_tree
        self.b = self.nt.nodes["Principled BSDF"]
        self.out = self.nt.nodes["Material Output"]
        for k, v in inputs.items():
            self.b.inputs[k.replace("_", " ")].default_value = v

    def n(self, kind, **props):
        n = self.nt.nodes.new(kind)
        for k, v in props.items():
            setattr(n, k, v)
        return n

    def l(self, a, b):
        self.nt.links.new(a, b)


def mesh(name, mat, verts, faces, uvs):
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, [], faces)
    uv = me.uv_layers.new(name="UVMap").data
    for l, c in zip(uv, uvs):
        l.uv = c
    me.materials.append(mat.m)
    sc.collection.objects.link(bpy.data.objects.new(name, me))


SQUARE = [(0, 0), (1, 0), (1, 1), (0, 1)]


def quad(mat):
    mesh(mat.m.name, mat, [(0, 0, 0), (2, 0, 0), (2, 2, 0), (0, 2, 0)], [(0, 1, 2, 3)], SQUARE)


# A cut-out leaf: the Principled BSDF over transparency by the image's alpha.
M = Mat("leaf", Roughness=0.6, IOR=1.4)
t, mx, tr = M.n("ShaderNodeTexImage", image=LEAF), M.n("ShaderNodeMixShader"), M.n("ShaderNodeBsdfTransparent")
M.l(t.outputs[0], M.b.inputs["Base Color"])
M.l(t.outputs[1], mx.inputs[0])
M.l(tr.outputs[0], mx.inputs[1])
M.l(M.b.outputs[0], mx.inputs[2])
M.l(mx.outputs[0], M.out.inputs[0])
quad(M)


def mixed(name):
    M = Mat(name, Base_Color=(0.1, 0.3, 0.6, 1), Roughness=0.3, Metallic=1)
    b2 = M.n("ShaderNodeBsdfPrincipled")
    b2.inputs["Base Color"].default_value = (0.4, 0.15, 0.05, 1)
    b2.inputs["Roughness"].default_value = 0.95
    t, mx = M.n("ShaderNodeTexImage", image=MASK), M.n("ShaderNodeMixShader")
    M.l(t.outputs[0], mx.inputs[0])
    M.l(M.b.outputs[0], mx.inputs[1])
    M.l(b2.outputs[0], mx.inputs[2])
    M.l(mx.outputs[0], M.out.inputs[0])
    return M


quad(mixed("rust"))

M = Mat("screen", Base_Color=(0.02, 0.02, 0.02, 1))
em, t, ad = M.n("ShaderNodeEmission"), M.n("ShaderNodeTexImage", image=LEAF), M.n("ShaderNodeAddShader")
em.inputs[1].default_value = 4
M.l(t.outputs[0], em.inputs[0])
M.l(M.b.outputs[0], ad.inputs[0])
M.l(em.outputs[0], ad.inputs[1])
M.l(ad.outputs[0], M.out.inputs[0])
quad(M)

# The same metal and rust, the metal's normals the image's own colours.
M = mixed("bent")
t = M.n("ShaderNodeTexImage", image=LEAF)
M.l(t.outputs[0], M.b.inputs["Normal"])
quad(M)


def grime(name):
    M = Mat(name)
    tc, sp, mr = M.n("ShaderNodeTexCoord"), M.n("ShaderNodeSeparateXYZ"), M.n("ShaderNodeMapRange")
    mr.inputs[1].default_value, mr.inputs[2].default_value = -1, 1
    M.l(tc.outputs["Object"], sp.inputs[0])
    M.l(sp.outputs[2], mr.inputs[0])
    M.l(mr.outputs[0], M.b.inputs["Base Color"])
    return M


CUBE = [(x, y, z) for z in (-1, 1) for x, y in ((-1, -1), (1, -1), (1, 1), (-1, 1))]
SIDES = [(3, 2, 1, 0), (4, 5, 6, 7), (0, 1, 5, 4), (1, 2, 6, 5), (2, 3, 7, 6), (3, 0, 4, 7)]
mesh("grime_stacked", grime("grime_stacked"), CUBE, SIDES, SQUARE * 6)
# Neighbouring squares share their edges.
mesh("grime_apart", grime("grime_apart"), CUBE, SIDES, [((i % 3 + u) / 3, (i // 3 + v) / 2) for i in range(6) for u, v in SQUARE])
mesh("grime_mirrored", grime("grime_mirrored"), [(-2, 0, -1), (0, 0, -1), (0, 0, 1), (-2, 0, 1), (2, 0, -1), (2, 0, 1)], [(1, 0, 3, 2), (1, 4, 5, 2)], SQUARE * 2)
mesh("grime_tiled", grime("grime_tiled"), [(-1, 0, -1), (1, 0, -1), (1, 0, 1), (-1, 0, 1)], [(0, 1, 2, 3)], [(u, 2 * v) for u, v in SQUARE])

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "reports_b52.blend"), compress=True)
