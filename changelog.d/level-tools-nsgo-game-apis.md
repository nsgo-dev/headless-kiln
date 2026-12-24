### Added

- Add `-track` to `kiln raceline`, which writes the racing line's checkpoints and waypoints as an NSGo Game vehicle3d track a game loads with `vehicle3d.ParseTrack` (#3228 by @houko)
- `kiln footprint` writes each door's front cell as an NSGo Game placement entrance that requires the `-door-tag` tag, so a building only places with a road at its door (#3228 by @houko)

### Changed

- `kiln voxelize -o world.voxel.yaml` colours each block with its palette colour and lists the material files in the world, so NSGo Game tints the chunk meshes and loads the materials itself; the materials are white with the block's emission (#3228 by @houko)
- `kiln plan -fulfil` counts each item's attempts in the plan, gives up on an item once its attempts pass `maxRetries`, skips a batch that is not approved, keeps the plan's comments and layout, and rejects shell syntax in a generator line (#3228 by @houko)
- `kiln spawnwaves` gives tower-defense and arena waves one endless curve that cycles over every entrance at the full rate, as NSGo Game's spawner picks among several spawn points (#3228 by @houko)
- 2D virtual cameras name their confiner zone, which NSGo Game reads into the camera's bounds (#3228 by @houko)
- `export -level nsgo -partition` sizes each model object by its geometry, as game release does, so the reported cells are the ones the game streams (#3228 by @houko)
- Mini game size limits and the release resource filter follow NSGo's and NSGo Game's own (#3228 by @houko)
