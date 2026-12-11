### Added

- Add `kiln rig -template quadruped`, fitting a spine, a three-bone tail and four legs to an animal standing on four legs (#196 by @houko).
- Add `kiln rig -preview` and `-shading weights` on `render`, `views`, `turntable` and `sprite`, colouring each vertex by its skin weights per bone (#196 by @houko).
- Add `autoRig:` to assembly parts, rigging and skinning a part at build time as `kiln rig` does (#196 by @houko).

### Changed

- Fit the shoulders of arms hanging at the sides (I-pose) at the top of the arm instead of at the armpit in `kiln rig` (#196 by @houko).
