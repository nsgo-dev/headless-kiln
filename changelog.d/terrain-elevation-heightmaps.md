### Added

- Build `kiln terrain` and `kiln terraintile` from SRTM `.hgt`, Esri ASCII `.asc`, GeoTIFF, float `.r32` and single-channel EXR elevations in metres, whose relief and cell size set the height and footprint unless `-height` or `-size` are given, with voids filled and the source reported in `-json` (#2464 by @houko).
- Read Kiln's own Unreal `.r16` and Unity `.raw` terrain exports back with `-heightmap` (`-heightmap-res CxR` for RAW files that are not square) (#2464 by @houko).

### Fixed

- Refuse an EXR whose scanlines are shorter than its channels instead of crashing (#2464 by @houko).
