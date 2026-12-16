### Added

- Add `kiln vbake`, Blender's bake to color attributes: a scene's lights and sky baked as combined, diffuse, direct, indirect (path-traced bounces), AO or shadow into `COLOR_0` (replace, multiply or add) or a named `COLOR_n`/`_ATTR` attribute, with object filters, optional long-edge subdivision and seeded deterministic sampling (#2183 by @houko).
