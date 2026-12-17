### Added

- Add `kiln export -cameras` to write cutscene camera tracks into `.fbx`, `.usda` and `.usdz` as animated cameras with focal length, film gate, clipping, focus distance and (USD) f-stop for Unreal Sequencer and Unity Timeline, with `-focus-target` (#2315 by @houko).
- Add `kiln camtrack -focal-mm`, keying the cutscene lens as a focal length, and `-focus-target` and `-fstop`, written to a `<stem>.lens.yaml` lens sidecar that `export -cameras` reads (#2315 by @houko).
