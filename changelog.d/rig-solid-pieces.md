### Added

- `kiln rig -rigid auto|on|off` chooses whether separate solid pieces move rigidly, and `-bind piece=Bone` gives a piece to a bone; an assembly's `autoRig` takes `rigid` (#3578 by @houko)
- `kiln rigcheck` bends every joint, reports each piece's bones and stretch, and fails solid pieces that bend and limbs that drag another along (#3578 by @houko)

### Changed

- `kiln rig` binds each solid piece of a mannequin, robot or toy to one bone and puts the joints at its joint balls, instead of bending the pieces like skin (#3578 by @houko)

### Fixed

- `kiln rig` fits figures of blocks, thin rods and flat-hanging arms that it refused or put joints beside (#3578 by @houko)
- `kiln sculpt` keeps one leg's skin off the other's bones where a skin blend or a mirrored cut reaches across the gap (#3578 by @houko)
