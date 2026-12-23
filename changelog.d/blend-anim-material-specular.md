### Added

- `.blend` import animates a material's specular level and tint, anisotropy and its rotation, and thin film thickness and IOR through KHR_animation_pointer on KHR_materials_specular, KHR_materials_anisotropy and KHR_materials_iridescence, and `kiln matanim -key` keys them too (#3163 by @houko)

### Changed

- `.blend` import writes a still material's specular as Blender's glTF exporter splits it, the level up to 1 in `specularFactor` and above it in `specularColorFactor` (#3163 by @houko)
