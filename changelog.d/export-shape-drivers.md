### Added

- `kiln driver -export` stores drivers in the target node's `extras.kiln_drivers` with a postfix `program`, so engines can drive corrective shapes at runtime on new, IK and procedural poses; `-bake=false` skips the clip, `-export-json` writes a sidecar, and a run without driver flags bakes the stored drivers (#2267 by @houko).
