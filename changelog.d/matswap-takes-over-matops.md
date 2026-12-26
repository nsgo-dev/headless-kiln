### Added

- `kiln matswap` embeds texture files into the slots it changes with `-basecolor-tex`, `-normal-tex` and `-orm-tex`, keeping skins and clips (#PR by @houko)
- `kiln matswap -list` prints each slot's parts and triangles, unused and duplicate materials and draw calls, and reads every model format (#PR by @houko)

### Removed

- `kiln matops list` and `kiln matops edit`: run `kiln matswap -list` and `kiln matswap -slot <name>`, which take the same parameters; the old forms exit 2 with the mapping (#PR by @houko)
- `kiln meshdouble -mode material`: run `kiln matswap -double-sided true` (#PR by @houko)
