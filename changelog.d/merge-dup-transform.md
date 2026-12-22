### Added

- Add `-pivot center|bottom-center`, the `ft-to-m` and `m-to-mm` units and the `flip-front`, `quarter-y` and `neg-quarter-y` presets to `kiln meshtransform` (#PRNUM by @houko).
- Keep the skins and clips of a rigged `.glb` in `kiln meshtransform` under a uniform scale and any rotation (#PRNUM by @houko).
- Add `-origin max-corner`, `-origin-y` and `-fit-size` with `-fit-axis` to `kiln pivot` (#PRNUM by @houko).
- Add `-quantize` and `-weight-format float|u8|u16` to `kiln meshskinfix` (#PRNUM by @houko).

### Changed

- Merge `JOINTS_1`/`WEIGHTS_1` and later joint sets into the first in `kiln meshskinfix`, keeping the strongest influences (#PRNUM by @houko).

### Removed

- Remove `kiln meshscale` and `kiln meshrot`, merged into `kiln meshtransform` (#PRNUM by @houko).
- Remove `kiln meshpivot` and `kiln meshcenter`, merged into `kiln pivot` (#PRNUM by @houko).
- Remove `kiln meshskincheck`, merged into `kiln rigcheck` (#PRNUM by @houko).
- Remove `kiln skinprune`, merged into `kiln meshskinfix` (#PRNUM by @houko).
