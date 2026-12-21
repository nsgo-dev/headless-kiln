### Added

- Add `kiln dissolve`, which dissolves listed edges (`-edges`), the edge loop through each listed edge (`-loops`), the edges inside vertex groups (`-vgroup`) or listed vertices (`-verts`) like Blender's Dissolve Edges and Dissolve Vertices, merging the faces around them, removing the vertices left between two edges unless `-keep-verts` is set and keeping any edge whose removal would hole, pinch, fold or open the surface (#2719 by @houko)
- Add `-profile superellipse[:shape]` and `-profile custom:<file>` to `kiln bevel` for Blender's Superellipse and Custom bevel profiles, with up to 16 `-segments` (#2719 by @houko)
- Add `-select` to `kiln bevel`, which bevels the edges where an object's materials meet (`material`), inside a vertex group (`vgroup:<name>`) or listed in a file (`edges:<file>`) alone or beside the default `angle` (#2719 by @houko)

### Fixed

- `kiln bevel` now joins the faces where beveled edges end at unbeveled ones edge to edge, so the result stays closed instead of leaving gaps or T-junctions there (#2719 by @houko)
