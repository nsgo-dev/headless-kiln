### Added

- Add `kiln views -draft`, a sheet of a sculpt, CAD part or assembly from every side in seconds, with its findings (#3616 by @houko)
- Add `kiln views -ref` to show a reference's views beside the model's, with the overlap and the worst regions (#3616 by @houko)

### Changed

- Build sculpts of many primitives faster, with the same output (#3616 by @houko)
- Keep what `kiln sculpt`, `cad` and `assemble` build in the cache, so `views` and `render` of it start at once (#3616 by @houko)
- Repeat the report of `kiln check` and `inspect` at once while a model and its files are unchanged (#3616 by @houko)

### Fixed

- Keep no model in the build cache when its file changed while it was built (#3616 by @houko)
- Count a sculpt's separate surfaces, such as hair and cloth, in the silhouettes of `kiln compare` and `fit` (#3616 by @houko)
