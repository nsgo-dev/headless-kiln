### Added

- Add `kiln init -template skinned`, a boned sculpt with a scene and a walk cutscene that poses its joints by node path and solves one leg by two-bone IK (#120 by @houko).

### Fixed

- Suggest the model that has the named node when a node path's object prefix is wrong, instead of an unrelated scene object (#120 by @houko).
- Explain in the `ik-flip` fix that the pole is a world-space point when the upper joint travels farther than the pole is from it (#120 by @houko).
