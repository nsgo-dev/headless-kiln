### Added

- Add `kiln export -level nsgo -data-layers`, which puts level objects into NSGo Game data layers by `group:`, `id:` glob or scene `layer:` rules with an initial `unloaded`, `loaded`, `active` or `editor` state, keeps the scene's own data layers, and reports rules that match nothing as `level-data-layer-empty` and objects in two layers as `level-data-layer-overlap`. (#2612 by @houko)
