### Fixed

- `kiln glbopt` and `kiln atlas` keep the triangles of a coarser LOD level that has more primitives than its finest one, such as one `kiln glbopt -max-verts` split (#3242 by @houko)
- `kiln atlas` keeps the coarser levels of an `MSFT_lod` chain that draw other materials or bind fewer joints than the finest one, and every coarser level's morph targets (#3242 by @houko)
- `kiln export -usd-variants` warns when a model's `_LOD<n>` levels do not pair part by part with the finest one and writes the finest level alone (#3242 by @houko)
- `kiln atlas -mode remap` maps a coarser LOD level with a material of its own, such as one `kiln lodgen -material-lod` wrote, onto that material's tile instead of the finest level's (#3242 by @houko)
- `kiln atlas` names the mesh of a coarser LOD level `<base>_LOD<n>`, as its input does, instead of giving every level the finest one's name (#3242 by @houko)
