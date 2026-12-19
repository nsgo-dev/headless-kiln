### Added

- Add `kiln emitter -engine godot,unity,nsgo`, which writes the emitter as a Godot `GPUParticles3D` scene, a Unity editor script that builds a `ParticleSystem` prefab (with `-unitypackage`) and NSGo Game's particles3d file, with notes on every approximate mapping (#2465 by @houko).
- Carry scene `particles3d` emitters into `kiln export -level` for Godot, Unity and NSGo Game (#2465 by @houko).
