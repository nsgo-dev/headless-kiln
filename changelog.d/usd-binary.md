### Added

- Import binary USD: `.usdc` layers, and the `.usdz` packages that Blender, Apple's tools and OpenUSD write, with their meshes, materials, skins and animation (#3592 by @houko)
- Compose USD stages that reference a `.usdz` package, also one packed inside another (#3592 by @houko)
- Export `.usdc`, and write the layer inside a `.usdz` in binary, as Apple's viewers expect (#3592 by @houko)

### Fixed

- Read USD colours a rounding error over 1, which stopped the import of some of Apple's models (#3592 by @houko)
- Weld a USD mesh whose normals and texture coordinates are written per corner, and read text stages in a fraction of the memory (#3592 by @houko)
