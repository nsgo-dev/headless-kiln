### Changed

- Decimate textured, painted and multi-material models in `kiln meshdecimate` with the simplifier of `kiln mesh`, so painted faces keep their shape and the target is reached (#3657 by @houko)
- Give `kiln atlas -mode rebake` and `kiln bakemaps` UV charts that fill the atlas, sized by surface and by how fine the source's textures are (#3657 by @houko)

### Fixed

- Keep painted faces sharp in `kiln budgetfit`, which now bakes a fresh atlas instead of shrinking every material into an equal tile, and shrinks normal and roughness maps before colour maps (#3657 by @houko)
- Keep vertices welded in `kiln atlas -mode rebake`, which gave every triangle its own (#3657 by @houko)
- Keep the borders between materials closed in `kiln mesh -smooth`, `kiln smooth`, `kiln mesh -target-tris` and `kiln budgetfit` (#3657 by @houko)
- Keep textures in place when `kiln mesh -smooth` and `kiln smooth` smooth a textured model (#3657 by @houko)
- Colour the holes `kiln cap` and `kiln meshclean -fill-holes` fill from the surface around them instead of stray parts of the texture (#3657 by @houko)
- Let `kiln bakemaps -unwrap-uv` replace the UVs of a `-low` mesh that has textures, and stop advising the flag when it was given (#3657 by @houko)
- Keep the colours of parts that lie close together apart in `kiln bakemaps` (#3657 by @houko)
- Keep eyes and other painted details whole where UV seams meet in them when `kiln mesh -target-tris`, `kiln lodgen` or `kiln budgetfit` reduces the triangles (#3657 by @houko)
- Close torn poles, whose corners lie apart on one line, in `kiln meshclean -all` and `kiln cap`, and say why edges stay open and which flag closes them (#3657 by @houko)
