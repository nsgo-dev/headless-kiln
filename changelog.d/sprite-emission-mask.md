### Added

- Add `kiln sprite -emission-map` and `-mask-map`, which bake pixel-aligned `<out>_emission.png` (the emission pass, black where nothing glows) and `<out>_mask.png` (R = metallic, G = roughness, B = material id, A = beauty alpha) companion sheets, recorded as `emissionAtlas`, `maskAtlas` and `maskChannels` in the atlas JSON. (#2697 by @houko)
