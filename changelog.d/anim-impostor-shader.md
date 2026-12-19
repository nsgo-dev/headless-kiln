### Added

- Add `kiln animimpostor -shader` for Unity, Unreal, Godot and WGSL, which picks or blends the view from the camera and plays a per-instance clip, time offset and speed, with normal relighting and depth parallax.

### Changed

- Draw `kiln animimpostor`'s NSGo Game scene with the view-correct WGSL shader on the card mesh, its playhead in each card's tint; `-scene-sprites` keeps the front-view `sprite3d` scene.
