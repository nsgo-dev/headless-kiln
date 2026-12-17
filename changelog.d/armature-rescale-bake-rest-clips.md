### Added

- Add `kiln pose rescale -scale` to scale a rigged model with its armature, inverse bind matrices, morph targets and translation clip keys, so a centimetre rig becomes metres and still skins and plays identically (#2225 by @houko).

### Fixed

- Keep clips in `kiln pose apply -bake-rest`, holding the old rest on bones a clip leaves unkeyed, instead of dropping every animation (#2225 by @houko).
