### Added

- `kiln import` stages a `.blend` file's holdouts, shadow catchers and objects hidden from camera, diffuse, glossy, transmission or shadow rays as `holdout`, `shadowCatcher`, `rayVisibility` and `castShadow: off` on an object per root node, and reports motion blur, Freestyle, the compositor, video sequencer strips, Indirect Only collections and lights' ray visibility under `dropped` (#3251 by @houko)
