### Added

- `kiln sculpt` keeps the names of each solid's group and primitives in the .glb, and `kiln rig` reads them to tell a belt from a boot (#3728 by @houko)
- `kiln rigcheck` fails solids that leave the body they lie on (`piece_leaves_body`) or crumple (`piece_crumples`) in a walk, run or wave (#3728 by @houko)

### Changed

- `kiln rig` keeps clothes and gear of separate solids together without landmarks or bindings: hands, boots, hats, bags and armour plates each turn with one bone, belts and straps follow the cloth under them, a pack hangs from the chest, and a short tunic's hem stays off the legs (#3728 by @houko)
- `kiln clip` walks and runs of figures with short legs in tall boots take longer, slower steps (#3728 by @houko)

### Fixed

- `kiln rig` no longer takes a clothed figure for a jointed toy when half its elbows and knees are cut (#3728 by @houko)
- `kiln rig` keeps the heels, soles and hocks of robots and mannequins on their legs (#3728 by @houko)
- `kiln rig` finds the arms under a cape, a stack of skirts or beside a staff (#3728 by @houko)
- `kiln rig` finds the shoulders of stout clothed figures where the arms go in, not down where they part from the barrel of the trunk (#3728 by @houko)
- `kiln rig` ends the arm's weight at the armpit, so a raised arm no longer drags up the waist or a belt painted on it (#3728 by @houko)
- `kiln rigcheck` measures stretch with arms and legs turned through their whole range, and no longer takes an arm or a leg for a bone the trunk goes on through (#3728 by @houko)
- `kiln clip attack` keeps the boot of the back foot by its leg on figures whose feet are long for their legs (#3728 by @houko)
