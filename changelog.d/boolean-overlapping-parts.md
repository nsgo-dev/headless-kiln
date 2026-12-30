### Changed

- `kiln boolean` computes huge meshes about five times faster and in less memory with the same output: two spheres of 1.3 million triangles take 13 CPU seconds instead of 66 (#3572 by @houko)

### Fixed

- `kiln boolean` joins closed parts of the base or the cutter that overlap before it cuts, so a model built from parts pushed into each other keeps no walls inside and counts no volume twice, and warns with `boolean-parts-overlap` where they cannot be joined (#3572 by @houko)
- `kiln boolean` cuts with a cutter of many overlapping parts, such as rows of cylinders, instead of failing with `non-manifold geometry` (#3572 by @houko)
- `kiln boolean` turns round a part that is inside out and reaches through another instead of taking it for a cavity (#3572 by @houko)
- `kiln stack` shows the warnings of its `boolean` steps (#3572 by @houko)
