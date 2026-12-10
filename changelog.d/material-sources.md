### Added

- Add `kiln texture -from <image>`, which turns a photo or generated image into a tileable PBR set with derived height, normal, roughness and AO, plus `-seam-blend`, `-tile-preview` and seam scores in `-json` (#193 by @houko).
- Add trim sheets: `strips` in a `*.texture.yaml`, mapped onto models with `kiln texture -strip` or an assembly material's `strip` (#193 by @houko).
- Add `palette` locks for texture, sculpt and assembly files, enforced by `kiln check` (also `-palette` and `kiln.CheckOptions.Palette`) and `kiln texture -palette` with the new `palette-color` diagnostic (#193 by @houko).
