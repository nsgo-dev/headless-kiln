### Added

- Bake `kiln bakemaps` maps of up to 16384 texels, in bands that keep memory to little more than the images (#3597 by @houko)
- Add `glossy` and `transmission` to `kiln bakemaps -maps`: the light a surface mirrors and the light that comes through it, with `-light-samples` and `-light-bounces` (#3597 by @houko)
- Add `kiln bake -passes glossy,transmission` to write the same two passes beside each lightmap atlas (#3597 by @houko)

### Changed

- Bake ambient occlusion, bent normals and cavity from dense models with less processor time and memory, on the CPU and the GPU (#3597 by @houko)

### Fixed

- Bake tiled textures with the second UV set of a material that reads it (#3597 by @houko)
