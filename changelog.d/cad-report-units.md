### Fixed

- Report millimetre parts' volumes, areas, bounds and wall statistics in `kiln cad -json` and `inspect -topology` to 6 significant digits instead of rounding them to 0 (#N by @houko).
- Give lengths in a `*.cad.yaml` file's `units` in CAD critique and `kiln check` diagnostics (#N by @houko).

### Changed

- Accept a unit after the number, as `0.8mm`, in `-min-wall`, `-min-clearance`, `-near-gap`, `-print-bridge`, `-print-min-hole` and `-print-min-pin` (#N by @houko).
