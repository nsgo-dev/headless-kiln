### Added

- Add `kiln mesh -free-seams` to decimate generated models across their UV seams down to small budgets while keeping their textures (#212 by @houko).
- Add `-protect` presets `face`, `hands` and `character` from the humanoid landmarks, also on `kiln bakemaps` (#212 by @houko).
- Add `kiln mesh -cleanup` passes for generator debris: repeated triangles, floating islands, enclosed shells and hidden faces (#212 by @houko).
- Let `kiln mesh -lods` take triangle counts such as `30000,15000,5000`, and report each level's deviation from the source (#212 by @houko).
- Add `kiln mesh -report` to render the source beside every decimated level from the front, the side and at the head (#212 by @houko).
