### Added

- Add `kiln acoustics`, a level's acoustic data for game audio middleware: a simplified acoustic mesh with Steam Audio's three-band materials from each material's surface type, each room's volume, surface, mean absorption and Sabine or Eyring RT60, reverb zones and measured doorway portals, written for Steam Audio, Wwise Spatial Audio, Godot, Unity and Unreal with a debug model coloured by RT60 (#2417 by @houko).

### Fixed

- `kiln portal` finds the rooms of levels whose outer walls are single thin surfaces on the level's bounds, which exterior air used to leak through (#2417 by @houko).
