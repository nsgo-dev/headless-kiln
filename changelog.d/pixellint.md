### Added

- Add `kiln pixellint`, which lints pixel-art sprites, sheets and directories for off-palette colours, orphan pixels, jaggies, doubles, mixels and non-whole-number upscales, anti-aliased edges and banding, with a detected art pixel scale, an overlay marking each issue, and JUnit or SARIF reports. (#2521 by @houko)
- Read GIMP `.gpl` and JASC `.pal` palettes in `kiln sprite -pixel-art -palette`. (#2521 by @houko)
