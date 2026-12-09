### Changed

- Read NASA's file list with the GitHub token in `GITHUB_TOKEN` or `GH_TOKEN` when one is set (#117 by @houko).

### Fixed

- Name the `.mtl` and its line when an OBJ's texture or material library is missing, instead of only the `.obj` (#117 by @houko).
- Say to set `GITHUB_TOKEN` or retry later when GitHub rate limits NASA search (#117 by @houko).
