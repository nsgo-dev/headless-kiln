### Added

- `.blend` import evaluates bevel corners where three or more bevelled edges meet in any number of segments, as Blender patches them, at a corner of three edges of equal widths such as a cube's, and in a power of two at other corners of equal widths, and vertex bevels in more than one segment (#3276 by @houko)

### Fixed

- `.blend` import reports a modifier it cannot evaluate on a frame child's mesh at another frame, which it left out silently, and treats a bevel profile shape of 0.95 or more as square, as Blender does (#3276 by @houko)
