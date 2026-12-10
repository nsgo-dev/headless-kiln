### Fixed

- Render on the CPU under `-device auto`, and fail `-device gpu`, on Windows machines with no GPU, where Direct3D 11 offered the Microsoft Basic Render Driver and compiling shaders took over a minute per render (#145 by @houko).
- Report MCP inline text under the path as the call spelled it on Windows, instead of with backslashes (#145 by @houko).
