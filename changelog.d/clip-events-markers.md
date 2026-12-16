### Added

- `kiln clip events` takes event times in frames (`12f`) and detects footsteps on any joints with `-auto-footsteps -feet` from where each plants, near its lowest point and still horizontally against the ground (#2193 by @houko).

### Changed

- `kiln clip events` edits a clip's events in place without resampling its keys (#2193 by @houko).

### Fixed

- `animtrim`, `animspeed`, `animspeedscale`, `animreverse` and `animconcat` move clip events with the keys instead of leaving them at their old times or dropping them (#2193 by @houko).
