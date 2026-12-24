### Added

- Add Ogg Vorbis and surround input to `kiln audiopack`: inputs with more than two channels fold down to stereo, or mono with `-mono`, through NSGo Game's ITU-R BS.775 downmix (#3220 by @houko)
- Add the `.soundblend.yaml` NSGo Game sound blend that `kiln enginesound` writes beside its manifest (#3220 by @houko)
- Add `-chart` to `kiln audiobake -beatmap`: write the onsets as an NSGo Game rhythm chart (#3220 by @houko)
- Add `.yarn` dialogue input to `kiln babble`: voice every spoken line of the script through all its branches, speakers from the script (#3220 by @houko)
- Add `-engine nsgo` to `kiln warpwin`: write each warp window as a ranged `motion_warp` event in an NSGo Game events sidecar (#3220 by @houko)

### Changed

- Change `kiln rumble -format nsgo` to write NSGo Game's `.rumble.yaml` rumble pattern format instead of `.rumble.json` (#3220 by @houko)
- Change `kiln acoustics -format nsgo` to route listeners outside every room through the scene's `soundZoneDefaultBus` instead of an `acoustics_outdoors` zone (#3220 by @houko)
- Change the voice limit `kiln sfx -cue` writes to cap the whole sound, all variants together, as NSGo Game applies it (#3220 by @houko)
- Change `kiln music -adaptive` to list its stingers in the music piece for `InteractiveMusic.Stinger` (#3220 by @houko)
- Change `kiln fcurve -engine nsgo` to write per-side and counted cycles as NSGo Game `extrapolateBefore`, `extrapolateAfter`, `cyclesBefore` and `cyclesAfter` instead of baking them (#3220 by @houko)
- Change `kiln animgraph -format nsgo` to write `idle_alt` as a base state entered with NSGo Game's `exitTime` instead of leaving it out (#3220 by @houko)
- Change `kiln flashcheck` to run NSGo Game's photosensitivity analyser, so it agrees with `gametest.Photosensitivity` and `game check flashes`, and to read PNG and GIF frames as it analyses them instead of holding them all in memory (#3220 by @houko)

### Fixed

- Fix 16-bit WAVs from `kiln audiopack` and `kiln music` that were 1 LSB too loud on samples above half scale, by using the 32768 scale NSGo Game decodes with (#3220 by @houko)
- Fix 24-bit WAVs from `kiln sfx` that used a scale of 8388607 instead of the 8388608 NSGo Game decodes with, so samples move by up to 1 LSB (#3220 by @houko)
