### Added

- Add `-o`, `-by part`, `-min-size`, `-largest-only`, `-weld-tol` and `-dry-run` to `kiln split` (#3447 by @houko)

### Changed

- Make `kiln split -recenter` take `none`, `bottom` or `center` instead of being a switch (#3447 by @houko)

### Removed

- Remove `kiln islands` and `kiln parts split`, merged into `kiln split` (#3447 by @houko)

### Fixed

- Keep skins, morph targets and animation clips in the models `kiln split` writes (#3447 by @houko)
