### Added

- Find the furniture of a scene that floats, is sunk into the floor (`sunk-part`) or stands in a wall (`in-wall`) with `kiln check`, inside rooms too, by how much and with the position that repairs it (#3607 by @houko)

- Lift surfaces that share a plane with one of another material off it with `kiln check -budget <preset> -fix` (#3607 by @houko)

### Changed

- End a passed `kiln check` of a scene or an animation graph with one line of what was checked instead of nothing (#3607 by @houko)

### Fixed

- Leave overlaps nobody can see out of `coplanar-overlap`: those inside a solid, under a part that lies on them and on the underside a model stands on (#3607 by @houko)
- Lift the parts of `kiln gen mesh` and `kiln gen kit` models that shared a plane and z-fought by a hair, so stock models pass `kiln check` (#3607 by @houko)
- Warn of a camera behind or inside an object (`behind-camera`, `camera-inside`) only when it is in the solid or next to its surface, not in the air of a room (#3607 by @houko)
- Find no `skin-joint-outside` in a skin worn over a body of the scene that its joints are inside (#3607 by @houko)
- Check and import model files whose names are numbers or `true` without a `schema` warning (#3607 by @houko)
- Stand the props of the scene `kiln gen kit island` writes on the island's surface instead of over or under it (#3607 by @houko)
