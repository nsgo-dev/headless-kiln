### Changed

- `kiln lightmapuv -margin` is now the bilinear gutter in texels at `-resolution` that `kiln meshuvcheck -min-gutter-px` measures (charts sit margin+2 texels apart), and lightmapuv output changes for existing inputs (#2316 by @houko).

### Fixed

- `kiln lightmapuv` no longer strands hundreds of sub-texel slivers on organic meshes: charts are refined, dissolved and merged (428 to 172 on the pelican body), charts narrower than a texel are enlarged to one or reported as `subTexelCharts`, self-overlapping charts are gone and rotated charts keep their winding (#2316 by @houko).
