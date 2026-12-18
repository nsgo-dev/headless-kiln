### Changed

- `kiln smokesim -buoyancy-heat` accepts negative values, so heavy smoke sinks (#2337 by @houko).
- `-lod-layout auto` writes MSFT_lod for multi-node models too, the thresholds sidecar no longer names the first node's levels, and the `lod-first-node-only` and `lod-scene-siblings` diagnostics are gone (#2337 by @houko).
- The `model-dropped-content` note about `KHR_animation_pointer` channels appears only for a model object Kiln cannot play every channel of, and a malformed pointer channel is now a load error (#2337 by @houko).
- The `kiln dirtyvc -attr` report no longer has an `unmatched` count (#2337 by @houko).

### Fixed

- `kiln uvpack -pin-material` matches a material file by the name the exported glb gives it (#2337 by @houko).
