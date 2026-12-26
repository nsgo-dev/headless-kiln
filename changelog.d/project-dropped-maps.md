### Fixed

- Drop the clear coat, sheen, specular, height, detail and other maps that `kiln project` cannot carry into a new unwrap, instead of leaving them on the wrong places, and name each one in the warning. (#3461 by @houko)
- Refuse `-unwrap-uv`, or a tiled texture that needs new UVs, on a model with only a clear coat, sheen, specular or other map the new UVs would misplace, as on one with a base colour map. (#3461 by @houko)
