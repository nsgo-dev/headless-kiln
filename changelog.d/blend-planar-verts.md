### Fixed

- `.blend` import's Planar decimation dissolves the vertices between two faces as Blender does, measuring each vertex's bend against the angle between its faces and keeping a vertex whose removal would turn a neighbouring corner inside out, and evaluates All Boundaries (#3147 by @houko)
