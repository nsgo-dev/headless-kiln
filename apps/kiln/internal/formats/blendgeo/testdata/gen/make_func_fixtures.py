# Builds testdata/func/func_b52.blend, grids whose Geometry Nodes modifiers run every function node and every shader node geometry nodes evaluate, in each of their modes, on point attributes of every field type, special values among them; and func_b52.json, the attributes Blender evaluates.
#
#   timeout 300 Blender -b --factory-startup --python make_func_fixtures.py -- <testdata dir>/func
import math
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
vals = gnlib.Values(11)
N = 64

# The point attributes nodes read, by socket type: f0..f3 floats, i0..i2 integers and so on, the first values of each special.
SPECIAL_F = [[0, 1, -1, 0.5, -0.5, 2.5, -2.5, 1e-7, 3, 0, -3, 1.5], [0, 0, 2, -2, 0.5, 2.5, 1.5, 0, -1, 3, 0.25, -0.5], [0, 1, 0.5, -1, 2, 0, 0.75, 1, 0, -2, 0.1, 0.3]]
SPECIAL_I = [[0, 1, -1, 7, -7, 13, -13, 2147483647, -2147483648, 0, 5, 6], [0, 0, 2, -2, 3, -3, 4, 1, -1, 31, 33, -33], [0, 1, 2, -3, 31, 32, 33, -1, 64, 0, 4, 5]]
SOURCES = {"VALUE": ("f", "FLOAT", 4), "INT": ("i", "INT", 3), "BOOLEAN": ("b", "BOOLEAN", 2), "VECTOR": ("v", "FLOAT_VECTOR", 3), "RGBA": ("c", "FLOAT_COLOR", 2), "ROTATION": ("r", "QUATERNION", 2), "MATRIX": ("m", "FLOAT4X4", 2)}
OUTPUTS = {"VALUE": "NodeSocketFloat", "INT": "NodeSocketInt", "BOOLEAN": "NodeSocketBool", "VECTOR": "NodeSocketVector", "RGBA": "NodeSocketColor", "ROTATION": "NodeSocketRotation", "MATRIX": "NodeSocketMatrix", "INT_VECTOR": "NodeSocketVector"}


def source_values(prefix, dtype, k):
    out = [vals.one(dtype) for _ in range(N)]
    if prefix == "f" and k < 3:
        out[: len(SPECIAL_F[k])] = [gnlib.f32(x) for x in SPECIAL_F[k]]
    if prefix == "f" and k == 3:
        out = [gnlib.f32(vals.rng.uniform(0, 12000)) for _ in range(N)]
    if prefix == "i":
        out[: len(SPECIAL_I[k])] = SPECIAL_I[k]
    if prefix == "v":
        # Equal, opposite, zero and parallel vectors among the first.
        out[0] = (0.0, 0.0, 0.0)
        out[1] = (1.0, 0.0, 0.0)
        out[2] = (0.0, 0.0, 1.0)
        out[3] = ((-0.5, 0.5, -1.0), (0.5, -0.5, 1.0), (0.3, 0.4, -0.2))[k]
    if prefix == "r" and k == 0:
        out[0] = (1.0, 0.0, 0.0, 0.0)
    if prefix == "m" and k == 0:
        out[0] = (1.0, 0, 0, 0, 0, 1.0, 0, 0, 0, 0, 1.0, 0, 0, 0, 0, 1.0)
        out[1] = (1.0, 2.0, 3.0, 0, 2.0, 4.0, 6.0, 0, 1.0, 0, 1.0, 0, 0.5, 0.5, 0.5, 1.0)
        out[2] = (0.0,) * 16
        out[3] = (2.0, 0, 0, 0, 0, -1.0, 0, 0, 0, 0, 0.5, 0, 0, 0, 0, 1.0)
    if prefix == "m" and k == 1:
        # Sheared, and sheared with a reflection: no rotation fits them exactly.
        out[0] = (1.0, 0.5, 0.2, 0, 0.3, 1.2, -0.4, 0, 0.1, 0.6, 0.9, 0, 1.0, 2.0, 3.0, 1.0)
        out[1] = (0.8, -0.3, 0.1, 0, 0.6, 0.7, 0.2, 0, 0.3, -0.2, -1.1, 0, 0, 0, 0, 1.0)
    if prefix == "c":
        out[0] = (0.0, 0.0, 0.0, 1.0)
        out[1] = (1.0, 1.0, 1.0, 1.0)
        out[2] = (0.2, 0.2, 0.2, 0.5) if k else (0.2, 0.2, 0.2, 1.0)
    return out


