### Added

- Add `kiln rig -chains hair,skirt`, fitting chains of three joints down a humanoid's hair and skirt for spring tracks to swing (#PR by @houko).
- Add `LeftShoulder` and `RightShoulder` clavicle bones to `kiln rig` humanoids (#PR by @houko).

### Fixed

- Follow a humanoid's arms only where they leave the torso at the shoulder in `kiln rig`, so a wide skirt is no longer fitted as the arms (#PR by @houko).
- Weight a skirt's layers together to `Hips` in `kiln rig`, so moving an arm or a leg no longer drags or tears them (#PR by @houko).
- Turn the whole face with the head in `kiln rig`, pivoting at the skull base above the jaw line (#PR by @houko).
