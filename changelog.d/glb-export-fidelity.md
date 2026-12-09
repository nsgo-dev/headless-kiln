### Added

- Add `-model-clips keep|drop` to `kiln export` and `kiln mesh`, which now write the glTF animations a scene's models carry into a `.glb` (#N by @houko).
- Report `export-anim-dropped` for what a `.glb` clip cannot carry: activation tracks, material, light, camera and morph keys, non-transform drivers, a changing camera field of view and model morph weights (#N by @houko).

### Fixed

- Write every `kiln export` `.glb` with the full exporter, keeping vertex colours and base colour textures of scenes without skins or other maps, and report what it skipped as `export-attribute-dropped` (#N by @houko).
- Count `animations` in `kiln export -json` from what the file holds, and leave cameras and lights outside an `-only` selection out of the `.glb` and its report (#N by @houko).
