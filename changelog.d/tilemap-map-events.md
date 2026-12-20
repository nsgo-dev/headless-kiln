### Added

- Add `kiln tilemap -events`, which writes the NSGo Game scene's chests, stairs and doors as `map_event` objects: a chest gives `-chest-item` once and turns to an opened page, stairs transfer the player to `-stairs-to scene[@x,y]`, and a door turns to an open page when the player steps on it. (#2686 by @houko)
