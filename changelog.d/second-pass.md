### Added

- Add to `kiln review` the up to three plainest places of a model, such as a bare side, an open seam between walls or a light of one flat colour, for a second pass once the faults are gone (#3743 by @houko)
- Draw an emissive `sky` or `dusk` as a sky that fades upwards in `kiln texture -auto` and `kiln review` (#3743 by @houko)

### Changed

- Bend, twist, taper and shear a CAD group as one thing with its foot fixed, where each of its parts was deformed by itself (#3743 by @houko)
- Have the kiln skill ask for expression, story and every side in the first file and for one second pass on the plainest things, and finish the walls of the example rooms outside too (#3743 by @houko)

### Fixed

- Accept a CAD `height` beside `from` and `to` with a warning, a sculpt tube's `edge` without a `section`, several formulas separated by `;` in one `kiln meshformula`, and a list from 0 in `kiln frames -only` (#3743 by @houko)
- Check a CAD model of hundreds of parts many times faster, in `kiln check` and `kiln review`, by no longer measuring how far apart distant parts are (#3743 by @houko)
