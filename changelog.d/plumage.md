### Added

- `shape: wing`, `fan`, `plume` and `plumage` in a sculpt file lay layered feathers, or metal plates, as a wing that folds, a tail, a crest and a cover over a body (#3736 by @houko)
- A bird recipe, `kiln skill creature/jay.sculpt.yaml`, stands on a branch with folded wings, scaled legs and claws, or flies with them spread, from one file (#3736 by @houko)

### Fixed

- `kiln rig` gives each feather of a winged body wholly to one bone, so a beating wing no longer bends its feathers (#3736 by @houko)
- `kiln rig -template bird` no longer takes a tail that hangs to the ground for a leg, finds the head of a bird with no neck to speak of, and keeps hind toes on the foot (#3736 by @houko)
