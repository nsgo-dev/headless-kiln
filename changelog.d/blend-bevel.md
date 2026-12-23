### Added

- `.blend` import evaluates the Bevel modifier on edges, with every width type, limited by angle, bevel weight or vertex group and with Mark Seam, Mark Sharp and Harden Normals, on vertices in one segment with any width type, and the Mesh Bevel geometry node, with the n-gons and vertices Blender 5.2 makes, for one or two segments at corners where three bevelled edges meet and any number elsewhere, carrying UVs, colours, custom attributes, vertex groups, creases, bevel weights and seam and sharp marks onto the new geometry as Blender interpolates them (#3033 by @houko)
