### Added

- Add `kiln rig2d -engine nsgo`, which writes the rig as an NSGo Game skeletal rig with weighted mesh attachments and its atlas (#2449 by @houko).

### Fixed

- Mesh every island of a `kiln rig2d` part with its own outline and weights, giving Spine a slot per extra island, and warn about islands under `-min-area` (#2449 by @houko).
