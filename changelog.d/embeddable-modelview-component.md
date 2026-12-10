### Added

- Add `pkg/modelview`, an embeddable NSGo UI 3D model component and windowless `RenderStill` API with transparent compositing, still-at-rest rendering, background draft-to-full builds and off-thread CPU fallback (#177 by @oneo-me).

### Changed

- Render `kiln-preview` through the shared `pkg/modelview` component instead of a dedicated viewport implementation (#177 by @oneo-me).
