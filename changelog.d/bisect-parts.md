### Fixed

- `kiln bisect` cuts models of several parts, such as one with a material per part: a part wholly on the side cut away is left out instead of failing the command, and `-fill` closes a cut whose outline runs along several parts (#3544 by @houko)
- `kiln bisect` closes a hollow lined with another material with a ring rather than a lid over the hollow, and a cut in the plane where two solids touch gives each face to the half its solid is in (#3544 by @houko)
- `kiln mirror -bisect` leaves out a part wholly on the side it drops instead of failing, and says so when nothing is left (#3544 by @houko)
