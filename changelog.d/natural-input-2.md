### Changed

- A sculpt group's `detail` with `flow: {tube: true}` runs along each tube, strand and lock of the group instead of failing (#3771 by @houko)
- `segments` on a sculpt's tube written with `points` is accepted; such a tube is as fine as its curve needs (#3771 by @houko)

### Fixed

- Commands that build a CAD or sculpt file say that the file is missing instead of that it wrote no report (#3771 by @houko)
