### Added

- `kiln vcolor` bakes geometric fields (AO, curvature/dirty vertex colors, height, slope, position, normal, solid) into `COLOR_0` with per-channel RGBA packing and smoothing, levels and invert post-ops.
- Add `kiln vcol` to bake Blender-style vertex colors and game-shader masks (`height`, `ao`, `slope`, `wind`, `curvature`, `island`) into glTF `COLOR_0` with multi-pass single-channel RGBA packing.
