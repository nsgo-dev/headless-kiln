### Added

- Add `build:` to an assembly's `sculpt` part, setting `kiln sculpt`'s flags (`targetTris`, `decimate`, `resolution`, `smooth`, `colorTexture`, `normalMap`, `aoMap`, `ormMap`, `aoRadius`, `aoStrength`, `pose`), and build `examples/goblin` from its sculpt instead of an untracked `build/goblin_body.glb` (#148 by @houko).

### Changed

- Build an assembly's `sculpt` part as `kiln sculpt` builds the file, smoothed, decimated to its `triangles` budget and with its auto-baked maps, and keep its shapes as morph targets in a `.glb` instead of dropping them with `sculpt-shape-dropped` (#148 by @houko).
