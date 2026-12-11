### Added

- Add `kiln mesh -toon` to split generated characters into face, skin, hair and cloth toon materials with their own shadows, rims and outlines. (#215 by @houko)
- Add `-toon-face`, `-toon-ring`, `-toon-lines` and `-toon-debug` for face shadow smoothing, the hair angel ring, crease ink and checking the split. (#215 by @houko)
- Carry per-material toon looks through `kiln render`, `turntable`, `import` and GLB export as glTF extras with a matching MToon extension. (#215 by @houko)
