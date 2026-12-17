### Added

- Add `kiln matswap -variant` to author KHR_materials_variants (team colours, skins, damage states) in one GLB with shared geometry, list them with `kiln inspect` and preview one with `kiln render -variant` and `kiln turntable -variant` (#2290 by @houko).

### Changed

- `kiln glbopt` and `kiln mesh` keep an input GLB's KHR_materials_variants instead of dropping them (#2290 by @houko).
