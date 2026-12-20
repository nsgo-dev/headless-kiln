### Added

- Add `kiln audiopack -buses`, which writes the `audio` section of an NSGo Game `game.yaml` from the packed clips: a music, effects, voice, ambience or UI bus per group found in folder or file names, volumes that set the groups at fixed levels from their measured loudness, music and ambience ducked under voice, the `bus` of each clip's `.sound.yaml`, and with `-acoustics` an effects reverb fitted to a room's RT60, checked by `audio-bus-unassigned`, `audio-bus-spread`, `audio-bus-no-duck` and `audio-bus-effect-range`. (#2601 by @houko)
