### Added

- `.blend` files with legacy Grease Pencil objects, saved by Blender 4.2 and earlier, convert their strokes, layers, keys, parents, tints and thickness scale as Blender 5.2 converts them, instead of leaving the objects out, and report the legacy modifiers they leave out (#3116 by @houko)

### Fixed

- `.blend` Grease Pencil Tint modifiers start a colour whose alpha is 0 from the material's colour with the material's alpha, as Blender does, rather than opaque (#3116 by @houko)
