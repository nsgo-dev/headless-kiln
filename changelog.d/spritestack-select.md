### Added

- Add `-target`, `-isolate` and `-hide` to `kiln spritestack`, which by default leaves a scene's flat ground, floor and backdrop objects out (#2459 by @houko).
- Add `-vox-scale` to `kiln spritestack` for whole-number up and down sampling of `.vox` files in their exact palette colours (#2459 by @houko).

### Fixed

- Fix `kiln spritestack` colouring pixels inside one part with the colour of another part that meets or overlaps it (#2459 by @houko).
- Fix `kiln spritestack` leaving a closed part hollow where an open surface crosses its columns (#2459 by @houko).
