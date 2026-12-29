### Added

- `kiln version`, also as `kiln --version`, prints the version and revision kiln was built from, the NSGo Game version it links and the platform; release archives and the MCP server give the release's number (#3559 by @houko)
- `kiln spec cardset` and `kiln schema cardset` describe the NSGo Game card set `kiln cardface` draws, and its unknown key errors list the keys it takes (#3559 by @houko)
- `kiln uikit` skins have a `fill_danger` bar part and a `danger_bar` theme variation, which the health bar of `kiln uiscreens` uses (#3559 by @houko)
- Render jobs of `kiln batch` fill in `{name}` and `{i}` in their `o`, and two jobs that would write one file are refused before the batch starts (#3559 by @houko)

### Changed

- `kiln pipeline build` shows the warnings of a step that succeeded under its line and as the step's `warnings` with `-json`, also in later builds that skip it (#3559 by @houko)

### Fixed

- Every command that writes a file through a temporary one gives it the permissions of a new file instead of making it readable by its owner only (#3559 by @houko)
- `kiln patrol`, `kiln vcams` and the floor `kiln spawns -preview` draws leave out the tops of walls and furniture that no step or slope leads up to, as `kiln minimap` does (#3559 by @houko)
- `kiln minimap` and `kiln heatmap` keep the ground around pools and trenches less than 1.8 m deep walkable, as in `kiln gen kit arena -type lava-pit` (#3559 by @houko)
- `kiln texsheet`, `texatlas`, `spriteframes`, `flashcheck`, `pixellint` and `storeshots` read the frames of a `kiln frames` or `turntable` folder without the contact sheet and passes beside them (#3559 by @houko)
- The bars of a `kiln uikit` preview and a `kiln uiscreens` HUD are tall enough to keep their frame around the fill (#3559 by @houko)
- The scenes `kiln spawns` and `kiln vcams` write for a level model have a camera and a light, so `kiln check` passes them, and `kiln navmesh -engine nsgo` says that its scene holds only the navigation mesh (#3559 by @houko)
- `kiln batch` reports the passes of a render job that writes no picture of its own, rather than a file that does not exist (#3559 by @houko)
- The MCP tools `build` and `render` name the files they write for inline text without a `dir` by absolute path, so the next call can open them (#3559 by @houko)
- Commands that read a scene or a model say which command builds a CAD, sculpt or assembly file given to them, instead of calling its keys unknown (#3559 by @houko)
- `kiln help -search` finds `cad` for bolts, screws and threads and `render` for depth maps and passes, in English and Chinese (#3559 by @houko)
- The error for an unknown command suggests others only when their name or everyday words hold it, and answers `build` with `kiln cad`, `kiln sculpt` and `kiln assemble` (#3559 by @houko)
