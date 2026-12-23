### Added

- Add `-pow2`, `-jpeg-quality` and `-texture-format auto` to `kiln mesh`, `kiln export` and `kiln glbopt`, and let their `-max-texture` go below 16 pixels (#3060 by @houko).
- Add `-textures-only` to `kiln glbopt`, which rewrites only a `.glb`'s textures and keeps the rest of the file as it is (#3060 by @houko).

### Removed

- Remove `kiln texresize`, merged into `kiln glbopt -textures-only` (#3060 by @houko).
