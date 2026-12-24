### Added

- `.blend` import evaluates the Array modifier's start and end caps, merged into the first and last copies when merging, and its Fit Curve count from the length of the curve object's path, matching Blender (#3256 by @houko)

### Fixed

- `.blend` import's Array modifier merges nothing with First Last alone and keeps the last copy's vertices where First Last closes a ring, as Blender does (#3256 by @houko)
