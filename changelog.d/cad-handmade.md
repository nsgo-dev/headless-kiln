### Added

- Add `handmade` to CAD files, which makes the copies of a part unlike each other and the model a little out of true (#3847 by @houko)
- Add `folds` and `hem` to CAD parts, which let a thin sheet fall as cloth and turn or trim its border (#3847 by @houko)

### Changed

- Set the seams of planked wood out from the middle of each piece in `texture -auto` and `review`, so that no sliver of a board is left at an edge; planked textures change (#3847 by @houko)

### Fixed

- Put the nails and pegs of a CAD file in the middle of the planks they hold and never on a seam, and give brass nails round heads (#3847 by @houko)
- Lay a `cover` of scales over the whole of a bellied `revolve` and not only the cap on top (#3847 by @houko)
- Run bark the whole way up a trunk that is a little crooked in `texture -auto` and `review`, where it was squeezed into a patchy net (#3847 by @houko)
