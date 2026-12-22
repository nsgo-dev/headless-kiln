# Builds testdata/shader_b52.blend, one object per case with a material of shader nodes, and testdata/golden.json.gz, what Cycles bakes from each, with the Blender that runs it, so they can be made again:
#
#   timeout 600 Blender -b --factory-startup --python make_fixtures.py -- <testdata dir> [--only case,case]
#
# With --only, the .blend is still built whole but only the named cases are baked; every other case keeps its entry from the golden already in the directory, so adding a case leaves the others' goldens as they were.
#
# Every case's material feeds a Principled BSDF (or a mix of shaders) from the nodes under test. For each linked Principled input the golden holds Cycles' EMIT bake of a copy of the material whose output is an emission of what feeds that input, so the value kiln reads for the input is checked texel by texel; a case may also record a tangent-space NORMAL bake of the material itself, an EMIT bake of its own emission, or, for a mix with transparency, EMIT bakes of the mix with its BSDF turned into an emission of its base colour and of white, which give the base colour times alpha and the alpha. Images are generated here and packed into the file.
import bpy
import gzip
import json
import math
import os
import sys

from mathutils import Vector

ARGS = sys.argv[sys.argv.index("--") + 1 :]
OUT = ARGS[0]
ONLY = set(ARGS[ARGS.index("--only") + 1].split(",")) if "--only" in ARGS else None


def reset():
    bpy.ops.wm.read_factory_settings(use_empty=True)
    sc = bpy.context.scene
    sc.render.engine = "CYCLES"
    sc.cycles.device = "CPU"
    sc.cycles.samples = 1
    sc.render.bake.margin = 0
    sc.render.bake.use_clear = True


# ---- images ----


def make_image(name, w, h, fn, colorspace="sRGB", alpha=False):
    img = bpy.data.images.new(name, w, h, alpha=alpha)
    img.colorspace_settings.name = colorspace
    px = []
    for y in range(h):
        for x in range(w):
            px.extend(fn(x, y))
    img.pixels = px
    img.pack()
    return img


def q(v):
    return round(min(max(v, 0.0), 1.0) * 255) / 255


def images():
    out = {}
    out["a"] = make_image("img_a", 16, 16, lambda x, y: (q(x / 15), q(y / 15), q(((x + y) % 4) / 3), 1))
    out["b"] = make_image("img_b", 16, 16, lambda x, y: (q((x * 7 % 16) / 15), q((y * 5 % 16) / 15), q(0.3 + 0.4 * math.sin(x * 0.7)), 1))
    out["mask"] = make_image("mask", 16, 16, lambda x, y: (q(x * y / 225),) * 3 + (1,), "Non-Color")

    def height(x, y):
        v = q(0.5 + 0.5 * math.sin(2 * math.pi * x / 16) * math.cos(2 * math.pi * y / 16))
        return (v, v, v, 1)

    out["height"] = make_image("height", 16, 16, height, "Non-Color")

    def normal(x, y):
        dx = 0.6 * math.cos(2 * math.pi * x / 16) * math.cos(2 * math.pi * y / 8)
        dy = -0.6 * math.sin(2 * math.pi * x / 16) * math.sin(2 * math.pi * y / 8)
        n = Vector((-dx, -dy, 1)).normalized()
        return (q(n.x * 0.5 + 0.5), q(n.y * 0.5 + 0.5), q(n.z * 0.5 + 0.5), 1)

    out["normal"] = make_image("normal", 16, 16, normal, "Non-Color")
    out["alpha"] = make_image("alpha", 16, 16, lambda x, y: (q(0.9 - y / 30), q(0.2 + x / 30), q(0.5), q(x / 15)), alpha=True)
    return out


# ---- objects ----


def plane(name, cuts=0, loc=(0, 0, 0), rot=(0, 0, 0), scale=(1, 1, 1)):
    bpy.ops.mesh.primitive_plane_add(size=2, location=loc, rotation=rot)
    ob = bpy.context.object
    ob.name = name
    ob.scale = scale
    if cuts:
        bpy.ops.object.mode_set(mode="EDIT")
        bpy.ops.mesh.subdivide(number_cuts=cuts)
        bpy.ops.object.mode_set(mode="OBJECT")
    return ob


def sphere(name, loc=(0, 0, 0)):
    bpy.ops.mesh.primitive_uv_sphere_add(segments=16, ring_count=8, radius=1, location=loc)
    ob = bpy.context.object
    ob.name = name
    bpy.ops.object.shade_smooth()
    return ob


def cube(name, loc=(0, 0, 0)):
    bpy.ops.mesh.primitive_cube_add(size=2, location=loc)
    ob = bpy.context.object
    ob.name = name
    return ob


