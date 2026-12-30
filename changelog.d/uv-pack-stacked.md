### Fixed

- Packed UV islands that share UVs but no mesh edge apart with `kiln uv -pack` instead of leaving them stacked (#3575 by @houko)
- Warned with `uv-overlap` when triangles of an island still overlap after `kiln uv -pack` or `-udim` (#3575 by @houko)
- Kept the coverage of a layout `kiln uv -pack` packs again by no longer scaling up slivers hundreds of times (#3575 by @houko)
