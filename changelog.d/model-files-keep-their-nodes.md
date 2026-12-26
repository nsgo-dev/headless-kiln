### Changed

- `kiln mesh` keeps the node hierarchy of a model that has no clips instead of flattening it (#3484 by @houko)

### Fixed

- Commands that read a model and write a `.glb` no longer add a preview camera and a node named after the input file, once more for every command of a chain (#3484 by @houko)
- The same commands keep the model's own sockets, collision-only and hidden nodes, node extras, cameras and lights (#3484 by @houko)
- `kiln mesh -bend` and the other modifiers that work in world space, `kiln laplacian` and `kiln meshsculpt` keep the nodes of a model where they were, so its clips still fit (#3484 by @houko)
- `kiln skinbind` and `kiln mesh -ground`, `-center` and `-normalize-size` carry a model's sockets and cameras along (#3484 by @houko)
