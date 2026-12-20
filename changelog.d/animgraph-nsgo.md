### Added

- Add `kiln animgraph -format nsgo -rig`, which writes the `full`, `locomotion` and `combat` templates as an NSGo Game `kind: animgraph` resource bound to the rig's clips: a base state machine with a locomotion blend space, one-shot layers for trigger actions, an upper-body masked block layer, and errors for clips the rig lacks and undefined parameters, with warnings for unread parameters, dead-end states and unplayed clips. (#2607 by @houko)

### Fixed

- `kiln animgraph` JSON graphs declare the `climbing` and `interact` parameters their climb and interact transitions read. (#2607 by @houko)
