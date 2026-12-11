### Added

- Bake a rig's hair and skirt springs into every `kiln clip` clip, with leg, pelvis, head, neck and chest colliders, a skirt that follows the thighs and seamless cycles, and write the setup as `VRMC_springBone`; add `kiln clip springs` and `-springs bake|live|off` (#216 by @houko).
- Hang each of `kiln rig -chains skirt`'s chains from a `Skirt<n>_root` helper joint, which `kiln clip` turns so the skirt follows the thighs in any engine, VRM runtimes that simulate the chains themselves included (#216 by @houko).
