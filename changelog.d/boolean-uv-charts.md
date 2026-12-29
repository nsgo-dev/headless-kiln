### Fixed

- `kiln boolean` textures every triangle from the one input face it was cut from, so where parts or UV charts touch no triangle is smeared or mirrored between them (#3545 by @houko)
- `kiln meshuvcheck` counts a triangle too thin for float32 UVs to give it a direction as degenerate instead of mirrored (#3545 by @houko)
