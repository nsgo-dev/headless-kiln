### Added

- Add `kiln framedata -engine nsgo`, which writes NSGo Game frame data (`<rig>.frames.yaml`) with each move's hitboxes and hurtboxes projected to side-view rectangles at `-scale` points per metre (or the `-sprite` atlas's), one hit group per active window, no hurtboxes on invulnerable frames, and `-damage`, `-hitstun`, `-blockstun` and `-knockback-x`/`-y` on every hitbox. (#2579 by @houko)
