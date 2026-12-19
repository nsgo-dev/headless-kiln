### Fixed

- Guard the Unity editor scripts of `kiln physprop`, `kiln meshboundsfix -anim` and `kiln collision -export unity` with `#if UNITY_EDITOR`, so loose copies outside an `Editor` folder no longer break Unity player builds (#2460 by @houko).
