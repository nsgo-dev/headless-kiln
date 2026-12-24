### Changed

- `kiln navmesh -engine nsgo` writes each polygon's area and the areas' names and costs into `<stem>.navmesh.yaml`, where NSGo Game's `File.NavMeshSet` applies them with no game code, and no longer writes `<stem>.navmesh.areas.json`; an agent radius or step of 0 is written as 0 (#3244 by @houko)
