### Added

- Add `kiln hook`, Blender's Hook modifier: the vertices of a `joint:`, `color:` or `group:` vertex group, or all within `-radius` of a center, follow a controller node or joint from its rest transform with none, linear, smooth, sphere, root, inverse-square, sharp or constant falloff, `-strength` and `-uniform` world-space distance, hooks stacked in order from repeatable `-hook` or a `-hooks` YAML file, as a deformed mesh with recomputed normals for `-move`, `-rotate` and `-scale`, or one morph target per frame baked into the `-clip` that moves the controllers (#2174 by @houko).
