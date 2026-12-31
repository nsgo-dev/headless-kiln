### Changed

- `kiln render`, `frames`, `turntable`, `views` and other commands that light a model file show it under a stronger key light from the front left with its shadow behind it, so its sides part and metal, clay and dark parts read (#3660 by @houko)

### Fixed

- `kiln render` shows the paper floor in metal and gloss without `-renderer pathtrace` too, as the path tracer does (#3660 by @houko)
