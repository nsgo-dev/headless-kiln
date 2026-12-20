### Added

- Add `kiln budgetfit -quality-config`, which writes an NSGo Game quality configuration whose low, medium and high presets set `atlas_scale`, `particle_scale` and `shadows` from the texture memory of the atlas variants, the particle counts of the emitters and the draw calls and triangles each fitted model leaves against its tier's platform budget, adds device rules that start each platform at the preset it fits, and reports `quality-no-preset-fits` and `quality-preset-over-budget`. (#2600 by @houko)
