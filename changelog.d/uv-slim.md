### Added

- `kiln uv -project slim` unwraps in few charts with little stretch and no turned triangle or overlap, cutting a chart further only where it would stretch past `-max-stretch` or lie over itself (#3593 by @houko)

### Changed

- `kiln uv -minimize-stretch` gets every UV island to its least stretch in a few solver steps, keeps it from coming to lie over itself, turns folded triangles back where the boundary is free, and packs the islands again unless `-pin-boundary` is set (#3593 by @houko)
- `kiln uv -project lscm` and `abf` take 2 and 3 seconds instead of over a minute at 250,000 triangles, and unwrap charts in parallel (#3593 by @houko)
