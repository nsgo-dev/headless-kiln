### Added

- Add `kiln mesh` and `kiln cad` `-collision hull|box|capsule|decompose[:N]`, writing collision-only nodes NSGo Game's glTF loader reads, with a deterministic convex decomposition capped at 256 corners per hull (#N by @houko).
- Add `kiln render -colliders` to draw a model's collider nodes over the render (#N by @houko).
- Add `kiln check` collider coverage, excess volume and overshoot with `collider-misses-mesh`, `collider-overshoots` and `collider-coverage-low` and `-collider-tolerance` (#N by @houko).

### Fixed

- Collision-only glTF nodes (`-colonly`, `-boxcolonly` and the other `-...colonly` names) no longer render as part of the model (#N by @houko).
