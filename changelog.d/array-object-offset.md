### Added

- Add `kiln array -offset-mode object`, which composes each copy's transform with the offset, `-rot-step` and `-scale-step` step so copies curl along an arc or spiral (Blender Object Offset), and seeded per-copy `-rot-jitter` and `-scale-jitter` (#2252 by @houko).

### Changed

- Apply `kiln array -jitter` in linear, radial and spiral modes too, instead of only in grid mode (#2252 by @houko).
