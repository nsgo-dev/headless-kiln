### Changed

- Render a light's `shadow.softness` and `shadow.cascades`, which NSGo Game now draws, so `unrendered-field` no longer flags them (#79 by @houko).
- Report `skin-influences-dropped` only for glTF skin vertices with more than four influences across their `JOINTS_n`/`WEIGHTS_n` sets, now that NSGo Game merges every set and keeps each vertex's four largest; the message gives the largest share of a vertex's weight dropped, and `inspect -skins` reports it as `maxDroppedShare` (#79 by @houko).
- Shade vertices in parallel and reuse them across triangles, from NSGo's software GPU, so the pelican's 64x64 frames take about 38% less CPU time (#79 by @houko).
