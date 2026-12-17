### Added

- Add `kiln probes -reflection auto|rooms|cells` to place reflection probes per `kiln portal` room or per cell, bake their cubemaps (`-format hdr|ktx2`, `-size`) and the SH9 grid as `lightProbeGrid` data, and declare them in the scene with `-write-scene` (#2304 by @houko).
