### Added

- `kiln clip events -export unity|unreal|godot` and `kiln export -events-sidecar` write clip events, with `kiln rootmotion -curve` curves as float curves, as a Unity ModelImporter `clipAnimations` fragment, an Unreal notify JSON with the editor script that applies it, or a Godot AnimationLibrary (#PRNUM by @houko).

### Fixed

- `kiln export` keeps the clip events of a scene model's clips in the `.glb` it writes (#PRNUM by @houko).
