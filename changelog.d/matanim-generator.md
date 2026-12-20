### Fixed

- `kiln matanim` applies the `generator` modifier and every modifier's `influence`, `start`, `end`, `blendin` and `blendout` as `kiln fcurve` does, instead of silently ignoring them, and rejects a generator `index` past the property's components. (#2641 by @houko)
