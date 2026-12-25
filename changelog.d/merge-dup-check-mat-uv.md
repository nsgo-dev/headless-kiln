### Added

- `kiln check -budget` gains the `web`, `vr`, `nsgo` and `console` presets and, on a model, the game-readiness checks `preflight` ran (`asset-duplicate-materials`, `asset-unapplied-transform`, `asset-uv-bounds`, `asset-topology` and `asset-skin-weights`) with a `budgetScore` (#2862 by @houko)
- `kiln check` gains `-fix -o <fixed.glb>`, `-max-skin-joints`, `-max-file-mb`, `-max-vram-mb` and `-max-influences` (#2862 by @houko)
- `kiln matswap -library <preset>` applies one of `kiln matlib`'s 29 calibrated PBR presets to a model, with `-roughness-delta` and `-emissive-scale` (#2862 by @houko)
- `kiln animrename -node-map old=new` renames bones and nodes exactly (#2862 by @houko)
- `kiln vcolor` gains the `noise`, `checker` and `material-id` fields, `-axis`, `-scale`, `-contrast` and `-blend multiply|add` (#2862 by @houko)
- `kiln uvfix` copies, swaps and moves TEXCOORD_0 to TEXCOORD_3 with `-copy-uv a:b`, `-swap-uv=a:b` and `-move-uv a:b`, with `-only-missing` and `-match` (#2862 by @houko)
- `kiln export -o x.abc` reads a model file as well as a scene and takes `-space object|world` (#2862 by @houko)

### Changed

- `kiln check -budget mobile|desktop|hero` takes its limits from the platform budget table the other budget commands use, so mobile allows 15k triangles and 8 materials instead of 5k and 2, and counts bones per skin (#2862 by @houko)
- `kiln budgetfit` takes its limits file as `-budget-file`; `-budget` with a file fails naming it (#2862 by @houko)
- `kiln uvfix` swaps UV channels with `-swap-uv` and fills a second one with `-copy-uv 0:1`, as `kiln uv` does (#2862 by @houko)
- `kiln export` refuses a model file for formats other than `.abc` and `.geo.json`, naming `kiln convert`, instead of failing to read it as a scene (#2862 by @houko)

### Removed

- Remove `kiln preflight` and `kiln glbbudget` (merged into `check -budget`), `vtxcolor` and `meshvcolor` (into `vcolor`) and `meshuvcopy` (into `uvfix`); running one fails with the command and flags to use instead (#2862 by @houko)
- Remove `kiln clip rootmotion` (use `kiln rootmotion`), `pose rename` (use `animrename -node-map`, or `retargetmap -to unity` for its presets), applying a preset to a model with `matlib` (use `matswap -library`) and `meshcache export -o x.abc` (use `kiln export`); each fails naming its replacement (#2862 by @houko)
