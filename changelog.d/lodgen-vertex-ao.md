### Added

- `kiln lodgen -vertex-ao` bakes vertex AO once on LOD0 and transfers it to every coarser level by closest point (or, with `-ao-source self`, bakes each level against LOD0 as the occluder), so the shading does not pop at LOD switches; it multiplies into COLOR_0 or writes a named attribute such as `_AO`, and `-json` reports each level's AO mean (#2303 by @houko).
