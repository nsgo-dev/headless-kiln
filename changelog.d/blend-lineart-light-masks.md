### Added

- Blender import draws Grease Pencil Line Art light contours, less the parts in shadow, and applies the modifier's material and intersection masks (#2962 by @houko)

### Fixed

- Blender import's Line Art draws a line where a source mesh crosses a mesh outside the source only when Blender loads the source mesh first, as Blender does (#2962 by @houko)
