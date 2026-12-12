### Added

- Add `kiln mesh -toon-flat` to delight toon parts' base colours, so cel bands come from the shader while stripes, trims and painted details stay. (#247 by @houko)
- Give toon looks a shade ramp, a rim colour and a face and hair outline width mask, written to MToon's rim and `outlineWidthMultiplyTexture`. (#247 by @houko)

### Changed

- Leave metal-roughness and normal maps and tangents out of toon parts' `.glb` export, about 30% smaller for a generated character. (#247 by @houko)
