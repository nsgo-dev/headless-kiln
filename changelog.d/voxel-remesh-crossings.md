### Added

- `kiln remesh -quads` writes the rebuilt surface as quads to `.obj`, `.fbx`, `.usda` and `.usdz` files (#3588 by @houko)

### Changed

- `kiln remesh` and voxel `remesh` stack steps are tens of times faster, closer to the input and closed on open and self-crossing meshes too (#3588 by @houko)

### Fixed

- `kiln remesh -voxel-size` uses voxels of exactly that size, which were up to 16% larger (#3588 by @houko)
