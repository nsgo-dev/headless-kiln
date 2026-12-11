### Added

- Add `kiln mesh -toon` to split generated characters into face, skin, hair and cloth toon materials with their own shadows, rims and outlines, decimated as one surface so `-target-tris` and `-protect head` budget the whole model and the parts meet without gaps. (#215 by @houko)
- Add `-toon-face`, `-toon-ring`, `-toon-lines` and `-toon-debug` for face shadow smoothing (with the mouth line inked back in), the hair angel ring, crease ink and checking the split. (#215 by @houko)
- Carry per-material toon looks through `kiln render`, `turntable`, `import` and GLB export as glTF extras with a matching MToon extension. (#215 by @houko)

### Changed

- Make `kiln import -look` default to `toon` for a model whose materials carry toon looks, and refuse `-look pbr` for one. (#215 by @houko)
- Dim the `-studio` rig and turn off its tone mapping for scenes drawn entirely in toon shading. (#215 by @houko)
