### Changed

- `kiln animimpostor`'s NSGo Game shader plays at the scene time, picking each card's clip from its `shaderParams` and staggering it by the `kiln_time_offset` and `kiln_speed` params, instead of reading a playhead the game wrote into the tint each frame (#3216 by @houko)
- `kiln colorcycle -runtime`'s WGSL cycles at the scene time × `cycle_speed` + `cycle_offset`, replacing the `cycle_time` param the game advanced each frame (#3216 by @houko)
