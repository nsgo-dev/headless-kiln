### Added

- Add `kiln texture -tile-size` and assembly `materials.*.tileSize`, which box-project a tileable material onto a model at a world scale, and `kiln texture -triplanar` for NSGo Game triplanar materials (#192 by @houko).
- Let assembly `materials` entries name a `*.texture.yaml` layer stack with `texture:` (#192 by @houko).
- Accept texture sizes up to 4096 and non-square `WxH` sizes in `kiln texture`, `kiln material -tex-size`, `*.texture.yaml` and assembly materials (#192 by @houko).

### Changed

- Apply `kiln texture` and assembly materials at 1 m per repeat on models by default instead of stretching one repeat over the UV atlas; `-tile-size 0` or `tileSize: 0` keeps the stretch (#192 by @houko).

### Fixed

- Fix `kiln texture <file.cad.yaml> -preview`, which failed on the CAD scene's material IDs (#192 by @houko).
