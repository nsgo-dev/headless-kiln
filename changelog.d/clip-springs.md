### Added

- Bake a rig's hair and skirt springs into every `kiln clip` clip, with leg, pelvis, head, neck and chest colliders, a skirt that follows the thighs and seamless cycles; add `kiln clip springs` and `-springs bake|live|off` (#216 by @houko).
- Hang each of `kiln rig -chains skirt`'s chains from a `Skirt<n>_root` helper joint, which `kiln clip` turns so the skirt follows the thighs in any engine, VRM runtimes that simulate the chains themselves included (#216 by @houko).
- Split `kiln rig -chains hair` into a chain per eighth of the head the hair hangs in, plus one up a lock standing out from the top, such as an ahoge (#216 by @houko).
- Give the locks beside the face chains of their own when `kiln mesh -toon` has marked the face and skin, which no hair chain then takes (#216 by @houko).

### Changed

- `kiln rig -chains` writes the spring setup `kiln clip` bakes, `kiln vrm` exports and NSGo Game simulates; `kiln character` bakes its clips' springs through `kiln clip` (#216 by @houko).
- Warn in `kiln clip` and `kiln vrm` when a rig's spring setup predates the tuned one, and rig a `kiln character` work dir again (#216 by @houko).

### Fixed

- Keep shoes and boots rigid below the ankle, so feet no longer sink into the ground in an idle or bend at the heel (#216 by @houko).
- Move weight that hair shares with the nape onto the head, so swinging hair drags the neck less (#216 by @houko).
