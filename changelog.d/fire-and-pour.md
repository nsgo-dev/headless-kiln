### Added

- Add a campfire and a tumbler being filled to the skill, as files agents copy for fire, smoke and water (#3848 by @houko)

### Changed

- Draw the fire of `smokesim` as flames that outshine their smoke, from pale yellow to deep orange, on dark and light backgrounds alike (#3848 by @houko)
- Start the sheet of `smokesim -loop` two seconds in, so that it loops steady gas and not its start (#3848 by @houko)
- Keep the glass of an obstacle as it is in the `.glb` of `liquidsim -scene` (#3848 by @houko)
- Give path-traced pictures with glass or water 16 bounces unless told otherwise, so that a full glass is clear and not black (#3848 by @houko)

### Fixed

- Keep wide and fast fires of `smokesim` burning in an open domain, whose draught blew them out (#3848 by @houko)
