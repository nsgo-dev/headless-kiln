### Added

- Warn with `sculpt-part-lost` when a sculpt's `triangles` are too few to keep a thin part, which then goes over the budget instead of being lost (#3891 by @houko)

### Changed

- Plates of a `cover` that are one surface with their body are closed underneath, which leaves the triangles of a thousand hidden tunnels to what shows (#3891 by @houko)

### Fixed

- A full sculpt build no longer loses a tail or a fin that its draft shows, when scales cover the body (#3891 by @houko)
