### Added

- Add `-o`, `-by part`, `-min-size`, `-largest-only`, `-weld-tol` and `-dry-run` to `kiln split` (#PR by @houko)

### Changed

- Make `kiln split -recenter` take `none`, `bottom` or `center` instead of being a switch (#PR by @houko)

### Removed

- Remove `kiln islands` and `kiln parts split`, merged into `kiln split` (#PR by @houko)

### Fixed

- Keep skins, morph targets and animation clips in the models `kiln split` writes (#PR by @houko)
