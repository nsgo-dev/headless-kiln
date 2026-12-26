### Added

- `kiln texcrop` pads to even sizes with `-even`, trims the margin of a given colour with `-trim-by '#RRGGBB'`, and reports the pivot, the savings and what the alpha channel holds, without `-o` only that (#PR by @houko)
- `kiln texsheet` packs a directory with `-in-dir` and takes `-margin`, `-align`, `-pow2` and `-fit` (#PR by @houko)
- `kiln textransform` transposes with `-transpose` and turns the vectors of a normal map with `-normal-map`, `-directx` and `-flip-y` (#PR by @houko)
- `kiln texoutline` draws pixel-perfect and inner outlines with `-mode`, softens them with `-feather` and writes them alone with `-outline-only` (#PR by @houko)
- `kiln texslice` reports the pixels an uneven grid leaves over (#PR by @houko)

### Changed

- `kiln texsheet` keeps the aspect ratio of frames of different sizes in cells as large as the largest one; `-fit stretch` stretches them to the first frame's size as before (#PR by @houko)

### Removed

- `kiln textrim` and `kiln texbounds` were merged into `kiln texcrop`, `kiln texcontactsheet` into `kiln texsheet`, `kiln texflip` into `kiln textransform` and `kiln texoutline2d` into `kiln texoutline`; each old name says what to run instead (#PR by @houko)
- `kiln texsheet` no longer unpacks, which `kiln texslice` does, and `kiln texmask` only erodes and dilates, its other masks being `kiln texthreshold`, `kiln texsdf` and `kiln texedge` (#PR by @houko)
