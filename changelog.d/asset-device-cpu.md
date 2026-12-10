### Changed

- Default `kiln sprite` and `kiln batch` to `-device cpu`, so shipped sprite sheets and batch outputs are bit-exact on every machine of an architecture; pass `-device auto` or `gpu` for speed (#194 by @houko).
