### Added

- Add `kiln skinprune -weight-format u8|u16` to store `WEIGHTS_0` as normalized integers summing exactly to 255 or 65535 per vertex, narrowing `JOINTS_0` to bytes when joint indices fit (#2256 by @houko).
