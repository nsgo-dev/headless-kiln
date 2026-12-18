### Fixed

- `kiln terrain` and `kiln terraintile` meshes render as grass, rock, sand and snow in `kiln render` and other glTF viewers instead of raw splat colours: `COLOR_0` now holds a preview colour and the per-vertex splat weights move to the `_SPLAT` attribute (#2378 by @houko).
