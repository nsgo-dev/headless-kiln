### Added

- Add `kiln fontatlas -image`, which builds a bitmap font from a hand-drawn pixel font sheet, its cells cut by `-grid` or `-cell` or found by a guide colour or transparent gaps, each glyph copied exactly with a common baseline, `-letter-spacing`, `-space-width` and `-monospace`, and reports empty cells, charset mismatches, ink outside cells and soft alpha as `fontatlas-*` diagnostics. (#2553 by @houko)
