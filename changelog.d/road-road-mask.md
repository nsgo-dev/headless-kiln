### Fixed

- Stop `kiln road` tinting its roads, paths and rivers red and green: the cross-section mask now travels in the `_ROAD_MASK` vertex attribute that `kiln roadnet` uses instead of `COLOR_0`. (#2492 by @houko)

### Changed

- `kiln road -json` reports `stats.hasVertexColors` as `false` and names the mask attribute in the new `stats.maskAttribute`. (#2492 by @houko)
