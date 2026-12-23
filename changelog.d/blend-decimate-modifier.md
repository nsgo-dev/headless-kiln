### Added

- `.blend` import evaluates the Decimate modifier: Planar with its angle limit and delimits and Un-Subdivide with its iterations as Blender evaluates them on flat and subdivided quad meshes, and Collapse with its ratio, symmetry, triangulation and vertex group by kiln's own quadric collapses, which keep Blender's triangle count; Planar's All Boundaries is reported (#3101 by @houko)
