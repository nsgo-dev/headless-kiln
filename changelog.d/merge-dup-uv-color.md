### Removed

- Remove `kiln uvxform`, `meshuvtransform`, `meshuvproject`, `meshlightmap`, `meshmatassign`, `vcol`, `vtxbake`, `meshcolorbake`, `normalxfer` and `meshdecal`, merged into `kiln uvfix`, `triplanar`, `lightmapuv`, `matswap`, `vcolor`, `transfer` and `decal`, which now fail with the command and flags to use instead (#2778 by @houko)

### Added

- Add `-material` and `-keep-aspect` to `kiln uvfix` (#2778 by @houko)
- Add `-keep-aspect`, `-local` and `-outward` to `kiln triplanar` (#2778 by @houko)
- Add `-channel` to `kiln lightmapuv` to write lightmap UVs into TEXCOORD_0, and report the texel density (#2778 by @houko)
- Add `-create`, `-rename`, `-alpha-cutoff` and `#RRGGBBAA` colours to `kiln matswap` (#2778 by @houko)
- Add the `radial` and `ao-height` fields, `-gamma`, `-ramp` and `-mix` to `kiln vcolor` (#2778 by @houko)
- Add `-from-radial`, `-from-hemisphere`, `-center`, `-up-bias` and `-mapping nearest` for normals to `kiln transfer` (#2778 by @houko)
- Add `-max-angle` to `kiln decal` (#2778 by @houko)

### Fixed

- `kiln uvfix` now transforms a part's levels of detail along with it (#2778 by @houko)
