### Added

- `.blend` import evaluates the Mesh Deform and Surface Deform modifiers from their bind data, and leaves a mesh as Blender does when they or Laplacian Deform are unbound, matching where Blender moves each vertex; a dynamic Mesh Deform bind and a bound Laplacian Deform are reported (#2798 by @houko)
