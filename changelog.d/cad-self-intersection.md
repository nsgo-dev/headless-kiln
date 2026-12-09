### Fixed

- Fail a CAD `shell` whose inner wall passes through itself past a rounded corner, with the thickest wall that does not fold, instead of reporting it watertight (#122 by @houko).
- Fail a CAD op or primitive that leaves a part passing through itself, such as an inset wider than a bevel strip, naming the op and where it crosses (#122 by @houko).
