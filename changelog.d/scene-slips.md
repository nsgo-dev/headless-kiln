### Changed

- `kiln texture -auto -skip` takes one list for every model of a set and warns of the names a model lacks, where it was an error; a misspelt name still is one, with the right name (#3797 by @houko).

### Fixed

- `kiln render`, `kiln review`: scenes of more than 2,048 parts render with a shadowed point or spot light (#3797 by @houko).
- `kiln review` builds the shapes of all files before it textures or sculpts any, and names every file that fails in one answer (#3797 by @houko).
- `kiln cad`, `kiln review`: a loft that passes through itself is told with the section to change (#3797 by @houko).
- `kiln export`, `kiln review`: an object's `tint` and `modulate` reach the exported `.glb` or `.usdz` (#3797 by @houko).