def mirror_sheet(name, loc=(0, 0, 0)):
    """A smooth, saddle-curved 6x6 grid whose two halves are UV islands mirrored left to right, so tangents vary over it and the left island's tangent sign is negative. One quad's UVs collapse onto its first corner's, so its triangles have no UV area."""
    n = 6
    verts = []
    for j in range(n + 1):
        for i in range(n + 1):
            x, y = -1 + 2 * i / n, -1 + 2 * j / n
            verts.append((x, y, 0.3 * x * x - 0.2 * y * y + 0.1 * x * y))
    faces = [(j * (n + 1) + i, j * (n + 1) + i + 1, (j + 1) * (n + 1) + i + 1, (j + 1) * (n + 1) + i) for j in range(n) for i in range(n)]
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, [], faces)
    me.update()
    ob = bpy.data.objects.new(name, me)
    bpy.context.collection.objects.link(ob)
    ob.location = loc
    uv = me.uv_layers.new(name="UVMap")
    for f in me.polygons:
        right = sum(me.vertices[v].co.x for v in f.vertices) > 0
        for li in f.loop_indices:
            co = me.vertices[me.loops[li].vertex_index].co
            u = 0.52 + 0.46 * co.x if right else 0.02 - 0.46 * co.x
            uv.data[li].uv = (u, 0.04 + 0.46 * (co.y + 1) + 0.03 * co.x * co.x)
    flat = me.polygons[n * 2 + 4]
    first = tuple(uv.data[flat.loop_indices[0]].uv)
    for li in flat.loop_indices:
        uv.data[li].uv = first
    for f in me.polygons:
        f.use_smooth = True
    bpy.context.view_layer.objects.active = ob
    return ob


def material(ob, name):
    mat = bpy.data.materials.new(name)
    mat.use_nodes = True
    ob.data.materials.append(mat)
    nt = mat.node_tree
    p = next(n for n in nt.nodes if n.bl_idname == "ShaderNodeBsdfPrincipled")
    return mat, nt, p


def node(nt, idname, **props):
    n = nt.nodes.new(idname)
    for k, v in props.items():
        setattr(n, k, v)
    return n


def link(nt, a, b):
    nt.links.new(a, b)


def ident(sockets, name):
    """The socket of the identifier, for nodes whose modes repeat socket names."""
    return next(x for x in sockets if x.identifier == name)


def teximage(nt, img, **props):
    return node(nt, "ShaderNodeTexImage", image=img, **props)


# ---- cases ----

CASES = []


def case(size, extra=()):
    def wrap(fn):
        CASES.append((fn.__name__, fn, size, extra))
        return fn

    return wrap


@case(32)
def mapping_image(ob, nt, p, im):
    tc = node(nt, "ShaderNodeTexCoord")
    mp = node(nt, "ShaderNodeMapping", vector_type="POINT")
    mp.inputs["Location"].default_value = (0.1, 0.2, 0)
    mp.inputs["Rotation"].default_value = (0, 0, math.radians(30))
    mp.inputs["Scale"].default_value = (1.5, 0.8, 1)
    t = teximage(nt, im["a"])
    link(nt, tc.outputs["UV"], mp.inputs["Vector"])
    link(nt, mp.outputs["Vector"], t.inputs["Vector"])
    link(nt, t.outputs["Color"], p.inputs["Base Color"])


@case(32)
def mix_images(ob, nt, p, im):
    a, b, m = teximage(nt, im["a"]), teximage(nt, im["b"]), teximage(nt, im["mask"])
    mx = node(nt, "ShaderNodeMix", data_type="RGBA", blend_type="MIX")
    link(nt, m.outputs["Color"], ident(mx.inputs, "Factor_Float"))
    link(nt, a.outputs["Color"], ident(mx.inputs, "A_Color"))
    link(nt, b.outputs["Color"], ident(mx.inputs, "B_Color"))
    link(nt, ident(mx.outputs, "Result_Color"), p.inputs["Base Color"])


@case(32)
def ramp_mask(ob, nt, p, im):
    m = teximage(nt, im["mask"])
    r = node(nt, "ShaderNodeValToRGB")
    cr = r.color_ramp
    cr.interpolation = "EASE"
    cr.elements[0].position, cr.elements[0].color = 0.1, (0.05, 0.1, 0.6, 0.2)
    cr.elements[1].position, cr.elements[1].color = 0.9, (0.9, 0.7, 0.1, 1.0)
    e = cr.elements.new(0.45)
    e.color = (0.8, 0.1, 0.2, 0.6)
    link(nt, m.outputs["Color"], r.inputs["Fac"])
    link(nt, r.outputs["Color"], p.inputs["Base Color"])
    link(nt, r.outputs["Alpha"], p.inputs["Roughness"])


@case(32, ("normal",))
def normal_bump(ob, nt, p, im):
    n = teximage(nt, im["normal"])
    nm = node(nt, "ShaderNodeNormalMap", space="TANGENT")
    nm.inputs["Strength"].default_value = 0.8
    h = teximage(nt, im["height"])
    b = node(nt, "ShaderNodeBump")
    b.inputs["Strength"].default_value = 0.7
    b.inputs["Distance"].default_value = 0.05
    link(nt, n.outputs["Color"], nm.inputs["Color"])
    link(nt, nm.outputs["Normal"], b.inputs["Normal"])
    link(nt, h.outputs["Color"], b.inputs["Height"])
    link(nt, b.outputs["Normal"], p.inputs["Normal"])


