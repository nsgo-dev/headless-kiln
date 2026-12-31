### Added

- `kiln rig -fingers` fits finger bones to a humanoid's hands, 15 a hand, a mitten or a fist included, for `kiln grip` and hand clips (#3604 by @houko)
- `kiln rig -template quadruped` gives wings bones of their own on the chest instead of binding them to the front shoulders (#3604 by @houko)

### Changed

- `kiln rig` gives a skirt, dress, coat or robe that covers the thighs its spring chains without being asked, and `-chains none` leaves them out (#3604 by @houko)
- `kiln rig` poses a figure as far as a walk, a run and a wave go and smooths the weights wherever a triangle would stretch (#3604 by @houko)
- `kiln rig` refuses a model far too big or small for a character or a humanoid lying down, and prints the command that puts it right (#3604 by @houko)
- `skin-weight-bleed` is reported only where turning the joints stretches triangles to more than twice their length (#3604 by @houko)

### Fixed

- `kiln rig` binds hands hanging near the hips or a skirt to the arms alone, and a belt or pouch beside the elbow to the body (#3604 by @houko)
- `kiln rig` turns the whole head of a big-headed figure, jaw, mouth, beard and loose locks included, about the top of the neck (#3604 by @houko)
- `kiln rig` puts the shoulders, elbows and wrists of stout and thickly dressed figures on the arms' own axes and at the ends of their sleeves (#3604 by @houko)
- `kiln rig` gives vertices at one place the same weights, so seams no longer crack open (#3604 by @houko)
- `kiln rig` no longer reports landmarks given with `-landmark` as estimated (#3604 by @houko)
- `kiln skinbind` and `kiln pose apply -bake-rest` keep the rig's spring chains (#3604 by @houko)
- `kiln clip import-settings` and retargeting no longer take the ends of a skirt's spring chains for toes (#3604 by @houko)
