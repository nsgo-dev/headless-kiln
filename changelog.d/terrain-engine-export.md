### Added

- Add `kiln terrain -export nsgo|unity|unreal -out-dir`, writing an NSGo Game `.terrain.yaml` with its heightmap and splat or weight maps (and an optional heightfield-collider scene), a Unity 16-bit `.raw` heightmap with alphamaps and import JSON, or an Unreal `.r16` Landscape heightmap with per-layer weightmaps and scale JSON (#2305 by @houko).
- Add up to 8 layers to `kiln splat` `-rules` and `-layers`, written as a second `splatmap1.png`; 4-layer output is unchanged (#2305 by @houko).