@case(32, ("closure",))
def mix_shader(ob, nt, p, im):
    a, m = teximage(nt, im["a"]), teximage(nt, im["mask"])
    tr = node(nt, "ShaderNodeBsdfTransparent")
    ms = node(nt, "ShaderNodeMixShader")
    out = next(n for n in nt.nodes if n.bl_idname == "ShaderNodeOutputMaterial")
    link(nt, a.outputs["Color"], p.inputs["Base Color"])
    link(nt, m.outputs["Color"], ms.inputs["Fac"])
    link(nt, p.outputs["BSDF"], ms.inputs[1])
    link(nt, tr.outputs["BSDF"], ms.inputs[2])
    link(nt, ms.outputs["Shader"], out.inputs["Surface"])


@case(16)
def math_nodes(ob, nt, p, im):
    tc = node(nt, "ShaderNodeTexCoord")
    sep = node(nt, "ShaderNodeSeparateXYZ")
    link(nt, tc.outputs["UV"], sep.inputs["Vector"])

    def math(op, a, b=None, c=None, clamp=False):
        n = node(nt, "ShaderNodeMath", operation=op, use_clamp=clamp)
        for i, v in enumerate((a, b, c)):
            if v is None:
                continue
            if isinstance(v, (int, float)):
                n.inputs[i].default_value = v
            else:
                link(nt, v, n.inputs[i])
        return n.outputs[0]

    a = math("MULTIPLY", sep.outputs["X"], 3.0)
    s = math("SINE", a)
    c = math("MULTIPLY_ADD", s, 0.5, 0.5)
    d = math("POWER", sep.outputs["Y"], 1.7)
    e = math("SMOOTH_MIN", c, d, 0.3)
    f = math("WRAP", math("ADD", sep.outputs["X"], sep.outputs["Y"]), 0.2, 0.9)
    g = math("PINGPONG", math("MULTIPLY", sep.outputs["Y"], 2.5), 0.7, clamp=True)
    cx = node(nt, "ShaderNodeCombineXYZ")
    link(nt, c, cx.inputs["X"])
    link(nt, d, cx.inputs["Y"])
    link(nt, e, cx.inputs["Z"])
    link(nt, cx.outputs["Vector"], p.inputs["Base Color"])
    link(nt, f, p.inputs["Roughness"])
    link(nt, g, p.inputs["Metallic"])


@case(16)
def vector_math(ob, nt, p, im):
    tc = node(nt, "ShaderNodeTexCoord")
    cr = node(nt, "ShaderNodeVectorMath", operation="CROSS_PRODUCT")
    cr.inputs[1].default_value = (0.3, 0.5, 0.8)
    link(nt, tc.outputs["UV"], cr.inputs[0])
    nz = node(nt, "ShaderNodeVectorMath", operation="NORMALIZE")
    link(nt, cr.outputs[0], nz.inputs[0])
    ab = node(nt, "ShaderNodeVectorMath", operation="ABSOLUTE")
    link(nt, nz.outputs[0], ab.inputs[0])
    link(nt, ab.outputs[0], p.inputs["Base Color"])
    ln = node(nt, "ShaderNodeVectorMath", operation="LENGTH")
    link(nt, tc.outputs["UV"], ln.inputs[0])
    link(nt, ln.outputs["Value"], p.inputs["Roughness"])
    fr = node(nt, "ShaderNodeVectorMath", operation="FRACTION")
    sc = node(nt, "ShaderNodeVectorMath", operation="SCALE")
    sc.inputs["Scale"].default_value = 2.7
    link(nt, tc.outputs["UV"], sc.inputs[0])
    link(nt, sc.outputs[0], fr.inputs[0])
    link(nt, fr.outputs[0], p.inputs["Emission Color"])


@case(16)
def map_range_clamp(ob, nt, p, im):
    tc = node(nt, "ShaderNodeTexCoord")
    sep = node(nt, "ShaderNodeSeparateXYZ")
    link(nt, tc.outputs["UV"], sep.inputs["Vector"])
    mr = node(nt, "ShaderNodeMapRange", interpolation_type="SMOOTHSTEP")
    mr.inputs["From Min"].default_value, mr.inputs["From Max"].default_value = 0.2, 0.8
    mr.inputs["To Min"].default_value, mr.inputs["To Max"].default_value = 0.1, 0.9
    link(nt, sep.outputs["X"], mr.inputs["Value"])
    cl = node(nt, "ShaderNodeClamp", clamp_type="MINMAX")
    cl.inputs["Min"].default_value, cl.inputs["Max"].default_value = 0.3, 0.6
    link(nt, sep.outputs["Y"], cl.inputs["Value"])
    mv = node(nt, "ShaderNodeMapRange", data_type="FLOAT_VECTOR", interpolation_type="STEPPED")
    ident(mv.inputs, "Steps_FLOAT3").default_value = (4, 3, 2)
    link(nt, tc.outputs["UV"], ident(mv.inputs, "Vector"))
    cx = node(nt, "ShaderNodeCombineXYZ")
    link(nt, mr.outputs["Result"], cx.inputs["X"])
    link(nt, cl.outputs["Result"], cx.inputs["Y"])
    link(nt, sep.outputs["X"], cx.inputs["Z"])
    link(nt, cx.outputs["Vector"], p.inputs["Base Color"])
    link(nt, ident(mv.outputs, "Vector"), p.inputs["Emission Color"])