class Case:
    """A grid object whose tree runs nodes, every available input linked from a source attribute of its type unless kept at its default, and every output stored on the points."""

    def __init__(self, name):
        self.me = gnlib.grid_mesh(name)
        for prefix, dtype, count in SOURCES.values():
            for k in range(count):
                gnlib.set_attribute(self.me, "%s%d" % (prefix, k), dtype, "POINT", source_values(prefix, dtype, k))
        self.ob = gnlib.add_object(name, self.me)
        self.t = gnlib.Tree(name)
        self.reads = {}

    def read(self, name, dtype):
        if name not in self.reads:
            na = self.t.node("GeometryNodeInputNamedAttribute", data_type=dtype)
            na.inputs["Name"].default_value = name
            self.reads[name] = na.outputs["Attribute"]
        return self.reads[name]

    def node(self, tag, idname, props=None, keep=(), defaults=None, link=None, setup=None):
        n = self.t.node(idname)
        for k, v in (props or {}).items():
            setattr(n, k, v)
        if setup:
            setup(n)
        for k, v in (defaults or {}).items():
            n.inputs[k].default_value = v
        used = {}
        for s in n.inputs:
            if not s.enabled or s.identifier in keep or s.name in keep:
                continue
            if link and s.identifier in link:
                self.t.link(self.read(link[s.identifier], SOURCES[s.type][1] if s.type in SOURCES else "FLOAT"), s)
                continue
            if s.type not in SOURCES:
                continue
            prefix, dtype, count = SOURCES[s.type]
            k = used.get(prefix, 0)
            used[prefix] = k + 1
            self.t.link(self.read("%s%d" % (prefix, k % count), dtype), s)
        for s in n.outputs:
            if s.enabled and s.type in OUTPUTS:
                self.t.output("%s__%s" % (tag, s.identifier), s, OUTPUTS[s.type])
        return n

    def modes(self, tag, idname, prop, props=None, **kw):
        n = self.t.t.nodes.new(idname)
        items = [e.identifier for e in n.bl_rna.properties[prop].enum_items]
        self.t.t.nodes.remove(n)
        for it in items:
            p = dict(props or {})
            p[prop] = it
            self.node("%s_%s" % (tag, it), idname, p, **kw)

    def done(self):
        self.t.attach(self.ob)


