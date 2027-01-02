### Added

- `kiln smokesim -detail` tears flames into licks and smoke into wisps finer than the grid, by default at 1, with eddies that ride on the gas (#3915 by @houko)

### Changed

- `-turbulence` of `kiln smokesim` stirs the gas along its whole length with eddies of several sizes instead of swinging the jet from its source (#3915 by @houko)
- Flames of `kiln smokesim` run from deep orange to near white, show their folds and hide what is behind them, with either `-solver` (#3915 by @houko)
- A turbulent fire of `kiln smokesim` stands as one body of thin rising licks on a round, uneven bed of fuel, near white at the foot, and narrows to orange tongues (#3915 by @houko)

### Fixed

- The old flames redden and burn out where a `-loop` of `kiln smokesim` starts again, instead of fading to a grey veil (#3915 by @houko)
