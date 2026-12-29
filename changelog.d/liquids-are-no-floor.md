### Added

- `kiln spawns`, `patrol`, `navlink`, `vcams` and `minimap` take `-area-map`, as `kiln navmesh` does, to count a liquid as floor or leave another material out (#3563 by @houko)

### Changed

- `kiln navmesh -areas` leaves lava, magma and acid out as it does water, and what lies over 0.5 m under water or under any of the others (#3563 by @houko)

### Fixed

- `kiln spawns`, `patrol`, `navlink`, `vcams`, `minimap` and `-visible-from` no longer take water, lava, magma or acid, or the bed deep under them, for floor and, except `-visible-from`, name what they left out in a `liquid-no-floor` diagnostic (#3563 by @houko)
- `kiln spawns`, `patrol`, `vcams` and `minimap` take the top of a wall that rises out of a liquid, as around a lava pit, for no floor (#3563 by @houko)
- The liquids of `kiln gen kit arena -type lava-pit`, `island` and `biome` and of `kiln gen mesh water` and `waterbody` have materials named after them (#3563 by @houko)
