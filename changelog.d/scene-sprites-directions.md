### Changed

- `kiln animimpostor -scene-sprites` writes one `impostor.sprites.png` holding every frame from each view direction in place of the front-view `strips/`, and each clip's `sprite3d` plays its `range` of it with `directions`, so NSGo Game shows the side the camera sees and plays non-looping clips once (#3217 by @houko)
