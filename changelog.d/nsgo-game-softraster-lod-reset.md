### Changed

- Render scenes with LOD or visibility-range hysteresis in parallel in `kiln frames`, `kiln sprite` and `-motion-blur`; each frame picks its levels from its own camera. (#N by @houko)
- Rasterize 2D scenes with NSGo Game's `softraster`, so the `kiln` binary no longer links `gametest`. (#N by @houko)
- Keep vertex colours, UV2s and tangents through skinned `-subdivide` and `-target-tris` in NSGo Game's skinned mesh operations, interpolating colours on decimation. (#N by @houko)

### Fixed

- List model cameras by their NSGo Game IDs in `kiln.Scene.CameraIDs` instead of joining the node name onto the ID a second time. (#N by @houko)
