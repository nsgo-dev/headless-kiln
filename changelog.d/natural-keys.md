### Changed

- `kiln sculpt`: a primitive or bone may name the plane it is mirrored across, as in `mirror: x`, with or without `mirror` on the file (#3809 by @houko).
- `kiln sculpt`: a painted band with a `color` of its own stays whole as the ground of an `ornament` with another `color`, where this was an error (#3809 by @houko).

### Fixed

- A value of the wrong type in a file is reported with its key, its column and what to write, in place of "cannot unmarshal" (#3809 by @houko).
