### Fixed

- `kiln rig` no longer takes a limb of a figure built of separate shells, such as a `kiln gen mesh mannequin`, for a prop held in the hand beside it: the legs and knees stay on the leg bones instead of being bound to the hands, and the fit keeps the knees and ankles where they are, so `kiln clip walk` on such a rig gets the real leg length (#2827 by @houko).
