### Fixed

- Scale `kiln cad -unwrap-uv` and `kiln mesh -unwrap-uv` charts to fill the UV square whatever the model's size, so a 10 mm part no longer covers 4% of it (#112 by @houko).

### Added

- `-uv-size` on `kiln cad` and `kiln mesh` sets the texture size the unwrapped charts are padded for, and `-json` reports their `uvCoverage` (#112 by @houko).
