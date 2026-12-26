### Changed

- Run the commands that made an asset from flags alone as `kiln gen` generators: 150 themed sets and places as `kiln gen kit <kind>`, such as `kiln gen kit tavern` for `kiln tavern`, 24 models as `kiln gen mesh <kind>`, such as `kiln gen mesh weapon`, and 7 textures as `kiln gen tex <kind>`, such as `kiln gen tex skybox` (#3430 by @houko)
- Rename `kiln track` to `kiln gen mesh racetrack` and `kiln caustic` to `kiln gen tex causticloop`, since `gen mesh track` and `gen tex caustic` make other things (#3430 by @houko)
- Find the themed sets with `kiln gen -list kit` and `kiln gen -search "<words>"` (#3430 by @houko)

### Removed

- Remove the top-level names of those generators, which now exit 2 with the `kiln gen` command to run instead (#3430 by @houko)
