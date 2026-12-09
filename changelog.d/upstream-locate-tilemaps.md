### Changed

- Place a 2D tilemap's build failure on the scene line that causes it, such as the tile row that places a tile its tileset lacks, and a YAML tileset, Tiled or LDtk file that does not parse on its own line in that file (#83 by @houko).
- Bump NSGo Game: a `csg.mesh` without UVs is box-projected instead of drawing one texel, editing only its normals, UVs or colors rebuilds it in `kiln preview`, and GLB exports put skinned meshes on identity root nodes, so viewers that apply a skinned node's transform place them as kiln renders them (#83 by @houko).
