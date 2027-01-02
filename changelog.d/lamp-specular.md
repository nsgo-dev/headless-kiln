### Added

- `lamp-glint`, a finding of `kiln check` and `kiln inspect`, names lamps whose light a puddle or a polished floor shows as a hard white spot, and says how to keep only the lamp's reflection; a light takes `specular`, 0 for none of its own highlight (#3903 by @houko)

### Changed

- `kiln render -renderer pathtrace` traces scenes with light and shadow masks on the GPU, where they fell back to the CPU: 10 s instead of 50 s in one scene at 8 samples a pixel (#3903 by @houko)
- On a Mac that has not run kiln before, the shaders of a first picture are ready about a third sooner (#3903 by @houko)

### Fixed

- Vertex colors no longer draw black specks at the edges of parts with `msaa` (#3903 by @houko)