def function_nodes():
    c = Case("Rotation")
    for axis in "XYZ":
        for pivot in ("AUTO", "X", "Y", "Z"):
            c.node("aev_%s_%s" % (axis, pivot), "FunctionNodeAlignEulerToVector", {"axis": axis, "pivot_axis": pivot})
            c.node("arv_%s_%s" % (axis, pivot), "FunctionNodeAlignRotationToVector", {"axis": axis, "pivot_axis": pivot})
        for second in "XYZ":
            # The secondary axis reads v2, along the primary for the first points but never opposite it, where Blender's result is rounding noise.
            c.node("axes_%s_%s" % (axis, second), "FunctionNodeAxesToRotation", {"primary_axis": axis, "secondary_axis": second}, link={"Secondary Axis": "v2"})
    c.node("aev_default", "FunctionNodeAlignEulerToVector", keep=("Factor",))
    c.node("axis_angle", "FunctionNodeAxisAngleToRotation")
    c.node("euler", "FunctionNodeEulerToRotation")
    c.node("invert", "FunctionNodeInvertRotation")
    c.node("quat", "FunctionNodeQuaternionToRotation")
    for rt in ("EULER", "AXIS_ANGLE"):
        for sp in ("OBJECT", "LOCAL"):
            c.node("rot_euler_%s_%s" % (rt, sp), "FunctionNodeRotateEuler", {"rotation_type": rt, "space": sp})
    c.modes("rot_rot", "FunctionNodeRotateRotation", "rotation_space")
    c.node("rot_vec", "FunctionNodeRotateVector")
    c.node("to_axis_angle", "FunctionNodeRotationToAxisAngle")
    c.node("to_euler", "FunctionNodeRotationToEuler")
    c.node("to_quat", "FunctionNodeRotationToQuaternion")
    c.done()

    c = Case("Matrix")
    c.node("combine", "FunctionNodeCombineMatrix")
    c.node("combine_tf", "FunctionNodeCombineTransform")
    c.node("invert", "FunctionNodeInvertMatrix")
    c.node("det", "FunctionNodeMatrixDeterminant")
    c.node("mul", "FunctionNodeMatrixMultiply")
    c.node("svd", "FunctionNodeMatrixSVD", link={"Matrix": "m1"})
    c.node("project", "FunctionNodeProjectPoint")
    c.node("separate", "FunctionNodeSeparateMatrix")
    c.node("separate_tf", "FunctionNodeSeparateTransform", link={"Transform": "m1"})
    c.node("dir", "FunctionNodeTransformDirection")
    c.node("point", "FunctionNodeTransformPoint")
    c.node("transpose", "FunctionNodeTransposeMatrix")
    c.done()

    c = Case("Logic")
    c.modes("bit", "FunctionNodeBitMath", "operation")
    c.modes("bool", "FunctionNodeBooleanMath", "operation")
    c.modes("int", "FunctionNodeIntegerMath", "operation")
    c.modes("f2i", "FunctionNodeFloatToInt", "rounding_mode")
    c.modes("color", "FunctionNodeCombineColor", "mode")
    c.modes("sepcolor", "FunctionNodeSeparateColor", "mode")
    c.done()

    c = Case("Compare")
    for dt, ops in (("FLOAT", None), ("INT", None), ("RGBA", ("EQUAL", "NOT_EQUAL", "BRIGHTER", "DARKER"))):
        for op in ops or ("LESS_THAN", "LESS_EQUAL", "GREATER_THAN", "GREATER_EQUAL", "EQUAL", "NOT_EQUAL"):
            c.node("cmp_%s_%s" % (dt, op), "FunctionNodeCompare", {"data_type": dt, "operation": op})
    c.node("cmp_FLOAT_EQUAL_eps", "FunctionNodeCompare", {"data_type": "FLOAT", "operation": "EQUAL"}, keep=("Epsilon",))
    for mode in ("ELEMENT", "LENGTH", "AVERAGE", "DOT_PRODUCT", "DIRECTION"):
        for op in ("LESS_THAN", "LESS_EQUAL", "GREATER_THAN", "GREATER_EQUAL", "EQUAL", "NOT_EQUAL"):
            c.node("cmp_VEC_%s_%s" % (mode, op), "FunctionNodeCompare", {"data_type": "VECTOR", "mode": mode, "operation": op})
    for op in ("EQUAL", "NOT_EQUAL"):
        c.node("cmp_STR_%s" % op, "FunctionNodeCompare", {"data_type": "STRING", "operation": op}, defaults={"A": "kiln", "B": "kiln" if op == "EQUAL" else "Kiln"})
    c.done()

    c = Case("Random")
    for dt in ("FLOAT", "INT", "BOOLEAN", "FLOAT_VECTOR"):
        c.node("rnd_%s" % dt, "FunctionNodeRandomValue", {"data_type": dt}, keep=("ID",))
        c.node("rnd_%s_id" % dt, "FunctionNodeRandomValue", {"data_type": dt})
    c.node("rnd_INT_wide", "FunctionNodeRandomValue", {"data_type": "INT"}, keep=("ID", "Seed", "Min", "Max"), defaults={"Min": -1000000, "Max": 1000000})
    for dt in ("FLOAT", "INT", "VECTOR", "RGBA", "ROTATION", "MATRIX"):
        c.node("hash_%s" % dt, "FunctionNodeHashValue", {"data_type": dt})
    c.node("hash_STRING", "FunctionNodeHashValue", {"data_type": "STRING"}, defaults={"Value": "kiln"})
    c.node("hash_STRING_empty", "FunctionNodeHashValue", {"data_type": "STRING"}, keep=("Seed",))
    c.node("hash_STRING_utf8", "FunctionNodeHashValue", {"data_type": "STRING"}, keep=("Seed",), defaults={"Value": "k\u00efln \u7a91"})
    c.done()

    c = Case("Inputs")
    c.node("bool", "FunctionNodeInputBool", {"boolean": True})
    c.node("color", "FunctionNodeInputColor", {"value": (0.25, 0.5, 0.75, 0.6)})
    c.node("int", "FunctionNodeInputInt", {"integer": -42})
    c.node("ivec", "FunctionNodeInputIntVector", {"vector": (3, -4, 5)})
    c.node("rot", "FunctionNodeInputRotation", {"rotation_euler": (0.3, -1.1, 2.0)})
    c.node("vec", "FunctionNodeInputVector", {"vector": (1.5, -2.5, 0.125)})
    c.node("value", "ShaderNodeValue", setup=lambda n: setattr(n.outputs[0], "default_value", 0.375))
    c.done()


