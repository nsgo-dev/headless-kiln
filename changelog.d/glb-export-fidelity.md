### Added

- Add `-model-clips keep|drop` to `kiln export` and `kiln mesh`, which now write the glTF animations a scene's models carry into a `.glb` (#103 by @houko).
- Report `export-anim-dropped` for what a `.glb` clip cannot carry: the tracks NSGo Game's sampler skips, such as activation tracks, material, light, camera and morph keys and a changing camera field of view, and the morph weights of model clips (#103 by @houko).

### Fixed

- Write every `kiln export` `.glb` with the full exporter, keeping vertex colours, base colour textures and glTF material names of scenes without skins or other maps, and report what it skipped as `export-attribute-dropped` (#103 by @houko).
- Count `animations` in `kiln export -json` from what the file holds, and leave cameras and lights outside an `-only` selection out of the `.glb` and its report (#103 by @houko).
