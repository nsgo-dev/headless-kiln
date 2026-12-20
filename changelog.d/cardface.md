### Added

- Add `kiln cardface`, which draws a card game's faces from its NSGo Game card set through a `*.cardface.yaml` layout: a frame coloured by a card field, art from images or rendered models, title, cost and stat badges and rules text that wraps and shrinks to fit, and a card back, as PNGs named by card id, with an optional packed atlas (`-atlas`) and print sheets with bleed, crop marks and duplex backs (`-print`); overflow and missing art are located `cardface-*` diagnostics. (#2546 by @houko)
