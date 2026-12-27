### Added

- Add `kiln socket -attach model.glb:node`, which hangs a weapon, shield, hat or other model from a bone or beside a socket of a rigged character, a hand holding it by its `socket_grip` node, and leaves the character's skins, clips, morph targets, LODs and extras as they are (#3521 by @houko)

### Changed

- `kiln help -search` finds `kiln socket` for giving a character a weapon, and the help of `kiln kitbash`, `merge` and `grip` and the warnings of `kitbash` and `merge` that they drop clips point to it (#3521 by @houko)

### Fixed

- `kiln grip -prop` keeps the size of a prop whose `socket_grip` node lies under a scaled node, such as a model in centimetres (#3521 by @houko)
