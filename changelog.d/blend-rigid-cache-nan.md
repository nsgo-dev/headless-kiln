### Fixed

- `kiln convert` and the other commands that read a `.blend` file no longer fail on a rigid body cache held in the file whose simulation blew up into NaN positions, holding each body at its last finite cached pose from there and reporting it (#3206 by @houko)
