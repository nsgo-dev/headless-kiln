### Added

- Add `kiln mesh` and `kiln cad` `-collision hull|box|capsule|decompose[:N]`, writing collision-only nodes NSGo Game's glTF loader reads, with a deterministic convex decomposition capped at 256 corners per hull (#159 by @houko).
- Add `kiln render -colliders` to draw a model's collider nodes over the render (#159 by @houko).
- Add `kiln check` collider coverage, excess volume and overshoot with `collider-misses-mesh`, `collider-overshoots` and `collider-coverage-low` and `-collider-tolerance` (#159 by @houko).

### Fixed

- Collision-only glTF nodes (`-colonly`, `-boxcolonly` and the other `-...colonly` names) no longer render as part of the model (#159 by @houko).
