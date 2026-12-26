### Added

- `kiln shape join` takes `-scale` and `-keep-existing=false`, and `kiln shape mix -bake` takes `-strip-targets` for a static mesh (#3450 by @houko)
- `kiln shape list` prints each morph target's default weight, mean delta and size against the model, and `kiln shape check` audits the deltas, alone with `-set none` (#3450 by @houko)

### Removed

- `kiln blendshape`: run `kiln shape list`, `kiln shape join` to pack and `kiln shape mix -bake` to bake; the old name exits 2 with the mapping (#3450 by @houko)
- `-list` and `-audit` of `kiln morph`: run `kiln shape list` and `kiln shape check`, which the old flags' errors name (#3450 by @houko)
