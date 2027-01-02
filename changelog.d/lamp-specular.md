### Added

- A light in a scene file takes `specular`, 0 to 1: at 0 it lights surfaces without a highlight, for a light inside a lamp that wet ground would show as a hard dot (#NUM by @houko)

### Changed

- The GPU path-traces scenes with `lightMask` and `shadowMask`, which took the CPU minutes (#NUM by @houko)
