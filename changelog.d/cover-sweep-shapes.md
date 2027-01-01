### Changed

- A `cover` in a CAD file may name parts declared after it in `on` and `except` (#3755 by @houko)

### Fixed

- Shingles and scales on a lofted roof that sags or climbs unevenly reach both gables and no longer fail as passing through themselves (#3755 by @houko)
- A CAD sweep along a smooth path eases a hook tighter than the rod is thick, and names the bend when it cannot (#3755 by @houko)
- The lowest row of a `cover` of shingles or scales is as thin as the others and lies on a starter course, instead of ending the roof in thick blocks (#3755 by @houko)
- A `cover` on a dome or a tower with a door at its foot runs level round it and stops at the door, instead of failing (#3755 by @houko)
