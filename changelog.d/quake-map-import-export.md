### Added

- Read Quake and Valve 220 `.map` levels from TrenchBroom with `kiln convert`, `kiln import` and every command that takes a model file, as nodes per brush entity, per-texture materials with TrenchBroom's UVs, lights and spawn, pickup and marker nodes, and write convex scenes back as Valve 220 brushes with `kiln export -o <file>.map` (`-map-scale`, `-decompose`) (#2416 by @houko).
