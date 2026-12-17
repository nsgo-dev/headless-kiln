### Added

- Add `-dof-focus <object-id|distance>`, `-dof-range` and `-dof-blur` to `kiln render` and `kiln frames`, setting depth of field for any camera, including `-orbit` and `-cam-pos`, with an object focus that follows the object every frame (#2254 by @houko).

### Changed

- Warn with `dof-dropped` when a free camera renders a scene whose camera sets `dof`, which it used to drop without a word (#2254 by @houko).
