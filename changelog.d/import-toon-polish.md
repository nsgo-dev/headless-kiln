### Added

- `kiln import -look toon` stages a model as a cel-shaded character: a toon material over its textures, lights calibrated for toon bands and a fading floor (#201 by @houko).
- `kiln turntable -lights` chooses whether the lights stay put or turn with the camera, so every side can be lit like the front (#201 by @houko).
- `kiln mesh` and `kiln export` take `-max-texture` and `-texture-format` to downscale and JPEG-encode the textures a `.glb` embeds (#201 by @houko).
- `kiln mesh -protect` keeps the detail of chosen regions, or of a character's head, finer while it decimates (#201 by @houko).

### Changed

- `kiln import` adds a floor wide enough for a turntable that fades out before its edge, with its material beside the scene, its width coarsening the default 512 px shadow map unless `-shadow-res` raises it (#201 by @houko).
- `kiln turntable` now turns the lights with the camera for skinned and toon-shaded models; `-lights world` restores the fixed rig (#201 by @houko).

### Fixed

- `-skeleton` draws the bones of glTF-skinned models, such as those `kiln rig` writes (#201 by @houko).
- Models using glTF extensions Kiln ignores, such as `KHR_materials_specular`, now warn with `model-dropped-content` (#201 by @houko).
