### Added

- Every `kiln gen mesh` generator takes `-hd`, which rounds the model's curves and bevels its hard edges for close views (#3568 by @houko)

### Changed

- Renders and previews of a model file are antialiased with 4 samples a pixel unless `-msaa` says otherwise; scenes still follow their `environment.antialiasing` (#3568 by @houko)

### Fixed

- `kiln bevel` no longer fills the opening of a tube whose end has as many sides inside as outside (#3568 by @houko)
- `kiln bevel` no longer crashes on a model with tangents (#3568 by @houko)
