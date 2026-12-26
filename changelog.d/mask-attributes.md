### Fixed

- Stop `kiln gen mesh waterbody` tinting its water and riverbeds: the foam, depth, flow speed and edge fade mask now travels in the `_WATER_MASK` vertex attribute instead of `COLOR_0`. (#2494 by @houko)
- Stop `kiln gen mesh water` tinting its waves: the height, foam and slope mask now travels in the `_WAVE_MASK` vertex attribute instead of `COLOR_0`. (#2494 by @houko)
- Stop `kiln gen mesh cloud` tinting its clouds: the sun-lit height, thickness, phase and edge fade mask now travels in the `_CLOUD_MASK` vertex attribute, and only alpha-blended cirrus and storm glow parts keep a white `COLOR_0` carrying the edge fade. (#2494 by @houko)

### Changed

- `kiln gen mesh waterbody -json`, `kiln gen mesh water -json` and `kiln gen mesh cloud -json` report `stats.hasVertexColors` as `false` (`true` for cloud only with alpha-blended parts) and name the mask attribute in the new `stats.maskAttribute`. (#2494 by @houko)
