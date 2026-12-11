### Added

- Report `buildCache` (`hit`, `miss` or `off`) in the `-json` of `render`, `views`, `frames`, `turntable`, `inspect` and `check` when they build a model file (#198 by @houko).
- Give CAD files a `palette` key, and refuse to build a CAD, sculpt or assembly file whose colours leave its palette in `kiln cad`, `kiln sculpt`, `kiln assemble` and `pkg/kiln` builds, as `kiln check` does (#198 by @houko).
- Accept 4096-texel maps in `kiln bakemaps -size`, the sculpt `-color-texture`, `-normal-map`, `-ao-map` and `-orm-map` flags and an assembly part's `build` (#198 by @houko).

### Changed

- Unfold curved CAD faces flat when unwrapping their UVs if that gives a part more even texels, so cylinders, spheres and tori keep one texel density instead of varying by up to a fifth (#198 by @houko).

### Fixed

- Give `pkg/kiln` full-quality CAD builds the UVs `kiln cad` writes, and measure `kiln.Check` CAD budgets with them (#198 by @houko).
- Accept `-no-cache` on `kiln inspect` and `kiln check` of a model file (#198 by @houko).
