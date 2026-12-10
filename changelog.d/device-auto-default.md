### Added

- Add `SessionOptions.Device`, `Session.Device` and `ErrNoHardwareGPU` to `pkg/kiln` to pick and report the render device. (#137 by @houko)

### Changed

- Default `-device` to `auto` on every render command, rendering on the GPU when there is one; pass `-device cpu` for bit-exact output. (#137 by @houko)
- Default `pkg/kiln` sessions to `kiln.DeviceAuto`; set `SessionOptions.Device` to `kiln.DeviceCPU` for bit-exact pixels. (#137 by @houko)
