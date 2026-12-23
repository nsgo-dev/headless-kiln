### Added

- `.blend` Geometry Nodes modifiers evaluate Mesh Boolean in each operation and solver, with Blender 5.2's vertex and corner values, material slots and Intersecting Edges (#2815 by @houko)

### Fixed

- The `.blend` Boolean modifier gives vertices and corners the values Blender's Float solver gives, and a cut through a face no longer fails as non-manifold where two meshes' triangle diagonals cross the cut nearly together (#2815 by @houko)
