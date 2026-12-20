### Added

- Add `kiln palettecheck`: check a game's gameplay colour sets in a new `*.palette.yaml` format, `-colors` or `-image` for colour-blind players, distinct sets pairwise in CIEDE2000 and contrast pairs in WCAG ratio under normal vision and NSGo Game's simulated protanopia, deuteranopia and tritanopia (and achromatopsia, at any `-severity`), suggesting the nearest passing colours, writing them with `-fix` and drawing a `-swatch` sheet, with JUnit or SARIF reports for CI. (#2575 by @houko)
