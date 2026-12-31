### Added

- `kiln clip attack` takes `-style` (slash, horizontal, backhand, overhead, thrust, combo) and `-weapon`, finds the weapon the hand holds, and reports the lunge, reach, elbow, tip speed and the blade's gaps (#3579 by @houko)
- `kiln clip guard` loops the fighting stance attacks start from and return to (#3579 by @houko)
- `kiln clip -sheet` renders a generated clip's moments as a labelled sheet from three sides (#3579 by @houko)
- `kiln clip run` reports the knee at push-off and warns with `run-bent-legs` when a run never straightens a leg (#3579 by @houko)
- `kiln clip attack` and `guard` warn with `weapon-clips` when the weapon passes into the body or the ground (#3579 by @houko)

### Changed

- `kiln clip` walks, runs and idles stand tall: hip height follows the legs' reach, a run pushes off a straight leg into its flight with the heels kicking up, and a walk's knees straighten (#3579 by @houko)
- `kiln clip` attacks step into a lunge, extend the arm at the hit, lead with the edge and keep the blade off the body and the ground (#3579 by @houko)
- `kiln socket -attach` holds a flat blade without a `socket_grip` node edge toward the knuckles instead of flat (#3579 by @houko)
- `kiln clip` turns a skirt's chains as far as the thighs, knees and shins need to stay inside it, and `walk` and `run` take shorter steps in a robe closed below the knees (#3604 by @houko)

### Fixed

- `kiln clip physics` lowers the hips where a balance shift would drag nearly straight planted legs along (#3579 by @houko)
