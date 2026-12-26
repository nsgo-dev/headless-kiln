### Fixed

- Bake `atlas`, `hlod`, `bakemaps`, `vcolor`, `vbake`, `voxelize` and `spritestack` output with each map read at its own UV set and `KHR_texture_transform`, and name in a warning the maps `atlas` leaves out because they are read at another UV set than the base colour (#3400 by @houko)
- Measure and set `texel` density, and tell the parts of `-toon` apart, at the coordinates the base colour is read at (#3400 by @houko)
- Draw textures of the second UV set, turned or scaled, in place in `render -fast`, `views -fast`, matcap and UV views and the `albedo`, `roughness`, `metallic`, `unlit` and `emission` passes (#3400 by @houko)
