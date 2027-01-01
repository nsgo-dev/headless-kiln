### Added

- Add `-renderer pathtrace` to `kiln turntable`: the model turns under softboxes that stand still, denoised (#3682 by @houko)
- Add `-paper` to `kiln render`, `frames` and `turntable` for the colour of the studio's paper (#3682 by @houko)
- Add a `glaze` surface to `kiln texture -auto`, sculpts and CAD materials, with runs, a pale lip and a clay foot (#3682 by @houko)
- Add `{smooth: [...]}` to CAD profiles, for vases and bottles without corners (#3682 by @houko)

### Changed

- Frame the model of `kiln turntable` as closely as its turn allows, unless `-fit box` or `sphere` is given (#3682 by @houko)
- Dither the GIFs of `kiln frames`, `turntable` and `storyboard` with a grain that stands still (#3682 by @houko)
