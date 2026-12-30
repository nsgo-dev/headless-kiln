### Added

- A sculpt's material takes a `surface`, such as `cracked-stone`, `mossy-stone`, `scaly-hide`, `bark` or `horn`, whose colour, roughness and relief kiln draws from one pattern into the baked maps, with `coats` such as moss or dust over it (#3583 by @houko)
- A sculpt bone with `mirror: true` adds its reflection on the other side, and a mirrored tube with `bones` binds its reflection to that side's bones (#3583 by @houko)

### Changed

- `kiln sculpt` and `kiln check` report up to 20 mistakes of a sculpt file in one run (#3583 by @houko)
- A key that does nothing on a paint or a boned tube of a sculpt is a warning instead of an error (#3583 by @houko)
