### Fixed

- `-pathtrace` keeps the brightness of rough normal-mapped metal, clearcoat and glass, which the bent shading normal darkened by up to 9% (#141 by @houko).
- `-pathtrace` honors fur `castShadow` and root normals (#141 by @houko).

### Changed

- Raster renders light scene decals with the surface beneath them, so decals come out darker in low light instead of at full albedo (#141 by @houko).
