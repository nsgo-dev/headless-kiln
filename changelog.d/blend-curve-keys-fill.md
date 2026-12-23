### Added

- `.blend` conversion moves curve and surface objects' points, handles, tilts and radii by their shape keys at their saved values, reporting animated keys (#3098 by @houko)
- `.blend` conversion fills 2D curves of the CDT fill solver by their fill rule, Even-Odd or Non-Zero, splitting outlines that cross or touch into areas as Blender does (#3098 by @houko)
- `.blend` conversion draws the Bézier and NURBS curves of Curves objects through the points Blender evaluates them to, carrying their handles and NURBS settings through Geometry Nodes modifiers (#3098 by @houko)
