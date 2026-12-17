### Added

- Add `-texture-format ktx2` (and `-ktx2-mips`) to `kiln glbopt`, `kiln mesh` and `kiln export`, writing every PNG and JPEG map as a Basis Universal UASTC KTX2 behind a required `KHR_texture_basisu`, sRGB for colour maps and linear for data maps; `kiln glbopt` also gains `-max-texture` and the other `-texture-format` values (#2265 by @houko).

### Fixed

- Decode UASTC KTX2 textures correctly in CPU renders, bakes and terrain filtering, which came out as noise when nothing had transcoded a UASTC block first (#2265 by @houko).
