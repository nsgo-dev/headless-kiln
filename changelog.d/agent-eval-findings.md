### Changed

- Every `-size` that took only `WxH`, such as `kiln render -size` and `kiln views -size`, and the other size flags read the same way, such as `kiln ibl -sky-size`, take `N` for an N by N square as `kiln texture -size` does (#2825 by @houko)
- `kiln inspect` lists each model's animation clips with their length and channel count, and the asset's material names (#2825 by @houko)
- `kiln help -search` and `kiln gen -search` rank whole-word matches above matches inside a word, so `rug` finds the carpets before `corrugated` (#2825 by @houko)

### Fixed

- `kiln check` reads .fbx, USD, Collada, Alembic, 3MF, .vox, .ply and .map models as `kiln inspect` does instead of failing to decode them as scenes (#2825 by @houko)
- `kiln check`, `kiln inspect` and `kiln render` say what a `*.texture.yaml`, another kiln format's file or a .step file is instead of reporting it as a broken scene (#2825 by @houko)
