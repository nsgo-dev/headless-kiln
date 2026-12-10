### Fixed

- Raster renders light decals on lightmapped and transmissive surfaces, so they darken in baked and dynamic shadows instead of glowing at full albedo (#142 by @houko).
- Raster renders apply a decal only to surfaces outside the object that declares it, no longer also skipping objects whose IDs share its hash (#142 by @houko).

### Added

- Custom `.wgsl` materials that call `scene_decals_draw` before their own lighting receive lit decals as their base color and normal (#142 by @houko).
