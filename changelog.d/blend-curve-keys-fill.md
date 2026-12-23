### Added

- `.blend` conversion moves curve and surface objects' points, handles, tilts and radii by their shape keys at their saved values, reporting animated keys (#PR by @houko)
- `.blend` conversion fills 2D curves by their fill rule, Even-Odd or Non-Zero, and with the CDT solver splits outlines that cross or touch into areas as Blender does (#PR by @houko)
- `.blend` conversion draws the Bézier and NURBS curves of Curves objects through the points Blender evaluates them to, carrying their handles and NURBS settings through Geometry Nodes modifiers (#PR by @houko)
