### Added

- Draw a `.blend` curve's custom bevel profile, sampled from its control points as Blender samples it, in place of a round bevel (#3270 by @houko)

### Fixed

- Bevel open NURBS curves of order 4 and above without Endpoint along their first and last control legs, as Blender does (#3270 by @houko)
- Cap the ends of a `.blend` curve beveled by a half or quarter profile when Fill Caps is on, as Blender does (#3270 by @houko)
