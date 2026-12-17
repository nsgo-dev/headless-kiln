### Added

- Add `-meshopt` and `-meshopt-khr` to `kiln glbopt` and `kiln export`, which compress a .glb's geometry, skin and animation buffers with `EXT_meshopt_compression` or `KHR_meshopt_compression` after every other pass, exactly for float data and with the octahedral, quaternion and color filters for `-quantize` and `-quantize-anim` data (#2275 by @houko).
