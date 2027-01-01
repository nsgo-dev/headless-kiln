### Added

- Name the material `kiln bevel` gives its new faces where two materials meet with `-material` (#3688 by @houko)

### Fixed

- Round the edges between two materials with `kiln bevel`, which left them sharp and the model open there (#3688 by @houko)
- Leave out the walls `kiln solidify` and `kiln bevel -thickness` built inside a model where two materials meet (#3688 by @houko)
- Run the loops of `kiln loopcut -near` and `-offset-sharp` on from one material to the next without leaving cracks (#3688 by @houko)
- Say so when `kiln solidify -only-rim` gets a closed model, and leave out a material that reaches no opening (#3688 by @houko)
- Keep hard edges hard in `kiln solidify` and `kiln maskextract -thickness`, which shaded flat faces with gradients (#3688 by @houko)
