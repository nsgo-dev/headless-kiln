### Added

- `kiln bakemaps` warns with `bake-rays-missed` when the low-poly mesh strays so far from the high-poly one that over 10% of the rays miss it (#3561 by @houko)

### Fixed

- `kiln bakemaps`, `mesh` and `lod` keep the shape of dense, smooth models at low triangle counts instead of cutting off details such as ears (#3561 by @houko)
- `kiln render` draws 2D lights falling off toward their radius instead of as flat discs, and draws gradients in 2D scenes (#3561 by @houko)
