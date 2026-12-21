### Added

- Add `-caustics` and `-transmissive-shadows` to `kiln render` and `kiln frames` with `-renderer pathtrace`: glass casts shadows tinted by its colour, and `-caustics` traces photons from point, spot and directional lights through glass and smooth mirrors to focus caustics on diffuse surfaces, the same on every run for one `-seed` (#2770 by @houko)
- Add `-subsurface-walk` and `-subsurface-anisotropy` to `kiln render` and `kiln frames` with `-renderer pathtrace`, which trace subsurface scattering as a random walk inside closed meshes so back light passes through ears, leaves and wax (#2770 by @houko)

### Changed

- `kiln texies -scene` no longer rolls the spot cookie (`spotRoll` is 0), as NSGo Game now turns a projector with the light's own frame, so turning the light turns its cookie without rerunning `texies` (#2770 by @houko)

### Fixed

- `kiln navmesh -engine nsgo` lists one area per polygon in `<stem>.navmesh.areas.json`, as NSGo Game's `Mesh.NavMesh` now builds one polygon per file polygon rather than per triangle (#2770 by @houko)
