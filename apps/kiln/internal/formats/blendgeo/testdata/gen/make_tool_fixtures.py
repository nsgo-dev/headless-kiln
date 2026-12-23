# Builds testdata/context/tool_b52.blend, a grid whose Geometry Nodes modifier uses the nodes only tools and the viewport give values to (3D Cursor, Active Element, Face Set, Mouse Position, Selection, Set Selection, Set Face Set, Viewport Transform) and the gizmo nodes, which in a modifier give their zero values and empty geometry; and tool_b52.json, the attributes Blender evaluates. The 3D cursor is moved, so a node that read it would show it.
#
#   timeout 300 Blender -b --factory-startup --python make_tool_fixtures.py -- <testdata dir>/context
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
os.makedirs(OUT, exist_ok=True)
gnlib.reset()
bpy.context.scene.cursor.location = (1, 2, 3)
bpy.context.scene.cursor.rotation_euler = (0.3, 0.2, 0.1)

SOCKETS = {"INT": "NodeSocketInt", "BOOLEAN": "NodeSocketBool", "VALUE": "NodeSocketFloat", "VECTOR": "NodeSocketVector", "ROTATION": "NodeSocketRotation", "MATRIX": "NodeSocketMatrix"}

t = gnlib.Tree("Inputs")
for idname, props in (
    ("GeometryNodeTool3DCursor", {}),
    ("GeometryNodeToolActiveElement", {"domain": "FACE"}),
    ("GeometryNodeToolFaceSet", {}),
    ("GeometryNodeToolMousePosition", {}),
    ("GeometryNodeToolSelection", {}),
    ("GeometryNodeViewportTransform", {}),
):
    n = t.node(idname, **props)
    for o in n.outputs:
        t.output("%s_%s" % (idname[len("GeometryNode"):], o.name.replace(" ", "_").lower()), o, SOCKETS[o.type])
# The gizmos, and Set Selection and Set Face Set given the grid, give empty geometry, counted on the grid.
for idname in ("GeometryNodeGizmoDial", "GeometryNodeGizmoLinear", "GeometryNodeGizmoTransform", "GeometryNodeToolSetSelection", "GeometryNodeToolSetFaceSet"):
    n = t.node(idname)
    if n.inputs and n.inputs[0].type == "GEOMETRY":
        t.link(t.gin.outputs[0], n.inputs[0])
    size = t.node("GeometryNodeAttributeDomainSize", component="MESH")
    t.link(n.outputs[0], size.inputs[0])
    t.output(idname[len("GeometryNode"):] + "_points", size.outputs[0], "NodeSocketInt")
t.attach(gnlib.add_object("Inputs", gnlib.grid_mesh("Inputs")))

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "tool_b52.blend"), compress=True)
gnlib.record(os.path.join(OUT, "tool_b52.json"))
