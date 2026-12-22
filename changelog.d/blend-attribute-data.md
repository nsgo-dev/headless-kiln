### Added

- `.blend` import evaluates the Data Transfer modifier's remaining mappings (nearest and interpolated faces, projected vertices and corners, faces by best normal, corners by nearest normal, edges by nearest vertices and faces), point and corner colours, custom normals, vertex and edge bevel weights, edge creases, every layer selection, Max Distance and the colour mix modes, matching what Blender evaluates (#2799 by @houko)
- `.blend` import evaluates Vertex Weight Edit, Mix and Proximity masks by procedural textures, inverted groups in Vertex Weight Mix and the random falloff, the last with kiln's own random numbers (#2799 by @houko)
- `kiln stack` takes a `uv_warp` step that offsets, turns and scales UVs, or moves them between two points or nodes, as Blender's UV Warp modifier does (#2799 by @houko)

### Fixed

- `.blend` import keeps custom normals on flat faces, and triangulates most concave n-gons as Blender draws them (#2799 by @houko)