@case(16)
def color_ops(ob, nt, p, im):
    a = teximage(nt, im["a"])
    inv = node(nt, "ShaderNodeInvert")
    inv.inputs["Fac"].default_value = 0.7
    gm = node(nt, "ShaderNodeGamma")
    gm.inputs["Gamma"].default_value = 1.8
    bc = node(nt, "ShaderNodeBrightContrast")
    bc.inputs["Bright"].default_value, bc.inputs["Contrast"].default_value = 0.1, 0.3
    hs = node(nt, "ShaderNodeHueSaturation")
    hs.inputs["Hue"].default_value, hs.inputs["Saturation"].default_value, hs.inputs["Value"].default_value = 0.6, 1.3, 0.9
    link(nt, a.outputs["Color"], inv.inputs["Color"])
    link(nt, inv.outputs["Color"], gm.inputs["Color"])
    link(nt, gm.outputs["Color"], bc.inputs["Color"])
    link(nt, bc.outputs["Color"], hs.inputs["Color"])
    link(nt, hs.outputs["Color"], p.inputs["Base Color"])
    bw = node(nt, "ShaderNodeRGBToBW")
    link(nt, a.outputs["Color"], bw.inputs["Color"])
    link(nt, bw.outputs["Val"], p.inputs["Roughness"])


@case(16)
def separate_combine(ob, nt, p, im):
    a = teximage(nt, im["a"])
    sp = node(nt, "ShaderNodeSeparateColor", mode="HSV")
    cb = node(nt, "ShaderNodeCombineColor", mode="HSL")
    link(nt, a.outputs["Color"], sp.inputs["Color"])
    # Hue stays hue: on near-grey texels it is rounding noise, which as a saturation would swamp the comparison.
    link(nt, sp.outputs[0], cb.inputs[0])
    link(nt, sp.outputs[1], cb.inputs[1])
    link(nt, sp.outputs[2], cb.inputs[2])
    link(nt, cb.outputs["Color"], p.inputs["Base Color"])
    rgb = node(nt, "ShaderNodeSeparateColor", mode="RGB")
    link(nt, a.outputs["Color"], rgb.inputs["Color"])
    link(nt, rgb.outputs[2], p.inputs["Metallic"])


@case(16)
def curves(ob, nt, p, im):
    a, m = teximage(nt, im["a"]), teximage(nt, im["mask"])
    rc = node(nt, "ShaderNodeRGBCurve")
    c = rc.mapping.curves
    c[3].points.new(0.3, 0.6)
    c[0].points.new(0.5, 0.2)
    c[0].points[0].location = (0.0, 0.1)
    rc.mapping.update()
    link(nt, a.outputs["Color"], rc.inputs["Color"])
    link(nt, rc.outputs["Color"], p.inputs["Base Color"])
    fc = node(nt, "ShaderNodeFloatCurve")
    fc.mapping.curves[0].points.new(0.4, 0.8)
    fc.mapping.curves[0].points[1].handle_type = "VECTOR"
    fc.mapping.update()
    link(nt, m.outputs["Color"], fc.inputs["Value"])
    link(nt, fc.outputs["Value"], p.inputs["Roughness"])
    tc = node(nt, "ShaderNodeTexCoord")
    vc = node(nt, "ShaderNodeVectorCurve")
    vc.mapping.curves[1].points.new(0.2, 0.7)
    vc.mapping.extend = "EXTRAPOLATED"
    vc.mapping.update()
    sc = node(nt, "ShaderNodeVectorMath", operation="SCALE")
    sc.inputs["Scale"].default_value = 1.6
    link(nt, tc.outputs["UV"], sc.inputs[0])
    link(nt, sc.outputs[0], vc.inputs["Vector"])
    link(nt, vc.outputs["Vector"], p.inputs["Emission Color"])


