### Changed

- `kiln cad` builds a loft or sweep that passes through itself in a tight bend, such as a brush stroke or a strip of cloth, with a warning that names it, unless an op works on it or the output is a `.stl`, `.3mf` or `.step` (#3774 by @houko)
- `kiln export` writes the directional, point and spot lights of a scene file into its `.glb` (KHR_lights_punctual), so that the picture goes with the file (#3774 by @houko)

### Fixed

- A command or a scene that names a model its authoring file has not built yet says so and gives the line that builds it, instead of "no such file" (#3774 by @houko)
