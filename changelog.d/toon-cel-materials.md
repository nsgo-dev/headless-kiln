### Added

- Add `kiln mesh -toon-flat` to move toon parts' base colours to flat cel colours, keeping cloth trims, stripes and printed bands. (#247 by @houko)
- Give toon looks a shade ramp, a rim colour and a face and hair outline width mask, written to MToon's rim and `outlineWidthMultiplyTexture`. (#247 by @houko)

### Changed

- Leave metal-roughness and normal maps and tangents out of toon parts' `.glb` export, about 30% smaller for a generated character. (#247 by @houko)
