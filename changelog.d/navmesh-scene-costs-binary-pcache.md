### Changed

- `kiln pcache`'s default binary `.pcache` files now load in NSGo Game's `particles3d` emitters, which no longer need `-encoding ascii` (#3311 by @houko)
- The area costs in the navigation mesh file `kiln navmesh -engine nsgo` writes now reach a scene's 3D `path_agent` components through `BuiltScene.NavFilter3D` (#3311 by @houko)
