### Added

- Add `joints: true` and `fasten` to CAD files, which lay screws, nails, bolts, pegs, rivets, collars and welds where parts hold each other (#3828 by @houko)
- Add `fasten: {along: top}` to CAD files, which lays a row of studs along the edge of a face (#3828 by @houko)
- Name the parts of a CAD file that touch with nothing to hold them in `kiln cad` and `review` (#3828 by @houko)

### Fixed

- Read a place, `on=x,y,z` with a radius if wanted, in the `-at` of `kiln review` that gives a camera (#3828 by @houko)
