### Added

- Make glass, gems and water in sculpts with `transmission`, and set how `ior` bends their light and over what `colorDepth` it takes their colour, in CAD files too (#3787 by @houko)

### Changed

- Make CAD and sculpt materials named for glass or a gem transparent where there is something to see through them (#3787 by @houko)
- Colour the glass of CAD files by how far light goes through it, pale where it is thin and deep where it is thick, instead of on its surface (#3787 by @houko)

### Fixed

- Show the colour that light takes inside liquids, bottles and gems in path-traced renders (#3787 by @houko)
