### Added

- `-unit` and `-up` on `import`, `export` and `mesh` set the length unit and up axis of `.stl` and `.obj` files. (#110 by @houko)
- `.obj` outputs write a `.mtl` material library and base colour maps beside them, listed under `sidecars` in `-json`. (#110 by @houko)

### Changed

- `.stl` is written and read in millimetres with Z up, as slicers expect, instead of metres with Y up. (#110 by @houko)
