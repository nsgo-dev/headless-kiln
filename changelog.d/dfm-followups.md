### Fixed

- Name the process limit and the flag that overrides it, or the flag that set it, in `-print` wall, clearance, overhang, bridge, hole, pin and build volume diagnostics (#97 by @houko).
- Run `kiln check` from the MCP `check` tool on CAD, sculpt, assembly and imported models, so `-print`, `-min-wall` and `-min-clearance` apply to them (#97 by @houko).
- Frame millimetre-scale parts as closely as metre-scale ones in auto-framed previews, views, turntables, imports and `kiln-preview`, with a near plane that scales with the camera distance (#97 by @houko).