@case(16)
def mix_modes(ob, nt, p, im):
    a, b, m = teximage(nt, im["a"]), teximage(nt, im["b"]), teximage(nt, im["mask"])
    prev = a.outputs["Color"]
    for mode, fac in (("SCREEN", 0.6), ("LINEAR_LIGHT", 0.4), ("HUE", 0.7), ("SOFT_LIGHT", 0.8)):
        mx = node(nt, "ShaderNodeMix", data_type="RGBA", blend_type=mode, clamp_result=True)
        ident(mx.inputs, "Factor_Float").default_value = fac
        link(nt, prev, ident(mx.inputs, "A_Color"))
        link(nt, b.outputs["Color"], ident(mx.inputs, "B_Color"))
        prev = ident(mx.outputs, "Result_Color")
    link(nt, prev, p.inputs["Base Color"])
    mf = node(nt, "ShaderNodeMix", data_type="FLOAT")
    link(nt, m.outputs["Color"], ident(mf.inputs, "Factor_Float"))
    ident(mf.inputs, "A_Float").default_value, ident(mf.inputs, "B_Float").default_value = 0.2, 0.9
    link(nt, ident(mf.outputs, "Result_Float"), p.inputs["Roughness"])
    tc = node(nt, "ShaderNodeTexCoord")
    mv = node(nt, "ShaderNodeMix", data_type="VECTOR", factor_mode="NON_UNIFORM")
    ident(mv.inputs, "Factor_Vector").default_value = (0.2, 0.7, 0.5)
    link(nt, tc.outputs["UV"], ident(mv.inputs, "A_Vector"))
    ident(mv.inputs, "B_Vector").default_value = (1, 0, 0.5)
    link(nt, ident(mv.outputs, "Result_Vector"), p.inputs["Emission Color"])
    old = node(nt, "ShaderNodeMixRGB", blend_type="OVERLAY", use_clamp=True)
    old.inputs["Fac"].default_value = 0.6
    link(nt, a.outputs["Color"], old.inputs["Color1"])
    link(nt, b.outputs["Color"], old.inputs["Color2"])
    link(nt, old.outputs["Color"], p.inputs["Specular Tint"])


@case(16)
def vector_rotate_transform(ob, nt, p, im):
    ob.location, ob.rotation_euler, ob.scale = (0.5, -0.3, 0.2), (0.3, 0.2, 0.9), (1.2, 0.8, 1.0)
    tc = node(nt, "ShaderNodeTexCoord")
    r1 = node(nt, "ShaderNodeVectorRotate", rotation_type="AXIS_ANGLE")
    r1.inputs["Axis"].default_value = (1, 1, 0.5)
    r1.inputs["Angle"].default_value = 0.7
    r1.inputs["Center"].default_value = (0.5, 0.5, 0)
    r2 = node(nt, "ShaderNodeVectorRotate", rotation_type="EULER_XYZ", invert=True)
    r2.inputs["Rotation"].default_value = (0.4, -0.2, 1.1)
    link(nt, tc.outputs["UV"], r1.inputs["Vector"])
    link(nt, r1.outputs["Vector"], r2.inputs["Vector"])
    link(nt, r2.outputs["Vector"], p.inputs["Base Color"])
    vt = node(nt, "ShaderNodeVectorTransform", vector_type="POINT", convert_from="OBJECT", convert_to="WORLD")
    link(nt, tc.outputs["UV"], vt.inputs["Vector"])
    link(nt, vt.outputs["Vector"], p.inputs["Emission Color"])
    vn = node(nt, "ShaderNodeVectorTransform", vector_type="NORMAL", convert_from="WORLD", convert_to="OBJECT")
    vn.inputs["Vector"].default_value = (0.2, 0.9, 0.4)
    link(nt, vn.outputs["Vector"], p.inputs["Specular Tint"])
    rz = node(nt, "ShaderNodeVectorRotate", rotation_type="Z_AXIS")
    rz.inputs["Angle"].default_value = 1.3
    link(nt, tc.outputs["UV"], rz.inputs["Vector"])
    link(nt, rz.outputs["Vector"], p.inputs["Sheen Tint"])
    p.inputs["Sheen Weight"].default_value = 1.0


@case(32, ("sphere",))
def texcoord(ob, nt, p, im):
    ob.location, ob.rotation_euler = (0.2, 0.1, -0.3), (0.0, 0.4, 0.2)
    tc = node(nt, "ShaderNodeTexCoord")
    link(nt, tc.outputs["Generated"], p.inputs["Base Color"])
    link(nt, tc.outputs["Object"], p.inputs["Emission Color"])
    link(nt, tc.outputs["Normal"], p.inputs["Specular Tint"])
    sep = node(nt, "ShaderNodeSeparateXYZ")
    link(nt, tc.outputs["Normal"], sep.inputs["Vector"])
    link(nt, sep.outputs["Z"], p.inputs["Roughness"])
    nn = node(nt, "ShaderNodeNormal")
    nn.outputs["Normal"].default_value = (0.3, 0.4, 0.866)
    link(nt, tc.outputs["Normal"], nn.inputs["Normal"])
    link(nt, nn.outputs["Dot"], p.inputs["Metallic"])


