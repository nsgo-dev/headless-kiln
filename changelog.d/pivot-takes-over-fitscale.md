### Added

- Add `-fit-box` and `-stretch` to `kiln pivot` (#PR by @houko)

### Changed

- Make `kiln pivot -scale` with a `-fit-*` flag a usage error instead of ignoring `-scale` (#PR by @houko)

### Removed

- Remove `kiln fitscale`, merged into `kiln pivot` (#PR by @houko)
- Remove `-apply-transforms`, which did nothing, from `kiln pivot` (#PR by @houko)
