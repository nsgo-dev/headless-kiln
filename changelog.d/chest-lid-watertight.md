### Changed

- `kiln gen mesh chest` makes every style watertight as a whole, open or closed, hollow or solid, so it passes `kiln check -require-whole-watertight`: straps, rivets, plates, coins, goblets and crystals are closed on their hidden sides too, and the lid overhangs the base by a hair, where the two rims used to share their edges (#3534 by @houko)

### Fixed

- Fix `kiln gen mesh chest`'s lids seen from inside: the end caps of the arched lids and the recess of the `coffer`, `footlocker` and `scifi` lids faced the wrong way (#3534 by @houko)
- Fix the open edges between the end caps and the rim of the arched lids of `kiln gen mesh chest`, `kiln gen mesh prop -type chest` and `kiln gen mesh pickup -type treasure-chest` (#3534 by @houko)
- Fix the recess of the `coffer` and `scifi` lids of `kiln gen mesh chest` coming out through the lid's slopes (#3534 by @houko)
