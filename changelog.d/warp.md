### Added

- Add `kiln warp`, Blender's Warp modifier: vertices move by the transform from a `-from` point or node to a `-to` point or node with `-rotate` and `-scale`, weighted by none, linear, smooth, sphere, root, inverse-square, sharp or constant falloff within `-radius`, a `-strength` whose negative inverts the turn and scale, a `joint:`, `color:` or `group:` vertex group and an `offset` or `transform` (Preserve Volume) `-mode`, also as a masked `warp` step of `kiln stack` (#2198 by @houko).
