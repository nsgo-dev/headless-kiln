### Changed

- `gen mesh serverrack -door-open`, an angle in degrees, is `-door-open-angle`, so every `-door-open` left is a 0..1 fraction: `-door-open N` now fails with a hint to run `-door-open-angle N`, which draws the same door (#3173 by @houko)
- `-gate-open` on `guardbooth`, `-cover-open` on `recordplayer` and `-visor-open` on `spacesuit` take a fraction from 0 to 1 that poses the barrier arm, dust cover or sun visor part way, instead of being switches: a bare `-gate-open`, `-cover-open` or `-visor-open` now needs a value such as `-gate-open 1`, `1` and `0` give the models `true` and `false` gave, values outside 0..1 fail, and the JSON report's `gateOpen`, `coverOpen` and `visorOpen` are numbers; `guardbooth` shows its lane signals open only at `1` (#3173 by @houko)
