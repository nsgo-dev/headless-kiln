### Added

- Add `-fit-box` and `-stretch` to `kiln pivot` (#3446 by @houko)

### Changed

- Make `kiln pivot -scale` with a `-fit-*` flag a usage error instead of ignoring `-scale` (#3446 by @houko)

### Removed

- Remove `kiln fitscale`, merged into `kiln pivot` (#3446 by @houko)
- Remove `-apply-transforms`, which did nothing, from `kiln pivot` (#3446 by @houko)
