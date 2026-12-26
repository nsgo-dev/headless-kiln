### Removed

- Remove `kiln meshsubdiv`, `meshremesh`, `meshsolidify`, `meshscrew`, `mesharray`, `meshbevel`, `meshwireframe`, `truss`, `meshcap`, `meshcrease` and `csg`, merged into `kiln subdiv`, `remesh`, `solidify`, `screw`, `array`, `bevel`, `wire`, `cap`, `edgesplit` and `boolean`, which now fail with the command and flags to use instead (#2775 by @houko)

### Added

- Add `-pin-boundaries` and `-recalc-normals` to `kiln subdiv` (#2775 by @houko)
- Add `-mode isotropic` to `kiln remesh` for an even, edge-length-driven remesh that keeps open borders (#2775 by @houko)
- Add the `vase`, `goblet`, `wine-bottle`, `column`, `spring`, `bolt-thread` and `ribbed-nozzle` presets, `-scale` and reversed sweeps with a negative `-angle` to `kiln gen mesh screw` (#2775 by @houko)
- Add `-flat-normals` to `kiln bevel` (#2775 by @houko)
- Add `-boundary-only` and `-joint-scale` to `kiln wire` (#2775 by @houko)
- Add `-flip` to `kiln cap` (#2775 by @houko)
- Add `-weight` and `-weld-uv-seams` to `kiln edgesplit` (#2775 by @houko)
- Accept `-op subtract` in `kiln boolean` as another name for `difference` (#2775 by @houko)
