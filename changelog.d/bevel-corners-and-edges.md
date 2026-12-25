### Fixed

- The Bevel of a `.blend` rounds the concave edges of an L, step or stair shape inwards as Blender does instead of raising a pipe, in two or more segments (#3372 by @houko)
- A corner of three or more bevelled edges with an edge between them that is not bevelled, as on a triangulated cube or a cube with an inset face, is closed instead of leaving a hole (#3372 by @houko)
- The faces of a Bevel over a UV seam take their UVs from one side of it instead of the mean of both (#3372 by @houko)
- Bevels around a window or a drilled hole, on edges at unequal angles, of different widths or at the border of an open mesh are evaluated instead of reported (#3372 by @houko)
- A Bevel, or a Mesh Bevel node, whose UVs, materials, weights or other values may differ from Blender's says which (#3372 by @houko)
- A Bevel's Clamp Overlap, corner patches in any number of segments and vertex attributes follow Blender's in more shapes (#3372 by @houko)
- The report of a Bevel that is not evaluated names the same edge or vertex on every run (#3372 by @houko)
