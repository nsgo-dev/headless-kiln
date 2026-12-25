### Changed

- `kiln remesh` and `kiln meshsculpt` take `-max-tris` instead of `-max-triangles`, `kiln garment` and `kiln decals` `-tex-size` instead of `-texture-size`, `kiln gen mesh terrain` `-segments` and `-frequency` instead of `-segs` and `-freq`, `kiln texwarp` `-frequency` instead of `-freq` and `kiln gen tex grid` `-subdiv` instead of `-subdivisions`, the names the other commands give these flags (#2984 by @houko)
- A flag kiln renamed before its first release, such as `-out` for `-o`, `-columns` for `-cols` or `-tol` for `-tolerance`, now fails on a command that has its new name with a pointer to it, such as `-columns is now -cols` (#2984 by @houko)
