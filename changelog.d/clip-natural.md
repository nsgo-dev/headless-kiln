### Added

- `kiln clip idle,walk,run,attack hero.glb -equip sword.glb` rigs a model without a skeleton, puts the weapon in its hand by the handle with the fingers closed and makes every clip in one call (#3690 by @houko)
- `kiln clip creature -gait sway` and `idle` animate a body of any bone chains, such as an octopus, without a script (#3690 by @houko)
- The weapons of `kiln gen mesh` carry a `socket_grip` node where a hand holds them (#3690 by @houko)

### Changed

- Generated walks, runs, idles and guards hang the arms relaxed beside the body and its clothes in place of the pose the figure was modelled in, and carry a held weapon clear of the legs and the ground (#3690 by @houko)
- `kiln clip idle` stands on nearly straight legs, the free one a little softer, in place of bent knees (#3690 by @houko)
- `kiln clip guard` breathes, shifts its weight between the feet and lets the blade sway, so it serves as an armed idle (#3690 by @houko)
- A clip's loop flag is written into the file and shared by `-events-sidecar`, `clip events -engine` and `clip import-settings`, so an attack no longer loops (#3690 by @houko)
- `kiln sprite -loop` and `kiln frames -loop` take clips of any length, and a looping clip with root motion stays in the middle of its cells (#3690 by @houko)
- An unknown clip name gives a short error with the nearest names (#3690 by @houko)

### Fixed

- `kiln socket -attach` closes the fingers and thumb round what goes into the hand in every clip the model has; `-fingers keep` leaves them (#3690 by @houko)
- `kiln grip` lays a handle deeper in the palm, so the fingers wrap it instead of stopping at their first joint, and brings the thumb over its front (#3690 by @houko)
- No elbow bends backwards in an attack, a guard or a freestyle stroke, and the hands on a two-handed grip no longer spin round it from one frame to the next (#3690 by @houko)
- `kiln socket -attach` puts a handle through the middle of a hand without fingers in place of the wrist (#3690 by @houko)
- `kiln clip creature` and `quadruped` choose a default stride the legs reach in every gait (#3690 by @houko)
- `kiln grip` and `kiln socket -attach` hold a weapon without a `socket_grip` node by its handle rather than its origin (#3690 by @houko)
- `kiln clip depenetrate` keeps a weapon in the hand out of the body and the legs (#3690 by @houko)
