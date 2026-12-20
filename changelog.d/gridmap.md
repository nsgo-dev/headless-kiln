### Added

- Add `-format gridmap` to `kiln wfc` and `kiln tilemap3d`: write a level assembled from a modular kit as an NSGo Game `*.gridmap.yaml`, as Godot's GridMap places MeshLibrary items, with cells, boxes over runs of identical cells and the 24 orientations, beside a mesh library `.glb` holding each tile or piece (and each mirrored piece) baked into one item, and a scene placing it through `gridMap`, every piece standing where the scene output stands it (#2603 by @houko).
