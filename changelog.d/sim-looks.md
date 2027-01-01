### Added

- Let a model's clip (`kiln liquidsim -clip`) or a cutscene (`-anim`) move the obstacles of a liquid, which push it (#3596 by @houko)
- Add `kiln smokesim -solver nsgo`, the gas solver NSGo Game runs live and the default until now (#3596 by @houko)

### Changed

- Simulate smoke and fire in `kiln smokesim` with a solver that keeps small eddies, so smoke billows and flames lick instead of rising as one smooth column (#3596 by @houko)
- Pick the steps a frame of `kiln smokesim` from the speed of the gas unless `-substeps` is given (#3596 by @houko)
- Surface liquids in `kiln liquidsim` without the bumps of their particles, in half the time (#3596 by @houko)
- Play the actions of a `.blend` file in `kiln liquidsim`, so its effectors move (#3596 by @houko)
- Restrict `kiln smokesim -device gpu` to `-solver nsgo` (#3596 by @houko)

### Fixed

- Keep liquid that an obstacle squeezes from flying apart in `kiln liquidsim` (#3596 by @houko)
