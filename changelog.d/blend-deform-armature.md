### Added

- `.blend` import weighs a mesh by its armature modifier's settings: vertex groups, bone envelopes or both, with each bone's envelope multiply, matching where Blender moves each vertex; Preserve Volume, Multi Modifier and the modifier's vertex group are reported (#2798 by @houko)

### Fixed

- `.blend` import with `-pose current` leaves bones no action keys in the pose the file was saved in rather than in rest pose (#2798 by @houko)
