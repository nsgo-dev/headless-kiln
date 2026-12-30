### Changed

- `kiln uv -project smart` and `-generate-uv2` pack charts by their outlines instead of their rectangles, filling up to 1.5 times as much of the texture (#3591 by @houko)

### Fixed

- `kiln uv -project smart` no longer folds curved models over themselves, which put two parts of the surface on the same texels (#3591 by @houko)
- `kiln uv` no longer counts texels on the side two triangles share as overlapping (#3591 by @houko)
