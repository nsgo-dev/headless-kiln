### Added

- Add `kiln psd`, which imports a layered Photoshop `.psd` or OpenRaster `.ora` file as trimmed sprites that keep their place on the canvas, with groups as parts or skins, `[ignore]`, `[merge]` and `[skin]` layer tags, and a `kiln rig2d` skeleton of the parts.
- Read `.psd` and `.ora` files in `kiln rig2d -in` and `kiln texatlas`, with `-groups` and `-hidden` choosing how their layers become sprites.
