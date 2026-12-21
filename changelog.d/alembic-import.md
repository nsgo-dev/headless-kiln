### Added

- Read Ogawa Alembic `.abc` caches in `kiln convert`, `import`, `vat` and every command that takes a model file: Xforms and PolyMesh or SubD objects become a `.glb` whose moving points play as one morph target per sample keyed by an `animation` clip, every archive Kiln writes reads back as written, and malformed or HDF5 files fail with an error (#2752 by @houko)
