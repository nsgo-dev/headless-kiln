### Added

- `kiln bakemaps -sets` now works with `-lods`: every level keeps each part's texture set material and shares the maps baked from level 0 (#2293 by @houko).

### Fixed

- `kiln bakemaps -sets udim` keeps the morph targets of parts it splits across UDIM tiles and cuts their coarser LOD levels by the same tiles instead of dropping them (#2293 by @houko).
