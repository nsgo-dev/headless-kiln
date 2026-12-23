### Changed

- Commands that pose a rig from a clip take its time as `-t` and its frame as a 1-based `-frame` (frame n at (n-1)/fps), as `render`, `inspect`, `frames`, `export`, `pose save` and `shape corrective` already did: `pose bake`, `dqs` and `corrective` rename `-time` to `-t`, and `shape from-pose` renames `-time` to `-t`, each old name answering with the new one. On `pose bake`, `dqs` and `corrective`, `-frame` counted from 0, so `-frame N` now poses one frame later than before and `-frame 0` is an error; `pose bake -t` and `-frame` now exclude each other (#3117 by @houko)
- `shape corrective` names an embedded clip with `-clip`, as `shape from-pose` does, and `-anim` takes only an animation YAML file (#3117 by @houko)
