### Changed

- Merge `kiln tree` with `kiln gen mesh tree`: `-build cards` makes the leaf-card oak, pine, birch, dead tree and bush of the former and `-build solid` the low-poly pine, oak, palm, birch and deadwood of the latter, whose `-species` is `-style` (#3445 by @houko)
- Merge `kiln rock` with `kiln gen mesh rock`, whose variant is `-type`: the fractured rocks of the former keep their names, and the boulder, cliff and crystal of the latter are `smooth-boulder`, `layered-cliff` and `crystal-cluster`; `-color` is `-base-color`, `-detail` is `-subdiv` and `-roughness` is `-roughness-geo` (#3445 by @houko)
- Merge `kiln fence` with `kiln gen mesh fence`: its styles follow `-points`, `-rect` or `-circle`, and `picket`, `iron`, `rail`, `stone` and `barrier` make a straight run (#3445 by @houko)
- Merge `kiln sign` with `kiln gen mesh sign`, whose variant is `-type`: the signs that show `-text` keep their names, and the blank `roadsign`, `tavern` and `noticeboard` are `blank-road-sign`, `blank-tavern-sign` and `blank-notice-board` (#3445 by @houko)
- Merge `kiln turret` with `kiln gen mesh turret`, whose variant is `-type` and whose aim is `-yaw` and `-elev` for the articulated and the one-piece turrets alike (#3445 by @houko)
- Merge `kiln train` with `kiln gen mesh train`, whose variant is `-type`: the one-piece `boxcar` is `steel-boxcar` and `tram` is `streetcar` (#3445 by @houko)
- Make `kiln gen mesh tree`, `rock`, `sign`, `turret` and `train` without a type build what the former top-level commands built; the former defaults are `tree -build solid -style pine`, `rock -type smooth-boulder`, `sign -type waypost`, `turret -type sentry` and `train -type steam` (#3445 by @houko)

### Removed

- Remove `kiln tree`, `kiln rock`, `kiln fence`, `kiln sign`, `kiln turret` and `kiln train`, which exit 2 with the `kiln gen mesh` command to run instead (#3445 by @houko)
