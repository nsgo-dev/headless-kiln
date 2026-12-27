### Added

- Warn with `lod-thin-part` when a `kiln lodgen` level loses most of a part's thickness, listed under the level's `thinParts` in `-json`, and with `lod-levels-close` when two coarser levels switch in within 15% of each other (#3523 by @houko)

### Fixed

- `kiln lodgen` and `kiln lodpack` share a level's triangles among a model's parts by the error each would suffer, so the legs of a stand no longer turn to hairlines while its studs keep their triangles (#3523 by @houko)
