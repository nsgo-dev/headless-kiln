### Changed

- glTF materials whose textures read different UV sets keep their shadows and clear coat, and their clear coat, transmission, sheen, specular, iridescence and anisotropy textures are drawn at the UV set and transform each names (#3432 by @houko)

### Fixed

- Keep the UV set and transform of clear coat, transmission, sheen and other extension textures in the commands that edit, merge or export a model, and name in a warning those a `.usda`, `.usdz` or atlas has no coordinates for (#3432 by @houko)
- Sample transmission and thickness textures at their own UV transform in `render -fast` and `views -fast` (#3432 by @houko)