@case(16, ("colors",))
def attribute_color(ob, nt, p, im):
    me = ob.data
    col = me.color_attributes.new("Col", "FLOAT_COLOR", "CORNER")
    for i, d in enumerate(col.data):
        d.color = ((i * 0.37) % 1, (i * 0.61) % 1, (i * 0.13) % 1, 0.5 + 0.5 * ((i * 0.29) % 1))
    pc = me.color_attributes.new("PointCol", "BYTE_COLOR", "POINT")
    for i, d in enumerate(pc.data):
        d.color = ((i * 0.21) % 1, 0.4, (i * 0.47) % 1, 1)
    me.color_attributes.render_color_index = 0
    uv2 = me.uv_layers.new(name="UVMap2")
    for i, d in enumerate(uv2.data):
        d.uv = (d.uv[0] * 0.5 + 0.25, 1 - d.uv[1])
    vc = node(nt, "ShaderNodeVertexColor", layer_name="Col")
    link(nt, vc.outputs["Color"], p.inputs["Base Color"])
    at = node(nt, "ShaderNodeAttribute", attribute_name="Col")
    link(nt, at.outputs["Alpha"], p.inputs["Roughness"])
    au = node(nt, "ShaderNodeAttribute", attribute_name="UVMap2")
    link(nt, au.outputs["Vector"], p.inputs["Emission Color"])
    ap = node(nt, "ShaderNodeAttribute", attribute_name="PointCol")
    link(nt, ap.outputs["Color"], p.inputs["Specular Tint"])
    um = node(nt, "ShaderNodeUVMap", uv_map="UVMap2")
    sep = node(nt, "ShaderNodeSeparateXYZ")
    link(nt, um.outputs["UV"], sep.inputs["Vector"])
    link(nt, sep.outputs["X"], p.inputs["Metallic"])


@case(16)
def group_reroute_mute(ob, nt, p, im):
    g = bpy.data.node_groups.new("Blend", "ShaderNodeTree")
    g.interface.new_socket("Color", in_out="INPUT", socket_type="NodeSocketColor")
    g.interface.new_socket("Fac", in_out="INPUT", socket_type="NodeSocketFloat")
    g.interface.new_socket("Result", in_out="OUTPUT", socket_type="NodeSocketColor")
    g.interface.new_socket("Half", in_out="OUTPUT", socket_type="NodeSocketFloat")
    gi, go = g.nodes.new("NodeGroupInput"), g.nodes.new("NodeGroupOutput")
    mx = g.nodes.new("ShaderNodeMix")
    mx.data_type = "RGBA"
    mx.blend_type = "MULTIPLY"
    ident(mx.inputs, "B_Color").default_value = (0.9, 0.4, 0.2, 1)
    rr = g.nodes.new("NodeReroute")
    g.links.new(gi.outputs["Color"], rr.inputs[0])
    g.links.new(rr.outputs[0], ident(mx.inputs, "A_Color"))
    g.links.new(gi.outputs["Fac"], ident(mx.inputs, "Factor_Float"))
    g.links.new(ident(mx.outputs, "Result_Color"), go.inputs["Result"])
    hm = g.nodes.new("ShaderNodeMath")
    hm.operation = "MULTIPLY"
    hm.inputs[1].default_value = 0.5
    g.links.new(gi.outputs["Fac"], hm.inputs[0])
    g.links.new(hm.outputs[0], go.inputs["Half"])
    a, m = teximage(nt, im["a"]), teximage(nt, im["mask"])
    gn = node(nt, "ShaderNodeGroup", node_tree=g)
    link(nt, a.outputs["Color"], gn.inputs["Color"])
    link(nt, m.outputs["Color"], gn.inputs["Fac"])
    inv = node(nt, "ShaderNodeInvert", mute=True)
    link(nt, gn.outputs["Result"], inv.inputs["Color"])
    rr2 = node(nt, "NodeReroute")
    link(nt, inv.outputs["Color"], rr2.inputs[0])
    link(nt, rr2.outputs[0], p.inputs["Base Color"])
    link(nt, gn.outputs["Half"], p.inputs["Roughness"])
    node(nt, "NodeFrame")


@case(16)
def fresnel_layer(ob, nt, p, im):
    n = teximage(nt, im["normal"])
    nm = node(nt, "ShaderNodeNormalMap", space="TANGENT")
    link(nt, n.outputs["Color"], nm.inputs["Color"])
    fr = node(nt, "ShaderNodeFresnel")
    fr.inputs["IOR"].default_value = 1.6
    link(nt, nm.outputs["Normal"], fr.inputs["Normal"])
    lw = node(nt, "ShaderNodeLayerWeight")
    lw.inputs["Blend"].default_value = 0.3
    link(nt, nm.outputs["Normal"], lw.inputs["Normal"])
    cx = node(nt, "ShaderNodeCombineXYZ")
    link(nt, fr.outputs["Fac"], cx.inputs["X"])
    link(nt, lw.outputs["Fresnel"], cx.inputs["Y"])
    link(nt, lw.outputs["Facing"], cx.inputs["Z"])
    link(nt, cx.outputs["Vector"], p.inputs["Base Color"])


@case(32, ("cube",))
def box_projection(ob, nt, p, im):
    ob.rotation_euler = (0.3, 0.2, 0.5)
    tc = node(nt, "ShaderNodeTexCoord")
    t = teximage(nt, im["a"], projection="BOX", projection_blend=0.2)
    link(nt, tc.outputs["Object"], t.inputs["Vector"])
    link(nt, t.outputs["Color"], p.inputs["Base Color"])


