### Added

- `kiln rigcheck` warns when a clip pulls painted colours apart, such as a stripe across an armpit as the arm goes up (#3777 by @houko)
- `kiln sculpt` warns when a `band` has its own `bone` while what it lies on follows another, and notes the outer size of a box whose `round` adds over a tenth to it (#3777 by @houko)

### Changed

- The character recipe and its starters build 30,000 triangles with a 2048 normal map, and 60,000 only for a hero seen close (#3777 by @houko)
- `kiln clip walk` takes at most 120 steps a minute unless `-cadence` says otherwise, so short-legged figures do not scurry (#3777 by @houko)

### Fixed

- `kiln clip cheer` lifts a weapon out in front instead of across the chest (#3777 by @houko)
- `kiln help -search wave` finds `clip wave` first (#3777 by @houko)
