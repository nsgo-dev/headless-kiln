### Added

- `kiln render`, `frames`, `views` and `turntable` warn `no-lights` on a lit render of a scene with nothing to light it, and `blank-render` when a render drew something but came out black or a single colour (#104 by @houko).

### Fixed

- `kiln check` on a CAD or sculpt file reports every finding `kiln cad` and `kiln sculpt` do, including intersecting CAD parts and stray sculpt fragments (#104 by @houko).
- Diagnostics of a broken `.glb`, `.gltf`, `.obj` or `.stl` name the model file instead of a wrapper scene that does not exist, and a glTF missing a texture or buffer names that file (#104 by @houko).
