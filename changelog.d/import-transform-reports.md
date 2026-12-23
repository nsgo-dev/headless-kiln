### Fixed

- Import reports a transform that translation, rotation and scale cannot hold as sheared, projective or collapsing an axis, instead of always "singular or projective", and no longer reads a projective transform as a node scaled to nothing (#2968 by @houko)
