### Fixed

- `kiln glbopt` and `kiln mesh` to `.glb` write a model's material variants through NSGo Game's exporter, so every primitive keeps the material each variant gives it even where the optimizer merges or renames materials (#3264 by @houko)
