### Added

- Add the styles `crater`, `rolling-hills`, `ridges`, `terraced-valley`, `round-island` and `long-dunes` to `kiln terrain` and `kiln terraintile` (#3477 by @houko)
- Add `-vertex-colors` and `-skirt-flat` to `kiln terrain`, for biome colours or none in COLOR_0 and for a skirt with a level bottom edge (#3477 by @houko)
- Add the styles `hazy-day`, `dusk`, `stormy`, `night-stars`, `alien-ring`, `nebula` and `dungeon-void` and the cubemap layouts of `-layout` to `kiln gen tex sky` (#3477 by @houko)

### Changed

- Measure `-sun-azimuth` of `kiln gen tex sky` as `kiln sky` does, 0 at +X and 90 at +Z, so subtract 180 from a value given before; the default picture stays the same (#3477 by @houko)

### Removed

- Remove `kiln gen tex skybox`, which is `kiln gen tex sky` with `-layout cubemap` (#3477 by @houko)
- Remove `kiln gen mesh terrain`, which is `kiln terrain` with `-style rolling-hills` (#3477 by @houko)
