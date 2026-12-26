### Added

- Add the weathered styles `scifi-panel`, `medieval-stone`, `industrial-metal`, `ornate-wood` and `cyber-trim`, `-wear`, `-directx`, and separate `roughness.png`, `metallic.png`, `ao.png` and `emissive.png` maps to `kiln gen tex trimpack` (#2789 by @houko).

### Removed

- Remove `kiln trimtex`, merged into `kiln gen tex trimpack`, whose weathered `-style` values are its themes (#2789 by @houko).
- Remove `kiln clip mix`, an exact synonym of `kiln clip layer` (#2789 by @houko).

### Fixed

- Write `trimsheet.trim.yaml` from `kiln gen tex trimpack`, a sheet `kiln trim map -sheet` reads, where its `trimsheet.json` was rejected (#2789 by @houko).
- Refuse `kiln texpremul -bleed` in `premultiply` and `flatten` modes, which ignored it (#2789 by @houko).
- Show one value placeholder in each flag's help and none on boolean flags, without stray backquotes, in `kiln -h` and the command reference (#2789 by @houko).
