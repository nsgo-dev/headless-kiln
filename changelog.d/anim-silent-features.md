### Added

- Report `anim-unsupported` for cutscene `state` clips, a `move3d` clip's `state` and `simulation` tracks, which kiln cannot play, and `missing-asset` warnings for sound and music sources that do not exist (#111 by @houko).
- Warn `particles-idle` on a `particles3d` emitter without `autostart`, and count emitters in `kiln inspect` and particles in the render stats (#111 by @houko).

### Fixed

- Draw `particles3d` emitters in cutscene renders and frames: scene emitters replay from t = 0 to the pose and control-track `particles3d` clips draw their own emitters, deterministically on any number of workers (#111 by @houko).
- Point an empty render of a particles-only scene at the pose time rather than the camera (#111 by @houko).
