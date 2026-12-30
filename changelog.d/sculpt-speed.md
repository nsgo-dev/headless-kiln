### Fixed

- `kiln sculpt`, `kiln check` and everything else that evaluates a sculpt take a fraction of the time on models with many paints, tubes and detail layers, with the same output (#3569 by @houko)
- `kiln check` counts the vertices a paint colours on the deformed surface when the sculpt has a `deform` (#3569 by @houko)
- An unknown flag's error suggests the flags it may mean, such as `-look-at` for `-cam-target`, and a wrong `-view` names `-orbit` (#3569 by @houko)
