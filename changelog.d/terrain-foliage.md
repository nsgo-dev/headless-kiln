### Added

- Add `kiln terrain -export nsgo -foliage temperate|desert|alpine|<rules file>`: scatter NSGo Game foliage layers over the exported terrain, as Unity Terrain trees and details and Unreal's Procedural Foliage Spawner do, each with a `kiln tree`, `grass` or `rock` mesh or a model, a density map from the terrain's splat layers and erosion maps, slope and altitude limits, a scale range, a draw distance and hand-placed instances, counted with NSGo Game's own scatter and warned about when a density map is empty or a budget is passed, from a new `*.foliagerules.yaml` file.
