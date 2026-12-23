### Added

- `kiln clothsim -device gpu|auto` runs windless cloth on NSGo Game's `gpuxpbd` compute solver, about 7-10x faster on a 256x256 sheet on an Apple GPU, with `cpu` still the default and the bit-exact reference; wind, `-collide`, pressure, self collision, tearing and `-body` keep the CPU solver, which `auto` reports as `deviceFallback` (#3114 by @houko)
