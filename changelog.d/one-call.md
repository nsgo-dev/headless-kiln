### Added

- Build, texture, join, check and show one or more files in one call with `kiln review a.cad.yaml b.sculpt.yaml -glb thing.glb -o look.png` (#3717 by @houko)
- Show parts, materials or places from close by with `kiln review -at`, and four moments of each of a model's first three clips (#3717 by @houko)
- Print a recipe, its example and the keys of its file format together with `kiln skill -start hard-surface/lamp` (#3717 by @houko)

### Changed

- Draw the `kiln review` sheet with smaller tiles, at most 1.13 megapixels in all, and delete the one `-o` names when the build fails (#3717 by @houko)
