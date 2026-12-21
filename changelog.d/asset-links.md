### Added

- Add `kiln link`: a `*.link.yaml` file references a shared `.glb` by path with one instance's variant, material, morph weight and transform overrides and builds it into a `.glb` of its own, rebuilding only the links whose source or overrides changed, so a change to the source reaches every instance while each keeps its overrides, and `kiln assetgraph` follows each instance to its link and source (#2756 by @houko)
