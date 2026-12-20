### Added

- Add `kiln daylight -format nsgo`, which writes the sun, sky ambient and exposure curves as an NSGo Game `daynight.v1` gradient whose stops gather at sunrise and sunset and hold NSGo Game's interpolation within 1 degree of sun direction, 0.01 per colour channel and 1% of peak intensity, reported under `gradient` in `-json`. (#2589 by @houko)
