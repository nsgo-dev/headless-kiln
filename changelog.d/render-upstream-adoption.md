### Added

- `kiln texarray` writes a `.ktx2` output as one KTX2 texture array, and its `-engine nsgo` sidecar now imports the sheet as an NSGo Game texture array (#3213 by @houko)

### Changed

- `kiln vat -nsgo` defaults to `png16` and uploads it as float textures, plays at the scene time plus `vat_time`, lights the VAT with the scene's lights and casts the animated shape's shadow, with the written scene gaining a key light and a hemisphere light (#3213 by @houko)
- `kiln hlod` and `kiln billboard -engine nsgo` link each replaced object to its proxy as its visibility-range parent, so the two dither in complementary pixels while they swap (#3213 by @houko)
- `kiln decals` NSGo Game scenes fade each decal on turned surfaces from 60 to 85 degrees (#3213 by @houko)

### Fixed

- `kiln interiormap -engine nsgo` rooms no longer come out encoded twice in a scene with `environment.glow` (#3213 by @houko)
