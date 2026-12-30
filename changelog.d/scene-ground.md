### Added

- `kiln gen kit ground` makes the ground of a scene in one command: an uneven meadow, forest floor, autumn wood, desert or snow with a worn path and a clearing, one painted texture that never repeats, and strewn tufts, stones, flowers and leaves, under a cut or a soft edge (#3582 by @houko)
- `kiln gen kit ground -prop file@x,z` stands models on that ground, levelled and kept clear under each, and `-at x,z` reports its height (#3582 by @houko)
- `kiln texture -auto` takes `-only`, `-skip`, `-as material=surface` and `-strength`, and a skipped material's mesh and material stay as they are (#3582 by @houko)
- `kiln gen mesh rock -radius` sizes every type of rock (#3582 by @houko)

### Changed

- `kiln texture -auto` tells polished, brushed, cast and worn metal apart by name and roughness, leaves polished metal smooth, draws moss and soil as surfaces of their own instead of cracked stone, and shades lighter bevels and darker joints from the model's own shape (#3582 by @houko)
- `kiln gen mesh tent -style a-frame` pitches a complete tent: a ground sheet, tied-back door flaps, a closed back wall, a sagging ridge, seams, and pegs along the hem and at the guy lines (#3582 by @houko)
