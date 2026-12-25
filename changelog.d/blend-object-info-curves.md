### Fixed

- `.blend` import gives a Geometry Nodes tree that reads a curve, text, Curves or point cloud object through Object Info or Collection Info its curves or points, with what its own modifiers make, as Blender does, and reports a volume object read there by name (#3370 by @houko)
- `.blend` import runs a curve or text object's first Geometry Nodes modifier on its curves rather than on their tessellated mesh, so curve nodes there work as in Blender (#3370 by @houko)
- `.blend` import separates child collections in Collection Info and places a collection's objects in Blender's order (#3370 by @houko)
- `.blend` import moves Bezier handles with their points in Set Position and places automatic handles again on curves with keyed points (#3370 by @houko)
- `.blend` import draws a filled 2D curve's open splines as wires and keeps the control points of NURBS curves with Bezier knots that cannot be evaluated (#3370 by @houko)
- `.blend` import keeps curves' materials through Curve to Mesh, and the curves, points and instances of Geometry Nodes through the mesh modifiers after them (#3370 by @houko)
