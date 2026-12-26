### Fixed

- `kiln export -o x.geo.json` keeps flat sheets that lie on the cube lattice at the edge of a model, such as a round floor at y = 0, and no longer panics on a model of one such sheet (#3398 by @houko)