@case(32, ("sphere",))
def sphere_tube(ob, nt, p, im):
    tc = node(nt, "ShaderNodeTexCoord")
    s = teximage(nt, im["b"], projection="SPHERE")
    link(nt, tc.outputs["Generated"], s.inputs["Vector"])
    link(nt, s.outputs["Color"], p.inputs["Base Color"])
    t = teximage(nt, im["a"], projection="TUBE")
    link(nt, tc.outputs["Generated"], t.inputs["Vector"])
    link(nt, t.outputs["Color"], p.inputs["Emission Color"])


@case(32)
def image_modes(ob, nt, p, im):
    tc = node(nt, "ShaderNodeTexCoord")
    mp = node(nt, "ShaderNodeMapping", vector_type="TEXTURE")
    # Off texel boundaries, where closest sampling would turn on rounding.
    mp.inputs["Location"].default_value = (0.31, -0.23, 0)
    mp.inputs["Scale"].default_value = (0.45, 0.6, 1)
    link(nt, tc.outputs["UV"], mp.inputs["Vector"])
    c = teximage(nt, im["a"], interpolation="Closest", extension="MIRROR")
    link(nt, mp.outputs["Vector"], c.inputs["Vector"])
    link(nt, c.outputs["Color"], p.inputs["Base Color"])
    k = teximage(nt, im["b"], interpolation="Cubic", extension="EXTEND")
    link(nt, mp.outputs["Vector"], k.inputs["Vector"])
    link(nt, k.outputs["Color"], p.inputs["Emission Color"])
    al = teximage(nt, im["alpha"], extension="CLIP")
    link(nt, mp.outputs["Vector"], al.inputs["Vector"])
    # A mix that always picks the colour but reads the alpha, so the routed copy still uses the Alpha output and Cycles unassociates.
    gt = node(nt, "ShaderNodeMath", operation="GREATER_THAN")
    link(nt, al.outputs["Alpha"], gt.inputs[0])
    gt.inputs[1].default_value = 2.0
    mx = node(nt, "ShaderNodeMix", data_type="RGBA")
    link(nt, gt.outputs[0], ident(mx.inputs, "Factor_Float"))
    link(nt, al.outputs["Color"], ident(mx.inputs, "A_Color"))
    ident(mx.inputs, "B_Color").default_value = (0, 0, 0, 1)
    link(nt, ident(mx.outputs, "Result_Color"), p.inputs["Specular Tint"])
    link(nt, al.outputs["Alpha"], p.inputs["Roughness"])
    pm = teximage(nt, im["alpha"])
    link(nt, pm.outputs["Color"], p.inputs["Sheen Tint"])
    p.inputs["Sheen Weight"].default_value = 1.0


@case(16, ("emit",))
def emission_add(ob, nt, p, im):
    b = teximage(nt, im["b"])
    em = node(nt, "ShaderNodeEmission")
    em.inputs["Strength"].default_value = 3.0
    link(nt, b.outputs["Color"], em.inputs["Color"])
    add = node(nt, "ShaderNodeAddShader")
    out = next(n for n in nt.nodes if n.bl_idname == "ShaderNodeOutputMaterial")
    p.inputs["Base Color"].default_value = (0.2, 0.2, 0.2, 1)
    link(nt, em.outputs["Emission"], add.inputs[0])
    link(nt, p.outputs["BSDF"], add.inputs[1])
    link(nt, add.outputs["Shader"], out.inputs["Surface"])


def bumped_normal_map(nt, p, im, strength):
    """A tangent-space normal map under a bump. A normal map alone bakes back to its own image whatever tangents the bake and the map agree on; the bump's world-space perturbation makes the bake depend on where the tangents point."""
    n = teximage(nt, im["normal"])
    nm = node(nt, "ShaderNodeNormalMap", space="TANGENT")
    nm.inputs["Strength"].default_value = strength
    h = teximage(nt, im["height"])
    b = node(nt, "ShaderNodeBump")
    b.inputs["Strength"].default_value = 1.0
    b.inputs["Distance"].default_value = 0.2
    link(nt, n.outputs["Color"], nm.inputs["Color"])
    link(nt, nm.outputs["Normal"], b.inputs["Normal"])
    link(nt, h.outputs["Color"], b.inputs["Height"])
    link(nt, b.outputs["Normal"], p.inputs["Normal"])


@case(64, ("normal", "sphere"))
def normal_sphere(ob, nt, p, im):
    # Curved tangents and normals, under a rotation and a non-uniform scale.
    ob.rotation_euler, ob.scale = (0.4, 0.1, 0.7), (1.2, 1.0, 0.8)
    bumped_normal_map(nt, p, im, 1.0)


@case(48, ("normal", "mirror"))
def normal_mirror(ob, nt, p, im):
    bumped_normal_map(nt, p, im, 0.9)


# ---- baking ----


def bake_target(mat, w, h):
    img = bpy.data.images.new("bake_" + mat.name, w, h, float_buffer=True, alpha=True)
    img.colorspace_settings.name = "Non-Color"
    img.generated_color = (0, 0, 0, 0)
    t = mat.node_tree.nodes.new("ShaderNodeTexImage")
    t.image = img
    for n in mat.node_tree.nodes:
        n.select = False
    t.select = True
    mat.node_tree.nodes.active = t
    return img, t