def shader_nodes():
    c = Case("Math")
    c.modes("math", "ShaderNodeMath", "operation")
    c.modes("mathc", "ShaderNodeMath", "operation", {"use_clamp": True})
    c.modes("vmath", "ShaderNodeVectorMath", "operation")
    c.modes("clamp", "ShaderNodeClamp", "clamp_type")
    for dt in ("FLOAT", "FLOAT_VECTOR"):
        for it in ("LINEAR", "STEPPED", "SMOOTHSTEP", "SMOOTHERSTEP"):
            for clamp in (False, True):
                c.node("maprange_%s_%s_%d" % (dt, it, clamp), "ShaderNodeMapRange", {"data_type": dt, "interpolation_type": it, "clamp": clamp})
    c.node("combine", "ShaderNodeCombineXYZ")
    c.node("separate", "ShaderNodeSeparateXYZ")
    for rt in ("AXIS_ANGLE", "X_AXIS", "Y_AXIS", "Z_AXIS", "EULER_XYZ"):
        for inv in (False, True):
            c.node("vrot_%s_%d" % (rt, inv), "ShaderNodeVectorRotate", {"rotation_type": rt, "invert": inv})
    c.done()

    c = Case("Mix")
    c.node("mix_FLOAT", "ShaderNodeMix", {"data_type": "FLOAT"})
    c.node("mix_FLOAT_noclamp", "ShaderNodeMix", {"data_type": "FLOAT", "clamp_factor": False})
    for fm in ("UNIFORM", "NON_UNIFORM"):
        c.node("mix_VECTOR_%s" % fm, "ShaderNodeMix", {"data_type": "VECTOR", "factor_mode": fm})
    c.node("mix_ROTATION", "ShaderNodeMix", {"data_type": "ROTATION"})
    c.modes("mix_RGBA", "ShaderNodeMix", "blend_type", {"data_type": "RGBA"})
    c.node("mix_RGBA_clamped", "ShaderNodeMix", {"data_type": "RGBA", "blend_type": "ADD", "clamp_factor": False, "clamp_result": True})
    c.modes("mixrgb", "ShaderNodeMixRGB", "blend_type")
    c.node("mixrgb_alpha", "ShaderNodeMixRGB", {"blend_type": "MULTIPLY", "use_alpha": True, "use_clamp": True})
    c.node("gamma", "ShaderNodeGamma")
    c.node("blackbody", "ShaderNodeBlackbody", link={"Temperature": "f3"})
    c.done()

    c = Case("Curves")
    for interp in ("LINEAR", "EASE", "B_SPLINE", "CARDINAL", "CONSTANT"):
        c.node("ramp_%s" % interp, "ShaderNodeValToRGB", setup=lambda n, i=interp: ramp(n, i, "RGB"))
    c.node("ramp_HSV", "ShaderNodeValToRGB", setup=lambda n: ramp(n, "LINEAR", "HSV"))
    c.node("fcurve", "ShaderNodeFloatCurve", setup=lambda n: curves(n, 1))
    c.node("vcurve", "ShaderNodeVectorCurve", setup=lambda n: curves(n, 3))
    c.node("rgbcurve", "ShaderNodeRGBCurve", setup=lambda n: curves(n, 4))
    c.done()

    c = Case("Textures")
    tex = {"link": {"Vector": "v0"}, "keep": ("Scale", "Detail", "Roughness", "Lacunarity", "Offset", "Gain", "Distortion", "Smoothness", "Exponent", "Randomness", "Frequency", "Anisotropy", "Orientation 2D", "Orientation 3D", "Detail Scale", "Detail Roughness", "Phase Offset", "Mortar Size", "Mortar Smooth", "Bias", "Brick Width", "Row Height", "Sides", "Roundness")}
    c.node("brick", "ShaderNodeTexBrick", {"offset": 0.3, "offset_frequency": 3, "squash": 0.7, "squash_frequency": 2}, **tex)
    c.node("checker", "ShaderNodeTexChecker", **tex)
    c.node("checker_pos", "ShaderNodeTexChecker", keep=("Vector", "Scale"))
    c.modes("gabor", "ShaderNodeTexGabor", "gabor_type", **tex)
    c.modes("gradient", "ShaderNodeTexGradient", "gradient_type", **tex)
    c.node("magic", "ShaderNodeTexMagic", {"turbulence_depth": 3}, **tex)
    for dims in ("1D", "2D", "3D", "4D"):
        c.node("noise_%s" % dims, "ShaderNodeTexNoise", {"noise_dimensions": dims}, link={"Vector": "v0", "W": "f0"}, keep=tex["keep"])
        c.node("white_%s" % dims, "ShaderNodeTexWhiteNoise", {"noise_dimensions": dims}, link={"Vector": "v0", "W": "f0"})
        for feat in ("F1", "F2", "SMOOTH_F1", "DISTANCE_TO_EDGE", "N_SPHERE_RADIUS"):
            c.node("voronoi_%s_%s" % (dims, feat), "ShaderNodeTexVoronoi", {"voronoi_dimensions": dims, "feature": feat}, link={"Vector": "v0", "W": "f0"}, keep=tex["keep"])
    c.modes("noise_type", "ShaderNodeTexNoise", "noise_type", **tex)
    c.node("noise_pos", "ShaderNodeTexNoise", keep=tex["keep"] + ("Vector",))
    c.node("white_pos", "ShaderNodeTexWhiteNoise", keep=("Vector",))
    c.modes("voronoi_metric", "ShaderNodeTexVoronoi", "distance", **tex)
    for wt in ("BANDS", "RINGS"):
        for prof in ("SIN", "SAW", "TRI"):
            c.node("wave_%s_%s" % (wt, prof), "ShaderNodeTexWave", {"wave_type": wt, "wave_profile": prof}, **tex)
    c.modes("wave_bands", "ShaderNodeTexWave", "bands_direction", **tex)
    c.modes("wave_rings", "ShaderNodeTexWave", "rings_direction", {"wave_type": "RINGS"}, **tex)
    c.node("radial", "ShaderNodeRadialTiling", {"normalize": True}, **tex)
    c.done()


def ramp(n, interp, mode):
    r = n.color_ramp
    r.interpolation = interp
    r.color_mode = mode
    r.elements[0].position = 0.15
    r.elements[0].color = (0.9, 0.1, 0.2, 1.0)
    r.elements[1].position = 0.8
    r.elements[1].color = (0.1, 0.3, 0.9, 0.4)
    e = r.elements.new(0.45)
    e.color = (0.2, 0.8, 0.3, 0.7)


def curves(n, count):
    m = n.mapping
    for i in range(count):
        c = m.curves[i]
        c.points[0].location = (0.0, 0.1 * i)
        c.points[1].location = (1.0, 0.9 - 0.1 * i)
        p = c.points.new(0.35 + 0.1 * i, 0.7)
        p.handle_type = "VECTOR" if i == 1 else "AUTO"
    m.extend = "EXTRAPOLATED"
    m.update()


function_nodes()
shader_nodes()
gnlib.record(os.path.join(OUT, "func_b52.json"))
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "func_b52.blend"), compress=True)
