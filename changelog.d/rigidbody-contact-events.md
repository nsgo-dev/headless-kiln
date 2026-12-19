### Added

- Add `kiln rigidbody -contact-events`, which records contact begins as `contact` clip events with the body pair, surface types, approach speed, impulse, point and normal for impact sounds and debris, filtered by `-contact-min-speed`, `-contact-window` and `-contact-max-per-frame`, plus `-ground-surface`, a bodies-rule `surface` and `-events-sidecar` for Unity, Unreal and Godot (#2421 by @houko).
