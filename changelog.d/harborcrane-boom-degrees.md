### Changed

- `gen mesh harborcrane -boom-angle` is the jib's elevation in degrees on the jib (25..65), wooden (18..46) and derrick (20..64) presets, defaulting to 45, 32 and 42 as before, and the trolley travel it set on gantry, rtg and scifi is `-trolley` 0..1, as on `gantrycrane`; an old `-boom-angle` factor now fails, on the luffing presets as out of range (the old `-boom-angle f` is `-boom-angle lo+f*(hi-lo)`) and on the trolley presets with a pointer to `-trolley f` (#3137 by @houko)
