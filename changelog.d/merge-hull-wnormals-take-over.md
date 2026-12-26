### Added

- Add `-layout row-z`, `stack-y` and `circle` with `-align`, `-cols` and `-radius` to `kiln merge` (#3448 by @houko)
- Add `-mode decompose`, `oriented-boxes` and `capsules` with `-max-hulls`, `-max-hull-verts` and `-concavity`, and `-prefix`, to `kiln hull` (#3448 by @houko)
- Add `-mode flat` and `smooth` to `kiln wnormals` (#3448 by @houko)

### Removed

- Remove `kiln snap`, merged into `kiln merge` (#3448 by @houko)
- Remove `kiln proxy`, merged into `kiln hull` (#3448 by @houko)
- Remove `kiln meshnormal`, merged into `kiln wnormals`, `normaledit` and `meshflip` (#3448 by @houko)

### Fixed

- `kiln hull` fits the colliders of a skinned model where its joints place it, not where its mesh node is (#3448 by @houko)
