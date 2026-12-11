### Added

- Bake a rig's hair and skirt springs into every `kiln clip` clip, with leg, pelvis, head, neck and chest colliders, a skirt that follows the thighs and seamless cycles; add `kiln clip springs` and `-springs bake|live|off` (#216 by @houko).
- Hang each of `kiln rig -chains skirt`'s chains from a `Skirt<n>_root` helper joint, which `kiln clip` turns so the skirt follows the thighs in any engine, VRM runtimes that simulate the chains themselves included (#216 by @houko).
- Split `kiln rig -chains hair` into a chain per eighth of the head the hair covers, the locks beside the face included, plus one up a lock standing out from the top, such as an ahoge (#216 by @houko).

### Changed

- `kiln rig -chains` writes the spring setup `kiln clip` bakes and `kiln vrm` exports, so clips, avatar and engine swing alike; `kiln character` bakes its clips' springs through `kiln clip` (#216 by @houko).

### Fixed

- Keep shoes and boots rigid below the ankle, so feet no longer sink into the ground in an idle or bend at the heel (#216 by @houko).
- Keep hair and the neck under it from sharing weight, so swinging hair no longer drags the neck (#216 by @houko).
