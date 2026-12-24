### Changed

- `kiln tintmask`'s NSGo Game shader is lit by the scene's lights, shadows and fog through NSGo Game's scene include and writes the colour the target needs, replacing its own `tint_light_dir` and `tint_ambient` params (#3215 by @houko)
