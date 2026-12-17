### Fixed

- Keep LOD chains through `kiln glbopt -max-verts` and `-max-joints`, which now split every level within the limit and make each joint palette a chain of its own, and keep the `_LOD<n>` chains of `.gltf` and scene inputs, which `kiln glbopt` dropped (#2282 by @houko).
