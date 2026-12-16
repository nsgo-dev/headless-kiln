### Added

- Add `kiln uv -project abf`, Blender's default Angle Based unwrap: ABF++ angles laid out with LSCM, falling back to LSCM per chart when ABF does not converge (#2170 by @houko).
- Add `kiln uv -project follow-quads` with `-edge-length-mode even|length|length-average`, Blender's Follow Active Quads, laying quad strips such as roads, pipes and trims out on straight grids (#2170 by @houko).
- Add `kiln uv -minimize-stretch` with `-iterations`, `-blend` and `-pin-boundary`, Blender's Minimize Stretch, relaxing islands to lower L2 texture stretch (#2170 by @houko).
- Report angle distortion, area stretch and L2 stretch before and after these unwraps in `kiln uv` (#2170 by @houko).
