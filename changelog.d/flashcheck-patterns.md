### Added

- Add a `pattern` test to `kiln flashcheck` for regular high-contrast stripe patterns after ITU-R BT.1702 and XAG 118, failing frames whose patterns of more than five light-dark pairs cover more than `-area` unless they drift smoothly in one direction, with `-patterns=false` to skip it. (#2554 by @houko)
