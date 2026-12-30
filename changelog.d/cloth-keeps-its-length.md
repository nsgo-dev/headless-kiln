### Added

- `kiln clothsim` prints and reports how far the cloth stretched, with the warning `cloth-stretched` above 5% on average (#3589 by @houko)
- `kiln softbody` prints and reports the volume of a closed mesh, with the warning `softbody-collapsed` below 90% of it (#3589 by @houko)

### Changed

- `kiln clothsim` picks `-substeps` from the mesh's resolution unless given, so fine cloth ends about 1% longer than at rest instead of up to several tens of percent (#3589 by @houko)

### Fixed

- `kiln softbody -goal 0` keeps the volume of a closed mesh, which fell flat (#3589 by @houko)
