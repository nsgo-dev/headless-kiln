### Fixed

- Leave out the walls `kiln mesh -solidify`, the `solidify` step of `kiln stack` and `kiln maskextract -thickness` built inside a model where two materials meet (#3689 by @houko)
- Make one strut in `kiln wire`, not two on top of each other, of an edge where two materials meet (#3689 by @houko)
- Say so when `kiln wire -boundary-only` gets a closed model, and leave out the closed objects of a model that has open ones (#3689 by @houko)
