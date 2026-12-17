### Added

- `kiln clothmask` derives runtime cloth masks from anchor joints and a backstop body as `_CLOTH_MAXDIST` and `_CLOTH_BACKSTOP` vertex attributes, optionally packed into COLOR_0, with a sidecar of Unity `Cloth.coefficients`, Unreal Chaos Cloth weight maps and an Unreal import script (#2308 by @houko).
