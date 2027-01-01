### Added

- `kiln review` says how many triangles each material has, the largest few in its report and all of them in `-json` (#3758 by @houko)

### Changed

- `kiln review` keeps what each of its steps makes by the content it was made of, so that a run in which nothing changed is over at once and one with another `-at` draws only the new close-ups (#3758 by @houko)

### Fixed

- The large picture of `kiln review` shows a model with white parts before the same backdrop as the other views, no longer a lighter one (#3758 by @houko)
