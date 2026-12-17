### Added

- Write FBX smoothing derived from split normals so Unreal imports without the missing-smoothing warning: `-fbx-smoothing face` (default, per-polygon smoothing groups), `edge` (per-edge flags, as Blender) or `off` on every command that writes an `.fbx` (#2284 by @houko).
