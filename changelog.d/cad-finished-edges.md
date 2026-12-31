### Added

- Finish the edges of a whole CAD model with one line, `edges: true`, which bevels every real edge by a share of its part's size and never fails a build (#3580 by @houko)
- Hint in `kiln check` when most of a model's hard edges have no bevel, `edges-sharp` (#3580 by @houko)

### Changed

- Give the CAD `gear` rounded roots, smooth flanks and chamfered faces and bore by default, set with `rootFillet`, `flankSegments` and `chamfer` (#3580 by @houko)
- Give the bore of a CAD `gear` 48 `boreSegments` by default instead of 24 (#3580 by @houko)