def bake(ob, mat, kind, w, h):
    ob.data.materials[0] = mat
    img, t = bake_target(mat, w, h)
    for o in bpy.context.scene.objects:
        o.select_set(o == ob)
    bpy.context.view_layer.objects.active = ob
    if kind == "NORMAL":
        bpy.ops.object.bake(type="NORMAL", normal_space="TANGENT", margin=0, use_clear=True)
    else:
        bpy.ops.object.bake(type=kind, margin=0, use_clear=True)
    px = list(img.pixels)
    mat.node_tree.nodes.remove(t)
    rows = []
    # Image rows run bottom up; each texel is RGB, or null where the bake left it empty (alpha 0).
    for i in range(w * h):
        r, g, b, a = px[i * 4 : i * 4 + 4]
        rows.append(None if a < 0.5 else [round(r, 4), round(g, 4), round(b, 4)])
    bpy.data.images.remove(img)
    return rows


def output(nt):
    return next(n for n in nt.nodes if n.bl_idname == "ShaderNodeOutputMaterial")


def routed(mat, sock):
    """A copy of mat whose output is an emission of what feeds the Principled input sock."""
    cp = mat.copy()
    nt = cp.node_tree
    p = next(n for n in nt.nodes if n.bl_idname == "ShaderNodeBsdfPrincipled")
    src = p.inputs[sock].links[0].from_socket
    em = nt.nodes.new("ShaderNodeEmission")
    em.inputs["Strength"].default_value = 1.0
    nt.links.new(src, em.inputs["Color"])
    nt.links.new(em.outputs["Emission"], output(nt).inputs["Surface"])
    return cp


def closure_route(mat, white):
    """A copy of mat whose Principled BSDF is an emission of its base colour, or of white."""
    cp = mat.copy()
    nt = cp.node_tree
    p = next(n for n in nt.nodes if n.bl_idname == "ShaderNodeBsdfPrincipled")
    em = nt.nodes.new("ShaderNodeEmission")
    if white:
        em.inputs["Color"].default_value = (1, 1, 1, 1)
    else:
        nt.links.new(p.inputs["Base Color"].links[0].from_socket, em.inputs["Color"])
    for l in list(p.outputs["BSDF"].links):
        nt.links.new(em.outputs["Emission"], l.to_socket)
    return cp


def main():
    reset()
    im = images()
    obs = []
    x = 0
    for name, fn, size, extra in CASES:
        loc = (x * 3, 0, 0)
        x += 1
        if "sphere" in extra:
            ob = sphere(name, loc)
        elif "cube" in extra:
            ob = cube(name, loc)
        elif "mirror" in extra:
            ob = mirror_sheet(name, loc)
        else:
            ob = plane(name, cuts=2 if "colors" in extra else 0, loc=loc)
        mat, nt, p = material(ob, name)
        fn(ob, nt, p, im)
        if p.inputs["Emission Color"].is_linked:
            # kiln bakes emission as colour times strength, so a routed colour needs strength 1 to show.
            p.inputs["Emission Strength"].default_value = 1.0
        obs.append((name, ob, mat, size, extra))
    path = os.path.join(OUT, "shader_b52.blend")
    bpy.ops.wm.save_as_mainfile(filepath=path, compress=True)
    golden = {"blender": bpy.app.version_string, "cases": []}
    kept = {}
    if ONLY is not None:
        with gzip.open(os.path.join(OUT, "golden.json.gz"), "rt") as f:
            old = json.load(f)
        golden["blender"] = old["blender"]
        kept = {c["object"]: c for c in old["cases"]}
    for name, ob, mat, size, extra in obs:
        if ONLY is not None and name not in ONLY:
            golden["cases"].append(kept[name])
            continue
        w = h = size
        p = next(n for n in mat.node_tree.nodes if n.bl_idname == "ShaderNodeBsdfPrincipled")
        entries = []
        if "closure" in extra:
            entries.append({"kind": "base_alpha", "texels": bake(ob, closure_route(mat, False), "EMIT", w, h)})
            entries.append({"kind": "alpha", "texels": bake(ob, closure_route(mat, True), "EMIT", w, h)})
        elif "emit" in extra:
            entries.append({"kind": "emission", "texels": bake(ob, mat, "EMIT", w, h)})
        else:
            for s in p.inputs:
                if s.is_linked and s.name != "Normal" and s.type != "SHADER":
                    entries.append({"kind": "input", "input": s.name, "type": s.type, "texels": bake(ob, routed(mat, s.name), "EMIT", w, h)})
        if "normal" in extra:
            entries.append({"kind": "normal", "texels": bake(ob, mat, "NORMAL", w, h)})
        ob.data.materials[0] = mat
        golden["cases"].append({"object": name, "material": mat.name, "width": w, "height": h, "bakes": entries})
    with gzip.open(os.path.join(OUT, "golden.json.gz"), "wt") as f:
        json.dump(golden, f, separators=(",", ":"))


main()
