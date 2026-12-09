### Added

- `kiln render`, `views` and `turntable` take a `*.cad.yaml`, `*.sculpt.yaml`, `*.assembly.yaml`, `.glb`, `.gltf`, `.obj` or `.stl` directly, under studio lights and a 3/4 camera, and so does the MCP `render` tool (#121 by @houko).
- `kiln check -budget`, `-max-tris`, `-max-materials`, `-max-bones`, `-require-uv`, `-require-watertight` and `-require-grounded` run on model files, measuring a built model as the `.glb` its build command writes (#121 by @houko).
