### Changed

- `kiln minimap` and the map under `kiln heatmap` no longer count wall tops, roofs and other surfaces more than 0.5 m above the floor beside them as walkable, a height `kiln minimap -max-step` sets (#NUM by @houko)
- `kiln parallax` splits a model file by depth unless `-split object` is given, and warns of layers that show nothing or scroll faster than a nearer one (#NUM by @houko)
- `kiln gen kit island` names a scene's prop models after the scene, `<scene>_tree_0.glb`, and refuses `-foliage` without `-scene`, where it did nothing (#NUM by @houko)
- `kiln swatch` warns of each material whose textures it reduces to one colour, and its help and that of `kiln atlas` say which of the two to use (#NUM by @houko)
- `kiln lightbake` warns that it leaves out a scene's own lights, and `kiln bake`, `kiln lightbake` and `kiln vbake` name one another in their help (#NUM by @houko)

### Fixed

- `kiln gen kit biome` and `kiln ecosystem` place their cameras far enough back to see everything they scatter, so their scenes pass `kiln check`, with fog thinned to match (#NUM by @houko)
- A second `kiln gen kit island -scene` in a folder no longer overwrites the trees and rocks of the first (#NUM by @houko)
- `kiln gen kit island` no longer reports props for a `.glb` that has none (#NUM by @houko)
- Exporting a `.glb` to `.obj`, `.fbx` or `.dae` keeps the names of its materials instead of numbering them, and materials whose names differ only in characters a file name cannot hold no longer share one map file (#NUM by @houko)
- `kiln swatch` averages metallic-roughness and emissive textures as it does base colour, so a textured wooden crate no longer turns into dark metal (#NUM by @houko)
