### Added

- Add `kiln meshformula`, which edits positions, normals, UVs, vertex colours, skin weights and attributes of any mesh with formulas and keeps its skeleton, morph targets and materials (#3595 by @houko)
- Add `kiln meshnodes`, which runs a Geometry Nodes graph written in a `*.geonodes.yaml` file on any model or none, and `-from`, which writes the graph of a `.blend` file as one (#3595 by @houko)
- Add `kiln spec geonodes` and `kiln meshnodes -nodes`, which describe the graph file and its nodes (#3595 by @houko)
- Add `formula:<expression>` to `kiln scatter -density-attr` and scatter rules, such as `formula:slope < 25` (#3595 by @houko)
