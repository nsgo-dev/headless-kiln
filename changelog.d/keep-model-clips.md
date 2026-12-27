### Fixed

- `texture`, `occluder`, `cage`, `decalstamp`, `interiormap`, `playbounds`, `spawns`, `fur`, `assets`, `billboard` and `rig` on a skinned model keep the model's animation clips (#3493 by @houko)
- Commands whose output has nothing for a model's clips to move, such as `array`, `boolean`, `swatch`, `voxelize`, `skinbind` and `remesh`, name the clips they drop (#3493 by @houko)
- `bevel`, `subdiv`, `meshdecimate`, `mirror` and the other edits that give a mesh new vertices name the clips that lose their shape keys (#3493 by @houko)
