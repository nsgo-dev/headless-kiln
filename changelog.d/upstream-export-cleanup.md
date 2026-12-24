### Changed

- `kiln vbake -attr` and `kiln lodgen` vertex AO write their named attribute on the baked parts through NSGo Game's exporter, so skinned meshes get it in place, other primitives get none, a `COLOR_<n>` set fills the lower sets a part lacks with white, and the report's `unmatched` field is gone (#3203 by @houko)
- `kiln lodgen -pin-boundaries` locks borders with NSGo Game's simplifier and now combines with `-max-error` (#3203 by @houko)
- `kiln dismember` keeps the input's node extras and writes hidden stumps and caps through NSGo Game's `KHR_node_visibility` export (#3203 by @houko)

### Fixed

- USD export keeps a glTF material really named like `material_<n>` instead of dropping its name (#3203 by @houko)
