### Fixed

- `kiln lodgen -bone-lod -out-dir` keeps the whole skeleton and every animation channel in each per-level file, binding only the level's skin to the kept joints, and envelope skins (`skin:` in a scene) get the same reduced level skins as .glb models instead of keeping every joint (#2297 by @houko).
