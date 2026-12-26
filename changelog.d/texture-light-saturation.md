### Changed

- `texemboss` takes its light as `-light-angle` and `-light-elevation`, as `texbevel` does, and the angle now counts clockwise from the top (0 top, 90 right, 315 top-left) instead of counterclockwise from +X: the old `-angle A` is `-light-angle 90-A`, the default top-left light and its output are unchanged, and `-angle` and `-elevation` answer with the new names (#3133 by @houko)
- `texcolorize -saturation` is now the hsv-mode saturation multiplier that `-sat-scale` was, and colorize mode's target saturation is `-target-saturation`: `-sat-scale` answers with `-saturation`, an old `-saturation S` with `-mode colorize` exits with a usage error naming `-target-saturation`, and with `-mode hsv`, where it used to do nothing, it now scales saturation by S (#3133 by @houko)
