### Added

- Write engine import settings for a model's clips with `kiln clip import-settings -engine unity,unreal,godot,nsgo` or `kiln export -import-sidecar`: each clip's loop and root motion from Kiln's own analysis, and for a humanoid a Unity avatar (#2323 by @houko).

### Fixed

- Let `kiln rootmotion -mode curve` report a walk whose travel `-mode extract` moved onto a ground root bone as a cyclic loop (#2323 by @houko).
