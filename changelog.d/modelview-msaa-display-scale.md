### Added

- Add `Props.MSAA`, `Props.DisplayScale` and `Props.DisplayScaleFunc` to `pkg/modelview` so hosts can override antialiasing and keep stills sharp inside zoomed canvases with debounced re-renders on zoom-in (#182 by @oneo-me).

### Changed

- Default `pkg/modelview` stills and live `gpu.View` frames to 4x MSAA on hardware GPUs so edges stay smooth and consistent across still and live transitions (#182 by @oneo-me).
