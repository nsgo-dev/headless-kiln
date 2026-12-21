### Added

- Add `-glare fog|streaks|starburst|ghosts` to `kiln render` and `kiln frames`, glare from the light above `-glare-threshold` added to the linear HDR frame before tone mapping (#2728 by @houko)
- Add `-sensor`, `-sensor-fit`, `-shift` and `-ortho-scale` to `kiln render` and `kiln frames`, for Blender's sensor fit, lens shift without a change of perspective and an exact orthographic metres-to-pixels scale (#2728 by @houko)
- Add the true isometric and 2:1 dimetric view presets, `-view isometric|dimetric` on `kiln render`, `frames`, `views` and `inspect`, `kiln sprite -projection isometric|dimetric`, and `kiln.ViewIsometric`, `kiln.ViewDimetric`, `kiln.IsometricElevation` and `kiln.DimetricElevation` (#2728 by @houko)
