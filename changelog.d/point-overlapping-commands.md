### Changed

- Rename `kiln score` to `kiln facescore` (#3507 by @houko).
- Rename `kiln masksplit` to `kiln slopemat` (#3507 by @houko).
- Rename `kiln animbake` to `kiln animcompress`, whose default output is now named `.compressed.glb` (#3507 by @houko).
- Rename `kiln gen mesh dhowsail` to `kiln gen mesh dhow`, `kiln gen mesh fume` to `kiln gen mesh fumehood`, `kiln gen mesh goatable` to `kiln gen mesh goboard`, `kiln gen mesh signalsbox` to `kiln gen mesh signalbox` and `kiln gen mesh drumwar` to `kiln gen mesh wardrum` (#3507 by @houko).

### Fixed

- Say in the help of commands and generators with overlapping jobs which one to use for what, such as `kiln uv` and `kiln uvfix`, or `kiln gen mesh crypt` and `kiln gen mesh catacombs` (#3507 by @houko).
- Correct help that promised what a command does not do, such as the VRAM budget of `kiln texstats`, which `kiln texaudit` checks (#3507 by @houko).
